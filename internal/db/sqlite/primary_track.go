package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/gabehf/koito/internal/db"
	"github.com/google/uuid"
)

func resolvePrimaryTrack(ctx context.Context, tx *sql.Tx, sourceID int32, opts db.CreatePrimaryItemOpts) (int32, error) {
	if opts.MBID != uuid.Nil {
		id, err := mappingItemByMBID(ctx, tx, trackMapping, opts.MBID)
		if !errors.Is(err, sql.ErrNoRows) {
			return id, err
		}
	}
	title := strings.TrimSpace(opts.Name)
	if title == "" {
		return 0, db.ErrInvalidPrimaryItem
	}

	var albumID int32
	if err := tx.QueryRowContext(ctx, `SELECT release_id FROM tracks WHERE id = ?`, sourceID).Scan(&albumID); err != nil {
		return 0, err
	}
	artistIDs, err := primaryTrackArtists(ctx, tx, sourceID, opts.Artists)
	if err != nil {
		return 0, err
	}
	if len(artistIDs) == 0 {
		return 0, fmt.Errorf("%w: add at least one artist to the track", db.ErrInvalidPrimaryItem)
	}
	if strings.TrimSpace(opts.Album.Name) != "" || opts.Album.MBID != uuid.Nil {
		albumID, err = primaryTrackAlbum(ctx, tx, artistIDs, opts.Album)
		if err != nil {
			return 0, err
		}
	}

	if opts.MBID == uuid.Nil {
		id, err := trackByTrackInfo(ctx, tx, title, albumID, artistIDs, true)
		if !errors.Is(err, sql.ErrNoRows) {
			return id, err
		}
	}
	// Credits for a replacement track belong to the track and any newly created album.
	return insertTrack(ctx, tx, db.SaveTrackOpts{
		Title: title, AlbumID: albumID, ArtistIDs: artistIDs, RecordingMbzID: opts.MBID,
	}, false)
}

func primaryTrackArtists(ctx context.Context, tx *sql.Tx, sourceID int32, artists []db.NamedMappingItem) ([]int32, error) {
	if len(artists) > 0 {
		return resolveMappingArtists(ctx, tx, artists)
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT artist_id FROM artist_tracks WHERE track_id = ? ORDER BY is_primary DESC, artist_id
	`, sourceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int32
	for rows.Next() {
		var id int32
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func primaryTrackAlbum(ctx context.Context, tx *sql.Tx, artistIDs []int32, album db.NamedMappingItem) (int32, error) {
	title := strings.TrimSpace(album.Name)
	var id int32
	var err error
	if album.MBID != uuid.Nil {
		id, err = mappingItemByMBID(ctx, tx, albumMapping, album.MBID)
	} else {
		id, err = releaseByArtistAndTitles(ctx, tx, artistIDs[0], []string{title}, false)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return id, err
	}
	if title == "" {
		return 0, db.ErrInvalidPrimaryItem
	}
	return insertAlbum(ctx, tx, db.SaveAlbumOpts{
		Title: title, ArtistIDs: artistIDs, MusicBrainzID: album.MBID,
	})
}
