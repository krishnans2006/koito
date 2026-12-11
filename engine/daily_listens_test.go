package engine_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/stretchr/testify/require"
)

func TestDailyListensMatchActivity(t *testing.T) {
	truncateTestData(t)
	t.Cleanup(func() { truncateTestData(t) })
	login(t)

	ctx := context.Background()
	saveTrack := func(name string) (artistID, albumID, trackID int32) {
		t.Helper()
		artist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: name + " Artist"})
		require.NoError(t, err)
		album, err := store.SaveAlbum(ctx, db.SaveAlbumOpts{Title: name + " Album", ArtistIDs: []int32{artist.ID}})
		require.NoError(t, err)
		track, err := store.SaveTrack(ctx, db.SaveTrackOpts{Title: name, AlbumID: album.ID, ArtistIDs: []int32{artist.ID}})
		require.NoError(t, err)
		return artist.ID, album.ID, track.ID
	}

	sourceArtist, sourceAlbum, displayedTrack := saveTrack("Displayed Track")
	_, _, unrelatedTrack := saveTrack("Unrelated Track")
	// Use distinct catalog groups so the artist and album scopes independently
	// depend on their mappings.
	_, _, mappedTrack := saveTrack("Mapped Track")
	_, _, hiddenTrack := saveTrack("Hidden Track")
	artist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Canonical Artist"})
	require.NoError(t, err)
	album, err := store.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Canonical Album", ArtistIDs: []int32{artist.ID}})
	require.NoError(t, err)
	primaryArtist, primaryAlbum := artist.ID, album.ID
	require.NoError(t, store.MapItem(ctx, db.ItemArtist, sourceArtist, primaryArtist))
	require.NoError(t, store.MapItem(ctx, db.ItemAlbum, sourceAlbum, primaryAlbum))
	require.NoError(t, store.MapItem(ctx, db.ItemTrack, mappedTrack, displayedTrack))
	require.NoError(t, store.MapItem(ctx, db.ItemTrack, hiddenTrack, displayedTrack))
	setHidden(t, db.ItemTrack, hiddenTrack, true)

	// This day both starts partway through a UTC hour and is only 23 hours long.
	const zone = "Australia/Adelaide"
	const date = "2025-10-05"
	loc, err := time.LoadLocation(zone)
	require.NoError(t, err)
	start, err := time.ParseInLocation(time.DateOnly, date, loc)
	require.NoError(t, err)
	end := start.AddDate(0, 0, 1)
	noon := time.Date(2025, 10, 5, 12, 0, 0, 0, loc)
	lastSecond := end.Add(-time.Second)
	for _, play := range []struct {
		trackID int32
		at      time.Time
	}{
		{displayedTrack, start.Add(-time.Second)},
		{displayedTrack, start},
		{unrelatedTrack, noon},
		{hiddenTrack, noon},
		{mappedTrack, lastSecond},
		{displayedTrack, end},
	} {
		require.NoError(t, store.SaveListen(ctx, db.SaveListenOpts{
			TrackID: play.trackID, Time: play.at, UserID: 1,
		}))
	}

	for _, scope := range []string{
		"",
		fmt.Sprintf("&artist_id=%d", primaryArtist),
		fmt.Sprintf("&album_id=%d", primaryAlbum),
		fmt.Sprintf("&track_id=%d", displayedTrack),
	} {
		for _, signedIn := range []bool{false, true} {
			want := []time.Time{start}
			if scope == "" {
				want = append(want, noon)
			}
			if signedIn {
				want = append(want, noon)
			}
			want = append(want, lastSecond)
			history := getVisibilityJSON[db.PaginatedResponse[models.Listen]](
				t, "/listens?date="+date+"&tz="+zone+scope, signedIn,
			)
			require.Len(t, history.Items, len(want))
			require.EqualValues(t, len(want), history.TotalCount)
			for i, play := range history.Items {
				require.True(t, want[i].Equal(play.Time))
				if scope != "" {
					require.Equal(t, displayedTrack, play.Track.ID)
				}
				if !signedIn {
					require.False(t, play.Track.HiddenFromGuests)
				}
			}
			mapped := history.Items[len(history.Items)-1]
			require.Equal(t, displayedTrack, mapped.Track.ID)
			require.Equal(t, mappedTrack, mapped.OriginalTrackID)
			require.True(t, mapped.Track.Mapped)

			activity := getVisibilityJSON[struct{ Activity []db.ListenActivityItem }](
				t, "/listen-activity?year=2025&step=day&tz="+zone+scope, signedIn,
			)
			require.Len(t, activity.Activity, 365)
			bucket := activity.Activity[start.YearDay()-1]
			require.Equal(t, date, bucket.Start.Format(time.DateOnly))
			require.Equal(t, history.TotalCount, bucket.Listens)
		}
	}

	path := "/listens?limit=1&date=" + date + "&tz=" + zone
	first := getVisibilityJSON[db.PaginatedResponse[models.Listen]](t, path, false)
	require.True(t, first.HasNextPage)
	require.True(t, start.Equal(first.Items[0].Time))
	last := getVisibilityJSON[db.PaginatedResponse[models.Listen]](t, path+"&page=3", false)
	require.False(t, last.HasNextPage)
	require.True(t, lastSecond.Equal(last.Items[0].Time))

	visibilityRequest(t, http.MethodGet, "/apis/web/v1/listens?date=2025-02-30", "", false, http.StatusBadRequest)

	for _, test := range []struct {
		zone, date string
		plays      []string
	}{
		{
			zone: "America/Sao_Paulo",
			date: "2018-11-04",
			plays: []string{
				"2018-11-04T02:59:59Z", // Still November 3.
				"2018-11-04T03:00:00Z",
				"2018-11-05T01:59:59Z",
				"2018-11-05T02:00:00Z", // November 5 begins.
			},
		},
		{
			zone: "America/St_Johns",
			date: "2005-10-30",
			plays: []string{
				"2005-10-30T02:30:00Z",
				"2005-10-30T02:31:00Z", // The clock rolls back into October 29.
				"2005-10-30T03:30:00Z",
			},
		},
	} {
		t.Run(test.zone, func(t *testing.T) {
			date, err := time.Parse(time.DateOnly, test.date)
			require.NoError(t, err)
			loc, err := time.LoadLocation(test.zone)
			require.NoError(t, err)
			var want []time.Time
			for _, timestamp := range test.plays {
				at, err := time.Parse(time.RFC3339, timestamp)
				require.NoError(t, err)
				require.NoError(t, store.SaveListen(ctx, db.SaveListenOpts{
					TrackID: displayedTrack, Time: at, UserID: 1,
				}))
				if at.In(loc).Format(time.DateOnly) == test.date {
					want = append(want, at)
				}
			}
			history := getVisibilityJSON[db.PaginatedResponse[models.Listen]](
				t, "/listens?period=all_time&date="+test.date+"&tz="+test.zone, false,
			)
			require.Len(t, history.Items, len(want))
			for i, at := range want {
				require.True(t, at.Equal(history.Items[i].Time))
			}
			activity := getVisibilityJSON[struct{ Activity []db.ListenActivityItem }](
				t, fmt.Sprintf("/listen-activity?year=%d&step=day&tz=%s", date.Year(), test.zone), false,
			)
			require.Len(t, activity.Activity, 365)
			bucket := activity.Activity[date.YearDay()-1]
			require.Equal(t, test.date, bucket.Start.Format(time.DateOnly))
			require.EqualValues(t, len(want), bucket.Listens)
		})
	}
}
