package launch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

// Bounds that nothing relies on: how long a process that was sent SIGKILL is waited for
// (one that is stuck in the kernel is given up), and how long its output is, after it
// has ended (it ends with the process, unless another one that it started holds the pipes).
const (
	killWait  = 5 * time.Second
	drainWait = time.Second
)

// Exit is how a process of a debuggee ended.
type Exit struct {
	// Code is the exit code of the process, or, if a signal ended it, 128 plus the number
	// of the signal, which is what a shell reports.
	Code int

	// Signal is the signal that ended the process, or 0.
	Signal syscall.Signal

	// Killed says that the launcher ended the process: it was alive when the launcher was
	// closed or restarted.
	Killed bool
}

func (e Exit) String() string {
	if e.Signal != 0 {
		return fmt.Sprintf("terminated by signal %d (%v)", int(e.Signal), e.Signal)
	}
	return fmt.Sprintf("exit status %d", e.Code)
}

// exitOf describes how a process that has been waited for ended.
func exitOf(ps *os.ProcessState) Exit {
	if ps == nil {
		return Exit{Code: -1}
	}
	ws, ok := ps.Sys().(syscall.WaitStatus)
	if ok && ws.Signaled() {
		return Exit{Code: 128 + int(ws.Signal()), Signal: ws.Signal()}
	}
	return Exit{Code: ps.ExitCode()}
}

// process is a debuggee that was started: its operating system process, the pipes that
// it writes to and reads from, and the goroutines that serve them. Create it with
// startProcess.
type process struct {
	pid       int
	stdin     *os.File       // Our end of the pipe to its standard input. Nil if that is a file.
	stdinFile string         // That file.
	streams   []*stream      // Its standard output and its standard error.
	readers   sync.WaitGroup // The goroutines that read them.
	done      chan struct{}  // Closed once it has ended and been waited for.

	mu     sync.Mutex // Guards killed, and exit as it is set.
	killed bool
	exit   Exit // Set before done is closed.
}

// procConfig is the input to startProcess. It is not retained.
type procConfig struct {
	Exe       string
	Args      []string
	StdinFile string

	// Out is called with what the process writes.
	Out func(stream, text string)

	// StartupLine is the line that the debuggee writes on its standard error when it has
	// begun to listen. It is for the launcher, and not the program's output: it is not
	// passed to Out.
	StartupLine string
}

// startProcess starts the debuggee, with its output read by goroutines that call cfg.Out.
// On an error nothing is left running or open.
func startProcess(cfg procConfig) (*process, error) {
	p := &process{done: make(chan struct{}), stdinFile: cfg.StdinFile}
	cmd := exec.Command(cfg.Exe, cfg.Args...)
	cmd.SysProcAttr = sysProcAttr()

	// Each end of a pipe is the debuggee's, which has it once it has started and which
	// the debugger closes then, or the debugger's own, which it closes if it fails.
	var theirs, ours []*os.File
	closeAll := func(files ...[]*os.File) {
		for _, list := range files {
			for _, f := range list {
				_ = f.Close()
			}
		}
	}

	if cfg.StdinFile != "" {
		f, err := os.Open(cfg.StdinFile)
		if err != nil {
			return nil, err
		}
		cmd.Stdin = f
		theirs = append(theirs, f)
	} else {
		r, w, err := os.Pipe()
		if err != nil {
			return nil, err
		}
		cmd.Stdin, p.stdin = r, w
		theirs = append(theirs, r)
		ours = append(ours, w)
	}
	// The ends that we read, which are standard output and standard error. The line that
	// the debuggee writes when it begins to listen is on the second.
	names, skips := [2]string{Stdout, Stderr}, [2]string{"", cfg.StartupLine}
	for i := range names {
		r, w, err := os.Pipe()
		if err != nil {
			closeAll(theirs, ours)
			return nil, err
		}
		theirs = append(theirs, w)
		ours = append(ours, r)
		s, err := newStream(names[i], r, skips[i], cfg.Out)
		if err != nil {
			closeAll(theirs, ours)
			return nil, err
		}
		p.streams = append(p.streams, s)
		if i == 0 {
			cmd.Stdout = w
		} else {
			cmd.Stderr = w
		}
	}

	started := make(chan error, 1)
	go p.run(cmd, started)
	err := <-started
	closeAll(theirs)
	if err != nil {
		closeAll(ours)
		return nil, err
	}

	for _, s := range p.streams {
		p.readers.Go(s.pump)
	}
	return p, nil
}

// run starts the process and waits for it, on a goroutine of its own. What the kernel
// calls the parent of a process, for the signal that ends it when its parent does
// (Pdeathsig), is the thread that started it, not the process of the debugger: a thread
// that ends sooner than the debugger would end the debuggee as well. The Go runtime does
// not end its threads while it runs, except one that a goroutine locked to it leaves, so
// this goroutine stays locked to its thread, and the thread lasts as long as the
// goroutine, which waits for the process.
func (p *process) run(cmd *exec.Cmd, started chan<- error) {
	runtime.LockOSThread()
	err := cmd.Start()
	if err == nil {
		p.pid = cmd.Process.Pid
	}
	started <- err
	if err != nil {
		return
	}

	_ = cmd.Wait()
	p.mu.Lock()
	p.exit = exitOf(cmd.ProcessState)
	p.exit.Killed = p.killed
	p.mu.Unlock()
	close(p.done)
}

// Done is closed once the process has ended and been waited for, and Exit is valid.
func (p *process) Done() <-chan struct{} { return p.done }

// Ended reports whether the process has ended and been waited for.
func (p *process) Ended() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}

// Exit is how the process ended. It is valid once Done is closed.
func (p *process) Exit() Exit { return p.exit }

// Kill ends the process, and the processes of its group that it started and that are
// still there. It does nothing if the process has ended.
func (p *process) Kill() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.Ended() {
		return
	}
	p.killed = true
	_ = signalGroup(p.pid, syscall.SIGKILL)
}

// Signal sends a signal to the process group.
func (p *process) Signal(sig syscall.Signal) error {
	if p.Ended() {
		return errors.New("the debuggee has ended")
	}
	return signalGroup(p.pid, sig)
}

// WriteStdin writes text to the standard input of the process, and gives up when ctx is
// done: a program that does not read its input fills the pipe in the end.
func (p *process) WriteStdin(ctx context.Context, text string) error {
	if p.stdin == nil {
		return fmt.Errorf("the standard input of the debuggee is the file %s (--stdin)", p.stdinFile)
	}
	if p.Ended() {
		return errors.New("the debuggee has ended")
	}

	// A deadline in the past ends a write that waits, and stays: it is lifted after.
	interrupted := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(interrupted)
		_ = p.stdin.SetWriteDeadline(time.Unix(1, 0))
	})
	_, err := io.WriteString(p.stdin, text)
	if !stop() {
		<-interrupted
	}
	_ = p.stdin.SetWriteDeadline(time.Time{})
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return fmt.Errorf("writing to the standard input of the debuggee: %w", err)
}

// End makes sure that the process is gone and that what it wrote has been delivered. The
// process is given wait to end by itself, which a debuggee does whose program has ended,
// and is killed if it has not.
func (p *process) End(wait time.Duration) {
	if p.stdin != nil {
		_ = p.stdin.Close() // A program that reads its input finds the end of it.
	}
	if wait > 0 {
		t := time.NewTimer(wait)
		select {
		case <-p.done:
		case <-t.C:
		}
		t.Stop()
	}
	p.Kill()
	t := time.NewTimer(killWait)
	select {
	case <-p.done:
	case <-t.C:
	}
	t.Stop()
	p.Drain()
}

// Drain waits until all that the process wrote has been delivered. The pipes end when
// the process, and the processes that it started, have ended: those that are still there
// after drainWait are not waited for, and the pipes are closed.
func (p *process) Drain() {
	finished := make(chan struct{})
	go func() {
		p.readers.Wait()
		close(finished)
	}()
	t := time.NewTimer(drainWait)
	defer t.Stop()
	select {
	case <-finished:
	case <-t.C:
		for _, s := range p.streams {
			_ = s.file.Close()
		}
		<-finished
	}
}

// Settle has what the process has written so far passed on to Config.Output before it
// returns, which the goroutines that read the output would do in a moment. It is how the
// output of a program comes before the stop or the exit that follows it, which the session
// tells by another path: a program that writes, and stops, has written it to the pipes
// before the debuggee says that it stopped. It does not wait for the process to write more,
// and does not give a process that never stops writing more than settleWait.
func (p *process) Settle(ctx context.Context) {
	deadline := time.Now().Add(settleWait)
	for _, s := range p.streams {
		s.settle(ctx, deadline)
	}
}

// chunker turns what a pipe gives into the text that is passed on. A read can end in the
// middle of a character, which would be shown as two bad ones: the start of it is kept
// until the rest comes. The stream may start with a line that is not passed on at all.
type chunker struct {
	skip []byte // The line to drop, while it is not known whether the stream starts with it.
	held []byte // What was read and is not passed on yet.
}

// newChunker returns a chunker that drops skip, which is a whole line with its newline,
// if the stream starts with it. skip may be empty.
func newChunker(skip string) *chunker {
	return &chunker{skip: []byte(skip)}
}

// Feed takes what was read, and returns the text that can be passed on.
func (c *chunker) Feed(p []byte) string {
	data := p
	if len(c.held) > 0 {
		data = append(c.held, p...)
	}
	c.held = nil
	if len(c.skip) > 0 {
		n := min(len(data), len(c.skip))
		switch {
		case !bytes.Equal(data[:n], c.skip[:n]):
			c.skip = nil // The stream does not start with that line.
		case len(data) < len(c.skip):
			c.held = bytes.Clone(data) // It may yet.
			return ""
		default:
			data = data[len(c.skip):]
			c.skip = nil
		}
	}
	keep := incompleteTail(data)
	c.held = bytes.Clone(data[len(data)-keep:])
	return string(data[:len(data)-keep])
}

// Flush returns what is held, at the end of the stream.
func (c *chunker) Flush() string {
	text := string(c.held)
	c.held = nil
	return text
}

// incompleteTail returns how many bytes at the end of b are the start of a character
// that b does not have the rest of.
func incompleteTail(b []byte) int {
	for i := 1; i < utf8.UTFMax && i <= len(b); i++ {
		tail := b[len(b)-i:]
		if utf8.RuneStart(tail[0]) {
			if utf8.FullRune(tail) {
				return 0
			}
			return i
		}
	}
	return 0
}
