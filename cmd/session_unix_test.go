//go:build !windows

package cmd

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/spf13/viper"
)

func TestGIFRecordingDoesNotFreezeBeforeAnyOutput(t *testing.T) {
	var out bytes.Buffer
	rec := &gifRecording{out: &out}
	rec.freeze()
	if rec.frozen {
		t.Fatal("empty recording was frozen")
	}
	if _, err := rec.Write([]byte("visible")); err != nil {
		t.Fatal(err)
	}
	rec.freeze()
	if _, err := rec.Write([]byte("cleanup")); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "visible" {
		t.Errorf("recording = %q, want visible", got)
	}
}

func TestGIFStopsRecordingBeforeShutdown(t *testing.T) {
	for _, name := range []string{"sh", "stty", "cp", "sleep"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Skipf("%s is required: %v", name, err)
		}
	}
	dir := t.TempDir()
	renderer := `#!/bin/sh
if [ "$1" = "--last-frame-duration" ]; then
  printf '%s' "$2" > "$DURATION_FILE"
  shift 2
fi
cp "$1" "$GIF_CAST_CAPTURE"
printf 'GIF89a' > "$2"
`
	if err := os.WriteFile(filepath.Join(dir, "agg"), []byte(renderer), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	settings := map[string]any{
		"exec": "/bin/sh", "cols": 80, "rows": 24, "frame": "none",
		"title": "", "title-font-size": 0, "pre-delay": 150,
		"char-delay": 0, "post-delay": 1500,
	}
	previous := make(map[string]any)
	for key, value := range settings {
		previous[key] = viper.Get(key)
		viper.Set(key, value)
	}
	for _, key := range []string{"gif", "record"} {
		previous[key] = viper.Get(key)
	}
	t.Cleanup(func() {
		for key, value := range previous {
			viper.Set(key, value)
		}
	})

	input := `stty -echo; trap 'printf "\103\114\105\101\116\125\120\n"' EXIT; printf '\106\111\116\101\114\n\033[?25l'; sleep 0.1; printf '\033[?25h'`
	t.Run("with input", func(t *testing.T) {
		cast := filepath.Join(dir, "full.cast")
		gifCast := filepath.Join(dir, "gif.cast")
		durationFile := filepath.Join(dir, "duration")
		t.Setenv("GIF_CAST_CAPTURE", gifCast)
		t.Setenv("DURATION_FILE", durationFile)
		viper.Set("record", cast)
		viper.Set("gif", filepath.Join(dir, "demo.gif"))

		if err := runSession(input); err != nil {
			t.Fatal(err)
		}
		full, frozen := castOutput(t, cast), castOutput(t, gifCast)
		if !strings.Contains(full, "FINAL") || !strings.Contains(full, "CLEANUP") {
			t.Errorf("full recording is missing output: %q", full)
		}
		if !strings.Contains(frozen, "FINAL") || strings.Contains(frozen, "CLEANUP") || !strings.HasPrefix(full, frozen) {
			t.Errorf("GIF recording was not frozen before cleanup: %q", frozen)
		}
		if !strings.Contains(frozen, "\x1b[?25l") || !strings.Contains(frozen, "\x1b[?25h") {
			t.Errorf("recorded cursor blinks are missing: %q", frozen)
		}
		value, err := os.ReadFile(durationFile)
		if err != nil {
			t.Fatal(err)
		}
		seconds, err := strconv.ParseFloat(string(value), 64)
		if err != nil || seconds < 0.05 || seconds >= 3 {
			t.Errorf("final duration = %q, want only the remaining delay", value)
		}
	})

	t.Run("GIF without cast", func(t *testing.T) {
		gifCast := filepath.Join(dir, "gif-only.cast")
		t.Setenv("GIF_CAST_CAPTURE", gifCast)
		t.Setenv("DURATION_FILE", filepath.Join(dir, "gif-only-duration"))
		viper.Set("record", "")
		viper.Set("gif", filepath.Join(dir, "gif-only.gif"))
		viper.Set("post-delay", 750)
		if err := runSession(input); err != nil {
			t.Fatal(err)
		}
		if frozen := castOutput(t, gifCast); !strings.Contains(frozen, "FINAL") || strings.Contains(frozen, "CLEANUP") {
			t.Errorf("GIF-only recording was not frozen before cleanup: %q", frozen)
		}
	})

	t.Run("cast without GIF", func(t *testing.T) {
		cast := filepath.Join(dir, "cast-only.cast")
		viper.Set("record", cast)
		viper.Set("gif", "")
		if err := runSession(input); err != nil {
			t.Fatal(err)
		}
		if full := castOutput(t, cast); !strings.Contains(full, "FINAL") || !strings.Contains(full, "CLEANUP") {
			t.Errorf("cast-only recording is missing output: %q", full)
		}
	})

	t.Run("without input", func(t *testing.T) {
		cast := filepath.Join(dir, "empty-full.cast")
		gifCast := filepath.Join(dir, "empty-gif.cast")
		durationFile := filepath.Join(dir, "empty-duration")
		t.Setenv("GIF_CAST_CAPTURE", gifCast)
		t.Setenv("DURATION_FILE", durationFile)
		viper.Set("record", cast)
		viper.Set("gif", filepath.Join(dir, "empty.gif"))
		if err := runSession(""); err != nil {
			t.Fatal(err)
		}
		if full, gif := castOutput(t, cast), castOutput(t, gifCast); full != gif {
			t.Errorf("empty session GIF omitted output: full=%q gif=%q", full, gif)
		}
		if _, err := os.Stat(durationFile); !os.IsNotExist(err) {
			t.Errorf("unexpected final duration override: %v", err)
		}
	})
}

func castOutput(t *testing.T, path string) string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	if !scanner.Scan() {
		t.Fatalf("missing cast header: %v", scanner.Err())
	}
	var output strings.Builder
	for scanner.Scan() {
		var event []json.RawMessage
		if err := json.Unmarshal(scanner.Bytes(), &event); err != nil || len(event) != 3 {
			t.Fatalf("invalid cast event %q: %v", scanner.Text(), err)
		}
		var text string
		if err := json.Unmarshal(event[2], &text); err != nil {
			t.Fatal(err)
		}
		output.WriteString(text)
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	return output.String()
}
