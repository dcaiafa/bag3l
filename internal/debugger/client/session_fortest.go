package client

import "sync"

// applyHold is the pause that HoldNextApplyForTest asks for.
type applyHold struct {
	reached chan struct{}
	release chan struct{}
}

// HoldNextApplyForTest is for tests, which have no other way to make an answer
// arrive after the program has run again, or after the stop that it is about. The
// next answer that the session is about to apply to its model waits first: one that
// applyIfCurrent applies (what a stop fetched, the stack that SelectCoroutine asked
// for, the end of Start), and the answer to a request that sets breakpoints. reached
// is closed when one does; it goes on when release is called, and is dropped, or
// applied, as the generation it was asked in says. Only the first answer after the
// call is held.
func (s *Session) HoldNextApplyForTest() (reached <-chan struct{}, release func()) {
	h := &applyHold{reached: make(chan struct{}), release: make(chan struct{})}
	s.hold.Store(h)
	return h.reached, sync.OnceFunc(func() { close(h.release) })
}

// holdApply is the wait that HoldNextApplyForTest asks for. What is about to apply an
// answer to the model calls it first, before it takes s.mu.
func (s *Session) holdApply() {
	h := s.hold.Swap(nil)
	if h != nil {
		close(h.reached)
		<-h.release
	}
}
