package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/supersonic-app/go-subsonic/subsonic"
)

// -------------------------------------------------------------------
// State
// -------------------------------------------------------------------

type selectState struct {
	playlists []*subsonic.Playlist
	selected  map[int]bool
	cursor    int
}

func newSelectState(pls []*subsonic.Playlist) selectState {
	return selectState{
		playlists: pls,
		selected:  make(map[int]bool),
	}
}

// -------------------------------------------------------------------
// Update
// -------------------------------------------------------------------

func (m Model) updateSelect(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		st := &m.selectSt
		switch msg.String() {
		case "up", "k":
			if st.cursor > 0 {
				st.cursor--
			}
		case "down", "j":
			if st.cursor < len(st.playlists)-1 {
				st.cursor++
			}
		case " ":
			st.selected[st.cursor] = !st.selected[st.cursor]
		case "a":
			// Toggle all: if all selected → deselect all, else select all
			if len(st.selected) == len(st.playlists) {
				st.selected = make(map[int]bool)
			} else {
				for i := range st.playlists {
					st.selected[i] = true
				}
			}
		case "enter":
			var chosen []*subsonic.Playlist
			for i, pl := range st.playlists {
				if st.selected[i] {
					chosen = append(chosen, pl)
				}
			}
			if len(chosen) == 0 {
				return m, nil // nothing selected
			}
			return m, func() tea.Msg {
				return playlistsSelectedMsg{playlists: chosen}
			}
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
	selectTitle     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("12")).MarginBottom(1)
	selectCursor    = lipgloss.NewStyle().Foreground(lipgloss.Color("10")).Bold(true)
	selectChecked   = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	selectUnchecked = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	selectHelp      = lipgloss.NewStyle().Foreground(lipgloss.Color("8")).MarginTop(1)
	divider         = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
)

func viewSelect(st selectState, width, _ int) string {
	var b strings.Builder

	b.WriteString(selectTitle.Render("Playlisten zur Migration auswählen"))
	b.WriteString("\n")

	sep := divider.Render(strings.Repeat("─", min(width, 60)))
	b.WriteString(sep + "\n")

	for i, pl := range st.playlists {
		cursor := "  "
		if i == st.cursor {
			cursor = selectCursor.Render("> ")
		}

		checkbox := selectUnchecked.Render("[ ]")
		if st.selected[i] {
			checkbox = selectChecked.Render("[x]")
		}

		line := fmt.Sprintf("%s%s %-40s %4d Songs",
			cursor, checkbox, truncate(pl.Name, 40), pl.SongCount)
		b.WriteString(line + "\n")
	}

	b.WriteString(sep + "\n")
	b.WriteString(selectHelp.Render("↑↓/jk: navigieren  Space: auswählen  a: alle  Enter: starten  q: beenden"))

	return b.String()
}

func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-1]) + "…"
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
