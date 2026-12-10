package handlers

import (
	"fmt"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/memkv"
	"github.com/gabehf/koito/internal/utils"
)

type StatsResponse struct {
	ListenCount     int64   `json:"listen_count"`
	TrackCount      int64   `json:"track_count"`
	AlbumCount      int64   `json:"album_count"`
	ArtistCount     int64   `json:"artist_count"`
	MinutesListened int64   `json:"minutes_listened"`
	DaysActive      int     `json:"days_active"`
	LongestStreak   int     `json:"longest_streak"`
	AvgDailyPlays   float32 `json:"avg_daily_plays"`
	TracksPerArtist float32 `json:"tracks_per_artist"`
	AlbumsPerArtist float32 `json:"albums_per_artist"`
}

type statsStore interface {
	db.ListenStore
	db.TrackStore
	db.AlbumStore
	db.ArtistStore
}

// Mapping edits and item deletions advance the cache key even if an older
// request is still running. Deleting an item can also remove its mappings.
var statsCacheVersion atomic.Uint64

func StatsHandler(store statsStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("StatsHandler: Received request to retrieve statistics")

		tf := TimeframeFromRequest(r)
		// Only the name-free All Time Stats card includes hidden plays for guests.
		if tf.Period == db.PeriodAllTime && tf.Year == 0 && tf.Month == 0 && tf.Week == 0 &&
			tf.FromUnix == 0 && tf.ToUnix == 0 {
			ctx = db.WithFullVisibility(ctx)
		}
		cacheStats := !db.GuestVisibility(ctx)

		l.Debug().Msg("StatsHandler: Fetching statistics")

		cacheKeyString := fmt.Sprintf("stats_%d_%s_%s", statsCacheVersion.Load(), r.URL.Query().Encode(), tf.Timezone.String())

		if cacheStats {
			if value, ok := memkv.Store.Get(cacheKeyString); ok {
				if cachedStats, ok := value.(*StatsResponse); ok {
					l.Debug().Msg("StatsHandler: got stats from cache")
					utils.WriteJSON(w, http.StatusOK, cachedStats)
					return
				}
			}
		}

		l.Debug().Msg("StatsHandler: cache missed for stats")

		listens, err := store.CountListens(ctx, tf)
		if err != nil {
			l.Err(err).Msg("StatsHandler: Failed to fetch listen count")
			utils.WriteError(w, "failed to get listens: "+err.Error(), http.StatusInternalServerError)
			return
		}

		tracks, err := store.CountTracks(ctx, tf)
		if err != nil {
			l.Err(err).Msg("StatsHandler: Failed to fetch track count")
			utils.WriteError(w, "failed to get tracks: "+err.Error(), http.StatusInternalServerError)
			return
		}

		albums, err := store.CountAlbums(ctx, tf)
		if err != nil {
			l.Err(err).Msg("StatsHandler: Failed to fetch album count")
			utils.WriteError(w, "failed to get albums: "+err.Error(), http.StatusInternalServerError)
			return
		}

		artists, err := store.CountArtists(ctx, tf)
		if err != nil {
			l.Err(err).Msg("StatsHandler: Failed to fetch artist count")
			utils.WriteError(w, "failed to get artists: "+err.Error(), http.StatusInternalServerError)
			return
		}

		timeListenedS, err := store.CountTimeListened(ctx, tf)
		if err != nil {
			l.Err(err).Msg("StatsHandler: Failed to fetch time listened")
			utils.WriteError(w, "failed to get time listened: "+err.Error(), http.StatusInternalServerError)
			return
		}

		activeDays, err := store.GetActiveDays(ctx, tf.Timezone)
		if err != nil {
			l.Err(err).Msg("StatsHandler: Failed to fetch active days")
			utils.WriteError(w, "failed to get active days: "+err.Error(), http.StatusInternalServerError)
			return
		}

		longestStreak, err := store.GetLongestListenStreak(ctx, db.ListenActivityOpts{Timezone: tf.Timezone})
		if err != nil {
			l.Err(err).Msg("StatsHandler: Failed to fetch longest streak")
			utils.WriteError(w, "failed to get longest streak: "+err.Error(), http.StatusInternalServerError)
			return
		}

		l.Debug().Msg("StatsHandler: Successfully fetched statistics")

		resp := &StatsResponse{
			ListenCount:     listens,
			TrackCount:      tracks,
			AlbumCount:      albums,
			ArtistCount:     artists,
			MinutesListened: timeListenedS / 60,
			DaysActive:      activeDays,
			LongestStreak:   longestStreak,
		}

		if activeDays > 0 {
			resp.AvgDailyPlays = float32(listens) / float32(activeDays)
		}
		if artists > 0 {
			resp.TracksPerArtist = float32(tracks) / float32(artists)
			resp.AlbumsPerArtist = float32(albums) / float32(artists)
		}
		utils.WriteJSON(w, http.StatusOK, resp)

		// Filtered requests read current visibility, including items just hidden or shown.
		if cacheStats {
			memkv.Store.Set(cacheKeyString, resp, 30*time.Minute)
		}
	}
}
