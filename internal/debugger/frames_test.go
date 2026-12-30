package debugger_test

import (
	"runtime"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// The frames of a stopped coroutine carry the names the user knows, the position of
// the instruction, and its address.
func TestFramesNamesAndPositions(t *testing.T) {
	src := `
import "dbg"

func inner(n) {
	dbg.pause()
	dbg.tick()
	return n
}

func lambdaCaller() {
	var fn = func(k) { return inner(k) }
	return fn(1)
}

func main() {
	lambdaCaller()
}
`
	env := varsStart(t, src)
	frames := env.frames()
	require.Equal(t, []string{"inner", "<lambda>", "lambdaCaller", "main", "<program>"},
		varsFrameNames(frames))

	for i, f := range frames {
		require.Equal(t, i, f.Index)
		require.Equal(t, env.co, f.CoroutineID)
		require.Positive(t, int(f.ID))
		require.False(t, f.Native)
		require.NotNil(t, f.Fn)
	}

	// The innermost frame is at the instruction after the call of dbg.pause, which
	// starts the next statement, so it has a column too. The others are at their
	// calls, which are inside a statement.
	require.Equal(t, dbgtest.MainFile, frames[0].File)
	require.Equal(t, varsLine(t, src, "dbg.tick()"), frames[0].Line)
	require.Equal(t, 2, frames[0].Col, "the statement starts after one tab")
	require.Equal(t, varsLine(t, src, "return inner(k)"), frames[1].Line)
	require.Zero(t, frames[1].Col)
	require.Equal(t, varsLine(t, src, "return fn(1)"), frames[2].Line)
	require.Equal(t, varsLine(t, src, "\tlambdaCaller()"), frames[3].Line)

	// $main is synthesized: it has no position.
	require.Empty(t, frames[4].File)
	require.Zero(t, frames[4].Line)

	// The instruction pointer and the address are those of the inspection API and
	// of the program index.
	require.NoError(t, env.e.WhileStopped(func(debugger.StopInfo) {
		co, ok := env.s.VM().DebugCurrentCoroutine()
		require.True(t, ok)
		for i, f := range frames {
			df, err := co.Frame(i)
			require.NoError(t, err)
			info, err := df.Info()
			require.NoError(t, err)
			require.Equal(t, info.IP, f.IP)
			require.Same(t, info.Fn, f.Fn)
			addr, err := env.e.Index().Addr(info.Fn, info.IP)
			require.NoError(t, err)
			require.Equal(t, addr, f.Addr)
		}
	}))

	env.finish()
}

// The initializer of a package is named <init> for the main package and by its
// package otherwise, and $main is <program>.
func TestFramesInitializerNames(t *testing.T) {
	mainSrc := `
import "dbg"
import "//dep"

func main() {
	dbg.tick()
	print(dep.get())
}
`
	depSrc := `
import "dbg"

func compute() {
	dbg.pause()
	dbg.tick()
	return 42
}

var value = compute()

func get() {
	return value
}
`
	env := varsStartFiles(t, map[string]string{
		dbgtest.MainFile: mainSrc,
		"dep/a.b3":       depSrc,
	})
	frames := env.frames()
	names := varsFrameNames(frames)
	require.Equal(t, []string{"compute", "<init main/dep>", "<init>", "<program>"}, names,
		"the initializer of the dependency is named by its package, the main package's is not")
	require.Equal(t, "dep/a.b3", frames[0].File)
	require.Equal(t, "dep/a.b3", frames[1].File, "the line of the initializer that calls compute")
	env.finish()
}

// A script without a main is wrapped in a synthesized main, and its functions are
// closures of it: they are named by their names.
func TestFramesSimpleScript(t *testing.T) {
	src := `
import "dbg"

func helper(x) {
	dbg.pause()
	dbg.tick()
}

helper(1)
`
	env := varsStart(t, src)
	require.Equal(t, []string{"helper", "main", "<program>"}, varsFrameNames(env.frames()))
	env.finish()
}

// A frame is listed in pages, with the total of the stack, and the same frame has
// the same id every time.
func TestFramesPaging(t *testing.T) {
	src := `
import "dbg"

func rec(n) {
	if n == 0 {
		dbg.pause()
		dbg.tick()
		return 0
	}
	return rec(n - 1) + 1
}

func main() {
	rec(25)
}
`
	env := varsStart(t, src)
	all, total, err := env.e.Frames(env.co, 0, 0)
	require.NoError(t, err)
	require.Equal(t, 28, total, "26 calls of rec, main, $main")
	require.Len(t, all, 28)

	// Pages cover the stack, in order, and the total is that of the stack whatever the
	// page.
	var paged []debugger.Frame
	for start := 0; start < total; start += 10 {
		page, pageTotal, err := env.e.Frames(env.co, start, 10)
		require.NoError(t, err)
		require.Equal(t, total, pageTotal)
		require.LessOrEqual(t, len(page), 10)
		paged = append(paged, page...)
	}
	require.Equal(t, all, paged)
	for i, f := range all {
		require.Equal(t, i, f.Index)
	}

	// The frames of a second request are the same frames, with the same ids; the ids
	// are all different.
	again, _, err := env.e.Frames(env.co, 0, 0)
	require.NoError(t, err)
	require.Equal(t, all, again)
	ids := map[debugger.FrameID]bool{}
	for _, f := range all {
		require.False(t, ids[f.ID], "frame id %d is used twice", f.ID)
		ids[f.ID] = true
	}

	// The edges: a page that starts past the end is empty, a negative start is 0.
	page, pageTotal, err := env.e.Frames(env.co, total, 10)
	require.NoError(t, err)
	require.Empty(t, page)
	require.Equal(t, total, pageTotal)
	page, _, err = env.e.Frames(env.co, total+100, 10)
	require.NoError(t, err)
	require.Empty(t, page)
	page, _, err = env.e.Frames(env.co, -5, 3)
	require.NoError(t, err)
	require.Equal(t, all[:3], page)
	page, _, err = env.e.Frames(env.co, 26, 100)
	require.NoError(t, err)
	require.Equal(t, all[26:], page)

	env.finish()
}

// The frames of any live coroutine can be listed, not only the one that stopped:
// a coroutine that is blocked in a native function has it as its innermost frame.
func TestFramesOfOtherCoroutines(t *testing.T) {
	src := `
import "co"
import "dbg"

func blocker(tag) {
	dbg.block(tag)
	dbg.tick()
}

func main() {
	co.start(func() { blocker("one") })
	dbg.block("main")
	dbg.tick()
}
`
	env := varsLaunch(t, src)
	// Both coroutines block, and the main one is released to pause.
	env.s.WaitBlocked(2)
	require.NoError(t, env.e.Pause())
	stopped := env.waitStopped()
	require.True(t, stopped.Idle)

	var found []uint32
	require.NoError(t, env.e.WhileStopped(func(debugger.StopInfo) {
		for _, c := range env.s.VM().DebugCoroutines() {
			found = append(found, c.ID())
		}
	}))
	require.Equal(t, []uint32{1, 2}, found)

	main := env.framesOf(1)
	require.Equal(t, []string{"dbg.block", "main", "<program>"}, varsFrameNames(main))
	other := env.framesOf(2)
	require.Equal(t, []string{"dbg.block", "blocker", "<lambda>"}, varsFrameNames(other))
	require.Equal(t, uint32(2), other[0].CoroutineID)

	// The frame of another coroutine has scopes like any other.
	locals := env.vars(other[1], debugger.ScopeLocals)
	require.Equal(t, map[string]string{"tag": `"one"`}, varsValues(locals))

	// The ids do not collide between coroutines.
	ids := map[debugger.FrameID]bool{}
	for _, f := range append(main, other...) {
		require.False(t, ids[f.ID])
		ids[f.ID] = true
	}

	_, _, err := env.e.Frames(99, 0, 0)
	require.ErrorIs(t, err, debugger.ErrNoSuchCoroutine)
	_, _, err = env.e.Frames(0, 0, 0)
	require.ErrorIs(t, err, debugger.ErrNoSuchCoroutine)

	// A coroutine that was blocked becomes ready, while the world is stopped, when its
	// native function returns: it still has its frames, which are the same.
	env.s.Unblock()
	ready := false
	for range 1000000 {
		require.NoError(t, env.e.WhileStopped(func(debugger.StopInfo) {
			for _, c := range env.s.VM().DebugCoroutines() {
				if c.ID() == 2 {
					ready = c.Info().State == vm.CoroutineReady
				}
			}
		}))
		if ready {
			break
		}
		runtime.Gosched()
	}
	require.True(t, ready, "the coroutine became ready")
	require.Equal(t, other, env.framesOf(2))
	require.Equal(t, main, env.framesOf(1))

	env.finish()
}

// An idle stop reports a blocked coroutine: its innermost frame is the native
// function, which has no instruction and no position, and the frame below is the
// caller, at the call.
func TestFramesIdleStopNativeFrame(t *testing.T) {
	src := `
import "dbg"

func waits(a) {
	var local = a * 2
	dbg.block(local, "text")
	dbg.tick()
}

func main() {
	waits(21)
}
`
	env := varsLaunch(t, src)
	env.pauseWhenBlocked(1)

	frames := env.frames()
	require.Equal(t, []string{"dbg.block", "waits", "main", "<program>"}, varsFrameNames(frames))

	native := frames[0]
	require.True(t, native.Native)
	require.Nil(t, native.Fn)
	require.Equal(t, -1, native.IP)
	require.Zero(t, native.Addr)
	require.Empty(t, native.File)
	require.Zero(t, native.Line)
	require.Zero(t, native.Col)

	caller := frames[1]
	require.False(t, caller.Native)
	require.Equal(t, varsLine(t, src, "dbg.block(local"), caller.Line, "the line of the call")
	require.GreaterOrEqual(t, caller.IP, 0)
	require.NotZero(t, caller.Addr)

	env.s.Unblock()
	env.finish()
}

// A native function is named by the name its package exports it under, qualified by
// the package unless it is in $global, and by the name of its Go function when no
// package exports it.
func TestFramesNativeNames(t *testing.T) {
	src := `
import "dbg"

func main() {
	var xs = [1]
	do(xs, func(x) {
		dbg.pause()
		dbg.tick()
	})
}
`
	env := varsStart(t, src)
	require.Equal(t, []string{"<lambda>", "do", "main", "<program>"}, varsFrameNames(env.frames()))
	env.finish()

	// A function that no package exports: a native function the program is handed.
	src = `
import "dbg"

func target() {
	dbg.pause()
	dbg.tick()
}

func main() {
	var f = dbg.mkcall()
	f(target)
}
`
	env = varsLaunch(t, src, dbgtest.WithNative("mkcall", func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
		return []vm.Value{vm.NewNativeFn(varsUnexportedNative)}, nil
	}))
	env.waitStopped()
	frames := env.frames()
	goName := vm.NewNativeFn(varsUnexportedNative).Name()
	require.Equal(t, "debugger_test.varsUnexportedNative", goName)
	require.Equal(t, []string{"target", goName, "main", "<program>"}, varsFrameNames(frames))
	require.True(t, frames[1].Native)
	env.finish()
}

// The frame of the call of a type has the text of the type.
func TestFramesNameOfATypeCall(t *testing.T) {
	const src = `
import "error"

func main() {
	error.IO(1)
}
`
	s := errbpStart(t, src, false, debugger.FilterRuntime)
	errbpNextStop(t, s)

	frames, _, err := s.Engine().Frames(1, 0, 0)
	require.NoError(t, err)
	require.Equal(t, []string{"error.IO", "main", "<program>"}, varsFrameNames(frames))
}

// varsUnexportedNative is a native function that is a value and no package exports:
// it calls its first argument with the rest.
func varsUnexportedNative(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
	return m.Call(args[0], args[1:], nret)
}

// The data view works at the stop at entry too: the program has run nothing yet, so
// the innermost frame is at the first statement of main, a statement start with a
// column, and nothing is in scope.
func TestFramesAtTheEntryStop(t *testing.T) {
	src := `
func main() {
	var x = 1
	print(x)
}
`
	s := dbgtest.New(t, src, dbgtest.WaitForStart())
	e := s.Engine()
	engineExpectStarted(t, s)
	require.NoError(t, e.Start(debugger.StartOptions{StopOnEntry: true}))
	engineExpectStopped(t, s, debugger.StopEntry, 1, false)

	frames, total, err := e.Frames(1, 0, 0)
	require.NoError(t, err)
	require.Equal(t, 2, total)
	require.Equal(t, []string{"main", "<program>"}, varsFrameNames(frames))
	require.Equal(t, varsLine(t, src, "var x = 1"), frames[0].Line)
	require.Equal(t, 2, frames[0].Col)

	scopes, err := e.Scopes(frames[0].ID)
	require.NoError(t, err)
	locals, err := e.Children(scopes[0].Handle, 0, 0)
	require.NoError(t, err)
	require.Empty(t, locals, "x is declared by this statement, which has not run")

	require.NoError(t, e.Continue())
	require.Equal(t, debugger.Continued{CoroutineID: 1}, dbgtest.Expect[debugger.Continued](s))
	_, err = e.Children(scopes[0].Handle, 0, 0)
	require.ErrorIs(t, err, debugger.ErrNotStopped, "the stop is over")
	require.NoError(t, s.WaitExit())
}
