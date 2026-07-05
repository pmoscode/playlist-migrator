package migrator

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// debugTransport wraps an http.RoundTripper and writes every request and
// response to a log file (debug.log in the working directory).
// It is used when the --debug flag is passed on the command line.
type debugTransport struct {
	base http.RoundTripper
	out  io.Writer
}

func newDebugTransport(logPath string) (*debugTransport, error) {
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return nil, fmt.Errorf("cannot open debug log %q: %w", logPath, err)
	}
	fmt.Fprintf(f, "playlist-migrator debug log – %s\n%s\n\n",
		time.Now().Format(time.RFC3339),
		strings.Repeat("─", 60),
	)
	return &debugTransport{base: http.DefaultTransport, out: f}, nil
}

func (t *debugTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	start := time.Now()

	// Redact the password param value to avoid storing it in plain text.
	redacted := redactURL(req.URL.String())
	fmt.Fprintf(t.out, "--> %s %s\n", req.Method, redacted)

	resp, err := t.base.RoundTrip(req)
	elapsed := time.Since(start).Round(time.Millisecond)

	if err != nil {
		fmt.Fprintf(t.out, "<-- ERROR (%s): %v\n\n", elapsed, err)
		return nil, err
	}

	fmt.Fprintf(t.out, "<-- %s (%s)\n", resp.Status, elapsed)

	// Read, log, and restore the response body.
	body, readErr := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(body))

	if readErr != nil {
		fmt.Fprintf(t.out, "    [body read error: %v]\n\n", readErr)
		return resp, nil
	}

	preview := string(body)
	if len(preview) > 800 {
		preview = preview[:800] + "…"
	}
	fmt.Fprintf(t.out, "    %s\n\n", preview)

	return resp, nil
}

// redactURL replaces the value of the `p` query parameter (plain-text
// password) with "***" so it is not stored in the log file.
func redactURL(raw string) string {
	// Simple string replacement – avoids a full URL re-parse for performance.
	// Covers both &p=… and ?p=… forms; leaves t= and s= (MD5 hash+salt) visible
	// since they are not sensitive.
	for _, prefix := range []string{"?p=", "&p="} {
		idx := strings.Index(raw, prefix)
		if idx == -1 {
			continue
		}
		start := idx + len(prefix)
		end := strings.IndexByte(raw[start:], '&')
		if end == -1 {
			raw = raw[:start] + "***"
		} else {
			raw = raw[:start] + "***" + raw[start+end:]
		}
	}
	return raw
}
