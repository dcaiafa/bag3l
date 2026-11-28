package dbgtest

import (
	"context"
	"sync"
	"sync/atomic"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// natives is the state of the natives of the package "dbg": the counter that tick
// increments, and the coroutines that are blocked in block. A test waits for them
// instead of for time.
type natives struct {
	ticks atomic.Int64

	mu       sync.Mutex
	tickWait []tickWaiter

	// blocked is the number of coroutines inside block now. unblock is closed by
	// Unblock, and releases them all, and every one that blocks later.
	blocked     int
	blockWait   []blockWaiter
	unblock     chan struct{}
	unblockOnce sync.Once
}

type tickWaiter struct {
	target int64
	ch     chan struct{}
}

type blockWaiter struct {
	target int
	ch     chan struct{}
}

func (n *natives) init() {
	n.unblock = make(chan struct{})
}

// nativeTick is dbg.tick(): it counts. A program that loops on it makes progress
// that a test can see (Ticks, WaitTicks) without depending on time.
func nativeTick(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
	sessionOf(m).nat.tick()
	return nil, nil
}

func (n *natives) tick() {
	count := n.ticks.Add(1)

	n.mu.Lock()
	defer n.mu.Unlock()
	if len(n.tickWait) == 0 {
		return
	}
	waiting := n.tickWait[:0]
	for _, w := range n.tickWait {
		if count >= w.target {
			close(w.ch)
		} else {
			waiting = append(waiting, w)
		}
	}
	n.tickWait = waiting
}

// nativeBlock is dbg.block(): the coroutine blocks, in the scheduler's sense (it
// is a blocked fiber, not a running one), until Unblock or until the program is
// interrupted, which cancels its context like it does for sleep. WaitBlocked
// learns of it only once the coroutine is registered as blocked.
func nativeBlock(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
	n := &sessionOf(m).nat
	var err error
	m.Block(func(ctx context.Context) {
		n.enterBlock()
		defer n.leaveBlock()
		select {
		case <-n.unblock:
		case <-ctx.Done():
			err = ctx.Err()
		}
	})
	return nil, err
}

// nativeNap is dbg.nap(): the coroutine blocks, in the scheduler's sense, for
// no time at all. It is what makes coroutines flip between blocked and ready all
// the time, which is how a test makes the world go idle at unpredictable moments.
func nativeNap(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
	m.Block(func(ctx context.Context) {})
	return nil, nil
}

func (n *natives) enterBlock() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.blocked++
	waiting := n.blockWait[:0]
	for _, w := range n.blockWait {
		if n.blocked >= w.target {
			close(w.ch)
		} else {
			waiting = append(waiting, w)
		}
	}
	n.blockWait = waiting
}

func (n *natives) leaveBlock() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.blocked--
}

// Ticks returns the number of times the program has called dbg.tick().
func (s *Session) Ticks() int64 {
	return s.nat.ticks.Load()
}

// WaitTicks waits until the program has called dbg.tick() at least n times in all.
// It fails the test if that takes longer than the timeout.
func (s *Session) WaitTicks(n int64) {
	s.t.Helper()
	s.nat.mu.Lock()
	if s.nat.ticks.Load() >= n {
		s.nat.mu.Unlock()
		return
	}
	ch := make(chan struct{})
	s.nat.tickWait = append(s.nat.tickWait, tickWaiter{target: n, ch: ch})
	s.nat.mu.Unlock()

	s.waitFor(ch, "the program to call dbg.tick()")
}

// Blocked returns the number of coroutines that are blocked in dbg.block() now.
func (s *Session) Blocked() int {
	s.nat.mu.Lock()
	defer s.nat.mu.Unlock()
	return s.nat.blocked
}

// WaitBlocked waits until n coroutines are blocked in dbg.block() at the same
// time. Each is registered as blocked in the scheduler when the test is told, so
// a pause that follows finds it blocked. It fails the test if that takes longer
// than the timeout.
func (s *Session) WaitBlocked(n int) {
	s.t.Helper()
	s.nat.mu.Lock()
	if s.nat.blocked >= n {
		s.nat.mu.Unlock()
		return
	}
	ch := make(chan struct{})
	s.nat.blockWait = append(s.nat.blockWait, blockWaiter{target: n, ch: ch})
	s.nat.mu.Unlock()

	s.waitFor(ch, "coroutines to block in dbg.block()")
}

// Unblock releases every coroutine blocked in dbg.block(), and the ones that
// block in it later: it cannot be undone.
func (s *Session) Unblock() {
	s.nat.unblockOnce.Do(func() { close(s.nat.unblock) })
}
