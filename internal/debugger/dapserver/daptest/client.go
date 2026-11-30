package daptest

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
)

// DefaultTimeout is how long the client waits for the next message before it
// fails the test. It is a safety net that turns a hang into a failure that says
// what was awaited, not something a test relies on: inside a testing/synctest
// bubble it is fake time.
const DefaultTimeout = 30 * time.Second

// Client is a DAP client for tests, written on dapwire: it speaks to a server over
// any net.Conn, with the same framing, codec and limits as the real client will.
// It is not safe for concurrent use.
type Client struct {
	t       testing.TB
	nc      net.Conn
	wire    *dapwire.Conn
	timeout time.Duration
	stash   []dap.Message // Messages read while waiting for something else.
}

// NewClient returns a client over nc. It closes nc when the test ends.
func NewClient(t testing.TB, nc net.Conn) *Client {
	t.Helper()
	c := &Client{
		t:       t,
		nc:      nc,
		wire:    dapwire.NewConn(dapwire.Config{Transport: nc}),
		timeout: DefaultTimeout,
	}
	t.Cleanup(func() { _ = nc.Close() })
	return c
}

// SetTimeout sets how long the client waits for a message.
func (c *Client) SetTimeout(d time.Duration) { c.timeout = d }

// Conn returns the dapwire connection, for a test that needs more than the helpers.
func (c *Client) Conn() *dapwire.Conn { return c.wire }

// Close closes the connection.
func (c *Client) Close() { _ = c.nc.Close() }

// Send sends a request and returns its sequence number. It fails the test if the
// request cannot be sent.
func (c *Client) Send(req dap.RequestMessage) int {
	c.t.Helper()
	seq, err := c.wire.Send(req)
	if err != nil {
		c.t.Fatalf("sending %s: %v", req.GetRequest().Command, err)
	}
	return seq
}

// SendRaw writes bytes to the connection as they are, for a test that sends what
// a well-behaved client would not. It returns the error of the write.
func (c *Client) SendRaw(p []byte) error {
	_, err := c.nc.Write(p)
	return err
}

// ReadMessage returns the next message the server sends, or the error that ended
// the connection (io.EOF when the server closed it). It fails the test if nothing
// arrives within the timeout. Messages that an earlier Call stashed come first.
func (c *Client) ReadMessage() (dap.Message, error) {
	c.t.Helper()
	if len(c.stash) > 0 {
		msg := c.stash[0]
		c.stash = c.stash[1:]
		return msg, nil
	}
	return c.read()
}

func (c *Client) read() (dap.Message, error) {
	c.t.Helper()
	err := c.wire.SetReadDeadline(time.Now().Add(c.timeout))
	if err != nil && !errors.Is(err, io.ErrClosedPipe) {
		c.t.Fatalf("SetReadDeadline: %v", err)
	}
	msg, err := c.wire.Read(dapwire.MaxBody)
	if err != nil && msg == nil && isTimeout(err) {
		c.t.Fatalf("no message from the server within %v", c.timeout)
	}
	return msg, err
}

// TryRead is ReadMessage for a test that expects the server to say nothing for a
// while: a timeout is not a failure, it returns nil and a nil error. It is only
// good where no part of a message can be in the pipe, which is the case when the
// server writes whole messages and the client was not reading.
func (c *Client) TryRead() (dap.Message, error) {
	c.t.Helper()
	if len(c.stash) > 0 {
		msg := c.stash[0]
		c.stash = c.stash[1:]
		return msg, nil
	}
	err := c.wire.SetReadDeadline(time.Now().Add(c.timeout))
	if err != nil && !errors.Is(err, io.ErrClosedPipe) {
		c.t.Fatalf("SetReadDeadline: %v", err)
	}
	msg, err := c.wire.Read(dapwire.MaxBody)
	if err != nil && msg == nil && isTimeout(err) {
		return nil, nil
	}
	return msg, err
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// Next returns the next message the server sends, and fails the test if there is
// none (the server closed the connection, or sent nothing in time).
func (c *Client) Next() dap.Message {
	c.t.Helper()
	msg, err := c.ReadMessage()
	if err != nil {
		c.t.Fatalf("reading from the server: %v", err)
	}
	return msg
}

// NextResponse returns the next message, which must be a response.
func (c *Client) NextResponse() dap.ResponseMessage {
	c.t.Helper()
	msg := c.Next()
	resp, ok := msg.(dap.ResponseMessage)
	if !ok {
		c.t.Fatalf("expected a response, got %T", msg)
	}
	return resp
}

// ExpectClosed expects the server to have closed the connection, and to send
// nothing more (a message that arrives first fails the test). It returns what
// the read failed with.
func (c *Client) ExpectClosed() error {
	c.t.Helper()
	msg, err := c.ReadMessage()
	if err == nil {
		c.t.Fatalf("expected the server to close the connection, got %T", msg)
	}
	if isTimeout(err) {
		c.t.Fatalf("the server did not close the connection")
	}
	return err
}

// DrainUntilClosed reads and discards what the server sends, until it closes the
// connection, and returns what the read failed with. It fails the test if the
// connection is not closed within the timeout of a read.
func (c *Client) DrainUntilClosed() error {
	c.t.Helper()
	for {
		_, err := c.ReadMessage()
		if err != nil {
			return err
		}
	}
}

// Call sends a request and waits for its response, which it returns: a typed
// response, or *dap.ErrorResponse if the server answered with an error. Events that
// arrive meanwhile are kept for ReadMessage and ExpectEvent, in order. It fails the
// test if the connection ends first.
func (c *Client) Call(req dap.RequestMessage) dap.ResponseMessage {
	c.t.Helper()
	seq := c.Send(req)
	for {
		msg, err := c.read()
		if err != nil {
			c.t.Fatalf("waiting for the response to %s: %v", req.GetRequest().Command, err)
		}
		resp, ok := msg.(dap.ResponseMessage)
		if !ok {
			c.stash = append(c.stash, msg)
			continue
		}
		if resp.GetResponse().RequestSeq != seq {
			c.t.Fatalf("the response to %s has request_seq %d, want %d",
				req.GetRequest().Command, resp.GetResponse().RequestSeq, seq)
		}
		return resp
	}
}

// ExpectEvent returns the next message, which must be an event of type T.
func ExpectEvent[T dap.EventMessage](c *Client) T {
	c.t.Helper()
	msg := c.Next()
	ev, ok := msg.(T)
	if !ok {
		var want T
		c.t.Fatalf("expected %T, got %T: %+v", want, msg, msg)
	}
	return ev
}

// ExpectResponse returns the next message, which must be a successful response of
// type T.
func ExpectResponse[T dap.ResponseMessage](c *Client) T {
	c.t.Helper()
	msg := c.Next()
	resp, ok := msg.(T)
	if !ok {
		var want T
		c.t.Fatalf("expected %T, got %T: %+v", want, msg, msg)
	}
	return resp
}

// CallAs is Call with the type of the response checked: it fails the test if the
// server answered with an error or with another type.
func CallAs[T dap.ResponseMessage](c *Client, req dap.RequestMessage) T {
	c.t.Helper()
	resp := c.Call(req)
	got, ok := resp.(T)
	if !ok {
		var want T
		c.t.Fatalf("the response to %s is %T (%+v), expected %T",
			req.GetRequest().Command, resp, resp, want)
	}
	return got
}

// Initialize sends initialize, and returns the capabilities in the response.
func (c *Client) Initialize() dap.Capabilities {
	c.t.Helper()
	resp := CallAs[*dap.InitializeResponse](c, &dap.InitializeRequest{
		Request: dapwire.RequestHeader("initialize"),
		Arguments: dap.InitializeRequestArguments{
			ClientID:        "daptest",
			AdapterID:       "bag3l",
			LinesStartAt1:   true,
			ColumnsStartAt1: true,
			PathFormat:      "path",
		},
	})
	return resp.Body
}

// Attach sends attach with args and expects it to succeed, and then the
// initialized event, right behind it.
func (c *Client) Attach(args dapwire.AttachArguments) {
	c.t.Helper()
	raw, err := json.Marshal(args)
	if err != nil {
		c.t.Fatalf("encoding the attach arguments: %v", err)
	}
	CallAs[*dap.AttachResponse](c, &dap.AttachRequest{
		Request:   dapwire.RequestHeader("attach"),
		Arguments: raw,
	})
	ExpectEvent[*dap.InitializedEvent](c)
}

// Launch is Attach for launch.
func (c *Client) Launch(args dapwire.AttachArguments) {
	c.t.Helper()
	raw, err := json.Marshal(args)
	if err != nil {
		c.t.Fatalf("encoding the launch arguments: %v", err)
	}
	CallAs[*dap.LaunchResponse](c, &dap.LaunchRequest{
		Request:   dapwire.RequestHeader("launch"),
		Arguments: raw,
	})
	ExpectEvent[*dap.InitializedEvent](c)
}

// Connect initializes and attaches: the opening of every session.
func (c *Client) Connect(args dapwire.AttachArguments) dap.Capabilities {
	c.t.Helper()
	caps := c.Initialize()
	c.Attach(args)
	return caps
}

// ConfigurationDone sends configurationDone and expects it to succeed.
func (c *Client) ConfigurationDone() {
	c.t.Helper()
	CallAs[*dap.ConfigurationDoneResponse](c, &dap.ConfigurationDoneRequest{
		Request: dapwire.RequestHeader("configurationDone"),
	})
}

// Status calls bag3l/status.
func (c *Client) Status() dapwire.StatusBody {
	c.t.Helper()
	resp := CallAs[*dapwire.StatusResponse](c, &dapwire.StatusRequest{
		Request: dapwire.RequestHeader(dapwire.CmdStatus),
	})
	return resp.Body
}

// Disconnect sends disconnect, with terminateDebuggee if asked, and returns the
// response.
func (c *Client) Disconnect(terminate bool) dap.ResponseMessage {
	c.t.Helper()
	return c.Call(&dap.DisconnectRequest{
		Request:   dapwire.RequestHeader("disconnect"),
		Arguments: &dap.DisconnectArguments{TerminateDebuggee: terminate},
	})
}

// Request returns a request for command with no arguments, for a test that only
// needs the server to answer a command, whatever the command is (it is a
// *dap.ThreadsRequest in disguise: its header is the only thing that is sent).
func Request(command string) *dap.ThreadsRequest {
	return &dap.ThreadsRequest{Request: dapwire.RequestHeader(command)}
}
