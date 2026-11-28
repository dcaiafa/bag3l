package dapwire_test

import (
	"bytes"
	"errors"
	"io"
	"math"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/stretchr/testify/require"
)

func frame(body string) string {
	return "Content-Length: " + strconv.Itoa(len(body)) + "\r\n\r\n" + body
}

// ReadFrame returns the body of each frame, whatever the other header fields
// say, and ignores the ones it does not know.
func TestReadFrameValid(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"plain", "Content-Length: 5\r\n\r\nhello", "hello"},
		{"empty body", "Content-Length: 0\r\n\r\n", ""},
		{"lower case header name", "content-length: 5\r\n\r\nhello", "hello"},
		{"upper case header name", "CONTENT-LENGTH: 5\r\n\r\nhello", "hello"},
		{"spaces around the value", "Content-Length:   5  \r\n\r\nhello", "hello"},
		{"no space after the colon", "Content-Length:5\r\n\r\nhello", "hello"},
		{"leading zeros", "Content-Length: 0005\r\n\r\nhello", "hello"},
		{"other fields are ignored", "Content-Type: application/vscode-jsonrpc; charset=utf-8\r\nContent-Length: 5\r\n\r\nhello", "hello"},
		{"other fields after", "Content-Length: 5\r\nX-Other: 1\r\n\r\nhello", "hello"},
		{"body with a blank line in it", "Content-Length: 12\r\n\r\nab\r\n\r\ncd\r\n\r\n", "ab\r\n\r\ncd\r\n\r\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := dapwire.NewReader(strings.NewReader(tt.input))
			body, err := r.ReadFrame(dapwire.MaxBody)
			require.NoError(t, err)
			require.Equal(t, tt.want, string(body))
			_, err = r.ReadFrame(dapwire.MaxBody)
			require.ErrorIs(t, err, io.EOF)
		})
	}
}

func TestReadFrameTwoFramesBackToBack(t *testing.T) {
	input := frame(`{"a":1}`) + frame(`{"b":22}`) + frame("")
	r := dapwire.NewReader(strings.NewReader(input))
	for _, want := range []string{`{"a":1}`, `{"b":22}`, ""} {
		body, err := r.ReadFrame(dapwire.MaxBody)
		require.NoError(t, err)
		require.Equal(t, want, string(body))
	}
	_, err := r.ReadFrame(dapwire.MaxBody)
	require.ErrorIs(t, err, io.EOF)
}

// A malformed header is an error that the connection does not survive.
func TestReadFrameMalformedHeaders(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"no colon", "Content-Length 5\r\n\r\nhello"},
		{"http request line", "GET / HTTP/1.1\r\nHost: x\r\n\r\n"},
		{"missing content length", "Content-Type: x\r\n\r\nhello"},
		{"blank line first", "\r\nContent-Length: 5\r\n\r\nhello"},
		{"duplicate content length", "Content-Length: 5\r\nContent-Length: 5\r\n\r\nhello"},
		{"negative", "Content-Length: -5\r\n\r\nhello"},
		{"plus sign", "Content-Length: +5\r\n\r\nhello"},
		{"hex", "Content-Length: 0x5\r\n\r\nhello"},
		{"underscore", "Content-Length: 1_0\r\n\r\nhelloworld"},
		{"empty value", "Content-Length:\r\n\r\nhello"},
		{"blank value", "Content-Length:   \r\n\r\nhello"},
		{"not a number", "Content-Length: five\r\n\r\nhello"},
		{"number then junk", "Content-Length: 5 6\r\n\r\nhello"},
		{"bare LF", "Content-Length: 5\n\nhello"},
		{"bare LF in the blank line", "Content-Length: 5\r\n\nhello"},
		{"too many header lines", "A: 1\r\nB: 2\r\nC: 3\r\nD: 4\r\nE: 5\r\nF: 6\r\nG: 7\r\nH: 8\r\nContent-Length: 5\r\n\r\nhello"},
		{"header line over 512 bytes", "X: " + strings.Repeat("a", 600) + "\r\nContent-Length: 5\r\n\r\nhello"},
		{"nothing but one huge line", strings.Repeat("A", 1<<20)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := dapwire.NewReader(strings.NewReader(tt.input))
			body, err := r.ReadFrame(dapwire.MaxBody)
			require.Error(t, err)
			require.Nil(t, body)
			require.ErrorIs(t, err, dapwire.ErrBadFrame)
			var tooLarge *dapwire.TooLargeError
			require.False(t, errors.As(err, &tooLarge))
		})
	}
}

// The end of the stream is io.EOF between frames and io.ErrUnexpectedEOF inside
// one.
func TestReadFrameTruncations(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  error
	}{
		{"empty stream", "", io.EOF},
		{"in a header line", "Content-Len", io.ErrUnexpectedEOF},
		{"after a header line", "Content-Length: 5\r\n", io.ErrUnexpectedEOF},
		{"after the blank line", "Content-Length: 5\r\n\r\n", io.ErrUnexpectedEOF},
		{"in the body", "Content-Length: 5\r\n\r\nhel", io.ErrUnexpectedEOF},
		{"in the blank line", "Content-Length: 5\r\n\r", io.ErrUnexpectedEOF},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := dapwire.NewReader(strings.NewReader(tt.input))
			body, err := r.ReadFrame(dapwire.MaxBody)
			require.Nil(t, body)
			require.ErrorIs(t, err, tt.want)
		})
	}
}

// A frame is accepted up to the limit and rejected beyond it, with the sizes in
// the error.
func TestReadFrameLimit(t *testing.T) {
	t.Run("exactly at the limit", func(t *testing.T) {
		body := strings.Repeat("x", 100)
		r := dapwire.NewReader(strings.NewReader(frame(body)))
		got, err := r.ReadFrame(100)
		require.NoError(t, err)
		require.Equal(t, body, string(got))
	})

	t.Run("one byte over", func(t *testing.T) {
		r := dapwire.NewReader(strings.NewReader(frame(strings.Repeat("x", 101))))
		got, err := r.ReadFrame(100)
		require.Nil(t, got)
		var tooLarge *dapwire.TooLargeError
		require.ErrorAs(t, err, &tooLarge)
		require.Equal(t, int64(101), tooLarge.Size)
		require.Equal(t, 100, tooLarge.Limit)
		require.False(t, errors.Is(err, dapwire.ErrBadFrame))
	})

	t.Run("a length that overflows saturates", func(t *testing.T) {
		r := dapwire.NewReader(strings.NewReader("Content-Length: 99999999999999999999999999\r\n\r\n"))
		_, err := r.ReadFrame(dapwire.MaxBody)
		var tooLarge *dapwire.TooLargeError
		require.ErrorAs(t, err, &tooLarge)
		require.Equal(t, int64(math.MaxInt64), tooLarge.Size)
	})

	t.Run("the limits of the spec", func(t *testing.T) {
		require.Equal(t, 64*1024, dapwire.MaxPreAuthBody)
		require.Equal(t, 16*1024*1024, dapwire.MaxBody)
	})

	t.Run("5 MiB is read at the post-attach limit", func(t *testing.T) {
		// go-dap's own reader has a 4 MiB cap and would reject this.
		body := bytes.Repeat([]byte("y"), 5<<20)
		r := dapwire.NewReader(bytes.NewReader(dapwire.AppendFrame(nil, body)))
		got, err := r.ReadFrame(dapwire.MaxBody)
		require.NoError(t, err)
		require.Equal(t, len(body), len(got))
	})

	t.Run("the same 5 MiB is rejected at the pre-attach limit", func(t *testing.T) {
		body := bytes.Repeat([]byte("y"), 5<<20)
		r := dapwire.NewReader(bytes.NewReader(dapwire.AppendFrame(nil, body)))
		_, err := r.ReadFrame(dapwire.MaxPreAuthBody)
		var tooLarge *dapwire.TooLargeError
		require.ErrorAs(t, err, &tooLarge)
	})
}

// countingReader counts what is read from it.
type countingReader struct {
	r io.Reader
	n int
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += n
	return n, err
}

// An over-limit frame is rejected from its header: the body is neither read nor
// allocated. A peer that declares 16 MiB and sends nothing must not make the
// reader allocate or wait for it.
func TestReadFrameOverLimitDoesNotReadOrAllocateTheBody(t *testing.T) {
	// Only the header: the body would block (or fail) if the reader wanted it.
	header := "Content-Length: 16777216\r\n\r\n"
	src := &countingReader{r: strings.NewReader(header)}
	r := dapwire.NewReader(src)

	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	_, err := r.ReadFrame(dapwire.MaxPreAuthBody)
	runtime.ReadMemStats(&after)

	var tooLarge *dapwire.TooLargeError
	require.ErrorAs(t, err, &tooLarge)
	require.Equal(t, len(header), src.n, "only the header is read")
	allocated := after.TotalAlloc - before.TotalAlloc
	require.Less(t, allocated, uint64(64<<10),
		"the reader allocated %d bytes for a frame it rejects from its header", allocated)

	// A header line that never ends is bounded too: 512 bytes are consumed, not
	// the whole stream.
	endless := &countingReader{r: io.LimitReader(repeatReader('A'), 64<<20)}
	_, err = dapwire.NewReader(endless).ReadFrame(dapwire.MaxBody)
	require.ErrorIs(t, err, dapwire.ErrBadFrame)
	require.LessOrEqual(t, endless.n, 512)
}

type repeatReader byte

func (r repeatReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = byte(r)
	}
	return len(p), nil
}

func TestAppendFrameRoundTrip(t *testing.T) {
	bodies := [][]byte{nil, []byte("{}"), bytes.Repeat([]byte("z"), 70000), []byte("héllo\r\n\r\nwörld")}
	var stream []byte
	for _, b := range bodies {
		stream = dapwire.AppendFrame(stream, b)
	}
	r := dapwire.NewReader(bytes.NewReader(stream))
	for _, want := range bodies {
		got, err := r.ReadFrame(dapwire.MaxBody)
		require.NoError(t, err)
		require.Equal(t, string(want), string(got))
	}
	_, err := r.ReadFrame(dapwire.MaxBody)
	require.ErrorIs(t, err, io.EOF)

	// The header is exactly what the spec says.
	require.Equal(t, "Content-Length: 2\r\n\r\n{}", string(dapwire.AppendFrame(nil, []byte("{}"))))
}

// FuzzReadFrame feeds arbitrary bytes to the reader, as a hostile peer would.
// The properties: it never panics, never returns a body above the limit, a
// returned frame re-encodes to what a second reader reads back, and an error is
// final in the sense that a stream with an error cannot be mistaken for a
// stream with data.
func FuzzReadFrame(f *testing.F) {
	f.Add([]byte("Content-Length: 5\r\n\r\nhello"))
	f.Add([]byte("Content-Length: 2\r\n\r\n{}Content-Length: 2\r\n\r\n{}"))
	f.Add([]byte("Content-Length: 99999999999999999999\r\n\r\n"))
	f.Add([]byte("Content-Length: 70000\r\n\r\n"))
	f.Add([]byte("Content-Length: 5\r\nContent-Length: 5\r\n\r\nhello"))
	f.Add([]byte("GET / HTTP/1.1\r\n\r\n"))
	f.Add([]byte("Content-Length: 5\n\nhello"))
	f.Add([]byte(strings.Repeat("A", 600)))
	f.Add([]byte("Content-Type: x\r\nContent-Length: 0\r\n\r\n"))
	f.Add([]byte("Content-Length: 5\r\n\r\nhel"))
	f.Add([]byte{})

	const limit = dapwire.MaxPreAuthBody
	f.Fuzz(func(t *testing.T, data []byte) {
		src := &countingReader{r: bytes.NewReader(data)}
		r := dapwire.NewReader(src)
		for range 4 {
			body, err := r.ReadFrame(limit)
			if err != nil {
				if body != nil {
					t.Fatalf("a body and an error: %v", err)
				}
				return
			}
			if len(body) > limit {
				t.Fatalf("body of %d bytes above the limit", len(body))
			}
			again, err := dapwire.NewReader(bytes.NewReader(dapwire.AppendFrame(nil, body))).ReadFrame(limit)
			if err != nil || !bytes.Equal(again, body) {
				t.Fatalf("a frame does not round trip: %v", err)
			}
		}
		if src.n > len(data) {
			t.Fatalf("read %d bytes of %d", src.n, len(data))
		}
	})
}
