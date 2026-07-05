# playlist-migrator

A terminal UI tool for migrating playlists between two Subsonic-compatible music servers
(Navidrome, Airsonic, Gonic, …).

## Features

- **Playlist selection** – choose which playlists to migrate from the source server
- **Automatic matching** – songs are matched against the target server using a fuzzy
  algorithm (annotation stripping, umlaut folding, token-set comparison, duration penalty,
  filename stem bonus)
- **Local migration files** – each run saves a `.migration.json` file so you can pause and
  resume at any time without losing progress
- **Interactive conflict resolution** – unmatched and low-confidence songs can be resolved
  manually: accept the fuzzy suggestion, trigger a new auto-match, or search the target
  server with free text
- **Mouse support** – click on a source song's title, artist or album field to pre-fill the
  search query, then press `f`
- **Import status tracking** – already-imported playlists are marked with `✓` in the
  selection list; playlists that are fully matched but not yet imported show `→`
- **Resume from saved migrations** – load any pending `.migration.json` file from a
  dedicated tab without re-running the extraction
- **Debug logging** – pass `--debug` to write every HTTP request and response to
  `debug.log`

## Requirements

- Go 1.23+
- Access credentials for both the source and target Subsonic-compatible server

## Installation

```bash
git clone https://github.com/pmoscode/playlist-migrator
cd playlist-migrator
task build          # binary lands in ./dist/playlist-migrator
```

Or directly with `go install`:

```bash
go install github.com/pmoscode/playlist-migrator/cmd@latest
```

## Configuration

Copy `.env.example` to `.env` and fill in your server details:

```dotenv
SOURCE_URL=https://navidrome.example.com
SOURCE_USER=admin
SOURCE_PASS=secret
# Set to true if the server rejects MD5-token auth (e.g. older Gonic versions)
SOURCE_AUTH_PLAIN=false

TARGET_URL=https://new-navidrome.example.com
TARGET_USER=admin
TARGET_PASS=secret
TARGET_AUTH_PLAIN=false

# Directory for .migration.json files (default: ./migrations)
MIGRATION_DIR=./migrations
```

Environment variables already set in the shell take precedence over `.env`.

## Usage

```bash
# Normal run
./dist/playlist-migrator

# With HTTP debug logging → writes debug.log
./dist/playlist-migrator --debug
```

### Workflow

```
1. Select playlists  ─────────────────────────────────────────────
   [ Neue Migration ]   [ Gespeicherte laden ]
   ✓ Road Trip                             42 Songs  (imported)
   → Chill Vibes                           17 Songs  (ready)
   ~ Workout Mix                           31 Songs  (conflicts)
     Summer Hits                           25 Songs

2. Automatic extraction  ─────────────────────────────────────────
   Songs are fetched from the source and matched against the target.
   Results are saved immediately as  ./migrations/<name>_<ts>.migration.json

3. Review & conflict resolution  ─────────────────────────────────
   ✓  Bohemian Rhapsody – Queen           [exact]
   ~  Yellow – Coldplay                   [fuzzy 91%]  → accept / search / skip
   ✗  Obscure Track – Unknown Artist      [no match]   → search / skip

   Mouse-click on title / artist / album, then press f to search with that text.

4. Import  ───────────────────────────────────────────────────────
   Confirmed playlist is created on the target server via createPlaylist.
```

### Keyboard shortcuts

#### Playlist select screen

| Key               | Action                               |
|-------------------|--------------------------------------|
| `↑` `↓` / `j` `k` | Navigate                             |
| `Space`           | Toggle selection                     |
| `a`               | Select / deselect all                |
| `Enter`           | Start migration                      |
| `Tab`             | Switch to "load saved migration" tab |
| `q`               | Quit                                 |

#### Review screen

| Key               | Action                                                 |
|-------------------|--------------------------------------------------------|
| `↑` `↓` / `j` `k` | Navigate song list                                     |
| `d`               | Skip current song                                      |
| `e`               | Rename playlist                                        |
| `c` / `Enter`     | Open conflict resolver (if unresolved conflicts exist) |
| `Enter`           | Import playlist (when no unresolved conflicts)         |
| `q`               | Quit                                                   |

#### Conflict resolver

| Key / Input                           | Action                                                                        |
|---------------------------------------|-------------------------------------------------------------------------------|
| `Enter`                               | Accept fuzzy suggestion                                                       |
| `f`                                   | Re-run automatic fuzzy match (or open search pre-filled with mouse selection) |
| `s`                                   | Open manual search                                                            |
| `d`                                   | Skip song                                                                     |
| `Esc`                                 | Back to review screen                                                         |
| `q`                                   | Quit                                                                          |
| Mouse click on title / artist / album | Select field for search                                                       |

#### Search (inside conflict resolver)

| Key               | Action                                   |
|-------------------|------------------------------------------|
| `↑` `↓` / `j` `k` | Navigate results                         |
| `Enter`           | Execute search / pick highlighted result |
| `Esc`             | Cancel search                            |

#### Summary screen

| Key               | Action                                 |
|-------------------|----------------------------------------|
| `←` `→` / `Tab`   | Switch between "new import" and "quit" |
| `Enter` / `Space` | Confirm                                |
| `n`               | Start another import directly          |
| `q` / `Esc`       | Quit                                   |

## Migration files

Every extraction creates a file in `MIGRATION_DIR`:

```
migrations/
  Road_Trip_20260716_143022.migration.json
  Chill_Vibes_20260716_143045.migration.json
```

Each file records:

```json
{
  "name": "Road Trip",
  "source_url": "https://source.example.com",
  "source_playlist_id": "42",
  "created_at": "2026-07-16T14:30:22Z",
  "imported_at": "2026-07-16T15:12:00Z",
  "songs": [
    {
      "source": {
        "id": "1",
        "title": "Mr. Brightside",
        "artist": "The Killers",
        "album": "Hot Fuss",
        "duration": 222
      },
      "target": {
        "id": "99",
        "title": "Mr. Brightside",
        "artist": "The Killers",
        "album": "Hot Fuss",
        "duration": 222
      },
      "confidence": 1.0,
      "status": "matched"
    }
  ]
}
```

Song status values: `matched` · `fuzzy` · `unmatched` · `skipped` · `manual`

Files persist on disk even if the program is closed unexpectedly. Pending migrations
(without `imported_at`) appear in the "Gespeicherte laden" tab on next launch.

## Development

```bash
task test            # run all tests
task test:cover      # tests + coverage report
task lint            # golangci-lint
task ci              # fmt-check + vet + lint + test
task upgrade         # upgrade all dependencies, then build + test
```

### Project layout

```
cmd/                  entry point
config/               .env loading and validation
matcher/              fuzzy song-matching algorithm
migration/            local playlist types, JSON store, migration status
migrator/             Subsonic API orchestration (extract, import, search)
internal/testutil/    fake Subsonic HTTP server for tests
tui/                  Bubbletea TUI (select, progress, review, conflict, summary)
```

## Dependencies

| Package                                                                       | Purpose                                     |
|-------------------------------------------------------------------------------|---------------------------------------------|
| [`supersonic-app/go-subsonic`](https://github.com/supersonic-app/go-subsonic) | Subsonic REST API client                    |
| [`charmbracelet/bubbletea`](https://github.com/charmbracelet/bubbletea)       | TUI framework                               |
| [`charmbracelet/bubbles`](https://github.com/charmbracelet/bubbles)           | Spinner, text input                         |
| [`charmbracelet/lipgloss`](https://github.com/charmbracelet/lipgloss)         | Terminal styling                            |
| [`joho/godotenv`](https://github.com/joho/godotenv)                           | `.env` loading                              |
| [`agnivade/levenshtein`](https://github.com/agnivade/levenshtein)             | Edit-distance for fuzzy matching            |
| [`golang.org/x/text`](https://pkg.go.dev/golang.org/x/text)                   | Unicode NFD normalisation (umlaut handling) |
| [`stretchr/testify`](https://github.com/stretchr/testify)                     | Test assertions                             |

## License

[MIT](LICENSE) © 2026 Peter Motzko
