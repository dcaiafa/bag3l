// Package debugger is the engine of the Bag3l debugger (docs/debugger.md section
// 3): the component that owns stopping and resuming the program. It implements
// vm.Debugger, so the VM calls it at the points the VM has hooks for, and it
// offers the rest of the debugger (the DAP server, tests) a small API of Go
// calls and an event stream. It has no network, DAP or TUI types.
//
// This comment documents the engine as a whole: its states, the stop protocol,
// the rules of every method, the locks. Breakpoints (breakpoints.go), data
// breakpoints (data_bp.go), stepping (step.go), the data view (frames.go, scopes.go,
// variables.go) and evaluation (eval.go) are built on it. The tests drive it through
// internal/debugger/dbgtest.
//
// # Using it
//
// New creates the engine for a VM that has not run yet and attaches it
// (VM.SetDebugger). The embedder then calls VM.Run itself, on a goroutine of its
// own; the engine never calls it.
//
//	e, err := debugger.New(debugger.Config{VM: m, Program: prog, WaitForStart: true, OnEvent: f})
//	go m.Run(nil)
//	// ... the program is parked before its first instruction: configure it ...
//	e.Start(debugger.StartOptions{StopOnEntry: true})
//
// The engine's methods can be called from any goroutine, at any time (before Run,
// while the program runs, after it has exited) and concurrently. They must not be
// called from inside a VM hook, where only the engine's own code runs. The event
// handler may call them, see "Events". A function given to AtSafepoint or
// WhileStopped runs in a stop, and must not call the methods that wait for one:
// they return ErrReentrant.
//
// # States
//
// State reports one of six states. The state machine is explicit: every change
// goes through setStateLocked, which panics on a transition that is not in this
// table, and from any state Run returning (OnExit) makes it Exited.
//
//	from      to        when
//	Created   Waiting   the first coroutine starts, with WaitForStart and no Start yet
//	Created   Running   the first coroutine starts, with no gate
//	Waiting   Running   Start, or Terminate, opens the gate
//	Running   Stopping  Pause, or AtSafepoint: a stop is requested
//	Running   Stopped   a hook stops the world for a reason the user sees (entry, breakpoint)
//	Stopping  Stopped   the world stopped, and a Pause was waiting for it, or a hook
//	                    stopped it for a reason the user sees (a breakpoint hit while a
//	                    request was on its way)
//	Stopping  Running   a stop that only served safepoints ended
//	Stopped   Running   Continue, or Terminate
//
// The normal life of a debugged program is the chain
//
//	Created ──► Waiting ──► Running ◄──► Stopping ──► Stopped
//	                           ▲                         │
//	                           └──────── Continue ───────┘
//
// with Running ──► Stopped for the stops a hook makes by itself.
//
//   - Created: the VM has not started running the program. Nothing exists yet but
//     the VM and its globals.
//   - Waiting: the program is parked at the start gate (Config.WaitForStart), in
//     OnCoroutineStart of the main coroutine, before it has run an instruction.
//     Start opens the gate. The gate is a stop like the others (the scheduler is
//     held, the fiber is parked, safepoints run in it) and needs no trap: S1 3.1
//     item 9 predates OnCoroutineStart, the first hook of the first coroutine,
//     which is called before its first instruction and once Run is live, so there
//     is nothing to catch with a trap bit. No hold is taken before Run: it would
//     be stale (see VM.DebugHold).
//   - Running: the program runs, and the engine does nothing per instruction: the
//     debug trap is clear and OnTrap is not called. While a step is in progress it is
//     set, and OnTrap looks at every instruction until the step ends (step.go). It is
//     set too while an enabled watchpoint exists, and OnTrap looks at every instruction
//     for as long as there is one (data_bp.go). syncTrapLocked is the one place that
//     decides.
//   - Stopping: a pause or a safepoint has been asked for and the world has not
//     stopped yet (the trap is set, the scheduler is held), or it has stopped
//     only for a safepoint, and goes on as soon as the safepoint functions have
//     run. No Stopped event has been sent. This is not a stop the user sees:
//     Continue is not valid in it.
//   - Stopped: the world is stopped, a Stopped event was sent, and it stays so
//     until Continue (or Terminate).
//   - Exited: VM.Run has returned.
//
// # The world is stopped
//
// The scheduler is cooperative: at most one coroutine runs Bag3l code. The world
// is stopped when the scheduler is held (VM.DebugHold) and either the active
// coroutine is parked inside a Debugger hook, or no coroutine is active, because
// all of them are blocked in native functions (or ready, waiting for a dispatch
// the hold forbids). The inspection API (internal/vm/inspect.go) is valid then,
// and only then. Native blocking operations that are in flight keep running
// meanwhile, and only their results are held.
//
// # The stop protocol
//
// stopHere is the only place from which a hook stops the world. In the hook, on
// the goroutine of the coroutine's fiber, it takes the scheduler's hold if the
// engine does not hold it already, records the stop in a stopRec, sends the
// Stopped event if the stop is one the user sees, and then parks in a command
// loop (runLoop) until the stop ends. The goroutine that runs the loop is the
// stop's owner. Before it returns to the VM it releases the hold, clears the
// record, and sends Continued if it sent Stopped.
//
// A stop begins in one of two ways. A hook starts it: OnTrap at the first
// statement (entry) or where a step ends, OnBreak at a breakpoint, OnError at an error
// (err_bp.go). Or a request starts an episode: Pause, or AtSafepoint on a running
// program, takes the hold, sets the debug trap, and waits for the world to stop,
// which it does in one of two ways:
//
//   - The running coroutine reaches its next instruction, OnTrap is called, and
//     stopHere parks it: a parked stop. Its fiber's goroutine owns the stop.
//   - Every coroutine blocks in a native function before one reaches a trap: the
//     scheduler's idle channel closes, and a goroutine that the episode started to
//     wait for that, the watcher, makes the stop and owns it: an idle stop. It
//     reports a blocked coroutine, the lowest id.
//
// The stop is then established, and what the owner does is the same in both: it
// runs the functions that were queued for the stopped world, one at a time, and
// waits for more, until the stop ends. A stop for a Pause, and a stop a hook
// started for a reason the user sees, ends when Continue or Terminate says so. A
// stop that only serves safepoints ends by itself when the last function has run,
// and the program goes on without a trace: no event, and the debug trap clear
// again. A Pause that arrives while such a stop is in progress turns it into a
// stop the user sees, instead of being lost, unless the entry stop is pending:
// that is the next stop, in every state, and the Pause does nothing. A Pause that
// arrives while a stop the user sees is being resumed is for the next stop: a
// caller waits for the resume to end and asks for it then, and a function that
// runs in the stop, which cannot wait, leaves it to the end of the stop, which
// asks for it after it has sent Continued. A Terminate that arrives while a stop
// is on its way drops the pause, and no stop is reported after it: nobody would
// resume it.
//
// All-stop. Exactly one stop exists at a time (Engine.cur), and while one is
// established no second coroutine can reach a hook. The argument is the
// scheduler's. A hook runs on the fiber of the active coroutine, and a coroutine
// becomes active in two ways only: the scheduler dispatches it, which the hold
// forbids, or the active coroutine starts it (VM.StartCoroutine, which hands over
// to the new fiber at once through SwitchToNew; that is a hand-off, and the hold
// does not stop it). The active coroutine is parked in its hook, so it starts
// nothing; and when no coroutine is active the ones that finish their natives
// queue as ready and wait. So the only code that executes while a stop is
// established is the owner's.
//
// The SwitchToNew case matters before the stop too: a coroutine that the running
// one starts at the moment a stop is requested begins before it can notice the
// hold, and the debug trap, which is set before the request waits, is what stops
// it at its first instruction. The one stop that results is made by whichever
// coroutine reaches a trap first. The one exception to "no second hook" is an
// evaluation, which the engine runs itself on a scratch fiber while the world is
// stopped (fiber.Scheduler.RunExclusive, see eval.go): the VM does not call the trap
// and error hooks for its code, and OnBreak, which it does call, returns the original
// instruction without stopping.
//
// # Safepoints
//
// AtSafepoint(fn) is the way engine code touches the VM: it runs fn exactly once,
// while the world is stopped, and returns after fn has finished. Every operation
// that reads or changes the program (patching OpBreak, reading frames, writing a
// variable) runs in one, or in WhileStopped, which is the same for a program that
// is stopped already and fails with ErrNotStopped when it is not. The breakpoint
// operations (breakpoints.go) are the first: they patch and unpatch in a safepoint.
//
// Which goroutine runs fn is one rule, applied everywhere: the goroutine that owns
// the stop. When a fiber is parked, fn runs on that fiber's goroutine, inside the
// hook, so everything the inspection API requires of the goroutine
// (DebugCurrentCoroutine, the park) is trivially true. When the world is idle, fn
// runs on the watcher's goroutine, which has received from the idle channel and so
// has acquired everything the coroutines did before they blocked (the third mode
// of the inspection API). Before the program runs, and after it has exited,
// nothing is stopped because nothing runs, and fn runs on the caller's goroutine
// (see AtSafepoint for what is meaningful then). The call returns when fn has,
// and not when the program has resumed: it resumes right after.
//
// The happens-before edges that make this clean under the race detector: the
// engine lock orders every function after the request that queued it, and the
// request's return after the function (the caller waits for it on a channel); the
// scheduler's lock, taken by Hold, Release and by every dispatch, orders what fn
// wrote before whatever a resumed coroutine does; and, for a parked fiber, fn and
// the hook are one goroutine.
//
// # Events
//
// Config.OnEvent receives the events (events.go). They are queued with the engine
// lock held, which makes their order the order of the state changes, and
// delivered by one goroutine of the engine, one at a time and with no lock held,
// so the handler may call any engine method without deadlock, except Wait. The
// queue is unbounded: the VM never waits for the consumer, and nothing is dropped.
// The goroutine starts with the first event and ends after Terminated, which is
// always the last. After it, Done is closed and no goroutine of the engine is left.
//
// # Locking
//
// Engine.mu guards the state and everything the stop protocol shares: the state,
// the current stop record and its queue, the counters and the flags that go with
// them. Engine.cond, which waits on mu, wakes the owner of a stop when there is
// something for it to do, and the callers that wait for the engine's busy flags.
// Engine.evMu guards the event queue, and is a leaf. The breakpoint table
// (Engine.bps, breakpoints_table.go) has a lock of its own, which guards the
// breakpoints and the table of patched sites, and is a leaf too: OnBreak reads the
// table on the VM's goroutine, and the callers that list breakpoints read it from
// any goroutine. The lock order is mu, then evMu or the table's lock, then the VM's
// own locks (the scheduler's, VM.mu): the engine calls into the VM with mu held only
// for calls that do not wait for the program (DebugHold, DebugRelease,
// SetDebugTrap, SignalError, DebugCoroutines), and with the table's lock held only
// for the non-waiting vm.Fn.PatchBreak and RestoreInstr. The VM never calls a hook
// with one of its locks held, so there is no path back. The evaluation that is in
// progress (Engine.eval) and the count of the steps that have been asked for and have
// not armed the resume (Engine.step.Requests) are guarded by mu too, and cancelling the
// evaluation (cancelEvalLocked) never waits.
//
// No engine lock is held while waiting for the VM, for a function of the
// caller's, or for the consumer. The methods that wait are: AtSafepoint, which
// waits for the program to reach a stop and for fn to run; WhileStopped, for fn;
// Continue and Start, for the owner of the stop to end it, which it does without
// needing the VM; Terminate, the same when it resumes a stop; and Wait. The hooks
// never wait for the VM, since they run in it; they wait for the engine only in the
// owner's loop, which is how they park, and in OnCoroutineStart of the first
// coroutine, for a function that is running directly. Evaluate, Assign and
// SetChildExpr wait as WhileStopped does, for a function that runs an expression in
// the stop, and so for the expression.
//
// Everything else (the skip-once mark) is touched only by hooks and by functions
// that run while the world is stopped, and the stop protocol orders those, as
// above. The contents of the breakpoint table change only in such functions too
// (and when the program exits, which is when nothing runs), which is why a hook
// that has read the table can go on with what it got after it has let go of the
// lock: nothing changes it until the hook has parked, and what the table hands
// out is immutable.
//
// The handle table (Engine.handles, handles.go: the ids of frames and variables
// that the data view gives out) has no lock of its own: it is touched only by the
// functions of Frames, Coroutines, Scopes, Children and SetChild, which run as functions of
// WhileStopped, and by endLocked, which invalidates it on the same goroutine
// between two of them; between two stops the engine lock orders the owners.
package debugger

import (
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// Config is the input of New. It is not retained: New copies what it needs.
type Config struct {
	// VM is the virtual machine to debug. It must not have run yet: New attaches
	// the engine to it with SetDebugger, which is not safe once Run has started.
	// The engine never calls VM.Run; the embedder does, after New.
	VM *vm.VM

	// Program is the program the VM was created for. The engine keeps it for the
	// tasks that need it (the breakpoint tables and the program index).
	Program *vm.Program

	// WaitForStart makes the program wait before its first instruction until Start
	// is called: the main coroutine parks in OnCoroutineStart, and the engine is
	// Waiting. It is how a debugger configures the program (sets breakpoints) before
	// anything runs. Without it the program runs as soon as Run is called.
	WaitForStart bool

	// OnEvent receives the engine's events, in order, on a goroutine of the engine,
	// one at a time. It may call any method of the engine except Wait. It should
	// not block for long: the VM does not wait for it, but the events queue up in
	// memory meanwhile. A panic in it is recovered and reported to Logf. If it is
	// nil, events are not queued or delivered at all.
	OnEvent func(Event)

	// Logf receives the internal errors the engine cannot return to a caller: a
	// panic in the event handler. It may be called from any goroutine. If it is nil
	// they are discarded.
	Logf func(format string, args ...any)
}

// State is where the engine is in the life of the program. See the package
// documentation for the table of transitions.
type State int

const (
	// StateCreated: the VM has not started running the program.
	StateCreated State = iota + 1

	// StateWaiting: the program is parked at the start gate, before its first
	// instruction, until Start.
	StateWaiting

	// StateRunning: the program runs freely.
	StateRunning

	// StateStopping: a pause or safepoint has been requested and the world has not
	// stopped yet, or it has stopped only to run safepoint functions.
	StateStopping

	// StateStopped: the world is stopped, and a Stopped event was sent.
	StateStopped

	// StateExited: VM.Run has returned.
	StateExited
)

// String returns the lower case name of the state.
func (s State) String() string {
	switch s {
	case StateCreated:
		return "created"
	case StateWaiting:
		return "waiting"
	case StateRunning:
		return "running"
	case StateStopping:
		return "stopping"
	case StateStopped:
		return "stopped"
	case StateExited:
		return "exited"
	default:
		return fmt.Sprintf("State(%d)", int(s))
	}
}

// StartOptions are the options of Start.
type StartOptions struct {
	// StopOnEntry stops the program at the first statement it executes (reason
	// StopEntry): the first statement start that any coroutine reaches once the
	// program is allowed to run, which includes the initializers of the packages.
	// It has an effect only if Start is called before the program has run an
	// instruction: while the engine is Created or Waiting. Otherwise it is ignored
	// (spec 13.1: only if the program has not started).
	StopOnEntry bool
}

// Engine is the debugger engine. Create it with New; the zero value is not usable.
type Engine struct {
	// Set by New and never changed.
	vm           *vm.VM
	prog         *vm.Program
	waitForStart bool
	onEvent      func(Event)
	logf         func(format string, args ...any)

	// terminating is set by Terminate, and stays set. The hooks read it without the
	// lock, to ignore the errors that the termination itself raises.
	terminating atomic.Bool

	// traps counts the calls of OnTrap, and skipsConsumed the skip-once marks that
	// OnBreak consumed, for the ForTest accessors.
	traps         atomic.Int64
	skipsConsumed atomic.Int64

	// mu guards the fields below, up to evMu. cond waits on mu.
	mu   sync.Mutex
	cond *sync.Cond

	state State

	// started is true once Start has been accepted.
	started bool

	// entryPending is true from the moment the program may run with StopOnEntry
	// until the entry stop, and keeps the debug trap set. Pause does nothing while
	// it is true: the entry stop is the next stop anyway.
	entryPending bool

	// live is the number of coroutines between OnCoroutineStart and the end of
	// OnCoroutineExit. When it falls to zero the program is draining, and Run is
	// about to return: a stop that was being waited for will not happen.
	live int

	// cur is the current stop, or nil while the program runs freely (or has not
	// started, or has exited). See stopRec.
	cur *stopRec

	// directBusy is true while a function runs directly on a caller's goroutine,
	// the way AtSafepoint runs it before the program starts and after it has
	// exited, and directOwner is that goroutine. They serialize those functions,
	// and keep the program from starting while one runs.
	directBusy  bool
	directOwner uint64

	// skipOnce is the skip-once mark of spec 7.1: see markSkipOnceLocked.
	skipOnce stopSite

	// step is the step in progress and the $ret of the last step out (step.go). It
	// keeps the debug trap set while it is in progress.
	step stepper

	// eval is the evaluation that was asked for and has not finished, or nil: it is
	// there from the call of Evaluate, Assign or SetChildExpr until it returns, which is
	// what makes a second one fail, and it is how Pause and a resume cancel it
	// (eval.go).
	eval *evalRun

	// errbp is the state of the error breakpoints: the filters that are on (err_bp.go).
	// It is atomic, so the hook reads it without the lock.
	errbp errorBreakpoints

	// tracker is what the hooks remember from one instruction to the next for the data
	// breakpoints (data_bp_hook.go). Like skipOnce, only hooks and functions that run while
	// the world is stopped touch it, and the stop protocol orders them.
	tracker watchTracker

	// watchEpoch counts the stops that have ended, and is guarded by mu: a target in a
	// frame is good only for the stop it was found in, and a watchpoint in a frame that is
	// disabled only for the stop it was disabled in (data_bp.go). watchDirty says that the
	// debugger may have written to the program in the stop that is in progress.
	watchEpoch uint64
	watchDirty atomic.Bool

	// trapOn is what the debug trap was last set to, and trapOther says that something
	// other than the watchpoints wants it (an entry stop, a step, a request that waits for
	// the world), both set by syncTrapLocked. OnTrap reads trapOther without the lock, to
	// do nothing when the trap is on for the watchpoints alone and they found nothing.
	// compares counts the comparisons of the watchpoints, for the tests.
	trapOn    atomic.Bool
	trapOther atomic.Bool
	compares  atomic.Int64

	// dispatching is true once the event goroutine has been started.
	dispatching bool

	// watchers counts the goroutines that wait for the world to go idle.
	watchers sync.WaitGroup

	// bps is the table of breakpoints and, with it, of the sites that hold an
	// OpBreak, with the instruction each replaced (breakpoints_table.go). OnBreak
	// reads it on the VM's goroutine, so it has a lock of its own.
	bps *breakpointTable

	// The event queue: see events.go. evMu guards evq and evSpare.
	evMu    sync.Mutex
	evq     []eventRec
	evSpare []eventRec
	evWake  chan struct{}

	// dispatcherID is the goroutine of dispatch, so that Wait can tell it is being
	// called from the event handler.
	dispatcherID atomic.Uint64

	// exitFinished is closed at the end of OnExit. done is closed when everything
	// has finished: OnExit, and the event goroutine once it has delivered
	// Terminated.
	exitFinished chan struct{}
	done         chan struct{}

	// index is the program index: where every source position, function name and
	// address of the program lives in its bytecode. It is built by New, never
	// changes, and is safe to read from any goroutine.
	index *ProgramIndex

	// handles is the table of the frame ids and variable handles of the current
	// stop, and values renders values (handles.go, values.go). The table is touched
	// only in a stop, and endLocked invalidates it when the stop ends; values never
	// changes after New.
	handles *handleTable
	values  *valueRenderer
}

// New creates the engine for cfg.VM and attaches it, with cfg.VM.SetDebugger. It
// must be called before the VM runs. The engine serves one run of the program.
//
// New validates the configuration: it returns an error that satisfies
// errors.Is(err, ErrInvalidConfig) when the VM or the program is missing.
func New(cfg Config) (*Engine, error) {
	if cfg.VM == nil {
		return nil, fmt.Errorf("%w: no VM", ErrInvalidConfig)
	}
	if cfg.Program == nil {
		return nil, fmt.Errorf("%w: no program", ErrInvalidConfig)
	}

	e := &Engine{
		vm:           cfg.VM,
		prog:         cfg.Program,
		waitForStart: cfg.WaitForStart,
		onEvent:      cfg.OnEvent,
		logf:         cfg.Logf,
		state:        StateCreated,
		bps:          newBreakpointTable(cfg.VM.SetNativeCallHook),
		evWake:       make(chan struct{}, 1),
		exitFinished: make(chan struct{}),
		done:         make(chan struct{}),
		index:        NewProgramIndex(cfg.Program),
	}
	e.cond = sync.NewCond(&e.mu)
	e.handles = newHandleTable()
	e.values = newValueRenderer(cfg.Program, e.index)
	if e.logf == nil {
		e.logf = func(string, ...any) {}
	}
	cfg.VM.SetDebugger(e)
	return e, nil
}

// Program returns the program the engine was created for.
func (e *Engine) Program() *vm.Program {
	return e.prog
}

// Index returns the index of the program the engine was created for. It is
// immutable and safe for concurrent use.
func (e *Engine) Index() *ProgramIndex {
	return e.index
}

// isStmtStart reports whether the instruction at ip of fn is the first of a
// statement. A function that is not part of the program (the code of a debugger
// evaluation) has no statement starts.
func (e *Engine) isStmtStart(fn *vm.Fn, ip int) bool {
	loc, ok := e.index.LocationOf(fn, ip)
	return ok && loc.Stmt
}

// State returns the state of the engine. It can be called at any time, and it
// says what the state was at some instant: another goroutine may change it
// before the caller looks.
func (e *Engine) State() State {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.state
}

// CurrentStop returns the stop the user sees, and true, while the engine is
// Stopped (and a resume has not begun). It returns false in every other state.
func (e *Engine) CurrentStop() (StopInfo, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.state != StateStopped || e.cur.resume {
		return StopInfo{}, false
	}
	return e.cur.info, true
}

// Done returns a channel that is closed when the engine has shut down: VM.Run
// has returned and the engine has handled its exit, the event goroutine has
// delivered Terminated and ended, and every function that was waiting for the
// program has run. It is never closed if the VM is not run.
func (e *Engine) Done() <-chan struct{} {
	return e.done
}

// Wait blocks until Done is closed. It returns ErrReentrant, without waiting,
// when it is called from the event handler, which would wait for itself, or from
// a function that AtSafepoint or WhileStopped is running, which would wait for a
// program that cannot exit while the function runs.
func (e *Engine) Wait() error {
	id := goid()
	if id != 0 && id == e.dispatcherID.Load() {
		return ErrReentrant
	}
	e.mu.Lock()
	reentrant := e.onOwnerLocked()
	e.mu.Unlock()
	if reentrant {
		return ErrReentrant
	}
	<-e.done
	return nil
}

// setStateLocked changes the state, and panics if the change is not one of the
// table's: a transition that cannot happen is a bug of the engine, which a
// panic shows where a silent change would show up as a hang. e.mu must be held.
func (e *Engine) setStateLocked(to State) {
	from := e.state
	ok := false
	switch from {
	case StateCreated:
		ok = to == StateWaiting || to == StateRunning || to == StateExited
	case StateWaiting:
		ok = to == StateRunning || to == StateExited
	case StateRunning:
		ok = to == StateStopping || to == StateStopped || to == StateExited
	case StateStopping:
		ok = to == StateRunning || to == StateStopped || to == StateExited
	case StateStopped:
		ok = to == StateRunning || to == StateExited
	}
	if !ok {
		panic(fmt.Sprintf("debugger: internal error: transition from %v to %v", from, to))
	}
	e.state = to
}
