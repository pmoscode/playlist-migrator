package tui

import (
	"github.com/charmbracelet/bubbletea"
	"github.com/supersonic-app/go-subsonic/subsonic"

	"github.com/pmoscode/playlist-migrator/migration"
	"github.com/pmoscode/playlist-migrator/migrator"
)

// -------------------------------------------------------------------
// Screen IDs
// -------------------------------------------------------------------

type screenID int

const (
	screenSelect screenID = iota
	screenProgress
	screenReview
	screenConflict
	screenSummary
)

// -------------------------------------------------------------------
// Cross-screen messages
// -------------------------------------------------------------------

type playlistsSelectedMsg struct{ playlists []*subsonic.Playlist }
type allExtractedMsg struct{ playlists []*migration.LocalPlaylist }
type conflictsDoneMsg struct{}
type reviewNextMsg struct{}
type restartMsg struct{}

// importResult holds the outcome of importing one playlist.
type importResult struct {
	name    string
	matched int
	skipped int
	err     error
}

// -------------------------------------------------------------------
// Root model
// -------------------------------------------------------------------

// Model is the root Bubbletea model that owns all screen state and
// routes messages to the active screen.
type Model struct {
	screen screenID
	mig    *migrator.Migrator
	width  int
	height int
	err    error

	// Shared data flowing between screens
	sourcePlaylists []*subsonic.Playlist
	selectedPLs     []*subsonic.Playlist
	localPLs        []*migration.LocalPlaylist
	currentPLIdx    int
	importResults   []importResult
	migrationDir    string // directory that holds .migration.json files

	// Per-screen state
	selectSt   selectState
	progressSt progressState
	reviewSt   reviewState
	conflictSt conflictState
	summarySt  summaryState
}

// NewModel creates the root model ready for the select screen.
func NewModel(mig *migrator.Migrator, playlists []*subsonic.Playlist, migrationDir string) Model {
	m := Model{
		screen:          screenSelect,
		mig:             mig,
		sourcePlaylists: playlists,
		migrationDir:    migrationDir,
	}
	m.selectSt = newSelectState(playlists, migrationDir)
	return m
}

// Run starts the TUI application.
func Run(mig *migrator.Migrator, playlists []*subsonic.Playlist, migrationDir string) error {
	p := tea.NewProgram(
		NewModel(mig, playlists, migrationDir),
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(), // enables click events without full motion tracking
	)
	_, err := p.Run()
	return err
}

// -------------------------------------------------------------------
// Bubbletea interface
// -------------------------------------------------------------------

func (m Model) Init() tea.Cmd {
	return nil
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil

	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}

	// ---- Screen transition messages --------------------------------

	case playlistsSelectedMsg:
		m.selectedPLs = msg.playlists
		m.progressSt = newProgressState(m.mig, msg.playlists)
		m.screen = screenProgress
		return m, m.progressSt.init()

	case allExtractedMsg:
		m.localPLs = msg.playlists
		m.currentPLIdx = 0
		if len(m.localPLs) == 0 {
			m.summarySt = newSummaryState(m.importResults)
			m.screen = screenSummary
			return m, nil
		}
		m.reviewSt = newReviewState(m.localPLs[m.currentPLIdx])
		m.screen = screenReview
		return m, nil

	case conflictsDoneMsg:
		// Conflicts resolved → back to review for the same playlist
		m.reviewSt = newReviewState(m.localPLs[m.currentPLIdx])
		m.screen = screenReview
		return m, nil

	case reviewNextMsg:
		// Current playlist imported; advance to next
		m.currentPLIdx++
		if m.currentPLIdx >= len(m.localPLs) {
			m.summarySt = newSummaryState(m.importResults)
			m.screen = screenSummary
			return m, nil
		}
		m.reviewSt = newReviewState(m.localPLs[m.currentPLIdx])
		m.screen = screenReview
		return m, nil

	case restartMsg:
		// Reset all transient state and return to the playlist select screen.
		// Re-scan imported IDs so freshly imported playlists show ✓.
		m.selectedPLs = nil
		m.localPLs = nil
		m.currentPLIdx = 0
		m.importResults = nil
		m.selectSt = newSelectState(m.sourcePlaylists, m.migrationDir)
		m.screen = screenSelect
		return m, nil

	case resumeMigrationMsg:
		// Load a saved migration and jump straight to the review screen.
		m.localPLs = []*migration.LocalPlaylist{msg.playlist}
		m.currentPLIdx = 0
		m.importResults = nil
		m.reviewSt = newReviewState(msg.playlist)
		m.screen = screenReview
		return m, nil

	case errMsg:
		// Non-fatal error: stay on current screen, could display a notice.
		// For now just ignore (the select screen shows it inline).
		return m, nil
	}

	// ---- Delegate to active screen ---------------------------------
	switch m.screen {
	case screenSelect:
		return m.updateSelect(msg)
	case screenProgress:
		return m.updateProgress(msg)
	case screenReview:
		return m.updateReview(msg)
	case screenConflict:
		return m.updateConflict(msg)
	case screenSummary:
		return m.updateSummary(msg)
	}
	return m, nil
}

func (m Model) View() string {
	switch m.screen {
	case screenSelect:
		return viewSelect(m.selectSt, m.width, m.height)
	case screenProgress:
		return viewProgress(m.progressSt, m.width, m.height)
	case screenReview:
		return viewReview(m.reviewSt, m.width, m.height)
	case screenConflict:
		return viewConflict(m.conflictSt, m.width, m.height)
	case screenSummary:
		return viewSummary(m.summarySt, m.width, m.height)
	}
	return ""
}
