//go:build !windows

package cli

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestRunSessionCapabilityQueries(t *testing.T) {
	if os.Getenv("AUTOTYPER_TEST_QUERY_CHILD") == "1" {
		stty := exec.Command("stty", "raw", "-echo")
		stty.Stdin, stty.Stdout, stty.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := stty.Run(); err != nil {
			fmt.Fprintln(os.Stdout, err)
			os.Exit(1)
		}
		fmt.Fprint(os.Stdout, "\x1b[?2026$p\x1b[?2027$p\x1b[?u\x1b[c")
		want := "\x1b[?2026;0$y\x1b[?2027;0$y\x1b[?0u\x1b[?1;2c"
		got := make([]byte, len(want))
		if _, err := io.ReadFull(os.Stdin, got); err != nil || string(got) != want {
			fmt.Fprintf(os.Stdout, "bad replies: %q, %v", got, err)
			os.Exit(1)
		}
		fmt.Fprint(os.Stdout, "queries answered")
		io.ReadFull(os.Stdin, make([]byte, len("exit\r")))
		os.Exit(0)
	}

	t.Setenv("AUTOTYPER_TEST_QUERY_CHILD", "1")
	var out, recording bytes.Buffer
	err := RunSession(SessionOptions{
		Command: os.Args[0] + " -test.run=^TestRunSessionCapabilityQueries$",
		Inputs:  []string{"exit"}, Cols: 80, Rows: 24,
		PreDelay: 500 * time.Millisecond, Out: &out, Recorder: &recording,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := out.String(); !strings.Contains(got, "queries answered") || strings.Contains(got, "\x1b[?") {
		t.Errorf("unexpected session output: %q", got)
	}
	if recording.String() != out.String() {
		t.Errorf("recorded output %q differs from displayed output %q", recording.String(), out.String())
	}
}
