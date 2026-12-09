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

func (s *Sqlite) CreatePrimaryTrack(ctx context.Context, sourceID int32, opts db.CreatePrimaryTrackOpts) (int32, error) {
	title := strings.TrimSpace(opts.Title)
	if title == "" {
		return 0, db.ErrInvalidPrimaryTrack
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("CreatePrimaryTrack: BeginTx: %w", err)
	}
	defer tx.Rollback()

	var albumID int32
	err = tx.QueryRowContext(ctx, `SELECT release_id FROM tracks WHERE id = ?`, sourceID).Scan(&albumID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, db.ErrNotFound
	}
	if err != nil {
		return 0, err
	}

	artistIDs, err := primaryTrackArtists(ctx, tx, sourceID, opts.Artists)
	if err != nil {
		return 0, err
	}
	if len(artistIDs) == 0 {
		return 0, db.ErrInvalidPrimaryTrack
	}
	if strings.TrimSpace(opts.Album.Name) != "" || opts.Album.MBID != uuid.Nil {
		albumID, err = primaryTrackAlbum(ctx, tx, artistIDs, opts.Album)
		if err != nil {
			return 0, err
		}
	}

	existingID, err := trackByTrackInfo(ctx, tx, title, albumID, artistIDs)
	if err == nil && (existingID != sourceID || opts.RecordingMbzID == uuid.Nil) {
		return 0, db.ErrPrimaryTrackExists
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if opts.RecordingMbzID != uuid.Nil {
		var exists bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM tracks WHERE musicbrainz_id = ?)`,
			opts.RecordingMbzID.String()).Scan(&exists)
		if err != nil {
			return 0, err
		}
		if exists {
			return 0, db.ErrPrimaryTrackExists
		}
	}

	// A replacement track supplies its own credits. Existing album credits
	// belong to the release, and a new release already has its own credits.
	id, err := insertTrack(ctx, tx, db.SaveTrackOpts{
		Title: title, AlbumID: albumID, ArtistIDs: artistIDs, RecordingMbzID: opts.RecordingMbzID,
	}, false)
	if err != nil {
		return 0, err
	}
	if err := insertMapping(ctx, tx, trackMapping, sourceID, id); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

func primaryTrackArtists(ctx context.Context, tx *sql.Tx, sourceID int32, artists []db.NamedMappingItem) ([]int32, error) {
	var ids []int32
	if len(artists) == 0 {
		rows, err := tx.QueryContext(ctx, `
			SELECT artist_id FROM artist_tracks WHERE track_id = ? ORDER BY is_primary DESC, artist_id
		`, sourceID)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var id int32
			if err := rows.Scan(&id); err != nil {
				return nil, err
			}
			ids = append(ids, id)
		}
		return ids, rows.Err()
	}
	for _, artist := range artists {
		name := strings.TrimSpace(artist.Name)
		var id int32
		var err error
		if artist.MBID != uuid.Nil {
			err = tx.QueryRowContext(ctx, `SELECT id FROM artists WHERE musicbrainz_id = ?`,
				artist.MBID.String()).Scan(&id)
		} else {
			err = tx.QueryRowContext(ctx, `
				SELECT artist_id FROM artist_aliases WHERE alias = ? ORDER BY is_primary DESC, artist_id LIMIT 1
			`, name).Scan(&id)
		}
		if errors.Is(err, sql.ErrNoRows) {
			if name == "" {
				return nil, db.ErrInvalidPrimaryTrack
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

func primaryTrackAlbum(ctx context.Context, tx *sql.Tx, artistIDs []int32, album db.NamedMappingItem) (int32, error) {
	title := strings.TrimSpace(album.Name)
	var id int32
	var err error
	if album.MBID != uuid.Nil {
		err = tx.QueryRowContext(ctx, `SELECT id FROM releases WHERE musicbrainz_id = ?`,
			album.MBID.String()).Scan(&id)
	} else {
		id, err = releaseByArtistAndTitles(ctx, tx, artistIDs[0], []string{title}, false)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return id, err
	}
	if title == "" {
		return 0, db.ErrInvalidPrimaryTrack
	}
	return insertAlbum(ctx, tx, db.SaveAlbumOpts{
		Title: title, ArtistIDs: artistIDs, MusicBrainzID: album.MBID,
	})
}
