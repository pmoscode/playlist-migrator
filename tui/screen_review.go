package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/pmoscode/playlist-migrator/migration"
)

// -------------------------------------------------------------------
// State
// -------------------------------------------------------------------

type reviewState struct {
	playlist  *migration.LocalPlaylist
	cursor    int
	editName  bool
	nameInput textinput.Model
	status    string // transient status message
}

func newReviewState(pl *migration.LocalPlaylist) reviewState {
	ti := textinput.New()
	ti.CharLimit = 100
	return reviewState{playlist: pl, nameInput: ti}
}

// -------------------------------------------------------------------
// Commands
// -------------------------------------------------------------------

type importDoneMsg struct{ result importResult }

func doImportCmd(mig interface {
	Import(*migration.LocalPlaylist) error
}, pl *migration.LocalPlaylist) tea.Cmd {
	return func() tea.Msg {
		matched, _, _, skipped := pl.Stats()
		err := mig.Import(pl)
		return importDoneMsg{result: importResult{
			name:    pl.Name,
			matched: matched,
			skipped: skipped,
			err:     err,
		}}
	}
}

// -------------------------------------------------------------------
// Update
// -------------------------------------------------------------------

func (m Model) updateReview(msg tea.Msg) (tea.Model, tea.Cmd) {
	st := &m.reviewSt

	// Text-input mode for renaming
	if st.editName {
		switch msg := msg.(type) {
		case tea.KeyMsg:
			switch msg.String() {
			case "enter":
				if v := strings.TrimSpace(st.nameInput.Value()); v != "" {
					st.playlist.Name = v
					_ = migration.Update(st.playlist)
				}
				st.editName = false
				return m, nil
			case "esc":
				st.editName = false
				return m, nil
			}
		}
		var cmd tea.Cmd
		st.nameInput, cmd = st.nameInput.Update(msg)
		return m, cmd
	}

	switch msg := msg.(type) {
	case tea.KeyMsg:
		pl := st.playlist
		switch msg.String() {
		case "up", "k":
			if st.cursor > 0 {
				st.cursor--
			}
		case "down", "j":
			if st.cursor < len(pl.Songs)-1 {
				st.cursor++
			}
		case "d":
			if len(pl.Songs) > 0 {
				pl.Songs[st.cursor].Status = migration.StatusSkipped
				_ = migration.Update(pl)
				st.status = fmt.Sprintf("Song übersprungen: %s", pl.Songs[st.cursor].Source.String())
			}
		case "e":
			st.nameInput.SetValue(pl.Name)
			st.nameInput.Focus()
			st.editName = true
			return m, textinput.Blink
		case "c":
			// Open conflict screen if there are unresolved items
			if pl.UnresolvedCount() > 0 {
				m.conflictSt = newConflictState(m.mig, pl)
				m.screen = screenConflict
				return m, nil
			}
			st.status = "Keine offenen Konflikte."
		case "enter":
			if pl.UnresolvedCount() > 0 {
				m.conflictSt = newConflictState(m.mig, pl)
				m.screen = screenConflict
				return m, nil
			}
			// Import
			return m, doImportCmd(m.mig, pl)
		case "q", "esc":
			return m, tea.Quit
		}

	case importDoneMsg:
		m.importResults = append(m.importResults, msg.result)
		if msg.result.err != nil {
			m.reviewSt.status = "Fehler beim Import: " + msg.result.err.Error()
			return m, nil
		}
		return m, func() tea.Msg { return reviewNextMsg{} }
	}

	return m, nil
}

// -------------------------------------------------------------------
// View
// -------------------------------------------------------------------

var (
	reviewTitle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("12"))
	reviewCursor  = lipgloss.NewStyle().Foreground(lipgloss.Color("10")).Bold(true)
	reviewMatched = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	reviewFuzzy   = lipgloss.NewStyle().Foreground(lipgloss.Color("11"))
	reviewMissing = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	reviewSkipped = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	reviewHelp    = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	reviewStatus  = lipgloss.NewStyle().Foreground(lipgloss.Color("14"))
)

func viewReview(st reviewState, width, height int) string {
	var b strings.Builder
	pl := st.playlist

	// Header
	matched, fuzzy, unmatched, skipped := pl.Stats()
	header := fmt.Sprintf("%s  [%d matched | %d fuzzy | %d unmatched | %d skipped]",
		pl.Name, matched, fuzzy, unmatched, skipped)
	b.WriteString(reviewTitle.Render(header) + "\n")

	sep := divider.Render(strings.Repeat("─", min(width, 70)))
	b.WriteString(sep + "\n")

	// Name edit input
	if st.editName {
		b.WriteString("Neuer Name: " + st.nameInput.View() + "\n")
		b.WriteString(sep + "\n")
	}

	// Song list (scrollable window)
	visibleLines := height - 8
	if visibleLines < 5 {
		visibleLines = 5
	}
	start := 0
	if st.cursor >= visibleLines {
		start = st.cursor - visibleLines + 1
	}
	end := start + visibleLines
	if end > len(pl.Songs) {
		end = len(pl.Songs)
	}

	for i := start; i < end; i++ {
		song := pl.Songs[i]
		cur := "  "
		if i == st.cursor {
			cur = reviewCursor.Render("> ")
		}

		icon, style := songStatusDisplay(song.Status)
		nameStr := truncate(song.Source.String(), 50)
		if song.Target != nil && song.Status != migration.StatusSkipped {
			if song.Status == migration.StatusFuzzy {
				nameStr += fmt.Sprintf(" → %s", truncate(song.Target.String(), 25))
			}
		}
		line := fmt.Sprintf("%s%s %s", cur, icon, nameStr)
		b.WriteString(style.Render(line) + "\n")
	}

	b.WriteString(sep + "\n")

	if st.status != "" {
		b.WriteString(reviewStatus.Render(st.status) + "\n")
	}

	unres := pl.UnresolvedCount()
	var hint string
	if unres > 0 {
		hint = fmt.Sprintf("c/Enter: %d Konflikte lösen  ", unres)
	} else {
		hint = "Enter: importieren  "
	}
	b.WriteString(reviewHelp.Render(hint + "↑↓: navigieren  d: überspringen  e: umbenennen  q: beenden"))

	return b.String()
}

func songStatusDisplay(status migration.MatchStatus) (string, lipgloss.Style) {
	switch status {
	case migration.StatusMatched, migration.StatusManual:
		return "✓", reviewMatched
	case migration.StatusFuzzy:
		return "~", reviewFuzzy
	case migration.StatusSkipped:
		return "-", reviewSkipped
	default:
		return "✗", reviewMissing
	}
}
