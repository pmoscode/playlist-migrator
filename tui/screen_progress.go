package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/supersonic-app/go-subsonic/subsonic"

	"github.com/pmoscode/playlist-migrator/migration"
	"github.com/pmoscode/playlist-migrator/migrator"
)

// -------------------------------------------------------------------
// Messages
// -------------------------------------------------------------------

// extractionEventMsg carries one progress tick OR the done signal.
type extractionEventMsg struct {
	progress *migrator.ProgressEvent  // nil → extraction of one playlist finished
	local    *migration.LocalPlaylist // set when progress == nil
	err      error
}

// -------------------------------------------------------------------
// State
// -------------------------------------------------------------------

type logEntry struct {
	text  string
	level string // "ok", "fuzzy", "miss"
}

type progressState struct {
	mig       *migrator.Migrator
	playlists []*subsonic.Playlist
	current   int
	logs      []logEntry
	results   []*migration.LocalPlaylist
	errors    []error
	ch        chan extractionEventMsg
	spinner   spinner.Model
	done      bool
}

func newProgressState(mig *migrator.Migrator, pls []*subsonic.Playlist) progressState {
	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("5"))
	return progressState{
		mig:       mig,
		playlists: pls,
		ch:        make(chan extractionEventMsg, 200),
		spinner:   s,
	}
}

func (ps progressState) currentName() string {
	if ps.current < len(ps.playlists) {
		return ps.playlists[ps.current].Name
	}
	return ""
}

// -------------------------------------------------------------------
// Commands
// -------------------------------------------------------------------

// startExtractionCmd launches a goroutine that extracts one playlist and
// streams events through the channel, then returns the first event as a Msg.
func startExtractionCmd(mig *migrator.Migrator, pl *subsonic.Playlist, ch chan extractionEventMsg) tea.Cmd {
	return func() tea.Msg {
		go func() {
			local, err := mig.Extract(pl, func(ev migrator.ProgressEvent) {
				ev2 := ev
				ch <- extractionEventMsg{progress: &ev2}
			})
			ch <- extractionEventMsg{local: local, err: err}
		}()
		return waitForExtraction(ch)()
	}
}

// waitForExtraction waits for the next event from the extraction channel.
func waitForExtraction(ch chan extractionEventMsg) tea.Cmd {
	return func() tea.Msg {
		return <-ch
	}
}

// -------------------------------------------------------------------
// Update
// -------------------------------------------------------------------

func (m Model) updateProgress(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.progressSt.spinner, cmd = m.progressSt.spinner.Update(msg)
		return m, cmd

	case extractionEventMsg:
		st := &m.progressSt

		if msg.err != nil {
			st.errors = append(st.errors, msg.err)
			// Skip to next playlist
			st.current++
			return m, m.nextOrFinish()
		}

		if msg.progress != nil {
			// Song processed – add log line
			ev := msg.progress
			entry := logEntry{text: formatProgressLine(ev), level: statusLevel(ev.Match.Status)}
			st.logs = append(st.logs, entry)
			// Keep only last 20 lines to avoid overflowing the screen
			if len(st.logs) > 20 {
				st.logs = st.logs[len(st.logs)-20:]
			}
			return m, tea.Batch(
				waitForExtraction(st.ch),
				st.spinner.Tick,
			)
		}

		// Progress == nil → playlist extraction complete
		if msg.local != nil {
			st.results = append(st.results, msg.local)
		}
		st.current++
		return m, m.nextOrFinish()
	}
	return m, nil
}

func (m Model) nextOrFinish() tea.Cmd {
	st := &m.progressSt
	if st.current < len(st.playlists) {
		pl := st.playlists[st.current]
		return tea.Batch(
			startExtractionCmd(st.mig, pl, st.ch),
			st.spinner.Tick,
		)
	}
	// All done
	st.done = true
	results := st.results
	return func() tea.Msg {
		return allExtractedMsg{playlists: results}
	}
}

func (ps progressState) init() tea.Cmd {
	if len(ps.playlists) == 0 {
		return func() tea.Msg { return allExtractedMsg{} }
	}
	return tea.Batch(
		startExtractionCmd(ps.mig, ps.playlists[0], ps.ch),
		ps.spinner.Tick,
	)
}

func formatProgressLine(ev *migrator.ProgressEvent) string {
	icon := statusIcon(ev.Match.Status)
	name := ev.Match.Source.String()
	return fmt.Sprintf("%s  %-50s", icon, truncate(name, 50))
}

func statusIcon(s migration.MatchStatus) string {
	switch s {
	case migration.StatusMatched:
		return "✓"
	case migration.StatusFuzzy:
		return "~"
	default:
		return "✗"
	}
}

func statusLevel(s migration.MatchStatus) string {
	switch s {
	case migration.StatusMatched, migration.StatusManual:
		return "ok"
	case migration.StatusFuzzy:
		return "fuzzy"
	default:
		return "miss"
	}
}

// -------------------------------------------------------------------
// View
// -------------------------------------------------------------------

var (
	progTitle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("12"))
	progOK      = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	progFuzzy   = lipgloss.NewStyle().Foreground(lipgloss.Color("11"))
	progMiss    = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	progSubtext = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
)

func viewProgress(st progressState, _, _ int) string {
	var b strings.Builder

	b.WriteString(progTitle.Render("Extrahiere Playlisten") + "\n\n")

	if !st.done {
		total := len(st.playlists)
		b.WriteString(fmt.Sprintf("%s  %s  [%d/%d]\n\n",
			st.spinner.View(),
			st.currentName(),
			st.current+1, total,
		))
	}

	for _, l := range st.logs {
		var style lipgloss.Style
		switch l.level {
		case "ok":
			style = progOK
		case "fuzzy":
			style = progFuzzy
		default:
			style = progMiss
		}
		b.WriteString(style.Render(l.text) + "\n")
	}

	if st.done {
		b.WriteString("\n" + progSubtext.Render("Fertig. Wechsle zur Übersicht…"))
	}

	return b.String()
}
