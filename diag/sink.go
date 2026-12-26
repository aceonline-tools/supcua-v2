package diag

import (
	"errors"
	"os"
	"path/filepath"
)

// FileName is the log's one obvious name.
const FileName = "supcua-ctrl-log.txt"

const privacyHeader = `# supcua-v2 DIAGNOSTIC LOG (stuck Ctrl). Send this one file back.
# Privacy: only modifier keys (Shift, Ctrl, Alt, Win) are named. Any other key is written as
# "other-key" with no code. No text, window title, program name, script name or user name is recorded.
# Times are microseconds since the app started. seq orders the lines; times of events from different
# threads may differ from that order by a few microseconds.
# LONG-DOWN marks a modifier Windows has read as down for over 2 s with no script running; it claims
# nothing about the physical keyboard. LONG-DOWN-ENDED says when and by what it ended.
`

// sink appends to one file next to the exe (or the fallback dir) and keeps it under max bytes by
// dropping the oldest half when it grows past it. Only the consumer goroutine uses it.
type sink struct {
	path   string
	f      *os.File
	size   int64
	max    int64
	header string
}

// openSink tries each dir in turn and uses the first where the file can be opened for append.
func openSink(dirs []string, max int64) (*sink, error) {
	var last error = errors.New("no directory")
	for _, d := range dirs {
		if d == "" {
			continue
		}
		_ = os.MkdirAll(d, 0o755)
		s := &sink{path: filepath.Join(d, FileName), max: max, header: privacyHeader}
		if err := s.open(); err != nil {
			last = err
			continue
		}
		if s.size == 0 {
			s.write([]byte(s.header))
		}
		return s, nil
	}
	return nil, last
}

func (s *sink) open() error {
	f, err := os.OpenFile(s.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	s.f, s.size = f, st.Size()
	return nil
}

func (s *sink) write(b []byte) {
	if s.f == nil || len(b) == 0 {
		return
	}
	if s.size+int64(len(b)) > s.max {
		s.rotate()
	}
	n, _ := s.f.Write(b)
	s.size += int64(n)
}

// rotate keeps the newest half of the file under a fresh header, replacing it atomically.
func (s *sink) rotate() {
	s.f.Close()
	s.f = nil
	old, err := os.ReadFile(s.path)
	if err == nil {
		keep := old[len(old)/2:]
		for i, c := range keep { // start on a line boundary
			if c == '\n' {
				keep = keep[i+1:]
				break
			}
		}
		tmp := s.path + ".tmp"
		out := append([]byte(s.header+"# --- older lines dropped (size limit) ---\n"), keep...)
		if os.WriteFile(tmp, out, 0o644) == nil {
			_ = os.Rename(tmp, s.path)
		}
	}
	if s.open() != nil {
		s.f = nil
	}
}

func (s *sink) close() {
	if s.f != nil {
		s.f.Close()
		s.f = nil
	}
}
