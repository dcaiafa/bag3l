package io

import (
	"bufio"
	"bytes"
	"io"
	"strings"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
)

// from_crlf(s Str) Str
func from_crlf0(m *vm.VM, s string) (string, error) {
	converter := newFromCRLFReader(strings.NewReader(s))
	converted, err := io.ReadAll(converter)
	if err != nil {
		return "", err
	}
	return string(converted), nil
}

// from_crlf(r Reader) Reader
func from_crlf1(m *vm.VM, r vm.Reader) (vm.Reader, error) {
	return newFromCRLFReader(r), nil
}

// from_crlf(w Writer) Writer
func from_crlf2(m *vm.VM, w vm.Writer) (vm.Writer, error) {
	// The wrapper tries this overload first, so a value that is also a reader
	// comes here.
	r, ok := w.(vm.Reader)
	if ok {
		return newReadWriter(r, w), nil
	}
	return newFromCRLFWriter(w), nil
}

// to_crlf(s Str, convert Bool) Str
func to_crlf0(m *vm.VM, s string, convert bool) (string, error) {
	if !convert {
		return s, nil
	}
	converter := newToCRLFReader(strings.NewReader(s))
	converted, err := io.ReadAll(converter)
	if err != nil {
		return "", err
	}
	return string(converted), nil
}

// to_crlf(r Reader, convert Bool) Reader
func to_crlf1(m *vm.VM, r vm.Reader, convert bool) (vm.Reader, error) {
	if !convert {
		return r, nil
	}
	return newToCRLFReader(r), nil
}

// fromCRLFReader strips carriage returns from what is read.
type fromCRLFReader struct {
	c   io.Closer // nil when what is read cannot be closed
	buf *bufio.Reader
}

func newFromCRLFReader(r io.Reader) *fromCRLFReader {
	c := &fromCRLFReader{}
	c.c, _ = r.(io.Closer)
	var ok bool
	c.buf, ok = r.(*bufio.Reader)
	if !ok {
		c.buf = bufio.NewReader(r)
	}
	return c
}

func (c *fromCRLFReader) String() string { return "<from_crlf>" }
func (c *fromCRLFReader) Type() *vm.Type { return vm.ReaderType }

func (c *fromCRLFReader) Read(buf []byte) (int, error) {
	n := 0
	for n < len(buf) {
		b, err := c.buf.ReadByte()
		if err != nil {
			return n, err
		}
		if b != '\r' {
			buf[n] = b
			n++
		}
	}
	return n, nil
}

func (c *fromCRLFReader) Close() error {
	if c.c != nil {
		return c.c.Close()
	}
	return nil
}

// fromCRLFWriter strips carriage returns from what is written.
type fromCRLFWriter struct {
	c io.Closer // nil when what is written cannot be closed
	w io.Writer
}

func newFromCRLFWriter(w io.Writer) *fromCRLFWriter {
	c := &fromCRLFWriter{w: w}
	c.c, _ = w.(io.Closer)
	return c
}

func (c *fromCRLFWriter) String() string { return "<from_crlf>" }
func (c *fromCRLFWriter) Type() *vm.Type { return vm.WriterType }

func (c *fromCRLFWriter) Write(buf []byte) (int, error) {
	n := 0
	for len(buf) > 0 {
		if buf[0] == '\r' {
			buf = buf[1:]
			n++
		}
		i := bytes.IndexByte(buf, '\r')
		if i == -1 {
			i = len(buf)
		}
		if i > 0 {
			pn, err := c.w.Write(buf[:i])
			n += pn
			if err != nil {
				return n, err
			}
			buf = buf[i:]
		}
	}
	return n, nil
}

func (c *fromCRLFWriter) Call(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	if len(args) != 1 {
		return nil, core.ErrWriterCallUsage
	}
	reader, err := vm.MakeReader(m, args[0])
	if err != nil {
		return nil, core.ErrWriterCallUsage
	}
	n, err := io.Copy(c, reader)
	if err != nil {
		return nil, err
	}
	return []vm.Value{vm.NewInt(n)}, nil
}

func (c *fromCRLFWriter) Close() error {
	if c.c != nil {
		return c.c.Close()
	}
	return nil
}

// ReadWriter is a reader and a writer that strips carriage returns from what is
// read from a value, and from what is written to it.
type ReadWriter struct {
	*fromCRLFReader
	*fromCRLFWriter
}

func newReadWriter(r io.Reader, w io.Writer) *ReadWriter {
	return &ReadWriter{
		fromCRLFReader: newFromCRLFReader(r),
		fromCRLFWriter: newFromCRLFWriter(w),
	}
}

func (c *ReadWriter) String() string { return c.fromCRLFReader.String() }
func (c *ReadWriter) Type() *vm.Type { return ReadWriterType }

// Close closes the value that is read and written, which is one, once.
func (c *ReadWriter) Close() error {
	return c.fromCRLFReader.Close()
}

func init() {
	ReadWriterType.SetTraits(vm.Traits{
		Call:     readWriterCall,
		Reader:   readWriterReader,
		IsReader: true,
		Writer:   readWriterWriter,
		Close:    readWriterClose,
	})
}

func readWriterCall(
	m *vm.VM,
	v vm.Value,
	args []vm.Value,
	_ int,
) ([]vm.Value, error) {
	return vm.CallWriter(m, v.(*ReadWriter), args)
}

func readWriterReader(_ *vm.VM, v vm.Value) (vm.Reader, error) {
	return v.(*ReadWriter), nil
}

func readWriterWriter(_ *vm.VM, v vm.Value) (vm.Writer, error) {
	return v.(*ReadWriter), nil
}

func readWriterClose(_ *vm.VM, v vm.Value) error {
	return vm.CloseReader(v.(*ReadWriter))
}

// toCRLFReader converts LF to CRLF during reads.
type toCRLFReader struct {
	r   io.Reader
	buf *bufio.Reader
	cr  bool
}

func newToCRLFReader(r io.Reader) *toCRLFReader {
	c := &toCRLFReader{
		r: r,
	}
	var ok bool
	c.buf, ok = r.(*bufio.Reader)
	if !ok {
		c.buf = bufio.NewReader(r)
	}
	return c
}

func (c *toCRLFReader) String() string { return "<to_crlf_reader>" }
func (c *toCRLFReader) Type() *vm.Type { return vm.ReaderType }

func (c *toCRLFReader) Read(buf []byte) (int, error) {
	n := 0
	for n < len(buf) {
		b, err := c.readByte()
		if err != nil {
			return n, err
		}
		buf[n] = b
		n++
	}
	return n, nil
}

func (c *toCRLFReader) Close() error {
	if closer, ok := c.r.(io.Closer); ok {
		return closer.Close()
	}
	return nil
}

func (c *toCRLFReader) readByte() (byte, error) {
	b, err := c.buf.ReadByte()
	if err != nil {
		return 0, err
	}
	if b == '\n' && !c.cr {
		c.cr = true
		c.buf.UnreadByte()
		return '\r', nil
	}
	c.cr = (b == '\r')
	return b, nil
}
