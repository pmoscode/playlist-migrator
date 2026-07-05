package matcher

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/supersonic-app/go-subsonic/subsonic"

	"github.com/pmoscode/playlist-migrator/internal/testutil"
	"github.com/pmoscode/playlist-migrator/migration"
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

func TestNorm_Apostrophe(t *testing.T) {
	// Apostrophes in contractions are stripped, not turned into spaces.
	assert.Equal(t, "dont stop me now", norm("Don't Stop Me Now"))
	assert.Equal(t, "its my life", norm("It's My Life"))
}

// -------------------------------------------------------------------
// Umlaut / diacritic handling
// -------------------------------------------------------------------

func TestNorm_GermanUmlauts(t *testing.T) {
	assert.Equal(t, "fur elise", norm("Für Elise"))
	assert.Equal(t, "uber", norm("Über"))
	assert.Equal(t, "stucke", norm("Stücke"))
}

func TestNorm_SharpS(t *testing.T) {
	assert.Equal(t, "strasse", norm("Straße"))
}

func TestNorm_OtherDiacritics(t *testing.T) {
	assert.Equal(t, "bjork", norm("Björk"))
	assert.Equal(t, "rene", norm("René"))
}

func TestNormFull_UmlautArticle(t *testing.T) {
	// "Über" stripped of diacritics → "uber", not an article
	assert.Equal(t, "uber den wolken", normFull("Über den Wolken"))
}

func TestSongScore_UmlautInsensitive(t *testing.T) {
	// "Für Elise" on source vs "Fur Elise" on target (e.g. no umlaut support)
	a := child("Für Elise", "Beethoven", "Piano Sonatas")
	b := child("Fur Elise", "Beethoven", "Piano Sonatas")
	assert.Equal(t, 1.0, songScore(a, b))
}

func TestSongScore_SharpSInsensitive(t *testing.T) {
	a := child("Straße", "Artist", "Album")
	b := child("Strasse", "Artist", "Album")
	assert.Equal(t, 1.0, songScore(a, b))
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
	// Album has a "(Remastered)" annotation on the target – after normFull this
	// is identical to the source album, so the improved algorithm yields an
	// exact match rather than a fuzzy one.
	srv.SearchSongs = []testutil.FakeSong{
		{ID: "99", Title: "Yellow", Artist: "Coldplay", Album: "Parachutes (Remastered)"},
	}
	client := makeClient(t, srv)

	src := []*subsonic.Child{
		{ID: "1", Title: "Yellow", Artist: "Coldplay", Album: "Parachutes"},
	}
	results := Match(src, client, nil)

	require.Len(t, results, 1)
	assert.Equal(t, migration.StatusMatched, results[0].Status)
	assert.Equal(t, 1.0, results[0].Confidence)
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

// -------------------------------------------------------------------
// normFull
// -------------------------------------------------------------------

func TestNormFull_StripsRemastered(t *testing.T) {
	assert.Equal(t, "hotel california", normFull("Hotel California (2013 Remaster)"))
}

func TestNormFull_StripsLive(t *testing.T) {
	assert.Equal(t, "yellow", normFull("Yellow (Live at Glastonbury)"))
}

func TestNormFull_StripsFeat(t *testing.T) {
	assert.Equal(t, "dont let me down", normFull("Don't Let Me Down (feat. Daya)"))
}
func TestNormFull_StripsBrackets(t *testing.T) {
	assert.Equal(t, "yellow", normFull("Yellow [Live]"))
}

func TestNormFull_StripsLeadingThe(t *testing.T) {
	assert.Equal(t, "killers", normFull("The Killers"))
}

func TestNormFull_StripsLeadingA(t *testing.T) {
	assert.Equal(t, "day to remember", normFull("A Day To Remember"))
}

func TestNormFull_StripsLeadingAn(t *testing.T) {
	assert.Equal(t, "evening with", normFull("An Evening With"))
}

func TestNormFull_PreservesNonAnnotationParens(t *testing.T) {
	// "(What's the Story)" is NOT a known keyword → must not be stripped
	result := normFull("(What's the Story) Morning Glory?")
	assert.Contains(t, result, "story")
	assert.Contains(t, result, "morning glory")
}

func TestNormFull_StripsBonusTrack(t *testing.T) {
	assert.Equal(t, "song name", normFull("Song Name (Bonus Track)"))
}

func TestNormFull_StripsDeluxeEdition(t *testing.T) {
	assert.Equal(t, "parachutes", normFull("Parachutes (Deluxe Edition)"))
}

// -------------------------------------------------------------------
// stripArticle
// -------------------------------------------------------------------

func TestStripArticle_The(t *testing.T) {
	assert.Equal(t, "beatles", stripArticle("the beatles"))
}

func TestStripArticle_A(t *testing.T) {
	assert.Equal(t, "flock of seagulls", stripArticle("a flock of seagulls"))
}

func TestStripArticle_An(t *testing.T) {
	assert.Equal(t, "apple", stripArticle("an apple"))
}

func TestStripArticle_NoArticle(t *testing.T) {
	assert.Equal(t, "radiohead", stripArticle("radiohead"))
}

func TestStripArticle_TheInMiddle(t *testing.T) {
	// "the" in the middle must NOT be stripped
	assert.Equal(t, "love the beatles", stripArticle("love the beatles"))
}

// -------------------------------------------------------------------
// tokenSetSim
// -------------------------------------------------------------------

func TestTokenSetSim_Identical(t *testing.T) {
	assert.Equal(t, 1.0, tokenSetSim("hello world", "hello world"))
}

func TestTokenSetSim_DifferentOrder(t *testing.T) {
	// Same tokens, different order → should score high
	score := tokenSetSim("john paul jones", "paul john jones")
	assert.Greater(t, score, 0.9)
}

func TestTokenSetSim_ExtraToken(t *testing.T) {
	// "yellow" vs "yellow coldplay" — after alphabetical sort the sorted strings
	// are "yellow" vs "coldplay yellow"; edit-distance sim is ~0.4.
	// The important thing is it's greater than 0 and less than 1.
	score := tokenSetSim("yellow", "yellow coldplay")
	assert.Greater(t, score, 0.0)
	assert.Less(t, score, 1.0)
}

func TestTokenSetSim_BothEmpty(t *testing.T) {
	assert.Equal(t, 1.0, tokenSetSim("", ""))
}

func TestTokenSetSim_OneEmpty(t *testing.T) {
	assert.Equal(t, 0.0, tokenSetSim("hello", ""))
}

// -------------------------------------------------------------------
// durationFactor
// -------------------------------------------------------------------

func TestDurationFactor_NoPenalty(t *testing.T) {
	assert.Equal(t, 1.0, durationFactor(240, 245)) // 5 s diff
}

func TestDurationFactor_SmallDiff(t *testing.T) {
	assert.Equal(t, 1.0, durationFactor(240, 260)) // 20 s diff – still OK
}

func TestDurationFactor_MediumDiff(t *testing.T) {
	f := durationFactor(240, 300) // 60 s diff
	assert.Greater(t, f, 0.85)
	assert.Less(t, f, 1.0)
}

func TestDurationFactor_LargeDiff(t *testing.T) {
	f := durationFactor(240, 480) // 4 min diff
	assert.Less(t, f, 0.85)
}

func TestDurationFactor_MissingDuration(t *testing.T) {
	assert.Equal(t, 1.0, durationFactor(0, 300))
	assert.Equal(t, 1.0, durationFactor(300, 0))
	assert.Equal(t, 1.0, durationFactor(0, 0))
}

// -------------------------------------------------------------------
// pathStem
// -------------------------------------------------------------------

func TestPathStem_BasicFilename(t *testing.T) {
	assert.Equal(t, "bohemian rhapsody", pathStem("Queen/A Night at the Opera/Bohemian Rhapsody.flac"))
}

func TestPathStem_WithTrackNumber(t *testing.T) {
	assert.Equal(t, "bohemian rhapsody", pathStem("01 - Bohemian Rhapsody.mp3"))
}

func TestPathStem_WithDotTrackNumber(t *testing.T) {
	assert.Equal(t, "bohemian rhapsody", pathStem("01. Bohemian Rhapsody.flac"))
}

func TestPathStem_Empty(t *testing.T) {
	assert.Equal(t, "", pathStem(""))
}

func TestPathStem_StripsMusicAnnotation(t *testing.T) {
	// The annotation in the filename is also stripped by normFull
	assert.Equal(t, "yellow", pathStem("04 - Yellow (Live).flac"))
}

// -------------------------------------------------------------------
// songScore improvements
// -------------------------------------------------------------------

func childWithPath(title, artist, album, path string) *subsonic.Child {
	return &subsonic.Child{Title: title, Artist: artist, Album: album, Path: path}
}

func childWithDuration(title, artist, album string, dur int) *subsonic.Child {
	return &subsonic.Child{Title: title, Artist: artist, Album: album, Duration: dur}
}

func TestSongScore_RemasteredAlbumCountsAsExact(t *testing.T) {
	// After annotation stripping "Parachutes (Remastered)" == "Parachutes"
	a := child("Yellow", "Coldplay", "Parachutes")
	b := child("Yellow", "Coldplay", "Parachutes (Remastered)")
	assert.Equal(t, 1.0, songScore(a, b))
}

func TestSongScore_TheArticleIgnored(t *testing.T) {
	// "The Killers" and "Killers" should score the same as exact
	a := child("Mr. Brightside", "The Killers", "Hot Fuss")
	b := child("Mr. Brightside", "Killers", "Hot Fuss")
	assert.Equal(t, 1.0, songScore(a, b))
}

func TestSongScore_DurationPenaltyApplied(t *testing.T) {
	// Title and artist don't match exactly (slightly different) so the
	// early-return path is not taken, and the duration penalty is visible.
	a := childWithDuration("Hotel California", "Eagles", "Hotel California", 390)
	b := childWithDuration("Hotel Californya", "Eagles", "Hotel California", 900) // 510 s diff
	score := songScore(a, b)
	assert.Less(t, score, 1.0)
	assert.Greater(t, score, 0.0)
}

func TestSongScore_MissingArtistNeutral(t *testing.T) {
	// Source has no artist → should still score reasonably on title alone
	a := &subsonic.Child{Title: "Yellow", Artist: "", Album: ""}
	b := child("Yellow", "Coldplay", "Parachutes")
	score := songScore(a, b)
	assert.Greater(t, score, fuzzyThreshold)
}

func TestSongScore_PathStemBoost(t *testing.T) {
	// Both songs have matching filenames – score should be >= version without path
	aNoPath := child("Bohemian Rhapsody", "Queen", "A Night at the Opera")
	bNoPath := child("Bohemian Rhapsody", "Queen", "A Night at the Opera")
	scoreNoPath := songScore(aNoPath, bNoPath)

	a := childWithPath("Bohemian Rhapsody", "Queen", "A Night at the Opera",
		"Queen/A Night at the Opera/Bohemian Rhapsody.flac")
	b := childWithPath("Bohemian Rhapsody", "Queen", "A Night at the Opera",
		"Queen/ANATO/05-Bohemian Rhapsody.mp3")
	scoreWithPath := songScore(a, b)

	// With matching path the score should be at least as good
	assert.GreaterOrEqual(t, scoreWithPath, scoreNoPath)
}

func TestSongScore_PathStemMismatch(t *testing.T) {
	// Mismatching filenames should not boost the score
	a := childWithPath("Yellow", "Coldplay", "Parachutes",
		"Coldplay/Parachutes/04-Yellow.flac")
	b := childWithPath("Shiver", "Coldplay", "Parachutes",
		"Coldplay/Parachutes/01-Shiver.flac")
	score := songScore(a, b)
	assert.Less(t, score, fuzzyThreshold)
}

// -------------------------------------------------------------------
// Integration: Match with improved algorithm
// -------------------------------------------------------------------

func TestMatch_RemasteredAlbumMatchesExact(t *testing.T) {
	srv := testutil.NewFakeSubsonic(t)
	// Target has "(Remastered)" in the album name
	srv.SearchSongs = []testutil.FakeSong{
		{ID: "99", Title: "Yellow", Artist: "Coldplay", Album: "Parachutes (Remastered)"},
	}
	client := makeClient(t, srv)

	src := []*subsonic.Child{
		{ID: "1", Title: "Yellow", Artist: "Coldplay", Album: "Parachutes"},
	}
	results := Match(src, client, nil)

	require.Len(t, results, 1)
	// With annotation stripping, "Parachutes" == "Parachutes (Remastered)" → exact match
	assert.Equal(t, migration.StatusMatched, results[0].Status)
}

func TestMatch_TheArticleMatchesExact(t *testing.T) {
	srv := testutil.NewFakeSubsonic(t)
	// Target omits "The"
	srv.SearchSongs = []testutil.FakeSong{
		{ID: "99", Title: "Mr. Brightside", Artist: "Killers", Album: "Hot Fuss"},
	}
	client := makeClient(t, srv)

	src := []*subsonic.Child{
		{ID: "1", Title: "Mr. Brightside", Artist: "The Killers", Album: "Hot Fuss"},
	}
	results := Match(src, client, nil)

	require.Len(t, results, 1)
	assert.Equal(t, migration.StatusMatched, results[0].Status)
}
