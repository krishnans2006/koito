package engine_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/stretchr/testify/require"
)

func TestMovePrimaryMappings(t *testing.T) {
	login(t)
	ctx := context.Background()

	for _, item := range []db.ItemType{db.ItemArtist, db.ItemAlbum, db.ItemTrack} {
		t.Run(string(item), func(t *testing.T) {
			truncateTestData(t)
			t.Cleanup(func() { truncateTestData(t) })

			save := func(name string, play bool) int32 {
				t.Helper()
				artist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: name})
				require.NoError(t, err)
				album, err := store.SaveAlbum(ctx, db.SaveAlbumOpts{Title: name, ArtistIDs: []int32{artist.ID}})
				require.NoError(t, err)
				track, err := store.SaveTrack(ctx, db.SaveTrackOpts{Title: name, AlbumID: album.ID, ArtistIDs: []int32{artist.ID}})
				require.NoError(t, err)
				if play {
					require.NoError(t, store.SaveListen(ctx, db.SaveListenOpts{TrackID: track.ID, UserID: 1}))
				}
				return map[db.ItemType]int32{db.ItemArtist: artist.ID, db.ItemAlbum: album.ID, db.ItemTrack: track.ID}[item]
			}

			old := save("Old primary", true)
			incoming := save("Version one", true)
			second := save("Version two", true)
			target := save("Existing primary", false)
			var other int32
			if item == db.ItemArtist {
				other = save("Other credit", false)
				_, err := store.CreatePrimaryItem(ctx, item, incoming, db.CreatePrimaryItemOpts{
					Artists: []db.NamedMappingItem{{Name: "Old primary"}, {Name: "Existing primary"}, {Name: "Other credit"}},
				})
				require.NoError(t, err)
			} else {
				require.NoError(t, store.MapItem(ctx, item, incoming, old))
			}
			require.NoError(t, store.MapItem(ctx, item, second, old))

			path := func(id int32) string {
				return fmt.Sprintf("/apis/web/v1/%s/%d/mappings", item, id)
			}
			preview := func(id int32, body string) models.MappingImpact {
				t.Helper()
				raw := visibilityRequest(t, http.MethodPost, path(id)+"/preview", body, true, http.StatusOK)
				var impact models.MappingImpact
				require.NoError(t, json.Unmarshal([]byte(raw), &impact))
				return impact
			}
			assertIncoming := func(id int32, expected ...int32) {
				t.Helper()
				mappings, err := store.GetItemMappings(ctx, item, id)
				require.NoError(t, err)
				var sources []int32
				for _, mapping := range mappings {
					if mapping.PrimaryID == id {
						sources = append(sources, mapping.ItemID)
					}
				}
				require.ElementsMatch(t, expected, sources)
			}

			body := fmt.Sprintf(`{"primary_id":%d}`, target)
			impact := preview(old, body)
			require.EqualValues(t, 2, impact.SourceCount)
			require.EqualValues(t, 3, impact.TrackCount)
			require.EqualValues(t, 3, impact.ListenCount)
			assertIncoming(old, incoming, second)
			visibilityRequest(t, http.MethodPost, path(incoming), fmt.Sprintf(`{"item_id":%d}`, old), true, http.StatusConflict)
			if item == db.ItemTrack {
				visibilityRequest(t, http.MethodPost, path(old)+"/preview", `{"name":"Old primary"}`, true, http.StatusBadRequest)
			}
			assertIncoming(old, incoming, second)

			body = fmt.Sprintf(`{"item_id":%d}`, old)
			visibilityRequest(t, http.MethodPost, path(target), body, true, http.StatusNoContent)
			visibilityRequest(t, http.MethodPost, path(target), body, true, http.StatusNoContent)
			assertIncoming(old)
			assertIncoming(target, incoming, second, old)
			if other > 0 {
				assertIncoming(other, incoming)
			}

			body = `{"name":"Replacement"}`
			titles := []string{"Replacement"}
			if item == db.ItemArtist {
				body = `{"artists":[{"name":"Replacement"},{"name":"Other credit"}]}`
				titles = append(titles, "Other credit")
			}
			impact = preview(target, body)
			require.EqualValues(t, 3, impact.SourceCount)
			require.EqualValues(t, 3, impact.ListenCount)
			require.Equal(t, titles, impact.TargetTitles)
			raw := visibilityRequest(t, http.MethodPost, path(target)+"/primary", body, true, http.StatusCreated)
			var result struct {
				IDs []int32 `json:"ids"`
			}
			require.NoError(t, json.Unmarshal([]byte(raw), &result))
			require.Len(t, result.IDs, len(titles))
			assertIncoming(target)
			for _, id := range result.IDs {
				assertIncoming(id, incoming, second, old, target)
			}
		})
	}
}
