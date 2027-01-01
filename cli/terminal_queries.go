package cli

import (
	"bytes"
	"io"
)

var terminalQueries = []struct {
	query []byte
	reply []byte
}{
	{[]byte("\x1b[?2026$p"), []byte("\x1b[?2026;0$y")},
	{[]byte("\x1b[?2027$p"), []byte("\x1b[?2027;0$y")},
	{[]byte("\x1b[?u"), []byte("\x1b[?0u")},
	{[]byte("\x1b[c"), []byte("\x1b[?1;2c")},
	{[]byte("\x1b[0c"), []byte("\x1b[?1;2c")},
}

// terminalQueryFilter answers capability queries on the child PTY instead of
// forwarding them to the host terminal, whose replies would reach host stdin.
type terminalQueryFilter struct {
	output  io.Writer
	replies io.Writer
	pending []byte
}

func (f *terminalQueryFilter) Write(p []byte) (int, error) {
	data := append(f.pending, p...)
	f.pending = nil
	for len(data) > 0 {
		i := bytes.IndexByte(data, '\x1b')
		if i < 0 {
			return len(p), writeTerminalData(f.output, data)
		}
		if i > 0 {
			if err := writeTerminalData(f.output, data[:i]); err != nil {
				return 0, err
			}
			data = data[i:]
		}
		matched := false
		for _, q := range terminalQueries {
			if bytes.HasPrefix(data, q.query) {
				if err := writeTerminalData(f.replies, q.reply); err != nil {
					return 0, err
				}
				data = data[len(q.query):]
				matched = true
				break
			}
			if bytes.HasPrefix(q.query, data) {
				f.pending = append(f.pending, data...)
				return len(p), nil
			}
		}
		if !matched {
			if err := writeTerminalData(f.output, data[:1]); err != nil {
				return 0, err
			}
			data = data[1:]
		}
	}
	return len(p), nil
}

func (f *terminalQueryFilter) Flush() error {
	err := writeTerminalData(f.output, f.pending)
	f.pending = nil
	return err
}

func writeTerminalData(w io.Writer, p []byte) error {
	if len(p) == 0 {
		return nil
	}
	n, err := w.Write(p)
	if err != nil {
		return err
	}
	if n != len(p) {
		return io.ErrShortWrite
	}
	return nil
}
