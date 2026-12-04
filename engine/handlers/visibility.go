package handlers

import (
	"errors"
	"net/http"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/utils"
)

func SetItemHiddenHandler(store db.VisibilityStore, item db.ItemType) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		id, err := utils.ParseIDParam(r, "id")
		if err != nil || id <= 0 {
			utils.WriteError(w, "invalid item id", http.StatusBadRequest)
			return
		}

		body, err := utils.DecodeBody[struct {
			Hidden *bool `json:"hidden"`
		}](r)
		if err != nil || body.Hidden == nil {
			utils.WriteError(w, "hidden must be provided", http.StatusBadRequest)
			return
		}
		if err := store.SetItemHidden(ctx, item, id, *body.Hidden); err != nil {
			if errors.Is(err, db.ErrNotFound) {
				utils.WriteError(w, "item not found", http.StatusNotFound)
				return
			}
			logger.FromContext(ctx).Err(err).Msg("SetItemHiddenHandler: Failed to update visibility")
			utils.WriteError(w, "failed to update visibility", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
