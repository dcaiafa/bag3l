package launch

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"sync"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
)

// The streams that Config.Output is called with. They are the categories of the output
// events of the debugger protocol, so that a front end that shows those shows these.
const (
	Stdout = "stdout"
	Stderr = "stderr"
)

const (
	// connectPoll is how often the socket of a debuggee that has not created it yet is
	// looked for, and connectTimeout how long the debuggee has to end or to take the
	// connection: compiling takes a few milliseconds, so one that takes this long is stuck.
	connectPoll    = 10 * time.Millisecond
	connectTimeout = 30 * time.Second

	// exitGrace is how long a debuggee whose program has ended is given to end by itself
	// when the launcher is closed: it waits for its debugger to go for two seconds at most
	// (exitGrace in cmd/bag3l/debug.go).
	exitGrace = 3 * time.Second
)

// Config is the input to Start. It is not retained.
type Config struct {
	// Args are the arguments of the debuggee after the debug flags that the launcher
	// gives it: the program and its arguments, or -c=CODE and the arguments of the code.
	// Required.
	Args []string

	// Executable is the bag3l command that is started as the debuggee. It is the command
	// that is running (os.Executable) if it is empty.
	Executable string

	// StdinFile is a file to connect to the standard input of the debuggee, which is
	// opened each time that it is started. It is a pipe that Stdin writes to if the
	// path is empty.
	StdinFile string

	// StopOnEntry asks the debuggee to stop at the first statement of its program, each
	// time that it starts it (spec 13.1).
	StopOnEntry bool

	// Output receives what the debuggee writes: stream is Stdout or Stderr, and text is
	// what was read, in order within a stream, which is not necessarily whole lines. A
	// goroutine for each stream calls it, so it must be safe for concurrent use. Required.
	// All that a process wrote has been delivered when it has ended and Start, Restart or
	// Close go on, and nothing is after Close returns. The line that the debuggee writes
	// when it begins to listen is not delivered.
	Output func(stream, text string)
}

// ExitError is the error of Start, and of Restart, when the debuggee ended before the
// debugger could attach to it: it did not compile, a flag was wrong, it crashed. What it
// wrote has been delivered to Config.Output.
type ExitError struct {
	Exit Exit
}

func (e *ExitError) Error() string {
	return "the debuggee ended before the debugger could attach to it: " + e.Exit.String()
}

// Launcher is a debuggee that the debugger started, and the session that is attached to
// it. Create it with Start, and close it. See the package documentation.
type Launcher struct {
	exe         string
	args        []string // The command line of the debuggee, after the executable.
	stdinFile   string
	stopOnEntry bool
	output      func(stream, text string)
	dir         *privateDir
	sess        *client.Session

	// life is held for the whole of Restart and of Close, which exclude one another.
	life sync.Mutex

	mu     sync.Mutex // Guards the fields below.
	cur    *process   // The debuggee that is current: the last one that was started.
	closed bool
}

// Start creates the private directory, starts the debuggee in it, connects to it, and
// creates the session. The program has not started: the caller sets breakpoints and
// starts it (Session.Start). It fails with an *ExitError if the debuggee ends first, and
// with the error of ctx if that is done, leaving nothing behind. The Launcher has to be
// closed.
func Start(ctx context.Context, cfg Config) (*Launcher, error) {
	switch {
	case !supported:
		return nil, fmt.Errorf("launch: %w on %s: it needs Unix sockets and process groups", errors.ErrUnsupported, runtime.GOOS)
	case len(cfg.Args) == 0:
		return nil, errors.New("launch: there is no program to run")
	case cfg.Output == nil:
		return nil, errors.New("launch: Config.Output is required")
	}
	exe := cfg.Executable
	if exe == "" {
		var err error
		exe, err = os.Executable()
		if err != nil {
			return nil, fmt.Errorf("launch: finding the bag3l command: %w", err)
		}
	}
	dir, err := newPrivateDir()
	if err != nil {
		return nil, fmt.Errorf("launch: %w", err)
	}

	l := &Launcher{
		exe:         exe,
		args:        append([]string{"--debug-listen=unix:" + dir.Sock(), "--debug-token-file=" + dir.TokenFile()}, cfg.Args...),
		stdinFile:   cfg.StdinFile,
		stopOnEntry: cfg.StopOnEntry,
		output:      cfg.Output,
		dir:         dir,
	}
	conn, err := l.launch(ctx)
	if err != nil {
		l.removeDir()
		return nil, err
	}
	l.sess, err = client.NewSession(ctx, client.SessionConfig{Conn: conn})
	if err != nil {
		_ = conn.Close()
		l.current().End(0)
		l.removeDir()
		return nil, fmt.Errorf("launch: %w", err)
	}
	return l, nil
}

// Session returns the session that is attached to the debuggee. Restart attaches it to
// the new debuggee, so it is the same one for as long as the launcher lives.
func (l *Launcher) Session() *client.Session { return l.sess }

// Exit returns how the process of the debuggee, the last one that was started, ended,
// and false while it has not. It is how the exit code of the program is learned, after
// Close.
func (l *Launcher) Exit() (Exit, bool) {
	p := l.current()
	if !p.Ended() {
		return Exit{}, false
	}
	return p.Exit(), true
}

// Settle returns when what the debuggee has written so far has been passed on to
// Config.Output, so that a front end shows it before the stop or the exit that the session
// tells next: the output is read from pipes, apart from the events of the session, and
// it can be behind them. What the debuggee writes is in its pipes when it says that it
// has stopped, or has exited, and Settle reads what is there. It does not wait for more,
// takes at most a quarter of a second of a process that never stops writing, and ends
// when ctx does.
func (l *Launcher) Settle(ctx context.Context) {
	l.current().Settle(ctx)
}

// Close ends the session, ends the debuggee if it is still there, and removes the
// private directory. A debuggee whose program has ended is given a moment to end by
// itself, which it does once the session is closed, and its exit code is its own; any
// other is killed with its group, and Exit says so. It is safe to call more than once,
// and waits for a Restart that is under way.
func (l *Launcher) Close() error {
	l.life.Lock()
	defer l.life.Unlock()
	l.mu.Lock()
	closed := l.closed
	l.closed = true
	p := l.cur
	l.mu.Unlock()
	if closed {
		return nil
	}

	var wait time.Duration
	if l.sess.State().Kind == client.StateExited {
		wait = exitGrace
	}
	_ = l.sess.Close() // For the debuggee it is a debugger that left: a program that ended lets it end.
	p.End(wait)
	return l.removeDir()
}

// current returns the debuggee that is current.
func (l *Launcher) current() *process {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.cur
}

func (l *Launcher) removeDir() error {
	return os.RemoveAll(l.dir.Path())
}

// launch starts a debuggee, which becomes the current one, and connects to it: the
// connection is attached, and the program has not started. A debuggee that cannot be
// connected to is ended.
func (l *Launcher) launch(ctx context.Context) (*client.Conn, error) {
	_ = os.Remove(l.dir.Sock()) // The socket of a debuggee that was killed is still there.
	p, err := startProcess(procConfig{
		Exe:         l.exe,
		Args:        l.args,
		StdinFile:   l.stdinFile,
		Out:         l.output,
		StartupLine: "bag3l: debugger listening on unix:" + l.dir.Sock() + "\n",
	})
	if err != nil {
		return nil, fmt.Errorf("launch: starting the debuggee: %w", err)
	}
	l.mu.Lock()
	l.cur = p
	l.mu.Unlock()

	conn, err := l.connect(ctx, p)
	if err != nil {
		p.End(0)
		return nil, err
	}
	return conn, nil
}

// connect connects to the debuggee, trying until the socket exists and takes the
// connection, which the debuggee does when it has compiled its program, or until the
// debuggee ends (an *ExitError, after what it wrote has been delivered).
func (l *Launcher) connect(ctx context.Context, p *process) (*client.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	cfg := client.Config{Addr: "unix:" + l.dir.Sock(), Token: l.dir.Token(), StopOnEntry: l.stopOnEntry}

	var last error // Why the last attempt to connect failed.
	for {
		if p.Ended() {
			p.Drain()
			return nil, &ExitError{Exit: p.Exit()}
		}
		_, err := os.Lstat(l.dir.Sock())
		if err == nil {
			var conn *client.Conn
			conn, err = client.Connect(ctx, cfg)
			if err == nil {
				return conn, nil
			}
			var version *client.VersionError
			if errors.Is(err, client.ErrAuthFailed) || errors.As(err, &version) {
				return nil, err
			}
			last = err
		}

		t := time.NewTimer(connectPoll)
		select {
		case <-ctx.Done():
			t.Stop()
			if last != nil {
				return nil, fmt.Errorf("launch: connecting to the debuggee: %w (%v)", ctx.Err(), last)
			}
			return nil, fmt.Errorf("launch: connecting to the debuggee: %w", ctx.Err())
		case <-p.Done():
			t.Stop()
		case <-t.C:
		}
	}
}
