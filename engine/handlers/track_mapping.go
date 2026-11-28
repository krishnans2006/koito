package handlers

import (
	"errors"
	"net/http"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/utils"
	"github.com/google/uuid"
)

func GetTrackMappingsHandler(store db.TrackMappingStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		id, err := utils.ParseIDParam(r, "id")
		if err != nil || id <= 0 {
			utils.WriteError(w, "invalid track id", http.StatusBadRequest)
			return
		}
		mappings, err := store.GetTrackMappings(ctx, id)
		if err != nil {
			l.Err(err).Msg("GetTrackMappingsHandler: Failed to retrieve track mappings")
			utils.WriteError(w, "failed to retrieve track mappings", http.StatusInternalServerError)
			return
		}
		utils.WriteJSON(w, http.StatusOK, mappings)
	}
}

func MapTrackHandler(store db.TrackMappingStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		toID, err := utils.ParseIDParam(r, "id")
		if err != nil || toID <= 0 {
			utils.WriteError(w, "invalid primary track id", http.StatusBadRequest)
			return
		}
		body, err := utils.DecodeBody[struct {
			TrackID int32 `json:"track_id"`
		}](r)
		if err != nil {
			utils.WriteError(w, "invalid request body", http.StatusBadRequest)
			return
		}

		err = store.MapTrack(ctx, body.TrackID, toID)
		switch {
		case err == nil:
			w.WriteHeader(http.StatusNoContent)
		case errors.Is(err, db.ErrInvalidTrackMapping):
			utils.WriteError(w, err.Error(), http.StatusBadRequest)
		case errors.Is(err, db.ErrNotFound):
			utils.WriteError(w, "track not found", http.StatusNotFound)
		case errors.Is(err, db.ErrTrackMappingConflict):
			utils.WriteError(w, err.Error(), http.StatusConflict)
		default:
			l.Err(err).Msg("MapTrackHandler: Failed to map track")
			utils.WriteError(w, "failed to map track", http.StatusInternalServerError)
		}
	}
}

func UnmapTrackHandler(store db.TrackMappingStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		toID, toErr := utils.ParseIDParam(r, "id")
		fromID, fromErr := utils.ParseIDParam(r, "track_id")
		if toErr != nil || fromErr != nil || toID <= 0 || fromID <= 0 {
			utils.WriteError(w, "invalid track id", http.StatusBadRequest)
			return
		}
		if err := store.UnmapTrack(ctx, fromID, toID); err != nil {
			l.Err(err).Msg("UnmapTrackHandler: Failed to remove track mapping")
			utils.WriteError(w, "failed to remove track mapping", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func CreatePrimaryTrackHandler(store db.TrackMappingStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		sourceID, err := utils.ParseIDParam(r, "id")
		if err != nil || sourceID <= 0 {
			utils.WriteError(w, "invalid track id", http.StatusBadRequest)
			return
		}
		body, err := utils.DecodeBody[struct {
			Title   string                `json:"title"`
			MBID    uuid.UUID             `json:"mbid"`
			Album   db.NamedMappingItem   `json:"album"`
			Artists []db.NamedMappingItem `json:"artists"`
		}](r)
		if err != nil {
			utils.WriteError(w, "invalid request body or MusicBrainz ID", http.StatusBadRequest)
			return
		}
		id, err := store.CreatePrimaryTrack(ctx, sourceID, db.CreatePrimaryTrackOpts{
			Title: body.Title, RecordingMbzID: body.MBID, Album: body.Album, Artists: body.Artists,
		})
		switch {
		case err == nil:
			utils.WriteJSON(w, http.StatusCreated, struct {
				ID int32 `json:"id"`
			}{ID: id})
		case errors.Is(err, db.ErrInvalidPrimaryTrack):
			utils.WriteError(w, err.Error(), http.StatusBadRequest)
		case errors.Is(err, db.ErrNotFound):
			utils.WriteError(w, "track not found", http.StatusNotFound)
		case errors.Is(err, db.ErrPrimaryTrackExists), errors.Is(err, db.ErrTrackMappingConflict):
			utils.WriteError(w, err.Error(), http.StatusConflict)
		default:
			l.Err(err).Msg("CreatePrimaryTrackHandler: Failed to create primary track")
			utils.WriteError(w, "failed to create primary track", http.StatusInternalServerError)
		}
	}
}
