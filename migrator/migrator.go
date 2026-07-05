package migrator

import (
	"fmt"
	"net/http"
	"time"

	"github.com/supersonic-app/go-subsonic/subsonic"

	"github.com/pmoscode/playlist-migrator/config"
	"github.com/pmoscode/playlist-migrator/matcher"
	"github.com/pmoscode/playlist-migrator/migration"
)

// ProgressEvent is emitted for each song processed during extraction.
type ProgressEvent struct {
	PlaylistName string
	SongIndex    int // 1-based
	Total        int
	Match        migration.SongMatch
}

// Migrator orchestrates all Subsonic API operations.
type Migrator struct {
	cfg    *config.Config
	source *subsonic.Client
	target *subsonic.Client
}

// New creates a Migrator and authenticates against both servers.
// When debug is true every HTTP request and response is written to debug.log.
func New(cfg *config.Config, debug bool) (*Migrator, error) {
	httpClient, err := buildHTTPClient(debug)
	if err != nil {
		return nil, err
	}

	src := &subsonic.Client{
		Client:       httpClient,
		BaseUrl:      cfg.Source.URL,
		User:         cfg.Source.User,
		ClientName:   "playlist-migrator",
		UseJSON:      true,
		PasswordAuth: cfg.Source.AuthPlain,
	}
	if err := src.Authenticate(cfg.Source.Password); err != nil {
		return nil, fmt.Errorf("source authentication failed: %w", err)
	}

	tgt := &subsonic.Client{
		Client:       httpClient,
		BaseUrl:      cfg.Target.URL,
		User:         cfg.Target.User,
		ClientName:   "playlist-migrator",
		UseJSON:      true,
		PasswordAuth: cfg.Target.AuthPlain,
	}
	if err := tgt.Authenticate(cfg.Target.Password); err != nil {
		return nil, fmt.Errorf("target authentication failed: %w", err)
	}

	return &Migrator{cfg: cfg, source: src, target: tgt}, nil
}

// buildHTTPClient returns a plain or debug-logging http.Client.
func buildHTTPClient(debug bool) (*http.Client, error) {
	if !debug {
		return &http.Client{}, nil
	}
	dt, err := newDebugTransport("debug.log")
	if err != nil {
		return nil, err
	}
	return &http.Client{Transport: dt}, nil
}

// Ping verifies connectivity to both servers.
func (m *Migrator) Ping() error {
	if _, err := m.source.Ping(); err != nil {
		return fmt.Errorf("source server unreachable: %w", err)
	}
	if _, err := m.target.Ping(); err != nil {
		return fmt.Errorf("target server unreachable: %w", err)
	}
	return nil
}

// ListSourcePlaylists returns all playlists from the source server.
func (m *Migrator) ListSourcePlaylists() ([]*subsonic.Playlist, error) {
	return m.source.GetPlaylists(nil)
}

// Extract fetches a playlist from the source, matches each song against the
// target, writes the result to a local JSON file, and returns the LocalPlaylist.
// onProgress (may be nil) is called after each song is processed.
func (m *Migrator) Extract(
	pl *subsonic.Playlist,
	onProgress func(ProgressEvent),
) (*migration.LocalPlaylist, error) {
	full, err := m.source.GetPlaylist(pl.ID)
	if err != nil {
		return nil, fmt.Errorf("fetch playlist %q: %w", pl.Name, err)
	}

	songs := full.Entry
	total := len(songs)
	matches := make([]migration.SongMatch, 0, total)

	cb := func(sm migration.SongMatch) {
		matches = append(matches, sm)
		if onProgress != nil {
			onProgress(ProgressEvent{
				PlaylistName: pl.Name,
				SongIndex:    len(matches),
				Total:        total,
				Match:        sm,
			})
		}
	}

	matcher.Match(songs, m.target, cb)

	local := &migration.LocalPlaylist{
		Name:             full.Name,
		SourceURL:        m.cfg.Source.URL,
		SourcePlaylistID: pl.ID,
		CreatedAt:        time.Now(),
		Songs:            matches,
	}

	if err := migration.Save(m.cfg.MigrationDir, local); err != nil {
		return nil, fmt.Errorf("save migration file: %w", err)
	}

	return local, nil
}

// Import creates a playlist on the target server from a finalised LocalPlaylist.
// On success it marks the migration file as imported (ImportedAt is set).
func (m *Migrator) Import(pl *migration.LocalPlaylist) error {
	ids := pl.TargetIDs()
	if len(ids) == 0 {
		return fmt.Errorf("no songs to import for playlist %q (all skipped or unmatched)", pl.Name)
	}
	if err := m.target.CreatePlaylistWithTracks(ids, map[string]string{
		"name": pl.Name,
	}); err != nil {
		return err
	}
	// Mark as imported in the local file (best-effort, don't fail the import).
	now := time.Now()
	pl.ImportedAt = &now
	_ = migration.Update(pl)
	return nil
}

// SearchTarget searches for songs on the target server.
func (m *Migrator) SearchTarget(query string) ([]*subsonic.Child, error) {
	res, err := m.target.Search3(query, map[string]string{
		"songCount":   "20",
		"albumCount":  "0",
		"artistCount": "0",
	})
	if err != nil || res == nil {
		return nil, err
	}
	return res.Song, nil
}

// RetryMatch re-runs the automatic fuzzy matching for a single source song
// against the target server, using the same algorithm as the initial extraction.
func (m *Migrator) RetryMatch(src migration.SongInfo) migration.SongMatch {
	child := &subsonic.Child{
		ID:       src.ID,
		Title:    src.Title,
		Artist:   src.Artist,
		Album:    src.Album,
		Duration: src.Duration,
	}
	results := matcher.Match([]*subsonic.Child{child}, m.target, nil)
	if len(results) == 0 {
		return migration.SongMatch{Source: src, Status: migration.StatusUnmatched}
	}
	return results[0]
}
