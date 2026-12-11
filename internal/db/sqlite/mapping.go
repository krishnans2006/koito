package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

type mappingTable struct {
	items, table, key      string
	titles, title          string
	hidden, directlyHidden string
}

var (
	trackMapping = mappingTable{
		items: "tracks", table: "track_mappings", key: "track_id",
		titles: "tracks_with_title", title: "title", hidden: "guest_hidden_tracks", directlyHidden: "hidden_tracks",
	}
	albumMapping = mappingTable{
		items: "releases", table: "album_mappings", key: "release_id",
		titles: "releases_with_title", title: "title", hidden: "guest_hidden_albums", directlyHidden: "hidden_albums",
	}
	artistMapping = mappingTable{
		items: "artists", table: "artist_mappings", key: "artist_id",
		titles: "artists_with_name", title: "name", hidden: "guest_hidden_artists", directlyHidden: "hidden_artists",
	}
)

func mappingFor(item db.ItemType) (mappingTable, error) {
	switch item {
	case db.ItemTrack:
		return trackMapping, nil
	case db.ItemAlbum:
		return albumMapping, nil
	case db.ItemArtist:
		return artistMapping, nil
	default:
		return mappingTable{}, fmt.Errorf("unsupported mapping type %q", item)
	}
}

func (m mappingTable) visible(id string) string {
	return id + " NOT IN (SELECT " + m.key + " FROM " + m.hidden + ")"
}

func (m mappingTable) groupIDs(primaryID string) string {
	return "(SELECT " + primaryID + " UNION ALL SELECT " + m.key +
		" FROM " + m.table + " WHERE primary_" + m.key + " = " + primaryID + ")"
}

func (m mappingTable) hasSources(primaryID string) string {
	return "EXISTS (SELECT 1 FROM " + m.table + " WHERE primary_" + m.key + " = " + primaryID + ")"
}

func (m mappingTable) hasTarget(id string) string {
	return "EXISTS (SELECT 1 FROM " + m.table + " WHERE " + m.key + " = " + id + ")"
}

func (m mappingTable) hiddenStatus(ctx context.Context, id string) string {
	if db.GuestVisibility(ctx) {
		return "0"
	}
	return id + " IN (SELECT " + m.key + " FROM " + m.hidden + ")"
}

func (m mappingTable) statusColumns(ctx context.Context, id string, checkOrphaned bool) string {
	mapped := m.hasTarget(id)
	orphaned := "0"
	noDisplayedTracks := "0"
	// A guest's filtered history cannot establish that a catalog item is unused.
	if checkOrphaned && !db.GuestVisibility(ctx) {
		var used, searchable string
		switch m {
		case trackMapping:
			used = trackHasActivity(id)
		case albumMapping:
			used = m.hasSources(id) + " OR EXISTS (SELECT 1 FROM tracks WHERE release_id = " + id + ")"
			searchable = albumHasSearchableTracks(ctx, id)
		case artistMapping:
			used = m.hasSources(id) + " OR EXISTS (SELECT 1 FROM artist_tracks WHERE artist_id = " + id + ")" +
				" OR EXISTS (SELECT 1 FROM artist_releases WHERE artist_id = " + id + ")"
			searchable = artistHasSearchableCredits(ctx, id)
		}
		orphaned = "NOT (" + mapped + " OR " + used + ")"
		if searchable != "" {
			noDisplayedTracks = "NOT " + mapped + " AND (" + used + ") AND NOT " + searchable
		}
	}
	return mapped + ", " + m.hiddenStatus(ctx, id) + ", " + orphaned + ", " + noDisplayedTracks
}

// boundID resolves the named ID parameter for a read, including the visibility
// of the requested source when it differs from the primary.
func (m mappingTable) boundID(ctx context.Context, resolve bool) string {
	id := ":" + m.key
	result := id
	if resolve {
		primary := "primary_" + m.key
		result = "COALESCE((SELECT " + primary + " FROM " + m.table + " WHERE " + m.key + " = " + id +
			" ORDER BY " + primary + " LIMIT 1), " + id + ")"
	}
	if db.GuestVisibility(ctx) {
		result = "CASE WHEN " + m.visible(id) + " THEN " + result + " END"
	}
	return result
}

func (s *Sqlite) MapItem(ctx context.Context, item db.ItemType, fromID, toID int32) error {
	m, err := mappingFor(item)
	if err != nil {
		return err
	}
	if fromID <= 0 || toID <= 0 || fromID == toID {
		return db.ErrInvalidItemMapping
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("MapItem: BeginTx: %w", err)
	}
	defer tx.Rollback()

	// Acquire the write lock before checking and moving existing mappings.
	if _, err := tx.ExecContext(ctx, "UPDATE "+m.items+" SET id = id WHERE 0"); err != nil {
		return err
	}
	if err := mapItemGroup(ctx, tx, m, fromID, []int32{toID}, false); err != nil {
		return err
	}
	return tx.Commit()
}

// mapItemGroup moves incoming mappings before making their old primary a source.
// The caller holds the write lock so the group stays flat throughout the change.
func mapItemGroup(ctx context.Context, tx *sql.Tx, m mappingTable, sourceID int32, targetIDs []int32, allowMultiple bool) error {
	targets, err := json.Marshal(targetIDs)
	if err != nil {
		return err
	}
	if err := checkMappingTargets(ctx, tx, m, sourceID, string(targets), allowMultiple); err != nil {
		return err
	}

	primaryKey := "primary_" + m.key
	rows, err := tx.QueryContext(ctx, "DELETE FROM "+m.table+" WHERE "+primaryKey+" = ? RETURNING "+m.key, sourceID)
	if err != nil {
		return fmt.Errorf("MapItem: detach incoming mappings: %w", err)
	}
	defer rows.Close()
	sourceIDs := []int32{sourceID}
	for rows.Next() {
		var id int32
		if err := rows.Scan(&id); err != nil {
			return err
		}
		sourceIDs = append(sourceIDs, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	sources, err := json.Marshal(sourceIDs)
	if err != nil {
		return err
	}
	// Artist sources can already have some of the new credits. Keep their
	// other mappings and skip any links that already exist.
	_, err = tx.ExecContext(ctx, `
		INSERT INTO `+m.table+` (`+m.key+`, `+primaryKey+`)
		SELECT source.value, target.value
		FROM json_each(?) source CROSS JOIN json_each(?) target
		WHERE true
		ON CONFLICT DO NOTHING
	`, string(sources), string(targets))
	if err != nil {
		return fmt.Errorf("MapItem: insert: %w", err)
	}
	return nil
}

func checkMappingTargets(ctx context.Context, tx *sql.Tx, m mappingTable, sourceID int32, targets string, allowMultiple bool) error {
	var self, missing, conflict bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM json_each(:targets) WHERE value = :source),
		       EXISTS (
			SELECT :source UNION ALL SELECT value FROM json_each(:targets) WHERE value <> 0
			EXCEPT SELECT id FROM `+m.items+`
		), EXISTS (
			SELECT 1 FROM json_each(:targets) target
			WHERE `+m.hasTarget("target.value")+` OR (
				NOT :allow_multiple AND `+m.hasTarget(":source")+` AND NOT EXISTS (
					SELECT 1 FROM `+m.table+` WHERE `+m.key+` = :source AND primary_`+m.key+` = target.value
				)
			)
		)`, sql.Named("source", sourceID), sql.Named("targets", targets), sql.Named("allow_multiple", allowMultiple)).
		Scan(&self, &missing, &conflict); err != nil {
		return err
	}
	switch {
	case self:
		return db.ErrInvalidItemMapping
	case missing:
		return db.ErrNotFound
	case conflict:
		return db.ErrItemMappingConflict
	default:
		return nil
	}
}

func checkMergeMappings(ctx context.Context, tx *sql.Tx, m mappingTable, fromID, toID int32) error {
	var mapped bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM `+m.table+`
		               WHERE `+m.key+` IN (?1, ?2) OR primary_`+m.key+` = ?1)
	`, fromID, toID).Scan(&mapped); err != nil {
		return err
	}
	if mapped {
		return db.ErrItemMappingConflict
	}
	return nil
}

func (s *Sqlite) UnmapItem(ctx context.Context, item db.ItemType, fromID, toID int32) error {
	m, err := mappingFor(item)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, "DELETE FROM "+m.table+" WHERE "+m.key+" = ? AND primary_"+m.key+" = ?", fromID, toID)
	return err
}

func (s *Sqlite) GetItemMappings(ctx context.Context, item db.ItemType, id int32) ([]models.ItemMapping, error) {
	m, err := mappingFor(item)
	if err != nil {
		return nil, err
	}
	targets := "target.id = " + m.boundID(ctx, true)
	if item == db.ItemArtist {
		targets = `target.id IN (SELECT :artist_id UNION ALL
			SELECT primary_artist_id FROM artist_mappings WHERE artist_id = :artist_id)` +
			guestFilter(ctx, m.visible(":artist_id"))
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT source.id, source.`+m.title+`, target.id, target.`+m.title+`,
		       `+m.hiddenStatus(ctx, "source.id")+`, `+m.hiddenStatus(ctx, "target.id")+`
		FROM `+m.table+` m
		JOIN `+m.titles+` source ON source.id = m.`+m.key+`
		JOIN `+m.titles+` target ON target.id = m.primary_`+m.key+`
		WHERE `+targets+guestFilter(ctx, m.visible("source.id"))+`
		ORDER BY source.`+m.title+`, source.id, target.`+m.title+`, target.id
	`, sql.Named(m.key, id))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	mappings := make([]models.ItemMapping, 0)
	for rows.Next() {
		var m models.ItemMapping
		if err := rows.Scan(&m.ItemID, &m.ItemTitle, &m.PrimaryID, &m.PrimaryTitle, &m.ItemStatus.HiddenFromGuests, &m.PrimaryStatus.HiddenFromGuests); err != nil {
			return nil, err
		}
		m.ItemStatus.Mapped = true
		mappings = append(mappings, m)
	}
	return mappings, rows.Err()
}
