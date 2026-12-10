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
	primaryIDs, err := store.CreatePrimaryItem(ctx, db.ItemTrack, sourceID, db.CreatePrimaryItemOpts{
		NamedMappingItem: db.NamedMappingItem{Name: opts.TrackTitle, MBID: uuid.New()},
	})
	require.NoError(t, err)
	require.Len(t, primaryIDs, 1)
	primaryID := primaryIDs[0]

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

func TestUnmappedPrimaryMetadataDropsOutOfSearch(t *testing.T) {
	ctx := context.Background()
	store := newTestDB()
	t.Cleanup(func() { store.Close(ctx) })

	const title, albumTitle = "A Song", "Source Release"
	sourceArtist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Combined Credit"})
	require.NoError(t, err)
	album, err := store.SaveAlbum(ctx, db.SaveAlbumOpts{Title: albumTitle, ArtistIDs: []int32{sourceArtist.ID}})
	require.NoError(t, err)
	source, err := store.SaveTrack(ctx, db.SaveTrackOpts{Title: title, AlbumID: album.ID, ArtistIDs: []int32{sourceArtist.ID}})
	require.NoError(t, err)
	require.NoError(t, store.SaveListen(ctx, db.SaveListenOpts{TrackID: source.ID, UserID: 1}))

	const correctedArtist = "Corrected Credit"
	for _, separateAlbum := range []bool{false, true} {
		opts := db.CreatePrimaryItemOpts{
			NamedMappingItem: db.NamedMappingItem{Name: title}, Artists: []db.NamedMappingItem{{Name: correctedArtist}},
		}
		if separateAlbum {
			opts.Album.Name = "Corrected Release"
		}
		primaryIDs, err := store.CreatePrimaryItem(ctx, db.ItemTrack, source.ID, opts)
		require.NoError(t, err)
		require.Len(t, primaryIDs, 1)
		primaryID := primaryIDs[0]
		reused, err := store.CreatePrimaryItem(ctx, db.ItemTrack, source.ID, opts)
		require.NoError(t, err)
		require.Equal(t, primaryIDs, reused)
		primary, err := store.GetTrack(ctx, db.GetTrackOpts{ID: primaryID})
		require.NoError(t, err)
		artistID := primary.Artists[0].ID

		tracks, err := store.SearchTracks(ctx, title, false)
		require.NoError(t, err)
		require.Len(t, tracks, 1)
		require.Equal(t, primaryID, tracks[0].ID)
		artists, err := store.SearchArtists(ctx, correctedArtist, false)
		require.NoError(t, err)
		require.Len(t, artists, 1)
		require.Equal(t, artistID, artists[0].ID)

		if separateAlbum {
			albums, err := store.SearchAlbums(ctx, opts.Album.Name, false)
			require.NoError(t, err)
			require.Len(t, albums, 1)
			require.Equal(t, primary.AlbumID, albums[0].ID)
		} else {
			// The track credit is sufficient for matching corrected submissions.
			matched, err := store.GetAlbum(ctx, db.GetAlbumOpts{Title: albumTitle, ArtistID: artistID})
			require.NoError(t, err)
			require.Equal(t, album.ID, matched.ID)
			require.Len(t, matched.Artists, 1)
			require.Equal(t, sourceArtist.ID, matched.Artists[0].ID)
		}

		// Editing another track must preserve the primary and its album.
		unused, err := store.SaveTrack(ctx, db.SaveTrackOpts{Title: "Unused", AlbumID: album.ID, ArtistIDs: []int32{sourceArtist.ID}})
		require.NoError(t, err)
		require.NoError(t, store.DeleteTrack(ctx, unused.ID))
		mapped, err := store.GetTrack(ctx, db.GetTrackOpts{ID: source.ID, ResolveMapping: true})
		require.NoError(t, err)
		require.Equal(t, primaryID, mapped.ID)
		require.EqualValues(t, 1, mapped.ListenCount)
		require.False(t, mapped.Orphaned)

		require.NoError(t, store.UnmapItem(ctx, db.ItemTrack, source.ID, primaryID))
		tracks, err = store.SearchTracks(ctx, title, false)
		require.NoError(t, err)
		require.Len(t, tracks, 1)
		require.Equal(t, source.ID, tracks[0].ID)
		artists, err = store.SearchArtists(ctx, correctedArtist, false)
		require.NoError(t, err)
		require.Empty(t, artists)
		tracks, err = store.SearchTracks(ctx, title, true)
		require.NoError(t, err)
		for _, track := range tracks {
			require.Equal(t, track.ID != source.ID, track.Orphaned)
		}
		if separateAlbum {
			albums, err := store.SearchAlbums(ctx, opts.Album.Name, false)
			require.NoError(t, err)
			require.Empty(t, albums)
			albums, err = store.SearchAlbums(ctx, opts.Album.Name, true)
			require.NoError(t, err)
			require.Len(t, albums, 1)
			require.False(t, albums[0].Orphaned)
			require.True(t, albums[0].NoDisplayedTracks)
			require.Len(t, tracks, 3)
		} else {
			require.Len(t, tracks, 2)
		}
		artists, err = store.SearchArtists(ctx, correctedArtist, true)
		require.NoError(t, err)
		require.Len(t, artists, 1)
		require.False(t, artists[0].Orphaned)
		require.True(t, artists[0].NoDisplayedTracks)
	}
}
