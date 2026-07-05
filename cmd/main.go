package main

import (
	"fmt"
	"os"

	"playlist-migrator/config"
	"playlist-migrator/migrator"
	"playlist-migrator/tui"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Konfigurationsfehler: %v\n", err)
		os.Exit(1)
	}

	mig, err := migrator.New(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Initialisierungsfehler: %v\n", err)
		os.Exit(1)
	}

	if err := mig.Ping(); err != nil {
		fmt.Fprintf(os.Stderr, "Verbindungsfehler: %v\n", err)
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

	if err := tui.Run(mig, playlists); err != nil {
		fmt.Fprintf(os.Stderr, "TUI-Fehler: %v\n", err)
		os.Exit(1)
	}
}
