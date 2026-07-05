package migration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func samplePlaylist() *LocalPlaylist {
	tgt := SongInfo{ID: "99", Title: "Mr. Brightside", Artist: "The Killers", Album: "Hot Fuss"}
	return &LocalPlaylist{
		Name:      "Road Trip",
		SourceURL: "https://source.example.com",
		CreatedAt: time.Date(2026, 4, 16, 12, 0, 0, 0, time.UTC),
		Songs: []SongMatch{
			{
				Source:     SongInfo{ID: "42", Title: "Mr. Brightside", Artist: "The Killers", Album: "Hot Fuss"},
				Target:     &tgt,
				Confidence: 1.0,
				Status:     StatusMatched,
			},
			{
				Source: SongInfo{ID: "13", Title: "Unknown Track", Artist: "Nobody"},
				Status: StatusUnmatched,
			},
		},
	}
}

// Save / Load ------------------------------------------------------------

func TestSaveLoad_Roundtrip(t *testing.T) {
	dir := t.TempDir()
	pl := samplePlaylist()

	require.NoError(t, Save(dir, pl))
	assert.NotEmpty(t, pl.FilePath)

	loaded, err := Load(pl.FilePath)
	require.NoError(t, err)

	assert.Equal(t, pl.Name, loaded.Name)
	assert.Equal(t, pl.SourceURL, loaded.SourceURL)
	assert.Len(t, loaded.Songs, 2)
	assert.Equal(t, StatusMatched, loaded.Songs[0].Status)
	assert.Equal(t, StatusUnmatched, loaded.Songs[1].Status)
	assert.Nil(t, loaded.Songs[1].Target)
}

func TestSave_SetsFilePath(t *testing.T) {
	dir := t.TempDir()
	pl := samplePlaylist()
	require.NoError(t, Save(dir, pl))
	assert.NotEmpty(t, pl.FilePath)
	assert.True(t, strings.HasSuffix(pl.FilePath, ".migration.json"))
}

func TestSave_CreatesDir(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "sub", "migrations")
	pl := samplePlaylist()
	require.NoError(t, Save(dir, pl))
	_, err := os.Stat(dir)
	assert.NoError(t, err)
}

// Update -----------------------------------------------------------------

func TestUpdate_PersistsChanges(t *testing.T) {
	dir := t.TempDir()
	pl := samplePlaylist()
	require.NoError(t, Save(dir, pl))

	pl.Name = "Summer Vibes"
	require.NoError(t, Update(pl))

	loaded, err := Load(pl.FilePath)
	require.NoError(t, err)
	assert.Equal(t, "Summer Vibes", loaded.Name)
}

func TestUpdate_ErrorWithoutFilePath(t *testing.T) {
	pl := samplePlaylist()
	err := Update(pl)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no file path")
}

// Load errors ------------------------------------------------------------

func TestLoad_FileNotFound(t *testing.T) {
	_, err := Load("/nonexistent/path/file.json")
	require.Error(t, err)
}

// safeName ---------------------------------------------------------------

func TestSafeName_SpecialChars(t *testing.T) {
	result := safeName("Road Trip!")
	assert.NotContains(t, result, "!")
	assert.NotContains(t, result, " ")
}

func TestSafeName_TooLong(t *testing.T) {
	long := strings.Repeat("a", 60)
	result := safeName(long)
	assert.LessOrEqual(t, len(result), 40)
}

func TestSafeName_Empty(t *testing.T) {
	assert.Equal(t, "playlist", safeName(""))
}

func TestSafeName_OnlySpecialChars(t *testing.T) {
	result := safeName("!!! ###")
	assert.Equal(t, "playlist", result)
}

// ScanImported -----------------------------------------------------------

func TestScanImported_EmptyDir(t *testing.T) {
	dir := t.TempDir()
	result := ScanImported(dir)
	assert.Empty(t, result)
}

func TestScanImported_NonExistentDir(t *testing.T) {
	result := ScanImported("/nonexistent/path/migrations")
	assert.Empty(t, result)
}

func TestScanImported_NotImportedNotIncluded(t *testing.T) {
	dir := t.TempDir()
	pl := samplePlaylist()
	require.NoError(t, Save(dir, pl))
	// ImportedAt is nil → should not appear in result
	result := ScanImported(dir)
	assert.Empty(t, result)
}

func TestScanImported_ImportedByID(t *testing.T) {
	dir := t.TempDir()
	pl := samplePlaylist()
	pl.SourcePlaylistID = "playlist-42"
	require.NoError(t, Save(dir, pl))

	now := time.Now()
	pl.ImportedAt = &now
	require.NoError(t, Update(pl))

	result := ScanImported(dir)
	assert.True(t, result["playlist-42"])
}

func TestScanImported_ImportedFallbackToName(t *testing.T) {
	dir := t.TempDir()
	pl := samplePlaylist() // SourcePlaylistID is empty
	require.NoError(t, Save(dir, pl))

	now := time.Now()
	pl.ImportedAt = &now
	require.NoError(t, Update(pl))

	result := ScanImported(dir)
	assert.True(t, result[pl.Name])
}

// ScanMigrationStatuses --------------------------------------------------

func TestScanMigrationStatuses_NoneForEmptyDir(t *testing.T) {
	dir := t.TempDir()
	result := ScanMigrationStatuses(dir)
	assert.Empty(t, result)
}

func TestScanMigrationStatuses_NonExistentDir(t *testing.T) {
	result := ScanMigrationStatuses("/nonexistent/path")
	assert.Nil(t, result)
}

func TestScanMigrationStatuses_Imported(t *testing.T) {
	dir := t.TempDir()
	pl := samplePlaylist()
	pl.SourcePlaylistID = "pl-1"
	require.NoError(t, Save(dir, pl))
	now := time.Now()
	pl.ImportedAt = &now
	require.NoError(t, Update(pl))

	statuses := ScanMigrationStatuses(dir)
	assert.Equal(t, MigrationStatusImported, statuses["pl-1"])
}

func TestScanMigrationStatuses_Ready(t *testing.T) {
	dir := t.TempDir()
	tgt := SongInfo{ID: "t1", Title: "Song A"}
	pl := &LocalPlaylist{
		Name:             "Ready Mix",
		SourcePlaylistID: "pl-2",
		Songs: []SongMatch{
			{Source: SongInfo{ID: "s1"}, Target: &tgt, Status: StatusMatched},
		},
	}
	require.NoError(t, Save(dir, pl))

	statuses := ScanMigrationStatuses(dir)
	assert.Equal(t, MigrationStatusReady, statuses["pl-2"])
}

func TestScanMigrationStatuses_Conflict(t *testing.T) {
	dir := t.TempDir()
	pl := &LocalPlaylist{
		Name:             "Has Conflicts",
		SourcePlaylistID: "pl-3",
		Songs: []SongMatch{
			{Source: SongInfo{ID: "s1"}, Status: StatusUnmatched},
		},
	}
	require.NoError(t, Save(dir, pl))

	statuses := ScanMigrationStatuses(dir)
	assert.Equal(t, MigrationStatusConflict, statuses["pl-3"])
}

func TestScanMigrationStatuses_BestStatusWins(t *testing.T) {
	// Two files for the same playlist: one Conflict, one Imported → Imported wins.
	dir := t.TempDir()
	base := &LocalPlaylist{Name: "Same PL", SourcePlaylistID: "pl-x"}

	conflict := *base
	conflict.Songs = []SongMatch{{Source: SongInfo{ID: "s1"}, Status: StatusUnmatched}}
	require.NoError(t, Save(dir, &conflict))

	imported := *base
	now := time.Now()
	imported.ImportedAt = &now
	require.NoError(t, Save(dir, &imported))

	statuses := ScanMigrationStatuses(dir)
	assert.Equal(t, MigrationStatusImported, statuses["pl-x"])
}
