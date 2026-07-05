package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// -------------------------------------------------------------------
// State
// -------------------------------------------------------------------

type summaryChoice int

const (
	choiceRestart summaryChoice = iota
	choiceQuit
)

type summaryState struct {
	results []importResult
	cursor  summaryChoice
}

func newSummaryState(results []importResult) summaryState {
	return summaryState{results: results}
}

// -------------------------------------------------------------------
// Update
// -------------------------------------------------------------------

func (m Model) updateSummary(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "up", "k", "left", "h":
			m.summarySt.cursor = choiceRestart
		case "down", "j", "right", "l":
			m.summarySt.cursor = choiceQuit
		case "tab":
			if m.summarySt.cursor == choiceRestart {
				m.summarySt.cursor = choiceQuit
			} else {
				m.summarySt.cursor = choiceRestart
			}
		case "enter", " ":
			if m.summarySt.cursor == choiceRestart {
				return m, func() tea.Msg { return restartMsg{} }
			}
			return m, tea.Quit
		case "n":
			return m, func() tea.Msg { return restartMsg{} }
		case "q", "esc":
			return m, tea.Quit
		}
	}
	return m, nil
}

// -------------------------------------------------------------------
// View
// -------------------------------------------------------------------

var (
	summaryTitle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("12"))
	summaryOK    = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	summaryErr   = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	summaryMeta  = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))

	summaryChoiceActive = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("0")).
				Background(lipgloss.Color("12"))
	summaryChoiceIdle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("12"))

	summaryPrompt = lipgloss.NewStyle().Foreground(lipgloss.Color("15"))
	summaryHelp2  = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
)

func viewSummary(st summaryState, width, _ int) string {
	var b strings.Builder
	sep := divider.Render(strings.Repeat("─", min(width, 50)))

	b.WriteString(summaryTitle.Render("Import abgeschlossen") + "\n")
	b.WriteString(sep + "\n")

	for _, r := range st.results {
		if r.err != nil {
			b.WriteString(summaryErr.Render(fmt.Sprintf("✗  %-30s  Fehler: %v", r.name, r.err)) + "\n")
		} else {
			b.WriteString(summaryOK.Render(fmt.Sprintf("✓  %-30s  erstellt", r.name)) + "\n")
		}
		b.WriteString(summaryMeta.Render(fmt.Sprintf("   Songs migriert: %d   übersprungen: %d", r.matched, r.skipped)) + "\n")
	}

	b.WriteString(sep + "\n")
	b.WriteString("\n")
	b.WriteString(summaryPrompt.Render("Was möchtest du als nächstes tun?") + "\n\n")

	// Choice buttons – padding as plain spaces so alignment is predictable
	restartLabel := "  ↺  Weiteren Import starten  "
	quitLabel := "  ✕  Beenden  "
	var restart, quit string
	if st.cursor == choiceRestart {
		restart = summaryChoiceActive.Render(restartLabel)
		quit = summaryChoiceIdle.Render(quitLabel)
	} else {
		restart = summaryChoiceIdle.Render(restartLabel)
		quit = summaryChoiceActive.Render(quitLabel)
	}
	b.WriteString(restart + "   " + quit + "\n\n")

	b.WriteString(summaryHelp2.Render("←→ / Tab: wechseln   Enter: bestätigen   n: neuer Import   q: beenden"))

	return b.String()
}
