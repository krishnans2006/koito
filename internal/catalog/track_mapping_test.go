package catalog_test

import (
	"context"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/catalog"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/mbz"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestTrackMappingPreservesOriginalScrobbles(t *testing.T) {
	store := newTestDB()
	ctx := context.Background()
	t.Cleanup(func() { store.Close(ctx) })

	opts := catalog.SubmitListenOpts{
		MbzCaller:    &mbz.MbzErrorCaller{},
		Artist:       "Test Artist",
		ArtistNames:  []string{"Test Artist"},
		ReleaseTitle: "Love Story",
		Time:         time.Now().UTC().Add(-time.Hour).Truncate(time.Second),
		UserID:       1,
	}
	submit := func(title string, duration int32, at time.Time) int32 {
		t.Helper()
		opts.TrackTitle, opts.Duration, opts.Time = title, duration, at
		require.NoError(t, catalog.SubmitListen(ctx, store, opts))
		var id int32
		require.NoError(t, store.QueryRow(
			`SELECT track_id FROM track_aliases WHERE alias = ? AND is_primary = 1`, title,
		).Scan(&id))
		return id
	}

	first := opts.Time
	primary := submit("Love Story", 180, first)
	opts.ReleaseTitle = "Acoustic Sessions"
	alternate := submit("Love Story (acoustic version)", 200, first)
	opts.ReleaseTitle = "Love Story"
	third := submit("Love Story (live version)", 210, first.Add(time.Second))

	require.ErrorIs(t, store.MapItem(ctx, db.ItemTrack, primary, primary), db.ErrInvalidItemMapping)
	require.ErrorIs(t, store.MapItem(ctx, db.ItemTrack, alternate, 10000), db.ErrNotFound)
	require.NoError(t, store.MapItem(ctx, db.ItemTrack, alternate, primary))
	require.NoError(t, store.MapItem(ctx, db.ItemTrack, alternate, primary))
	require.NoError(t, store.MapItem(ctx, db.ItemTrack, third, primary))
	require.ErrorIs(t, store.MapItem(ctx, db.ItemTrack, primary, alternate), db.ErrItemMappingConflict)
	require.ErrorIs(t, store.MapItem(ctx, db.ItemTrack, alternate, third), db.ErrItemMappingConflict)
	require.ErrorIs(t, store.MergeTracks(ctx, alternate, primary), db.ErrItemMappingConflict)

	// The alternate title still matches its original track after mapping.
	opts.ReleaseTitle = "Acoustic Sessions"
	require.Equal(t, alternate, submit("Love Story (acoustic version)", 200, first.Add(2*time.Second)))

	track, err := store.GetTrack(ctx, db.GetTrackOpts{ID: alternate, ResolveMapping: true})
	require.NoError(t, err)
	require.Equal(t, primary, track.ID)
	require.EqualValues(t, 4, track.ListenCount)
	require.EqualValues(t, 790, track.TimeListened)

	items := db.GetItemsOpts{Limit: 10, Page: 1, Timeframe: db.Timeframe{Period: db.PeriodAllTime}}
	ranked, err := store.GetTopTracksPaginated(ctx, items)
	require.NoError(t, err)
	require.Len(t, ranked.Items, 1)
	require.Equal(t, primary, ranked.Items[0].Item.ID)
	require.EqualValues(t, 4, ranked.Items[0].Item.ListenCount)

	album, err := store.GetAlbum(ctx, db.GetAlbumOpts{ID: track.AlbumID})
	require.NoError(t, err)
	require.EqualValues(t, 4, album.ListenCount)
	require.EqualValues(t, 790, album.TimeListened)

	uniqueTracks, err := store.CountTracks(ctx, items.Timeframe)
	require.NoError(t, err)
	require.EqualValues(t, 1, uniqueTracks)

	items.TrackID = int(alternate)
	listens, err := store.GetListensPaginated(ctx, items)
	require.NoError(t, err)
	require.Len(t, listens.Items, 4)
	require.Equal(t, primary, listens.Items[0].Track.ID)
	require.Equal(t, alternate, listens.Items[0].OriginalTrackID)

	matches, err := store.SearchTracks(ctx, "acoustic version", false)
	require.NoError(t, err)
	require.Len(t, matches, 1)
	require.Equal(t, primary, matches[0].ID)

	matches, err = store.SearchTracks(ctx, "acoustic version", true)
	require.NoError(t, err)
	require.Len(t, matches, 1)
	require.Equal(t, alternate, matches[0].ID)

	mappings, err := store.GetItemMappings(ctx, db.ItemTrack, alternate)
	require.NoError(t, err)
	require.Len(t, mappings, 2)
	require.Equal(t, primary, mappings[0].PrimaryID)

	// Deleting an acoustic play at a shared timestamp leaves the primary play.
	require.NoError(t, store.DeleteListen(ctx, alternate, first))
	require.NoError(t, store.UnmapItem(ctx, db.ItemTrack, alternate, primary))
	listens, err = store.GetListensPaginated(ctx, items)
	require.NoError(t, err)
	require.Len(t, listens.Items, 1)
	require.Equal(t, alternate, listens.Items[0].Track.ID)
	require.Equal(t, first.Add(2*time.Second), listens.Items[0].Time)

	items.TrackID = int(primary)
	listens, err = store.GetListensPaginated(ctx, items)
	require.NoError(t, err)
	require.Len(t, listens.Items, 2)
	require.Equal(t, first, listens.Items[1].Time)
	require.Equal(t, primary, listens.Items[1].Track.ID)

	album, err = store.GetAlbum(ctx, db.GetAlbumOpts{ID: track.AlbumID})
	require.NoError(t, err)
	require.EqualValues(t, 2, album.ListenCount)
	require.EqualValues(t, 390, album.TimeListened)

	opts.ReleaseTitle = "Love Story"
	radio := submit("Love Story (radio edit)", 160, first.Add(3*time.Second))
	require.NoError(t, store.MergeTracks(ctx, radio, primary))
	mappings, err = store.GetItemMappings(ctx, db.ItemTrack, primary)
	require.NoError(t, err)
	require.Len(t, mappings, 1)
	require.Equal(t, third, mappings[0].ItemID)
}

func TestPrimaryTrackWithSameTitlePreservesMatching(t *testing.T) {
	store := newTestDB()
	ctx := context.Background()
	t.Cleanup(func() { store.Close(ctx) })

	opts := catalog.SubmitListenOpts{
		MbzCaller:    &mbz.MbzErrorCaller{},
		Artist:       "Test Artist",
		ArtistNames:  []string{"Test Artist"},
		ReleaseTitle: "Test Album",
		TrackTitle:   "Love Story",
		Time:         time.Now().Add(-time.Hour),
		UserID:       1,
	}
	require.NoError(t, catalog.SubmitListen(ctx, store, opts))

	var sourceID int32
	require.NoError(t, store.QueryRow(`SELECT track_id FROM listens`).Scan(&sourceID))
	primaryID, err := store.CreatePrimaryTrack(ctx, sourceID, db.CreatePrimaryTrackOpts{
		Title: opts.TrackTitle, RecordingMbzID: uuid.New(),
	})
	require.NoError(t, err)

	opts.Time = opts.Time.Add(time.Second)
	require.NoError(t, catalog.SubmitListen(ctx, store, opts))
	source, err := store.GetTrack(ctx, db.GetTrackOpts{ID: sourceID})
	require.NoError(t, err)
	primary, err := store.GetTrack(ctx, db.GetTrackOpts{ID: primaryID})
	require.NoError(t, err)
	require.Equal(t, source.AlbumID, primary.AlbumID)
	require.Equal(t, source.Artists, primary.Artists)
	require.EqualValues(t, 2, primary.ListenCount)

	require.NoError(t, store.UnmapItem(ctx, db.ItemTrack, sourceID, primaryID))
	source, err = store.GetTrack(ctx, db.GetTrackOpts{ID: sourceID})
	require.NoError(t, err)
	require.EqualValues(t, 2, source.ListenCount)
}
