package models

import "github.com/google/uuid"

type Track struct {
	ID           int32          `json:"id"`
	Title        string         `json:"title"`
	Artists      []SimpleArtist `json:"artists"`
	MbzID        *uuid.UUID     `json:"musicbrainz_id"`
	ListenCount  int64          `json:"listen_count"`
	Duration     int32          `json:"duration"`
	Image        ImageList      `json:"image"`
	AlbumID      int32          `json:"album_id"`
	TimeListened int64          `json:"time_listened"`
	FirstListen  int64          `json:"first_listen"`
	AllTimeRank  int64          `json:"all_time_rank"`
	Hidden       bool           `json:"hidden,omitempty"`
}

type SimpleTrack struct {
	ID      int32          `json:"id"`
	Title   string         `json:"title"`
	Artists []SimpleArtist `json:"artists"`
	Image   ImageList      `json:"image"`
}

type TrackMapping struct {
	TrackID           int32  `json:"track_id"`
	TrackTitle        string `json:"track_title"`
	PrimaryTrackID    int32  `json:"primary_track_id"`
	PrimaryTrackTitle string `json:"primary_track_title"`
}
