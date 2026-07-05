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
