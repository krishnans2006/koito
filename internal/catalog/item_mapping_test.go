package catalog_test

import (
	"context"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/catalog"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/mbz"
	"github.com/gabehf/koito/internal/models"
	"github.com/stretchr/testify/require"
)

func TestAlbumAndArtistMappingsPreserveOriginalScrobbles(t *testing.T) {
	ctx := context.Background()
	store := newTestDB()
	t.Cleanup(func() { store.Close(ctx) })
	at := time.Now().UTC().Add(-time.Minute).Truncate(time.Second)
	submit := func(album, title string, duration int32, artists ...string) int32 {
		t.Helper()
		at = at.Add(time.Second)
		require.NoError(t, catalog.SubmitListen(ctx, store, catalog.SubmitListenOpts{
			MbzCaller: &mbz.MbzErrorCaller{}, Artist: artists[0], ArtistNames: artists,
			ReleaseTitle: album, TrackTitle: title, Duration: duration, Time: at, UserID: 1,
		}))
		var id int32
		require.NoError(t, store.QueryRow("SELECT track_id FROM listens WHERE listened_at = ?", at.Unix()).Scan(&id))
		return id
	}

	const oldName, newName = "Old Artist", "Primary Artist"
	const oldTitle, newTitle = "Old Album", "Primary Album"
	sourceID := submit(oldTitle, "Song from source", 180, oldName)
	versionID := submit(oldTitle, "Alternate version", 120, oldName)
	primaryID := submit(newTitle, "Song from primary", 200, newName)
	otherID := submit("Another Album", "Canonical version", 240, newName)

	source, err := store.GetTrack(ctx, db.GetTrackOpts{ID: sourceID})
	require.NoError(t, err)
	primary, err := store.GetTrack(ctx, db.GetTrackOpts{ID: primaryID})
	require.NoError(t, err)
	other, err := store.GetTrack(ctx, db.GetTrackOpts{ID: otherID})
	require.NoError(t, err)
	oldArtist, newArtist := source.Artists[0], primary.Artists[0]

	require.NoError(t, store.MapItem(ctx, db.ItemAlbum, source.AlbumID, primary.AlbumID))
	require.NoError(t, store.MapItem(ctx, db.ItemArtist, oldArtist.ID, newArtist.ID))
	require.NoError(t, store.MapItem(ctx, db.ItemTrack, versionID, otherID))

	// Scrobbles with the original metadata still match the original track.
	require.Equal(t, sourceID, submit(oldTitle, source.Title, 180, oldName))
	futureTrackID := submit(oldTitle, "New collaboration", 160, oldName, newName)
	futureAlbumTrackID := submit("Future Album", "New single", 140, oldName)
	var releaseID int32
	require.NoError(t, store.QueryRow("SELECT release_id FROM tracks WHERE id = ?", futureTrackID).Scan(&releaseID))
	require.Equal(t, source.AlbumID, releaseID)

	track, err := store.GetTrack(ctx, db.GetTrackOpts{ID: futureTrackID})
	require.NoError(t, err)
	require.Equal(t, primary.AlbumID, track.AlbumID)
	require.Equal(t, []models.SimpleArtist{newArtist}, track.Artists)
	track, err = store.GetTrack(ctx, db.GetTrackOpts{ID: versionID, ResolveMapping: true})
	require.NoError(t, err)
	require.Equal(t, other.AlbumID, track.AlbumID)
	require.EqualValues(t, 360, track.TimeListened)

	futureTrack, err := store.GetTrack(ctx, db.GetTrackOpts{ID: futureAlbumTrackID})
	require.NoError(t, err)
	futureAlbum, err := store.GetAlbum(ctx, db.GetAlbumOpts{ID: futureTrack.AlbumID})
	require.NoError(t, err)
	require.Equal(t, []models.SimpleArtist{newArtist}, futureAlbum.Artists)
	sourceAlbum, err := store.GetAlbum(ctx, db.GetAlbumOpts{ID: source.AlbumID})
	require.NoError(t, err)
	require.Equal(t, oldTitle, sourceAlbum.Title)
	require.EqualValues(t, 4, sourceAlbum.ListenCount)
	require.EqualValues(t, 720, sourceAlbum.TimeListened)
	artist, err := store.GetArtist(ctx, db.GetArtistOpts{ID: newArtist.ID})
	require.NoError(t, err)
	require.EqualValues(t, 7, artist.ListenCount)

	tf := db.Timeframe{Period: db.PeriodAllTime}
	// Both artist IDs resolve to the same group. The collaboration contributes
	// one play even though both artists were credited on the original track.
	for _, id := range []int32{oldArtist.ID, newArtist.ID} {
		opts := db.GetItemsOpts{Page: 1, Timeframe: tf, ArtistID: int(id)}
		listens, err := store.GetListensPaginated(ctx, opts)
		require.NoError(t, err)
		require.EqualValues(t, 7, listens.TotalCount)

		tracks, err := store.GetTopTracksPaginated(ctx, opts)
		require.NoError(t, err)
		require.Len(t, tracks.Items, 5)
		require.Equal(t, sourceID, tracks.Items[0].Item.ID)
		require.EqualValues(t, 2, tracks.Items[0].Item.ListenCount)

		interest, err := store.GetInterest(ctx, db.GetInterestOpts{ArtistID: id, Buckets: 1})
		require.NoError(t, err)
		require.Len(t, interest, 1)
		require.EqualValues(t, 7, interest[0].ListenCount)
	}

	items := db.GetItemsOpts{Page: 1, Timeframe: tf}
	for _, opts := range []db.GetItemsOpts{
		{Page: 1, Timeframe: tf, AlbumID: int(primary.AlbumID)},
		{Page: 1, Timeframe: tf, AlbumID: int(source.AlbumID)},
	} {
		tracks, err := store.GetTopTracksPaginated(ctx, opts)
		require.NoError(t, err)
		require.Len(t, tracks.Items, 3)
		require.Equal(t, sourceID, tracks.Items[0].Item.ID)
		require.Equal(t, primary.AlbumID, tracks.Items[0].Item.AlbumID)
		require.EqualValues(t, 2, tracks.Items[0].Item.ListenCount)
		listens, err := store.GetListensPaginated(ctx, opts)
		require.NoError(t, err)
		require.EqualValues(t, 4, listens.TotalCount)
	}
	items.ArtistID = int(newArtist.ID)
	albums, err := store.GetTopAlbumsPaginated(ctx, items)
	require.NoError(t, err)
	require.Len(t, albums.Items, 3)
	require.Equal(t, primary.AlbumID, albums.Items[0].Item.ID)
	require.EqualValues(t, 4, albums.Items[0].Item.ListenCount)
	count, err := store.CountArtists(ctx, tf)
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
	count, err = store.CountAlbums(ctx, tf)
	require.NoError(t, err)
	require.EqualValues(t, 3, count)

	require.NoError(t, store.UnmapItem(ctx, db.ItemAlbum, source.AlbumID, primary.AlbumID))
	require.NoError(t, store.UnmapItem(ctx, db.ItemArtist, oldArtist.ID, newArtist.ID))
	track, err = store.GetTrack(ctx, db.GetTrackOpts{ID: sourceID})
	require.NoError(t, err)
	require.Equal(t, source.AlbumID, track.AlbumID)
	require.Equal(t, source.Artists, track.Artists)
	require.EqualValues(t, 2, track.ListenCount)
}

func TestMappingPrimariesWithoutTracks(t *testing.T) {
	ctx := context.Background()
	store := newTestDB()
	t.Cleanup(func() { store.Close(ctx) })

	saveArtist := func(name string) int32 {
		t.Helper()
		artist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: name})
		require.NoError(t, err)
		return artist.ID
	}
	sourceArtist := saveArtist("Source Artist")
	primaryArtist := saveArtist("Primary Artist")
	albumArtist := saveArtist("Primary Album Artist")
	source, err := store.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Source Album", ArtistIDs: []int32{sourceArtist}})
	require.NoError(t, err)
	primary, err := store.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Primary Album", ArtistIDs: []int32{albumArtist}})
	require.NoError(t, err)

	track, err := store.SaveTrack(ctx, db.SaveTrackOpts{Title: "Song", AlbumID: source.ID, ArtistIDs: []int32{sourceArtist}})
	require.NoError(t, err)
	require.NoError(t, store.MapItem(ctx, db.ItemAlbum, source.ID, primary.ID))
	require.NoError(t, store.MapItem(ctx, db.ItemArtist, sourceArtist, primaryArtist))
	found, err := store.SearchAlbums(ctx, "Primary Album", false)
	require.NoError(t, err)
	require.Len(t, found, 1)
	require.Equal(t, primary.ID, found[0].ID)

	// The primary has a mapped track credit. The album artist has only an
	// album credit. Both are searchable before any scrobbles are saved.
	for name, id := range map[string]int32{"Primary Artist": primaryArtist, "Primary Album Artist": albumArtist} {
		artists, err := store.SearchArtists(ctx, name, false)
		require.NoError(t, err)
		require.NotEmpty(t, artists)
		require.Equal(t, id, artists[0].ID)
	}
	require.NoError(t, store.SaveListen(ctx, db.SaveListenOpts{TrackID: track.ID, UserID: 1}))

	// Removing another track also runs orphan cleanup.
	deleted, err := store.SaveTrack(ctx, db.SaveTrackOpts{Title: "Unused", AlbumID: source.ID, ArtistIDs: []int32{sourceArtist}})
	require.NoError(t, err)
	require.NoError(t, store.DeleteTrack(ctx, deleted.ID))

	albums, err := store.GetTopAlbumsPaginated(ctx, db.GetItemsOpts{
		ArtistID: int(primaryArtist), Page: 1, Timeframe: db.Timeframe{Period: db.PeriodAllTime},
	})
	require.NoError(t, err)
	require.Len(t, albums.Items, 1)
	require.Equal(t, primary.ID, albums.Items[0].Item.ID)
	require.EqualValues(t, 1, albums.Items[0].Item.ListenCount)
	require.Equal(t, []models.SimpleArtist{{ID: albumArtist, Name: "Primary Album Artist"}}, albums.Items[0].Item.Artists)

	displayed, err := store.GetTrack(ctx, db.GetTrackOpts{ID: track.ID})
	require.NoError(t, err)
	require.Equal(t, []models.SimpleArtist{{ID: primaryArtist, Name: "Primary Artist"}}, displayed.Artists)
}

func TestMappingImpactFollowsPrimaryTracks(t *testing.T) {
	ctx := context.Background()
	store := newTestDB()
	t.Cleanup(func() { store.Close(ctx) })
	saveAlbum := func(name string) (*models.Artist, *models.Album) {
		t.Helper()
		artist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: name})
		require.NoError(t, err)
		album, err := store.SaveAlbum(ctx, db.SaveAlbumOpts{Title: name, ArtistIDs: []int32{artist.ID}})
		require.NoError(t, err)
		return artist, album
	}
	saveTrack := func(name string, artist *models.Artist, album *models.Album) *models.Track {
		t.Helper()
		track, err := store.SaveTrack(ctx, db.SaveTrackOpts{Title: name, AlbumID: album.ID, ArtistIDs: []int32{artist.ID}})
		require.NoError(t, err)
		require.NoError(t, store.SaveListen(ctx, db.SaveListenOpts{TrackID: track.ID, UserID: 1}))
		return track
	}

	sourceArtist, sourceAlbum := saveAlbum("Source")
	targetArtist, targetAlbum := saveAlbum("Target")
	otherArtist, otherAlbum := saveAlbum("Other")
	kept := saveTrack("Primary on source", sourceArtist, sourceAlbum)
	away := saveTrack("Mapped elsewhere", sourceArtist, sourceAlbum)
	alreadyThere := saveTrack("Already at target", sourceArtist, sourceAlbum)
	other := saveTrack("Primary elsewhere", otherArtist, otherAlbum)
	incoming := saveTrack("Mapped into source", otherArtist, otherAlbum)
	target := saveTrack("Primary at target", targetArtist, targetAlbum)
	require.NoError(t, store.MapItem(ctx, db.ItemTrack, away.ID, other.ID))
	require.NoError(t, store.MapItem(ctx, db.ItemTrack, alreadyThere.ID, target.ID))
	require.NoError(t, store.MapItem(ctx, db.ItemTrack, incoming.ID, kept.ID))
	newAlbum := db.PreviewMappingOpts{CreatePrimaryItemOpts: db.CreatePrimaryItemOpts{
		NamedMappingItem: db.NamedMappingItem{Name: "New Album"},
	}}
	newAlbumImpact, err := store.PreviewMapping(ctx, db.ItemAlbum, sourceAlbum.ID, newAlbum)
	require.NoError(t, err)
	require.EqualValues(t, 2, newAlbumImpact.ListenCount)
	require.Len(t, newAlbumImpact.MappedAway, 2)
	_, err = store.GetAlbum(ctx, db.GetAlbumOpts{ArtistID: sourceArtist.ID, Title: newAlbum.Name})
	require.ErrorIs(t, err, db.ErrNotFound)

	for _, mapping := range []struct {
		kind db.ItemType
		from int32
		to   int32
	}{
		{db.ItemAlbum, sourceAlbum.ID, targetAlbum.ID},
		{db.ItemArtist, sourceArtist.ID, targetArtist.ID},
	} {
		opts := db.PreviewMappingOpts{PrimaryID: mapping.to}
		impact, err := store.PreviewMapping(ctx, mapping.kind, mapping.from, opts)
		require.NoError(t, err)
		require.EqualValues(t, 1, impact.TrackCount)
		require.EqualValues(t, 2, impact.ListenCount)
		require.Equal(t, []models.MappedAwayTrack{{ID: away.ID, Title: away.Title, PrimaryID: other.ID, PrimaryTitle: other.Title}}, impact.MappedAway)
		mappings, err := store.GetItemMappings(ctx, mapping.kind, mapping.from)
		require.NoError(t, err)
		require.Empty(t, mappings)

		require.NoError(t, store.MapItem(ctx, mapping.kind, mapping.from, mapping.to))
		impact, err = store.PreviewMapping(ctx, mapping.kind, mapping.from, opts)
		require.NoError(t, err)
		require.Zero(t, impact.TrackCount)
		require.Zero(t, impact.ListenCount)
	}

	// The creation form uses existing metadata matches and can add a new credit.
	opts := db.PreviewMappingOpts{CreatePrimaryItemOpts: db.CreatePrimaryItemOpts{
		Artists: []db.NamedMappingItem{{Name: targetArtist.Name}},
	}}
	impact, err := store.PreviewMapping(ctx, db.ItemArtist, sourceArtist.ID, opts)
	require.NoError(t, err)
	require.Zero(t, impact.TrackCount)
	opts.Artists = append(opts.Artists, db.NamedMappingItem{Name: "New Credit"})
	impact, err = store.PreviewMapping(ctx, db.ItemArtist, sourceArtist.ID, opts)
	require.NoError(t, err)
	require.EqualValues(t, 1, impact.TrackCount)
	require.EqualValues(t, 2, impact.ListenCount)
	_, err = store.GetArtist(ctx, db.GetArtistOpts{Name: "New Credit"})
	require.ErrorIs(t, err, db.ErrNotFound)
}

func TestDeleteImpactCountsStoredScrobblesMappedElsewhere(t *testing.T) {
	ctx := context.Background()
	store := newTestDB()
	t.Cleanup(func() { store.Close(ctx) })
	sourceArtist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Source Artist"})
	require.NoError(t, err)
	targetArtist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Target Artist"})
	require.NoError(t, err)
	sourceAlbum, err := store.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Source Album", ArtistIDs: []int32{sourceArtist.ID}})
	require.NoError(t, err)
	sharedAlbum, err := store.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Shared Album", ArtistIDs: []int32{targetArtist.ID, sourceArtist.ID}})
	require.NoError(t, err)
	source, err := store.SaveTrack(ctx, db.SaveTrackOpts{Title: "Source Track", AlbumID: sourceAlbum.ID, ArtistIDs: []int32{sourceArtist.ID}})
	require.NoError(t, err)
	primary, err := store.SaveTrack(ctx, db.SaveTrackOpts{Title: "Primary Track", AlbumID: sharedAlbum.ID, ArtistIDs: []int32{targetArtist.ID}})
	require.NoError(t, err)
	for _, id := range []int32{source.ID, primary.ID} {
		require.NoError(t, store.SaveListen(ctx, db.SaveListenOpts{TrackID: id, UserID: 1}))
	}
	require.NoError(t, store.MapItem(ctx, db.ItemTrack, source.ID, primary.ID))

	album, err := store.GetAlbum(ctx, db.GetAlbumOpts{ID: sourceAlbum.ID})
	require.NoError(t, err)
	require.False(t, album.Orphaned)
	require.True(t, album.NoDisplayedTracks)
	search, err := store.SearchAlbums(ctx, album.Title, false)
	require.NoError(t, err)
	require.Empty(t, search)
	impact, err := store.PreviewMapping(ctx, db.ItemAlbum, sourceAlbum.ID, db.PreviewMappingOpts{PrimaryID: sharedAlbum.ID})
	require.NoError(t, err)
	require.Zero(t, impact.TrackCount)
	require.Zero(t, impact.ListenCount)
	require.Empty(t, impact.MappedAway)
	require.NoError(t, store.MapItem(ctx, db.ItemAlbum, sourceAlbum.ID, sharedAlbum.ID))

	for _, item := range []struct {
		kind db.ItemType
		id   int32
	}{
		{db.ItemAlbum, sourceAlbum.ID},
		{db.ItemTrack, primary.ID},
		{db.ItemArtist, sourceArtist.ID},
	} {
		count, err := store.CountListensRemovedByDelete(ctx, item.kind, item.id)
		require.NoError(t, err)
		require.EqualValues(t, 1, count)
	}
	require.NoError(t, store.DeleteArtist(ctx, sourceArtist.ID))
	track, err := store.GetTrack(ctx, db.GetTrackOpts{ID: primary.ID})
	require.NoError(t, err)
	require.EqualValues(t, 1, track.ListenCount)
}
