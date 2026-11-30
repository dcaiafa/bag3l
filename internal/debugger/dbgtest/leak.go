package dbgtest

import (
	"runtime"
	"strconv"
	"strings"
	"time"
)

// This file is the goroutine leak check. A session takes a baseline of the
// goroutines when it is created, and, when it closes, looks for goroutines that
// were not in it and that belong to the engine, the VM or the harness. Goroutines
// of the Go runtime, of the testing package and of anything else are not its
// business: it recognizes the ones that are by the packages in their stacks, which
// is what makes it robust against them. A goroutine that is in the middle of
// ending is not a leak, so the check retries for a while before it reports one.

// leakMarkers are what a stack mentions when the goroutine belongs to the
// engine, the VM, the scheduler or the harness. Each is the start of the name of a
// function in the package, so that the packages of the tests, whose names merely
// start the same, are not matched.
var leakMarkers = []string{
	"bag3l/internal/debugger.",
	"bag3l/internal/debugger/dbgtest.",
	"bag3l/internal/vm.",
	"bag3l/internal/fiber.",
}

// leakRetries and leakWait bound the check: the goroutines that are ending get
// leakRetries*leakWait to finish. In a synctest bubble the wait is fake time and
// costs nothing. leakRetries is a variable only so that this package's own test of
// the report does not have to wait for all of it.
var leakRetries = 5000

const leakWait = time.Millisecond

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

// leaked returns the stacks of the goroutines that are not in the baseline and
// belong to the engine, the VM or the harness, except the caller's.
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

// checkLeaks fails the test if a goroutine of the engine, the VM or the harness
// outlives the session.
func (s *Session) checkLeaks() {
	s.t.Helper()
	var stacks []string
	for range leakRetries {
		stacks = leaked(s.baseline)
		if len(stacks) == 0 {
			return
		}
		runtime.Gosched()
		time.Sleep(leakWait)
	}
	s.t.Errorf("%d goroutine(s) of the engine or the VM are alive after the session closed:\n\n%s",
		len(stacks), strings.Join(stacks, "\n\n"))
}

// LeakedForTest returns the stacks of the goroutines of the engine, the VM or the
// harness that are alive now and were not when the session was created: what the
// check that Close makes would report. It is for the tests of the harness.
func (s *Session) LeakedForTest() []string {
	return leaked(s.baseline)
}

// LeakRetriesForTest sets how many times Close looks for goroutines that are
// ending before it reports them as leaked, and returns the function that restores
// the value. It is for the tests of the harness, which would otherwise wait for
// the whole of the default to see a report.
func LeakRetriesForTest(n int) (restore func()) {
	old := leakRetries
	leakRetries = n
	return func() { leakRetries = old }
}
