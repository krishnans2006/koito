package models

type MaintenanceItem struct {
	ID               int32          `json:"id"`
	Title            string         `json:"title"`
	Image            ImageList      `json:"image"`
	Artists          []SimpleArtist `json:"artists,omitempty"`
	AlbumTitle       string         `json:"album_title,omitempty"`
	VariousArtists   bool           `json:"is_various_artists,omitempty"`
	HasMappedSources bool           `json:"has_mapped_sources,omitempty"`
	ItemStatus
}
