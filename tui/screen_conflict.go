package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/supersonic-app/go-subsonic/subsonic"

	"playlist-migrator/migration"
	"playlist-migrator/migrator"
)

// -------------------------------------------------------------------
// State
// -------------------------------------------------------------------

type conflictState struct {
	mig interface {
		SearchTarget(string) ([]*subsonic.Child, error)
	}
	playlist     *migration.LocalPlaylist
	conflictIdxs []int // indices into playlist.Songs that need resolution
	current      int

	// Search sub-state
	searching    bool
	searchInput  textinput.Model
	searchResult []*subsonic.Child
	searchCursor int
	searching_   bool // true while HTTP request is in flight
	searchErr    string
}

func newConflictState(mig *migrator.Migrator, pl *migration.LocalPlaylist) conflictState {
	ti := textinput.New()
	ti.Placeholder = "Suchbegriff eingeben…"
	ti.CharLimit = 120

	// Collect indices of unresolved songs
	var idxs []int
	for i, s := range pl.Songs {
		if s.Status == migration.StatusFuzzy || s.Status == migration.StatusUnmatched {
			idxs = append(idxs, i)
		}
	}
	return conflictState{
		mig:          mig,
		playlist:     pl,
		conflictIdxs: idxs,
		searchInput:  ti,
	}
}

func (cs conflictState) currentSong() *migration.SongMatch {
	if cs.current >= len(cs.conflictIdxs) {
		return nil
	}
	idx := cs.conflictIdxs[cs.current]
	return &cs.playlist.Songs[idx]
}

// -------------------------------------------------------------------
// Messages
// -------------------------------------------------------------------

type searchResultMsg struct {
	songs []*subsonic.Child
	err   error
}

func searchCmd(mig interface {
	SearchTarget(string) ([]*subsonic.Child, error)
}, query string) tea.Cmd {
	return func() tea.Msg {
		songs, err := mig.SearchTarget(query)
		return searchResultMsg{songs: songs, err: err}
	}
}

// -------------------------------------------------------------------
// Update
// -------------------------------------------------------------------

func (m Model) updateConflict(msg tea.Msg) (tea.Model, tea.Cmd) {
	st := &m.conflictSt

	// Search-input mode
	if st.searching {
		switch msg := msg.(type) {
		case searchResultMsg:
			st.searching_ = false
			if msg.err != nil {
				st.searchErr = "Fehler: " + msg.err.Error()
			} else {
				st.searchResult = msg.songs
				st.searchCursor = 0
				st.searchErr = ""
			}
			return m, nil

		case tea.KeyMsg:
			switch msg.String() {
			case "enter":
				query := strings.TrimSpace(st.searchInput.Value())
				if query == "" {
					return m, nil
				}
				if len(st.searchResult) > 0 {
					// Pick currently highlighted result
					picked := st.searchResult[st.searchCursor]
					tgt := migration.SongInfo{
						ID:       picked.ID,
						Title:    picked.Title,
						Artist:   picked.Artist,
						Album:    picked.Album,
						Duration: picked.Duration,
					}
					song := st.currentSong()
					song.Target = &tgt
					song.Status = migration.StatusManual
					song.Confidence = 1.0
					_ = migration.Update(st.playlist)
					st.searching = false
					st.searchResult = nil
					return m, advanceConflict(st)
				}
				// No results yet – trigger search
				st.searching_ = true
				st.searchErr = ""
				return m, searchCmd(st.mig, query)
			case "up", "k":
				if st.searchCursor > 0 {
					st.searchCursor--
				}
			case "down", "j":
				if st.searchCursor < len(st.searchResult)-1 {
					st.searchCursor++
				}
			case "esc":
				st.searching = false
				st.searchResult = nil
				return m, nil
			}
		}

		var cmd tea.Cmd
		st.searchInput, cmd = st.searchInput.Update(msg)
		return m, cmd
	}

	// Normal conflict resolution mode
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "enter":
			// Accept the fuzzy suggestion (or mark unmatched as skipped if no target)
			song := st.currentSong()
			if song == nil {
				break
			}
			if song.Target != nil {
				song.Status = migration.StatusMatched
			} else {
				song.Status = migration.StatusSkipped
			}
			_ = migration.Update(st.playlist)
			return m, advanceConflict(st)

		case "s":
			// Open search mode
			st.searchInput.SetValue("")
			st.searchResult = nil
			st.searchInput.Focus()
			st.searching = true
			return m, textinput.Blink

		case "d":
			// Skip song
			song := st.currentSong()
			if song != nil {
				song.Status = migration.StatusSkipped
				_ = migration.Update(st.playlist)
			}
			return m, advanceConflict(st)

		case "q", "esc":
			return m, tea.Quit
		}
	}

	return m, nil
}

// advanceConflict moves st.current to the next unresolved conflict.
// It takes a pointer so the mutation is visible to the caller.
// Returns conflictsDoneMsg when all conflicts are resolved.
func advanceConflict(st *conflictState) tea.Cmd {
	st.current++
	if st.current >= len(st.conflictIdxs) {
		return func() tea.Msg { return conflictsDoneMsg{} }
	}
	return nil
}

// -------------------------------------------------------------------
// View
// -------------------------------------------------------------------

var (
	conflictTitle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("11"))
	conflictSource  = lipgloss.NewStyle().Foreground(lipgloss.Color("15"))
	conflictSuggest = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	conflictHelp    = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	conflictResult  = lipgloss.NewStyle().Foreground(lipgloss.Color("15"))
	conflictSelect  = lipgloss.NewStyle().Foreground(lipgloss.Color("10")).Bold(true)
	conflictErr     = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
)

func viewConflict(st conflictState, width, _ int) string {
	var b strings.Builder

	total := len(st.conflictIdxs)
	b.WriteString(conflictTitle.Render(
		fmt.Sprintf("Konflikte lösen – %d / %d", st.current+1, total),
	) + "\n")

	sep := divider.Render(strings.Repeat("─", min(width, 60)))
	b.WriteString(sep + "\n")

	song := st.currentSong()
	if song == nil {
		b.WriteString("Alle Konflikte gelöst.\n")
		return b.String()
	}

	// Source info
	src := song.Source
	b.WriteString(conflictSource.Render(
		fmt.Sprintf("Quelle:  %s – %s  (Album: %s)",
			src.Title, src.Artist, src.Album),
	) + "\n\n")

	if st.searching {
		// Search mode
		b.WriteString("Suche auf Zielserver: " + st.searchInput.View() + "\n\n")

		if st.searching_ {
			b.WriteString("Suche läuft…\n")
		} else if st.searchErr != "" {
			b.WriteString(conflictErr.Render(st.searchErr) + "\n")
		} else if len(st.searchResult) == 0 && len(st.searchInput.Value()) > 0 {
			b.WriteString(conflictErr.Render("Keine Ergebnisse.") + "\n")
		}

		for i, r := range st.searchResult {
			prefix := "  "
			style := conflictResult
			if i == st.searchCursor {
				prefix = "> "
				style = conflictSelect
			}
			dur := fmt.Sprintf("(%d:%02d)", r.Duration/60, r.Duration%60)
			b.WriteString(style.Render(fmt.Sprintf("%s%d. %s – %s  %s",
				prefix, i+1, r.Title, r.Artist, dur)) + "\n")
		}

		b.WriteString("\n" + conflictHelp.Render("↑↓: navigieren  Enter: auswählen / suchen  Esc: zurück"))
	} else {
		// Normal mode
		if song.Target != nil {
			b.WriteString(conflictSuggest.Render(
				fmt.Sprintf("Vorschlag (%.0f%%): %s – %s  (Album: %s)",
					song.Confidence*100,
					song.Target.Title, song.Target.Artist, song.Target.Album),
			) + "\n\n")
			b.WriteString(conflictHelp.Render("[Enter] Vorschlag akzeptieren\n"))
		} else {
			b.WriteString(conflictErr.Render("Kein Treffer gefunden.") + "\n\n")
		}
		b.WriteString(conflictHelp.Render("[s]     Manuell suchen\n"))
		b.WriteString(conflictHelp.Render("[d]     Song überspringen\n"))
	}

	return b.String()
}
