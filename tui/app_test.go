package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/supersonic-app/go-subsonic/subsonic"

	"playlist-migrator/migration"
)

// -------------------------------------------------------------------
// helpers
// -------------------------------------------------------------------

func playlists(names ...string) []*subsonic.Playlist {
	out := make([]*subsonic.Playlist, len(names))
	for i, n := range names {
		out[i] = &subsonic.Playlist{ID: string(rune('1' + i)), Name: n, SongCount: 5}
	}
	return out
}

func sendKey(m tea.Model, key string) (tea.Model, tea.Cmd) {
	return m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
}

func sendSpecialKey(m tea.Model, t tea.KeyType) (tea.Model, tea.Cmd) {
	return m.Update(tea.KeyMsg{Type: t})
}

// -------------------------------------------------------------------
// SelectScreen
// -------------------------------------------------------------------

func TestSelectModel_SpaceToggles(t *testing.T) {
	m := NewModel(nil, playlists("A", "B", "C"))
	require.Equal(t, screenSelect, m.screen)
	assert.False(t, m.selectSt.selected[0])

	m2, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(" ")})
	mm := m2.(Model)
	assert.True(t, mm.selectSt.selected[0])

	// Toggle off
	m3, _ := mm.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(" ")})
	mm3 := m3.(Model)
	assert.False(t, mm3.selectSt.selected[0])
}

func TestSelectModel_CursorMovement(t *testing.T) {
	m := NewModel(nil, playlists("A", "B", "C"))

	m2, _ := sendKey(m, "j")
	assert.Equal(t, 1, m2.(Model).selectSt.cursor)

	m3, _ := sendKey(m2.(Model), "k")
	assert.Equal(t, 0, m3.(Model).selectSt.cursor)
}

func TestSelectModel_CursorBounds(t *testing.T) {
	m := NewModel(nil, playlists("A"))
	// Can't go above 0
	m2, _ := sendKey(m, "k")
	assert.Equal(t, 0, m2.(Model).selectSt.cursor)
	// Can't go below last
	m3, _ := sendKey(m2.(Model), "j")
	assert.Equal(t, 0, m3.(Model).selectSt.cursor)
}

func TestSelectModel_AllToggle(t *testing.T) {
	m := NewModel(nil, playlists("A", "B", "C"))

	// Select all
	m2, _ := sendKey(m, "a")
	mm := m2.(Model)
	assert.Len(t, mm.selectSt.selected, 3)
	for i := range 3 {
		assert.True(t, mm.selectSt.selected[i])
	}

	// Deselect all
	m3, _ := sendKey(mm, "a")
	mm3 := m3.(Model)
	assert.Len(t, mm3.selectSt.selected, 0)
}

func TestSelectModel_EnterNoSelection(t *testing.T) {
	m := NewModel(nil, playlists("A", "B"))
	// No checkboxes ticked – Enter should stay on select screen
	m2, cmd := sendSpecialKey(m, tea.KeyEnter)
	assert.Equal(t, screenSelect, m2.(Model).screen)
	assert.Nil(t, cmd)
}

func TestSelectModel_EnterEmitsMsg(t *testing.T) {
	m := NewModel(nil, playlists("A", "B"))
	// Select first
	m2, _ := sendKey(m, " ")
	// Press Enter
	_, cmd := sendSpecialKey(m2.(Model), tea.KeyEnter)
	require.NotNil(t, cmd)
	msg := cmd()
	_, ok := msg.(playlistsSelectedMsg)
	assert.True(t, ok)
}

// -------------------------------------------------------------------
// ReviewScreen
// -------------------------------------------------------------------

func reviewModel(songs []migration.SongMatch) Model {
	pl := &migration.LocalPlaylist{Name: "Test", Songs: songs}
	m := Model{screen: screenReview}
	m.reviewSt = newReviewState(pl)
	return m
}

func TestReviewModel_DeleteSong(t *testing.T) {
	songs := []migration.SongMatch{
		{Source: migration.SongInfo{Title: "Song A"}, Status: migration.StatusMatched},
		{Source: migration.SongInfo{Title: "Song B"}, Status: migration.StatusMatched},
	}
	m := reviewModel(songs)
	m2, _ := sendKey(m, "d")
	pl := m2.(Model).reviewSt.playlist
	assert.Equal(t, migration.StatusSkipped, pl.Songs[0].Status)
	assert.Equal(t, migration.StatusMatched, pl.Songs[1].Status)
}

func TestReviewModel_CursorMovement(t *testing.T) {
	songs := []migration.SongMatch{
		{Source: migration.SongInfo{Title: "A"}, Status: migration.StatusMatched},
		{Source: migration.SongInfo{Title: "B"}, Status: migration.StatusMatched},
	}
	m := reviewModel(songs)
	m2, _ := sendKey(m, "j")
	assert.Equal(t, 1, m2.(Model).reviewSt.cursor)
	m3, _ := sendKey(m2.(Model), "k")
	assert.Equal(t, 0, m3.(Model).reviewSt.cursor)
}

func TestReviewModel_CursorUpperBound(t *testing.T) {
	songs := []migration.SongMatch{
		{Source: migration.SongInfo{Title: "A"}, Status: migration.StatusMatched},
	}
	m := reviewModel(songs)
	m2, _ := sendKey(m, "j") // already at last item
	assert.Equal(t, 0, m2.(Model).reviewSt.cursor)
}

func TestReviewModel_EnterWithConflictsOpensConflict(t *testing.T) {
	songs := []migration.SongMatch{
		{Source: migration.SongInfo{Title: "X"}, Status: migration.StatusUnmatched},
	}
	m := reviewModel(songs)
	m.mig = nil // not needed for screen switch
	m2, _ := sendSpecialKey(m, tea.KeyEnter)
	assert.Equal(t, screenConflict, m2.(Model).screen)
}

// -------------------------------------------------------------------
// ConflictScreen
// -------------------------------------------------------------------

func conflictModel(songs []migration.SongMatch) Model {
	pl := &migration.LocalPlaylist{Name: "P", Songs: songs}
	m := Model{screen: screenConflict}
	m.conflictSt = newConflictState(nil, pl)
	return m
}

func TestConflictModel_SkipSong(t *testing.T) {
	tgt := migration.SongInfo{ID: "t1", Title: "Yellow", Artist: "Coldplay"}
	songs := []migration.SongMatch{
		{
			Source:     migration.SongInfo{Title: "Yellow", Artist: "Coldplay"},
			Target:     &tgt,
			Confidence: 0.9,
			Status:     migration.StatusFuzzy,
		},
	}
	m := conflictModel(songs)
	m2, cmd := sendKey(m, "d")
	pl := m2.(Model).conflictSt.playlist
	assert.Equal(t, migration.StatusSkipped, pl.Songs[0].Status)
	// All conflicts resolved → should emit conflictsDoneMsg
	require.NotNil(t, cmd)
	msg := cmd()
	_, ok := msg.(conflictsDoneMsg)
	assert.True(t, ok)
}

func TestConflictModel_AcceptFuzzy(t *testing.T) {
	tgt := migration.SongInfo{ID: "t1", Title: "Yellow", Artist: "Coldplay"}
	songs := []migration.SongMatch{
		{
			Source:     migration.SongInfo{Title: "Yellow", Artist: "Coldplay"},
			Target:     &tgt,
			Confidence: 0.9,
			Status:     migration.StatusFuzzy,
		},
	}
	m := conflictModel(songs)
	m2, cmd := sendSpecialKey(m, tea.KeyEnter)
	pl := m2.(Model).conflictSt.playlist
	assert.Equal(t, migration.StatusMatched, pl.Songs[0].Status)
	require.NotNil(t, cmd)
	msg := cmd()
	_, ok := msg.(conflictsDoneMsg)
	assert.True(t, ok)
}
