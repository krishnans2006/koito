package handlers

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gabehf/koito/internal/catalog"
	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
)

type imageSourceStore struct {
	db.ImageStore
	source  string
	lookups int
}

func (s *imageSourceStore) GetImageSource(context.Context, uuid.UUID) (string, error) {
	s.lookups++
	return s.source, nil
}

func TestImageHandlerFallback(t *testing.T) {
	cacheDir := t.TempDir()
	require.NoError(t, cfg.Load(func(key string) string {
		if key == cfg.CONFIG_DIR_ENV {
			return cacheDir
		}
		return ""
	}, "test"))

	id := uuid.New()
	for _, tt := range []struct {
		name     string
		id       uuid.UUID
		source   string
		lookups  int
		logError bool
	}{
		{name: "placeholder", id: uuid.Nil},
		{name: "missing source", id: id, lookups: 1},
		{name: "blank source", id: id, source: " ", lookups: 1},
		{name: "missing upload", id: id, source: catalog.ImageSourceUserUpload, lookups: 1},
		{name: "download failure", id: id, source: "https://[", lookups: 1, logError: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			store := &imageSourceStore{source: tt.source}
			router := chi.NewRouter()
			router.Get("/image/{image_id}/{filename}", ImageHandler(store))
			var logs bytes.Buffer
			log := zerolog.New(&logs).Level(zerolog.ErrorLevel)
			req := httptest.NewRequest(http.MethodGet, "/image/"+tt.id.String()+"/128x128.webp", nil)
			res := httptest.NewRecorder()

			router.ServeHTTP(res, logger.Inject(req, &log))

			require.Equal(t, tt.lookups, store.lookups)
			require.Equal(t, http.StatusOK, res.Code)
			require.Equal(t, "image/svg+xml", res.Header().Get("Content-Type"))
			require.Equal(t, "no-store", res.Header().Get("Cache-Control"))
			require.Contains(t, res.Body.String(), `width="128"`)
			if tt.logError {
				require.Contains(t, logs.String(), "Failed to redownload missing image")
				require.Contains(t, logs.String(), tt.id.String())
			} else {
				require.Empty(t, logs.String())
			}
		})
	}
}
