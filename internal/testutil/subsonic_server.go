// Package testutil provides a fake Subsonic HTTP server for use in tests.
// It speaks the Subsonic REST API JSON format and can be pre-loaded with
// fixture data to control what each endpoint returns.
package testutil

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// -------------------------------------------------------------------
// Minimal Subsonic JSON response shapes
// -------------------------------------------------------------------

type subsonicResponse struct {
	SubsonicResponse innerResponse `json:"subsonic-response"`
}

type innerResponse struct {
	Status        string             `json:"status"`
	Version       string             `json:"version"`
	Playlists     *playlistsWrap     `json:"playlists,omitempty"`
	Playlist      *playlistWrap      `json:"playlist,omitempty"`
	SearchResult3 *searchResult3Wrap `json:"searchResult3,omitempty"`
	Error         *subsonicError     `json:"error,omitempty"`
}

type subsonicError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type playlistsWrap struct {
	Playlist []FakePlaylist `json:"playlist"`
}

type playlistWrap struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	SongCount int        `json:"songCount"`
	Entry     []FakeSong `json:"entry"`
}

type searchResult3Wrap struct {
	Song []FakeSong `json:"song"`
}

// -------------------------------------------------------------------
// Fixture types (exported so tests can populate them)
// -------------------------------------------------------------------

// FakePlaylist is a playlist fixture entry.
type FakePlaylist struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	SongCount int    `json:"songCount"`
}

// FakeSong is a song fixture entry.
type FakeSong struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Artist   string `json:"artist"`
	Album    string `json:"album"`
	Duration int    `json:"duration"`
	IsDir    bool   `json:"isDir"`
}

// -------------------------------------------------------------------
// FakeSubsonic
// -------------------------------------------------------------------

// FakeSubsonic is a test HTTP server that mimics the Subsonic REST API.
type FakeSubsonic struct {
	Server *httptest.Server
	mu     sync.Mutex

	// Fixture data – set these before the test begins.
	Playlists     []FakePlaylist
	PlaylistSongs map[string][]FakeSong // keyed by playlist ID
	SearchSongs   []FakeSong            // returned for any search3 query

	// Captured data – inspect these after the test.
	CreatedPlaylistName string
	CreatedSongIDs      []string

	// ForceError causes all non-ping endpoints to return a 500.
	ForceError bool
}

// NewFakeSubsonic creates and starts a fake Subsonic server.
// The server is automatically closed when the test finishes.
func NewFakeSubsonic(t *testing.T) *FakeSubsonic {
	t.Helper()
	f := &FakeSubsonic{
		PlaylistSongs: make(map[string][]FakeSong),
	}
	f.Server = httptest.NewServer(http.HandlerFunc(f.handler))
	t.Cleanup(f.Server.Close)
	return f
}

// URL returns the base URL of the fake server.
func (f *FakeSubsonic) URL() string {
	return f.Server.URL
}

func (f *FakeSubsonic) handler(w http.ResponseWriter, r *http.Request) {
	if f.ForceError {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")

	// The supersonic-app/go-subsonic library builds URLs as /rest/<endpoint>
	// (without the legacy .view suffix). Strip the suffix if present so both
	// forms are handled transparently.
	p := strings.TrimSuffix(r.URL.Path, ".view")

	switch p {
	case "/rest/ping":
		f.writeOK(w, innerResponse{})

	case "/rest/getPlaylists":
		f.mu.Lock()
		pls := f.Playlists
		f.mu.Unlock()
		f.writeOK(w, innerResponse{
			Playlists: &playlistsWrap{Playlist: pls},
		})

	case "/rest/getPlaylist":
		id := r.URL.Query().Get("id")
		f.mu.Lock()
		songs := f.PlaylistSongs[id]
		pl := FakePlaylist{}
		for _, p := range f.Playlists {
			if p.ID == id {
				pl = p
				break
			}
		}
		f.mu.Unlock()
		f.writeOK(w, innerResponse{
			Playlist: &playlistWrap{
				ID:        id,
				Name:      pl.Name,
				SongCount: len(songs),
				Entry:     songs,
			},
		})

	case "/rest/search3":
		f.mu.Lock()
		songs := f.SearchSongs
		f.mu.Unlock()
		f.writeOK(w, innerResponse{
			SearchResult3: &searchResult3Wrap{Song: songs},
		})

	case "/rest/createPlaylist":
		f.mu.Lock()
		f.CreatedPlaylistName = r.URL.Query().Get("name")
		f.CreatedSongIDs = r.URL.Query()["songId"]
		f.mu.Unlock()
		f.writeOK(w, innerResponse{})

	default:
		// Unknown endpoint – return a Subsonic error.
		f.writeOK(w, innerResponse{
			Error: &subsonicError{Code: 0, Message: "unknown endpoint: " + r.URL.Path},
		})
	}
}

func (f *FakeSubsonic) writeOK(w http.ResponseWriter, inner innerResponse) {
	inner.Status = "ok"
	inner.Version = "1.16.1"
	resp := subsonicResponse{SubsonicResponse: inner}
	_ = json.NewEncoder(w).Encode(resp)
}
