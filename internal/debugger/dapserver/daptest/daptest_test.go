package daptest_test

import (
	"net"
	"testing"
	"testing/synctest"

	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
	"github.com/stretchr/testify/require"
)

// The checks that the transcript makes on every frame a server sends must catch what
// they are for, and let a good frame through: a check that passes everything would
// make every test that relies on it worthless.
func TestCheckServerFrame(t *testing.T) {
	tests := []struct {
		name  string
		frame string
		want  string // A part of the error; empty for a good frame.
	}{
		{"a response", `{"seq":1,"type":"response","request_seq":1,"success":true,"command":"threads","body":{"threads":[]}}`, ""},
		{"an event", `{"seq":4,"type":"event","event":"stopped","body":{"reason":"entry","threadId":1,"allThreadsStopped":true}}`, ""},
		{"an error response", `{"seq":2,"type":"response","request_seq":1,"success":false,"command":"x","message":"m","body":{"error":{"id":1,"format":"m","showUser":false}}}`, ""},
		{"a response with no body", `{"seq":2,"type":"response","request_seq":1,"success":true,"command":"configurationDone"}`, ""},
		{"a null dataId is the protocol's own", `{"seq":2,"type":"response","request_seq":1,"success":true,"command":"dataBreakpointInfo","body":{"dataId":null,"description":"x"}}`, ""},
		{"a zero variablesReference is fine", `{"seq":2,"type":"response","request_seq":1,"success":true,"command":"variables","body":{"variables":[{"name":"x","value":"1","variablesReference":0}]}}`, ""},
		{"an exit code of zero is fine", `{"seq":2,"type":"event","event":"exited","body":{"exitCode":0}}`, ""},

		{"not JSON", `{"seq":`, "not JSON"},
		{"not an object", `[1]`, "not an object"},
		{"seq zero", `{"seq":0,"type":"event","event":"x"}`, "positive"},
		{"no seq", `{"type":"event","event":"x"}`, "positive"},
		{"no type", `{"seq":1,"event":"x"}`, "type is"},
		{"a request", `{"seq":1,"type":"request","command":"x"}`, "type is"},
		{"a response without request_seq", `{"seq":1,"type":"response","success":true,"command":"x"}`, "request_seq"},
		{"a response without success", `{"seq":1,"type":"response","request_seq":1,"command":"x"}`, "success"},
		{"a response without command", `{"seq":1,"type":"response","request_seq":1,"success":true}`, "command"},
		{"an event without a name", `{"seq":1,"type":"event"}`, "without a name"},
		{"a null slice", `{"seq":2,"type":"response","request_seq":1,"success":true,"command":"threads","body":{"threads":null}}`, "body.threads is null"},
		{"a null in a list", `{"seq":2,"type":"response","request_seq":1,"success":true,"command":"x","body":{"a":[1,null]}}`, "is null"},
		{"a null that is not the dataId", `{"seq":2,"type":"response","request_seq":1,"success":true,"command":"x","body":{"other":{"dataId":null}}}`, "is null"},
		{"a thread id of zero", `{"seq":2,"type":"event","event":"continued","body":{"threadId":0,"allThreadsContinued":true}}`, "ids are positive"},
		{"a frame id of zero", `{"seq":2,"type":"response","request_seq":1,"success":true,"command":"scopes","body":{"frameId":0}}`, "ids are positive"},
		{"an id of zero in a list", `{"seq":2,"type":"response","request_seq":1,"success":true,"command":"setBreakpoints","body":{"breakpoints":[{"id":0,"verified":true}]}}`, "ids are positive"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := daptest.CheckServerFrame([]byte(tt.frame))
			if tt.want == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			require.Contains(t, err.Error(), tt.want)
		})
	}
}

func TestSummarize(t *testing.T) {
	require.Equal(t, "response:initialize", daptest.Summarize(`{"seq":1,"type":"response","request_seq":1,"success":true,"command":"initialize"}`))
	require.Equal(t, "error:attach", daptest.Summarize(`{"seq":1,"type":"response","request_seq":1,"success":false,"command":"attach"}`))
	require.Equal(t, "event:stopped", daptest.Summarize(`{"seq":1,"type":"event","event":"stopped"}`))
	require.Equal(t, "request:x", daptest.Summarize(`{"seq":1,"type":"request","command":"x"}`))
	require.Contains(t, daptest.Summarize(`nope`), "invalid")
}

// The transcript keeps the order of the writes of both ends, labels them, and fails
// the test that owns it when the server sent a bad frame.
func TestTranscript(t *testing.T) {
	inner := &fakeT{TB: t}
	tr := daptest.NewTranscript(inner)

	cs, ss := net.Pipe()
	defer cs.Close()
	defer ss.Close()
	client := daptest.Tap(cs, tr, daptest.ToServer)
	server := daptest.Tap(ss, tr, daptest.ToClient)

	read := func(nc net.Conn, n int) {
		buf := make([]byte, n)
		_, err := nc.Read(buf)
		require.NoError(t, err)
	}
	good := "Content-Length: 69\r\n\r\n" + `{"seq":1,"type":"response","request_seq":1,"success":true,"command":"x"}`
	req := "Content-Length: 2\r\n\r\n{}"

	go read(ss, len(req))
	_, err := client.Write([]byte(req))
	require.NoError(t, err)
	go read(cs, len(good))
	_, err = server.Write([]byte(good))
	require.NoError(t, err)

	frames := tr.Frames()
	require.Len(t, frames, 2)
	require.Equal(t, daptest.Frame{Dir: ">>", Body: "{}"}, frames[0])
	require.Equal(t, "<<", frames[1].Dir)
	require.Equal(t, []string{"response:x"}, tr.Summary())
	require.Contains(t, tr.String(), ">> {}")
	require.Empty(t, tr.Violations())

	bad := "Content-Length: 40\r\n\r\n" + `{"seq":0,"type":"event","event":"stopped"}`
	go read(cs, len(bad))
	_, err = server.Write([]byte(bad))
	require.NoError(t, err)
	require.Len(t, tr.Violations(), 1)

	inner.runCleanups()
	require.Len(t, inner.errors, 1, "the violation is reported when the test ends")
}

// fakeT is a testing.TB that records what is reported and runs the cleanups when
// told to.
type fakeT struct {
	testing.TB
	cleanups []func()
	errors   []string
}

func (f *fakeT) Cleanup(fn func()) { f.cleanups = append(f.cleanups, fn) }
func (f *fakeT) Errorf(format string, args ...any) {
	f.errors = append(f.errors, format)
}
func (f *fakeT) runCleanups() {
	for i := len(f.cleanups) - 1; i >= 0; i-- {
		f.cleanups[i]()
	}
}

// The in-memory listener hands out the connections that were dialed, in order, with
// distinct peer names, and fails Accept and Dial once it is closed.
func TestListener(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ln := daptest.NewListener()
		require.Equal(t, "pipe", ln.Addr().Network())

		a := ln.Dial()
		b := ln.Dial()
		sa, err := ln.Accept()
		require.NoError(t, err)
		sb, err := ln.Accept()
		require.NoError(t, err)
		require.Equal(t, "client-1", sa.RemoteAddr().String())
		require.Equal(t, "client-2", sb.RemoteAddr().String())
		require.Equal(t, "server", a.RemoteAddr().String())

		// Accept blocks until a connection is dialed.
		accepted := make(chan net.Conn)
		go func() {
			nc, err := ln.Accept()
			if err == nil {
				accepted <- nc
			}
			close(accepted)
		}()
		synctest.Wait()
		c := ln.Dial()
		nc := <-accepted
		require.NotNil(t, nc)

		// Close ends Accept, and closes what was not accepted.
		pending := ln.Dial()
		require.NoError(t, ln.Close())
		require.NoError(t, ln.Close())
		_, err = ln.Accept()
		require.ErrorIs(t, err, net.ErrClosed)
		_, err = pending.Read(make([]byte, 1))
		require.Error(t, err)

		for _, nc := range []net.Conn{a, b, sa, sb, c, nc} {
			nc.Close()
		}
	})
}
