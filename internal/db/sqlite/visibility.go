package sqlite

import (
	"context"
	"fmt"

	"github.com/gabehf/koito/internal/db"
)

func mappedListens(ctx context.Context) string {
	if db.GuestVisibility(ctx) {
		return "visible_listens"
	}
	return "mapped_listens"
}

func guestFilter(ctx context.Context, predicate string) string {
	if db.GuestVisibility(ctx) {
		return " AND " + predicate
	}
	return ""
}

func mappedTrackID(ctx context.Context) string {
	if db.GuestVisibility(ctx) {
		return "CASE WHEN :track_id NOT IN (SELECT track_id FROM guest_hidden_tracks) THEN " + primaryTrackID + " END"
	}
	return primaryTrackID
}

func (s *Sqlite) SetItemHidden(ctx context.Context, item db.ItemType, id int32, hidden bool) error {
	var items, table, key string
	switch item {
	case db.ItemArtist:
		items, table, key = "artists", "hidden_artists", "artist_id"
	case db.ItemAlbum:
		items, table, key = "releases", "hidden_albums", "release_id"
	case db.ItemTrack:
		items, table, key = "tracks", "hidden_tracks", "track_id"
	default:
		return fmt.Errorf("SetItemHidden: unsupported item type %q", item)
	}
	if !hidden {
		_, err := s.db.ExecContext(ctx, "DELETE FROM "+table+" WHERE "+key+" = ?", id)
		return err
	}

	result, err := s.db.ExecContext(ctx, "INSERT INTO "+table+" ("+key+") SELECT id FROM "+items+
		" WHERE id = ? ON CONFLICT ("+key+") DO UPDATE SET "+key+" = excluded."+key, id)
	if err != nil {
		return fmt.Errorf("SetItemHidden: %w", err)
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return db.ErrNotFound
	}
	return err
}
