package tui

import (
	"strings"
	"unicode/utf8"
)

// This file is the scrollback of the Output pane (T7.3b): the lines that the debuggee wrote, kept to the
// last ones, and the joining of what it wrote in pieces into lines. It knows nothing of the screen.

const (
	// outputDefaultLimit is how many lines the Output pane keeps (spec 16.2): the oldest are given up
	// when more come.
	outputDefaultLimit = 10_000

	// outputMaxRow is the most bytes that one row holds, so that the memory that the pane takes is
	// bounded by its limit and not by what the debuggee writes: a line that is longer is split into
	// rows of this length, at a character boundary, and a line that has not ended and is that long is
	// not waited for. The text of a row is sanitized, so this is the length after a tab became four
	// spaces.
	outputMaxRow = 8 << 10

	// outputGapText is the row that tells that some output was missed.
	outputGapText = "-- some output was missed --"
)

// outputStream says where a row came from. The first three are the streams that the debuggee writes
// to, each of which has a line of its own that has not ended; the last is for the rows that the pane
// makes itself.
type outputStream int

const (
	outputStdout outputStream = iota // The standard output of the program ("stdout").
	outputStderr                     // Its standard error ("stderr").
	outputNotice                     // A notice of the debuggee ("console"), or any other category.

	// outputStreamCount is the number of streams that can be written to.
	outputStreamCount

	// outputGap is the row that marks where output was missed. No stream writes it.
	outputGap = outputStreamCount
)

// outputStreamOf returns the stream that an output event of the category writes to: the two streams
// of the program, and the notices of the debuggee for any other category, whatever it is called.
func outputStreamOf(category string) outputStream {
	switch category {
	case "stdout":
		return outputStdout
	case "stderr":
		return outputStderr
	}
	return outputNotice
}

// outputRow is one line of the scrollback: its text, which is sanitized and has no line break, and the
// stream that wrote it.
type outputRow struct {
	text   string
	stream outputStream
}

// outputLog is the scrollback: the rows, at most as many as its limit, the oldest first, and what each
// stream has written of the line that it is writing, which is no row until the line ends. A debuggee
// writes in pieces of any size, which may end anywhere: in the middle of a line, and in the middle of a
// character, so the pieces are kept as they come and are sanitized when a line is whole. A row is made
// when a line ends, in the order that they end, whichever stream wrote them. A line that has not ended
// is made a row by Flush.
//
// Adding a line costs the line, whatever the log holds. The rows are a ring: when it is full a new row
// takes the place of the oldest, and the rows that were added and the rows that were pushed out are
// counted (Take), so that whoever shows the rows can tell. Every row owns its bytes, and nothing else is
// kept of what was written, so the memory of the log is at most its limit of rows of at most
// outputMaxRow bytes, and a line that has not ended, for each stream, of at most that much.
type outputLog struct {
	rows  []outputRow // Grows to limit, and then is a ring that starts at start.
	start int         // The oldest row, once the ring is full: it is 0 before.
	limit int

	pending [outputStreamCount][]byte // The line that each stream is writing, as it was written.

	added, dropped int // The rows that were added to the ring, and pushed out of it, since Take.
}

// newOutputLog returns an empty log that keeps limit rows, and at least one.
func newOutputLog(limit int) *outputLog {
	return &outputLog{limit: max(limit, 1)}
}

// Len returns how many rows there are.
func (l *outputLog) Len() int { return len(l.rows) }

// Row returns row i, 0 <= i < Len(): row 0 is the oldest.
func (l *outputLog) Row(i int) outputRow { return l.rows[(l.start+i)%len(l.rows)] }

// Take returns how many rows were added at the end of the log since it was last called, and how many
// rows were pushed out at its head to make room: the oldest, which may be rows that were added since.
func (l *outputLog) Take() (added, dropped int) {
	added, dropped = l.added, l.dropped
	l.added, l.dropped = 0, 0
	return added, dropped
}

// Write adds what the stream has written: the lines that it ends become rows, and the rest is the start
// of the next line of the stream, which waits for its end. The text is as the debuggee wrote it, and
// may start or end in the middle of a character.
func (l *outputLog) Write(s outputStream, text string) {
	for text != "" {
		i := strings.IndexByte(text, '\n')
		if i < 0 {
			l.hold(s, text)
			return
		}
		pend := l.pending[s]
		if len(pend) == 0 {
			l.commit(s, text[:i], false)
		} else {
			// The line was started by an earlier piece: the bytes are joined before they are decoded.
			l.pending[s] = pend[:0]
			l.commit(s, string(append(pend, text[:i]...)), true)
		}
		text = text[i+1:]
	}
}

// hold keeps the start of a line that has not ended. One that has grown too long to wait for gives its
// first rows up, and keeps what is left.
func (l *outputLog) hold(s outputStream, tail string) {
	pend := append(l.pending[s], tail...)
	off := 0
	for len(pend)-off > outputMaxRow {
		cut := outputCut(pend[off:], outputMaxRow)
		l.commit(s, string(pend[off:off+cut]), true)
		off += cut
	}
	switch {
	case cap(pend) > 4*outputMaxRow:
		pend = append([]byte(nil), pend[off:]...) // A big piece came: its array is not kept.
	case off > 0:
		pend = append(pend[:0], pend[off:]...)
	}
	l.pending[s] = pend
}

// Live returns the line that each stream has not ended, as it would be a row now, for the streams that
// have one with something to show: in the order of the streams, and none if no stream has. It is what
// the pane shows below the rows while the lines grow. The text is sanitized as it is for a row, so a
// character that the next piece completes is a bad one until then.
func (l *outputLog) Live() []outputRow {
	var rows []outputRow
	for s := range l.pending {
		if len(l.pending[s]) == 0 {
			continue
		}
		text := SanitizeText(string(l.pending[s]))
		if text != "" {
			rows = append(rows, outputRow{text: text, stream: outputStream(s)})
		}
	}
	return rows
}

// Flush makes a row of the line that each stream has not ended, for the end of the output: the program
// exited, or the connection ended, or some of what was written is lost, and the rest of the line will
// not come. A line that is nothing once it is sanitized is not a row.
func (l *outputLog) Flush() {
	for s := range l.pending {
		raw := string(l.pending[s])
		l.pending[s] = nil
		if SanitizeText(raw) == "" {
			continue
		}
		l.commit(outputStream(s), raw, true)
	}
}

// Add adds a row of text that is safe to show, as it is: no stream is written to.
func (l *outputLog) Add(s outputStream, text string) {
	l.push(outputRow{text: text, stream: s})
}

// commit makes the line, which ended, a row, or more if it is too long. owned says that raw is a
// string that nothing else holds, so that a row may be made of it as it is.
func (l *outputLog) commit(s outputStream, raw string, owned bool) {
	text := SanitizeText(raw)
	if len(text) <= outputMaxRow {
		if !owned && text == raw {
			text = strings.Clone(text) // The piece that it is cut from may be big, and is not kept for a row.
		}
		l.push(outputRow{text: text, stream: s})
		return
	}
	for text != "" {
		cut := outputCut(text, outputMaxRow)
		l.push(outputRow{text: strings.Clone(text[:cut]), stream: s})
		text = text[cut:]
	}
}

// push adds a row to the ring.
func (l *outputLog) push(r outputRow) {
	l.added++
	if len(l.rows) < l.limit {
		l.rows = append(l.rows, r)
		return
	}
	l.rows[l.start] = r // The oldest row is gone, and its text with it.
	l.start = (l.start + 1) % len(l.rows)
	l.dropped++
}

// outputCut returns where to cut s so that the first part is at most n bytes and does not end in the
// middle of a character: the length of s itself if it is no longer than n.
func outputCut[T ~string | ~[]byte](s T, n int) int {
	if len(s) <= n {
		return len(s)
	}
	cut := n
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	if cut == 0 {
		return n // Not text at all: there is no character to keep whole.
	}
	return cut
}
