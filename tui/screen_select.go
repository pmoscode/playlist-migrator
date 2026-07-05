package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/supersonic-app/go-subsonic/subsonic"

	"github.com/pmoscode/playlist-migrator/migration"
)

// -------------------------------------------------------------------
// State
// -------------------------------------------------------------------

type selectMode int

const (
	selectModePlaylists  selectMode = iota
	selectModeMigrations            // load a saved .migration.json
)

type migrationEntry struct {
	path      string
	name      string
	createdAt time.Time
}

type selectState struct {
	playlists         []*subsonic.Playlist
	selected          map[int]bool
	cursor            int
	mode              selectMode
	migrations        []migrationEntry
	migCursor         int
	migrationDir      string
	scanErr           string
	migrationStatuses map[string]migration.MigrationStatus
}

func newSelectState(pls []*subsonic.Playlist, migrationDir string) selectState {
	return selectState{
		playlists:         pls,
		selected:          make(map[int]bool),
		migrationDir:      migrationDir,
		migrationStatuses: migration.ScanMigrationStatuses(migrationDir),
	}
}

// migrationStatus returns the best known migration status for pl.
func (s *selectState) migrationStatus(pl *subsonic.Playlist) migration.MigrationStatus {
	if s.migrationStatuses == nil {
		return migration.MigrationStatusNone
	}
	if st, ok := s.migrationStatuses[pl.ID]; ok {
		return st
	}
	return s.migrationStatuses[pl.Name] // fallback for older files without ID
}

// scanMigrations reads *.migration.json files from dir and returns them sorted
// newest-first.
func scanMigrations(dir string) ([]migrationEntry, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var result []migrationEntry
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".migration.json") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		pl, err := migration.Load(path)
		if err != nil {
			continue
		}
		// Bereits importierte Migrationen nicht anzeigen – die sind erledigt.
		if pl.ImportedAt != nil {
			continue
		}
		result = append(result, migrationEntry{
			path:      path,
			name:      pl.Name,
			createdAt: pl.CreatedAt,
		})
	}
	// Newest first
	for i, j := 0, len(result)-1; i < j; i, j = i+1, j-1 {
		result[i], result[j] = result[j], result[i]
	}
	return result, nil
}

// -------------------------------------------------------------------
// Messages
// -------------------------------------------------------------------

type resumeMigrationMsg struct {
	playlist *migration.LocalPlaylist
}

// -------------------------------------------------------------------
// Update
// -------------------------------------------------------------------

func (m Model) updateSelect(msg tea.Msg) (tea.Model, tea.Cmd) {
	st := &m.selectSt

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {

		// ---- Tab: switch mode ----------------------------------------
		case "tab":
			if st.mode == selectModePlaylists {
				st.mode = selectModeMigrations
				entries, err := scanMigrations(st.migrationDir)
				if err != nil {
					st.scanErr = err.Error()
				} else {
					st.scanErr = ""
					st.migrations = entries
					st.migCursor = 0
				}
			} else {
				st.mode = selectModePlaylists
			}

		// ---- Navigation ----------------------------------------------
		case "up", "k":
			if st.mode == selectModePlaylists {
				if st.cursor > 0 {
					st.cursor--
				}
			} else {
				if st.migCursor > 0 {
					st.migCursor--
				}
			}
		case "down", "j":
			if st.mode == selectModePlaylists {
				if st.cursor < len(st.playlists)-1 {
					st.cursor++
				}
			} else {
				if st.migCursor < len(st.migrations)-1 {
					st.migCursor++
				}
			}

		// ---- Actions -------------------------------------------------
		case " ":
			if st.mode == selectModePlaylists {
				st.selected[st.cursor] = !st.selected[st.cursor]
			}

		case "a":
			if st.mode == selectModePlaylists {
				if len(st.selected) == len(st.playlists) {
					st.selected = make(map[int]bool)
				} else {
					for i := range st.playlists {
						st.selected[i] = true
					}
				}
			}

		case "enter":
			if st.mode == selectModePlaylists {
				var chosen []*subsonic.Playlist
				for i, pl := range st.playlists {
					if st.selected[i] {
						chosen = append(chosen, pl)
					}
				}
				if len(chosen) == 0 {
					return m, nil
				}
				return m, func() tea.Msg {
					return playlistsSelectedMsg{playlists: chosen}
				}
			}
			// Migration mode: load the selected file
			if len(st.migrations) == 0 {
				return m, nil
			}
			entry := st.migrations[st.migCursor]
			return m, func() tea.Msg {
				pl, err := migration.Load(entry.path)
				if err != nil {
					return errMsg{err: err}
				}
				return resumeMigrationMsg{playlist: pl}
			}

		case "q", "esc":
			return m, tea.Quit
		}
	}
	return m, nil
}

// errMsg carries a non-fatal error to display in the TUI.
type errMsg struct{ err error }

// -------------------------------------------------------------------
// View
// -------------------------------------------------------------------

var (
	selectTitle     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("12"))
	selectCursor    = lipgloss.NewStyle().Foreground(lipgloss.Color("10")).Bold(true)
	selectChecked   = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	selectUnchecked = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	selectHelp      = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	divider         = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	selectTabActive = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("0")).Background(lipgloss.Color("12"))
	selectTabIdle   = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	selectMigDate   = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	selectMigErr    = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))

	// Status badges for playlist rows
	badgeImported = lipgloss.NewStyle().Foreground(lipgloss.Color("10")) // ✓  green
	badgeReady    = lipgloss.NewStyle().Foreground(lipgloss.Color("14")) // →  cyan
	badgeConflict = lipgloss.NewStyle().Foreground(lipgloss.Color("11")) // ~  yellow
	nameImported  = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))  // dimmed
	nameReady     = lipgloss.NewStyle()                                  // normal
)

// statusBadge returns the 2-character badge and name style for a migration status.
func statusBadge(s migration.MigrationStatus) (badge string, nameStyle lipgloss.Style) {
	switch s {
	case migration.MigrationStatusImported:
		return badgeImported.Render("✓ "), nameImported
	case migration.MigrationStatusReady:
		return badgeReady.Render("→ "), nameReady
	case migration.MigrationStatusConflict:
		return badgeConflict.Render("~ "), nameReady
	default:
		return "  ", nameReady
	}
}

func viewSelect(st selectState, width, _ int) string {
	var b strings.Builder
	sep := divider.Render(strings.Repeat("─", min(width, 60)))

	// ---- Tab bar ---------------------------------------------------
	tabNew := selectTabIdle.Render("  Neue Migration  ")
	tabLoad := selectTabIdle.Render("  Gespeicherte laden  ")
	if st.mode == selectModePlaylists {
		tabNew = selectTabActive.Render("  Neue Migration  ")
	} else {
		tabLoad = selectTabActive.Render("  Gespeicherte laden  ")
	}
	b.WriteString(tabNew + " " + tabLoad + "\n")
	b.WriteString(sep + "\n")

	if st.mode == selectModePlaylists {
		// ---- Playlist selection ------------------------------------
		b.WriteString(selectTitle.Render("Playlisten zur Migration auswählen") + "\n\n")

		for i, pl := range st.playlists {
			cur := "  "
			if i == st.cursor {
				cur = selectCursor.Render("> ")
			}
			chk := selectUnchecked.Render("[ ]")
			if st.selected[i] {
				chk = selectChecked.Render("[x]")
			}

			badge, nameStyle := statusBadge(st.migrationStatus(pl))
			namePart := nameStyle.Render(truncate(pl.Name, 38))
			line := fmt.Sprintf("%s%s%s%-38s %4d Songs",
				cur, chk, badge, namePart, pl.SongCount)
			b.WriteString(line + "\n")
		}

		b.WriteString(sep + "\n")
		b.WriteString(selectHelp.Render("↑↓/jk: navigieren  Space: auswählen  a: alle  Enter: starten  Tab: gespeicherte  q: beenden") + "\n")
		b.WriteString(selectHelp.Render(
			badgeImported.Render("✓") + " importiert   " +
				badgeReady.Render("→") + " bereit (alle gematcht)   " +
				badgeConflict.Render("~") + " offene Konflikte",
		))

	} else {
		// ---- Load migration file -----------------------------------
		b.WriteString(selectTitle.Render("Gespeicherte Migration laden") + "\n\n")

		if st.scanErr != "" {
			b.WriteString(selectMigErr.Render("Fehler: "+st.scanErr) + "\n")
		} else if len(st.migrations) == 0 {
			b.WriteString(selectMigErr.Render("Keine .migration.json-Dateien unter "+st.migrationDir) + "\n")
		} else {
			for i, e := range st.migrations {
				cur := "  "
				if i == st.migCursor {
					cur = selectCursor.Render("> ")
				}
				dateStr := e.createdAt.Format("02.01.2006 15:04")
				line := fmt.Sprintf("%s%-42s  %s",
					cur, truncate(e.name, 42),
					selectMigDate.Render(dateStr))
				b.WriteString(line + "\n")
			}
		}

		b.WriteString(sep + "\n")
		b.WriteString(selectHelp.Render("↑↓/jk: navigieren  Enter: laden  Tab: neue Migration  q: beenden"))
	}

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
