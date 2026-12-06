package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

// primaryTrackID resolves the bound track_id to the ID used by mapped_listens.
const primaryTrackID = `COALESCE((SELECT primary_track_id FROM track_mappings WHERE track_id = :track_id), :track_id)`

func (s *Sqlite) MapTrack(ctx context.Context, fromID, toID int32) error {
	if fromID <= 0 || toID <= 0 || fromID == toID {
		return db.ErrInvalidTrackMapping
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("MapTrack: BeginTx: %w", err)
	}
	defer tx.Rollback()

	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM tracks WHERE id IN (?, ?)`, fromID, toID).Scan(&count); err != nil {
		return fmt.Errorf("MapTrack: check tracks: %w", err)
	}
	if count != 2 {
		return db.ErrNotFound
	}

	if err := insertTrackMapping(ctx, tx, fromID, toID); err != nil {
		return err
	}
	return tx.Commit()
}

func insertTrackMapping(ctx context.Context, tx *sql.Tx, fromID, toID int32) error {
	// Keep each group flat, with any number of tracks pointing to one primary.
	var conflict bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM track_mappings
			WHERE primary_track_id = ?1 OR track_id = ?2
			   OR (track_id = ?1 AND primary_track_id <> ?2)
		)
	`, fromID, toID).Scan(&conflict); err != nil {
		return fmt.Errorf("MapTrack: check existing mappings: %w", err)
	}
	if conflict {
		return db.ErrTrackMappingConflict
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO track_mappings (track_id, primary_track_id) VALUES (?, ?)
		ON CONFLICT (track_id) DO NOTHING
	`, fromID, toID); err != nil {
		return fmt.Errorf("MapTrack: insert: %w", err)
	}
	return nil
}

func (s *Sqlite) UnmapTrack(ctx context.Context, fromID, toID int32) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM track_mappings WHERE track_id = ? AND primary_track_id = ?`, fromID, toID)
	return err
}

func (s *Sqlite) GetTrackMappings(ctx context.Context, id int32) ([]models.TrackMapping, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT source.id, source.title, target.id, target.title
		FROM track_mappings m
		JOIN tracks_with_title source ON source.id = m.track_id
		JOIN tracks_with_title target ON target.id = m.primary_track_id
		WHERE m.primary_track_id = `+mappedTrackID(ctx)+
		guestFilter(ctx, "m.track_id NOT IN (SELECT track_id FROM guest_hidden_tracks)")+`
		ORDER BY source.title, source.id
	`, sql.Named("track_id", id))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	mappings := make([]models.TrackMapping, 0)
	for rows.Next() {
		var m models.TrackMapping
		if err := rows.Scan(&m.TrackID, &m.TrackTitle, &m.PrimaryTrackID, &m.PrimaryTrackTitle); err != nil {
			return nil, err
		}
		mappings = append(mappings, m)
	}
	return mappings, rows.Err()
}
