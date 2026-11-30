// Package daptest is the test support of the DAP stack: a client written on
// dapwire (the seed of the debugger's real client), a recorder of what goes over
// the wire, an in-memory listener for servers under test, and the checks that
// every test of the stack should make on what a server sends.
//
// It imports testing and is for tests.
package daptest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
)

// Direction of a frame in a Transcript.
const (
	// ToServer is a frame written by the client.
	ToServer = ">>"

	// ToClient is a frame written by the server.
	ToClient = "<<"
)

// Frame is one Write on one end of a connection.
type Frame struct {
	Dir  string // ToServer or ToClient.
	Body string // The message, without its Content-Length header.
}

// Transcript records every frame written on either end of a connection, in the
// order they were written. A frame is exactly one Write (dapwire.Conn.Send
// guarantees it), so the Write is the frame boundary, and the record is made
// before the Write: the order is the causal order, which is what lets a test
// assert that a response comes before the event it causes.
//
// Every frame that the server writes is also checked (see CheckServerFrame), and
// the violations fail the test when it ends.
type Transcript struct {
	mu         sync.Mutex
	frames     []Frame
	violations []string
}

// NewTranscript returns a transcript. It fails t, when t ends, if the server wrote
// a frame that does not follow the rules of the protocol.
func NewTranscript(t testing.TB) *Transcript {
	tr := &Transcript{}
	t.Cleanup(func() {
		for _, v := range tr.Violations() {
			t.Errorf("the server sent a bad frame: %s", v)
		}
	})
	return tr
}

func (tr *Transcript) record(dir string, p []byte) {
	_, body, found := bytes.Cut(p, []byte("\r\n\r\n"))
	if !found {
		body = p
	}
	tr.mu.Lock()
	defer tr.mu.Unlock()
	tr.frames = append(tr.frames, Frame{Dir: dir, Body: string(body)})
	if dir == ToClient {
		err := CheckServerFrame(body)
		if err != nil {
			tr.violations = append(tr.violations, fmt.Sprintf("%v: %s", err, body))
		}
	}
}

// Frames returns the frames recorded so far.
func (tr *Transcript) Frames() []Frame {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	return append([]Frame(nil), tr.frames...)
}

// Violations returns what CheckServerFrame found wrong with the frames the server
// sent.
func (tr *Transcript) Violations() []string {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	return append([]string(nil), tr.violations...)
}

// ServerFrames returns the bodies of the frames the server sent, in order.
func (tr *Transcript) ServerFrames() []string {
	var bodies []string
	for _, f := range tr.Frames() {
		if f.Dir == ToClient {
			bodies = append(bodies, f.Body)
		}
	}
	return bodies
}

// Summary returns one short word for each frame the server sent, in order: for a
// response "response:command", for an error response "error:command", and for an
// event "event:name". It is what a test compares to assert an order.
func (tr *Transcript) Summary() []string {
	var out []string
	for _, body := range tr.ServerFrames() {
		out = append(out, Summarize(body))
	}
	return out
}

// Summarize returns the short word for one frame: see Transcript.Summary.
func Summarize(body string) string {
	var m struct {
		Type    string `json:"type"`
		Command string `json:"command"`
		Event   string `json:"event"`
		Success bool   `json:"success"`
	}
	err := json.Unmarshal([]byte(body), &m)
	if err != nil {
		return "invalid:" + body
	}
	switch m.Type {
	case "response":
		if m.Success {
			return "response:" + m.Command
		}
		return "error:" + m.Command
	case "event":
		return "event:" + m.Event
	default:
		return m.Type + ":" + m.Command
	}
}

// String returns the whole transcript, one line per frame, long bodies cut.
func (tr *Transcript) String() string {
	var b strings.Builder
	for _, f := range tr.Frames() {
		text := f.Body
		if len(text) > 240 {
			text = fmt.Sprintf("%s... (%d bytes)", text[:240], len(f.Body))
		}
		fmt.Fprintf(&b, "%s %s\n", f.Dir, text)
	}
	return b.String()
}

// Tap returns nc with its writes recorded in tr, labeled dir.
func Tap(nc net.Conn, tr *Transcript, dir string) net.Conn {
	return &tapConn{Conn: nc, tr: tr, dir: dir}
}

type tapConn struct {
	net.Conn
	tr  *Transcript
	dir string
}

func (c *tapConn) Write(p []byte) (int, error) {
	c.tr.record(c.dir, p) // Before the write: it keeps the causal order.
	return c.Conn.Write(p)
}
