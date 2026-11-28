package client

import "sync"

// applyHold is the pause that HoldNextApplyForTest asks for.
type applyHold struct {
	reached chan struct{}
	release chan struct{}
}

// HoldNextApplyForTest is for tests, which have no other way to make an answer
// arrive after the program has run again. The next answer that the session is about to
// apply to its model (applyIfCurrent) waits first, and reached is closed when one
// does; it goes on when release is called, and is dropped, or applied, as the
// generation it was asked in says. Only the first answer after the call is held.
func (s *Session) HoldNextApplyForTest() (reached <-chan struct{}, release func()) {
	h := &applyHold{reached: make(chan struct{}), release: make(chan struct{})}
	s.hold.Store(h)
	return h.reached, sync.OnceFunc(func() { close(h.release) })
}
