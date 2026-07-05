package matcher

import (
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/agnivade/levenshtein"
	"github.com/supersonic-app/go-subsonic/subsonic"
	xnorm "golang.org/x/text/unicode/norm"

	"github.com/pmoscode/playlist-migrator/migration"
)

const fuzzyThreshold = 0.70

// reAnnotation matches common version/live/remix annotations inside
// parentheses or square brackets.  Only strips content that begins with a
// recognised keyword so that legitimate titles like "(What's the Story)
// Morning Glory?" are preserved.
var reAnnotation = regexp.MustCompile(
	`(?i)\s*[\(\[]\s*` +
		`(remaster(ed)?` +
		`|live(\s+at\b[^)\]]*)?` +
		`|feat(uring)?\.?\s[^)\]]*` +
		`|ft\.?\s[^)\]]*` +
		`|(bonus|hidden)\s+track` +
		`|radio\s+edit` +
		`|single\s+version` +
		`|album\s+version` +
		`|deluxe(\s+(edition|version))?` +
		`|explicit(\s+(version|content))?` +
		`|acoustic(\s+version)?` +
		`|instrumental` +
		`|demo` +
		`|extended(\s+(mix|version))?` +
		`|original(\s+mix)?` +
		`|\d{4}\s+(remaster(ed)?|version|edition)` +
		`)` +
		`[^)\]]*[\)\]]`,
)

// reTrackPrefix matches leading track numbers like "01 - ", "1. ", "01. ".
var reTrackPrefix = regexp.MustCompile(`^\d+[\s.\-]+`)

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

// songScore computes a 0–1 similarity score between two songs using:
//   - Full normalisation (annotation stripping + article removal)
//   - Token-set comparison (order-invariant)
//   - Duration penalty for large timing differences
//   - Path/filename stem as a tie-breaker bonus
func songScore(a, b *subsonic.Child) float64 {
	titleA, titleB := normFull(a.Title), normFull(b.Title)
	artistA, artistB := normFull(a.Artist), normFull(b.Artist)
	albumA, albumB := normFull(a.Album), normFull(b.Album)

	tSim := tokenSetSim(titleA, titleB)

	// If either side has no artist, use a neutral score to avoid penalising
	// songs with missing metadata.
	var aSim float64
	if artistA == "" || artistB == "" {
		aSim = 0.5
	} else {
		aSim = tokenSetSim(artistA, artistB)
	}

	var albSim float64
	if albumA == "" || albumB == "" {
		albSim = 0.5
	} else {
		albSim = tokenSetSim(albumA, albumB)
	}

	// Title + artist exact match after full normalisation → definite hit.
	if tSim == 1.0 && aSim == 1.0 {
		return 1.0
	}

	// Weighted base score: title 55 %, artist 35 %, album 10 %.
	score := tSim*0.55 + aSim*0.35 + albSim*0.10

	// Duration penalty.
	score *= durationFactor(a.Duration, b.Duration)

	// Path-stem bonus: if both songs have a file path, extract the stem
	// (filename without extension and leading track number) and compare it.
	// A strong filename match can lift a borderline result over the threshold.
	stemA, stemB := pathStem(a.Path), pathStem(b.Path)
	if stemA != "" && stemB != "" {
		stemSim := tokenSetSim(stemA, stemB)
		// Blend: 80 % existing score, 20 % filename evidence.
		score = score*0.80 + stemSim*0.20
	}

	return score
}

// durationFactor returns a multiplier that penalises large duration
// differences.  A mismatch of more than 2 minutes strongly suggests a
// different version (radio edit, extended mix, live recording, etc.).
func durationFactor(a, b int) float64 {
	if a <= 0 || b <= 0 {
		return 1.0
	}
	diff := a - b
	if diff < 0 {
		diff = -diff
	}
	switch {
	case diff > 120:
		return 0.75 // > 2 min – very likely a different version
	case diff > 30:
		return 0.92 // > 30 s – might be a different edit
	default:
		return 1.0
	}
}

// pathStem extracts the bare song title from a file path by:
//  1. Taking just the filename (no directory, no extension)
//  2. Removing a leading track-number prefix ("01 - ", "1. " …)
//  3. Applying full normalisation
func pathStem(path string) string {
	if path == "" {
		return ""
	}
	base := filepath.Base(path)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	stem = reTrackPrefix.ReplaceAllString(stem, "")
	return normFull(stem)
}

// tokenSetSim sorts the tokens of both strings alphabetically, then computes
// edit-distance similarity on the rejoined strings.  This makes the
// comparison insensitive to word order ("John Paul Jones" ≈ "Paul John Jones").
func tokenSetSim(a, b string) float64 {
	if a == b {
		return 1.0
	}
	if a == "" || b == "" {
		return 0.0
	}
	return strSim(sortedJoin(a), sortedJoin(b))
}

func sortedJoin(s string) string {
	toks := strings.Fields(s)
	sort.Strings(toks)
	return strings.Join(toks, " ")
}

// normFull applies full normalisation:
//  1. Strips known annotation text from () and []
//  2. Lower-cases and removes non-alphanumeric characters
//  3. Removes a leading article ("the", "a", "an")
func normFull(s string) string {
	s = reAnnotation.ReplaceAllString(s, "")
	s = norm(s)
	return stripArticle(s)
}

// stripArticle removes a leading "the ", "a " or "an " from an already
// normalised (lower-case, no punctuation) string.
func stripArticle(s string) string {
	for _, art := range []string{"the ", "a ", "an "} {
		if strings.HasPrefix(s, art) {
			return strings.TrimSpace(s[len(art):])
		}
	}
	return s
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

// norm lower-cases a string, strips diacritical marks (ä→a, ö→o, ü→u, etc.),
// removes apostrophes, collapses all remaining non-alphanumeric runs to a
// single space, then trims leading/trailing whitespace.
//
// The approach:
//  1. Replace ß → ss (NFD does not decompose ß)
//  2. NFD-normalise to decompose combined characters (ä → a + combining-diaeresis)
//  3. Drop Unicode "Mark, Nonspacing" (Mn) category – the combining marks
//  4. Strip apostrophes (contractions: "Don't" → "dont")
//  5. Lower-case and collapse non-alphanumeric to spaces
func norm(s string) string {
	// ß is not decomposed by NFD, handle it explicitly.
	s = strings.ReplaceAll(s, "ß", "ss")
	s = strings.ReplaceAll(s, "ẞ", "ss")

	// NFD decomposition: ä → "a" + U+0308 (combining diaeresis)
	s = norm_nfd(s)

	// Strip apostrophes so "Don't" → "dont", "it's" → "its".
	s = strings.ReplaceAll(s, "'", "")
	s = strings.ReplaceAll(s, "\u2019", "") // U+2019 RIGHT SINGLE QUOTATION MARK

	s = strings.ToLower(s)
	var b strings.Builder
	prevSpace := true
	for _, r := range s {
		if unicode.Is(unicode.Mn, r) {
			continue // drop combining diacritical marks
		}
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

// norm_nfd applies Unicode NFD normalisation to s.
func norm_nfd(s string) string {
	return xnorm.NFD.String(s)
}
