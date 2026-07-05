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

type summaryState struct {
	results []importResult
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
		case "q", "esc", "enter":
			return m, tea.Quit
		}
	}
	_ = msg
	return m, nil
}

// -------------------------------------------------------------------
// View
// -------------------------------------------------------------------

var (
	summaryTitle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("12")).MarginBottom(1)
	summaryOK    = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	summaryErr   = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	summaryMeta  = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	summaryHelp2 = lipgloss.NewStyle().Foreground(lipgloss.Color("8")).MarginTop(1)
)

func viewSummary(st summaryState, width, _ int) string {
	var b strings.Builder

	b.WriteString(summaryTitle.Render("Import abgeschlossen") + "\n")
	sep := divider.Render(strings.Repeat("─", min(width, 50)))
	b.WriteString(sep + "\n")

	for _, r := range st.results {
		if r.err != nil {
			b.WriteString(summaryErr.Render(fmt.Sprintf("✗  %-30s  Fehler: %v", r.name, r.err)) + "\n")
		} else {
			b.WriteString(summaryOK.Render(fmt.Sprintf("✓  %-30s  erstellt", r.name)) + "\n")
		}
		b.WriteString(summaryMeta.Render(
			fmt.Sprintf("   Songs migriert: %d   übersprungen: %d\n", r.matched, r.skipped),
		))
	}

	b.WriteString(sep + "\n")
	b.WriteString(summaryHelp2.Render("q / Enter: beenden"))

	return b.String()
}
