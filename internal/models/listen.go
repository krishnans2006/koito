package models

import (
	"time"
)

// a Listen is the same thing as a 'scrobble' but i despise the word scrobble so i will not use it
type Listen struct {
	OriginalTrackID int32       `json:"original_track_id,omitempty"`
	Time            time.Time   `json:"time"`
	Track           SimpleTrack `json:"track"`
}
