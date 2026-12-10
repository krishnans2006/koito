package handlers

import (
	"errors"
	"net/http"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/utils"
)

func DeleteImpactHandler(store db.DB, item db.ItemType) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		id, err := utils.ParseIDParam(r, "id")
		if err != nil || id <= 0 {
			utils.WriteError(w, "invalid item id", http.StatusBadRequest)
			return
		}
		count, err := store.CountListensRemovedByDelete(ctx, item, id)
		if errors.Is(err, db.ErrNotFound) {
			utils.WriteError(w, string(item)+" not found", http.StatusNotFound)
			return
		}
		if err != nil {
			logger.FromContext(ctx).Err(err).Msg("DeleteImpactHandler: Failed to count scrobbles")
			utils.WriteError(w, "failed to count scrobbles", http.StatusInternalServerError)
			return
		}
		utils.WriteJSON(w, http.StatusOK, struct {
			ListenCount int64 `json:"listen_count"`
		}{ListenCount: count})
	}
}
