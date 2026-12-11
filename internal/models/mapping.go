package models

type ItemMapping struct {
	ItemID        int32      `json:"item_id"`
	ItemTitle     string     `json:"item_title"`
	PrimaryID     int32      `json:"primary_id"`
	PrimaryTitle  string     `json:"primary_title"`
	ItemStatus    ItemStatus `json:"item_status"`
	PrimaryStatus ItemStatus `json:"primary_status"`
}

type MappingImpact struct {
	TrackCount   int64             `json:"track_count"`
	ListenCount  int64             `json:"listen_count"`
	SourceCount  int64             `json:"source_count"`
	TargetTitles []string          `json:"target_titles,omitempty"`
	MappedAway   []MappedAwayTrack `json:"mapped_away"`
}

type MappedAwayTrack struct {
	ID           int32  `json:"id"`
	Title        string `json:"title"`
	PrimaryID    int32  `json:"primary_id"`
	PrimaryTitle string `json:"primary_title"`
}
