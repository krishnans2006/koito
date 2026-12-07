package db

import "errors"

// ErrNotFound is returned by Store methods when a queried row does not exist.
var ErrNotFound = errors.New("not found")

var (
	ErrPrimaryTrackExists  = errors.New("a track with this title and credits or MusicBrainz ID already exists; select it in Map Tracks")
	ErrInvalidPrimaryTrack = errors.New("a title is required, and new artists and albums need a name")
	ErrInvalidItemMapping  = errors.New("choose two different items")
	ErrItemMappingConflict = errors.New("remove the conflicting mapping first")
)
