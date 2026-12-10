package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/gabehf/koito/internal/db"
	"github.com/google/uuid"
)

func (s *Sqlite) CreatePrimaryItem(ctx context.Context, item db.ItemType, sourceID int32, opts db.CreatePrimaryItemOpts) ([]int32, error) {
	m, err := mappingFor(item)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	// Reserve the write lock before using metadata lookups to decide what to create.
	if _, err := tx.ExecContext(ctx, `UPDATE `+m.items+` SET id = id WHERE 0`); err != nil {
		return nil, err
	}
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM `+m.items+` WHERE id = ?)`, sourceID).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, db.ErrNotFound
	}
	var ids []int32
	switch item {
	case db.ItemArtist:
		ids, err = resolveMappingArtists(ctx, tx, opts.Artists)
	case db.ItemAlbum:
		var id int32
		id, err = resolvePrimaryAlbum(ctx, tx, sourceID, opts.NamedMappingItem)
		ids = []int32{id}
	case db.ItemTrack:
		var id int32
		id, err = resolvePrimaryTrack(ctx, tx, sourceID, opts)
		ids = []int32{id}
	}
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("%w: add at least one artist", db.ErrInvalidPrimaryItem)
	}
	for _, id := range ids {
		if err := insertMapping(ctx, tx, m, sourceID, id, item == db.ItemArtist); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return ids, nil
}

func mappingItemByMBID(ctx context.Context, tx *sql.Tx, m mappingTable, mbid uuid.UUID) (int32, error) {
	var id int32
	err := tx.QueryRowContext(ctx, `SELECT id FROM `+m.items+` WHERE musicbrainz_id = ?`, mbid.String()).Scan(&id)
	return id, err
}

func resolveMappingArtists(ctx context.Context, tx *sql.Tx, artists []db.NamedMappingItem) ([]int32, error) {
	var ids []int32
	for _, artist := range artists {
		name := strings.TrimSpace(artist.Name)
		id, err := findMappingArtist(ctx, tx, artist)
		if errors.Is(err, sql.ErrNoRows) {
			if name == "" {
				return nil, db.ErrInvalidPrimaryItem
			}
			id, err = insertArtist(ctx, tx, db.SaveArtistOpts{Name: name, MusicBrainzID: artist.MBID})
		}
		if err != nil {
			return nil, err
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func findMappingArtist(ctx context.Context, tx *sql.Tx, artist db.NamedMappingItem) (int32, error) {
	if artist.MBID != uuid.Nil {
		return mappingItemByMBID(ctx, tx, artistMapping, artist.MBID)
	}
	var id int32
	err := tx.QueryRowContext(ctx, `
		SELECT artist_id FROM artist_aliases WHERE alias = ? ORDER BY is_primary DESC, artist_id LIMIT 1
	`, strings.TrimSpace(artist.Name)).Scan(&id)
	return id, err
}

func findPrimaryAlbum(ctx context.Context, tx *sql.Tx, sourceID int32, album db.NamedMappingItem) (int32, error) {
	title := strings.TrimSpace(album.Name)
	if title == "" && album.MBID == uuid.Nil {
		return 0, db.ErrInvalidPrimaryItem
	}
	if album.MBID != uuid.Nil {
		return mappingItemByMBID(ctx, tx, albumMapping, album.MBID)
	}
	// Reuse a release with the same title and a matching primary album credit.
	var id int32
	err := tx.QueryRowContext(ctx, `
		SELECT r.id FROM releases_with_title r
		WHERE r.title = ? AND (r.id = ? OR EXISTS (
			SELECT 1 FROM artist_releases ar
			JOIN artist_releases src ON src.artist_id = ar.artist_id
			WHERE ar.release_id = r.id AND src.release_id = ?
			AND ar.is_primary = 1 AND src.is_primary = 1
		)) ORDER BY r.id LIMIT 1`, title, sourceID, sourceID).Scan(&id)
	return id, err
}

func resolvePrimaryAlbum(ctx context.Context, tx *sql.Tx, sourceID int32, album db.NamedMappingItem) (int32, error) {
	id, err := findPrimaryAlbum(ctx, tx, sourceID, album)
	if !errors.Is(err, sql.ErrNoRows) {
		return id, err
	}
	title := strings.TrimSpace(album.Name)
	if title == "" {
		return 0, db.ErrInvalidPrimaryItem
	}

	var variousArtists bool
	if err := tx.QueryRowContext(ctx, `SELECT various_artists FROM releases WHERE id = ?`, sourceID).Scan(&variousArtists); err != nil {
		return 0, err
	}
	id, err = insertAlbum(ctx, tx, db.SaveAlbumOpts{
		Title: title, MusicBrainzID: album.MBID, VariousArtists: variousArtists,
	})
	if err != nil {
		return 0, err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO artist_releases (artist_id, release_id, is_primary)
		SELECT artist_id, ?, is_primary FROM artist_releases WHERE release_id = ?`, id, sourceID)
	return id, err
}
