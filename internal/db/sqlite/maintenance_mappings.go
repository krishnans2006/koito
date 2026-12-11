package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

// Each relation identifies the row to display and a mapping that affects it.
type maintenanceMappingRelation struct {
	item  db.ItemType
	query string
}

func maintenanceMappingRelations(item db.ItemType, m mappingTable, includeParents bool) []maintenanceMappingRelation {
	primary := "primary_" + m.key
	relations := []maintenanceMappingRelation{{item, `SELECT ` + primary + ` AS group_id, ` +
		m.key + ` AS source_id, ` + primary + ` AS primary_id FROM ` + m.table}}
	if !includeParents || item == db.ItemArtist {
		return relations
	}

	// A mapped source's plays follow its primary's album and credits. List
	// inherited changes on the displayed item, including primaries with sources.
	credits := "artist_releases"
	if item == db.ItemTrack {
		credits = "artist_tracks"
		relations = append(relations, maintenanceMappingRelation{db.ItemAlbum, `
			SELECT t.id AS group_id, m.release_id AS source_id, m.primary_release_id AS primary_id
			FROM tracks t JOIN album_mappings m ON m.release_id = t.release_id
			WHERE NOT ` + trackMapping.hasTarget("t.id")})
	}
	return append(relations, maintenanceMappingRelation{db.ItemArtist, `
		SELECT c.` + m.key + ` AS group_id, m.artist_id AS source_id, m.primary_artist_id AS primary_id
		FROM ` + credits + ` c JOIN artist_mappings m ON m.artist_id = c.artist_id
		WHERE NOT ` + m.hasTarget("c."+m.key)})
}

func (s *Sqlite) GetMaintenanceMappings(ctx context.Context, item db.ItemType, includeParents bool, opts db.GetItemsOpts) (*db.PaginatedResponse[db.MaintenanceMappingGroup], error) {
	m, err := mappingFor(item)
	if err != nil {
		return nil, err
	}
	if opts.Limit <= 0 {
		opts.Limit = defaultItemsPerPage
	}
	relations := maintenanceMappingRelations(item, m, includeParents)
	groupQueries := make([]string, 0, len(relations))
	for _, relation := range relations {
		groupQueries = append(groupQueries, "SELECT group_id FROM ("+relation.query+")")
	}
	from := " FROM " + m.titles + " i WHERE i.id IN (" + strings.Join(groupQueries, " UNION ALL ") + ")"

	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var total int64
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*)"+from).Scan(&total); err != nil {
		return nil, fmt.Errorf("GetMaintenanceMappings: count: %w", err)
	}
	lastPage := max(1, int((total+int64(opts.Limit)-1)/int64(opts.Limit)))
	page := max(1, min(opts.Page, lastPage))
	offset := int64(page-1) * int64(opts.Limit)
	rows, err := tx.QueryContext(ctx, "SELECT i.id, i."+m.title+", "+m.hiddenStatus(ctx, "i.id")+from+
		" ORDER BY i."+m.title+" COLLATE NOCASE, i.id LIMIT ? OFFSET ?", opts.Limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	groups := make([]db.MaintenanceMappingGroup, 0, opts.Limit)
	ids := make([]int32, 0, opts.Limit)
	indexes := make(map[int32]int, opts.Limit)
	for rows.Next() {
		group := db.MaintenanceMappingGroup{Sources: []models.ItemMapping{}}
		if err := rows.Scan(&group.ID, &group.Title, &group.Status.HiddenFromGuests); err != nil {
			return nil, err
		}
		indexes[group.ID] = len(groups)
		groups = append(groups, group)
		ids = append(ids, group.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(ids) > 0 {
		pageIDs, err := json.Marshal(ids)
		if err != nil {
			return nil, err
		}
		for _, relation := range relations {
			if err := fillMaintenanceMappings(ctx, tx, item, relation, string(pageIDs), groups, indexes); err != nil {
				return nil, fmt.Errorf("GetMaintenanceMappings: %w", err)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &db.PaginatedResponse[db.MaintenanceMappingGroup]{
		Items: groups, TotalCount: total, ItemsPerPage: int32(opts.Limit),
		HasNextPage: page < lastPage, CurrentPage: int32(page),
	}, nil
}

func fillMaintenanceMappings(ctx context.Context, tx *sql.Tx, item db.ItemType, relation maintenanceMappingRelation,
	pageIDs string, groups []db.MaintenanceMappingGroup, indexes map[int32]int,
) error {
	m, err := mappingFor(relation.item)
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT e.group_id, source.id, source.`+m.title+`, target.id, target.`+m.title+`,
		       `+m.hiddenStatus(ctx, "source.id")+`, `+m.hiddenStatus(ctx, "target.id")+`
		FROM (`+relation.query+`) e
		JOIN `+m.titles+` source ON source.id = e.source_id
		JOIN `+m.titles+` target ON target.id = e.primary_id
		WHERE e.group_id IN (SELECT value FROM json_each(?))
		ORDER BY source.`+m.title+` COLLATE NOCASE, source.id, target.`+m.title+` COLLATE NOCASE, target.id`, pageIDs)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var groupID int32
		var mapping models.ItemMapping
		if err := rows.Scan(&groupID, &mapping.ItemID, &mapping.ItemTitle, &mapping.PrimaryID, &mapping.PrimaryTitle,
			&mapping.ItemStatus.HiddenFromGuests, &mapping.PrimaryStatus.HiddenFromGuests); err != nil {
			return err
		}
		group := &groups[indexes[groupID]]
		switch {
		case relation.item == item:
			group.Sources = append(group.Sources, mapping)
		case relation.item == db.ItemAlbum:
			group.AlbumMapping = &mapping
		case relation.item == db.ItemArtist:
			group.ArtistMappings = append(group.ArtistMappings, mapping)
		}
	}
	return rows.Err()
}
