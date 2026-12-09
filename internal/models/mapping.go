package models

type ItemMapping struct {
	ItemID        int32      `json:"item_id"`
	ItemTitle     string     `json:"item_title"`
	PrimaryID     int32      `json:"primary_id"`
	PrimaryTitle  string     `json:"primary_title"`
	ItemStatus    ItemStatus `json:"item_status"`
	PrimaryStatus ItemStatus `json:"primary_status"`
}
