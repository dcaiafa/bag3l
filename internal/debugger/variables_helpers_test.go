package debugger_test

import (
	"strings"
	"sync/atomic"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// The tests of the data view (frames, scopes, variables, handles) look at a
// program that is stopped at a place they know. They stop it without breakpoints,
// which this task does not have, in three ways:
//
//   - dbg.pause() is a native, added by varsStart, that asks the engine to pause
//     and returns. The VM then stops before the next instruction, so the
//     innermost frame is the caller of dbg.pause(), at the instruction after the
//     call. The stop is a parked one: the fiber's goroutine owns it. A test that
//     wants a local in scope at the stop puts a statement after the call, since a
//     call that ends its block is followed by an instruction that is outside it.
//   - dbg.callp(f, args...) pauses and then calls f, so the stop is before the
//     first instruction of f, which has not run its prologue yet. The frame below
//     is the native callp, and the one below that the caller.
//   - dbg.block() (dbgtest) blocks the coroutine, and Pause makes an idle stop
//     where the innermost frame is the native function, and the one below it the
//     caller, at its call instruction. varsEnv.pauseWhenBlocked does it.
//
// Every helper is prefixed vars.

// varsEnv is a program stopped by varsStart.
type varsEnv struct {
	t *testing.T
	s *dbgtest.Session
	e *debugger.Engine

	// co is the coroutine of the last stop.
	co uint32
}

// varsStart runs src, which imports "dbg", to its first dbg.pause(), and returns
// the stopped program. The session is closed, and checked for leaks, when the test
// ends. Other natives for the program come as options.
func varsStart(t *testing.T, src string, opts ...dbgtest.Option) *varsEnv {
	t.Helper()
	env := varsLaunch(t, src, opts...)
	env.waitStopped()
	return env
}

// varsStartFiles is varsStart for a program of several files: dbgtest.MainFile is
// the main one.
func varsStartFiles(t *testing.T, files map[string]string, opts ...dbgtest.Option) *varsEnv {
	t.Helper()
	env := varsLaunchFiles(t, files, opts...)
	env.waitStopped()
	return env
}

// varsLaunch is varsStart without the wait for the first stop: the program is
// running.
func varsLaunch(t *testing.T, src string, opts ...dbgtest.Option) *varsEnv {
	t.Helper()
	return varsLaunchFiles(t, map[string]string{dbgtest.MainFile: src}, opts...)
}

// varsLaunchFiles is varsLaunch for a program of several files.
func varsLaunchFiles(t *testing.T, files map[string]string, opts ...dbgtest.Option) *varsEnv {
	t.Helper()
	return varsLaunchWith(t, files, &varsEngine{}, opts...)
}

// varsEngine holds the engine of a session for the natives of a test that need it:
// the program is created before the engine, and runs only after the holder has it.
type varsEngine struct {
	p atomic.Pointer[debugger.Engine]
}

// Pause asks the engine to pause, if it is there. An error means that the program
// is being terminated or has ended, and there is nothing to stop.
func (h *varsEngine) Pause() {
	e := h.p.Load()
	if e != nil {
		_ = e.Pause()
	}
}

// varsLaunchWith is varsLaunchFiles for natives that use the holder, which gets the
// engine before the program starts.
func varsLaunchWith(t *testing.T, files map[string]string, h *varsEngine, opts ...dbgtest.Option) *varsEnv {
	t.Helper()
	pause := dbgtest.WithNative("pause", func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
		h.Pause()
		return nil, nil
	})
	// callp pauses and then calls its first argument with the rest, so that the stop
	// is at the first instruction of the function that is called, before its
	// prologue.
	callp := dbgtest.WithNative("callp", func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
		h.Pause()
		return m.Call(args[0], args[1:], nret)
	})
	all := append([]dbgtest.Option{dbgtest.WaitForStart(), pause, callp}, opts...)
	s := dbgtest.NewFiles(t, files, all...)
	h.p.Store(s.Engine())

	// The program is parked at the start gate until Start, so the natives find the
	// engine.
	require.NoError(t, s.Engine().Start(debugger.StartOptions{}))
	return &varsEnv{t: t, s: s, e: s.Engine()}
}

// waitStopped waits for the next Stopped event, skipping the events of coroutines
// starting and exiting, and records the coroutine.
func (v *varsEnv) waitStopped() debugger.Stopped {
	v.t.Helper()
	for {
		ev := v.s.NextEvent(0)
		stopped, ok := ev.(debugger.Stopped)
		if ok {
			v.co = stopped.CoroutineID
			return stopped
		}
		switch ev.(type) {
		case debugger.CoroutineStarted, debugger.CoroutineExited, debugger.Continued:
		default:
			v.t.Fatalf("waiting for a stop, got %v; events: %v", ev, v.s.Events())
		}
	}
}

// resume continues the program and waits for the next stop.
func (v *varsEnv) resume() debugger.Stopped {
	v.t.Helper()
	require.NoError(v.t, v.e.Continue())
	return v.waitStopped()
}

// finish continues the program and waits for it to end.
func (v *varsEnv) finish() {
	v.t.Helper()
	require.NoError(v.t, v.e.Continue())
	require.NoError(v.t, v.s.WaitExit())
}

// frames returns every frame of the coroutine of the stop.
func (v *varsEnv) frames() []debugger.Frame {
	v.t.Helper()
	return v.framesOf(v.co)
}

// framesOf returns every frame of a coroutine.
func (v *varsEnv) framesOf(co uint32) []debugger.Frame {
	v.t.Helper()
	frames, total, err := v.e.Frames(co, 0, 0)
	require.NoError(v.t, err)
	require.Len(v.t, frames, total)
	return frames
}

// top returns the innermost frame of the coroutine of the stop.
func (v *varsEnv) top() debugger.Frame {
	v.t.Helper()
	return v.frames()[0]
}

// frameNamed returns the first frame of the coroutine of the stop with the name.
func (v *varsEnv) frameNamed(name string) debugger.Frame {
	v.t.Helper()
	for _, f := range v.frames() {
		if f.Name == name {
			return f
		}
	}
	v.t.Fatalf("no frame named %q in %v", name, varsFrameNames(v.frames()))
	return debugger.Frame{}
}

// varsFrameNames lists the names of frames, innermost first.
func varsFrameNames(frames []debugger.Frame) []string {
	names := make([]string, len(frames))
	for i, f := range frames {
		names[i] = f.Name
	}
	return names
}

// scope returns the scope of a frame of that kind.
func (v *varsEnv) scope(frame debugger.Frame, kind debugger.ScopeKind) debugger.Scope {
	v.t.Helper()
	scopes, err := v.e.Scopes(frame.ID)
	require.NoError(v.t, err)
	for _, sc := range scopes {
		if sc.Kind == kind {
			return sc
		}
	}
	v.t.Fatalf("frame %q has no %v scope: %v", frame.Name, kind, scopes)
	return debugger.Scope{}
}

// vars returns the variables of a scope of a frame.
func (v *varsEnv) vars(frame debugger.Frame, kind debugger.ScopeKind) []debugger.Variable {
	v.t.Helper()
	sc := v.scope(frame, kind)
	return v.children(sc.Handle)
}

// children returns all the children of a handle.
func (v *varsEnv) children(h debugger.Handle) []debugger.Variable {
	v.t.Helper()
	vars, err := v.e.Children(h, 0, 0)
	require.NoError(v.t, err)
	return vars
}

// locals returns the Locals scope of the innermost frame of the stop.
func (v *varsEnv) locals() []debugger.Variable {
	v.t.Helper()
	return v.vars(v.top(), debugger.ScopeLocals)
}

// local returns the variable of the Locals scope of the innermost frame of the stop
// that has the name.
func (v *varsEnv) local(name string) debugger.Variable {
	v.t.Helper()
	return varsFind(v.t, v.locals(), name)
}

// child returns the child of a variable that has the name.
func (v *varsEnv) child(parent debugger.Variable, name string) debugger.Variable {
	v.t.Helper()
	require.NotZero(v.t, parent.Handle, "%s has no children", parent.Name)
	return varsFind(v.t, v.children(parent.Handle), name)
}

// varsFind returns the variable called name.
func varsFind(t *testing.T, vars []debugger.Variable, name string) debugger.Variable {
	t.Helper()
	for _, vr := range vars {
		if vr.Name == name {
			return vr
		}
	}
	t.Fatalf("no variable %q in %v", name, varsNames(vars))
	return debugger.Variable{}
}

// varsNames lists the names of variables, in order.
func varsNames(vars []debugger.Variable) []string {
	names := make([]string, len(vars))
	for i, vr := range vars {
		names[i] = vr.Name
	}
	return names
}

// varsValues maps the names of variables to their summaries.
func varsValues(vars []debugger.Variable) map[string]string {
	values := make(map[string]string, len(vars))
	for _, vr := range vars {
		values[vr.Name] = vr.Value
	}
	return values
}

// pauseWhenBlocked waits for n coroutines to be blocked in dbg.block(), pauses
// the program, and waits for the stop, which is an idle one.
func (v *varsEnv) pauseWhenBlocked(n int) debugger.Stopped {
	v.t.Helper()
	v.s.WaitBlocked(n)
	require.NoError(v.t, v.e.Pause())
	stopped := v.waitStopped()
	require.True(v.t, stopped.Idle, "the stop is an idle one")
	return stopped
}

// varsLine returns the 1-based line of src that contains text, which must be in it
// once.
func varsLine(t *testing.T, src, text string) int {
	t.Helper()
	require.Equal(t, 1, strings.Count(src, text), "%q must be in the program once", text)
	return strings.Count(src[:strings.Index(src, text)], "\n") + 1
}

// varsInt returns a vm.Value for an int.
func varsInt(n int64) vm.Value { return vm.NewInt(n) }

// varsStr returns a vm.Value for a string.
func varsStr(s string) vm.Value { return vm.NewString(s) }
