package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/google/uuid"
)

func (s *Sqlite) PreviewMapping(ctx context.Context, item db.ItemType, sourceID int32, opts db.PreviewMappingOpts) (*models.MappingImpact, error) {
	if sourceID <= 0 || opts.PrimaryID < 0 || (item != db.ItemAlbum && item != db.ItemArtist) {
		return nil, db.ErrInvalidItemMapping
	}
	m, _ := mappingFor(item)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	targetIDs, err := previewTargetIDs(ctx, tx, item, sourceID, opts)
	if err != nil {
		return nil, err
	}
	if len(targetIDs) == 0 {
		return nil, db.ErrInvalidPrimaryItem
	}
	for _, id := range targetIDs {
		if id == sourceID {
			return nil, db.ErrInvalidItemMapping
		}
	}
	// Zero represents a new target that has no existing credits or tracks.
	targets, err := json.Marshal(targetIDs)
	if err != nil {
		return nil, err
	}
	args := []any{sql.Named("source", sourceID), sql.Named("targets", string(targets))}
	const targetIDsSQL = `(SELECT value FROM json_each(:targets))`
	var missing, conflict bool
	allowMultiple := item == db.ItemArtist && opts.PrimaryID == 0
	err = tx.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT :source UNION ALL SELECT value FROM json_each(:targets) WHERE value <> 0
			EXCEPT SELECT id FROM `+m.items+`
		), `+m.hasSources(":source")+` OR EXISTS (
			SELECT 1 FROM json_each(:targets) target
			WHERE `+m.hasTarget("target.value")+` OR (
				NOT :allow_multiple AND `+m.hasTarget(":source")+` AND NOT EXISTS (
					SELECT 1 FROM `+m.table+` WHERE `+m.key+` = :source AND primary_`+m.key+` = target.value
				)
			)
		)`, append(args, sql.Named("allow_multiple", allowMultiple))...).Scan(&missing, &conflict)
	if err != nil {
		return nil, err
	}
	if missing {
		return nil, db.ErrNotFound
	}
	if conflict {
		return nil, db.ErrItemMappingConflict
	}

	sourceTracks := `SELECT id FROM tracks WHERE release_id = :source`
	changes := `NOT ` + m.hasTarget(":source")
	primaryAtDestination := `EXISTS (
		SELECT 1 FROM mapped_tracks WHERE id = tm.primary_track_id AND release_id IN ` + targetIDsSQL + `
	)`
	if item == db.ItemArtist {
		sourceTracks = `SELECT track_id AS id, is_primary FROM artist_tracks WHERE artist_id = :source`
		// The first mapping removes the source credit. A later split can add a
		// credit or promote an existing credit to primary.
		changes += ` OR EXISTS (
			SELECT value FROM json_each(:targets)
			EXCEPT SELECT artist_id FROM mapped_artist_tracks WHERE track_id = source.id AND is_primary >= source.is_primary
		)`
		primaryAtDestination = `NOT EXISTS (
			SELECT value FROM json_each(:targets)
			EXCEPT SELECT artist_id FROM mapped_artist_tracks WHERE track_id = tm.primary_track_id
		)`
	}

	impact := &models.MappingImpact{MappedAway: []models.MappedAwayTrack{}}
	// Resolve the affected display tracks first, then count their own and incoming listens.
	err = tx.QueryRowContext(ctx, `
		WITH affected_tracks AS (
			SELECT source.id FROM (`+sourceTracks+`) source
			WHERE NOT `+trackMapping.hasTarget("source.id")+` AND (`+changes+`)
		)
		SELECT (SELECT COUNT(*) FROM affected_tracks), COUNT(*)
		FROM listens WHERE track_id IN (
			SELECT id FROM affected_tracks
			UNION ALL
			SELECT tm.track_id FROM affected_tracks a JOIN track_mappings tm ON tm.primary_track_id = a.id
		)`, args...).Scan(&impact.TrackCount, &impact.ListenCount)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `
		WITH source_tracks AS (`+sourceTracks+`)
		SELECT source.id, source.title, primary_track.id, primary_track.title
		FROM source_tracks s JOIN track_mappings tm ON tm.track_id = s.id
		JOIN tracks_with_title source ON source.id = tm.track_id
		JOIN tracks_with_title primary_track ON primary_track.id = tm.primary_track_id
		WHERE tm.primary_track_id NOT IN (SELECT id FROM source_tracks) AND NOT (`+primaryAtDestination+`)
		ORDER BY source.title, source.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var track models.MappedAwayTrack
		if err := rows.Scan(&track.ID, &track.Title, &track.PrimaryID, &track.PrimaryTitle); err != nil {
			return nil, err
		}
		impact.MappedAway = append(impact.MappedAway, track)
	}
	return impact, rows.Err()
}

func previewTargetIDs(ctx context.Context, tx *sql.Tx, item db.ItemType, sourceID int32, opts db.PreviewMappingOpts) ([]int32, error) {
	if opts.PrimaryID != 0 {
		return []int32{opts.PrimaryID}, nil
	}
	if item == db.ItemAlbum {
		id, err := findPrimaryAlbum(ctx, tx, sourceID, opts.NamedMappingItem)
		if errors.Is(err, sql.ErrNoRows) && strings.TrimSpace(opts.Name) != "" {
			return []int32{0}, nil
		}
		if errors.Is(err, sql.ErrNoRows) {
			return nil, db.ErrInvalidPrimaryItem
		}
		return []int32{id}, err
	}
	ids := make([]int32, 0, len(opts.Artists))
	newMBIDs := make(map[uuid.UUID]bool)
	for _, artist := range opts.Artists {
		id, err := findMappingArtist(ctx, tx, artist)
		if errors.Is(err, sql.ErrNoRows) {
			if strings.TrimSpace(artist.Name) == "" && !newMBIDs[artist.MBID] {
				return nil, db.ErrInvalidPrimaryItem
			}
			if artist.MBID != uuid.Nil {
				newMBIDs[artist.MBID] = true
			}
		} else if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}
