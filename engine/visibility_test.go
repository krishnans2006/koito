package engine_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/memkv"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/summary"
	"github.com/stretchr/testify/require"
)

func visibilityRequest(t *testing.T, method, path, body string, signedIn bool, status int) string {
	t.Helper()

	req, err := http.NewRequest(method, host()+path, strings.NewReader(body))
	require.NoError(t, err)
	if signedIn {
		req.AddCookie(&http.Cookie{Name: "koito_session", Value: session})
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	require.Equal(t, status, res.StatusCode, "%s %s: %s", method, path, data)
	return string(data)
}

func getVisibilityJSON[T any](t *testing.T, endpoint string, signedIn bool) T {
	t.Helper()

	data := visibilityRequest(t, http.MethodGet, "/apis/web/v1"+endpoint, "", signedIn, http.StatusOK)
	var value T
	require.NoError(t, json.Unmarshal([]byte(data), &value), "%s: %s", endpoint, data)
	return value
}

func setHidden(t *testing.T, item db.ItemType, id int32, hidden bool) {
	t.Helper()

	endpoint := fmt.Sprintf("/apis/web/v1/%s/%d/visibility", item, id)
	visibilityRequest(t, http.MethodPatch, endpoint, fmt.Sprintf(`{"hidden":%t}`, hidden), true, http.StatusNoContent)
}

func assertHiddenMaintenanceItems(t *testing.T, item db.ItemType, direct bool, expected ...int32) {
	t.Helper()
	path := "/maintenance/hidden/" + string(item)
	if direct {
		path += "?direct=true"
	}
	visibilityRequest(t, http.MethodGet, "/apis/web/v1"+path, "", false, http.StatusUnauthorized)
	result := getVisibilityJSON[db.PaginatedResponse[models.MaintenanceItem]](t, path, true)
	ids := make([]int32, 0, len(result.Items))
	for _, entry := range result.Items {
		require.True(t, entry.HiddenFromGuests)
		ids = append(ids, entry.ID)
	}
	require.ElementsMatch(t, expected, ids)
	require.EqualValues(t, len(expected), result.TotalCount)
}

func TestHiddenItems(t *testing.T) {
	truncateTestData(t)
	t.Cleanup(func() { truncateTestData(t) })
	login(t)

	ctx := context.Background()
	publicArtist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Public Artist"})
	require.NoError(t, err)
	privateArtist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Private Artist"})
	require.NoError(t, err)
	publicAlbum, err := store.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Public Album", ArtistIDs: []int32{publicArtist.ID}})
	require.NoError(t, err)
	privateAlbum, err := store.SaveAlbum(ctx, db.SaveAlbumOpts{
		Title: "Private Album", ArtistIDs: []int32{publicArtist.ID},
	})
	require.NoError(t, err)
	artistAlbum, err := store.SaveAlbum(ctx, db.SaveAlbumOpts{
		Title: "Private Artist Album", ArtistIDs: []int32{publicArtist.ID},
	})
	require.NoError(t, err)

	start := time.Now().UTC().Add(-20 * time.Minute).Truncate(time.Second)
	addListen := func(title string, albumID int32, when time.Time, artists ...int32) *models.Track {
		t.Helper()
		track, err := store.SaveTrack(ctx, db.SaveTrackOpts{
			Title: title, AlbumID: albumID, ArtistIDs: artists, Duration: 180,
		})
		require.NoError(t, err)
		require.NoError(t, store.SaveListen(ctx, db.SaveListenOpts{TrackID: track.ID, Time: when, UserID: 1}))
		return track
	}
	privateTrack := addListen("Private Track", publicAlbum.ID, start, publicArtist.ID)
	collaboration := addListen("Private Collaboration", artistAlbum.ID, start.Add(time.Second), publicArtist.ID, privateArtist.ID)
	privateAlbumTrack := addListen("Private Album Track", privateAlbum.ID, start.Add(2*time.Second), publicArtist.ID)
	albumTrack := addListen("Private Artist Album Track", artistAlbum.ID, start.Add(3*time.Second), publicArtist.ID)
	publicTrack := addListen("Public Track", publicAlbum.ID, start.Add(4*time.Second), publicArtist.ID)
	require.NoError(t, store.SaveTrackAliases(ctx, privateTrack.ID, []string{"Private Alias"}, "Manual"))

	trackPath := fmt.Sprintf("/track/%d", privateTrack.ID)
	albumPath := fmt.Sprintf("/album/%d", privateAlbum.ID)
	artistPath := fmt.Sprintf("/artist/%d", privateArtist.ID)
	statsPath := fmt.Sprintf("/stats?period=all_time&from=%d&to=%d", start.Add(-time.Minute).Unix(), start.Add(time.Minute).Unix())

	visibilityRequest(t, http.MethodPatch, "/apis/web/v1"+trackPath+"/visibility", `{"hidden":true}`, false, http.StatusUnauthorized)
	// Warm the full stats cache with the same query guests will use.
	require.EqualValues(t, 5, getVisibilityJSON[handlers.StatsResponse](t, statsPath, true).ListenCount)

	setHidden(t, db.ItemTrack, privateTrack.ID, true)
	setHidden(t, db.ItemAlbum, privateAlbum.ID, true)
	setHidden(t, db.ItemArtist, privateArtist.ID, true)

	assertHiddenMaintenanceItems(t, db.ItemArtist, false, privateArtist.ID)
	assertHiddenMaintenanceItems(t, db.ItemAlbum, true, privateAlbum.ID)
	assertHiddenMaintenanceItems(t, db.ItemAlbum, false, privateAlbum.ID, artistAlbum.ID)
	assertHiddenMaintenanceItems(t, db.ItemTrack, true, privateTrack.ID)
	assertHiddenMaintenanceItems(t, db.ItemTrack, false, privateTrack.ID, collaboration.ID, privateAlbumTrack.ID, albumTrack.ID)

	require.True(t, getVisibilityJSON[models.Track](t, trackPath, true).Hidden)
	require.True(t, getVisibilityJSON[models.Album](t, albumPath, true).Hidden)
	require.True(t, getVisibilityJSON[models.Artist](t, artistPath, true).Hidden)
	inherited := getVisibilityJSON[models.Track](t, fmt.Sprintf("/track/%d", albumTrack.ID), true)
	require.False(t, inherited.Hidden)
	require.True(t, inherited.HiddenFromGuests)
	for _, endpoint := range []string{artistPath, albumPath, trackPath, fmt.Sprintf("/album/%d", artistAlbum.ID), fmt.Sprintf("/track/%d", albumTrack.ID)} {
		visibilityRequest(t, http.MethodGet, "/apis/web/v1"+endpoint, "", false, http.StatusNotFound)
		require.Empty(t, getVisibilityJSON[[]models.Alias](t, endpoint+"/aliases", false))
	}
	require.Empty(t, getVisibilityJSON[[]models.Artist](t, trackPath+"/artists", false))
	require.Empty(t, getVisibilityJSON[[]models.Artist](t, albumPath+"/artists", false))

	album := getVisibilityJSON[models.Album](t, fmt.Sprintf("/album/%d", publicAlbum.ID), false)
	require.Equal(t, []models.SimpleArtist{{ID: publicArtist.ID, Name: publicArtist.Name}}, album.Artists)
	require.EqualValues(t, 1, album.ListenCount)
	albumArtists := getVisibilityJSON[[]models.Artist](t, fmt.Sprintf("/album/%d/artists", publicAlbum.ID), false)
	require.Len(t, albumArtists, 1)
	require.Equal(t, publicArtist.ID, albumArtists[0].ID)

	search := getVisibilityJSON[handlers.SearchResults](t, "/search?q=Private", false)
	require.Empty(t, search.Tracks)
	require.Empty(t, search.Artists)
	require.Empty(t, search.Albums)
	privateSearch := getVisibilityJSON[handlers.SearchResults](t, "/search?q=Private", true)
	require.NotEmpty(t, privateSearch.Tracks)
	for _, track := range privateSearch.Tracks {
		require.True(t, track.HiddenFromGuests)
		require.False(t, track.Orphaned)
	}
	search = getVisibilityJSON[handlers.SearchResults](t, fmt.Sprintf("/search?q=id:%d", privateTrack.ID), false)
	require.Empty(t, search.Tracks)

	history := getVisibilityJSON[db.PaginatedResponse[models.Listen]](t, "/listens?period=all_time&limit=1", false)
	require.EqualValues(t, 1, history.TotalCount)
	require.Len(t, history.Items, 1)
	require.Equal(t, publicTrack.ID, history.Items[0].Track.ID)
	require.EqualValues(t, 5, getVisibilityJSON[db.PaginatedResponse[models.Listen]](t, "/listens?period=all_time", true).TotalCount)

	ranked := getVisibilityJSON[db.PaginatedResponse[db.RankedItem[models.Track]]](t, "/top/tracks?period=all_time", false)
	require.Len(t, ranked.Items, 1)
	require.Equal(t, publicTrack.ID, ranked.Items[0].Item.ID)
	fullRanking := getVisibilityJSON[db.PaginatedResponse[db.RankedItem[models.Track]]](t, "/top/tracks?period=all_time", true)
	require.Len(t, fullRanking.Items, 5)
	for _, item := range fullRanking.Items {
		require.Equal(t, item.Item.ID != publicTrack.ID, item.Item.HiddenFromGuests)
	}
	rankedAlbums := getVisibilityJSON[db.PaginatedResponse[db.RankedItem[models.Album]]](t, "/top/albums?period=all_time", false)
	require.Len(t, rankedAlbums.Items, 1)
	require.Equal(t, publicAlbum.ID, rankedAlbums.Items[0].Item.ID)
	// An album with a hidden contributing artist is hidden as a whole.
	require.Empty(t, getVisibilityJSON[db.PaginatedResponse[db.RankedItem[models.Album]]](t,
		fmt.Sprintf("/top/albums?period=all_time&artist_id=%d", privateArtist.ID), false).Items)

	rewind := getVisibilityJSON[summary.Summary](t, "/summary?period=all_time", false)
	require.Equal(t, 1, rewind.Plays)
	require.Equal(t, 1, rewind.UniqueTracks)
	require.Equal(t, 1, rewind.UniqueArtists)
	require.Equal(t, 1, rewind.UniqueAlbums)
	require.Len(t, rewind.TopArtists, 1)
	require.Equal(t, publicArtist.ID, rewind.TopArtists[0].Item.ID)

	activity := getVisibilityJSON[struct{ Activity []db.ListenActivityItem }](t, "/listen-activity?range=3&tz=UTC", false)
	var plays int64
	for _, day := range activity.Activity {
		plays += day.Listens
	}
	require.EqualValues(t, 1, plays)
	first := getVisibilityJSON[struct{ Time time.Time }](t, "/first-activity", false)
	require.True(t, start.Add(4*time.Second).Equal(first.Time))

	stats := getVisibilityJSON[handlers.StatsResponse](t, statsPath, false)
	require.EqualValues(t, 1, stats.ListenCount)
	require.EqualValues(t, 3, stats.MinutesListened)
	require.EqualValues(t, 5, getVisibilityJSON[handlers.StatsResponse](t, "/stats?period=all_time&tz=UTC", false).ListenCount)

	// A later scrobble still matches the hidden track and is saved with its original ID.
	getApiKey(t, session)
	body := fmt.Sprintf(`{"listen_type":"single","payload":[{"listened_at":%d,"track_metadata":{
		"track_name":"Private Track","artist_name":"Public Artist","release_name":"Public Album"
	}}]}`, start.Add(10*time.Second).Unix())
	req, err := http.NewRequest(http.MethodPost, host()+"/apis/listenbrainz/1/submit-listens", strings.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Authorization", "Token "+apikey)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	res.Body.Close()
	require.Equal(t, http.StatusOK, res.StatusCode)
	rawCount, err := store.Count("SELECT COUNT(*) FROM listens WHERE track_id = ?", privateTrack.ID)
	require.NoError(t, err)
	require.Equal(t, 2, rawCount)
	require.EqualValues(t, 1, getVisibilityJSON[handlers.StatsResponse](t, statsPath, false).ListenCount)

	setHidden(t, db.ItemTrack, publicTrack.ID, true)
	require.Zero(t, getVisibilityJSON[handlers.StatsResponse](t, statsPath, false).ListenCount)
	visibilityRequest(t, http.MethodGet, "/apis/web/v1/first-activity", "", false, http.StatusNotFound)
	setHidden(t, db.ItemTrack, privateTrack.ID, false)
	require.False(t, getVisibilityJSON[models.Track](t, trackPath, false).Hidden)
	require.EqualValues(t, 2, getVisibilityJSON[handlers.StatsResponse](t, statsPath, false).ListenCount)

	setHidden(t, db.ItemTrack, publicTrack.ID, false)
	setHidden(t, db.ItemAlbum, privateAlbum.ID, false)
	setHidden(t, db.ItemArtist, privateArtist.ID, false)
	require.EqualValues(t, 6, getVisibilityJSON[handlers.StatsResponse](t, statsPath, false).ListenCount)
}

func TestHiddenTrackMappings(t *testing.T) {
	truncateTestData(t)
	t.Cleanup(func() {
		memkv.Store.Delete("1")
		truncateTestData(t)
	})
	doSubmitListens(t)

	ctx := context.Background()
	source, err := store.GetTrack(ctx, db.GetTrackOpts{ID: 1})
	require.NoError(t, err)
	require.NoError(t, store.MapItem(ctx, db.ItemTrack, source.ID, 2))
	require.NoError(t, store.MapItem(ctx, db.ItemTrack, 3, 2))
	memkv.Store.Set("1", source.ID)
	setHidden(t, db.ItemTrack, source.ID, true)

	mappings := getVisibilityJSON[[]models.ItemMapping](t, "/track/2/mappings", false)
	require.Len(t, mappings, 1)
	require.EqualValues(t, 3, mappings[0].ItemID)
	require.Len(t, getVisibilityJSON[[]models.ItemMapping](t, "/track/2/mappings", true), 2)
	require.EqualValues(t, 2, getVisibilityJSON[models.Track](t, "/track/2", false).ListenCount)
	require.EqualValues(t, 3, getVisibilityJSON[models.Track](t, "/track/2", true).ListenCount)
	history := getVisibilityJSON[db.PaginatedResponse[models.Listen]](t, "/listens?period=all_time", false)
	require.Len(t, history.Items, 2)
	for _, listen := range history.Items {
		require.EqualValues(t, 2, listen.Track.ID)
		require.NotEqual(t, source.ID, listen.OriginalTrackID)
	}
	require.False(t, getVisibilityJSON[handlers.NowPlayingResponse](t, "/now-playing", false).CurrentlyPlaying)
	nowPlaying := getVisibilityJSON[handlers.NowPlayingResponse](t, "/now-playing", true)
	require.True(t, nowPlaying.CurrentlyPlaying)
	require.True(t, nowPlaying.Track.HiddenFromGuests)
	require.True(t, nowPlaying.Track.Mapped)
	fullHistory := getVisibilityJSON[db.PaginatedResponse[models.Listen]](t, "/listens?period=all_time", true)
	require.Len(t, fullHistory.Items, 3)
	for _, listen := range fullHistory.Items {
		require.Equal(t, listen.OriginalTrackID != 0, listen.Track.Mapped)
		require.Equal(t, listen.OriginalTrackID == source.ID, listen.Track.HiddenFromGuests)
	}
	require.Empty(t, getVisibilityJSON[handlers.SearchResults](t, "/search?q="+url.QueryEscape(source.Title), false).Tracks)
	require.Empty(t, getVisibilityJSON[handlers.SearchResults](t, "/search?q=id:1", false).Tracks)
	require.Empty(t, getVisibilityJSON[handlers.SearchResults](t, "/search?q=id:1&original=track", false).Tracks)
	require.Empty(t, getVisibilityJSON[db.PaginatedResponse[models.Listen]](t, "/listens?period=all_time&track_id=1", false).Items)

	setHidden(t, db.ItemTrack, 2, true)
	setHidden(t, db.ItemTrack, source.ID, false)
	assertHiddenMaintenanceItems(t, db.ItemTrack, true, 2)
	assertHiddenMaintenanceItems(t, db.ItemTrack, false, 1, 2, 3)
	visibilityRequest(t, http.MethodGet, "/apis/web/v1/track/1", "", false, http.StatusNotFound)
	visibilityRequest(t, http.MethodGet, "/apis/web/v1/track/2", "", false, http.StatusNotFound)
	require.Empty(t, getVisibilityJSON[db.PaginatedResponse[models.Listen]](t, "/listens?period=all_time", false).Items)
	require.False(t, getVisibilityJSON[handlers.NowPlayingResponse](t, "/now-playing", false).CurrentlyPlaying)

	setHidden(t, db.ItemTrack, 2, false)
	assertHiddenMaintenanceItems(t, db.ItemTrack, false)
	require.EqualValues(t, 3, getVisibilityJSON[models.Track](t, "/track/2", false).ListenCount)
	require.True(t, getVisibilityJSON[handlers.NowPlayingResponse](t, "/now-playing", false).CurrentlyPlaying)
}
