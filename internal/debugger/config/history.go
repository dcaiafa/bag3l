package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// MaxHistory is how many entries the history keeps: as many as the line editor of line mode and the
// console of the TUI keep in memory (spec 17). The file has no more than twice as many lines: it is
// written again, with the entries that are kept, when it would have more (compactAt).
const MaxHistory = 1000

// maxEntry is the longest line that is kept, in bytes. A line that is longer is not a command that
// anybody typed, and is not worth the room it takes in the file.
const maxEntry = 4096

// compactAt is how many lines the file may have before it is written again.
const compactAt = 2 * MaxHistory

// History is the lines that the user typed to run commands, the same for line mode and for the
// console of the TUI, which are kept in a file between runs of the debugger (spec 14.1): one line
// of the file for each entry, the oldest first.
//
// Nothing that the debuggee wrote goes in it, since the front ends add only the lines that were
// typed; and the file is read as the user's own, but not trusted to be clean: a line that is blank,
// too long, not valid UTF-8, or has a control character in it is dropped when the file is read, and
// is not written. A line that is the same as the one before is not kept twice.
//
// A line is written to the file when it is added, with the file opened to append and closed
// again, so that a debugger that is killed has lost nothing, and two debuggers that run together
// each add their lines to the file (what one adds is read by the other at its next start; when
// one writes the file again it loses what the other added after that one started). The file is
// made with mode 0600, in a directory made with mode 0700, as it can have what a person typed with
// a secret in it.
//
// The history never fails the debugger: a file that cannot be read or written is a warning for the
// caller to show (the error of LoadHistory, and Err), and the history goes on in memory.
//
// A History is safe for use by several goroutines.
type History struct {
	path string // Empty: the history is not kept in a file.

	mu      sync.Mutex
	entries []string // The oldest first, at most MaxHistory.
	lines   int      // How many lines the file has.
	err     error    // The first failure to write the file.
}

// LoadHistory returns the history that the file at path has, and keeps what is added to it in that
// file. A file that does not exist is an empty history, and is made when the first line is added.
// The path is empty when there is no place to keep it (HistoryPath), and then the history is only in
// memory.
//
// It returns a History that can be used whatever happens, along with an error that says why the
// history could not be read, if it could not: the file that cannot be read is left alone, and this
// run's history is not written to it.
func LoadHistory(path string) (*History, error) {
	h := &History{path: path}
	if path == "" {
		return h, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return h, nil
	}
	if err != nil {
		h.path = ""
		return h, fmt.Errorf("history: %w (the lines typed in this run will not be kept)", err)
	}

	if len(data) > 0 {
		for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
			h.lines++
			line = strings.TrimSuffix(line, "\r")
			n := len(h.entries)
			if usable(line) && (n == 0 || h.entries[n-1] != line) {
				h.entries = append(h.entries, line)
			}
		}
	}
	if len(h.entries) > MaxHistory {
		h.entries = slices.Clone(h.entries[len(h.entries)-MaxHistory:])
	}
	endsLine := len(data) == 0 || data[len(data)-1] == '\n' // What is added goes after a line end.
	if h.lines > compactAt || !endsLine {
		err = h.rewriteLocked()
		if err != nil {
			h.failLocked(err)
		}
	}
	return h, nil
}

// usable reports whether a line is a history entry.
func usable(line string) bool {
	return strings.TrimSpace(line) != "" &&
		len(line) <= maxEntry &&
		utf8.ValidString(line) &&
		!strings.ContainsFunc(line, unicode.IsControl)
}

// Lines returns the entries, the oldest first: what the front end starts its history with.
func (h *History) Lines() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.entries)
}

// Add keeps a line that the user typed, in memory and in the file. A line that cannot be an entry
// (see History), and one that is the same as the last, are not kept. A failure to write the file is
// not returned: Err has the first.
func (h *History) Add(line string) {
	if !usable(line) {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	n := len(h.entries)
	if n > 0 && h.entries[n-1] == line {
		return
	}
	if n >= MaxHistory {
		h.entries = slices.Delete(h.entries, 0, n-MaxHistory+1)
	}
	h.entries = append(h.entries, line)
	if h.path == "" {
		return
	}

	err := h.appendLocked(line)
	if err != nil {
		h.failLocked(err)
	}
}

// Err returns the first failure to write the history to its file, which is nil if there has been
// none. The front end that shows it does so when it can say so without disturbing the screen: after
// the terminal is back.
func (h *History) Err() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.err
}

// failLocked remembers the first failure to write the file.
func (h *History) failLocked(err error) {
	if h.err == nil {
		h.err = fmt.Errorf("history: %w (what is typed is not kept in the file)", err)
	}
}

// appendLocked adds a line to the end of the file, and writes the file again when it has grown
// to be too long. The file is not held open between lines: it is opened for each, so that one that
// another debugger wrote again is the one that gets the line.
func (h *History) appendLocked(line string) error {
	err := os.MkdirAll(filepath.Dir(h.path), 0o700)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(h.path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(line + "\n")
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	h.lines++
	if h.lines > compactAt {
		return h.rewriteLocked()
	}
	return nil
}

// rewriteLocked replaces the file with one that has the entries that are kept, and nothing else.
// The new file is made apart, with mode 0600, and takes the place of the old one in one step, so that
// a debugger that is killed in the middle leaves one or the other.
func (h *History) rewriteLocked() error {
	dir := filepath.Dir(h.path)
	err := os.MkdirAll(dir, 0o700)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, historyFileName+"-*.tmp") // Mode 0600.
	if err != nil {
		return err
	}
	var sb strings.Builder
	for _, entry := range h.entries {
		sb.WriteString(entry)
		sb.WriteByte('\n')
	}
	_, err = tmp.WriteString(sb.String())
	closeErr := tmp.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), h.path)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	h.lines = len(h.entries)
	return nil
}
