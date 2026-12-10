package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"sort"

	"github.com/gabehf/koito/internal/catalog"
	"github.com/gabehf/koito/internal/models"
	"github.com/lithammer/fuzzysearch/fuzzy"
)

// fuzzyScore returns a similarity score [0, 1] between query and target using
// trigram-based matching. Scores below ~0.2 indicate poor matches.
func fuzzyScore(query, target string) float64 {
	if query == target {
		return 1.0
	}
	// fuzzy.RankMatchNormalized returns 0 if no match, positive float for match quality
	rank := fuzzy.RankMatchNormalized(query, target)
	if rank < 0 {
		return 0
	}
	return float64(rank) / float64(len(target)+1)
}

// sliceTopN deduplicates a candidate slice by highest score and returns the top N.
// The score function extracts the comparable score from each candidate.
func sliceTopN[T any](candidates []T, scoreOf func(T) float64, n int) []T {
	sort.Slice(candidates, func(i, j int) bool {
		return scoreOf(candidates[i]) > scoreOf(candidates[j])
	})
	if len(candidates) > n {
		return candidates[:n]
	}
	return candidates
}

func artistHasSearchableCredits(ctx context.Context, artistID string) string {
	artistIDs := artistMapping.groupIDs(artistID)
	return `(
			EXISTS (
				SELECT 1 FROM artist_tracks at
				WHERE at.artist_id IN ` + artistIDs + `
				AND ` + searchableTrack(ctx, "at.track_id") + `
				AND (` + trackHasActivity("at.track_id") + ` OR ` + artistMapping.hasSources(artistID) + `)
			)
			OR EXISTS (
				SELECT 1 FROM artist_releases ar
				WHERE ar.artist_id IN ` + artistIDs + `
				AND NOT EXISTS (SELECT 1 FROM album_mappings WHERE release_id = ar.release_id)
				AND ` + albumHasSearchableTracks(ctx, "ar.release_id") + `
			)
		)`
}

func (s *Sqlite) SearchArtists(ctx context.Context, q string, original bool) ([]*models.Artist, error) {
	var hasCredits string
	if !original {
		hasCredits = " AND " + artistHasSearchableCredits(ctx, "a.id")
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT a.id, awn.name, a.musicbrainz_id, a.image,
		       `+artistMapping.statusColumns(ctx, "a.id", original)+`
		FROM artist_aliases aa
		LEFT JOIN artist_mappings m ON NOT ? AND m.artist_id = aa.artist_id
		JOIN artists_with_name awn ON awn.id = COALESCE(m.primary_artist_id, aa.artist_id)
		JOIN artists a ON a.id = awn.id
		WHERE (aa.alias LIKE ? OR aa.alias LIKE ?)`+
		guestFilter(ctx, "aa.artist_id NOT IN (SELECT artist_id FROM guest_hidden_artists)")+hasCredits+`
		LIMIT 50`,
		original, q+"%", "%"+q+"%",
	)
	if err != nil {
		return nil, fmt.Errorf("SearchArtists: %w", err)
	}
	defer rows.Close()

	type candidate struct {
		artist *models.Artist
		score  float64
	}
	seen := map[int32]float64{}
	var candidates []candidate

	for rows.Next() {
		var a models.Artist
		var mbzID, image sql.NullString
		if err := rows.Scan(&a.ID, &a.Name, &mbzID, &image, &a.Mapped, &a.HiddenFromGuests, &a.Orphaned, &a.NoDisplayedTracks); err != nil {
			return nil, err
		}
		a.MbzID = parseNullableUUID(mbzID)
		a.Image = catalog.BuildImageList(parseNullableUUID(image))
		score := fuzzyScore(q, a.Name)
		if prev, ok := seen[a.ID]; !ok || score > prev {
			seen[a.ID] = score
			candidates = append(candidates, candidate{&a, score})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	top := sliceTopN(candidates, func(c candidate) float64 { return c.score }, 8)
	out := make([]*models.Artist, len(top))
	for i, c := range top {
		out[i] = c.artist
	}
	return out, nil
}

func (s *Sqlite) SearchAlbums(ctx context.Context, q string, original bool) ([]*models.Album, error) {
	var hasTracks string
	if !original {
		hasTracks = " AND " + albumHasSearchableTracks(ctx, "r.id")
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT r.id, r.title, r.musicbrainz_id, r.image, r.various_artists,
		       `+albumMapping.statusColumns(ctx, "r.id", original)+`
		FROM release_aliases ra
		LEFT JOIN album_mappings m ON NOT ? AND m.release_id = ra.release_id
		JOIN releases_with_title r ON r.id = COALESCE(m.primary_release_id, ra.release_id)
		WHERE (ra.alias LIKE ? OR ra.alias LIKE ?)`+
		guestFilter(ctx, "ra.release_id NOT IN (SELECT release_id FROM guest_hidden_albums)")+hasTracks+`
		LIMIT 50`,
		original, q+"%", "%"+q+"%",
	)
	if err != nil {
		return nil, fmt.Errorf("SearchAlbums: %w", err)
	}
	defer rows.Close()

	type candidate struct {
		album *models.Album
		score float64
	}
	seen := map[int32]float64{}
	var candidates []candidate

	for rows.Next() {
		var a models.Album
		var mbzID, image sql.NullString
		var variousArtists int
		if err := rows.Scan(&a.ID, &a.Title, &mbzID, &image, &variousArtists, &a.Mapped, &a.HiddenFromGuests, &a.Orphaned, &a.NoDisplayedTracks); err != nil {
			return nil, err
		}
		a.MbzID = parseNullableUUID(mbzID)
		a.Image = catalog.BuildImageList(parseNullableUUID(image))
		a.VariousArtists = variousArtists == 1
		score := fuzzyScore(q, a.Title)
		if prev, ok := seen[a.ID]; !ok || score > prev {
			seen[a.ID] = score
			candidates = append(candidates, candidate{&a, score})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	top := sliceTopN(candidates, func(c candidate) float64 { return c.score }, 8)
	out := make([]*models.Album, 0, len(top))
	for _, c := range top {
		artists, err := s.artistsForRelease(ctx, c.album.ID)
		if err != nil {
			return nil, err
		}
		c.album.Artists = artists
		out = append(out, c.album)
	}
	return out, nil
}

// Search uses the primary track's credits and album. Source album credits
// remain available in the editor, and tracks from mapped albums count here.
func albumHasSearchableTracks(ctx context.Context, releaseID string) string {
	return `EXISTS (
		SELECT 1 FROM tracks t
		WHERE t.release_id IN ` + albumMapping.groupIDs(releaseID) + `
		AND ` + searchableTrack(ctx, "t.id") + `
		AND (` + trackHasActivity("t.id") + ` OR ` + albumMapping.hasSources(releaseID) + `)
	)`
}

func searchableTrack(ctx context.Context, trackID string) string {
	return "NOT EXISTS (SELECT 1 FROM track_mappings WHERE track_id = " + trackID + ")" +
		guestFilter(ctx, trackMapping.visible(trackID))
}

func trackHasActivity(trackID string) string {
	return "(EXISTS (SELECT 1 FROM listens WHERE track_id = " + trackID + ") OR " +
		trackMapping.hasSources(trackID) + ")"
}
