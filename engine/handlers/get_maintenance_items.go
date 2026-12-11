package handlers

import (
	"net/http"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/utils"
	"github.com/go-chi/chi/v5"
)

func maintenanceItemType(w http.ResponseWriter, r *http.Request) (db.ItemType, bool) {
	item := db.ItemType(chi.URLParam(r, "item"))
	switch item {
	case db.ItemArtist, db.ItemAlbum, db.ItemTrack:
		return item, true
	default:
		utils.WriteError(w, "invalid item type", http.StatusBadRequest)
		return item, false
	}
}

func GetMaintenanceItemsHandler(store db.DB, view db.MaintenanceView) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		item, ok := maintenanceItemType(w, r)
		if !ok {
			return
		}

		selectedView := view
		if view == db.MaintenanceHidden && r.URL.Query().Get("direct") == "true" {
			selectedView = db.MaintenanceDirectlyHidden
		}
		items, err := store.GetMaintenanceItems(ctx, selectedView, item, OptsFromRequest(r))
		if err != nil {
			logger.FromContext(ctx).Err(err).Str("view", string(selectedView)).Msg("GetMaintenanceItemsHandler: Failed to retrieve items")
			utils.WriteError(w, "failed to get "+string(view)+" items", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Cache-Control", "no-store")
		utils.WriteJSON(w, http.StatusOK, items)
	}
}

func GetMaintenanceMappingsHandler(store db.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		item, ok := maintenanceItemType(w, r)
		if !ok {
			return
		}

		includeParents := r.URL.Query().Get("parents") == "true"
		groups, err := store.GetMaintenanceMappings(ctx, item, includeParents, OptsFromRequest(r))
		if err != nil {
			logger.FromContext(ctx).Err(err).Msg("GetMaintenanceMappingsHandler: Failed to retrieve mapping groups")
			utils.WriteError(w, "failed to get mapping groups", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Cache-Control", "no-store")
		utils.WriteJSON(w, http.StatusOK, groups)
	}
}
