package launch

import (
	"context"
	"errors"
	"os"
	"sync"
	"syscall"
	"time"
)

// settleWait is the most that Settle takes: a process that goes on writing as fast as it is
// read from is not waited for, which is a program, or one that it started, that does so.
const settleWait = 250 * time.Millisecond

// errWouldBlock is what readNonblock returns for a pipe that has nothing to read now.
var errWouldBlock = errors.New("the pipe is empty")

// stream is a pipe that the debuggee writes its output to, which the debugger reads and
// passes on, in order, to Config.Output. Create it with newStream.
//
// Two goroutines read it. One is pump, which waits for the pipe to have something. The other
// is whoever calls Settle, which reads what the pipe has already, so that it is passed on
// before what the caller does next. Both read and pass on with mu held, which makes
// what is passed on come in order, and makes Settle exact: when it takes the lock, what
// the pump has read has been passed on, and what it has not read is in the pipe.
type stream struct {
	name string
	file *os.File
	raw  syscall.RawConn
	out  func(stream, text string)

	mu    sync.Mutex // Guards what follows, and is held while out is called.
	chunk *chunker
	buf   []byte
	ended bool // The pipe is at its end, and everything it had has been passed on.
}

// newStream returns the stream for the read end of a pipe that the process writes to. skip
// is the line, if any, that the process writes first and that is not passed on (a chunker).
func newStream(name string, file *os.File, skip string, out func(stream, text string)) (*stream, error) {
	raw, err := file.SyscallConn()
	if err != nil {
		return nil, err
	}
	return &stream{name: name, file: file, raw: raw, out: out, chunk: newChunker(skip), buf: make([]byte, 32<<10)}, nil
}

// take reads what the pipe has now, without waiting, and passes it on: read says that it
// found something, and ended that the pipe is at its end, which is not an error.
func (s *stream) take(fd uintptr) (read, ended bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended {
		return false, true
	}
	n, err := readNonblock(fd, s.buf)
	switch {
	case errors.Is(err, errWouldBlock):
		return false, false
	case err != nil || n == 0:
		s.endLocked()
		return false, true
	}
	s.pass(s.chunk.Feed(s.buf[:n]))
	return true, false
}

// pass passes text on, if there is any.
func (s *stream) pass(text string) {
	if text != "" {
		s.out(s.name, text)
	}
}

// endLocked ends the stream, passing on the start of a character that the pipe did not
// end. s.mu must be held.
func (s *stream) endLocked() {
	if !s.ended {
		s.ended = true
		s.pass(s.chunk.Flush())
	}
}

// pump reads the pipe to its end, and passes on what it reads, in order, and closes it.
func (s *stream) pump() {
	defer s.file.Close()
	for {
		var ended bool
		err := s.raw.Read(func(fd uintptr) bool {
			var read bool
			read, ended = s.take(fd)
			return read || ended // Otherwise it waits for the pipe to have something.
		})
		if err != nil {
			s.mu.Lock() // The pipe was closed (Drain) before its end.
			s.endLocked()
			s.mu.Unlock()
			return
		}
		if ended {
			return
		}
	}
}

// settle passes on what the pipe has, which is a read away: the pump takes it a moment
// later, and settle does not leave before it is passed on. It gives up at deadline, and
// when ctx is done.
func (s *stream) settle(ctx context.Context, deadline time.Time) {
	_ = s.raw.Control(func(fd uintptr) {
		for ctx.Err() == nil && time.Now().Before(deadline) {
			read, ended := s.take(fd)
			if !read || ended {
				return
			}
		}
	})
}
