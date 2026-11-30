package dapserver

import (
	"fmt"
	"runtime/debug"
	"slices"
	"sync"
)

type hookKind int

const (
	hookAttach hookKind = iota
	hookDetach
	hookLost
)

func (k hookKind) String() string {
	switch k {
	case hookAttach:
		return "attach"
	case hookDetach:
		return "detach"
	default:
		return "connection lost"
	}
}

// hooks holds the lifecycle callbacks that handler groups register.
type hooks struct {
	mu    sync.Mutex
	funcs [3][]func(*Session)
}

// Add registers f for kind, after the ones registered before it.
func (h *hooks) Add(kind hookKind, f func(*Session)) {
	if f == nil {
		return
	}
	h.mu.Lock()
	h.funcs[kind] = append(h.funcs[kind], f)
	h.mu.Unlock()
}

// Run calls the callbacks of kind, in the order they were registered, on the
// calling goroutine. A callback that panics is logged and does not keep the others
// from running.
func (h *hooks) Run(kind hookKind, sess *Session, logf func(string, ...any)) {
	h.mu.Lock()
	funcs := slices.Clone(h.funcs[kind])
	h.mu.Unlock()

	for _, f := range funcs {
		func() {
			defer func() {
				r := recover()
				if r != nil {
					logf("dapserver: a %v hook panicked: %v\n%s", kind, fmt.Sprint(r), debug.Stack())
				}
			}()
			f(sess)
		}()
	}
}
