//go:build !windows

package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/creack/pty"
)

// SessionOptions configures an interactive session run by RunSession.
type SessionOptions struct {
	Command   string        // program to start, e.g. "natt"
	Inputs    []string      // lines typed into the session
	Cols      int           // terminal width
	Rows      int           // terminal height
	CharDelay time.Duration // delay between typed characters
	PreDelay  time.Duration // delay before typing each line
	PostDelay time.Duration // delay after each line is submitted
	Out       io.Writer     // where session output is shown
	Recorder  io.Writer     // optional extra sink for session output
}

// RunSession starts opts.Command in a pseudo-terminal and types each input
// line into it as a human would, keeping the process alive between lines.
func RunSession(opts SessionOptions) error {
	fields := strings.Fields(opts.Command)
	cmd := exec.Command(fields[0], fields[1:]...)
	cmd.Env = append(os.Environ(), "TERM=xterm-256color")

	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(opts.Cols), Rows: uint16(opts.Rows)})
	if err != nil {
		return err
	}
	defer ptmx.Close()

	sinks := []io.Writer{opts.Out}
	if opts.Recorder != nil {
		sinks = append(sinks, opts.Recorder)
	}
	copyDone := make(chan error, 1)
	go func() {
		filter := &terminalQueryFilter{output: io.MultiWriter(sinks...), replies: ptyReplies{ptmx}}
		_, err := io.Copy(filter, ptyOutput{ptmx})
		if err == nil {
			err = filter.Flush()
		}
		copyDone <- err
	}()

	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()

	sleep := func(d time.Duration) {
		if d > 0 {
			time.Sleep(d)
		}
	}

	for _, line := range opts.Inputs {
		if strings.TrimSpace(line) == "" {
			continue
		}
		sleep(opts.PreDelay)
		for _, r := range line {
			if _, err := ptmx.WriteString(string(r)); err != nil {
				return err
			}
			sleep(opts.CharDelay)
		}
		if _, err := ptmx.WriteString("\r"); err != nil {
			return err
		}
		sleep(opts.PostDelay)
	}

	// Ask the program to quit with Ctrl-D, then force it if it lingers
	ptmx.WriteString("\x04")
	select {
	case <-exited:
	case <-time.After(5 * time.Second):
		cmd.Process.Kill()
		<-exited
	}
	select {
	case err := <-copyDone:
		if err != nil {
			return fmt.Errorf("copy session output: %w", err)
		}
	case <-time.After(time.Second):
		return fmt.Errorf("timed out waiting for session output")
	}
	return nil
}

type ptyOutput struct{ io.Reader }

func (p ptyOutput) Read(b []byte) (int, error) {
	n, err := p.Reader.Read(b)
	if errors.Is(err, syscall.EIO) {
		return n, io.EOF
	}
	return n, err
}

type ptyReplies struct{ io.Writer }

func (p ptyReplies) Write(b []byte) (int, error) {
	n, err := p.Writer.Write(b)
	if errors.Is(err, syscall.EIO) {
		return len(b), nil
	}
	return n, err
}
