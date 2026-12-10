package handlers

import (
	"errors"
	"net/http"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/utils"
)

func GetItemMappingsHandler(store db.ItemMappingStore, item db.ItemType) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		id, err := utils.ParseIDParam(r, "id")
		if err != nil || id <= 0 {
			utils.WriteError(w, "invalid item id", http.StatusBadRequest)
			return
		}
		mappings, err := store.GetItemMappings(ctx, item, id)
		if err != nil {
			logger.FromContext(ctx).Err(err).Msg("GetItemMappingsHandler: Failed to retrieve mappings")
			utils.WriteError(w, "failed to retrieve mappings", http.StatusInternalServerError)
			return
		}
		utils.WriteJSON(w, http.StatusOK, mappings)
	}
}

func MapItemHandler(store db.ItemMappingStore, item db.ItemType) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		toID, err := utils.ParseIDParam(r, "id")
		if err != nil || toID <= 0 {
			utils.WriteError(w, "invalid primary "+string(item)+" id", http.StatusBadRequest)
			return
		}
		body, err := utils.DecodeBody[struct {
			ItemID int32 `json:"item_id"`
		}](r)
		if err != nil {
			utils.WriteError(w, "invalid request body", http.StatusBadRequest)
			return
		}

		err = store.MapItem(ctx, item, body.ItemID, toID)
		switch {
		case err == nil:
			statsCacheVersion.Add(1)
			w.WriteHeader(http.StatusNoContent)
		case errors.Is(err, db.ErrInvalidItemMapping):
			utils.WriteError(w, err.Error(), http.StatusBadRequest)
		case errors.Is(err, db.ErrNotFound):
			utils.WriteError(w, string(item)+" not found", http.StatusNotFound)
		case errors.Is(err, db.ErrItemMappingConflict):
			utils.WriteError(w, err.Error(), http.StatusConflict)
		default:
			l.Err(err).Msgf("MapItemHandler: Failed to map %s", item)
			utils.WriteError(w, "failed to map "+string(item), http.StatusInternalServerError)
		}
	}
}

func PreviewMappingHandler(store db.ItemMappingStore, item db.ItemType) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		id, err := utils.ParseIDParam(r, "id")
		if err != nil || id <= 0 {
			utils.WriteError(w, "invalid source "+string(item)+" id", http.StatusBadRequest)
			return
		}
		opts, err := utils.DecodeBody[db.PreviewMappingOpts](r)
		if err != nil {
			utils.WriteError(w, "invalid request body or MusicBrainz ID", http.StatusBadRequest)
			return
		}
		impact, err := store.PreviewMapping(ctx, item, id, opts)
		switch {
		case err == nil:
			utils.WriteJSON(w, http.StatusOK, impact)
		case errors.Is(err, db.ErrInvalidItemMapping), errors.Is(err, db.ErrInvalidPrimaryItem):
			utils.WriteError(w, err.Error(), http.StatusBadRequest)
		case errors.Is(err, db.ErrNotFound):
			utils.WriteError(w, string(item)+" not found", http.StatusNotFound)
		case errors.Is(err, db.ErrItemMappingConflict):
			utils.WriteError(w, err.Error(), http.StatusConflict)
		default:
			logger.FromContext(ctx).Err(err).Msg("PreviewMappingHandler: Failed to preview mapping")
			utils.WriteError(w, "failed to preview mapping", http.StatusInternalServerError)
		}
	}
}

func UnmapItemHandler(store db.ItemMappingStore, item db.ItemType) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		toID, toErr := utils.ParseIDParam(r, "id")
		fromID, fromErr := utils.ParseIDParam(r, "source_id")
		if toErr != nil || fromErr != nil || toID <= 0 || fromID <= 0 {
			utils.WriteError(w, "invalid "+string(item)+" id", http.StatusBadRequest)
			return
		}
		if err := store.UnmapItem(ctx, item, fromID, toID); err != nil {
			l.Err(err).Msgf("UnmapItemHandler: Failed to remove %s mapping", item)
			utils.WriteError(w, "failed to remove "+string(item)+" mapping", http.StatusInternalServerError)
			return
		}
		statsCacheVersion.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}
}

func CreatePrimaryItemHandler(store db.ItemMappingStore, item db.ItemType) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		sourceID, err := utils.ParseIDParam(r, "id")
		if err != nil || sourceID <= 0 {
			utils.WriteError(w, "invalid "+string(item)+" id", http.StatusBadRequest)
			return
		}
		body, err := utils.DecodeBody[db.CreatePrimaryItemOpts](r)
		if err != nil {
			utils.WriteError(w, "invalid request body or MusicBrainz ID", http.StatusBadRequest)
			return
		}
		ids, err := store.CreatePrimaryItem(ctx, item, sourceID, body)
		switch {
		case err == nil:
			statsCacheVersion.Add(1)
			utils.WriteJSON(w, http.StatusCreated, struct {
				IDs []int32 `json:"ids"`
			}{IDs: ids})
		case errors.Is(err, db.ErrInvalidPrimaryItem), errors.Is(err, db.ErrInvalidItemMapping):
			utils.WriteError(w, err.Error(), http.StatusBadRequest)
		case errors.Is(err, db.ErrNotFound):
			utils.WriteError(w, string(item)+" not found", http.StatusNotFound)
		case errors.Is(err, db.ErrItemMappingConflict):
			utils.WriteError(w, err.Error(), http.StatusConflict)
		default:
			logger.FromContext(ctx).Err(err).Msg("CreatePrimaryItemHandler: Failed to create mapping targets")
			utils.WriteError(w, "failed to create primary "+string(item), http.StatusInternalServerError)
		}
	}
}
