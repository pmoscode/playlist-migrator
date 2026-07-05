package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/supersonic-app/go-subsonic/subsonic"

	"github.com/pmoscode/playlist-migrator/migration"
	"github.com/pmoscode/playlist-migrator/migrator"
)

// sourceInfoRow is the terminal row (0-indexed) on which the "Quelle:" line
// is rendered in viewConflict.  The layout is:
//
//	Row 0 – title "Konflikte lösen – X / Y"
//	Row 1 – separator ────────────────────
//	Row 2 – source info "Quelle:  …"
const sourceInfoRow = 2

// -------------------------------------------------------------------
// Source-field position helpers
// -------------------------------------------------------------------

// sourceField holds the rune-column range and raw value of one clickable
// field in the source info line.
type sourceField struct {
	value string
	start int // inclusive rune column
	end   int // exclusive rune column
}

// buildSourceFields returns the column positions of each named field
// (title, artist, album) inside the rendered source info line.
// Column positions correspond to visual columns (ANSI codes are zero-width).
func buildSourceFields(src migration.SongInfo) []sourceField {
	col := len([]rune("Quelle:  "))
	var fields []sourceField

	if src.Title != "" {
		s := col
		col += len([]rune(src.Title))
		fields = append(fields, sourceField{src.Title, s, col})
	}
	if src.Artist != "" {
		col += len([]rune(" – "))
		s := col
		col += len([]rune(src.Artist))
		fields = append(fields, sourceField{src.Artist, s, col})
	}
	if src.Album != "" {
		col += len([]rune("  (Album: "))
		s := col
		col += len([]rune(src.Album))
		fields = append(fields, sourceField{src.Album, s, col})
	}
	return fields
}

// fieldAt returns the field value at visual column col, or "" if the click
// landed on a separator/label.
func fieldAt(fields []sourceField, col int) string {
	for _, f := range fields {
		if col >= f.start && col < f.end {
			return f.value
		}
	}
	return ""
}

// -------------------------------------------------------------------
// State
// -------------------------------------------------------------------

type conflictState struct {
	mig interface {
		SearchTarget(string) ([]*subsonic.Child, error)
		RetryMatch(migration.SongInfo) migration.SongMatch
	}
	playlist     *migration.LocalPlaylist
	conflictIdxs []int // indices into playlist.Songs that need resolution
	current      int

	// Mouse selection
	selectedText string // field value clicked by the user; "" = none

	// Search sub-state
	searching    bool
	searchInput  textinput.Model
	searchResult []*subsonic.Child
	searchCursor int
	searching_   bool // true while HTTP request is in flight
	searchErr    string

	// Fuzzy retry sub-state
	retrying  bool
	retryInfo string
}

func newConflictState(mig *migrator.Migrator, pl *migration.LocalPlaylist) conflictState {
	ti := textinput.New()
	ti.Placeholder = "Suchbegriff eingeben…"
	ti.CharLimit = 120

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
	return &cs.playlist.Songs[cs.conflictIdxs[cs.current]]
}

// -------------------------------------------------------------------
// Messages
// -------------------------------------------------------------------

type searchResultMsg struct {
	songs []*subsonic.Child
	err   error
}

type retryMatchMsg struct {
	match migration.SongMatch
}

func searchCmd(mig interface {
	SearchTarget(string) ([]*subsonic.Child, error)
}, query string) tea.Cmd {
	return func() tea.Msg {
		songs, err := mig.SearchTarget(query)
		return searchResultMsg{songs: songs, err: err}
	}
}

func retryMatchCmd(mig interface {
	RetryMatch(migration.SongInfo) migration.SongMatch
}, src migration.SongInfo) tea.Cmd {
	return func() tea.Msg {
		return retryMatchMsg{match: mig.RetryMatch(src)}
	}
}

// -------------------------------------------------------------------
// Update
// -------------------------------------------------------------------

func (m Model) updateConflict(msg tea.Msg) (tea.Model, tea.Cmd) {
	st := &m.conflictSt

	// ---- Async results (handled regardless of sub-state) -----------

	switch msg := msg.(type) {
	case retryMatchMsg:
		st.retrying = false
		song := st.currentSong()
		if song != nil {
			song.Status = msg.match.Status
			song.Target = msg.match.Target
			song.Confidence = msg.match.Confidence
			if msg.match.Status == migration.StatusUnmatched {
				st.retryInfo = "Kein Treffer gefunden."
			} else {
				st.retryInfo = fmt.Sprintf("Neuer Vorschlag (%.0f%%): %s",
					msg.match.Confidence*100, msg.match.Target.String())
			}
			_ = migration.Update(st.playlist)
		}
		return m, nil

	// ---- Mouse: click on source info line -------------------------

	case tea.MouseMsg:
		if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft {
			if msg.Y == sourceInfoRow && !st.searching && !st.retrying {
				song := st.currentSong()
				if song != nil {
					fields := buildSourceFields(song.Source)
					if val := fieldAt(fields, msg.X); val != "" {
						if st.selectedText == val {
							st.selectedText = "" // second click deselects
						} else {
							st.selectedText = val
						}
					}
				}
			}
		}
		return m, nil
	}

	// ---- Search mode -----------------------------------------------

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

	// ---- Normal conflict resolution mode ---------------------------

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "enter":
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
			st.retryInfo = ""
			st.selectedText = ""
			return m, advanceConflict(st)

		case "f":
			song := st.currentSong()
			if song == nil || st.retrying {
				break
			}
			if st.selectedText != "" {
				// Open manual search pre-filled with the mouse-selected field.
				st.searchInput.SetValue(st.selectedText)
				st.selectedText = ""
				st.searchResult = nil
				st.searchInput.Focus()
				st.searching = true
				st.retryInfo = ""
				return m, textinput.Blink
			}
			// No mouse selection → run automatic fuzzy retry.
			st.retrying = true
			st.retryInfo = ""
			return m, retryMatchCmd(st.mig, song.Source)

		case "s":
			st.searchInput.SetValue("")
			st.searchResult = nil
			st.searchInput.Focus()
			st.searching = true
			st.retryInfo = ""
			st.selectedText = ""
			return m, textinput.Blink

		case "d":
			song := st.currentSong()
			if song != nil {
				song.Status = migration.StatusSkipped
				_ = migration.Update(st.playlist)
			}
			st.retryInfo = ""
			st.selectedText = ""
			return m, advanceConflict(st)

		case "esc":
			return m, func() tea.Msg { return conflictsDoneMsg{} }

		case "q":
			return m, tea.Quit
		}
	}

	return m, nil
}

// advanceConflict increments the conflict cursor.
// Takes a pointer so the mutation is visible to the caller.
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
	conflictTitle     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("11"))
	conflictSource    = lipgloss.NewStyle().Foreground(lipgloss.Color("15"))
	conflictHighlight = lipgloss.NewStyle().Bold(true).
				Background(lipgloss.Color("4")).
				Foreground(lipgloss.Color("15"))
	conflictSuggest = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	conflictHelp    = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	conflictResult  = lipgloss.NewStyle().Foreground(lipgloss.Color("15"))
	conflictSelect  = lipgloss.NewStyle().Foreground(lipgloss.Color("10")).Bold(true)
	conflictErr     = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	conflictRetry   = lipgloss.NewStyle().Foreground(lipgloss.Color("14"))
	conflictSelInfo = lipgloss.NewStyle().Foreground(lipgloss.Color("6")) // cyan
)

// renderSourceLine builds the source info line with optional inline
// highlighting for the mouse-selected field.
func renderSourceLine(src migration.SongInfo, selected string) string {
	// Renders one part: highlighted if it matches the selection.
	part := func(s string) string {
		if s != "" && s == selected {
			return conflictHighlight.Render(s)
		}
		return conflictSource.Render(s)
	}

	var b strings.Builder
	b.WriteString(conflictSource.Render("Quelle:  "))
	b.WriteString(part(src.Title))
	if src.Artist != "" {
		b.WriteString(conflictSource.Render(" – "))
		b.WriteString(part(src.Artist))
	}
	if src.Album != "" {
		b.WriteString(conflictSource.Render("  (Album: "))
		b.WriteString(part(src.Album))
		b.WriteString(conflictSource.Render(")"))
	}
	if src.Duration > 0 {
		b.WriteString(conflictSource.Render(
			fmt.Sprintf("  [%d:%02d]", src.Duration/60, src.Duration%60)))
	}
	return b.String()
}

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

	// Row 2: source info with optional field highlight
	b.WriteString(renderSourceLine(song.Source, st.selectedText) + "\n\n")

	if st.retrying {
		b.WriteString(conflictRetry.Render("⠸ Fuzzy-Matching läuft…") + "\n")
		return b.String()
	}

	// Mouse selection indicator
	if st.selectedText != "" {
		b.WriteString(conflictSelInfo.Render(
			fmt.Sprintf("◉  Markiert: %q  →  [f] damit suchen", st.selectedText),
		) + "\n\n")
	} else if st.retryInfo != "" {
		b.WriteString(conflictRetry.Render("ℹ  "+st.retryInfo) + "\n\n")
	}

	if st.searching {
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
		b.WriteString(conflictHelp.Render("[f]     Fuzzy-Retry  /  Feld anklicken + [f] → damit suchen\n"))
		b.WriteString(conflictHelp.Render("[s]     Manuell suchen\n"))
		b.WriteString(conflictHelp.Render("[d]     Song überspringen\n"))
		b.WriteString(conflictHelp.Render("[Esc]   Zurück zur Übersicht  [q] Beenden\n"))
	}

	return b.String()
}
