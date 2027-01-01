package cli

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestTerminalQueryFilter(t *testing.T) {
	var out, replies bytes.Buffer
	filter := terminalQueryFilter{output: &out, replies: &replies}
	input := "before\x1b[?2026$p\x1b[?2027$p\x1b[?u\x1b[c\x1b[0c\x1b[31mred\x1b[0m\x1b[?2026h\x1b[?25lafter\x1b[?"
	for i := range len(input) {
		if _, err := filter.Write([]byte(input[i : i+1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := filter.Flush(); err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), "before\x1b[31mred\x1b[0m\x1b[?2026h\x1b[?25lafter\x1b[?"; got != want {
		t.Errorf("output = %q, want %q", got, want)
	}
	if got, want := replies.String(), "\x1b[?2026;0$y\x1b[?2027;0$y\x1b[?0u\x1b[?1;2c\x1b[?1;2c"; got != want {
		t.Errorf("replies = %q, want %q", got, want)
	}
}

func TestTerminalQueryFilterWriteError(t *testing.T) {
	want := errors.New("write failed")
	for _, tt := range []struct {
		name    string
		input   string
		output  io.Writer
		replies io.Writer
	}{
		{"output", "text", errorWriter{want}, io.Discard},
		{"reply", "\x1b[?u", io.Discard, errorWriter{want}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			filter := terminalQueryFilter{output: tt.output, replies: tt.replies}
			if _, err := io.Copy(&filter, strings.NewReader(tt.input)); !errors.Is(err, want) {
				t.Errorf("error = %v, want %v", err, want)
			}
		})
	}
}

func TestTerminalQueryFilterShortWrite(t *testing.T) {
	for _, tt := range []struct {
		name    string
		input   string
		output  io.Writer
		replies io.Writer
	}{
		{"output", "text", shortWriter{}, io.Discard},
		{"reply", "\x1b[?u", io.Discard, shortWriter{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			filter := terminalQueryFilter{output: tt.output, replies: tt.replies}
			if _, err := filter.Write([]byte(tt.input)); !errors.Is(err, io.ErrShortWrite) {
				t.Errorf("error = %v, want %v", err, io.ErrShortWrite)
			}
		})
	}
}

type errorWriter struct{ err error }

func (w errorWriter) Write([]byte) (int, error) { return 0, w.err }

type shortWriter struct{}

func (shortWriter) Write([]byte) (int, error) { return 0, nil }
