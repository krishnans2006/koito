package engine_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/internal/catalog"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/mbz"
	"github.com/gabehf/koito/internal/memkv"
	"github.com/gabehf/koito/internal/models"
	"github.com/stretchr/testify/require"
)

func TestAlbumAndArtistMappingRoutesAndVisibility(t *testing.T) {
	truncateTestData(t)
	t.Cleanup(func() {
		memkv.Store.Delete("1")
		truncateTestData(t)
	})
	login(t)

	ctx := context.Background()
	when := time.Now().UTC().Add(-2 * time.Minute).Truncate(time.Second)
	save := func(name, albumTitle, trackTitle string) (int32, int32, int32) {
		t.Helper()
		artist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: name})
		require.NoError(t, err)
		album, err := store.SaveAlbum(ctx, db.SaveAlbumOpts{Title: albumTitle, ArtistIDs: []int32{artist.ID}})
		require.NoError(t, err)
		track, err := store.SaveTrack(ctx, db.SaveTrackOpts{
			Title: trackTitle, AlbumID: album.ID, ArtistIDs: []int32{artist.ID}, Duration: 180,
		})
		require.NoError(t, err)
		require.NoError(t, store.SaveListen(ctx, db.SaveListenOpts{TrackID: track.ID, Time: when, UserID: 1}))
		return artist.ID, album.ID, track.ID
	}
	oldArtist, oldAlbum, oldTrack := save("Source Artist", "Source Album", "Source Track")
	newArtist, newAlbum, newTrack := save("Primary Artist", "Primary Album", "Primary Track")
	alternateArtist, alternateAlbum, alternate := save("Other Artist", "Other Album", "Alternate Version")
	const alternateSearch = "/search?q=Other%20Album"
	const alternateArtistSearch = "/search?q=Other%20Artist"
	require.Len(t, getVisibilityJSON[handlers.SearchResults](t, alternateSearch, true).Albums, 1)
	require.Len(t, getVisibilityJSON[handlers.SearchResults](t, alternateArtistSearch, true).Artists, 1)
	require.NoError(t, store.MapItem(ctx, db.ItemTrack, alternate, oldTrack))
	for _, signedIn := range []bool{false, true} {
		require.Empty(t, getVisibilityJSON[handlers.SearchResults](t, alternateSearch, signedIn).Albums)
		require.Empty(t, getVisibilityJSON[handlers.SearchResults](t, alternateArtistSearch, signedIn).Artists)
	}
	originalAlbum := getVisibilityJSON[handlers.SearchResults](t, alternateSearch+"&original=album", true)
	require.Len(t, originalAlbum.Albums, 1)
	require.Equal(t, alternateAlbum, originalAlbum.Albums[0].ID)
	originalArtist := getVisibilityJSON[handlers.SearchResults](t, alternateArtistSearch+"&original=artist", true)
	require.Len(t, originalArtist.Artists, 1)
	require.Equal(t, alternateArtist, originalArtist.Artists[0].ID)
	require.False(t, originalArtist.Artists[0].Mapped)
	originalTrack := getVisibilityJSON[handlers.SearchResults](t, "/search?q=Alternate%20Version&original=track", true)
	require.Len(t, originalTrack.Tracks, 1)
	require.Equal(t, alternate, originalTrack.Tracks[0].ID)
	require.True(t, originalTrack.Tracks[0].Mapped)
	memkv.Store.Set("1", alternate)

	statsPath := fmt.Sprintf("/stats?period=all_time&from=%d&to=%d", when.Unix()-71, when.Unix()+71)
	before := getVisibilityJSON[handlers.StatsResponse](t, statsPath, true)
	require.EqualValues(t, 2, before.AlbumCount)
	require.EqualValues(t, 2, before.ArtistCount)

	for _, mapping := range []struct {
		item     db.ItemType
		from, to int32
	}{
		{db.ItemAlbum, oldAlbum, newAlbum},
		{db.ItemArtist, oldArtist, newArtist},
	} {
		endpoint := fmt.Sprintf("/%s/%d/mappings", mapping.item, mapping.to)
		path := "/apis/web/v1" + endpoint
		body := fmt.Sprintf(`{"item_id":%d}`, mapping.from)
		visibilityRequest(t, http.MethodPost, path, body, false, http.StatusUnauthorized)
		visibilityRequest(t, http.MethodPost, path, fmt.Sprintf(`{"item_id":%d}`, mapping.to), true, http.StatusBadRequest)
		visibilityRequest(t, http.MethodPost, path, `{"item_id":10000}`, true, http.StatusNotFound)
		visibilityRequest(t, http.MethodPost, path, body, true, http.StatusNoContent)
		visibilityRequest(t, http.MethodPost, path, body, true, http.StatusNoContent)
		visibilityRequest(t, http.MethodPost, fmt.Sprintf("/apis/web/v1/%s/%d/mappings", mapping.item, mapping.from),
			fmt.Sprintf(`{"item_id":%d}`, mapping.to), true, http.StatusConflict)
		visibilityRequest(t, http.MethodPost, fmt.Sprintf("/apis/web/v1/%s/%d/merge", mapping.item, mapping.to),
			fmt.Sprintf(`{"merge_from_id":%d}`, mapping.from), true, http.StatusConflict)

		mappings := getVisibilityJSON[[]models.ItemMapping](t, endpoint, false)
		require.Len(t, mappings, 1)
		require.Equal(t, mapping.from, mappings[0].ItemID)
		require.Equal(t, mapping.to, mappings[0].PrimaryID)
	}

	stats := getVisibilityJSON[handlers.StatsResponse](t, statsPath, true)
	require.EqualValues(t, 1, stats.AlbumCount)
	require.EqualValues(t, 1, stats.ArtistCount)
	require.EqualValues(t, 3, stats.ListenCount)
	search := getVisibilityJSON[handlers.SearchResults](t, "/search?q=Source", false)
	require.Len(t, search.Artists, 1)
	require.Equal(t, newArtist, search.Artists[0].ID)
	require.False(t, search.Artists[0].Mapped)
	require.Len(t, search.Albums, 1)
	require.Equal(t, newAlbum, search.Albums[0].ID)
	require.False(t, search.Albums[0].Mapped)
	search = getVisibilityJSON[handlers.SearchResults](t, fmt.Sprintf("/search?q=id:%d", oldAlbum), false)
	require.Equal(t, newAlbum, search.Albums[0].ID)
	search = getVisibilityJSON[handlers.SearchResults](t, "/search?q=Source&original=album", true)
	require.Equal(t, oldAlbum, search.Albums[0].ID)
	require.True(t, search.Albums[0].Mapped)
	search = getVisibilityJSON[handlers.SearchResults](t, "/search?q=Source&original=artist", true)
	require.Equal(t, oldArtist, search.Artists[0].ID)
	require.True(t, search.Artists[0].Mapped)
	search = getVisibilityJSON[handlers.SearchResults](t, fmt.Sprintf("/search?q=id:%d&original=album", oldAlbum), true)
	require.True(t, search.Albums[0].Mapped)
	search = getVisibilityJSON[handlers.SearchResults](t, fmt.Sprintf("/search?q=id:%d&original=artist", oldArtist), true)
	require.True(t, search.Artists[0].Mapped)

	oldAlbumPath := fmt.Sprintf("/album/%d", oldAlbum)
	oldArtistPath := fmt.Sprintf("/artist/%d", oldArtist)
	require.Equal(t, oldAlbum, getVisibilityJSON[models.Album](t, oldAlbumPath, false).ID)
	require.Equal(t, oldArtist, getVisibilityJSON[models.Artist](t, oldArtistPath, false).ID)
	require.Equal(t, newArtist, getVisibilityJSON[[]models.Artist](t, oldAlbumPath+"/artists", false)[0].ID)
	require.Equal(t, oldArtist, getVisibilityJSON[[]models.Artist](t, oldAlbumPath+"/artists", true)[0].ID)
	playing := getVisibilityJSON[handlers.NowPlayingResponse](t, "/now-playing", false)
	require.True(t, playing.CurrentlyPlaying)
	require.Equal(t, oldTrack, playing.Track.ID)
	require.Equal(t, newAlbum, playing.Track.AlbumID)
	require.Equal(t, newArtist, playing.Track.Artists[0].ID)

	for _, hidden := range []struct {
		item  db.ItemType
		id    int32
		plays int64
	}{
		{db.ItemAlbum, oldAlbum, 1},
		{db.ItemArtist, oldArtist, 1},
		{db.ItemAlbum, newAlbum, 0},
		{db.ItemArtist, newArtist, 0},
	} {
		setHidden(t, hidden.item, hidden.id, true)
		history := getVisibilityJSON[db.PaginatedResponse[models.Listen]](t, "/listens?period=all_time", false)
		require.Equal(t, hidden.plays, history.TotalCount)
		artistHistoryPath := fmt.Sprintf("/listens?period=all_time&artist_id=%d", newArtist)
		artistHistory := getVisibilityJSON[db.PaginatedResponse[models.Listen]](t, artistHistoryPath, false)
		require.Equal(t, hidden.plays, artistHistory.TotalCount)
		for _, play := range history.Items {
			require.Equal(t, newTrack, play.Track.ID)
		}
		visibilityRequest(t, http.MethodGet, "/apis/web/v1"+oldAlbumPath, "", false, http.StatusNotFound)
		require.Empty(t, getVisibilityJSON[[]models.ItemMapping](t, fmt.Sprintf("/album/%d/mappings", newAlbum), false))
		require.Empty(t, getVisibilityJSON[handlers.SearchResults](t, "/search?q=Source", false).Albums)
		require.False(t, getVisibilityJSON[handlers.NowPlayingResponse](t, "/now-playing", false).CurrentlyPlaying)
		require.True(t, getVisibilityJSON[handlers.NowPlayingResponse](t, "/now-playing", true).CurrentlyPlaying)
		setHidden(t, hidden.item, hidden.id, false)
	}

	for _, path := range []string{
		fmt.Sprintf("/album/%d/mappings/%d", newAlbum, oldAlbum),
		fmt.Sprintf("/artist/%d/mappings/%d", newArtist, oldArtist),
	} {
		visibilityRequest(t, http.MethodDelete, "/apis/web/v1"+path, "", true, http.StatusNoContent)
	}
	stats = getVisibilityJSON[handlers.StatsResponse](t, statsPath, true)
	require.EqualValues(t, 2, stats.AlbumCount)
	require.EqualValues(t, 2, stats.ArtistCount)

	// Deleting a primary with no original plays removes the mappings via
	// foreign keys. Cached group counts must reflect the original plays again.
	emptyPrimary, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Empty Primary"})
	require.NoError(t, err)
	primaryPath := fmt.Sprintf("/apis/web/v1/artist/%d", emptyPrimary.ID)
	for _, source := range []int32{oldArtist, newArtist} {
		visibilityRequest(t, http.MethodPost, primaryPath+"/mappings",
			fmt.Sprintf(`{"item_id":%d}`, source), true, http.StatusNoContent)
	}
	require.EqualValues(t, 1, getVisibilityJSON[handlers.StatsResponse](t, statsPath, true).ArtistCount)
	visibilityRequest(t, http.MethodDelete, primaryPath, "", true, http.StatusNoContent)
	stats = getVisibilityJSON[handlers.StatsResponse](t, statsPath, true)
	require.EqualValues(t, 2, stats.ArtistCount)
	require.EqualValues(t, 3, stats.ListenCount)
	require.NoError(t, store.UnmapItem(ctx, db.ItemTrack, alternate, oldTrack))
	restoredAlbum := getVisibilityJSON[handlers.SearchResults](t, alternateSearch, false)
	require.Len(t, restoredAlbum.Albums, 1)
	require.Equal(t, alternateAlbum, restoredAlbum.Albums[0].ID)
	restoredArtist := getVisibilityJSON[handlers.SearchResults](t, alternateArtistSearch, false)
	require.Len(t, restoredArtist.Artists, 1)
	require.Equal(t, alternateArtist, restoredArtist.Artists[0].ID)
}

func TestConcurrentArtistMappingsKeepGroupsFlat(t *testing.T) {
	truncateTestData(t)
	t.Cleanup(func() { truncateTestData(t) })

	ctx := context.Background()
	var ids []int32
	for _, name := range []string{"First Artist", "Second Artist", "Third Artist"} {
		artist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: name})
		require.NoError(t, err)
		ids = append(ids, artist.ID)
	}

	start := make(chan struct{})
	results := make(chan error, 2)
	for i := range 2 {
		go func() {
			<-start
			results <- store.MapItem(ctx, db.ItemArtist, ids[i], ids[i+1])
		}()
	}
	close(start)
	first, second := <-results, <-results
	require.True(t, first == nil || second == nil, "expected a successful mapping, got %v and %v", first, second)
	for _, err := range []error{first, second} {
		require.True(t, err == nil || errors.Is(err, db.ErrItemMappingConflict), "unexpected mapping error: %v", err)
	}
	chains, err := store.Count(`SELECT COUNT(*) FROM artist_mappings a
		JOIN artist_mappings b ON a.primary_artist_id = b.artist_id`)
	require.NoError(t, err)
	require.Zero(t, chains)
}

func TestCreateAlbumAndArtistPrimaries(t *testing.T) {
	truncateTestData(t)
	t.Cleanup(func() { truncateTestData(t) })
	login(t)
	ctx := context.Background()
	combined, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Combined Credit"})
	require.NoError(t, err)
	justice, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Justice"})
	require.NoError(t, err)
	album, err := store.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Old Release", ArtistIDs: []int32{combined.ID}})
	require.NoError(t, err)
	track, err := store.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "Original Song", AlbumID: album.ID, ArtistIDs: []int32{combined.ID, justice.ID},
	})
	require.NoError(t, err)
	when := time.Now().Add(-time.Hour)
	require.NoError(t, store.SaveListen(ctx, db.SaveListenOpts{TrackID: track.ID, UserID: 1, Time: when}))

	create := func(kind db.ItemType, sourceID int32, body string) []int32 {
		t.Helper()
		path := fmt.Sprintf("/apis/web/v1/%s/%d/mappings/primary", kind, sourceID)
		visibilityRequest(t, http.MethodPost, path, body, false, http.StatusUnauthorized)
		var result struct{ IDs []int32 }
		require.NoError(t, json.Unmarshal([]byte(visibilityRequest(t, http.MethodPost, path, body, true, http.StatusCreated)), &result))
		return result.IDs
	}
	albumIDs := create(db.ItemAlbum, album.ID, `{"name":"Corrected Release","mbid":"20000000-0000-4000-8000-000000000001"}`)
	require.Len(t, albumIDs, 1)
	require.Equal(t, albumIDs, create(db.ItemAlbum, album.ID, `{"mbid":"20000000-0000-4000-8000-000000000001"}`))
	targets := create(db.ItemArtist, combined.ID, `{"artists":[{"name":"Justice"},{"name":"SZA","mbid":"20000000-0000-4000-8000-000000000002"},{"name":"Justice"}]}`)
	require.Len(t, targets, 2)
	require.Equal(t, justice.ID, targets[0])
	require.Equal(t, targets[1:], create(db.ItemArtist, combined.ID, `{"artists":[{"mbid":"20000000-0000-4000-8000-000000000002"}]}`))

	mappings := getVisibilityJSON[[]models.ItemMapping](t, fmt.Sprintf("/artist/%d/mappings", combined.ID), true)
	require.Len(t, mappings, 2)
	byID := getVisibilityJSON[handlers.SearchResults](t, fmt.Sprintf("/search?q=id:%d", combined.ID), false)
	require.Len(t, byID.Artists, 2)
	byName := getVisibilityJSON[handlers.SearchResults](t, "/search?q=Combined%20Credit", false)
	require.Len(t, byName.Artists, 2)
	for _, id := range targets {
		artist, err := store.GetArtist(ctx, db.GetArtistOpts{ID: id})
		require.NoError(t, err)
		require.EqualValues(t, 1, artist.ListenCount)
	}
	resolved, err := store.GetTrack(ctx, db.GetTrackOpts{ID: track.ID})
	require.NoError(t, err)
	require.Equal(t, albumIDs[0], resolved.AlbumID)
	require.ElementsMatch(t, []models.SimpleArtist{{ID: justice.ID, Name: "Justice"}, {ID: targets[1], Name: "SZA"}}, resolved.Artists)
	primaryAlbum, err := store.GetAlbum(db.WithGuestVisibility(ctx), db.GetAlbumOpts{ID: albumIDs[0]})
	require.NoError(t, err)
	require.Equal(t, "Corrected Release", primaryAlbum.Title)
	require.ElementsMatch(t, resolved.Artists, primaryAlbum.Artists)

	require.NoError(t, catalog.SubmitListen(ctx, store, catalog.SubmitListenOpts{
		MbzCaller: &mbz.MbzErrorCaller{}, Artist: combined.Name, ArtistNames: []string{combined.Name},
		ReleaseTitle: album.Title, TrackTitle: "Another Song", UserID: 1, Time: when.Add(time.Second),
	}))
	primaryAlbum, err = store.GetAlbum(ctx, db.GetAlbumOpts{ID: albumIDs[0]})
	require.NoError(t, err)
	require.EqualValues(t, 2, primaryAlbum.ListenCount)
	for _, id := range targets {
		artist, err := store.GetArtist(ctx, db.GetArtistOpts{ID: id})
		require.NoError(t, err)
		require.EqualValues(t, 2, artist.ListenCount)
	}

	// A conflicting target rolls back the whole request, including new artists.
	path := fmt.Sprintf("/apis/web/v1/artist/%d/mappings/primary", combined.ID)
	visibilityRequest(t, http.MethodPost, path, `{"artists":[{"name":"Rolled Back"},{"name":"Combined Credit"}]}`, true, http.StatusBadRequest)
	_, err = store.GetArtist(ctx, db.GetArtistOpts{Name: "Rolled Back"})
	require.ErrorIs(t, err, db.ErrNotFound)

	setHidden(t, "artist", targets[1], true)
	_, err = store.GetTrack(db.WithGuestVisibility(ctx), db.GetTrackOpts{ID: track.ID})
	require.ErrorIs(t, err, db.ErrNotFound)
	setHidden(t, "artist", targets[1], false)
	visibilityRequest(t, http.MethodDelete, fmt.Sprintf("/apis/web/v1/artist/%d/mappings/%d", targets[1], combined.ID), "", true, http.StatusNoContent)
	resolved, err = store.GetTrack(ctx, db.GetTrackOpts{ID: track.ID})
	require.NoError(t, err)
	require.Equal(t, []models.SimpleArtist{{ID: justice.ID, Name: "Justice"}}, resolved.Artists)
	visibilityRequest(t, http.MethodDelete, fmt.Sprintf("/apis/web/v1/album/%d/mappings/%d", albumIDs[0], album.ID), "", true, http.StatusNoContent)
	visibilityRequest(t, http.MethodDelete, fmt.Sprintf("/apis/web/v1/artist/%d/mappings/%d", justice.ID, combined.ID), "", true, http.StatusNoContent)
	resolved, err = store.GetTrack(ctx, db.GetTrackOpts{ID: track.ID})
	require.NoError(t, err)
	require.Equal(t, album.ID, resolved.AlbumID)
	require.ElementsMatch(t, []models.SimpleArtist{{ID: combined.ID, Name: combined.Name}, {ID: justice.ID, Name: "Justice"}}, resolved.Artists)
}
