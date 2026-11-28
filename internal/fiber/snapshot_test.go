package fiber

import (
	"context"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

// statesByName maps the Data of each fiber of a snapshot, which these tests set
// to the fiber's name, to the state the snapshot gave it. It fails the test if a
// fiber appears twice.
func statesByName(t *testing.T, all []Status) map[string]State {
	t.Helper()
	states := map[string]State{}
	for _, st := range all {
		name := fmt.Sprint(st.Fiber.Data)
		require.NotContains(t, states, name, "fiber %s is reported twice", name)
		states[name] = st.State
	}
	return states
}

func TestStateString(t *testing.T) {
	require.Equal(t, "running", Running.String())
	require.Equal(t, "ready", Ready.String())
	require.Equal(t, "blocked", Blocked.String())
	require.Equal(t, "State(0)", State(0).String())
}

// Snapshot tells the active fiber, the fibers waiting in the ready queue and the
// fibers inside Block apart: main is ready while the fiber it started with
// SwitchToNew runs, and the fiber that is blocked stays blocked.
func TestSnapshotRunningReadyBlocked(t *testing.T) {
	s := NewScheduler()
	g := newGate()

	var seen map[string]State
	var order []string

	main := newNamedFiber(s, "main", func() {
		blocker := newNamedFiber(s, "blocker", func() {
			s.Block(context.Background(), g.blockFn)
		})
		s.SwitchToNew(blocker) // blocker blocks, and main is dispatched again.

		starter := newNamedFiber(s, "starter", func() {
			all := s.Snapshot()
			seen = statesByName(t, all)
			for _, st := range all {
				order = append(order, fmt.Sprint(st.Fiber.Data))
			}
		})
		s.SwitchToNew(starter)
		close(g.release)
	})
	s.Run(main)

	require.Equal(t, map[string]State{
		"main":    Ready,
		"blocker": Blocked,
		"starter": Running,
	}, seen)

	// The order is the one of ForEachFiber: the active fiber, the ready ones, the
	// blocked ones.
	require.Equal(t, []string{"starter", "main", "blocker"}, order)
}

// With one fiber and nothing else, and with no fiber at all.
func TestSnapshotOfAnIdleAndOfAnEmptyScheduler(t *testing.T) {
	s := NewScheduler()
	require.Empty(t, s.Snapshot())

	var seen []Status
	main := newNamedFiber(s, "main", func() { seen = s.Snapshot() })
	s.Run(main)
	require.Len(t, seen, 1)
	require.Same(t, main, seen[0].Fiber)
	require.Equal(t, Running, seen[0].State)

	// The program is over.
	require.Empty(t, s.Snapshot())
}

// A fiber that is parked underneath a RunExclusive is neither active, ready nor
// blocked, and Snapshot still reports it, as running: it is the one a debugger
// stopped in a hook, and the exclusive fiber runs in its place. The two are told
// apart by the caller, by what they carry in Data.
func TestSnapshotWhileRunExclusive(t *testing.T) {
	s := NewScheduler()
	g := newGate()

	var duringExcl, afterExcl map[string]State

	main := newNamedFiber(s, "main", func() {
		child := newNamedFiber(s, "child", func() {
			s.Block(context.Background(), g.blockFn)
		})
		s.SwitchToNew(child)

		s.Hold()
		excl := newNamedFiber(s, "excl", func() {
			duringExcl = statesByName(t, s.Snapshot())
		})
		require.True(t, s.RunExclusive(excl))
		afterExcl = statesByName(t, s.Snapshot())
		s.Release()
		close(g.release)
	})
	s.Run(main)

	require.Equal(t, map[string]State{
		"main":  Running, // Parked underneath.
		"excl":  Running, // The active fiber.
		"child": Blocked,
	}, duringExcl)
	require.Equal(t, map[string]State{
		"main":  Running,
		"child": Blocked,
	}, afterExcl)
}

// A fiber whose blocking function returns while the scheduler is held becomes
// ready, although it is not dispatched: a debugger must not expect "blocked" to
// last for the whole stop. A later snapshot says so.
func TestSnapshotBlockedFiberBecomesReadyWhileHeld(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := NewScheduler()

		var before, after map[string]State

		main := newNamedFiber(s, "main", func() {
			sleeper := newNamedFiber(s, "sleeper", func() {
				s.Block(context.Background(), sleepBlock(time.Second))
			})
			s.SwitchToNew(sleeper)

			s.Hold()
			before = statesByName(t, s.Snapshot())

			time.Sleep(time.Hour)
			synctest.Wait()
			after = statesByName(t, s.Snapshot())
			s.Release()
		})
		s.Run(main)

		require.Equal(t, map[string]State{"main": Running, "sleeper": Blocked}, before)
		require.Equal(t, map[string]State{"main": Running, "sleeper": Ready}, after)
	})
}
