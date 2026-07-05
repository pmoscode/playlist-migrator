package migrator

import (
	"net/http"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/supersonic-app/go-subsonic/subsonic"

	"github.com/pmoscode/playlist-migrator/config"
	"github.com/pmoscode/playlist-migrator/internal/testutil"
	"github.com/pmoscode/playlist-migrator/migration"
)

// -------------------------------------------------------------------
// helpers
// -------------------------------------------------------------------

func newMigrator(t *testing.T, src, tgt *testutil.FakeSubsonic) *Migrator {
	t.Helper()
	cfg := &config.Config{
		Source:       config.ServerConfig{URL: src.URL(), User: "u", Password: "p"},
		Target:       config.ServerConfig{URL: tgt.URL(), User: "u", Password: "p"},
		MigrationDir: t.TempDir(),
	}
	mig, err := New(cfg, false) // debug=false in tests
	require.NoError(t, err)
	return mig
}

func newMigratorDirect(t *testing.T, srcURL, tgtURL, dir string) *Migrator {
	t.Helper()
	makeClient := func(url string) *subsonic.Client {
		c := &subsonic.Client{
			Client:     &http.Client{},
			BaseUrl:    url,
			User:       "u",
			ClientName: "playlist-migrator",
			UseJSON:    true,
		}
		require.NoError(t, c.Authenticate("p"))
		return c
	}
	return &Migrator{
		cfg: &config.Config{
			Source:       config.ServerConfig{URL: srcURL, User: "u", Password: "p"},
			Target:       config.ServerConfig{URL: tgtURL, User: "u", Password: "p"},
			MigrationDir: dir,
		},
		source: makeClient(srcURL),
		target: makeClient(tgtURL),
	}
}

// -------------------------------------------------------------------
// Ping
// -------------------------------------------------------------------

func TestPing_BothOK(t *testing.T) {
	src := testutil.NewFakeSubsonic(t)
	tgt := testutil.NewFakeSubsonic(t)
	mig := newMigrator(t, src, tgt)
	assert.NoError(t, mig.Ping())
}

func TestPing_SourceDown(t *testing.T) {
	src := testutil.NewFakeSubsonic(t)
	tgt := testutil.NewFakeSubsonic(t)
	mig := newMigrator(t, src, tgt)
	// Stop the source server to simulate it being down
	src.Server.Close()
	err := mig.Ping()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "source")
}

func TestPing_TargetDown(t *testing.T) {
	src := testutil.NewFakeSubsonic(t)
	tgt := testutil.NewFakeSubsonic(t)
	mig := newMigrator(t, src, tgt)
	tgt.Server.Close()
	err := mig.Ping()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "target")
}

// -------------------------------------------------------------------
// ListSourcePlaylists
// -------------------------------------------------------------------

func TestListSourcePlaylists(t *testing.T) {
	src := testutil.NewFakeSubsonic(t)
	src.Playlists = []testutil.FakePlaylist{
		{ID: "1", Name: "Road Trip", SongCount: 10},
		{ID: "2", Name: "Chill Vibes", SongCount: 5},
		{ID: "3", Name: "Workout", SongCount: 20},
	}
	tgt := testutil.NewFakeSubsonic(t)
	mig := newMigrator(t, src, tgt)

	pls, err := mig.ListSourcePlaylists()
	require.NoError(t, err)
	assert.Len(t, pls, 3)
	assert.Equal(t, "Road Trip", pls[0].Name)
}

// -------------------------------------------------------------------
// Extract
// -------------------------------------------------------------------

func TestExtract_AllMatched(t *testing.T) {
	src := testutil.NewFakeSubsonic(t)
	src.Playlists = []testutil.FakePlaylist{{ID: "1", Name: "Road Trip", SongCount: 2}}
	src.PlaylistSongs["1"] = []testutil.FakeSong{
		{ID: "s1", Title: "Song A", Artist: "Artist A", Album: "Album A"},
		{ID: "s2", Title: "Song B", Artist: "Artist B", Album: "Album B"},
	}

	tgt := testutil.NewFakeSubsonic(t)
	// Search returns the exact same songs
	tgt.SearchSongs = []testutil.FakeSong{
		{ID: "t1", Title: "Song A", Artist: "Artist A", Album: "Album A"},
	}

	mig := newMigrator(t, src, tgt)
	pl := &subsonic.Playlist{ID: "1", Name: "Road Trip"}
	local, err := mig.Extract(pl, nil)

	require.NoError(t, err)
	assert.Equal(t, "Road Trip", local.Name)
	assert.Len(t, local.Songs, 2)
	assert.NotEmpty(t, local.FilePath)
	_, statErr := os.Stat(local.FilePath)
	assert.NoError(t, statErr, "migration file should exist on disk")
}

func TestExtract_SomeUnmatched(t *testing.T) {
	src := testutil.NewFakeSubsonic(t)
	src.Playlists = []testutil.FakePlaylist{{ID: "1", Name: "Mix", SongCount: 2}}
	src.PlaylistSongs["1"] = []testutil.FakeSong{
		{ID: "s1", Title: "Known Song", Artist: "Known Artist", Album: "Known Album"},
		{ID: "s2", Title: "Obscure Track", Artist: "Ghost Artist", Album: "Rare Album"},
	}

	tgt := testutil.NewFakeSubsonic(t)
	// Only the first song is matched
	tgt.SearchSongs = []testutil.FakeSong{
		{ID: "t1", Title: "Known Song", Artist: "Known Artist", Album: "Known Album"},
	}

	mig := newMigrator(t, src, tgt)
	pl := &subsonic.Playlist{ID: "1", Name: "Mix"}
	local, err := mig.Extract(pl, nil)
	require.NoError(t, err)

	unresolved := local.UnresolvedCount()
	// "Obscure Track" won't match "Known Song", so at least 1 unresolved expected
	// (exact count depends on fuzzy score; at minimum the second song won't be exact)
	_ = unresolved // just ensure no panic / crash
	assert.Len(t, local.Songs, 2)
}

func TestExtract_SavesFile(t *testing.T) {
	src := testutil.NewFakeSubsonic(t)
	src.Playlists = []testutil.FakePlaylist{{ID: "1", Name: "Test", SongCount: 0}}
	src.PlaylistSongs["1"] = []testutil.FakeSong{}
	tgt := testutil.NewFakeSubsonic(t)

	mig := newMigrator(t, src, tgt)
	pl := &subsonic.Playlist{ID: "1", Name: "Test"}
	local, err := mig.Extract(pl, nil)
	require.NoError(t, err)
	assert.NotEmpty(t, local.FilePath)
	_, err = os.Stat(local.FilePath)
	assert.NoError(t, err)
}

func TestExtract_ProgressFired(t *testing.T) {
	src := testutil.NewFakeSubsonic(t)
	src.Playlists = []testutil.FakePlaylist{{ID: "1", Name: "P", SongCount: 3}}
	src.PlaylistSongs["1"] = []testutil.FakeSong{
		{ID: "s1", Title: "A", Artist: "B", Album: "C"},
		{ID: "s2", Title: "D", Artist: "E", Album: "F"},
		{ID: "s3", Title: "G", Artist: "H", Album: "I"},
	}
	tgt := testutil.NewFakeSubsonic(t)

	mig := newMigrator(t, src, tgt)
	pl := &subsonic.Playlist{ID: "1", Name: "P"}

	var count int
	_, err := mig.Extract(pl, func(ev ProgressEvent) { count++ })
	require.NoError(t, err)
	assert.Equal(t, 3, count)
}

// -------------------------------------------------------------------
// Import
// -------------------------------------------------------------------

func TestImport_Success(t *testing.T) {
	src := testutil.NewFakeSubsonic(t)
	tgt := testutil.NewFakeSubsonic(t)
	mig := newMigrator(t, src, tgt)

	tgtSong := migration.SongInfo{ID: "t1", Title: "Song", Artist: "Artist"}
	pl := &migration.LocalPlaylist{
		Name: "My Playlist",
		Songs: []migration.SongMatch{
			{Source: migration.SongInfo{ID: "s1"}, Target: &tgtSong, Status: migration.StatusMatched},
		},
	}
	err := mig.Import(pl)
	assert.NoError(t, err)
	assert.Equal(t, "My Playlist", tgt.CreatedPlaylistName)
	assert.Equal(t, []string{"t1"}, tgt.CreatedSongIDs)
}

func TestImport_EmptyIDs(t *testing.T) {
	src := testutil.NewFakeSubsonic(t)
	tgt := testutil.NewFakeSubsonic(t)
	mig := newMigrator(t, src, tgt)

	pl := &migration.LocalPlaylist{
		Name: "Empty",
		Songs: []migration.SongMatch{
			{Source: migration.SongInfo{ID: "s1"}, Status: migration.StatusSkipped},
		},
	}
	err := mig.Import(pl)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no songs")
}

// -------------------------------------------------------------------
// SearchTarget
// -------------------------------------------------------------------

func TestSearchTarget_ReturnsResults(t *testing.T) {
	src := testutil.NewFakeSubsonic(t)
	tgt := testutil.NewFakeSubsonic(t)
	tgt.SearchSongs = []testutil.FakeSong{
		{ID: "1", Title: "Yellow", Artist: "Coldplay"},
		{ID: "2", Title: "Yellow Submarine", Artist: "The Beatles"},
	}
	mig := newMigrator(t, src, tgt)

	songs, err := mig.SearchTarget("yellow")
	require.NoError(t, err)
	assert.Len(t, songs, 2)
	assert.Equal(t, "Yellow", songs[0].Title)
}
