package engine_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/stretchr/testify/require"
)

func TestMaintenanceMappings(t *testing.T) {
	truncateTestData(t)
	t.Cleanup(func() { truncateTestData(t) })
	login(t)
	ctx := context.Background()

	saveArtist := func(name string) int32 {
		t.Helper()
		a, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: name})
		require.NoError(t, err)
		return a.ID
	}
	saveAlbum := func(title string, artist int32) int32 {
		t.Helper()
		a, err := store.SaveAlbum(ctx, db.SaveAlbumOpts{Title: title, ArtistIDs: []int32{artist}})
		require.NoError(t, err)
		return a.ID
	}
	saveTrack := func(title string, album, artist int32) int32 {
		t.Helper()
		track, err := store.SaveTrack(ctx, db.SaveTrackOpts{Title: title, AlbumID: album, ArtistIDs: []int32{artist}})
		require.NoError(t, err)
		return track.ID
	}
	sourceArtist := saveArtist("Source credit")
	otherArtist := saveArtist("Other source")
	primaryArtist := saveArtist("Artist A")
	secondArtist := saveArtist("Artist B")
	unmappedArtist := saveArtist("Unmapped artist")
	_, err := store.CreatePrimaryItem(ctx, db.ItemArtist, sourceArtist, db.CreatePrimaryItemOpts{
		Artists: []db.NamedMappingItem{{Name: "Artist A"}, {Name: "Artist B"}},
	})
	require.NoError(t, err)
	require.NoError(t, store.MapItem(ctx, db.ItemArtist, otherArtist, primaryArtist))

	sourceAlbum := saveAlbum("Source album", sourceArtist)
	otherAlbum := saveAlbum("Another edition", sourceArtist)
	primaryAlbum := saveAlbum("Primary album", sourceArtist)
	artistOnlyAlbum := saveAlbum("Album with mapped credits", sourceArtist)
	unmappedAlbum := saveAlbum("Unmapped album", unmappedArtist)
	require.NoError(t, store.MapItem(ctx, db.ItemAlbum, sourceAlbum, primaryAlbum))
	require.NoError(t, store.MapItem(ctx, db.ItemAlbum, otherAlbum, primaryAlbum))

	sourceTrack := saveTrack("Old recording", sourceAlbum, sourceArtist)
	secondTrack := saveTrack("Alternate recording", otherAlbum, sourceArtist)
	primaryTrack := saveTrack("Primary recording", primaryAlbum, sourceArtist)
	albumOnlyTrack := saveTrack("Track with mapped album", sourceAlbum, unmappedArtist)
	bothTrack := saveTrack("Track with mapped album and credit", sourceAlbum, sourceArtist)
	artistOnlyTrack := saveTrack("Track with mapped credit", artistOnlyAlbum, sourceArtist)
	saveTrack("Unmapped track", unmappedAlbum, unmappedArtist)
	require.NoError(t, store.MapItem(ctx, db.ItemTrack, sourceTrack, primaryTrack))
	require.NoError(t, store.MapItem(ctx, db.ItemTrack, secondTrack, primaryTrack))

	type response = db.PaginatedResponse[db.MaintenanceMappingGroup]
	base := "/maintenance/mapped/"
	for _, endpoint := range []string{"artist", "album", "track?parents=true"} {
		visibilityRequest(t, http.MethodGet, "/apis/web/v1"+base+endpoint, "", false, http.StatusUnauthorized)
	}
	sourceIDs := func(mappings []models.ItemMapping) []int32 {
		ids := make([]int32, 0, len(mappings))
		for _, mapping := range mappings {
			ids = append(ids, mapping.ItemID)
		}
		return ids
	}
	creditTargets := func(group db.MaintenanceMappingGroup) []int32 {
		t.Helper()
		ids := make([]int32, 0, len(group.ArtistMappings))
		for _, mapping := range group.ArtistMappings {
			require.Equal(t, sourceArtist, mapping.ItemID)
			ids = append(ids, mapping.PrimaryID)
		}
		return ids
	}

	first := getVisibilityJSON[response](t, base+"artist?limit=1", true)
	require.EqualValues(t, 2, first.TotalCount)
	require.True(t, first.HasNextPage)
	require.Len(t, first.Items, 1)
	require.Equal(t, primaryArtist, first.Items[0].ID)
	require.Equal(t, []int32{otherArtist, sourceArtist}, sourceIDs(first.Items[0].Sources))
	second := getVisibilityJSON[response](t, base+"artist?limit=1&page=2", true)
	require.False(t, second.HasNextPage)
	require.Len(t, second.Items, 1)
	require.Equal(t, secondArtist, second.Items[0].ID)
	require.Equal(t, []int32{sourceArtist}, sourceIDs(second.Items[0].Sources))

	albums := getVisibilityJSON[response](t, base+"album", true).Items
	require.Len(t, albums, 1)
	require.Equal(t, primaryAlbum, albums[0].ID)
	require.Equal(t, []int32{otherAlbum, sourceAlbum}, sourceIDs(albums[0].Sources))
	require.Empty(t, albums[0].ArtistMappings)
	allAlbums := getVisibilityJSON[response](t, base+"album?parents=true", true).Items
	require.Len(t, allAlbums, 2)
	require.Equal(t, artistOnlyAlbum, allAlbums[0].ID)
	require.Empty(t, allAlbums[0].Sources)
	require.Equal(t, primaryAlbum, allAlbums[1].ID)
	for _, group := range allAlbums {
		require.Equal(t, []int32{primaryArtist, secondArtist}, creditTargets(group))
	}

	tracks := getVisibilityJSON[response](t, base+"track", true).Items
	require.Len(t, tracks, 1)
	require.Equal(t, primaryTrack, tracks[0].ID)
	require.Equal(t, []int32{secondTrack, sourceTrack}, sourceIDs(tracks[0].Sources))
	require.Nil(t, tracks[0].AlbumMapping)
	require.Empty(t, tracks[0].ArtistMappings)
	allTracks := getVisibilityJSON[response](t, base+"track?parents=true", true).Items
	require.Len(t, allTracks, 4)
	require.Equal(t, primaryTrack, allTracks[0].ID)
	require.Equal(t, []int32{secondTrack, sourceTrack}, sourceIDs(allTracks[0].Sources))
	require.Equal(t, []int32{primaryArtist, secondArtist}, creditTargets(allTracks[0]))
	require.Equal(t, albumOnlyTrack, allTracks[1].ID)
	require.Empty(t, allTracks[1].ArtistMappings)
	require.Equal(t, bothTrack, allTracks[2].ID)
	require.Equal(t, []int32{primaryArtist, secondArtist}, creditTargets(allTracks[2]))
	require.Equal(t, artistOnlyTrack, allTracks[3].ID)
	require.Nil(t, allTracks[3].AlbumMapping)
	require.Equal(t, []int32{primaryArtist, secondArtist}, creditTargets(allTracks[3]))
	for _, group := range allTracks[1:3] {
		require.Empty(t, group.Sources)
		require.NotNil(t, group.AlbumMapping)
		require.Equal(t, sourceAlbum, group.AlbumMapping.ItemID)
		require.Equal(t, primaryAlbum, group.AlbumMapping.PrimaryID)
	}
}
