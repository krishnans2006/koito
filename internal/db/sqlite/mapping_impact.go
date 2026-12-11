package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/google/uuid"
)

func (s *Sqlite) PreviewMapping(ctx context.Context, item db.ItemType, sourceID int32, opts db.PreviewMappingOpts) (*models.MappingImpact, error) {
	if sourceID <= 0 || opts.PrimaryID < 0 {
		return nil, db.ErrInvalidItemMapping
	}
	m, err := mappingFor(item)
	if err != nil {
		return nil, err
	}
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
	// Zero represents a new target that has no existing credits or tracks.
	targets, err := json.Marshal(targetIDs)
	if err != nil {
		return nil, err
	}
	args := []any{sql.Named("source", sourceID), sql.Named("targets", string(targets))}
	const targetIDsSQL = `(SELECT value FROM json_each(:targets))`
	if err := checkMappingTargets(ctx, tx, m, sourceID, string(targets), item == db.ItemArtist && opts.PrimaryID == 0); err != nil {
		return nil, err
	}
	impact := &models.MappingImpact{MappedAway: []models.MappedAwayTrack{}}
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+m.table+" WHERE primary_"+m.key+" = ?", sourceID).
		Scan(&impact.SourceCount); err != nil {
		return nil, err
	}
	if impact.SourceCount > 0 && opts.PrimaryID == 0 {
		for i, id := range targetIDs {
			title := strings.TrimSpace(opts.Name)
			if item == db.ItemArtist {
				title = strings.TrimSpace(opts.Artists[i].Name)
			}
			if id != 0 {
				if err := tx.QueryRowContext(ctx, "SELECT "+m.title+" FROM "+m.titles+" WHERE id = ?", id).Scan(&title); err != nil {
					return nil, err
				}
			}
			if title != "" {
				impact.TargetTitles = append(impact.TargetTitles, title)
			}
		}
	}

	sourceTracks := `SELECT id FROM tracks WHERE release_id IN ` + m.groupIDs(":source")
	changes := `NOT ` + m.hasTarget(":source")
	primaryAtDestination := `EXISTS (
		SELECT 1 FROM mapped_tracks WHERE id = tm.primary_track_id AND release_id IN ` + targetIDsSQL + `
	)`
	switch item {
	case db.ItemTrack:
		sourceTracks = `SELECT :source AS id`
	case db.ItemArtist:
		sourceTracks = `SELECT track_id AS id, MAX(is_primary) AS is_primary FROM artist_tracks
			WHERE artist_id IN ` + m.groupIDs(":source") + ` GROUP BY track_id`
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
	if item == db.ItemTrack {
		impact.TrackCount += impact.SourceCount
		return impact, nil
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
	if item == db.ItemTrack {
		if opts.MBID != uuid.Nil {
			id, err := mappingItemByMBID(ctx, tx, trackMapping, opts.MBID)
			if !errors.Is(err, sql.ErrNoRows) {
				return []int32{id}, err
			}
		}
		title := strings.TrimSpace(opts.Name)
		if title == "" {
			return nil, db.ErrInvalidPrimaryItem
		}
		// A track that keeps the source album and credits can be resolved
		// without creating any catalog metadata.
		if opts.MBID == uuid.Nil && opts.Album == (db.NamedMappingItem{}) && len(opts.Artists) == 0 {
			var albumID int32
			if err := tx.QueryRowContext(ctx, "SELECT release_id FROM tracks WHERE id = ?", sourceID).Scan(&albumID); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return nil, db.ErrNotFound
				}
				return nil, err
			}
			artistIDs, err := primaryTrackArtists(ctx, tx, sourceID, nil)
			if err != nil {
				return nil, err
			}
			if len(artistIDs) == 0 {
				return nil, fmt.Errorf("%w: add at least one artist to the track", db.ErrInvalidPrimaryItem)
			}
			id, err := trackByTrackInfo(ctx, tx, title, albumID, artistIDs, true)
			if !errors.Is(err, sql.ErrNoRows) {
				return []int32{id}, err
			}
		}
		return []int32{0}, nil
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
