package migration

import "time"

// MatchStatus describes the resolution state of a song match.
type MatchStatus string

const (
	StatusMatched   MatchStatus = "matched"   // exact match, auto-confirmed
	StatusFuzzy     MatchStatus = "fuzzy"     // similar match, needs user confirmation
	StatusUnmatched MatchStatus = "unmatched" // not found, needs manual resolution
	StatusSkipped   MatchStatus = "skipped"   // user explicitly excluded this song
	StatusManual    MatchStatus = "manual"    // user manually selected a replacement
)

// SongInfo is a server-agnostic song representation used in the local file.
type SongInfo struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Artist   string `json:"artist"`
	Album    string `json:"album"`
	Duration int    `json:"duration"` // seconds
}

// String returns a human-readable label.
func (s SongInfo) String() string {
	if s.Artist != "" {
		return s.Title + " – " + s.Artist
	}
	return s.Title
}

// SongMatch represents one entry in a migration playlist.
type SongMatch struct {
	Source     SongInfo    `json:"source"`
	Target     *SongInfo   `json:"target"`     // nil when no match was found
	Confidence float64     `json:"confidence"` // 0.0–1.0
	Status     MatchStatus `json:"status"`
}

// LocalPlaylist is the intermediate migration file stored on disk.
type LocalPlaylist struct {
	Name             string      `json:"name"`
	SourceURL        string      `json:"source_url"`
	SourcePlaylistID string      `json:"source_playlist_id,omitempty"`
	CreatedAt        time.Time   `json:"created_at"`
	ImportedAt       *time.Time  `json:"imported_at,omitempty"` // nil until successfully imported
	Songs            []SongMatch `json:"songs"`
	FilePath         string      `json:"-"` // not serialised – set after Save/Load
}

// UnresolvedCount returns the number of songs still needing user action.
func (p *LocalPlaylist) UnresolvedCount() int {
	n := 0
	for _, s := range p.Songs {
		if s.Status == StatusFuzzy || s.Status == StatusUnmatched {
			n++
		}
	}
	return n
}

// TargetIDs returns the target song IDs for all songs that should be imported
// (i.e. have a target and are not skipped).
func (p *LocalPlaylist) TargetIDs() []string {
	ids := make([]string, 0, len(p.Songs))
	for _, s := range p.Songs {
		if s.Target != nil && s.Status != StatusSkipped {
			ids = append(ids, s.Target.ID)
		}
	}
	return ids
}

// Stats returns per-status counts.
func (p *LocalPlaylist) Stats() (matched, fuzzy, unmatched, skipped int) {
	for _, s := range p.Songs {
		switch s.Status {
		case StatusMatched, StatusManual:
			matched++
		case StatusFuzzy:
			fuzzy++
		case StatusUnmatched:
			unmatched++
		case StatusSkipped:
			skipped++
		}
	}
	return
}
