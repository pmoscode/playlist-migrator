package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/supersonic-app/go-subsonic/subsonic"

	"github.com/pmoscode/playlist-migrator/migration"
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
	m := NewModel(nil, playlists("A", "B", "C"), "")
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
	m := NewModel(nil, playlists("A", "B", "C"), "")

	m2, _ := sendKey(m, "j")
	assert.Equal(t, 1, m2.(Model).selectSt.cursor)

	m3, _ := sendKey(m2.(Model), "k")
	assert.Equal(t, 0, m3.(Model).selectSt.cursor)
}

func TestSelectModel_CursorBounds(t *testing.T) {
	m := NewModel(nil, playlists("A"), "")
	// Can't go above 0
	m2, _ := sendKey(m, "k")
	assert.Equal(t, 0, m2.(Model).selectSt.cursor)
	// Can't go below last
	m3, _ := sendKey(m2.(Model), "j")
	assert.Equal(t, 0, m3.(Model).selectSt.cursor)
}

func TestSelectModel_AllToggle(t *testing.T) {
	m := NewModel(nil, playlists("A", "B", "C"), "")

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
	m := NewModel(nil, playlists("A", "B"), "")
	// No checkboxes ticked – Enter should stay on select screen
	m2, cmd := sendSpecialKey(m, tea.KeyEnter)
	assert.Equal(t, screenSelect, m2.(Model).screen)
	assert.Nil(t, cmd)
}

func TestSelectModel_EnterEmitsMsg(t *testing.T) {
	m := NewModel(nil, playlists("A", "B"), "")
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

// -------------------------------------------------------------------
// SummaryScreen
// -------------------------------------------------------------------

func summaryModel(results []importResult) Model {
	m := Model{screen: screenSummary}
	m.summarySt = newSummaryState(results)
	return m
}

func TestSummaryModel_DefaultCursorIsRestart(t *testing.T) {
	m := summaryModel(nil)
	assert.Equal(t, choiceRestart, m.summarySt.cursor)
}

func TestSummaryModel_ArrowMovesToQuit(t *testing.T) {
	m := summaryModel(nil)
	m2, _ := sendKey(m, "j")
	assert.Equal(t, choiceQuit, m2.(Model).summarySt.cursor)
}

func TestSummaryModel_ArrowMovesBack(t *testing.T) {
	m := summaryModel(nil)
	m2, _ := sendKey(m, "j")          // → quit
	m3, _ := sendKey(m2.(Model), "k") // → restart
	assert.Equal(t, choiceRestart, m3.(Model).summarySt.cursor)
}

func TestSummaryModel_TabToggles(t *testing.T) {
	m := summaryModel(nil)
	assert.Equal(t, choiceRestart, m.summarySt.cursor)

	m2, _ := sendSpecialKey(m, tea.KeyTab)
	assert.Equal(t, choiceQuit, m2.(Model).summarySt.cursor)

	m3, _ := sendSpecialKey(m2.(Model), tea.KeyTab)
	assert.Equal(t, choiceRestart, m3.(Model).summarySt.cursor)
}

func TestSummaryModel_EnterOnRestartEmitsRestartMsg(t *testing.T) {
	m := summaryModel(nil)
	// cursor starts on choiceRestart
	_, cmd := sendSpecialKey(m, tea.KeyEnter)
	require.NotNil(t, cmd)
	msg := cmd()
	_, ok := msg.(restartMsg)
	assert.True(t, ok)
}

func TestSummaryModel_EnterOnQuitQuits(t *testing.T) {
	m := summaryModel(nil)
	m2, _ := sendKey(m, "j") // move to quit
	_, cmd := sendSpecialKey(m2.(Model), tea.KeyEnter)
	require.NotNil(t, cmd)
	// tea.Quit returns a special BatchMsg; just ensure cmd is non-nil
	// and doesn't panic when executed.
	assert.NotPanics(t, func() { cmd() })
}

func TestSummaryModel_NKeyRestartsDirectly(t *testing.T) {
	m := summaryModel(nil)
	m.summarySt.cursor = choiceQuit // cursor is on quit
	_, cmd := sendKey(m, "n")       // 'n' always restarts
	require.NotNil(t, cmd)
	msg := cmd()
	_, ok := msg.(restartMsg)
	assert.True(t, ok)
}

func TestSummaryModel_QKeyQuitsDirectly(t *testing.T) {
	m := summaryModel(nil)
	m.summarySt.cursor = choiceRestart // cursor is on restart
	_, cmd := sendKey(m, "q")          // 'q' always quits
	require.NotNil(t, cmd)
	assert.NotPanics(t, func() { cmd() })
}

func TestRestartMsg_ResetsStateAndGoesToSelect(t *testing.T) {
	pls := playlists("A", "B")
	m := NewModel(nil, pls, "")
	// Simulate having done an import
	m.screen = screenSummary
	m.importResults = []importResult{{name: "A", matched: 5}}
	m.localPLs = []*migration.LocalPlaylist{{Name: "A"}}
	m.currentPLIdx = 1

	m2, _ := m.Update(restartMsg{})
	mm := m2.(Model)

	assert.Equal(t, screenSelect, mm.screen)
	assert.Nil(t, mm.importResults)
	assert.Nil(t, mm.localPLs)
	assert.Equal(t, 0, mm.currentPLIdx)
	// Select state is freshly initialised with the original playlists
	assert.Len(t, mm.selectSt.playlists, 2)
	assert.Empty(t, mm.selectSt.selected)
}

// -------------------------------------------------------------------
// ESC in ConflictScreen
// -------------------------------------------------------------------

func TestConflictModel_EscGoesBackToReview(t *testing.T) {
	songs := []migration.SongMatch{
		{Source: migration.SongInfo{Title: "X"}, Status: migration.StatusUnmatched},
	}
	m := conflictModel(songs)
	_, cmd := sendSpecialKey(m, tea.KeyEscape)
	require.NotNil(t, cmd)
	msg := cmd()
	_, ok := msg.(conflictsDoneMsg)
	assert.True(t, ok, "ESC should emit conflictsDoneMsg (back to review), not quit")
}

func TestConflictModel_QKeyQuitsProgram(t *testing.T) {
	songs := []migration.SongMatch{
		{Source: migration.SongInfo{Title: "X"}, Status: migration.StatusUnmatched},
	}
	m := conflictModel(songs)
	_, cmd := sendKey(m, "q")
	require.NotNil(t, cmd)
	// tea.Quit returns a quit command; just ensure it doesn't panic
	assert.NotPanics(t, func() { cmd() })
}

// -------------------------------------------------------------------
// Select: Tab toggles to migrations mode
// -------------------------------------------------------------------

func TestSelectModel_TabSwitchesToMigrationsMode(t *testing.T) {
	m := NewModel(nil, playlists("A", "B"), "")
	assert.Equal(t, selectModePlaylists, m.selectSt.mode)

	m2, _ := sendSpecialKey(m, tea.KeyTab)
	assert.Equal(t, selectModeMigrations, m2.(Model).selectSt.mode)
}

func TestSelectModel_TabSwitchesBackToPlaylistsMode(t *testing.T) {
	m := NewModel(nil, playlists("A"), "")
	m2, _ := sendSpecialKey(m, tea.KeyTab)          // → migrations
	m3, _ := sendSpecialKey(m2.(Model), tea.KeyTab) // → playlists
	assert.Equal(t, selectModePlaylists, m3.(Model).selectSt.mode)
}

// -------------------------------------------------------------------
// resumeMigrationMsg
// -------------------------------------------------------------------

func TestResumeMigrationMsg_GoesToReview(t *testing.T) {
	pl := &migration.LocalPlaylist{
		Name:  "Road Trip",
		Songs: []migration.SongMatch{{Source: migration.SongInfo{Title: "X"}, Status: migration.StatusMatched}},
	}
	m := NewModel(nil, playlists("A"), "")
	m2, _ := m.Update(resumeMigrationMsg{playlist: pl})
	mm := m2.(Model)

	assert.Equal(t, screenReview, mm.screen)
	require.Len(t, mm.localPLs, 1)
	assert.Equal(t, "Road Trip", mm.localPLs[0].Name)
}

// -------------------------------------------------------------------
// Source field position helpers
// -------------------------------------------------------------------

func TestBuildSourceFields_AllPresent(t *testing.T) {
	src := migration.SongInfo{Title: "Yellow", Artist: "Coldplay", Album: "Parachutes"}
	fields := buildSourceFields(src)
	require.Len(t, fields, 3)
	assert.Equal(t, "Yellow", fields[0].value)
	assert.Equal(t, "Coldplay", fields[1].value)
	assert.Equal(t, "Parachutes", fields[2].value)
}

func TestBuildSourceFields_NoArtistNoAlbum(t *testing.T) {
	src := migration.SongInfo{Title: "Unknown"}
	fields := buildSourceFields(src)
	require.Len(t, fields, 1)
	assert.Equal(t, "Unknown", fields[0].value)
}

func TestFieldAt_OnTitle(t *testing.T) {
	src := migration.SongInfo{Title: "Yellow", Artist: "Coldplay", Album: "Parachutes"}
	fields := buildSourceFields(src)
	// "Quelle:  " = 9 runes → title starts at col 9
	assert.Equal(t, "Yellow", fieldAt(fields, 9))
	assert.Equal(t, "Yellow", fieldAt(fields, 9+len("Yellow")-1))
}

func TestFieldAt_OnArtist(t *testing.T) {
	src := migration.SongInfo{Title: "Yellow", Artist: "Coldplay", Album: "Parachutes"}
	fields := buildSourceFields(src)
	// col 9 + len("Yellow") + len(" – ") = 9 + 6 + 3 = 18
	assert.Equal(t, "Coldplay", fieldAt(fields, 18))
}

func TestFieldAt_OnSeparator(t *testing.T) {
	src := migration.SongInfo{Title: "Yellow", Artist: "Coldplay"}
	fields := buildSourceFields(src)
	// col 9 + 6 = 15 is the " " before "–" → not a field
	assert.Equal(t, "", fieldAt(fields, 15))
}

func TestFieldAt_OutOfRange(t *testing.T) {
	src := migration.SongInfo{Title: "T", Artist: "A"}
	fields := buildSourceFields(src)
	assert.Equal(t, "", fieldAt(fields, 0))   // on "Quelle:  " label
	assert.Equal(t, "", fieldAt(fields, 999)) // beyond the line
}

// -------------------------------------------------------------------
// Mouse click in ConflictScreen
// -------------------------------------------------------------------

func sendMouseClick(m tea.Model, x, y int) (tea.Model, tea.Cmd) {
	return m.Update(tea.MouseMsg{
		X: x, Y: y,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
}

func TestConflictModel_MouseClickSelectsTitle(t *testing.T) {
	src := migration.SongInfo{Title: "Yellow", Artist: "Coldplay", Album: "Parachutes"}
	songs := []migration.SongMatch{
		{Source: src, Status: migration.StatusUnmatched},
	}
	m := conflictModel(songs)
	// "Quelle:  " = 9 runes → click col 10 is on "Yellow"
	m2, _ := sendMouseClick(m, 10, sourceInfoRow)
	assert.Equal(t, "Yellow", m2.(Model).conflictSt.selectedText)
}

func TestConflictModel_MouseClickSelectsArtist(t *testing.T) {
	src := migration.SongInfo{Title: "Yellow", Artist: "Coldplay", Album: "Parachutes"}
	songs := []migration.SongMatch{{Source: src, Status: migration.StatusUnmatched}}
	m := conflictModel(songs)
	// col 9 + 6 (Yellow) + 3 ( – ) = 18
	m2, _ := sendMouseClick(m, 18, sourceInfoRow)
	assert.Equal(t, "Coldplay", m2.(Model).conflictSt.selectedText)
}

func TestConflictModel_MouseClickDeselects(t *testing.T) {
	src := migration.SongInfo{Title: "Yellow", Artist: "Coldplay"}
	songs := []migration.SongMatch{{Source: src, Status: migration.StatusUnmatched}}
	m := conflictModel(songs)
	// First click → select "Yellow"
	m2, _ := sendMouseClick(m, 10, sourceInfoRow)
	assert.Equal(t, "Yellow", m2.(Model).conflictSt.selectedText)
	// Second click on same field → deselect
	m3, _ := sendMouseClick(m2.(Model), 10, sourceInfoRow)
	assert.Equal(t, "", m3.(Model).conflictSt.selectedText)
}

func TestConflictModel_MouseClickWrongRow(t *testing.T) {
	src := migration.SongInfo{Title: "Yellow", Artist: "Coldplay"}
	songs := []migration.SongMatch{{Source: src, Status: migration.StatusUnmatched}}
	m := conflictModel(songs)
	// Click on wrong row → no selection
	m2, _ := sendMouseClick(m, 10, 5)
	assert.Equal(t, "", m2.(Model).conflictSt.selectedText)
}

func TestConflictModel_FKeyWithSelectionPreFillsSearch(t *testing.T) {
	src := migration.SongInfo{Title: "Yellow", Artist: "Coldplay"}
	songs := []migration.SongMatch{{Source: src, Status: migration.StatusUnmatched}}
	m := conflictModel(songs)
	m.conflictSt.selectedText = "Coldplay"

	m2, _ := sendKey(m, "f")
	mm := m2.(Model)
	// Should open search (not auto-retry)
	assert.True(t, mm.conflictSt.searching)
	assert.Equal(t, "Coldplay", mm.conflictSt.searchInput.Value())
	assert.Equal(t, "", mm.conflictSt.selectedText) // cleared after use
}

func TestConflictModel_FKeyWithoutSelectionRunsAutoRetry(t *testing.T) {
	tgt := migration.SongInfo{ID: "t1", Title: "Yellow", Artist: "Coldplay"}
	songs := []migration.SongMatch{
		{Source: migration.SongInfo{Title: "Yellow", Artist: "Coldplay"},
			Target: &tgt, Confidence: 0.9, Status: migration.StatusFuzzy},
	}
	m := conflictModel(songs)
	// No selectedText → 'f' should trigger auto-retry (retrying = true)
	m2, cmd := sendKey(m, "f")
	mm := m2.(Model)
	assert.True(t, mm.conflictSt.retrying)
	assert.False(t, mm.conflictSt.searching)
	assert.NotNil(t, cmd) // retryMatchCmd is returned
}
