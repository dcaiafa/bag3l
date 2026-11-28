package fiber

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
)

type fiberState int

const (
	stateNew fiberState = iota
	stateRunning
	stateReady
	stateBlocking
	stateTerminated
)

// Fiber is a cooperative unit of execution managed by a Scheduler. Each fiber
// runs in its own goroutine but only one fiber is logically active at a time.
// Fibers yield control explicitly via Block or SwitchToNew.
type Fiber struct {
	// Data is an arbitrary user-data slot for attaching per-fiber state.
	Data any

	le    fiberListElem
	id    uint32
	sched *Scheduler
	cv    *sync.Cond
	state fiberState
	fn    func()

	blockCancel context.CancelFunc
}

// ID returns the fiber's identifier. It is unique within the Scheduler that
// created the fiber, never zero, and assigned in the order NewFiber is called,
// so the first fiber of a scheduler has id 1. The VM reports it as the id of the
// coroutine that runs on the fiber, and the debugger uses it as the thread id.
func (f *Fiber) ID() uint32 {
	return f.id
}

func (f *Fiber) expectState(state fiberState) {
	if f.state != state {
		panic(fmt.Sprintf("Expected state %v but it was %v", state, f.state))
	}
}

func newFiber(sched *Scheduler, id uint32, fn func()) *Fiber {
	f := &Fiber{
		id:    id,
		sched: sched,
		state: stateNew,
		fn:    fn,
	}
	f.cv = sync.NewCond(&sched.mutex)
	f.le.Self = f
	return f
}

// Scheduler implements cooperative (non-preemptive) scheduling of fibers. At
// most one fiber is active at any time; fibers yield control by calling Block
// or SwitchToNew. Blocking operations run concurrently in their fiber's
// goroutine, allowing I/O parallelism while maintaining single-threaded
// logical execution for non-blocking code.
//
// A debugger stops the world with Hold and Release, and runs code of its own
// on the stopped program with RunExclusive.
type Scheduler struct {
	mutex   sync.Mutex
	cv      *sync.Cond // Wakes the Run loop.
	ready   fiberList
	blocked fiberList
	active  *Fiber
	lastID  uint32

	// running is true while Run executes.
	running bool

	// holds is the number of outstanding Hold calls. While it is positive the
	// Run loop dispatches no fiber, except the one running under RunExclusive.
	holds int

	// idle is the channel returned by Hold. The outermost Hold creates it and
	// the last Release drops it, so it is nil unless the scheduler is held.
	// idleClosed records that idle has been closed.
	idle       chan struct{}
	idleClosed bool

	// excl is the fiber running under RunExclusive (nil if there is none). lent
	// is the fiber that was active when RunExclusive was entered (nil if none
	// was). While excl is set, lent is parked inside whatever called
	// RunExclusive: it is neither active, nor ready, nor blocked, so it is
	// tracked here to stay visible to ForEachFiber and to become active again
	// when excl terminates.
	excl   *Fiber
	lent   *Fiber
	exclCV *sync.Cond // Wakes the RunExclusive caller when excl terminates.
}

// NewScheduler creates a new fiber scheduler.
func NewScheduler() *Scheduler {
	s := &Scheduler{}
	s.cv = sync.NewCond(&s.mutex)
	s.exclCV = sync.NewCond(&s.mutex)
	s.ready.Init()
	s.blocked.Init()
	return s
}

// Run starts the scheduler loop with the given fiber as the initial fiber.
// It blocks until all fibers (active, ready, and blocked) have terminated,
// whether or not the scheduler is held. A Hold taken before Run does not delay
// the initial fiber.
func (s *Scheduler) Run(main *Fiber) {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	s.running = true
	defer func() { s.running = false }()

	main.state = stateRunning
	s.active = main
	s.runFiber(main)

	for {
		// Wait while a fiber is currently running, or while fibers remain but
		// none may be dispatched (nothing is ready, or the scheduler is held).
		var f *Fiber
		for {
			if s.active == nil {
				f = s.nextLocked()
				if f != nil || (s.ready.Empty() && s.blocked.Empty()) {
					break
				}
			}
			s.cv.Wait()
		}

		if f == nil {
			break
		}

		f.le.Remove()

		s.active = f
		f.state = stateRunning

		s.mutex.Unlock()
		f.cv.Signal()
		s.mutex.Lock()
	}
}

// Block suspends the active fiber, allowing other fibers to run, while fn
// executes concurrently in this fiber's goroutine. When fn returns, the fiber
// is re-enqueued and waits to be re-scheduled; while the scheduler is held (see
// Hold) that waits for the hold to be released. The context passed to fn is
// derived from ctx and can be cancelled via CancelBlocked.
func (s *Scheduler) Block(ctx context.Context, fn func(ctx context.Context)) {
	s.mutex.Lock()

	me := s.active
	me.expectState(stateRunning)

	ctx, me.blockCancel = context.WithCancel(ctx)
	defer me.blockCancel()

	s.active = nil
	me.state = stateBlocking
	me.le.InsertBefore(s.blocked.End())
	s.signalIdleLocked()

	s.mutex.Unlock()
	s.cv.Signal()

	fn(ctx)

	s.mutex.Lock()
	me.state = stateReady
	me.le.Remove()
	me.le.InsertBefore(s.ready.End())
	s.mutex.Unlock()
	s.cv.Signal()

	s.mutex.Lock()
	for me.state != stateRunning {
		me.cv.Wait()
	}
	s.mutex.Unlock()

	me.blockCancel = nil
}

// NewFiber creates a new fiber that will execute fn when started. The fiber is
// not started until it is passed to SwitchToNew, Run or RunExclusive.
func (s *Scheduler) NewFiber(fn func()) *Fiber {
	id := atomic.AddUint32(&s.lastID, 1)
	return newFiber(s, id, fn)
}

// SwitchToNew parks the active fiber in the ready queue and immediately starts
// f. The caller resumes when the scheduler re-schedules it (FIFO). A hold (see
// Hold) does not stop f from starting, since this is a hand-off and not a
// dispatch; the caller then waits for the hold to be released, unless it is
// the fiber of a RunExclusive.
func (s *Scheduler) SwitchToNew(f *Fiber) {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	f.expectState(stateNew)

	parked := s.active
	parked.state = stateReady
	parked.le.InsertBefore(s.ready.End())

	s.active = f
	f.state = stateRunning

	s.runFiber(f)

	for parked.state != stateRunning {
		parked.cv.Wait()
	}
}

// Hold stops the scheduler from dispatching fibers until a matching Release,
// and returns a channel that is closed when no fiber is active. A debugger uses
// it to stop the world; see also RunExclusive.
//
// The invariants:
//
//   - Hold never waits. It records the hold and returns, because its caller is
//     usually the active fiber itself (a debugger hook about to park).
//   - Holds nest. Every Hold needs its own Release, and the scheduler
//     dispatches again only after the last one, so a stop and a safepoint can
//     overlap.
//   - While held, the Run loop dispatches no fiber, apart from the one running
//     under RunExclusive. A fiber that finishes Block is queued as ready, at
//     the tail, in the order it finished, and waits. After the last Release the
//     queued fibers resume in that order.
//   - Hold does not interrupt the active fiber. It keeps executing until it
//     calls Block, terminates, or parks itself (a debugger parks the active
//     fiber inside a hook without telling the scheduler). If it calls
//     SwitchToNew the new fiber still starts at once: that is a direct
//     hand-off, not a dispatch. Whoever needs the new fiber to stop has to
//     arrange it, for example with a trap at its first instruction.
//   - idle is closed as soon as the scheduler is held and no fiber is active,
//     which is immediately if none is. It is never closed while a fiber is
//     active, so a fiber parked in a hook keeps it open and the caller must
//     learn about the park some other way. It is closed under the scheduler's
//     mutex, so receiving from it acquires every write to VM state made by the
//     fibers before they stopped being active. Hold itself is the same acquire
//     when the scheduler is already idle.
//   - Nested holds share their idle channel: a Hold made while another is
//     outstanding returns the channel of the outermost one, which is already
//     closed if the scheduler has been idle at any time since. A closed channel
//     stays closed until the last Release, even if a fiber becomes active again
//     (that can only be the fiber of a RunExclusive, or the first fiber of a
//     Run that starts after the Hold). The first Hold after the last Release
//     returns a new channel, and a channel that is still open when its hold is
//     released is never closed.
//
// A Hold taken before Run starts does not delay Run's first fiber. A debugger
// that wants to stop the program at its first instruction has to trap there.
func (s *Scheduler) Hold() (idle <-chan struct{}) {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	s.holds++
	if s.holds == 1 {
		s.idle = make(chan struct{})
	}
	s.signalIdleLocked()
	return s.idle
}

// Release undoes one Hold. When the last hold is released the scheduler
// dispatches ready fibers again, in FIFO order. A fiber that is still active
// (one parked in a debugger hook, say) keeps running first: nothing is
// dispatched until it blocks or terminates.
//
// Release panics, leaving the scheduler as it was, in two cases. Without an
// outstanding Hold, because a stray Release would let a stopped world run on
// silently. And when it would drop the last hold while RunExclusive is running,
// because the exclusive fiber must not outlive the stop: whoever resumes the
// world has to cancel the evaluation and wait for RunExclusive to return first.
func (s *Scheduler) Release() {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	if s.holds == 0 {
		panic("fiber: Release without Hold")
	}
	if s.holds == 1 && s.excl != nil {
		panic("fiber: Release during RunExclusive")
	}

	s.holds--
	if s.holds == 0 {
		s.idle = nil
		s.idleClosed = false
		s.cv.Signal()
	}
}

// RunExclusive runs f as the only fiber that may execute, and returns when f's
// function has returned. It reports whether it ran f. A debugger uses it to
// evaluate code while the world is stopped.
//
// f must come from NewFiber and must not have been started. It is visible to
// ForEachFiber from the moment RunExclusive starts it, so whatever the callers
// of ForEachFiber expect to find on a fiber (Fiber.Data) must be set before the
// call.
//
// RunExclusive may be called from any goroutine: the parked fiber's own, as
// when a debugger hook evaluates something, or an unrelated one. The caller
// only has to synchronize with the parked fiber.
//
// The preconditions:
//
//   - The scheduler is held (Hold), and no other RunExclusive is in progress.
//     RunExclusive panics if either is violated.
//   - The world is stopped: no fiber is executing. Either no fiber is active,
//     or the active fiber is parked, inside a debugger hook for example. This
//     one cannot be detected, because the scheduler cannot tell a parked fiber
//     from an executing one, and violating it deadlocks the program: f takes
//     the executing fiber's place as the active fiber, so that fiber's next
//     Block or SwitchToNew acts on f.
//   - Run is live. If it has not started, or has already returned because the
//     program exited (which is what an evaluation that races with the exit
//     finds), RunExclusive returns false without running f. Once it has
//     started f, Run cannot return before f terminates, since f is always
//     active, ready or blocked.
//
// While f runs it is the active fiber:
//
//   - f may call Block. Nothing else runs meanwhile, and when its blocking
//     operation finishes f is dispatched ahead of every ready fiber.
//   - f may call SwitchToNew. The new fiber runs until it first blocks or
//     terminates, then f resumes. Fibers that f started and that are still
//     alive when it returns are held like the others and resume after Release.
//   - The fiber that was active when RunExclusive was called, if any, stays
//     visible to ForEachFiber although it is parked.
//   - The scheduler stays held: Release panics if it would drop the last hold.
//   - The idle channel of the hold is neither closed nor reopened because of f.
//
// When f's function returns, the active slot goes back to the fiber that was
// active when RunExclusive was called, in the same critical section as f's
// termination. If Run could see no active fiber at that moment, with the parked
// fiber in neither the ready nor the blocked list, it would conclude that every
// fiber has terminated.
func (s *Scheduler) RunExclusive(f *Fiber) (ran bool) {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	if s.holds == 0 {
		panic("fiber: RunExclusive requires a held scheduler")
	}
	if s.excl != nil {
		panic("fiber: RunExclusive is not reentrant")
	}
	if !s.running {
		return false
	}
	f.expectState(stateNew)

	s.excl = f
	s.lent = s.active
	s.active = f
	f.state = stateRunning
	s.runFiber(f)

	for f.state != stateTerminated {
		s.exclCV.Wait()
	}
	return true
}

// ForEachFiber calls h for every fiber in the scheduler: the active fiber (if
// any), the fiber parked underneath a RunExclusive (if any), all ready fibers,
// and all blocked fibers.
func (s *Scheduler) ForEachFiber(h func(fiber *Fiber)) {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	if s.active != nil {
		h(s.active)
	}
	if s.lent != nil {
		h(s.lent)
	}
	for le := s.ready.Begin(); le != s.ready.End(); le = le.Next {
		h(le.Self)
	}
	for le := s.blocked.Begin(); le != s.blocked.End(); le = le.Next {
		h(le.Self)
	}
}

// State is the scheduling state of a fiber, as Snapshot reports it.
type State int

const (
	// Running is the state of the fiber the scheduler considers to be executing:
	// the active fiber, and the fiber parked underneath a RunExclusive. A fiber
	// that is parked inside a debugger hook is still the active fiber, so it is
	// Running.
	Running State = iota + 1

	// Ready is the state of a fiber that waits in the ready queue to be
	// dispatched: one that called SwitchToNew, and one whose Block function has
	// returned.
	Ready

	// Blocked is the state of a fiber that is inside Block, whose blocking
	// function has not returned yet.
	Blocked
)

// String returns the lower case name of the state. It can be called at any time.
func (s State) String() string {
	switch s {
	case Running:
		return "running"
	case Ready:
		return "ready"
	case Blocked:
		return "blocked"
	default:
		return fmt.Sprintf("State(%d)", int(s))
	}
}

// Status is a fiber and the state it was in when Snapshot looked.
type Status struct {
	Fiber *Fiber
	State State
}

// Snapshot returns every fiber that ForEachFiber visits, in the order it visits
// them, each with its state. The whole list is read in one critical section, so
// the states are those of one instant, and no fiber is reported twice.
//
// A fiber's state does not stay put while the scheduler is held. A fiber that is
// Blocked becomes Ready when its blocking function returns, which a hold does not
// stop (it only stops the dispatch of the fiber afterwards), so a debugger that
// stops the world should not expect a fiber to stay Blocked from one call to the
// next.
//
// Snapshot takes the scheduler's mutex, so it must not be called from the
// callback of ForEachFiber. It may be called at any time and from any goroutine.
func (s *Scheduler) Snapshot() []Status {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	var all []Status
	if s.active != nil {
		all = append(all, Status{Fiber: s.active, State: Running})
	}
	if s.lent != nil {
		all = append(all, Status{Fiber: s.lent, State: Running})
	}
	for le := s.ready.Begin(); le != s.ready.End(); le = le.Next {
		all = append(all, Status{Fiber: le.Self, State: Ready})
	}
	for le := s.blocked.Begin(); le != s.blocked.End(); le = le.Next {
		all = append(all, Status{Fiber: le.Self, State: Blocked})
	}
	return all
}

// CancelBlocked cancels the context of every currently blocked fiber. This
// causes the context passed to each Block callback to be cancelled, which
// should cause the callback to return promptly.
func (s *Scheduler) CancelBlocked() {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	for le := s.blocked.Begin(); le != s.blocked.End(); le = le.Next {
		le.Self.blockCancel()
	}
}

func (s *Scheduler) runFiber(f *Fiber) {
	go func() {
		defer func() {
			s.mutex.Lock()
			s.active = nil
			f.state = stateTerminated
			if f == s.excl {
				// The exclusive fiber is done: hand the active slot back to the
				// fiber that was parked underneath it, and release
				// RunExclusive. This must happen in the same critical section
				// as the termination. If Run could see active == nil here, with
				// the parked fiber in neither list, it would conclude that
				// every fiber is done and return.
				//
				// The idle channel needs no attention. If lent is nil nothing
				// was active when RunExclusive was entered, so the channel was
				// closed then, and Release could not drop the hold since.
				// Otherwise a fiber is active again.
				s.active = s.lent
				s.lent = nil
				s.excl = nil
				s.exclCV.Broadcast()
			} else {
				s.signalIdleLocked()
			}
			s.mutex.Unlock()
			s.cv.Signal()
		}()

		f.fn()
	}()
}

// nextLocked returns the fiber the Run loop may dispatch next, or nil if there
// is none. s.mutex must be held and no fiber may be active.
//
// Unless the scheduler is held, that is the head of the ready queue. While held
// the only fiber that may be dispatched is the one running under RunExclusive,
// and only once it is ready again after a Block or SwitchToNew; it goes ahead
// of the ready queue.
func (s *Scheduler) nextLocked() *Fiber {
	if s.holds > 0 {
		if s.excl != nil && s.excl.state == stateReady {
			return s.excl
		}
		return nil
	}
	if s.ready.Empty() {
		return nil
	}
	return s.ready.Begin().Self
}

// signalIdleLocked closes the idle channel if the scheduler is held and nothing
// is executing: no fiber is active and no RunExclusive is in progress. (While
// one is, the world is not idle just because the exclusive fiber is blocked:
// the fiber parked underneath it is neither active nor in a list.) It is called
// wherever the active fiber may have just stopped being active, and by Hold.
// s.mutex must be held.
func (s *Scheduler) signalIdleLocked() {
	if s.holds == 0 || s.idleClosed || s.active != nil || s.excl != nil {
		return
	}
	close(s.idle)
	s.idleClosed = true
}
