// Package dbgtest is the test harness of the debugger engine: it runs a Bag3l
// program under an engine, and gives a test what it needs to drive and observe
// it. It is meant for the tests of internal/debugger and of the packages built on
// it, and imports testing.
//
// A Session compiles the program, creates the VM and the engine, and, unless
// asked not to, starts VM.Run on a goroutine of its own. The engine's events are
// collected, in order, and the test reads them with NextEvent and Expect, which
// fail the test, with the events seen so far, if the event does not come within
// the timeout or is not the one expected. Output has what the program printed.
//
// Every session closes itself when the test ends (Close, registered with
// t.Cleanup): it terminates a program that is still running, waits for Run to
// return and for the engine to shut down, and fails the test if a goroutine of
// the engine, the VM or the harness is still alive, which it finds by comparing
// the goroutines to those that existed when the session was created.
//
// The timeouts are safety nets: they turn a hang into a failure that says what
// the harness was waiting for. No test should depend on real time passing. A test
// that needs a program to sleep, or to wait for a timer, runs in a
// testing/synctest bubble, where the time is fake: the session works there, as
// long as it is created inside the bubble. A timeout inside a bubble is fake time
// too, so it expires as soon as every goroutine is blocked and nothing can
// happen: it must be longer than the longest sleep the test waits for.
//
// Programs get a package "dbg" (import "dbg") with natives for tests: dbg.tick(),
// which counts, dbg.block(), which blocks the coroutine until the session
// unblocks it, and dbg.nap(), which blocks it for an instant: the coroutine is
// blocked in the scheduler's sense, and is ready again at once. WithNative adds
// more. The tick and block natives are what a test
// uses to know what the program is doing without time: WaitTicks returns when the
// program has called tick that many times, and WaitBlocked when that many
// coroutines are blocked inside block, which is a blocked coroutine in the
// scheduler's sense (it is registered as blocked before the session is told).
package dbgtest

import (
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dcaiafa/bag3l/internal/compiler"
	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/export"
	"github.com/dcaiafa/bag3l/internal/fs"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib"
	libio "github.com/dcaiafa/bag3l/lib/io"
)

// MainFile is the path of the program in a session built from one source, and the
// file that NewFiles compiles as the program.
const MainFile = "main.b3"

// DefaultTimeout is how long the harness waits for anything, unless WithTimeout
// says otherwise.
const DefaultTimeout = 30 * time.Second

// NativeFunc is the signature of a native function for a program, as the
// compiler's builtin packages take it.
type NativeFunc = func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error)

// Option configures a session.
type Option func(*config)

type config struct {
	waitForStart  bool
	retainSources bool
	noRun         bool
	natives       []export.Export
	handler       func(debugger.Event)
	timeout       time.Duration
}

// WaitForStart makes the engine park the program before its first instruction
// until Start (Config.WaitForStart).
func WaitForStart() Option {
	return func(c *config) { c.waitForStart = true }
}

// RetainSources makes the compiler keep the text of the sources in the debug
// table of the packages.
func RetainSources() Option {
	return func(c *config) { c.retainSources = true }
}

// NoRun creates the session without starting VM.Run: the engine is Created. The
// test starts it with Session.Run.
func NoRun() Option {
	return func(c *config) { c.noRun = true }
}

// WithNative adds a native function to the package "dbg" of the program. It has
// an effect only where the program is compiled: New and NewFiles, not NewProgram.
func WithNative(name string, fn NativeFunc) Option {
	return func(c *config) {
		c.natives = append(c.natives, export.Export{N: name, T: export.Func, F: fn})
	}
}

// WithEventHandler adds a consumer of the events. It is called after the session
// has recorded the event, on the engine's event goroutine, with no lock held, so
// it may call the engine's methods.
func WithEventHandler(h func(debugger.Event)) Option {
	return func(c *config) { c.handler = h }
}

// WithTimeout sets how long the session waits for anything: an event, the end of
// the program, a tick. DefaultTimeout otherwise.
func WithTimeout(d time.Duration) Option {
	return func(c *config) { c.timeout = d }
}

// Session is a program running under an engine. Create one with New, NewFiles or
// NewProgram. Its methods are for the test's goroutine, unless they say
// otherwise; the ones that observe (Output, Events, Ticks, Blocked, Engine, VM)
// can be called from any.
type Session struct {
	t       testing.TB
	prog    *vm.Program
	vm      *vm.VM
	engine  *debugger.Engine
	timeout time.Duration
	handler func(debugger.Event)

	out syncBuffer

	evMu   sync.Mutex
	seen   []debugger.Event
	cursor int
	evWake chan struct{}

	runOnce sync.Once
	ran     atomic.Bool
	runDone chan struct{}
	runErr  error

	nat natives

	baseline  map[uint64]string
	closeOnce sync.Once
}

// sessionKey is the key of the session in the VM's user data, which is how the
// natives find it.
type sessionKey struct{}

// Compile compiles the program in files, which maps paths to sources, with the
// builtin packages and the package "dbg". MainFile is the program. It fails the
// test if the program does not compile.
func Compile(t testing.TB, files map[string]string, opts ...Option) *vm.Program {
	t.Helper()
	cfg := newConfig(opts)

	c := compiler.New()
	lib.RegisterAll(c)
	c.RegisterBuiltins("dbg", dbgExports(cfg.natives))

	memFS := fs.NewMem()
	for path, src := range files {
		memFS.Put(path, []byte(src))
	}
	c.SetFS(memFS)
	c.SetRetainSources(cfg.retainSources)

	prog, err := c.Compile(MainFile)
	if err != nil {
		t.Fatalf("the program does not compile: %v", err)
	}
	return prog
}

func newConfig(opts []Option) *config {
	cfg := &config{timeout: DefaultTimeout}
	for _, opt := range opts {
		opt(cfg)
	}
	return cfg
}

// New compiles src, the program, and creates the session for it.
func New(t testing.TB, src string, opts ...Option) *Session {
	t.Helper()
	return NewFiles(t, map[string]string{MainFile: src}, opts...)
}

// NewFiles compiles the program in files, which maps paths to sources, with
// MainFile as the program, and creates the session for it.
func NewFiles(t testing.TB, files map[string]string, opts ...Option) *Session {
	t.Helper()
	prog := Compile(t, files, opts...)
	return NewProgram(t, prog, opts...)
}

// NewProgram creates the session for a program that Compile compiled, which
// several sessions, one at a time, can share: it saves compiling it again in a
// test that runs the program many times. It creates the VM and the engine, and,
// unless NoRun is given, starts the program.
func NewProgram(t testing.TB, prog *vm.Program, opts ...Option) *Session {
	t.Helper()
	cfg := newConfig(opts)

	s := &Session{
		t:        t,
		prog:     prog,
		timeout:  cfg.timeout,
		handler:  cfg.handler,
		evWake:   make(chan struct{}, 1),
		runDone:  make(chan struct{}),
		baseline: goroutines(),
	}
	s.nat.init()

	s.vm = vm.NewVM(prog)
	libio.SetStdout(s.vm, &s.out)
	s.vm.SetUserData(sessionKey{}, s)

	engine, err := debugger.New(debugger.Config{
		VM:           s.vm,
		Program:      prog,
		WaitForStart: cfg.waitForStart,
		OnEvent:      s.onEvent,
		Logf: func(format string, args ...any) {
			t.Errorf("engine: "+format, args...)
		},
	})
	if err != nil {
		t.Fatalf("debugger.New: %v", err)
	}
	s.engine = engine

	t.Cleanup(s.Close)
	if !cfg.noRun {
		s.Run()
	}
	return s
}

// Engine returns the engine.
func (s *Session) Engine() *debugger.Engine { return s.engine }

// VM returns the VM. Its inspection API is valid where the engine says the world
// is stopped: in the function of AtSafepoint or WhileStopped.
func (s *Session) VM() *vm.VM { return s.vm }

// Program returns the program.
func (s *Session) Program() *vm.Program { return s.prog }

// Run starts VM.Run on a goroutine of its own. It does it once; the session does
// it itself unless it was created with NoRun.
func (s *Session) Run() {
	s.runOnce.Do(func() {
		s.ran.Store(true)
		go func() {
			defer close(s.runDone)
			s.runErr = s.vm.Run(nil)
		}()
	})
}

// RunDone returns a channel that is closed when VM.Run has returned.
func (s *Session) RunDone() <-chan struct{} { return s.runDone }

// WaitRun waits for VM.Run to return, and returns the error it returned. Unlike
// WaitExit it does not wait for the engine to deliver its last event, so it is what
// a test of a consumer that does not keep up waits on. It fails the test if that
// takes longer than the timeout.
func (s *Session) WaitRun() error {
	s.t.Helper()
	s.waitFor(s.runDone, "VM.Run to return")
	return s.runErr
}

// WaitExit waits for VM.Run to return and the engine to shut down, and returns
// the error Run returned. It fails the test if that takes longer than the
// timeout.
func (s *Session) WaitExit() error {
	s.t.Helper()
	s.waitFor(s.runDone, "VM.Run to return")
	s.waitFor(s.engine.Done(), "the engine to shut down")
	return s.runErr
}

// Output returns what the program has written to its standard output.
func (s *Session) Output() string { return s.out.String() }

// onEvent is the engine's handler: it records the event for NextEvent and runs
// the test's own handler.
func (s *Session) onEvent(ev debugger.Event) {
	s.evMu.Lock()
	s.seen = append(s.seen, ev)
	s.evMu.Unlock()
	select {
	case s.evWake <- struct{}{}:
	default:
	}
	if s.handler != nil {
		s.handler(ev)
	}
}

// Events returns every event delivered so far, including those that NextEvent
// has returned, in order.
func (s *Session) Events() []debugger.Event {
	s.evMu.Lock()
	defer s.evMu.Unlock()
	return append([]debugger.Event(nil), s.seen...)
}

// Pending returns the events that have been delivered and not yet returned by
// NextEvent.
func (s *Session) Pending() []debugger.Event {
	s.evMu.Lock()
	defer s.evMu.Unlock()
	return append([]debugger.Event(nil), s.seen[s.cursor:]...)
}

// NextEvent returns the next event that the test has not seen, waiting for it for
// timeout, or for the session's timeout if timeout is zero. It fails the test,
// with the events seen so far, if none comes.
func (s *Session) NextEvent(timeout time.Duration) debugger.Event {
	s.t.Helper()
	if timeout <= 0 {
		timeout = s.timeout
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	for {
		s.evMu.Lock()
		if s.cursor < len(s.seen) {
			ev := s.seen[s.cursor]
			s.cursor++
			s.evMu.Unlock()
			return ev
		}
		s.evMu.Unlock()

		select {
		case <-s.evWake:
		case <-timer.C:
			s.t.Fatalf("no event within %v; events seen so far:\n%s", timeout, s.describeEvents())
		}
	}
}

// Expect returns the next event, which must be a T: it fails the test, with the
// events seen so far, if no event comes or the next one is of another type.
func Expect[T debugger.Event](s *Session) T {
	s.t.Helper()
	ev := s.NextEvent(0)
	got, ok := ev.(T)
	if !ok {
		var want T
		s.t.Fatalf("expected an event of type %T, got %v; events seen so far:\n%s",
			want, ev, s.describeEvents())
	}
	return got
}

// ExpectExit expects the events that end every run, in order: Exited, with the
// error Run returned, and Terminated. It returns the error.
func (s *Session) ExpectExit() error {
	s.t.Helper()
	exited := Expect[debugger.Exited](s)
	Expect[debugger.Terminated](s)
	return exited.Err
}

// describeEvents lists the events seen so far, one per line, marking the ones the
// test has consumed.
func (s *Session) describeEvents() string {
	s.evMu.Lock()
	defer s.evMu.Unlock()
	if len(s.seen) == 0 {
		return "  (none)"
	}
	var b strings.Builder
	for i, ev := range s.seen {
		mark := " "
		if i < s.cursor {
			mark = "*"
		}
		fmt.Fprintf(&b, "  %s %d: %v\n", mark, i, ev)
	}
	return strings.TrimRight(b.String(), "\n")
}

// waitFor waits for a channel to close, and fails the test if it does not within
// the timeout.
func (s *Session) waitFor(ch <-chan struct{}, what string) {
	s.t.Helper()
	timer := time.NewTimer(s.timeout)
	defer timer.Stop()
	select {
	case <-ch:
	case <-timer.C:
		s.t.Fatalf("timed out after %v waiting for %s; events seen so far:\n%s",
			s.timeout, what, s.describeEvents())
	}
}

// Close ends the session, and checks that it left nothing behind. The session
// does it itself when the test ends, and it is safe to call it earlier, and more
// than once. It terminates the program if it is still running (Terminate), waits
// for VM.Run to return and for the engine to shut down, and reports an error if a
// goroutine of the engine, the VM or the harness that was not there when the
// session was created is still alive.
func (s *Session) Close() {
	s.t.Helper()
	s.closeOnce.Do(func() {
		if s.ran.Load() {
			err := s.engine.Terminate()
			if err != nil {
				s.t.Errorf("Terminate: %v", err)
			}
			if !s.closeWait(s.runDone, "VM.Run to return") {
				return
			}
			if !s.closeWait(s.engine.Done(), "the engine to shut down") {
				return
			}
		}
		s.checkLeaks()
	})
}

// closeWait is waitFor for Close, which runs in a cleanup function: it reports the
// failure and returns false, and does not end the function.
func (s *Session) closeWait(ch <-chan struct{}, what string) bool {
	s.t.Helper()
	timer := time.NewTimer(s.timeout)
	defer timer.Stop()
	select {
	case <-ch:
		return true
	case <-timer.C:
		s.t.Errorf("timed out after %v waiting for %s on close; events seen so far:\n%s",
			s.timeout, what, s.describeEvents())
		return false
	}
}

// syncBuffer is a strings.Builder that can be written and read from different
// goroutines: the program writes from the VM's goroutines, and the test reads.
type syncBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

// dbgExports are the natives of the package "dbg": tick and block, and the
// test's own.
func dbgExports(extra []export.Export) export.Exports {
	exports := export.Exports{
		{N: "tick", T: export.Func, F: nativeTick},
		{N: "block", T: export.Func, F: nativeBlock},
		{N: "nap", T: export.Func, F: nativeNap},
	}
	return append(exports, extra...)
}

func sessionOf(m *vm.VM) *Session {
	s, ok := m.GetUserData(sessionKey{}).(*Session)
	if !ok {
		panic("dbgtest: the VM does not belong to a session")
	}
	return s
}

// Where is a place in the program: where a coroutine stands, as the position
// table says.
type Where struct {
	// Func is the name of the function.
	Func string

	// File and Line are the source position of the instruction, and Stmt says that
	// the instruction is the first of a statement.
	File string
	Line int
	Stmt bool

	// IP is the instruction.
	IP int
}

// WhereIs describes the instruction at ip of fn.
func WhereIs(fn *vm.Fn, ip int) Where {
	w := Where{IP: ip}
	if fn == nil {
		return w
	}
	w.Func = fn.DebugInfo().Name

	// The entry that covers ip is the last that starts at or before it.
	var covering *vm.LocationInfo
	locs := fn.Locations()
	for i := range locs {
		if locs[i].IP <= ip {
			covering = &locs[i]
		}
	}
	if covering != nil {
		w.File = covering.File
		w.Line = covering.Line
		w.Stmt = covering.Stmt && covering.IP == ip
	}
	return w
}

// FnNamed returns the function of the program's main package with the given
// name, and fails the test if there is none or more than one.
func (s *Session) FnNamed(name string) *vm.Fn {
	s.t.Helper()
	var found *vm.Fn
	for _, lit := range s.prog.MainPackage().Fns() {
		if lit.Fn.DebugInfo().Name != name {
			continue
		}
		if found != nil {
			s.t.Fatalf("the main package has more than one function named %q", name)
		}
		found = lit.Fn
	}
	if found == nil {
		s.t.Fatalf("the main package has no function named %q", name)
	}
	return found
}

// LocalSlot returns the slot of the local variable of fn with the given name, as
// the debug table has it, and fails the test if there is none.
func (s *Session) LocalSlot(fn *vm.Fn, name string) int {
	s.t.Helper()
	for _, local := range fn.DebugInfo().Locals {
		if local.Name == name {
			return local.Slot
		}
	}
	s.t.Fatalf("the function has no local named %q", name)
	return 0
}
