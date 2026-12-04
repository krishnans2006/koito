package db

import "context"

type ItemType string

const (
	ItemArtist ItemType = "artist"
	ItemAlbum  ItemType = "album"
	ItemTrack  ItemType = "track"
)

type VisibilityStore interface {
	SetItemHidden(ctx context.Context, item ItemType, id int32, hidden bool) error
}

type guestVisibilityKey struct{}

// WithGuestVisibility limits catalog and listen reads to what a guest can see.
func WithGuestVisibility(ctx context.Context) context.Context {
	return context.WithValue(ctx, guestVisibilityKey{}, true)
}

// WithFullVisibility restores the full catalog for name-free lifetime totals.
func WithFullVisibility(ctx context.Context) context.Context {
	return context.WithValue(ctx, guestVisibilityKey{}, false)
}

func GuestVisibility(ctx context.Context) bool {
	guest, _ := ctx.Value(guestVisibilityKey{}).(bool)
	return guest
}
