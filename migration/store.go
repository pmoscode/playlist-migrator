package migration

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"fmt"
)

var reSafeChars = regexp.MustCompile(`[^a-zA-Z0-9\-]`)

// safeName converts a playlist name into a filesystem-safe component.
func safeName(name string) string {
	s := reSafeChars.ReplaceAllString(name, "_")
	s = strings.Trim(s, "_")
	if len(s) > 40 {
		s = s[:40]
	}
	if s == "" {
		s = "playlist"
	}
	return s
}

// Save writes pl as a JSON file inside dir.
// It sets pl.FilePath to the created file path.
func Save(dir string, pl *LocalPlaylist) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create migration dir %q: %w", dir, err)
	}
	ts := time.Now().Format("20060102_150405")
	filename := fmt.Sprintf("%s_%s.migration.json", safeName(pl.Name), ts)
	path := filepath.Join(dir, filename)

	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %q: %w", path, err)
	}
	defer f.Close()

	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err := enc.Encode(pl); err != nil {
		return fmt.Errorf("encode json: %w", err)
	}
	pl.FilePath = path
	return nil
}

// Update overwrites the file at pl.FilePath with the current content of pl.
func Update(pl *LocalPlaylist) error {
	if pl.FilePath == "" {
		return fmt.Errorf("no file path set on playlist; call Save first")
	}
	f, err := os.Create(pl.FilePath)
	if err != nil {
		return fmt.Errorf("open %q: %w", pl.FilePath, err)
	}
	defer f.Close()

	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	return enc.Encode(pl)
}

// Load reads a migration JSON file from disk.
func Load(path string) (*LocalPlaylist, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open %q: %w", path, err)
	}
	defer f.Close()

	var pl LocalPlaylist
	if err := json.NewDecoder(f).Decode(&pl); err != nil {
		return nil, fmt.Errorf("decode json from %q: %w", path, err)
	}
	pl.FilePath = path
	return &pl, nil
}

// MigrationStatus describes the state of a saved migration relative to a
// source playlist.
type MigrationStatus int

const (
	MigrationStatusNone     MigrationStatus = iota // no migration file found
	MigrationStatusConflict                        // file exists, unresolved conflicts remain
	MigrationStatusReady                           // all songs resolved, not yet imported
	MigrationStatusImported                        // successfully imported to target
)

// ScanMigrationStatuses reads all *.migration.json files in dir and returns a
// map from playlist key (SourcePlaylistID or Name) to the highest-priority
// MigrationStatus found across all files for that playlist.
//
// Priority (highest wins when multiple files exist for the same playlist):
//
//	Imported > Ready > Conflict
func ScanMigrationStatuses(dir string) map[string]MigrationStatus {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	result := make(map[string]MigrationStatus)
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".migration.json") {
			continue
		}
		pl, err := Load(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		key := pl.SourcePlaylistID
		if key == "" {
			key = pl.Name
		}

		var status MigrationStatus
		switch {
		case pl.ImportedAt != nil:
			status = MigrationStatusImported
		case pl.UnresolvedCount() == 0:
			status = MigrationStatusReady
		default:
			status = MigrationStatusConflict
		}

		// Keep the best (highest) status seen for this playlist key.
		if status > result[key] {
			result[key] = status
		}
	}
	return result
}

// ScanImported is a convenience wrapper around ScanMigrationStatuses that
// returns only the keys of playlists with MigrationStatusImported.
func ScanImported(dir string) map[string]bool {
	statuses := ScanMigrationStatuses(dir)
	result := make(map[string]bool, len(statuses))
	for k, s := range statuses {
		if s == MigrationStatusImported {
			result[k] = true
		}
	}
	return result
}
