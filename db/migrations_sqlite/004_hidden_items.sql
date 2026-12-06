-- +goose Up
CREATE TABLE hidden_artists (
    artist_id INTEGER PRIMARY KEY REFERENCES artists(id) ON DELETE CASCADE
);

CREATE TABLE hidden_albums (
    release_id INTEGER PRIMARY KEY REFERENCES releases(id) ON DELETE CASCADE
);

CREATE TABLE hidden_tracks (
    track_id INTEGER PRIMARY KEY REFERENCES tracks(id) ON DELETE CASCADE
);

CREATE VIEW guest_hidden_albums AS
SELECT release_id FROM hidden_albums
UNION
SELECT ar.release_id
FROM artist_releases ar
JOIN hidden_artists h ON h.artist_id = ar.artist_id;

-- A mapped source is hidden if either it or its primary is hidden.
CREATE VIEW guest_hidden_tracks AS
WITH hidden AS (
    SELECT track_id FROM hidden_tracks
    UNION
    SELECT t.id FROM tracks t JOIN guest_hidden_albums h ON h.release_id = t.release_id
    UNION
    SELECT at.track_id FROM artist_tracks at JOIN hidden_artists h ON h.artist_id = at.artist_id
)
SELECT track_id FROM hidden
UNION
SELECT m.track_id
FROM track_mappings m
JOIN hidden h ON h.track_id = m.primary_track_id;

CREATE VIEW visible_listens AS
SELECT * FROM mapped_listens
WHERE original_track_id NOT IN (SELECT track_id FROM guest_hidden_tracks);

-- +goose Down
DROP VIEW visible_listens;
DROP VIEW guest_hidden_tracks;
DROP VIEW guest_hidden_albums;
DROP TABLE hidden_tracks;
DROP TABLE hidden_albums;
DROP TABLE hidden_artists;
