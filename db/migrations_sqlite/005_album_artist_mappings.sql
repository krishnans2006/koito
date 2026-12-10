-- +goose Up
CREATE TABLE album_mappings (
    release_id         INTEGER PRIMARY KEY REFERENCES releases(id) ON DELETE CASCADE,
    primary_release_id INTEGER NOT NULL REFERENCES releases(id) ON DELETE CASCADE,
    CHECK (release_id <> primary_release_id)
);

CREATE TABLE artist_mappings (
    artist_id         INTEGER PRIMARY KEY REFERENCES artists(id) ON DELETE CASCADE,
    primary_artist_id INTEGER NOT NULL REFERENCES artists(id) ON DELETE CASCADE,
    CHECK (artist_id <> primary_artist_id)
);

CREATE INDEX idx_album_mappings_primary ON album_mappings(primary_release_id);
CREATE INDEX idx_artist_mappings_primary ON artist_mappings(primary_artist_id);

-- Join on the displayed track ID after resolving track mappings in mapped_listens.
CREATE VIEW mapped_tracks AS
SELECT t.id, t.release_id AS original_release_id,
       COALESCE(m.primary_release_id, t.release_id) AS release_id
FROM tracks t
LEFT JOIN album_mappings m ON m.release_id = t.release_id;

-- Multiple credits can resolve to the same artist. Keep one credit and preserve
-- its primary status so a play is counted only once for that artist.
CREATE VIEW mapped_artist_tracks AS
SELECT at.track_id, COALESCE(m.primary_artist_id, at.artist_id) AS artist_id,
       MAX(at.is_primary) AS is_primary
FROM artist_tracks at
LEFT JOIN artist_mappings m ON m.artist_id = at.artist_id
GROUP BY at.track_id, COALESCE(m.primary_artist_id, at.artist_id);

CREATE VIEW mapped_artist_releases AS
SELECT ar.release_id, COALESCE(m.primary_artist_id, ar.artist_id) AS artist_id,
       MAX(ar.is_primary) AS is_primary
FROM artist_releases ar
LEFT JOIN artist_mappings m ON m.artist_id = ar.artist_id
GROUP BY ar.release_id, COALESCE(m.primary_artist_id, ar.artist_id);

DROP VIEW visible_listens;
DROP VIEW guest_hidden_tracks;
DROP VIEW guest_hidden_albums;

-- In each group, hiding the primary hides the sources. Hiding a source
-- excludes only that source and its own contributions.
CREATE VIEW guest_hidden_artists AS
SELECT artist_id FROM hidden_artists
UNION
SELECT m.artist_id
FROM artist_mappings m
WHERE m.primary_artist_id IN (SELECT artist_id FROM hidden_artists);

CREATE VIEW guest_hidden_albums AS
WITH hidden AS (
    SELECT release_id FROM hidden_albums
    UNION
    SELECT ar.release_id
    FROM artist_releases ar
    WHERE ar.artist_id IN (SELECT artist_id FROM guest_hidden_artists)
)
SELECT release_id FROM hidden
UNION
SELECT m.release_id
FROM album_mappings m
WHERE m.primary_release_id IN (SELECT release_id FROM hidden);

CREATE VIEW guest_hidden_tracks AS
WITH hidden AS (
    SELECT track_id FROM hidden_tracks
    UNION
    SELECT id FROM tracks WHERE release_id IN (SELECT release_id FROM guest_hidden_albums)
    UNION
    SELECT track_id FROM artist_tracks WHERE artist_id IN (SELECT artist_id FROM guest_hidden_artists)
)
SELECT track_id FROM hidden
UNION
SELECT m.track_id
FROM track_mappings m
WHERE m.primary_track_id IN (SELECT track_id FROM hidden);

CREATE VIEW visible_listens AS
SELECT * FROM mapped_listens
WHERE original_track_id NOT IN (SELECT track_id FROM guest_hidden_tracks);

-- +goose Down
DROP VIEW visible_listens;
DROP VIEW guest_hidden_tracks;
DROP VIEW guest_hidden_albums;
DROP VIEW guest_hidden_artists;
DROP VIEW mapped_artist_releases;
DROP VIEW mapped_artist_tracks;
DROP VIEW mapped_tracks;
DROP TABLE artist_mappings;
DROP TABLE album_mappings;

CREATE VIEW guest_hidden_albums AS
SELECT release_id FROM hidden_albums
UNION
SELECT ar.release_id
FROM artist_releases ar
JOIN hidden_artists h ON h.artist_id = ar.artist_id;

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
