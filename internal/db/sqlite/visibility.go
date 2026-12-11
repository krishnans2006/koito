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

func (s *Sqlite) SetItemHidden(ctx context.Context, item db.ItemType, id int32, hidden bool) error {
	m, err := mappingFor(item)
	if err != nil {
		return fmt.Errorf("SetItemHidden: %w", err)
	}
	table, key := m.directlyHidden, m.key
	if !hidden {
		_, err := s.db.ExecContext(ctx, "DELETE FROM "+table+" WHERE "+key+" = ?", id)
		return err
	}

	result, err := s.db.ExecContext(ctx, "INSERT INTO "+table+" ("+key+") SELECT id FROM "+m.items+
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
