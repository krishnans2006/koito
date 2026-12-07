package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/gabehf/koito/internal/db"
)

func (s *Sqlite) CountListens(ctx context.Context, timeframe db.Timeframe) (int64, error) {
	t1, t2 := db.TimeframeToTimeRange(timeframe)
	var count int64
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM `+mappedListens(ctx)+` WHERE listened_at BETWEEN ? AND ?`,
		t1.Unix(), t2.Unix()).Scan(&count)
	return count, err
}

func (s *Sqlite) CountListensToItem(ctx context.Context, opts db.TimeListenedOpts) (int64, error) {
	t1, t2 := db.TimeframeToTimeRange(opts.Timeframe)
	var count int64
	var err error
	switch {
	case opts.ArtistID > 0:
		err = s.db.QueryRowContext(ctx, `
			SELECT COUNT(*) FROM `+mappedListens(ctx)+` l
			JOIN mapped_artist_tracks at2 ON l.track_id = at2.track_id
			WHERE l.listened_at BETWEEN ? AND ? AND at2.artist_id = `+artistMapping.boundID(ctx, true),
			t1.Unix(), t2.Unix(), sql.Named("artist_id", opts.ArtistID)).Scan(&count)
	case opts.AlbumID > 0:
		err = s.db.QueryRowContext(ctx, `
			SELECT COUNT(*) FROM `+mappedListens(ctx)+` l
			JOIN mapped_tracks t ON l.track_id = t.id
			WHERE l.listened_at BETWEEN ? AND ? AND t.release_id = `+albumMapping.boundID(ctx, true),
			t1.Unix(), t2.Unix(), sql.Named("release_id", opts.AlbumID)).Scan(&count)
	case opts.TrackID > 0:
		err = s.db.QueryRowContext(ctx, `
			SELECT COUNT(*) FROM `+mappedListens(ctx)+`
			WHERE listened_at BETWEEN ? AND ? AND track_id = `+trackMapping.boundID(ctx, true),
			t1.Unix(), t2.Unix(), sql.Named("track_id", opts.TrackID)).Scan(&count)
	default:
		return 0, errors.New("CountListensToItem: an id must be provided")
	}
	if err != nil {
		return 0, fmt.Errorf("CountListensToItem: %w", err)
	}
	return count, nil
}

func (s *Sqlite) CountTimeListened(ctx context.Context, timeframe db.Timeframe) (int64, error) {
	t1, t2 := db.TimeframeToTimeRange(timeframe)
	var seconds int64
	err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(duration), 0)
		FROM `+mappedListens(ctx)+`
		WHERE listened_at BETWEEN ? AND ?`,
		t1.Unix(), t2.Unix()).Scan(&seconds)
	return seconds, err
}

func (s *Sqlite) CountTimeListenedToItem(ctx context.Context, opts db.TimeListenedOpts) (int64, error) {
	t1, t2 := db.TimeframeToTimeRange(opts.Timeframe)
	var seconds int64
	var err error
	switch {
	case opts.ArtistID > 0:
		err = s.db.QueryRowContext(ctx, `
			SELECT COALESCE(SUM(l.duration), 0)
			FROM `+mappedListens(ctx)+` l
			JOIN mapped_artist_tracks at2 ON l.track_id = at2.track_id
			WHERE l.listened_at BETWEEN ? AND ? AND at2.artist_id = `+artistMapping.boundID(ctx, true),
			t1.Unix(), t2.Unix(), sql.Named("artist_id", opts.ArtistID)).Scan(&seconds)
	case opts.AlbumID > 0:
		err = s.db.QueryRowContext(ctx, `
			SELECT COALESCE(SUM(l.duration), 0)
			FROM `+mappedListens(ctx)+` l JOIN mapped_tracks t ON l.track_id = t.id
			WHERE l.listened_at BETWEEN ? AND ? AND t.release_id = `+albumMapping.boundID(ctx, true),
			t1.Unix(), t2.Unix(), sql.Named("release_id", opts.AlbumID)).Scan(&seconds)
	case opts.TrackID > 0:
		err = s.db.QueryRowContext(ctx, `
			SELECT COALESCE(SUM(l.duration), 0)
			FROM `+mappedListens(ctx)+` l
			WHERE l.listened_at BETWEEN ? AND ? AND l.track_id = `+trackMapping.boundID(ctx, true),
			t1.Unix(), t2.Unix(), sql.Named("track_id", opts.TrackID)).Scan(&seconds)
	default:
		return 0, errors.New("CountTimeListenedToItem: an id must be provided")
	}
	if err != nil {
		return 0, fmt.Errorf("CountTimeListenedToItem: %w", err)
	}
	return seconds, nil
}
