package engine_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestUntaggedEntries(t *testing.T) {
	login(t)

	ctx := context.Background()
	save := func(t *testing.T, title string, mbid uuid.UUID) map[db.ItemType]int32 {
		t.Helper()
		artist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: title + " Artist", MusicBrainzID: mbid})
		require.NoError(t, err)
		album, err := store.SaveAlbum(ctx, db.SaveAlbumOpts{
			Title: title + " Album", MusicBrainzID: mbid, ArtistIDs: []int32{artist.ID},
		})
		require.NoError(t, err)
		track, err := store.SaveTrack(ctx, db.SaveTrackOpts{
			Title: title + " Track", RecordingMbzID: mbid, AlbumID: album.ID, ArtistIDs: []int32{artist.ID},
		})
		require.NoError(t, err)
		return map[db.ItemType]int32{db.ItemArtist: artist.ID, db.ItemAlbum: album.ID, db.ItemTrack: track.ID}
	}

	type response = db.PaginatedResponse[models.MaintenanceItem]
	for _, item := range []db.ItemType{db.ItemArtist, db.ItemAlbum, db.ItemTrack} {
		t.Run(string(item), func(t *testing.T) {
			truncateTestData(t)
			t.Cleanup(func() { truncateTestData(t) })

			taggedMBID := uuid.New()
			tagged := save(t, "Tagged", taggedMBID)[item]
			source := save(t, "Source", uuid.Nil)
			primary := save(t, "Primary", uuid.Nil)[item]
			editableItems := save(t, "Editable", uuid.Nil)
			editable := editableItems[item]
			switch item {
			case db.ItemArtist:
				require.NoError(t, store.Exec("UPDATE artists SET musicbrainz_id = ? WHERE id = ?", uuid.Nil.String(), editable))
			case db.ItemAlbum:
				require.NoError(t, store.Exec("UPDATE releases SET musicbrainz_id = '' WHERE id = ?", editable))
			}

			path := "/maintenance/untagged/" + string(item)
			visibilityRequest(t, http.MethodGet, "/apis/web/v1"+path, "", false, http.StatusUnauthorized)
			require.NoError(t, store.MapItem(ctx, item, source[item], primary))
			setHidden(t, item, editable, true)

			first := getVisibilityJSON[response](t, path+"?limit=1", true)
			require.EqualValues(t, 2, first.TotalCount)
			require.True(t, first.HasNextPage)
			require.Len(t, first.Items, 1)
			require.Equal(t, editable, first.Items[0].ID)
			require.False(t, first.Items[0].HasMappedSources)
			require.True(t, first.Items[0].HiddenFromGuests)
			if item != db.ItemArtist {
				require.Len(t, first.Items[0].Artists, 1)
				require.Equal(t, "Editable Artist", first.Items[0].Artists[0].Name)
			}
			if item == db.ItemTrack {
				require.Equal(t, "Editable Album", first.Items[0].AlbumTitle)
			}

			second := getVisibilityJSON[response](t, path+"?limit=1&page=2", true)
			require.False(t, second.HasNextPage)
			require.Len(t, second.Items, 1)
			require.Equal(t, primary, second.Items[0].ID)
			require.True(t, second.Items[0].HasMappedSources)

			// Plays from the mapped source put the primary ahead of the
			// alphabetically earlier item, including across page boundaries.
			start := time.Now().Add(-time.Minute).Truncate(time.Second)
			for i, trackID := range []int32{source[db.ItemTrack], source[db.ItemTrack], editableItems[db.ItemTrack]} {
				require.NoError(t, store.SaveListen(ctx, db.SaveListenOpts{
					TrackID: trackID, Time: start.Add(time.Duration(i) * time.Second), UserID: 1,
				}))
			}
			mostPlayed := getVisibilityJSON[response](t, path+"?limit=1", true)
			require.Len(t, mostPlayed.Items, 1)
			require.Equal(t, primary, mostPlayed.Items[0].ID)
			leastPlayed := getVisibilityJSON[response](t, path+"?limit=1&page=2", true)
			require.Len(t, leastPlayed.Items, 1)
			require.Equal(t, editable, leastPlayed.Items[0].ID)

			if item != db.ItemTrack {
				// The displayed track's own album and credits take precedence
				// over the original recording's parent mappings.
				require.NoError(t, store.MapItem(ctx, db.ItemTrack, source[db.ItemTrack], editableItems[db.ItemTrack]))
				mostPlayed := getVisibilityJSON[response](t, path+"?limit=1", true)
				require.Len(t, mostPlayed.Items, 1)
				require.Equal(t, editable, mostPlayed.Items[0].ID)
			}

			editPath := fmt.Sprintf("/apis/web/v1/%s/%d", item, primary)
			visibilityRequest(t, http.MethodPatch, editPath, fmt.Sprintf(`{"mbid":"%s"}`, uuid.Nil), true, http.StatusBadRequest)
			visibilityRequest(t, http.MethodPatch, editPath, fmt.Sprintf(`{"mbid":"%s"}`, uuid.New()), true, http.StatusNoContent)
			last := getVisibilityJSON[response](t, path+"?limit=1&page=2", true)
			require.EqualValues(t, 1, last.CurrentPage)
			require.EqualValues(t, 1, last.TotalCount)
			require.Len(t, last.Items, 1)
			require.Equal(t, editable, last.Items[0].ID)

			if item == db.ItemArtist {
				createPath := fmt.Sprintf("/apis/web/v1/artist/%d/mappings/primary", editable)
				body := fmt.Sprintf(`{"artists":[{"mbid":"%s"},{"name":"New Artist","mbid":"%s"}]}`, taggedMBID, uuid.New())
				visibilityRequest(t, http.MethodPost, createPath, body, true, http.StatusCreated)
				mappings := getVisibilityJSON[[]models.ItemMapping](t, fmt.Sprintf("/artist/%d/mappings", editable), true)
				require.Len(t, mappings, 2)
			} else {
				mapPath := fmt.Sprintf("/apis/web/v1/%s/%d/mappings", item, tagged)
				visibilityRequest(t, http.MethodPost, mapPath, fmt.Sprintf(`{"item_id":%d}`, editable), true, http.StatusNoContent)
			}
			empty := getVisibilityJSON[response](t, path, true)
			require.Empty(t, empty.Items)
			require.Zero(t, empty.TotalCount)
		})
	}
}
