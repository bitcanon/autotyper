package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"time"
	"unicode/utf8"
)

// CastRecorder writes terminal output as an asciicast v2 stream
// (https://docs.asciinema.org/manual/asciicast/v2/).
type CastRecorder struct {
	mu      sync.Mutex
	out     io.Writer
	start   time.Time
	pending []byte // incomplete UTF-8 sequence carried over to the next write
}

// NewCastRecorder writes the asciicast header to out and starts the clock.
func NewCastRecorder(out io.Writer, cols, rows int) (*CastRecorder, error) {
	header := map[string]interface{}{
		"version":   2,
		"width":     cols,
		"height":    rows,
		"timestamp": time.Now().Unix(),
		"env":       map[string]string{"TERM": "xterm-256color", "SHELL": "/bin/bash"},
	}
	b, err := json.Marshal(header)
	if err != nil {
		return nil, err
	}
	if _, err := fmt.Fprintf(out, "%s\n", b); err != nil {
		return nil, err
	}
	return &CastRecorder{out: out, start: time.Now()}, nil
}

// Write records p as an output event. It always reports len(p) as written.
func (r *CastRecorder) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	data := append(r.pending, p...)
	r.pending = nil

	// Hold back a trailing partial rune so each event is valid UTF-8
	cut := len(data)
	for i := 1; i <= utf8.UTFMax-1 && i <= len(data); i++ {
		b := data[len(data)-i]
		if utf8.RuneStart(b) {
			if !utf8.FullRune(data[len(data)-i:]) {
				cut = len(data) - i
			}
			break
		}
	}
	r.pending = append([]byte(nil), data[cut:]...)
	data = data[:cut]
	if len(data) == 0 {
		return len(p), nil
	}

	text, err := json.Marshal(string(data))
	if err != nil {
		return 0, err
	}
	elapsed := time.Since(r.start).Seconds()
	if _, err := fmt.Fprintf(r.out, "[%.6f, \"o\", %s]\n", elapsed, text); err != nil {
		return 0, err
	}
	return len(p), nil
}
