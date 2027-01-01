//go:build windows

package cli

import (
	"errors"
	"io"
	"time"
)

// SessionOptions configures an interactive session run by RunSession.
type SessionOptions struct {
	Command        string
	Inputs         []string
	Cols           int
	Rows           int
	CharDelay      time.Duration
	PreDelay       time.Duration
	PostDelay      time.Duration
	Out            io.Writer
	Recorder       io.Writer
	BeforeShutdown func()
}

// RunSession is not supported on Windows.
func RunSession(opts SessionOptions) error {
	return errors.New("--exec is not supported on Windows; run autotyper on Linux, macOS or WSL")
}
