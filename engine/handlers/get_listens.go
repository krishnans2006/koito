package handlers

import (
	"net/http"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/utils"
)

func GetListensHandler(store db.ListenStore) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("GetListensHandler: Received request to retrieve listens")

		opts := OptsFromRequest(r)
		if r.URL.Query().Has("date") {
			date, err := time.Parse(time.DateOnly, r.URL.Query().Get("date"))
			if err != nil {
				utils.WriteError(w, "invalid date parameter: expected YYYY-MM-DD", http.StatusBadRequest)
				return
			}
			opts.ListenDate = &date
			opts.Timeframe.Timezone = activityTimezone(opts.Timeframe.Timezone)
			w.Header().Set("Cache-Control", "no-store")
		}
		l.Debug().Msgf("GetListensHandler: Retrieving listens with options: %+v", opts)

		listens, err := store.GetListensPaginated(ctx, opts)
		if err != nil {
			l.Err(err).Msg("GetListensHandler: Failed to retrieve listens")
			utils.WriteError(w, "failed to get listens: "+err.Error(), http.StatusBadRequest)
			return
		}

		l.Debug().Msg("GetListensHandler: Successfully retrieved listens")
		utils.WriteJSON(w, http.StatusOK, listens)
	}
}
