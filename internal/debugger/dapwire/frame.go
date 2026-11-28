// Package dapwire is the part of the DAP stack shared by the debuggee's server
// and the debugger's client: size-bounded Content-Length framing, the go-dap
// codec extended with the bag3l/* requests, and helpers that build
// correctly-addressed responses and events.
//
// The package never uses go-dap's own reader or writer (its ReadProtocolMessage,
// ReadBaseMessage, WriteProtocolMessage and WriteBaseMessage): go-dap's reader
// cannot be bounded (a fixed 4 MiB cap, a body buffer allocated before the body
// is read, an unbounded header line), and its writer makes two Write calls per
// message. Reader and Conn replace them (docs/debugger_notes/S5.md section 4). A
// test keeps those identifiers out of the non-test sources of this package and
// of dapserver.
//
// Importing the package starts no goroutine and opens no socket.
package dapwire

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

const (
	// MaxPreAuthBody is the largest message body accepted from a peer that has
	// not authenticated yet (spec 5).
	MaxPreAuthBody = 64 << 10

	// MaxBody is the largest message body accepted at any time (spec 5).
	MaxBody = 16 << 20

	// maxHeaderLine bounds one header line including its CRLF. It is also the
	// size of the bufio buffer, which is what enforces the bound.
	maxHeaderLine = 512

	// maxHeaderLines bounds the number of header lines of one frame.
	maxHeaderLines = 8
)

// ErrBadFrame is wrapped by every error that reports malformed framing.
var ErrBadFrame = errors.New("dapwire: malformed frame")

// TooLargeError reports a frame whose declared body exceeds the limit. Only
// the header has been consumed: the stream cannot be resynchronized and the
// connection must be closed.
type TooLargeError struct {
	Size  int64 // Declared Content-Length; saturates at math.MaxInt64.
	Limit int
}

func (e *TooLargeError) Error() string {
	return fmt.Sprintf("dapwire: message of %d bytes exceeds the limit of %d bytes", e.Size, e.Limit)
}

// Reader reads Content-Length framed messages from a stream. It is not safe for
// concurrent use.
type Reader struct {
	br *bufio.Reader
}

// NewReader returns a Reader that reads from r.
func NewReader(r io.Reader) *Reader {
	return &Reader{br: bufio.NewReaderSize(r, maxHeaderLine)}
}

// ReadFrame reads the next frame and returns its body. A frame whose declared
// length exceeds limit is rejected with *TooLargeError after its header has
// been read and before any of its body is read or allocated.
//
// Every error other than a clean io.EOF between frames leaves the stream in a
// state that cannot be resynchronized: a malformed header (wrapping
// ErrBadFrame), a header line over 512 bytes, an over-limit frame
// (*TooLargeError), an end of stream inside a frame (io.ErrUnexpectedEOF) or a
// failure of the underlying reader. The caller must close the connection.
//
// A clean end of stream between frames is reported as io.EOF; an end of
// stream inside a frame as io.ErrUnexpectedEOF.
func (r *Reader) ReadFrame(limit int) ([]byte, error) {
	length := int64(-1)
	for i := range maxHeaderLines {
		line, err := r.br.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			return nil, fmt.Errorf("%w: header line too long", ErrBadFrame)
		}
		if errors.Is(err, io.EOF) && (len(line) > 0 || i > 0) {
			err = io.ErrUnexpectedEOF
		}
		if err != nil {
			return nil, err
		}
		if !bytes.HasSuffix(line, []byte("\r\n")) {
			return nil, fmt.Errorf("%w: header line not terminated by CRLF", ErrBadFrame)
		}
		line = line[:len(line)-2]
		if len(line) == 0 {
			return r.readBody(length, limit)
		}

		name, value, found := bytes.Cut(line, []byte(":"))
		if !found {
			return nil, fmt.Errorf("%w: header line without a colon", ErrBadFrame)
		}
		if !strings.EqualFold(string(name), "Content-Length") {
			continue // Other header fields are ignored.
		}
		if length >= 0 {
			return nil, fmt.Errorf("%w: duplicate Content-Length", ErrBadFrame)
		}
		length, err = parseLength(bytes.TrimSpace(value))
		if err != nil {
			return nil, err
		}
	}
	return nil, fmt.Errorf("%w: too many header lines", ErrBadFrame)
}

func (r *Reader) readBody(length int64, limit int) ([]byte, error) {
	if length < 0 {
		return nil, fmt.Errorf("%w: missing Content-Length", ErrBadFrame)
	}
	if length > int64(limit) {
		return nil, &TooLargeError{Size: length, Limit: limit}
	}
	body := make([]byte, length)
	_, err := io.ReadFull(r.br, body)
	if errors.Is(err, io.EOF) {
		err = io.ErrUnexpectedEOF // The header was already consumed.
	}
	if err != nil {
		return nil, err
	}
	return body, nil
}

// parseLength parses a Content-Length value: ASCII digits only, no sign.
func parseLength(v []byte) (int64, error) {
	n, err := strconv.ParseUint(string(v), 10, 63)
	if errors.Is(err, strconv.ErrRange) {
		return math.MaxInt64, nil // Saturate; the caller rejects it as too large.
	}
	if err != nil {
		return 0, fmt.Errorf("%w: invalid Content-Length", ErrBadFrame)
	}
	return int64(n), nil
}

// AppendFrame appends the Content-Length framing of body to dst.
func AppendFrame(dst, body []byte) []byte {
	dst = append(dst, "Content-Length: "...)
	dst = strconv.AppendInt(dst, int64(len(body)), 10)
	dst = append(dst, "\r\n\r\n"...)
	return append(dst, body...)
}
