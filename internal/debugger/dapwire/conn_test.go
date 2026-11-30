package dapwire_test

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// countingConn counts the Write calls made on a connection.
type countingConn struct {
	net.Conn
	writes atomic.Int64
}

func (c *countingConn) Write(p []byte) (int, error) {
	c.writes.Add(1)
	return c.Conn.Write(p)
}

// drain reads frames from nc until it closes, and returns their bodies.
func drain(nc net.Conn, limit int) (chan []byte, chan error) {
	frames := make(chan []byte, 4096)
	done := make(chan error, 1)
	go func() {
		r := dapwire.NewReader(nc)
		for {
			body, err := r.ReadFrame(limit)
			if err != nil {
				close(frames)
				done <- err
				return
			}
			frames <- body
		}
	}()
	return frames, done
}

// Send gives every message the next sequence number and the "type" go-dap
// leaves blank, whatever kind it is, in the order they are sent.
func TestSendStampsSeqAndType(t *testing.T) {
	cs, ss := net.Pipe()
	defer cs.Close()
	defer ss.Close()
	frames, _ := drain(ss, dapwire.MaxBody)
	conn := dapwire.NewConn(dapwire.Config{Transport: cs})

	req := &dap.InitializeRequest{Request: dapwire.RequestHeader("initialize")}
	seq, err := conn.Send(req)
	require.NoError(t, err)
	require.Equal(t, 1, seq)

	resp := &dap.ContinueResponse{Response: dapwire.ResponseTo(&dap.ContinueRequest{
		Request: dap.Request{ProtocolMessage: dap.ProtocolMessage{Seq: 40}, Command: "continue"},
	})}
	seq, err = conn.Send(resp)
	require.NoError(t, err)
	require.Equal(t, 2, seq)

	ev := &dap.InitializedEvent{Event: dapwire.EventHeader("initialized")}
	seq, err = conn.Send(ev)
	require.NoError(t, err)
	require.Equal(t, 3, seq)

	want := []string{
		`{"seq":1,"type":"request","command":"initialize","arguments":{"adapterID":"","linesStartAt1":false,"columnsStartAt1":false}}`,
		`{"seq":2,"type":"response","request_seq":40,"success":true,"command":"continue","body":{"allThreadsContinued":false}}`,
		`{"seq":3,"type":"event","event":"initialized"}`,
	}
	for _, w := range want {
		require.JSONEq(t, w, string(<-frames))
	}
}

// One message is one Write call: the frame's header and body are never split,
// which is what makes a frame atomic on the wire (go-dap's writer makes two).
func TestSendIsOneWritePerFrame(t *testing.T) {
	cs, ss := net.Pipe()
	defer cs.Close()
	defer ss.Close()
	counted := &countingConn{Conn: cs}
	frames, _ := drain(ss, dapwire.MaxBody)
	conn := dapwire.NewConn(dapwire.Config{Transport: counted})

	for range 3 {
		_, err := conn.Send(&dap.InitializedEvent{Event: dapwire.EventHeader("initialized")})
		require.NoError(t, err)
		<-frames
	}
	require.Equal(t, int64(3), counted.writes.Load())
}

// Many goroutines sending at once get frames that are intact, and sequence
// numbers that increase in wire order, as DAP requires.
func TestConcurrentSendKeepsFramesIntactAndSeqInWireOrder(t *testing.T) {
	cs, ss := net.Pipe()
	defer cs.Close()
	defer ss.Close()
	frames, _ := drain(ss, dapwire.MaxBody)
	conn := dapwire.NewConn(dapwire.Config{Transport: cs})

	const senders, each = 50, 20
	var wg sync.WaitGroup
	for g := range senders {
		wg.Go(func() {
			for i := range each {
				ev := &dap.OutputEvent{
					Event: dapwire.EventHeader("output"),
					Body:  dap.OutputEventBody{Output: strings.Repeat("x", (g*each+i)%300), Category: "stdout"},
				}
				_, err := conn.Send(ev)
				if err != nil {
					t.Errorf("Send: %v", err)
					return
				}
			}
		})
	}

	for want := 1; want <= senders*each; want++ {
		body := <-frames
		var m struct {
			Seq  int    `json:"seq"`
			Type string `json:"type"`
		}
		require.NoError(t, json.Unmarshal(body, &m), "frame %d: %q", want, body)
		require.Equal(t, want, m.Seq, "sequence numbers must increase in wire order")
		require.Equal(t, "event", m.Type)
	}
	wg.Wait()
}

// A message that would exceed what the peer accepts is refused before anything
// is written, and the connection goes on.
func TestSendRefusesAnOversizedMessage(t *testing.T) {
	cs, ss := net.Pipe()
	defer cs.Close()
	defer ss.Close()
	counted := &countingConn{Conn: cs}
	frames, _ := drain(ss, dapwire.MaxBody)
	conn := dapwire.NewConn(dapwire.Config{Transport: counted})

	huge := &dapwire.StatusResponse{
		Response: dap.Response{Success: true, Command: dapwire.CmdStatus},
		Body:     dapwire.StatusBody{Program: strings.Repeat("p", dapwire.MaxBody+1), Args: []string{}},
	}
	_, err := conn.Send(huge)
	var tooLarge *dapwire.TooLargeError
	require.ErrorAs(t, err, &tooLarge)
	require.Greater(t, tooLarge.Size, int64(dapwire.MaxBody))
	require.Equal(t, dapwire.MaxBody, tooLarge.Limit)
	require.Zero(t, counted.writes.Load(), "nothing is written for a message that is refused")

	// The refusal did not consume a sequence number or break the connection.
	seq, err := conn.Send(&dap.InitializedEvent{Event: dapwire.EventHeader("initialized")})
	require.NoError(t, err)
	require.Equal(t, 1, seq)
	require.JSONEq(t, `{"seq":1,"type":"event","event":"initialized"}`, string(<-frames))
}

func TestSendRejectsWhatIsNotAMessage(t *testing.T) {
	cs, ss := net.Pipe()
	defer cs.Close()
	defer ss.Close()
	conn := dapwire.NewConn(dapwire.Config{Transport: cs})
	_, err := conn.Send(nil)
	require.Error(t, err)
}

// With a write timeout, a peer that stops reading fails the Send instead of
// blocking it for ever. The timer is the bubble's: no real waiting.
func TestSendFailsWhenThePeerStopsReading(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cs, ss := net.Pipe()
		conn := dapwire.NewConn(dapwire.Config{Transport: cs})
		conn.SetWriteTimeout(5 * time.Second)

		start := time.Now()
		_, err := conn.Send(&dap.InitializedEvent{Event: dapwire.EventHeader("initialized")})
		require.ErrorIs(t, err, os.ErrDeadlineExceeded)
		require.Equal(t, 5*time.Second, time.Since(start))

		cs.Close()
		ss.Close()
	})
}

// An absolute write deadline, which the server uses before a peer has
// authenticated, bounds the write the same way.
func TestSendHonorsAnAbsoluteWriteDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cs, ss := net.Pipe()
		conn := dapwire.NewConn(dapwire.Config{Transport: cs})
		start := time.Now()
		require.NoError(t, conn.SetWriteDeadline(start.Add(3*time.Second)))

		_, err := conn.Send(&dap.InitializedEvent{Event: dapwire.EventHeader("initialized")})
		require.ErrorIs(t, err, os.ErrDeadlineExceeded)
		require.Equal(t, 3*time.Second, time.Since(start))

		cs.Close()
		ss.Close()
	})
}

// Read decodes with the extended codec, and returns what the transport says when
// the framing fails.
func TestConnReadDecodesAndReportsFramingErrors(t *testing.T) {
	cs, ss := net.Pipe()
	defer ss.Close()
	conn := dapwire.NewConn(dapwire.Config{Transport: ss})

	go func() {
		_, _ = cs.Write(dapwire.AppendFrame(nil, []byte(`{"seq":3,"type":"request","command":"bag3l/status"}`)))
		_, _ = cs.Write([]byte("Content-Length: 99999999\r\n\r\n"))
		cs.Close()
	}()

	msg, err := conn.Read(dapwire.MaxPreAuthBody)
	require.NoError(t, err)
	status, ok := msg.(*dapwire.StatusRequest)
	require.True(t, ok, "%T", msg)
	require.Equal(t, 3, status.Seq)

	msg, err = conn.Read(dapwire.MaxPreAuthBody)
	require.Nil(t, msg)
	var tooLarge *dapwire.TooLargeError
	require.ErrorAs(t, err, &tooLarge)
	_, _, ok = dapwire.RequestOf(msg, err)
	require.False(t, ok, "a framing error cannot be answered")
}

// RequestOf recovers what is needed to answer a request that did not decode,
// for every kind of input go-dap's decoder reports differently.
func TestRequestOf(t *testing.T) {
	codec := dapwire.NewCodec()
	tests := []struct {
		name    string
		input   string
		wantOK  bool
		wantSeq int
		wantCmd string
	}{
		{"unknown command", `{"seq":7,"type":"request","command":"bag3l/bogus"}`, true, 7, "bag3l/bogus"},
		{"missing command", `{"seq":9,"type":"request"}`, true, 9, ""},
		{"argument of the wrong type", `{"seq":11,"type":"request","command":"continue","arguments":{"threadId":"x"}}`, true, 11, "continue"},
		{"arguments is a number", `{"seq":12,"type":"request","command":"continue","arguments":5}`, true, 12, "continue"},
		{"known command, decodes fine", `{"seq":8,"type":"request","command":"readMemory"}`, true, 8, "readMemory"},
		{"unknown type", `{"seq":10,"type":"bogus"}`, false, 0, ""},
		{"malformed JSON", `{"seq":`, false, 0, ""},
		{"top-level array", `[1,2]`, false, 0, ""},
		{"empty body", ``, false, 0, ""},
		{"seq of the wrong type", `{"seq":"7","type":"request","command":"threads"}`, false, 0, ""},
		{"unknown event", `{"seq":3,"type":"event","event":"nope"}`, false, 0, ""},
		{"a response", `{"seq":3,"type":"response","request_seq":1,"success":true,"command":"initialize"}`, false, 0, ""},
		{"a success response to an unknown command", `{"seq":3,"type":"response","request_seq":1,"success":true,"command":"nope"}`, false, 0, ""},
		{"an error response to an unknown command", `{"seq":3,"type":"response","request_seq":1,"success":false,"command":"nope"}`, false, 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg, err := codec.DecodeMessage([]byte(tt.input))
			seq, cmd, ok := dapwire.RequestOf(msg, err)
			require.Equal(t, tt.wantOK, ok)
			require.Equal(t, tt.wantSeq, seq)
			require.Equal(t, tt.wantCmd, cmd)
		})
	}
}

// The error response has the shape of spec 13.3: a short message, and a
// structured body with id, format and showUser. Send fills in seq and type.
func TestErrorTo(t *testing.T) {
	marshal := func(resp *dap.ErrorResponse) string {
		resp.Seq, resp.Type = 5, "response"
		b, err := json.Marshal(resp)
		require.NoError(t, err)
		return string(b)
	}

	got := marshal(dapwire.ErrorTo(7, "evaluate", dapwire.ErrorDetail{
		Message:  "bad expression",
		ID:       dapwire.ErrIDInvalidRequest,
		Format:   "the expression is not valid: unexpected }",
		ShowUser: true,
	}))
	require.JSONEq(t, `{"seq":5,"type":"response","request_seq":7,"success":false,"command":"evaluate",
		"message":"bad expression",
		"body":{"error":{"id":3,"format":"the expression is not valid: unexpected }","showUser":true}}}`, got)

	// Defaults: the id is positive, the format is the message, nothing is shown.
	got = marshal(dapwire.ErrorTo(1, "x", dapwire.ErrorDetail{Message: "boom"}))
	require.JSONEq(t, `{"seq":5,"type":"response","request_seq":1,"success":false,"command":"x",
		"message":"boom","body":{"error":{"id":1,"format":"boom","showUser":false}}}`, got)

	got = marshal(dapwire.NotStopped(9, "variables"))
	require.JSONEq(t, `{"seq":5,"type":"response","request_seq":9,"success":false,"command":"variables",
		"message":"notStopped",
		"body":{"error":{"id":4,"format":"the program is not stopped","showUser":false}}}`, got)
	require.Equal(t, "notStopped", dapwire.MessageNotStopped)

	// Every id is positive and distinct.
	ids := []int{
		dapwire.ErrIDGeneric, dapwire.ErrIDUnsupported, dapwire.ErrIDInvalidRequest, dapwire.ErrIDNotStopped,
		dapwire.ErrIDAuthFailed, dapwire.ErrIDBusy, dapwire.ErrIDExited, dapwire.ErrIDInternal,
		dapwire.ErrIDNotStarted, dapwire.ErrIDCancelled,
	}
	seen := map[int]bool{}
	for _, id := range ids {
		require.Positive(t, id)
		require.False(t, seen[id], "duplicate error id %d", id)
		seen[id] = true
	}
}

// A request goes out and comes back the way a client uses it: SendRequest
// registers the sequence number before the frame is on the wire.
func TestSendRequestRegistersBeforeWriting(t *testing.T) {
	cs, ss := net.Pipe()
	defer cs.Close()
	defer ss.Close()
	conn := dapwire.NewConn(dapwire.Config{Transport: cs})

	registered := make(chan int, 1)
	written := make(chan struct{})
	go func() {
		r := dapwire.NewReader(ss)
		_, err := r.ReadFrame(dapwire.MaxBody)
		if err != nil {
			t.Errorf("ReadFrame: %v", err)
		}
		close(written)
	}()
	err := conn.SendRequest(&dap.ThreadsRequest{Request: dapwire.RequestHeader("threads")}, func(seq int) {
		select {
		case <-written:
			t.Error("the frame was written before the sequence number was registered")
		default:
		}
		registered <- seq
	})
	require.NoError(t, err)
	require.Equal(t, 1, <-registered)
	<-written
}

func TestSendReportsTheTransportError(t *testing.T) {
	cs, ss := net.Pipe()
	ss.Close()
	conn := dapwire.NewConn(dapwire.Config{Transport: cs})
	_, err := conn.Send(&dap.InitializedEvent{Event: dapwire.EventHeader("initialized")})
	require.Error(t, err)
	require.True(t, errors.Is(err, net.ErrClosed) || strings.Contains(err.Error(), "closed"), "%v", err)
}
