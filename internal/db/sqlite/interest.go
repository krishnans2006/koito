package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/gabehf/koito/internal/db"
)

// GetInterest computes evenly spaced listen counts from the first listen to the
// current second, or the latest listen if it is later.
func (s *Sqlite) GetInterest(ctx context.Context, opts db.GetInterestOpts) ([]db.InterestBucket, error) {
	if opts.Buckets <= 0 {
		return nil, errors.New("GetInterest: bucket count must be provided")
	}

	var query string
	var arg any
	switch {
	case opts.ArtistID != 0:
		query = `
			SELECT l.listened_at FROM ` + mappedListens(ctx) + ` l
			WHERE l.track_id IN ` + mappedArtistTrackIDs(ctx) + `
			ORDER BY l.listened_at`
		arg = sql.Named("artist_id", opts.ArtistID)
	case opts.AlbumID != 0:
		query = `
			SELECT l.listened_at FROM ` + mappedListens(ctx) + ` l
			JOIN mapped_tracks t ON t.id = l.track_id
			WHERE t.release_id = ` + albumMapping.boundID(ctx, true) + `
			ORDER BY l.listened_at`
		arg = sql.Named("release_id", opts.AlbumID)
	case opts.TrackID != 0:
		query = `
			SELECT listened_at FROM ` + mappedListens(ctx) + ` WHERE track_id = ` + trackMapping.boundID(ctx, true) + ` ORDER BY listened_at`
		arg = sql.Named("track_id", opts.TrackID)
	default:
		return nil, errors.New("GetInterest: artist id, album id, or track id must be provided")
	}

	rows, err := s.db.QueryContext(ctx, query, arg)
	if err != nil {
		return nil, fmt.Errorf("GetInterest: query: %w", err)
	}
	defer rows.Close()

	var timestamps []int64
	for rows.Next() {
		var t int64
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		timestamps = append(timestamps, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return bucketListens(timestamps, opts.Buckets, time.Now().Unix()), nil
}

func bucketListens(timestamps []int64, bucketCount int, now int64) []db.InterestBucket {
	if len(timestamps) == 0 {
		today := time.Unix(now, 0).UTC()
		buckets := make([]db.InterestBucket, bucketCount)
		for i := range buckets {
			buckets[i] = db.InterestBucket{
				BucketStart: today,
				BucketEnd:   today,
			}
		}
		return buckets
	}

	start := timestamps[0]
	end := max(now, timestamps[len(timestamps)-1]) + 1
	duration := end - start
	n := min(int64(bucketCount), duration)
	buckets := make([]db.InterestBucket, n)
	listenIndex, bucketStart := 0, start
	for i := range buckets {
		// Round the exclusive boundary up to the next whole second so the
		// ranges match how integer timestamps are assigned to equal intervals.
		bucketEnd := start + ((int64(i)+1)*duration+n-1)/n
		firstListenIndex := listenIndex
		for listenIndex < len(timestamps) && timestamps[listenIndex] < bucketEnd {
			listenIndex++
		}
		buckets[i] = db.InterestBucket{
			BucketStart: time.Unix(bucketStart, 0).UTC(),
			BucketEnd:   time.Unix(bucketEnd, 0).UTC(),
			ListenCount: int64(listenIndex - firstListenIndex),
		}
		bucketStart = bucketEnd
	}
	return buckets
}
