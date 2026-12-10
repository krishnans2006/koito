package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/gabehf/koito/internal/db"
)

func (s *Sqlite) CountListensRemovedByDelete(ctx context.Context, item db.ItemType, id int32) (int64, error) {
	m, err := mappingFor(item)
	if err != nil {
		return 0, err
	}
	var tracks string
	switch item {
	case db.ItemTrack:
		tracks = `SELECT :id`
	case db.ItemAlbum:
		tracks = `SELECT id FROM tracks WHERE release_id = :id`
	case db.ItemArtist:
		// Deleting the last artist credit on a release deletes that release and its tracks.
		tracks = `SELECT t.id FROM artist_releases ar JOIN tracks t ON t.release_id = ar.release_id
			WHERE ar.artist_id = :id AND NOT EXISTS (
				SELECT 1 FROM artist_releases other WHERE other.release_id = ar.release_id AND other.artist_id <> :id
			)`
	}
	var count int64
	err = s.db.QueryRowContext(ctx, `
		SELECT (SELECT COUNT(*) FROM listens WHERE track_id IN (`+tracks+`))
		FROM `+m.items+` WHERE id = :id`, sql.Named("id", id)).Scan(&count)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, db.ErrNotFound
	}
	return count, err
}
