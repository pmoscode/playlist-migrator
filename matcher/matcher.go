package matcher

import (
	"strings"
	"unicode"

	"github.com/agnivade/levenshtein"
	"github.com/supersonic-app/go-subsonic/subsonic"

	"playlist-migrator/migration"
)

const fuzzyThreshold = 0.70

// Match attempts to find a corresponding song on the target server for each
// source song. The optional progress callback is called after each song.
func Match(
	songs []*subsonic.Child,
	target *subsonic.Client,
	progress func(migration.SongMatch),
) []migration.SongMatch {
	results := make([]migration.SongMatch, 0, len(songs))
	for _, s := range songs {
		m := matchOne(s, target)
		results = append(results, m)
		if progress != nil {
			progress(m)
		}
	}
	return results
}

func matchOne(src *subsonic.Child, target *subsonic.Client) migration.SongMatch {
	srcInfo := toSongInfo(src)

	query := src.Title
	if src.Artist != "" {
		query += " " + src.Artist
	}

	res, err := target.Search3(query, map[string]string{
		"songCount":   "10",
		"albumCount":  "0",
		"artistCount": "0",
	})
	if err != nil || res == nil || len(res.Song) == 0 {
		return migration.SongMatch{Source: srcInfo, Status: migration.StatusUnmatched}
	}

	best, conf := bestCandidate(src, res.Song)
	if best == nil {
		return migration.SongMatch{Source: srcInfo, Status: migration.StatusUnmatched}
	}

	tgt := toSongInfo(best)
	status := migration.StatusFuzzy
	if conf >= 1.0 {
		status = migration.StatusMatched
	}
	return migration.SongMatch{
		Source:     srcInfo,
		Target:     &tgt,
		Confidence: conf,
		Status:     status,
	}
}

func toSongInfo(c *subsonic.Child) migration.SongInfo {
	return migration.SongInfo{
		ID:       c.ID,
		Title:    c.Title,
		Artist:   c.Artist,
		Album:    c.Album,
		Duration: c.Duration,
	}
}

// bestCandidate returns the highest-scoring candidate and its score.
// Returns nil, 0 if no candidate reaches the fuzzy threshold.
func bestCandidate(src *subsonic.Child, candidates []*subsonic.Child) (*subsonic.Child, float64) {
	var best *subsonic.Child
	var bestScore float64

	for _, c := range candidates {
		s := songScore(src, c)
		if s > bestScore {
			bestScore = s
			best = c
		}
	}

	if bestScore >= fuzzyThreshold {
		return best, bestScore
	}
	return nil, 0
}

// songScore computes a 0–1 similarity between two songs.
// Returns exactly 1.0 when title, artist and album all match after normalisation.
func songScore(a, b *subsonic.Child) float64 {
	tSim := strSim(norm(a.Title), norm(b.Title))
	aSim := strSim(norm(a.Artist), norm(b.Artist))
	albSim := strSim(norm(a.Album), norm(b.Album))

	if tSim == 1.0 && aSim == 1.0 && albSim == 1.0 {
		return 1.0
	}
	// Weighted: title 50 %, artist 35 %, album 15 %
	return tSim*0.50 + aSim*0.35 + albSim*0.15
}

// strSim returns 1 – (editDistance / maxLen), clamped to [0, 1].
func strSim(a, b string) float64 {
	if a == b {
		return 1.0
	}
	if a == "" || b == "" {
		return 0.0
	}
	dist := levenshtein.ComputeDistance(a, b)
	ra, rb := []rune(a), []rune(b)
	maxLen := len(ra)
	if len(rb) > maxLen {
		maxLen = len(rb)
	}
	s := 1.0 - float64(dist)/float64(maxLen)
	if s < 0 {
		return 0
	}
	return s
}

// norm lowercases a string and collapses all non-alphanumeric runs to a
// single space, then trims leading/trailing whitespace.
func norm(s string) string {
	s = strings.ToLower(s)
	var b strings.Builder
	prevSpace := true
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			prevSpace = false
		} else if !prevSpace {
			b.WriteRune(' ')
			prevSpace = true
		}
	}
	return strings.TrimRight(b.String(), " ")
}
