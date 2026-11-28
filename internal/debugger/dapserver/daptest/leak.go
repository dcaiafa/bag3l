package daptest

import (
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// leakMarkers are what a stack mentions when the goroutine belongs to the DAP stack
// of the debuggee. Each is the start of the name of a function in the package, so
// that the packages of the tests, whose names merely start the same, are not
// matched (a test is in a package called dapserver_test).
var leakMarkers = []string{
	"bag3l/internal/debugger/dapserver.",
	"bag3l/internal/debugger/dapwire.",
	"bag3l/internal/debugger/dapserver/daptest.",
}

// CheckLeaks takes a baseline of the goroutines now, and fails t, when it ends, if
// a goroutine of the server (dapserver, dapwire or this package) that was not in
// the baseline is still alive. It is how a test shows that Close leaves nothing
// behind. Call it before creating the server, so that the check runs after the
// server's own cleanup, which was registered later: cleanup functions run in
// the reverse order of their registration. In a testing/synctest bubble the
// cleanup runs inside the bubble, where the wait is fake time.
//
// A goroutine that is in the middle of ending is not a leak, so the check looks
// again for a while before it reports one.
func CheckLeaks(t testing.TB) {
	t.Helper()
	baseline := goroutines()
	t.Cleanup(func() {
		var stacks []string
		for range 5000 {
			stacks = leaked(baseline)
			if len(stacks) == 0 {
				return
			}
			runtime.Gosched()
			time.Sleep(time.Millisecond)
		}
		t.Errorf("%d goroutine(s) of the DAP server are alive after it was closed:\n\n%s",
			len(stacks), strings.Join(stacks, "\n\n"))
	})
}

// Goroutines returns the number of goroutines of the DAP stack that are alive: the
// ones whose stacks have a function of dapserver, dapwire or this package, not
// counting the caller. A test of "no goroutine is started before Start" compares it
// before and after.
func Goroutines() int {
	self := currentGoroutine()
	n := 0
	for id, stack := range goroutines() {
		if id == self {
			continue
		}
		for _, marker := range leakMarkers {
			if strings.Contains(stack, marker) {
				n++
				break
			}
		}
	}
	return n
}

// goroutines returns the stack of every goroutine of the process, by id.
func goroutines() map[uint64]string {
	buf := make([]byte, 1<<16)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) {
			buf = buf[:n]
			break
		}
		buf = make([]byte, 2*len(buf))
	}

	all := make(map[uint64]string)
	for _, g := range strings.Split(string(buf), "\n\n") {
		g = strings.TrimSpace(g)
		rest, ok := strings.CutPrefix(g, "goroutine ")
		if !ok {
			continue
		}
		end := strings.IndexByte(rest, ' ')
		if end < 0 {
			continue
		}
		id, err := strconv.ParseUint(rest[:end], 10, 64)
		if err != nil {
			continue
		}
		all[id] = g
	}
	return all
}

// leaked returns the stacks of the goroutines of the DAP stack that are not in the
// baseline, except the caller's.
func leaked(baseline map[uint64]string) []string {
	self := currentGoroutine()
	var stacks []string
	for id, stack := range goroutines() {
		_, existed := baseline[id]
		if existed || id == self {
			continue
		}
		for _, marker := range leakMarkers {
			if strings.Contains(stack, marker) {
				stacks = append(stacks, stack)
				break
			}
		}
	}
	return stacks
}

// currentGoroutine returns the id of the calling goroutine, or 0.
func currentGoroutine() uint64 {
	var buf [64]byte
	n := runtime.Stack(buf[:], false)
	rest, ok := strings.CutPrefix(string(buf[:n]), "goroutine ")
	if !ok {
		return 0
	}
	end := strings.IndexByte(rest, ' ')
	if end < 0 {
		return 0
	}
	id, err := strconv.ParseUint(rest[:end], 10, 64)
	if err != nil {
		return 0
	}
	return id
}
