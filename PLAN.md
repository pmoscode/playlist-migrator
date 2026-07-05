# playlist-migrator – Architekturplan

## Ziel

CLI-Tool mit TUI zur Migration von Playlisten zwischen zwei Subsonic-kompatiblen Servern
(z. B. Navidrome, Airsonic, Gonic). Der Migrator erstellt zunächst eine lokale
Migrations-Datei (JSON), die in der TUI angezeigt und bearbeitet werden kann.
Erst danach wird die Playlist auf dem Zielserver importiert.

---

## Subsonic API Client Library

Verwendet wird **`github.com/supersonic-app/go-subsonic/subsonic`**
(aktuellster Fork, Stand April 2026, GPL-3.0, unterstützt OpenSubsonic-Extensions).

Begründung gegenüber Alternativen:

| Library                      | Stand    | Vorteile                                                                    |
|------------------------------|----------|-----------------------------------------------------------------------------|
| `supersonic-app/go-subsonic` | Apr 2026 | Aktuellst, `CreatePlaylistWithTracks`, `UpdatePlaylistTracks`, OpenSubsonic |
| `delucks/go-subsonic`        | Aug 2024 | Getestet gegen Navidrome/Airsonic/Subsonic, stabil                          |

`supersonic-app` wird gewählt, weil `CreatePlaylistWithTracks(trackIDs, params)` den
Import-Schritt deutlich vereinfacht.

### Authentifizierung (aus Doku)

```
token = md5(password + salt)     // wird von der Library intern erledigt
```

Die Library erledigt das vollständig über `client.Authenticate(password)`.
Danach stehen alle Methoden zur Verfügung.

### Benötigte API-Methoden

| Methode                                        | Zweck                                |
|------------------------------------------------|--------------------------------------|
| `client.Ping()`                                | Verbindungscheck beim Start          |
| `client.Authenticate(password)`                | Login                                |
| `client.GetPlaylists(nil)`                     | Alle Playlisten auflisten            |
| `client.GetPlaylist(id)`                       | Playlist-Detail + Songs (`[]*Child`) |
| `client.Search3(query, params)`                | Song auf Zielserver suchen           |
| `client.CreatePlaylistWithTracks(ids, params)` | Fertige Playlist anlegen             |

### Relevante Datentypen der Library

```go
// subsonic.Playlist
type Playlist struct {
ID        string
Name      string
SongCount int
Entry     []*Child // Songs der Playlist (nur bei GetPlaylist)
}

// subsonic.Child  –  repräsentiert einen Song
type Child struct {
ID       string
Title    string
Artist   string
Album    string
ArtistID string
AlbumID  string
Duration int
// ...weitere Felder
}

// subsonic.SearchResult3
type SearchResult3 struct {
Song   []*Child
Album  []*AlbumID3
Artist []*ArtistID3
}
```

---

## Lokales Playlist-Format (`migration/*.json`)

Vor dem Import wird eine JSON-Datei erstellt. Dateiname:
`<playlist-name>_<timestamp>.migration.json`

```json
{
  "name": "Road Trip",
  "source_url": "https://source.example.com",
  "created_at": "2026-04-16T12:00:00Z",
  "songs": [
    {
      "source": {
        "id": "42",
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
    },
    {
      "source": {
        "id": "77",
        "title": "Yellow",
        "artist": "Coldplay",
        "album": "Parachutes",
        "duration": 266
      },
      "target": {
        "id": "201",
        "title": "Yellow",
        "artist": "Coldplay",
        "album": "Parachutes",
        "duration": 266
      },
      "confidence": 0.91,
      "status": "fuzzy"
    },
    {
      "source": {
        "id": "13",
        "title": "Some Obscure Track",
        "artist": "Unknown Artist",
        "album": "Unknown Album",
        "duration": 180
      },
      "target": null,
      "confidence": 0.0,
      "status": "unmatched"
    }
  ]
}
```

### Song-Status-Werte

| Status      | Bedeutung                                                     |
|-------------|---------------------------------------------------------------|
| `matched`   | Exakter Treffer, automatisch übernommen                       |
| `fuzzy`     | Unsicherer Treffer, wartet auf Nutzerbestätigung              |
| `unmatched` | Kein Treffer, muss manuell aufgelöst oder übersprungen werden |
| `skipped`   | Nutzer hat Song explizit ausgeschlossen                       |
| `manual`    | Nutzer hat Song manuell aus Suchergebnissen gewählt           |

---

## Verzeichnisstruktur

```
playlist-migrator/
├── cmd/
│   └── main.go                   # Einstiegspunkt, lädt Config, startet TUI
├── config/
│   └── config.go                 # .env-Laden, Config-Struct, Validierung
├── matcher/
│   └── matcher.go                # Song-Matching-Logik (exakt + fuzzy)
├── migration/
│   ├── playlist.go               # Lokales Playlist-Struct + JSON-Serialisierung
│   └── store.go                  # Lesen/Schreiben von .migration.json-Dateien
├── migrator/
│   └── migrator.go               # Orchestrierung: Fetch → Match → Local Save → Import
├── tui/
│   ├── app.go                    # Bubbletea root model, Screen-Router
│   ├── screen_select.go          # Screen 1: Playlist-Auswahl (Checkboxen)
│   ├── screen_progress.go        # Screen 2: Matching-Fortschritt (Spinner)
│   ├── screen_review.go          # Screen 3: Lokale Playlist ansehen & bearbeiten
│   ├── screen_conflict.go        # Screen 4: Konflikt-Auflösung (fehlende Songs)
│   └── screen_summary.go         # Screen 5: Import-Ergebnis
├── .env.example
└── go.mod
```

---

## Konfiguration (`.env`)

```dotenv
SOURCE_URL=https://source.example.com
SOURCE_USER=admin
SOURCE_PASS=secret

TARGET_URL=https://target.example.com
TARGET_USER=admin
TARGET_PASS=secret

# Optional: Verzeichnis für .migration.json-Dateien (default: ./migrations)
MIGRATION_DIR=./migrations
```

Das Tool validiert beim Start, dass alle Pflicht-Variablen gesetzt sind, und
prüft via `Ping()` die Erreichbarkeit beider Server.

---

## Matching-Logik (`matcher/`)

Für jeden Song der Quell-Playlist wird auf dem Zielserver ein passender Song gesucht
(`Search3(title+" "+artist, ...)`).

### Stufen

1. **Exakt-Match** (confidence = 1.0):  
   Title + Artist + Album stimmen überein (Unicode-normalisiert, Groß-/Kleinschreibung ignoriert).

2. **Fuzzy-Match** (confidence 0.7–0.99):  
   Levenshtein-Ähnlichkeit ≥ 0.7 auf `title+artist`. Wird als Vorschlag gespeichert,
   aber der Nutzer muss bestätigen.

3. **Kein Match** (confidence = 0.0):  
   Song landet als `unmatched` in der JSON-Datei → Pflicht-Konflikt in Screen 4.

### Ergebnis-Struct

```go
type SongMatch struct {
Source     *subsonic.Child
Target     *subsonic.Child // nil = kein Match
Confidence float64
Status     MatchStatus // matched | fuzzy | unmatched | skipped | manual
}
```

---

## Gesamtablauf

```
Phase 1 – EXTRAKTION (automatisch)
─────────────────────────────────────────────────────────────
  [Screen 1] Nutzer wählt Playlisten aus
  [Screen 2] Für jede Playlist:
               a. Songs vom Quellserver laden  (GetPlaylist)
               b. Jeden Song gegen Zielserver matchen  (Search3)
               c. Matching-Ergebnis in .migration.json schreiben
                  → Datei liegt nun lokal auf Disk

Phase 2 – REVIEW & BEARBEITUNG (interaktiv)
─────────────────────────────────────────────────────────────
  [Screen 3] Lokale Playlist anzeigen
               • Alle Songs aufgelistet mit Status-Badge
               • Nutzer kann Songs entfernen (d), Reihenfolge ändern (↑↓)
               • Playlist-Name editierbar (e)
               • Wenn Konflikte vorhanden → automatisch weiter zu Screen 4

  [Screen 4] Konflikt-Auflösung (pro unmatched/fuzzy Song):
               • Song-Info von Quelle anzeigen
               • [Enter]  Fuzzy-Vorschlag akzeptieren
               • [s]      Freitextsuche auf Zielserver → Auswahlliste
               • [d]      Song überspringen (status: skipped)
               • JSON-Datei wird bei jeder Entscheidung aktualisiert

Phase 3 – IMPORT (auf Bestätigung)
─────────────────────────────────────────────────────────────
  Nutzer bestätigt den Import ([Enter] auf Screen 3 nach Konflikt-Lösung)
  Migrator liest die finale .migration.json
  → CreatePlaylistWithTracks(targetIDs, {"name": playlistName})
  [Screen 5] Zusammenfassung: Erstellt / Songs migriert / übersprungen / Fehler
```

---

## TUI Screens (Bubbletea)

### Screen 1: Playlist-Auswahl

```
  Playlisten zur Migration auswählen
  ─────────────────────────────────────────────────────────
  [x] Road Trip                                    42 Songs
  [ ] Chill Vibes                                  17 Songs
  [x] Workout Mix                                  31 Songs
  ─────────────────────────────────────────────────────────
  Space: auswählen  a: alle  Enter: starten  q: beenden
```

### Screen 2: Matching-Fortschritt

```
  Migriere: Road Trip  [3/42]
  ⠸ Suche: "Mr. Brightside" – The Killers

  ✓  Bohemian Rhapsody – Queen             [exact]
  ✓  Mr. Brightside – The Killers          [exact]
  ~  Yellow – Coldplay                     [fuzzy 91%]
  ✗  Some Obscure Track – Unknown Artist   [no match]
  ...
  Lokal gespeichert: migrations/Road_Trip_20260416.migration.json
```

### Screen 3: Review der lokalen Playlist

```
  Road Trip  [42 Songs  |  39 matched  |  2 fuzzy  |  1 unmatched]
  ─────────────────────────────────────────────────────────────────
  1  ✓  Bohemian Rhapsody – Queen
  2  ✓  Mr. Brightside – The Killers
  3  ~  Yellow – Coldplay                            [fuzzy – bestätigen?]
  4  ✗  Some Obscure Track – Unknown Artist          [kein Treffer]
  ...
  ─────────────────────────────────────────────────────────────────
  ↑↓: navigieren  d: entfernen  e: Name ändern
  Enter: Konflikte lösen / Importieren  q: beenden
```

### Screen 4: Konflikt-Auflösung

```
  Konflikt 1 / 3 – "Yellow" – Coldplay (Parachutes, 2000)
  ──────────────────────────────────────────────────────────
  Vorschlag (fuzzy 91%): "Yellow" – Coldplay – Parachutes

  [Enter] Vorschlag akzeptieren
  [s]     Manuell suchen
  [d]     Song überspringen
```

Manuelle Suche:

```
  Suche auf Zielserver: [yellow coldplay_________]

  Ergebnisse:
  > 1. Yellow – Coldplay – Parachutes (4:26)
    2. Yellow Submarine – Beatles – Revolver (2:37)
    3. Mellow Yellow – Donovan – Mellow Yellow (3:36)

  Enter: auswählen  Esc: zurück
```

### Screen 5: Zusammenfassung

```
  Import abgeschlossen
  ─────────────────────────────────────
  Road Trip          erstellt   ✓
    Songs migriert:  40 / 42
    übersprungen:     2
    Fehler:           0

  Workout Mix        erstellt   ✓
    Songs migriert:  28 / 31
    übersprungen:     3
    Fehler:           0
  ─────────────────────────────────────
  q: beenden
```

---

## Abhängigkeiten (Go-Module)

| Paket                                            | Zweck                                |
|--------------------------------------------------|--------------------------------------|
| `github.com/supersonic-app/go-subsonic/subsonic` | Subsonic REST API Client             |
| `github.com/joho/godotenv`                       | `.env` laden                         |
| `github.com/charmbracelet/bubbletea`             | TUI-Framework                        |
| `github.com/charmbracelet/bubbles`               | List, Spinner, TextInput, Viewport   |
| `github.com/charmbracelet/lipgloss`              | TUI-Styling                          |
| `github.com/agnivade/levenshtein`                | Fuzzy-Matching (Levenshtein-Distanz) |

---

## Fehlerbehandlung

- **Startup**: `Ping()` schlägt fehl → klare Fehlermeldung, kein Start der TUI
- **Netzwerkfehler während Matching**: betroffene Playlist als `error` markieren, restliche fortführen
- **Import schlägt fehl**: Fehler in Screen 5 anzeigen; die `.migration.json` bleibt erhalten
  → Nutzer kann das Tool erneut starten und die gespeicherte Migration neu importieren

---

## Nicht im Scope (bewusste Einschränkungen)

- Keine bidirektionale Synchronisation
- Keine Deduplikation auf dem Zielserver (gleicher Name → neue Playlist)
- Keine OAuth / API-Key-Auth (nur Subsonic-Token-Auth via Library)
- Kein GUI, kein Web-Interface
- Keine Video-Endpoints
