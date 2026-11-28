package debugger_test

import (
	"sync"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// varsCalls is every call of the data view, with arguments that stand for a frame id
// and a variables reference: what a client sends when it has a handle of an earlier
// stop. It returns what each of them returned, as errors.
func varsCalls(e *debugger.Engine, frame debugger.FrameID, h debugger.Handle) map[string]error {
	calls := map[string]error{}
	_, _, calls["Frames"] = e.Frames(1, 0, 0)
	_, calls["Scopes"] = e.Scopes(frame)
	_, calls["Children"] = e.Children(h, 0, 0)
	_, calls["SetChild"] = e.SetChild(h, "x", nil)
	return calls
}

// Handles are good until the program runs again, and not after: a handle from an
// earlier stop is rejected, and is never resolved against the stop that follows,
// whoever owns it; the new stop has handles of its own, that do not collide with the
// old ones.
func TestHandlesAreStaleAfterAResume(t *testing.T) {
	src := `
import "dbg"

func main() {
	var xs = [1, 2]
	dbg.pause()
	dbg.tick()
	var ys = [3]
	dbg.pause()
	dbg.tick()
	dbg.pause()
	dbg.tick()
}
`
	env := varsStart(t, src)

	// Everything of the first stop: a frame id, scope handles, a collection's.
	type snapshot struct {
		frames   []debugger.Frame
		scopes   []debugger.Scope
		xs       debugger.Variable
		children []debugger.Variable
	}
	take := func() snapshot {
		var snap snapshot
		snap.frames = env.frames()
		scopes, err := env.e.Scopes(snap.frames[0].ID)
		require.NoError(t, err)
		snap.scopes = scopes
		snap.children = env.children(scopes[0].Handle)
		snap.xs = varsFind(t, snap.children, "xs")
		require.NotZero(t, snap.xs.Handle)
		return snap
	}
	maxID := func(snap snapshot) int {
		top := 0
		for _, f := range snap.frames {
			top = max(top, int(f.ID))
		}
		for _, sc := range snap.scopes {
			top = max(top, int(sc.Handle))
		}
		return max(top, int(snap.xs.Handle))
	}
	first := take()

	// The same stop answers with the same handles, and they work.
	_, err := env.e.Children(first.xs.Handle, 0, 0)
	require.NoError(t, err)
	_, err = env.e.Scopes(first.frames[0].ID)
	require.NoError(t, err)

	env.resume()
	second := take()

	// Everything of the first stop is stale now: a frame id, a scope, a collection,
	// for every call, and the data that the call would have changed is untouched.
	stale := func(snap snapshot) {
		t.Helper()
		_, err := env.e.Scopes(snap.frames[0].ID)
		require.ErrorIs(t, err, debugger.ErrStaleHandle)
		_, err = env.e.Scopes(snap.frames[len(snap.frames)-1].ID)
		require.ErrorIs(t, err, debugger.ErrStaleHandle)
		_, err = env.e.Children(snap.scopes[0].Handle, 0, 0)
		require.ErrorIs(t, err, debugger.ErrStaleHandle)
		_, err = env.e.Children(snap.xs.Handle, 0, 0)
		require.ErrorIs(t, err, debugger.ErrStaleHandle)
		_, err = env.e.SetChild(snap.xs.Handle, "[0]", varsInt(99))
		require.ErrorIs(t, err, debugger.ErrStaleHandle)
		_, err = env.e.SetChild(snap.scopes[0].Handle, "xs", nil)
		require.ErrorIs(t, err, debugger.ErrStaleHandle)
	}
	stale(first)
	require.Equal(t, "list(2) [1, 2]", env.local("xs").Value, "the stale write did nothing")

	// The new stop's handles work, and are all different from every id of the old one:
	// not one of them can be taken for an old one.
	require.Greater(t, int(second.frames[0].ID), maxID(first))
	for _, sc := range second.scopes {
		require.Greater(t, int(sc.Handle), maxID(first))
	}
	require.Greater(t, int(second.xs.Handle), maxID(first))
	require.Equal(t, []string{"xs", "ys"}, varsNames(second.children))

	// A third stop: both earlier ones are stale.
	env.resume()
	third := take()
	stale(first)
	stale(second)
	require.Greater(t, int(third.frames[0].ID), maxID(second))
	env.finish()
}

// A stop that is idle has a different owner (the engine's watcher, not the parked
// fiber), and its handles end with it all the same.
func TestHandlesAreStaleAfterAnIdleStop(t *testing.T) {
	src := `
import "dbg"

func main() {
	var xs = [1, 2]
	dbg.block()
	dbg.pause()
	dbg.tick()
}
`
	env := varsLaunch(t, src)
	env.pauseWhenBlocked(1)
	frames := env.frames()
	scopes, err := env.e.Scopes(frames[1].ID)
	require.NoError(t, err)
	xs := varsFind(t, env.children(scopes[0].Handle), "xs")
	require.NotZero(t, xs.Handle)

	env.s.Unblock()
	env.resume() // The pause that follows the block: a parked stop.
	for name, err := range varsCalls(env.e, frames[1].ID, xs.Handle) {
		if name == "Frames" {
			require.NoError(t, err)
			continue
		}
		require.ErrorIs(t, err, debugger.ErrStaleHandle, name)
	}
	env.finish()
}

// A handle that was never given out, and one that stands for something else than the
// call needs, is not valid.
func TestHandlesThatAreNotValid(t *testing.T) {
	src := `
import "dbg"

func main() {
	var xs = [1]
	dbg.pause()
	dbg.tick()
}
`
	env := varsStart(t, src)
	frame := env.top()
	scope := env.scope(frame, debugger.ScopeLocals)
	xs := env.local("xs")

	for _, bad := range []debugger.Handle{0, -1, -100, 1 << 40} {
		_, err := env.e.Children(bad, 0, 0)
		require.ErrorIs(t, err, debugger.ErrInvalidHandle, "handle %d", bad)
		_, err = env.e.SetChild(bad, "xs", nil)
		require.ErrorIs(t, err, debugger.ErrInvalidHandle, "handle %d", bad)
		_, err = env.e.Scopes(debugger.FrameID(bad))
		require.ErrorIs(t, err, debugger.ErrInvalidHandle, "frame %d", bad)
	}

	// A frame id is not a variables reference, and a variables reference is not a frame
	// id, though both are numbers of the same table.
	_, err := env.e.Children(debugger.Handle(frame.ID), 0, 0)
	require.ErrorIs(t, err, debugger.ErrInvalidHandle)
	_, err = env.e.Scopes(debugger.FrameID(scope.Handle))
	require.ErrorIs(t, err, debugger.ErrInvalidHandle)
	_, err = env.e.Scopes(debugger.FrameID(xs.Handle))
	require.ErrorIs(t, err, debugger.ErrInvalidHandle)

	// None of them is mistaken for a stale one.
	require.NotErrorIs(t, err, debugger.ErrStaleHandle)
	env.finish()
}

// The data view needs the program to be stopped: while it runs, before it starts and
// after it has ended, every call fails with an error that satisfies ErrNotStopped,
// and says why when it is not running.
func TestDataViewNeedsAStop(t *testing.T) {
	check := func(t *testing.T, e *debugger.Engine, also error) {
		t.Helper()
		for name, err := range varsCalls(e, 1, 1) {
			require.ErrorIs(t, err, debugger.ErrNotStopped, name)
			if also != nil {
				require.ErrorIs(t, err, also, name)
			}
		}
	}

	// Before the program starts: it is parked at the start gate.
	s := dbgtest.New(t, engineBusyProgram, dbgtest.WaitForStart())
	e := s.Engine()
	engineExpectStarted(t, s)
	check(t, e, debugger.ErrNotStarted)
	require.NoError(t, e.Start(debugger.StartOptions{}))

	// While it runs.
	s.WaitTicks(10)
	check(t, e, nil)

	// While a pause is on its way, which is not yet a stop: after one the calls work, and
	// after the resume they do not.
	require.NoError(t, e.Pause())
	engineExpectStopped(t, s, debugger.StopPause, 1, false)
	_, _, err := e.Frames(1, 0, 0)
	require.NoError(t, err)
	require.NoError(t, e.Continue())
	dbgtest.Expect[debugger.Continued](s)
	check(t, e, nil)

	// After the program has ended.
	require.NoError(t, e.Terminate())
	require.ErrorIs(t, s.WaitExit(), debugger.ErrTerminated)
	check(t, e, debugger.ErrExited)
}

// A program that has not started at all, which the VM has not been told to run.
func TestDataViewBeforeTheVMRuns(t *testing.T) {
	s := dbgtest.New(t, engineBusyProgram, dbgtest.NoRun())
	for name, err := range varsCalls(s.Engine(), 1, 1) {
		require.ErrorIs(t, err, debugger.ErrNotStopped, name)
		require.ErrorIs(t, err, debugger.ErrNotStarted, name)
	}
}

// The calls of the data view can be made from the handler of the engine's events,
// which runs on a goroutine of its own, as the DAP layer does when it answers a
// stopped event.
func TestDataViewFromTheEventHandler(t *testing.T) {
	src := `
import "dbg"

func main() {
	var xs = [1, 2, 3]
	dbg.pause()
	dbg.tick()
}
`
	type result struct {
		frames []string
		locals []string
		err    error
	}
	results := make(chan result, 1)
	holder := &varsEngine{}
	env := varsLaunchWith(t, map[string]string{dbgtest.MainFile: src}, holder,
		dbgtest.WithEventHandler(func(ev debugger.Event) {
			stopped, ok := ev.(debugger.Stopped)
			if !ok {
				return
			}
			var res result
			defer func() { results <- res }()
			e := holder.p.Load()
			frames, _, err := e.Frames(stopped.CoroutineID, 0, 0)
			if err != nil {
				res.err = err
				return
			}
			for _, f := range frames {
				res.frames = append(res.frames, f.Name)
			}
			scopes, err := e.Scopes(frames[0].ID)
			if err != nil {
				res.err = err
				return
			}
			vars, err := e.Children(scopes[0].Handle, 0, 0)
			if err != nil {
				res.err = err
				return
			}
			for _, v := range vars {
				res.locals = append(res.locals, v.Name+"="+v.Value)
			}
		}))
	res := <-results
	require.NoError(t, res.err)
	require.Equal(t, []string{"main", "<program>"}, res.frames)
	require.Equal(t, []string{"xs=list(3) [1, 2, 3]"}, res.locals)
	env.waitStopped()
	env.finish()
}

// Code that runs in a stop already cannot use the data view's calls, which wait for a
// stop: they say so.
func TestDataViewIsNotReentrant(t *testing.T) {
	src := `
import "dbg"

func main() {
	dbg.pause()
	dbg.tick()
}
`
	env := varsStart(t, src)
	var errs []error
	require.NoError(t, env.e.WhileStopped(func(debugger.StopInfo) {
		_, _, err := env.e.Frames(env.co, 0, 0)
		errs = append(errs, err)
		_, err = env.e.Scopes(1)
		errs = append(errs, err)
		_, err = env.e.Children(1, 0, 0)
		errs = append(errs, err)
		_, err = env.e.SetChild(1, "x", nil)
		errs = append(errs, err)
	}))
	require.Len(t, errs, 4)
	for _, err := range errs {
		require.ErrorIs(t, err, debugger.ErrReentrant)
	}
	env.finish()
}

// Many goroutines can use the data view during one stop: each call is a function
// of the stop's queue, run one at a time, so they share the table of handles
// safely, which the race detector checks, and each gets the answers of a program
// that does not move.
func TestDataViewConcurrently(t *testing.T) {
	src := `
import "dbg"

var g = 1

func inner(a) {
	var xs = [1, 2, 3]
	var m = {k: xs}
	var fn = func() { return a + xs[0] }
	dbg.pause()
	dbg.tick()
	return fn()
}

func main() {
	inner(5)
}
`
	env := varsStart(t, src)
	baseline := map[string][]string{}
	for _, frame := range env.frames() {
		for _, kind := range []debugger.ScopeKind{
			debugger.ScopeLocals, debugger.ScopeCaptures, debugger.ScopeGlobals,
			debugger.ScopeILStack, debugger.ScopeRegisters,
		} {
			key := frame.Name + "/" + kind.String()
			for _, v := range env.vars(frame, kind) {
				baseline[key] = append(baseline[key], v.Name+"="+v.Value)
			}
		}
	}

	const workers, rounds = 12, 40
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for range workers {
		wg.Go(func() {
			for range rounds {
				frames, total, err := env.e.Frames(env.co, 0, 0)
				if err != nil || total != len(frames) {
					errs <- err
					return
				}
				for _, frame := range frames {
					scopes, err := env.e.Scopes(frame.ID)
					if err != nil {
						errs <- err
						return
					}
					for _, sc := range scopes {
						vars, err := env.e.Children(sc.Handle, 0, 0)
						if err != nil {
							errs <- err
							return
						}
						var got []string
						for _, v := range vars {
							got = append(got, v.Name+"="+v.Value)
							if v.Handle != 0 {
								_, err = env.e.Children(v.Handle, 0, 0)
								if err != nil {
									errs <- err
									return
								}
							}
						}
						key := frame.Name + "/" + sc.Kind.String()
						if len(got) != len(baseline[key]) {
							errs <- &varsMismatch{key: key}
							return
						}
						for i := range got {
							if got[i] != baseline[key][i] {
								errs <- &varsMismatch{key: key}
								return
							}
						}
					}
				}
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	env.finish()
}

// varsMismatch is the error of a goroutine that saw something different from the
// others.
type varsMismatch struct{ key string }

func (m *varsMismatch) Error() string { return "different variables in " + m.key }

// The same thing asked for twice in one stop has the same handle, and a value that
// the debugger has replaced is a new one: the handle that was given for the old value
// still stands for the old value.
func TestHandlesAreStableWithinAStop(t *testing.T) {
	src := `
import "dbg"

func main() {
	var xs = [[1], [2, 3]]
	var m = {a: [4]}
	var cl = func() { return xs }
	dbg.pause()
	dbg.tick()
}
`
	env := varsStart(t, src)
	frame := env.top()

	// Scopes: the same handles.
	first, err := env.e.Scopes(frame.ID)
	require.NoError(t, err)
	again, err := env.e.Scopes(frame.ID)
	require.NoError(t, err)
	require.Equal(t, first, again)

	// Children: the same handles for the same values.
	locals := env.children(first[0].Handle)
	locals2 := env.children(first[0].Handle)
	require.Equal(t, locals, locals2)
	xs := varsFind(t, locals, "xs")
	elems := env.children(xs.Handle)
	require.Equal(t, elems, env.children(xs.Handle))
	cl := varsFind(t, locals, "cl")
	require.Equal(t, env.children(cl.Handle), env.children(cl.Handle))

	// Every handle is its own: no two of the collections are one.
	seen := map[debugger.Handle]string{}
	for _, v := range append(append(append([]debugger.Variable{}, locals...), elems...), env.children(cl.Handle)...) {
		if v.Handle == 0 {
			continue
		}
		other, dup := seen[v.Handle]
		require.False(t, dup, "%s and %s have one handle", v.Name, other)
		seen[v.Handle] = v.Name
	}

	// A new value in a place is a new handle: the old one is still good, for the old
	// value, which it holds.
	old := varsFind(t, elems, "[0]")
	require.Equal(t, "list(1) [1]", old.Value)
	replaced, err := env.e.SetChild(xs.Handle, "[0]", varsList(varsStr("new")))
	require.NoError(t, err)
	require.NotEqual(t, old.Handle, replaced.Handle)
	require.Equal(t, `list(1) ["new"]`, replaced.Value)
	require.Equal(t, replaced.Handle, varsFind(t, env.children(xs.Handle), "[0]").Handle)
	require.Equal(t, []string{"[0]"}, varsNames(env.children(old.Handle)))
	require.Equal(t, "1", env.children(old.Handle)[0].Value)

	// The same value assigned again keeps its handle.
	same := vm.Value(varsList(varsInt(7)))
	one, err := env.e.SetChild(xs.Handle, "[1]", same)
	require.NoError(t, err)
	two, err := env.e.SetChild(xs.Handle, "[1]", same)
	require.NoError(t, err)
	require.Equal(t, one.Handle, two.Handle)
	env.finish()
}
