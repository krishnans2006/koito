package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/gabehf/koito/internal/db"
)

func (s *Sqlite) GetListenActivity(ctx context.Context, opts db.ListenActivityOpts) ([]db.ListenActivityItem, error) {
	if opts.Month != 0 && opts.Year == 0 {
		return nil, errors.New("GetListenActivity: year must be specified with month")
	}
	if opts.Range == 0 {
		opts.Range = db.DefaultRange
	}

	start, end := db.ListenActivityOptsToTimes(opts)
	loc := start.Location()

	dateSQL, args := listenDateSQL(start, end)
	args = append(args, start.Unix(), end.Unix())
	var join, filter string
	switch {
	case opts.ArtistID > 0:
		filter = " AND l.track_id IN " + mappedArtistTrackIDs(ctx)
		args = append(args, sql.Named("artist_id", opts.ArtistID))
	case opts.AlbumID > 0:
		join = " JOIN mapped_tracks t ON l.track_id = t.id"
		filter = " AND t.release_id = " + albumMapping.boundID(ctx, true)
		args = append(args, sql.Named("release_id", opts.AlbumID))
	case opts.TrackID > 0:
		filter = " AND l.track_id = " + trackMapping.boundID(ctx, true)
		args = append(args, sql.Named("track_id", opts.TrackID))
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT `+dateSQL+` AS day, COUNT(*)
		FROM `+mappedListens(ctx)+` l`+join+`
		WHERE l.listened_at BETWEEN ? AND ?`+filter+`
		GROUP BY day ORDER BY day`, args...)
	if err != nil {
		return nil, fmt.Errorf("GetListenActivity: %w", err)
	}
	defer rows.Close()

	activity := make([]db.ListenActivityItem, 0)
	for rows.Next() {
		var date string
		var count int64
		if err := rows.Scan(&date, &count); err != nil {
			return nil, err
		}
		day, err := time.Parse(time.DateOnly, date)
		if err != nil {
			return nil, err
		}
		activity = append(activity, db.ListenActivityItem{
			Start:   db.LocalDayStart(day, loc),
			Listens: count,
		})
	}
	return activity, rows.Err()
}

// SQLite accepts a UTC timestamp and an offset. Apply each offset only during
// the part of the requested range where it is in effect.
func listenDateSQL(start, end time.Time) (string, []any) {
	var cases strings.Builder
	var args []any
	for {
		_, offset := start.Zone()
		_, next := start.ZoneBounds()
		if !next.After(start) || next.After(end) {
			if cases.Len() == 0 {
				return "date(l.listened_at + ?, 'unixepoch')", []any{offset}
			}
			return "date(l.listened_at + (CASE " + cases.String() + "ELSE ? END), 'unixepoch')", append(args, offset)
		}
		cases.WriteString("WHEN l.listened_at < ? THEN ? ")
		args = append(args, next.Unix(), offset)
		start = next
	}
}

func (s *Sqlite) GetListenStreak(ctx context.Context, opts db.ListenActivityOpts) (int, error) {
	loc := opts.Timezone
	if loc == nil {
		loc = time.UTC
	}

	now := time.Now().In(loc)
	endOfToday := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 999999999, loc)

	var rows *sql.Rows
	var err error

	switch {
	case opts.ArtistID > 0:
		rows, err = s.db.QueryContext(ctx, `
			SELECT (l.listened_at / 3600) * 3600 AS hour_bucket
			FROM `+mappedListens(ctx)+` l
			WHERE l.listened_at <= ? AND l.track_id IN `+mappedArtistTrackIDs(ctx)+`
			GROUP BY hour_bucket
			ORDER BY hour_bucket DESC`,
			endOfToday.Unix(), sql.Named("artist_id", opts.ArtistID),
		)
	case opts.AlbumID > 0:
		rows, err = s.db.QueryContext(ctx, `
			SELECT (l.listened_at / 3600) * 3600 AS hour_bucket
			FROM `+mappedListens(ctx)+` l
			JOIN mapped_tracks t ON l.track_id = t.id
			WHERE l.listened_at <= ? AND t.release_id = `+albumMapping.boundID(ctx, true)+`
			GROUP BY hour_bucket
			ORDER BY hour_bucket DESC`,
			endOfToday.Unix(), sql.Named("release_id", opts.AlbumID),
		)
	case opts.TrackID > 0:
		rows, err = s.db.QueryContext(ctx, `
			SELECT (listened_at / 3600) * 3600 AS hour_bucket
			FROM `+mappedListens(ctx)+`
			WHERE listened_at <= ? AND track_id = `+trackMapping.boundID(ctx, true)+`
			GROUP BY hour_bucket
			ORDER BY hour_bucket DESC`,
			endOfToday.Unix(), sql.Named("track_id", opts.TrackID),
		)
	default:
		rows, err = s.db.QueryContext(ctx, `
			SELECT (listened_at / 3600) * 3600 AS hour_bucket
			FROM `+mappedListens(ctx)+`
			WHERE listened_at <= ?
			GROUP BY hour_bucket
			ORDER BY hour_bucket DESC`,
			endOfToday.Unix(),
		)
	}
	if err != nil {
		return 0, fmt.Errorf("GetListenStreak: %w", err)
	}
	defer rows.Close()

	daySet := make(map[time.Time]struct{})
	for rows.Next() {
		var hourUnix int64
		if err := rows.Scan(&hourUnix); err != nil {
			return 0, fmt.Errorf("GetListenStreak: %w", err)
		}
		t := time.Unix(hourUnix, 0).In(loc)
		day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
		daySet[day] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	days := make([]time.Time, 0, len(daySet))
	for day := range daySet {
		days = append(days, day)
	}
	sort.Slice(days, func(i, j int) bool {
		return days[i].After(days[j])
	})

	if len(days) == 0 {
		return 0, nil
	}

	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	yesterday := today.AddDate(0, 0, -1)
	if days[0].Before(yesterday) {
		return 0, nil
	}

	streak := 0
	expected := days[0]
	for _, day := range days {
		if !day.Equal(expected) {
			break
		}
		streak++
		expected = expected.AddDate(0, 0, -1)
	}

	return streak, nil
}

func (s *Sqlite) GetActiveDays(ctx context.Context, tz *time.Location) (int, error) {

	now := time.Now()
	eodUnix := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, tz).Unix()

	rows, err := s.db.QueryContext(ctx, `
		SELECT (listened_at / 86400) * 86400 AS day_bucket,
       	COUNT(*) AS listen_count
		FROM `+mappedListens(ctx)+`
		WHERE listened_at <= ?
		GROUP BY day_bucket
		ORDER BY day_bucket DESC`, eodUnix)

	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("GetListenStreak: %w", err)
	}
	defer rows.Close()

	count := 0

	for rows.Next() {
		count++
	}

	return count, nil
}

func (s *Sqlite) GetLongestListenStreak(ctx context.Context, opts db.ListenActivityOpts) (int, error) {
	loc := opts.Timezone
	if loc == nil {
		loc = time.UTC
	}

	now := time.Now().In(loc)
	endOfToday := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 999999999, loc)

	var rows *sql.Rows
	var err error

	switch {
	case opts.ArtistID > 0:
		rows, err = s.db.QueryContext(ctx, `
			SELECT (l.listened_at / 3600) * 3600 AS hour_bucket
			FROM `+mappedListens(ctx)+` l
			WHERE l.listened_at <= ? AND l.track_id IN `+mappedArtistTrackIDs(ctx)+`
			GROUP BY hour_bucket
			ORDER BY hour_bucket DESC`,
			endOfToday.Unix(), sql.Named("artist_id", opts.ArtistID),
		)
	case opts.AlbumID > 0:
		rows, err = s.db.QueryContext(ctx, `
			SELECT (l.listened_at / 3600) * 3600 AS hour_bucket
			FROM `+mappedListens(ctx)+` l
			JOIN mapped_tracks t ON l.track_id = t.id
			WHERE l.listened_at <= ? AND t.release_id = `+albumMapping.boundID(ctx, true)+`
			GROUP BY hour_bucket
			ORDER BY hour_bucket DESC`,
			endOfToday.Unix(), sql.Named("release_id", opts.AlbumID),
		)
	case opts.TrackID > 0:
		rows, err = s.db.QueryContext(ctx, `
			SELECT (listened_at / 3600) * 3600 AS hour_bucket
			FROM `+mappedListens(ctx)+`
			WHERE listened_at <= ? AND track_id = `+trackMapping.boundID(ctx, true)+`
			GROUP BY hour_bucket
			ORDER BY hour_bucket DESC`,
			endOfToday.Unix(), sql.Named("track_id", opts.TrackID),
		)
	default:
		rows, err = s.db.QueryContext(ctx, `
			SELECT (listened_at / 3600) * 3600 AS hour_bucket
			FROM `+mappedListens(ctx)+`
			WHERE listened_at <= ?
			GROUP BY hour_bucket
			ORDER BY hour_bucket DESC`,
			endOfToday.Unix(),
		)
	}
	if err != nil {
		return 0, fmt.Errorf("GetListenStreak: %w", err)
	}
	defer rows.Close()

	daySet := make(map[time.Time]struct{})
	for rows.Next() {
		var hourUnix int64
		if err := rows.Scan(&hourUnix); err != nil {
			return 0, fmt.Errorf("GetLongestListenStreak: %w", err)
		}
		t := time.Unix(hourUnix, 0).In(loc)
		day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
		daySet[day] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	days := make([]time.Time, 0, len(daySet))
	for day := range daySet {
		days = append(days, day)
	}
	sort.Slice(days, func(i, j int) bool {
		return days[i].After(days[j])
	})

	longest := 0
	current := 0
	for i, day := range days {
		if i == 0 {
			current = 1
			continue
		}
		if days[i-1].AddDate(0, 0, -1).Equal(day) {
			current++
		} else {
			if current > longest {
				longest = current
			}
			current = 1
		}
	}
	if current > longest {
		longest = current
	}

	return longest, nil
}
