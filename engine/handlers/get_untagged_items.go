package handlers

import (
	"net/http"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/utils"
	"github.com/go-chi/chi/v5"
)

func GetUntaggedItemsHandler(store db.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		item := db.ItemType(chi.URLParam(r, "item"))
		switch item {
		case db.ItemArtist, db.ItemAlbum, db.ItemTrack:
		default:
			utils.WriteError(w, "invalid item type", http.StatusBadRequest)
			return
		}

		items, err := store.GetUntaggedItems(ctx, item, OptsFromRequest(r))
		if err != nil {
			logger.FromContext(ctx).Err(err).Msg("GetUntaggedItemsHandler: Failed to retrieve untagged items")
			utils.WriteError(w, "failed to get untagged items", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Cache-Control", "no-store")
		utils.WriteJSON(w, http.StatusOK, items)
	}
}
