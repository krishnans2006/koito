package models

type ItemStatus struct {
	Mapped           bool `json:"mapped,omitempty"`
	HiddenFromGuests bool `json:"hidden_from_guests,omitempty"`
	Orphaned         bool `json:"orphaned,omitempty"`
}
