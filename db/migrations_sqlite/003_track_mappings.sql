-- +goose Up
CREATE TABLE track_mappings (
    track_id         INTEGER PRIMARY KEY REFERENCES tracks(id) ON DELETE CASCADE,
    primary_track_id INTEGER NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
    CHECK (track_id <> primary_track_id)
);

CREATE INDEX idx_track_mappings_primary ON track_mappings(primary_track_id);

CREATE VIEW mapped_listens AS
SELECT l.track_id, l.track_id AS original_track_id, l.listened_at,
       (SELECT t.duration FROM tracks t WHERE t.id = l.track_id) AS duration
FROM listens l
WHERE NOT EXISTS (SELECT 1 FROM track_mappings m WHERE m.track_id = l.track_id)
UNION ALL
SELECT m.primary_track_id, l.track_id, l.listened_at,
       (SELECT t.duration FROM tracks t WHERE t.id = l.track_id)
FROM track_mappings m
JOIN listens l ON l.track_id = m.track_id;

-- +goose Down
DROP VIEW mapped_listens;
DROP TABLE track_mappings;
