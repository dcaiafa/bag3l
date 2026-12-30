package dapserver

import (
	"io"
	"sync"
	"sync/atomic"
	"unicode/utf8"

	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
	"github.com/google/go-dap"
)

// OutputForwarder is the forwarding of the program's output (spec 13.1,
// forwardOutput): what the program writes through the VM's stdout and stderr
// writers is sent to the client as output events, in the categories stdout and
// stderr, as well as written to where it went before.
//
// It has to be put around the writers before the VM runs (the VM reads them while
// it runs, and nothing guards the places that hold them), so it is a piece of its
// own and not a request handler. The command line makes one with NewOutputForwarder
// and puts it around the writers once, at startup:
//
//	fwd := dapserver.NewOutputForwarder(srv)
//	libio.SetStdout(m, fwd.WrapStdout(libio.Stdout(m)))
//	libio.SetStderr(m, fwd.WrapStderr(libio.Stderr(m)))
//
// The writers it wraps write to their real destination first, always, and whatever
// else happens: forwarding is the copy, and never gets in the way of the original.
// What is forwarded is what the real writer took: the bytes it wrote.
//
// It forwards only while a client that asked for it is attached (the forwardOutput
// attach argument). Before one attaches, after it has gone, and for a client that did
// not ask, nothing is sent and nothing is kept: output written while no client
// listens is not given to the next one. A client that is attached but has not
// finished configuring is sent the output after it has, in order, like every event.
//
// What it forwards is what goes through the writers, which is what the program's
// own functions write: print, out, log, probe, err, print_table, and what is piped
// to them, and, from the command line, the errors that end a coroutine. What it
// cannot see is what does not go through them: a subprocess that was given the
// file descriptor itself (a process whose stderr is err() writes to the descriptor
// directly, so as it did without the debugger), what the debugger writes to the
// process's stderr, and the compiler's errors, which are written before the program
// runs.
//
// Each Write is one event, so the output of a program that prints a great deal
// without a pause can outrun a client that does not read: the events a client lets
// pile up are bounded (a connection with 65536 of them is closed, as for any event),
// and the program is never held up by it.
type OutputForwarder struct {
	// sess is the session that output is forwarded to, or nil.
	sess atomic.Pointer[Session]

	// mu keeps the output of each stream in order, and guards the streams.
	mu     sync.Mutex
	stdout outputStream
	stderr outputStream
}

// outputStream is one of the two streams of the program.
type outputStream struct {
	category string

	// to is the session the carry belongs to, and carry the first bytes of a
	// character that the last write ended in the middle of: they are sent with the
	// rest of it, so that a character that a writer wrote in two pieces is not
	// replaced by two replacement characters. A new session starts without any.
	to    *Session
	carry []byte
}

// NewOutputForwarder returns a forwarder that follows the clients of srv: it
// registers hooks on srv, which must be done before a client attaches. It forwards
// nothing until its writers are used.
func NewOutputForwarder(srv *Server) *OutputForwarder {
	f := &OutputForwarder{
		stdout: outputStream{category: "stdout"},
		stderr: outputStream{category: "stderr"},
	}
	srv.OnAttach(func(s *Session) {
		if s.Options().ForwardOutput {
			f.sess.Store(s)
		} else {
			f.sess.Store(nil)
		}
	})
	gone := func(s *Session) { f.sess.CompareAndSwap(s, nil) }
	srv.OnDetach(gone)
	srv.OnConnectionLost(gone)
	return f
}

// WrapStdout returns the writer to use in place of dest as the stdout of the VM.
// The result is a plain writer (it is not a vm.Writer), so the VM wraps it as it does
// any other, and the writer value that the program sees keeps what that gives it.
func (f *OutputForwarder) WrapStdout(dest io.Writer) io.Writer {
	return &teeWriter{f: f, dest: dest, stream: &f.stdout}
}

// WrapStderr returns the writer to use in place of dest as the stderr of the VM. It
// is the same Value as dest, with what it is for the functions that look at it: if
// dest hands a process its file descriptor (it is a core.NativeWriter, as the one
// of the standard error is), so does the result, and what such a process writes is
// not forwarded.
func (f *OutputForwarder) WrapStderr(dest vm.Writer) vm.Writer {
	return &stderrWriter{
		Writer: dest,
		tee:    &teeWriter{f: f, dest: dest, stream: &f.stderr},
	}
}

// teeWriter writes to the real destination, and forwards what was written.
type teeWriter struct {
	f      *OutputForwarder
	dest   io.Writer
	stream *outputStream
}

func (w *teeWriter) Write(p []byte) (int, error) {
	n, err := w.dest.Write(p)
	if n > 0 {
		w.f.forward(w.stream, p[:n])
	}
	return n, err
}

// stderrWriter is a teeWriter that is the Value that the destination is.
type stderrWriter struct {
	vm.Writer // The destination: String, Type and Traits are its.
	tee       *teeWriter
}

func (w *stderrWriter) Write(p []byte) (int, error) { return w.tee.Write(p) }

// Call writes through w and not through the destination, whose own Call would not
// forward what it writes.
func (w *stderrWriter) Call(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	return core.CallWriter(m, w, args)
}

// GetNativeWriter is the method of core.NativeWriter: the file that a process that
// is given the writer writes to, which is the destination's if it has one.
func (w *stderrWriter) GetNativeWriter() io.Writer {
	native, ok := w.Writer.(interface{ GetNativeWriter() io.Writer })
	if ok {
		return native.GetNativeWriter()
	}
	return w
}

// forward sends p, which was written to a stream, to the client that listens, if
// there is one.
func (f *OutputForwarder) forward(s *outputStream, p []byte) {
	sess := f.sess.Load()
	if sess == nil {
		return
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	if s.to != sess {
		s.to, s.carry = sess, nil
	}
	data := p
	if len(s.carry) > 0 {
		data = append(append([]byte(nil), s.carry...), p...)
	}
	text, rest := splitIncompleteRune(data)
	s.carry = append([]byte(nil), rest...)
	if len(text) == 0 {
		return
	}
	sess.SendEvent(&dap.OutputEvent{
		Event: dapwire.EventHeader("output"),
		Body:  dap.OutputEventBody{Category: s.category, Output: string(text)},
	})
}

// splitIncompleteRune cuts the end of b off if it is the beginning of a character
// that the rest of its bytes are missing from. Bytes that are not UTF-8 at all are
// not held back: they are the program's.
func splitIncompleteRune(b []byte) (text, rest []byte) {
	for back := 1; back < utf8.UTFMax && back <= len(b); back++ {
		start := len(b) - back
		if !utf8.RuneStart(b[start]) {
			continue // A continuation byte: the character begins earlier.
		}
		if !utf8.FullRune(b[start:]) {
			return b[:start], b[start:]
		}
		break
	}
	return b, nil
}
