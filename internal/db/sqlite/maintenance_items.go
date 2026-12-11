package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/gabehf/koito/internal/catalog"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/google/uuid"
)

func (s *Sqlite) GetMaintenanceItems(ctx context.Context, view db.MaintenanceView, item db.ItemType, opts db.GetItemsOpts) (*db.PaginatedResponse[models.MaintenanceItem], error) {
	m, err := mappingFor(item)
	if err != nil {
		return nil, err
	}
	if opts.Limit <= 0 {
		opts.Limit = defaultItemsPerPage
	}

	from := " FROM " + m.titles + " i"
	var filter string
	var args []any
	hidden := m.hiddenStatus(ctx, "i.id")
	switch view {
	case db.MaintenanceUntagged:
		filter = " WHERE (i.musicbrainz_id IS NULL OR i.musicbrainz_id IN ('', ?)) AND NOT " + m.hasTarget("i.id")
		args = append(args, uuid.Nil.String())
	case db.MaintenanceHidden:
		filter = " WHERE " + hidden
	case db.MaintenanceDirectlyHidden:
		filter = " WHERE i.id IN (SELECT " + m.key + " FROM " + m.directlyHidden + ")"
	default:
		return nil, fmt.Errorf("unsupported maintenance view %q", view)
	}
	image, albumTitle, variousArtists := "i.image", "''", "0"
	trackIDs := "SELECT i.id AS id"
	switch item {
	case db.ItemArtist:
		trackIDs = "SELECT DISTINCT track_id AS id FROM artist_tracks WHERE artist_id IN " + m.groupIDs("i.id")
	case db.ItemAlbum:
		variousArtists = "i.various_artists"
		trackIDs = "SELECT id FROM tracks WHERE release_id IN " + m.groupIDs("i.id")
	case db.ItemTrack:
		from += ` JOIN mapped_tracks t ON t.id = i.id
		          LEFT JOIN releases_with_title r ON r.id = t.release_id`
		image, albumTitle = "r.image", "COALESCE(r.title, '')"
	}

	// Count and paginate over the same snapshot so the last page can be
	// adjusted when a maintenance action removes its last entry.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("GetMaintenanceItems: %w", err)
	}
	defer tx.Rollback()

	var totalCount int64
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+m.titles+" i"+filter, args...).Scan(&totalCount); err != nil {
		return nil, fmt.Errorf("GetMaintenanceItems: count: %w", err)
	}
	lastPage := max(1, int((totalCount+int64(opts.Limit)-1)/int64(opts.Limit)))
	page := max(1, min(opts.Page, lastPage))
	offset := int64(page-1) * int64(opts.Limit)

	// Count only the filtered items' plays, using the listen index for both
	// their displayed tracks and the original recordings mapped into them.
	playCount := `CASE WHEN NOT ` + m.hasTarget("i.id") + ` THEN (
		WITH displayed_tracks AS (
			SELECT t.id FROM (` + trackIDs + `) t WHERE NOT ` + trackMapping.hasTarget("t.id") + `
		)
		SELECT COUNT(*) FROM listens l WHERE l.track_id IN (
			SELECT id FROM displayed_tracks
			UNION ALL
			SELECT tm.track_id FROM displayed_tracks t JOIN track_mappings tm ON tm.primary_track_id = t.id
		)` + guestFilter(ctx, trackMapping.visible("l.track_id")) + `
	) ELSE 0 END`
	rows, err := tx.QueryContext(ctx, `
		SELECT i.id, i.`+m.title+`, `+image+`, `+albumTitle+`, `+variousArtists+`,
		       `+m.hasSources("i.id")+`, `+hidden+`, `+m.hasTarget("i.id")+
		from+filter+`
		ORDER BY `+playCount+` DESC, i.`+m.title+` COLLATE NOCASE, i.id
		LIMIT ? OFFSET ?`, append(args, opts.Limit, offset)...)
	if err != nil {
		return nil, fmt.Errorf("GetMaintenanceItems: %w", err)
	}
	defer rows.Close()

	items := make([]models.MaintenanceItem, 0, opts.Limit)
	for rows.Next() {
		var entry models.MaintenanceItem
		var imageID sql.NullString
		if err := rows.Scan(&entry.ID, &entry.Title, &imageID, &entry.AlbumTitle, &entry.VariousArtists,
			&entry.HasMappedSources, &entry.HiddenFromGuests, &entry.Mapped); err != nil {
			return nil, fmt.Errorf("GetMaintenanceItems: %w", err)
		}
		entry.Image = catalog.BuildImageList(parseNullableUUID(imageID))
		items = append(items, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetMaintenanceItems: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("GetMaintenanceItems: %w", err)
	}

	for i := range items {
		switch item {
		case db.ItemAlbum:
			items[i].Artists, err = s.artistsForRelease(ctx, items[i].ID)
		case db.ItemTrack:
			items[i].Artists, err = s.artistsForTrack(ctx, items[i].ID)
		}
		if err != nil {
			return nil, fmt.Errorf("GetMaintenanceItems: artist credits: %w", err)
		}
	}
	return &db.PaginatedResponse[models.MaintenanceItem]{
		Items:        items,
		TotalCount:   totalCount,
		ItemsPerPage: int32(opts.Limit),
		HasNextPage:  page < lastPage,
		CurrentPage:  int32(page),
	}, nil
}
