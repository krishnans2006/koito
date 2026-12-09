package db

import "errors"

// ErrNotFound is returned by Store methods when a queried row does not exist.
var ErrNotFound = errors.New("not found")

var (
	ErrInvalidPrimaryItem  = errors.New("enter a name or an existing MusicBrainz ID")
	ErrInvalidItemMapping  = errors.New("choose two different items")
	ErrItemMappingConflict = errors.New("remove the conflicting mapping first")
)
