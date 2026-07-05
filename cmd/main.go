package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/pmoscode/playlist-migrator/config"
	"github.com/pmoscode/playlist-migrator/migrator"
	"github.com/pmoscode/playlist-migrator/tui"
)

func main() {
	debug := flag.Bool("debug", false, "HTTP-Debug-Logging nach debug.log schreiben")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Konfigurationsfehler: %v\n", err)
		os.Exit(1)
	}

	mig, err := migrator.New(cfg, *debug)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Initialisierungsfehler: %v\n", err)
		if *debug {
			fmt.Fprintln(os.Stderr, "Details stehen in debug.log")
		}
		os.Exit(1)
	}

	if err := mig.Ping(); err != nil {
		fmt.Fprintf(os.Stderr, "Verbindungsfehler: %v\n", err)
		if *debug {
			fmt.Fprintln(os.Stderr, "Details stehen in debug.log")
		}
		os.Exit(1)
	}

	playlists, err := mig.ListSourcePlaylists()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Playlisten konnten nicht geladen werden: %v\n", err)
		os.Exit(1)
	}

	if len(playlists) == 0 {
		fmt.Println("Keine Playlisten auf dem Quellserver gefunden.")
		return
	}

	if err := tui.Run(mig, playlists, cfg.MigrationDir); err != nil {
		fmt.Fprintf(os.Stderr, "TUI-Fehler: %v\n", err)
		os.Exit(1)
	}
}
