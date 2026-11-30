package dapwire

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/google/go-dap"
)

// Config is the input to NewConn. It is not retained.
type Config struct {
	// Transport is the connection to the peer. Required.
	Transport net.Conn

	// Codec decodes incoming messages. Defaults to NewCodec().
	Codec *dap.Codec
}

// Conn is one end of a DAP connection: it reads decoded messages and sends
// messages with consecutive sequence numbers. Read must be called from one
// goroutine at a time; every other method is safe for concurrent use.
type Conn struct {
	nc    net.Conn
	r     *Reader
	codec *dap.Codec

	wmu          sync.Mutex // Guards seq, wbuf, writeTimeout and writes to nc.
	seq          int
	wbuf         []byte
	writeTimeout time.Duration
}

// maxRetainedFrame is the largest write buffer a Conn keeps between messages.
const maxRetainedFrame = 1 << 20

// NewConn returns a Conn over cfg.Transport.
func NewConn(cfg Config) *Conn {
	codec := cfg.Codec
	if codec == nil {
		codec = NewCodec()
	}
	return &Conn{
		nc:    cfg.Transport,
		r:     NewReader(cfg.Transport),
		codec: codec,
	}
}

// Read reads and decodes the next message; limit bounds the body size (see
// Reader.ReadFrame). Framing and transport errors return a nil message and are
// final: the connection must be closed. Decoding errors keep go-dap's
// contract: the error is non-nil and the message may be non-nil but partially
// filled. Use RequestOf to recover the request header from a failed decode.
func (c *Conn) Read(limit int) (dap.Message, error) {
	body, err := c.r.ReadFrame(limit)
	if err != nil {
		return nil, err
	}
	return c.codec.DecodeMessage(body)
}

// Send stamps msg with the next sequence number and its "type", and writes
// the frame with a single Write call. It returns the sequence number.
//
// A message whose body would exceed MaxBody is not written: Send returns a
// *TooLargeError, and the connection is still usable (the peer would have
// rejected the frame and closed the connection).
func (c *Conn) Send(msg dap.Message) (int, error) {
	return c.send(msg, nil)
}

// SendRequest is Send for a request. register is called with the assigned
// sequence number after it is stamped and before the frame is written, so a
// client can record the pending request before a response can arrive.
func (c *Conn) SendRequest(req dap.RequestMessage, register func(seq int)) error {
	_, err := c.send(req, register)
	return err
}

func (c *Conn) send(msg dap.Message, register func(seq int)) (int, error) {
	// The sequence number is assigned under the write lock so that it
	// increases in wire order, as DAP requires.
	c.wmu.Lock()
	defer c.wmu.Unlock()

	next := c.seq + 1
	err := stamp(msg, next)
	if err != nil {
		return 0, err
	}
	body, err := json.Marshal(msg)
	if err != nil {
		return 0, err
	}
	if len(body) > MaxBody {
		return 0, &TooLargeError{Size: int64(len(body)), Limit: MaxBody}
	}
	c.seq = next
	if register != nil {
		register(next)
	}
	if c.writeTimeout > 0 {
		err = c.nc.SetWriteDeadline(time.Now().Add(c.writeTimeout))
		if err != nil {
			return next, err
		}
	}
	c.wbuf = AppendFrame(c.wbuf[:0], body)
	_, err = c.nc.Write(c.wbuf)
	if cap(c.wbuf) > maxRetainedFrame {
		c.wbuf = nil // Do not keep a large frame's buffer for the life of the connection.
	}
	return next, err
}

// stamp sets the fields of the embedded protocol header that go-dap leaves to
// the caller: seq and type.
func stamp(msg dap.Message, seq int) error {
	switch m := msg.(type) {
	case dap.ResponseMessage:
		r := m.GetResponse()
		r.Seq, r.Type = seq, "response"
	case dap.EventMessage:
		e := m.GetEvent()
		e.Seq, e.Type = seq, "event"
	case dap.RequestMessage:
		q := m.GetRequest()
		q.Seq, q.Type = seq, "request"
	default:
		return fmt.Errorf("dapwire: cannot send %T", msg)
	}
	return nil
}

// SetReadDeadline sets the deadline for future and pending Read calls.
func (c *Conn) SetReadDeadline(t time.Time) error { return c.nc.SetReadDeadline(t) }

// SetWriteDeadline sets one absolute deadline for the writes that follow, until
// it is changed. A write timeout set with SetWriteTimeout replaces it at the
// next Send.
func (c *Conn) SetWriteDeadline(t time.Time) error { return c.nc.SetWriteDeadline(t) }

// SetWriteTimeout makes every Send give its frame d to be written, counted from
// the start of that write; d <= 0 turns it off. A peer that stops reading then
// fails the Send instead of blocking it for ever.
func (c *Conn) SetWriteTimeout(d time.Duration) {
	c.wmu.Lock()
	c.writeTimeout = d
	c.wmu.Unlock()
}

// RemoteAddr returns the peer's address.
func (c *Conn) RemoteAddr() net.Addr { return c.nc.RemoteAddr() }

// Close closes the transport.
func (c *Conn) Close() error { return c.nc.Close() }

// RequestOf recovers the request header (seq and command) from the result of
// Read when decoding failed but the peer did send a request: an unknown
// command, or arguments of the wrong JSON type. ok is false when nothing
// usable was recovered (malformed JSON, not a request, a framing error).
func RequestOf(msg dap.Message, err error) (seq int, command string, ok bool) {
	var fieldErr *dap.DecodeProtocolMessageFieldError
	if errors.As(err, &fieldErr) && fieldErr.SubType == "Request" {
		return fieldErr.Seq, fieldErr.FieldValue, true
	}
	req, isReq := msg.(dap.RequestMessage)
	if isReq {
		r := req.GetRequest()
		return r.Seq, r.Command, true
	}
	return 0, "", false
}

// RequestHeader returns the header of a request for command; Send fills in
// seq and type.
func RequestHeader(command string) dap.Request {
	return dap.Request{Command: command}
}

// ResponseTo returns the header of a successful response to req; Send fills in
// seq and type.
func ResponseTo(req dap.RequestMessage) dap.Response {
	r := req.GetRequest()
	return dap.Response{RequestSeq: r.Seq, Command: r.Command, Success: true}
}

// EventHeader returns the header of the named event; Send fills in seq and
// type.
func EventHeader(name string) dap.Event {
	return dap.Event{Event: name}
}
