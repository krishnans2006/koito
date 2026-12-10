-- +goose Up
CREATE TEMP TABLE saved_artist_mappings AS SELECT * FROM artist_mappings;
DROP TABLE artist_mappings;
CREATE TABLE artist_mappings (
    artist_id         INTEGER NOT NULL REFERENCES artists(id) ON DELETE CASCADE,
    primary_artist_id INTEGER NOT NULL REFERENCES artists(id) ON DELETE CASCADE,
    PRIMARY KEY (artist_id, primary_artist_id),
    CHECK (artist_id <> primary_artist_id)
);
INSERT INTO artist_mappings SELECT * FROM saved_artist_mappings;
DROP TABLE saved_artist_mappings;
CREATE INDEX idx_artist_mappings_primary ON artist_mappings(primary_artist_id);

-- +goose Down
-- Downgrading requires removing extra targets first. The primary key prevents
-- silently losing mappings if a source still has several targets.
CREATE TEMP TABLE saved_artist_mappings AS SELECT * FROM artist_mappings;
DROP TABLE artist_mappings;
CREATE TABLE artist_mappings (
    artist_id         INTEGER PRIMARY KEY REFERENCES artists(id) ON DELETE CASCADE,
    primary_artist_id INTEGER NOT NULL REFERENCES artists(id) ON DELETE CASCADE,
    CHECK (artist_id <> primary_artist_id)
);
INSERT INTO artist_mappings SELECT * FROM saved_artist_mappings;
DROP TABLE saved_artist_mappings;
CREATE INDEX idx_artist_mappings_primary ON artist_mappings(primary_artist_id);
