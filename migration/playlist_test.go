package migration

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// helpers ----------------------------------------------------------------

func song(status MatchStatus, hasTarget bool) SongMatch {
	s := SongMatch{
		Source: SongInfo{ID: "1", Title: "T", Artist: "A"},
		Status: status,
	}
	if hasTarget {
		t := SongInfo{ID: "99", Title: "T", Artist: "A"}
		s.Target = &t
	}
	return s
}

// UnresolvedCount --------------------------------------------------------

func TestUnresolvedCount_AllMatched(t *testing.T) {
	pl := &LocalPlaylist{Songs: []SongMatch{
		song(StatusMatched, true),
		song(StatusManual, true),
	}}
	assert.Equal(t, 0, pl.UnresolvedCount())
}

func TestUnresolvedCount_Mixed(t *testing.T) {
	pl := &LocalPlaylist{Songs: []SongMatch{
		song(StatusMatched, true),
		song(StatusFuzzy, true),
		song(StatusUnmatched, false),
		song(StatusSkipped, false),
	}}
	assert.Equal(t, 2, pl.UnresolvedCount())
}

func TestUnresolvedCount_OnlyFuzzy(t *testing.T) {
	pl := &LocalPlaylist{Songs: []SongMatch{
		song(StatusFuzzy, true),
		song(StatusFuzzy, true),
	}}
	assert.Equal(t, 2, pl.UnresolvedCount())
}

// TargetIDs --------------------------------------------------------------

func TestTargetIDs_ExcludesSkipped(t *testing.T) {
	pl := &LocalPlaylist{Songs: []SongMatch{
		song(StatusMatched, true),
		song(StatusSkipped, true), // has target but skipped
	}}
	ids := pl.TargetIDs()
	assert.Len(t, ids, 1)
	assert.Equal(t, "99", ids[0])
}

func TestTargetIDs_ExcludesNilTarget(t *testing.T) {
	pl := &LocalPlaylist{Songs: []SongMatch{
		song(StatusMatched, true),
		song(StatusUnmatched, false), // no target
	}}
	ids := pl.TargetIDs()
	assert.Len(t, ids, 1)
}

func TestTargetIDs_Order(t *testing.T) {
	tgt := func(id string) *SongInfo { return &SongInfo{ID: id} }
	pl := &LocalPlaylist{Songs: []SongMatch{
		{Source: SongInfo{ID: "s1"}, Target: tgt("t1"), Status: StatusMatched},
		{Source: SongInfo{ID: "s2"}, Target: tgt("t2"), Status: StatusManual},
		{Source: SongInfo{ID: "s3"}, Target: tgt("t3"), Status: StatusMatched},
	}}
	ids := pl.TargetIDs()
	assert.Equal(t, []string{"t1", "t2", "t3"}, ids)
}

func TestTargetIDs_Empty(t *testing.T) {
	pl := &LocalPlaylist{}
	assert.Empty(t, pl.TargetIDs())
}

// Stats ------------------------------------------------------------------

func TestStats_AllStatuses(t *testing.T) {
	pl := &LocalPlaylist{Songs: []SongMatch{
		song(StatusMatched, true),
		song(StatusManual, true),
		song(StatusFuzzy, true),
		song(StatusFuzzy, true),
		song(StatusUnmatched, false),
		song(StatusSkipped, false),
		song(StatusSkipped, false),
	}}
	matched, fuzzy, unmatched, skipped := pl.Stats()
	assert.Equal(t, 2, matched)
	assert.Equal(t, 2, fuzzy)
	assert.Equal(t, 1, unmatched)
	assert.Equal(t, 2, skipped)
}

func TestStats_Empty(t *testing.T) {
	pl := &LocalPlaylist{}
	matched, fuzzy, unmatched, skipped := pl.Stats()
	assert.Equal(t, 0, matched)
	assert.Equal(t, 0, fuzzy)
	assert.Equal(t, 0, unmatched)
	assert.Equal(t, 0, skipped)
}

// SongInfo.String --------------------------------------------------------

func TestSongInfoString_WithArtist(t *testing.T) {
	s := SongInfo{Title: "Yellow", Artist: "Coldplay"}
	assert.Equal(t, "Yellow – Coldplay", s.String())
}

func TestSongInfoString_NoArtist(t *testing.T) {
	s := SongInfo{Title: "Unknown"}
	assert.Equal(t, "Unknown", s.String())
}
