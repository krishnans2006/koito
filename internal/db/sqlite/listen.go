package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/gabehf/koito/internal/catalog"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/google/uuid"
)

func (s *Sqlite) SaveListen(ctx context.Context, opts db.SaveListenOpts) error {
	if opts.TrackID == 0 {
		return errors.New("SaveListen: required parameter TrackID missing")
	}
	if opts.Time.IsZero() {
		opts.Time = time.Now()
	}
	client := ""
	if opts.Client != "" {
		client = opts.Client
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO listens (track_id, listened_at, user_id, client) VALUES (?,?,?,?)`,
		opts.TrackID, opts.Time.Unix(), opts.UserID, client,
	)
	return err
}

func (s *Sqlite) DeleteListen(ctx context.Context, trackId int32, listenedAt time.Time) error {
	if trackId == 0 {
		return errors.New("DeleteListen: required parameter 'trackId' missing")
	}
	_, err := s.db.ExecContext(ctx,
		`DELETE FROM listens WHERE track_id = ? AND listened_at = ?`,
		trackId, listenedAt.Unix(),
	)
	return err
}

// listenRow is an intermediate scan target used to decouple the main rows
// query from the per-row artistsForTrack sub-query. With MaxOpenConns(1),
// both the count query and the artistsForTrack call would deadlock if
// executed while the outer *sql.Rows is still holding the only connection.
type listenRow struct {
	listenedAt      int64
	trackID         int32
	originalTrackID int32
	title           string
	hidden          bool
}

func (s *Sqlite) GetListensPaginated(ctx context.Context, opts db.GetItemsOpts) (*db.PaginatedResponse[*models.Listen], error) {
	if opts.Limit == 0 {
		opts.Limit = defaultItemsPerPage
	}
	offset := (opts.Page - 1) * opts.Limit

	where := " WHERE l.listened_at BETWEEN ? AND ?"
	order := "DESC"
	var args []any
	if opts.ListenDate != nil {
		order = "ASC"
		date := *opts.ListenDate
		loc := opts.Timeframe.Timezone
		if loc == nil {
			loc = time.UTC
		}
		// Every IANA offset is less than one day. Use an indexed time range
		// around the date, then match its exact local date across transitions.
		start := date.Add(-24 * time.Hour).In(loc)
		end := date.Add(48*time.Hour - time.Second).In(loc)
		dateSQL, dateArgs := listenDateSQL(start, end)
		where += " AND " + dateSQL + " = ?"
		args = append([]any{start.Unix(), end.Unix()}, dateArgs...)
		args = append(args, date.Format(time.DateOnly))
	} else {
		start, end := db.TimeframeToTimeRange(opts.Timeframe)
		args = []any{start.Unix(), end.Unix()}
	}
	var join, filter string
	switch {
	case opts.TrackID > 0:
		filter = " AND l.track_id = " + trackMapping.boundID(ctx, true)
		args = append(args, sql.Named("track_id", opts.TrackID))
	case opts.AlbumID > 0:
		join = " JOIN mapped_tracks mt ON l.track_id = mt.id"
		filter = " AND mt.release_id = " + albumMapping.boundID(ctx, true)
		args = append(args, sql.Named("release_id", opts.AlbumID))
	case opts.ArtistID > 0:
		filter = " AND l.track_id IN " + mappedArtistTrackIDs(ctx)
		args = append(args, sql.Named("artist_id", opts.ArtistID))
	}
	where += filter

	var count int64
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM `+mappedListens(ctx)+` l`+join+where, args...).Scan(&count); err != nil {
		return nil, fmt.Errorf("GetListensPaginated: count: %w", err)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT l.listened_at, l.track_id, l.original_track_id, t.title, `+trackMapping.hiddenStatus(ctx, "l.original_track_id")+`
		FROM `+mappedListens(ctx)+` l
		JOIN tracks_with_title t ON l.track_id = t.id`+join+where+`
		ORDER BY l.listened_at `+order+`, l.original_track_id LIMIT ? OFFSET ?`,
		append(args, opts.Limit, offset)...,
	)
	if err != nil {
		return nil, fmt.Errorf("GetListensPaginated: %w", err)
	}

	var raw []listenRow
	for rows.Next() {
		var r listenRow
		if err := rows.Scan(&r.listenedAt, &r.trackID, &r.originalTrackID, &r.title, &r.hidden); err != nil {
			rows.Close()
			return nil, err
		}
		raw = append(raw, r)
	}
	// Explicitly close before calling artistsForTrack so the connection is free.
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	listens := make([]*models.Listen, 0, len(raw))
	for _, r := range raw {
		l := &models.Listen{
			Time: time.Unix(r.listenedAt, 0).UTC(),
			Track: models.SimpleTrack{
				ID:         r.trackID,
				Title:      r.title,
				ItemStatus: models.ItemStatus{Mapped: r.trackID != r.originalTrackID, HiddenFromGuests: r.hidden},
			},
		}
		if r.originalTrackID != r.trackID {
			l.OriginalTrackID = r.originalTrackID
		}
		l.Track.Artists, err = s.artistsForTrack(ctx, r.trackID)
		if err != nil {
			return nil, err
		}
		imgid, err := s.imageForTrack(ctx, l.Track.ID)
		if err != nil {
			return nil, err
		}
		l.Track.Image = catalog.BuildImageList(imgid)
		listens = append(listens, l)
	}

	return &db.PaginatedResponse[*models.Listen]{
		Items:        listens,
		TotalCount:   count,
		ItemsPerPage: int32(opts.Limit),
		HasNextPage:  int64(offset+len(listens)) < count,
		CurrentPage:  int32(opts.Page),
	}, nil
}

func (s *Sqlite) imageForTrack(ctx context.Context, trackId int32) (*uuid.UUID, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT r.image
		FROM releases r
		JOIN mapped_tracks t ON r.id = t.release_id
		WHERE t.id = ? AND r.image IS NOT NULL`,
		trackId,
	)
	var imageid *uuid.UUID
	err := row.Scan(&imageid)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("imageForTrack: %w", err)
	}
	return imageid, nil
}

func (s *Sqlite) GetFirstListenUnix(ctx context.Context) (int64, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT listened_at FROM `+mappedListens(ctx)+` ORDER BY listened_at ASC LIMIT 1`)
	var unix int64
	err := row.Scan(&unix)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, db.ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("GetFirstListenUnix: %w", err)
	}

	return unix, nil
}
