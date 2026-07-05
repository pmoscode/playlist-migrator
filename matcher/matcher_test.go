package matcher

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/supersonic-app/go-subsonic/subsonic"

	"playlist-migrator/internal/testutil"
	"playlist-migrator/migration"
)

// -------------------------------------------------------------------
// norm
// -------------------------------------------------------------------

func TestNorm_Lowercase(t *testing.T) {
	assert.Equal(t, "the killers", norm("The Killers"))
}

func TestNorm_Punctuation(t *testing.T) {
	assert.Equal(t, "mr brightside", norm("Mr. Brightside!"))
}

func TestNorm_ExtraSpaces(t *testing.T) {
	assert.Equal(t, "foo bar", norm("  foo  bar  "))
}

func TestNorm_Empty(t *testing.T) {
	assert.Equal(t, "", norm(""))
}

func TestNorm_OnlyPunctuation(t *testing.T) {
	assert.Equal(t, "", norm("!!! ###"))
}

// -------------------------------------------------------------------
// strSim
// -------------------------------------------------------------------

func TestStrSim_Identical(t *testing.T) {
	assert.Equal(t, 1.0, strSim("hello", "hello"))
}

func TestStrSim_BothEmpty(t *testing.T) {
	assert.Equal(t, 1.0, strSim("", ""))
}

func TestStrSim_OneEmpty(t *testing.T) {
	assert.Equal(t, 0.0, strSim("hello", ""))
	assert.Equal(t, 0.0, strSim("", "hello"))
}

func TestStrSim_OneCharOff(t *testing.T) {
	score := strSim("hello", "hellx")
	assert.Greater(t, score, 0.7)
	assert.Less(t, score, 1.0)
}

func TestStrSim_Symmetric(t *testing.T) {
	assert.Equal(t, strSim("abc", "xyz"), strSim("xyz", "abc"))
}

// -------------------------------------------------------------------
// songScore
// -------------------------------------------------------------------

func child(title, artist, album string) *subsonic.Child {
	return &subsonic.Child{Title: title, Artist: artist, Album: album}
}

func TestSongScore_ExactMatch(t *testing.T) {
	a := child("Mr. Brightside", "The Killers", "Hot Fuss")
	b := child("Mr. Brightside", "The Killers", "Hot Fuss")
	assert.Equal(t, 1.0, songScore(a, b))
}

func TestSongScore_WrongArtist(t *testing.T) {
	a := child("Yellow", "Coldplay", "Parachutes")
	b := child("Yellow", "Someone Else", "Parachutes")
	s := songScore(a, b)
	assert.Greater(t, s, 0.0)
	assert.Less(t, s, 1.0)
}

func TestSongScore_CaseInsensitive(t *testing.T) {
	a := child("YELLOW", "COLDPLAY", "PARACHUTES")
	b := child("yellow", "coldplay", "parachutes")
	assert.Equal(t, 1.0, songScore(a, b))
}

func TestSongScore_CompletelyDifferent(t *testing.T) {
	a := child("Song A", "Artist A", "Album A")
	b := child("Zzz X", "Qqq Y", "Rrr Z")
	assert.Less(t, songScore(a, b), fuzzyThreshold)
}

// -------------------------------------------------------------------
// Match (integration with FakeSubsonic)
// -------------------------------------------------------------------

func makeClient(t *testing.T, srv *testutil.FakeSubsonic) *subsonic.Client {
	t.Helper()
	c := &subsonic.Client{
		Client:     &http.Client{},
		BaseUrl:    srv.URL(),
		User:       "test",
		ClientName: "playlist-migrator-test",
		UseJSON:    true,
	}
	require.NoError(t, c.Authenticate("test"))
	return c
}

func TestMatch_ExactFound(t *testing.T) {
	srv := testutil.NewFakeSubsonic(t)
	srv.SearchSongs = []testutil.FakeSong{
		{ID: "99", Title: "Mr. Brightside", Artist: "The Killers", Album: "Hot Fuss"},
	}
	client := makeClient(t, srv)

	src := []*subsonic.Child{
		{ID: "1", Title: "Mr. Brightside", Artist: "The Killers", Album: "Hot Fuss"},
	}
	results := Match(src, client, nil)

	require.Len(t, results, 1)
	assert.Equal(t, migration.StatusMatched, results[0].Status)
	assert.Equal(t, 1.0, results[0].Confidence)
	require.NotNil(t, results[0].Target)
	assert.Equal(t, "99", results[0].Target.ID)
}

func TestMatch_FuzzyFound(t *testing.T) {
	srv := testutil.NewFakeSubsonic(t)
	// Similar but not identical (album slightly different)
	srv.SearchSongs = []testutil.FakeSong{
		{ID: "99", Title: "Yellow", Artist: "Coldplay", Album: "Parachutes (Remastered)"},
	}
	client := makeClient(t, srv)

	src := []*subsonic.Child{
		{ID: "1", Title: "Yellow", Artist: "Coldplay", Album: "Parachutes"},
	}
	results := Match(src, client, nil)

	require.Len(t, results, 1)
	assert.Equal(t, migration.StatusFuzzy, results[0].Status)
	assert.GreaterOrEqual(t, results[0].Confidence, fuzzyThreshold)
	assert.Less(t, results[0].Confidence, 1.0)
}

func TestMatch_NoneFound(t *testing.T) {
	srv := testutil.NewFakeSubsonic(t)
	srv.SearchSongs = []testutil.FakeSong{} // empty results
	client := makeClient(t, srv)

	src := []*subsonic.Child{
		{ID: "1", Title: "Obscure Track", Artist: "Unknown"},
	}
	results := Match(src, client, nil)

	require.Len(t, results, 1)
	assert.Equal(t, migration.StatusUnmatched, results[0].Status)
	assert.Nil(t, results[0].Target)
}

func TestMatch_ServerError(t *testing.T) {
	srv := testutil.NewFakeSubsonic(t)
	client := makeClient(t, srv) // authenticate while server is healthy
	srv.ForceError = true        // break the server for subsequent calls

	src := []*subsonic.Child{
		{ID: "1", Title: "Any Song", Artist: "Any Artist"},
	}
	// Must not panic; should return unmatched gracefully.
	results := Match(src, client, nil)
	require.Len(t, results, 1)
	assert.Equal(t, migration.StatusUnmatched, results[0].Status)
}

func TestMatch_ProgressCallback(t *testing.T) {
	srv := testutil.NewFakeSubsonic(t)
	srv.SearchSongs = []testutil.FakeSong{
		{ID: "1", Title: "A", Artist: "B", Album: "C"},
	}
	client := makeClient(t, srv)

	src := []*subsonic.Child{
		{ID: "s1", Title: "A", Artist: "B", Album: "C"},
		{ID: "s2", Title: "A", Artist: "B", Album: "C"},
		{ID: "s3", Title: "A", Artist: "B", Album: "C"},
	}

	var called int
	Match(src, client, func(_ migration.SongMatch) { called++ })
	assert.Equal(t, 3, called)
}

func TestMatch_NilCallback(t *testing.T) {
	srv := testutil.NewFakeSubsonic(t)
	client := makeClient(t, srv)
	src := []*subsonic.Child{{ID: "1", Title: "T", Artist: "A"}}
	// Must not panic with nil callback.
	assert.NotPanics(t, func() { Match(src, client, nil) })
}
