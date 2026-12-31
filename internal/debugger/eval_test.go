package debugger_test

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dcaiafa/bag3l/internal/compiler"
	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The variables of every kind that an expression can name, read and written from the
// frame that the program is stopped in and from the frame below it: a parameter and a
// local that are not lifted, a parameter and a local that are, a capture, a global.
// The program sees the writes when it goes on.
func TestEvaluateReadsAndWritesVariablesOfEveryKind(t *testing.T) {
	src := `
import "dbg"

var G = 100

func work(p, q) {
	var plain = p + 1
	var boxed = p + 2
	var bump = func(r) {
		var inner = r * 2
		dbg.pause()
		dbg.tick()
		boxed = boxed + inner + q
	}
	bump(q * 10)
	print("work", p, q, plain, boxed, G)
}

func main() {
	work(1, 2)
}
`
	env := varsStart(t, src)
	frames := env.frames()
	require.Equal(t, []string{"<lambda>", "work", "main", "<program>"}, varsFrameNames(frames))
	top, lower := frames[0], frames[1]

	// In the lambda that bump is: a parameter and a local that are not lifted, two
	// captures (boxed and q are lifted in work) and a global.
	inBump := "[r, inner, boxed, q, G]"
	require.Equal(t, "list(5) [20, 40, 3, 2, 100]", evalShow(t, env, top, inBump))
	evalAssign(t, env, top, "r", "r + 1")
	evalAssign(t, env, top, "inner", "inner + 1")
	evalAssign(t, env, top, "boxed", "boxed * 10")
	evalAssign(t, env, top, "q", "q + 5")
	evalAssign(t, env, top, "G", "G + 1")
	require.Equal(t, "list(5) [21, 41, 30, 7, 101]", evalShow(t, env, top, inBump))
	require.Equal(t, "21", env.local("r").Value, "the scope shows what was written")

	// In work, which is a lower frame: a parameter and a local that are not lifted, and
	// a parameter and a local that are. The captures that bump shares with it were
	// changed from bump.
	inWork := "[p, q, plain, boxed, G]"
	require.Equal(t, "list(5) [1, 7, 2, 30, 101]", evalShow(t, env, lower, inWork))
	evalAssign(t, env, lower, "p", "p + 100")
	evalAssign(t, env, lower, "plain", "plain + 100")
	evalAssign(t, env, lower, "boxed", "boxed + 1")
	evalAssign(t, env, lower, "q", "q + 1")
	evalAssign(t, env, lower, "G", "G + 1")
	require.Equal(t, "list(5) [101, 8, 102, 31, 102]", evalShow(t, env, lower, inWork))
	require.Equal(t, "list(5) [21, 41, 31, 8, 102]", evalShow(t, env, top, inBump))

	// bump goes on with inner = 41 and q = 8, and boxed = 31 + 41 + 8.
	env.finish()
	require.Equal(t, "work 101 8 102 80 102\n", env.s.Output())
}

// A frame below a native frame (the lambda is called by `do`), the frame of the native
// function itself, which has no variables, no frame at all, and a coroutine that is
// blocked in a native function: all of them are scopes, and the writes reach the
// program.
func TestEvaluateBelowANativeFrameAndInABlockedCoroutine(t *testing.T) {
	src := `
import "co"
import "dbg"

var G = 100

func worker(n) {
	var local = n + 1
	var held = n + 2
	var peek = func() { return held }
	dbg.block()
	print("worker", n, local, held, peek())
}

func main() {
	var before = 5
	var shared = 6
	var look = func() { return shared }
	co.start(func() { worker(10) })
	do([1], func(x) {
		dbg.pause()
		dbg.tick()
	})
	print("main", before, shared, look(), G)
}
`
	env := varsLaunch(t, src)
	env.s.WaitBlocked(1)
	env.waitStopped()

	frames := env.frames()
	require.Equal(t, []string{"<lambda>", "do", "main", "<program>"}, varsFrameNames(frames))
	native, below := frames[1], frames[2]

	// main is below the native function: a local that is not lifted and one that is.
	require.Equal(t, "list(3) [5, 6, 100]", evalShow(t, env, below, "[before, shared, G]"))
	evalAssign(t, env, below, "before", "before + 1")
	evalAssign(t, env, below, "shared", "shared + 1")
	require.Equal(t, "list(3) [6, 7, 100]", evalShow(t, env, below, "[before, shared, G]"))

	// The frame of the native function has arguments, and no variable a name can mean:
	// the scope is the package of the program, as it is for no frame at all.
	require.Equal(t, "100", evalShow(t, env, native, "G"))
	require.ErrorAs(t, evalFails(t, env, native, "before"), new(*compiler.EvalError))
	got, err := env.e.Evaluate(context.Background(), 0, "G + 1", debugger.EvalRepl)
	require.NoError(t, err)
	require.Equal(t, "101", got.Value)

	// The coroutine that is blocked, in the frame of worker, which called the native
	// function that it is blocked in.
	other := env.framesOf(2)
	require.Equal(t, []string{"dbg.block", "worker", "<lambda>"}, varsFrameNames(other))
	worker := other[1]
	require.Equal(t, "list(4) [10, 11, 12, 100]", evalShow(t, env, worker, "[n, local, held, G]"))
	evalAssign(t, env, worker, "n", "n + 100")
	evalAssign(t, env, worker, "local", "local + 100")
	evalAssign(t, env, worker, "held", "held + 100")
	require.Equal(t, "list(3) [110, 111, 112]", evalShow(t, env, worker, "[n, local, held]"))
	require.Equal(t, "100", evalShow(t, env, other[0], "G"))

	env.s.Unblock()
	env.finish()
	require.ElementsMatch(t,
		[]string{"main 6 7 7 100", "worker 110 111 112 112"},
		strings.Split(strings.TrimSpace(env.s.Output()), "\n"))
}

// A generator that is suspended is a scope too, though no frame id names its frame (it is
// on no call stack): its locals are on its own stack, its parameter is a capture, and a
// local whose declaration has not run is not there. Writes reach the generator. An
// expression that resumes it leaves the copies stale, and they are not written back
// (spec 11.2 step 2).
func TestEvaluateInASuspendedGenerator(t *testing.T) {
	src := `
import "dbg"

var g = nil

func gen(a) {
	var local = 1
	yield a + local
	local = local + 1
	var later = 10
	yield a + local + later
}

func take(it) {
	var v, ok = next(it)
	return v
}

func main() {
	g = gen(70)
	next(g)
	dbg.pause()
	dbg.tick()
	print(next(g))
}
`
	env := varsStart(t, src)
	ctx := context.Background()

	// The function runs in the stop, on a goroutine that a failed require would end:
	// it asserts, which only fails the test.
	err := env.e.WhileStopped(func(debugger.StopInfo) {
		pkg := env.s.Program().MainPackage()
		var global vm.Value
		for _, gl := range pkg.DebugInfo().Globals {
			if gl.Name == "g" {
				var err error
				global, err = pkg.DebugGlobal(gl.Index)
				assert.NoError(t, err)
			}
		}
		it, ok := global.(*vm.ILIterator)
		if !assert.True(t, ok, "g is %T", global) {
			return
		}

		show := func(text string) string {
			v, err := env.e.EvaluateInGeneratorForTest(ctx, it, text)
			assert.NoError(t, err, text)
			return debugger.Summary(v, debugger.ValueFormat{})
		}

		// It is suspended at its first yield: local is there, and later is not yet.
		assert.Equal(t, "71", show("a + local"))
		_, err := env.e.EvaluateInGeneratorForTest(ctx, it, "later")
		assert.ErrorAs(t, err, new(*compiler.EvalError))

		// A write reaches the generator.
		show("(func() { local = 99; return 0 })()")
		assert.Equal(t, "99", show("local"))

		// An expression that resumes it: the generator goes on to its second yield, with
		// the local that was written, and what the expression copied out is stale.
		assert.Equal(t, "list(2) [99, 180]", show("[local, take(g)]"))
		assert.Equal(t, "list(2) [100, 10]", show("[local, later]"))
	})
	require.NoError(t, err)

	env.finish()
	require.Equal(t, "false\n", env.s.Output(), "the generator has run to its end")
}

// An expression that resumes a generator, and leaves it suspended at the yield it was
// suspended at (a loop yields at one place again and again), makes what it copied out of
// the generator stale too: the copies are not written back, and the program goes on from
// where the expression left the generator.
func TestEvaluateInAGeneratorThatYieldsAtTheSameYieldAgain(t *testing.T) {
	src := `
import "dbg"

var g = nil

func gen() {
	var n = 0
	for i in range(1, 100) {
		n = n + 1
		yield n
	}
}

func take(it) {
	var v, ok = next(it)
	return v
}

func main() {
	g = gen()
	next(g)
	dbg.pause()
	dbg.tick()
	print(take(g))
}
`
	env := varsStart(t, src)
	ctx := context.Background()

	// The function runs in the stop, on a goroutine that a failed require would end: it
	// asserts, which only fails the test.
	err := env.e.WhileStopped(func(debugger.StopInfo) {
		pkg := env.s.Program().MainPackage()
		var global vm.Value
		for _, gl := range pkg.DebugInfo().Globals {
			if gl.Name == "g" {
				var err error
				global, err = pkg.DebugGlobal(gl.Index)
				assert.NoError(t, err)
			}
		}
		it, ok := global.(*vm.ILIterator)
		if !assert.True(t, ok, "g is %T", global) {
			return
		}

		show := func(text string) string {
			v, err := env.e.EvaluateInGeneratorForTest(ctx, it, text)
			assert.NoError(t, err, text)
			return debugger.Summary(v, debugger.ValueFormat{})
		}

		// It is suspended at its yield, after the first value.
		assert.Equal(t, "1", show("n"))

		// The expression resumes it, and it yields at the same place with the second
		// value: n is 2 now, and not the 1 that the expression copied out of it.
		assert.Equal(t, "list(2) [1, 2]", show("[n, take(g)]"))
		assert.Equal(t, "2", show("n"))
	})
	require.NoError(t, err)

	env.finish()
	require.Equal(t, "3\n", env.s.Output(), "the program gets the third value, after the expression's")
}

// The world is idle when every coroutine is blocked in a native function: the stop is
// owned by a goroutine of the engine, not by a coroutine, and the frame of the
// coroutine that is blocked is a scope like any other.
func TestEvaluateInAnIdleWorld(t *testing.T) {
	src := `
import "dbg"

var G = 1

func main() {
	var held = 5
	var peek = func() { return held }
	var plain = 6
	dbg.block()
	print("main", held, plain, peek(), G)
}
`
	env := varsLaunch(t, src)
	env.pauseWhenBlocked(1)
	frames := env.frames()
	require.Equal(t, []string{"dbg.block", "main", "<program>"}, varsFrameNames(frames))
	main := frames[1]

	require.Equal(t, "list(3) [5, 6, 1]", evalShow(t, env, main, "[held, plain, G]"))
	evalAssign(t, env, main, "held", "held + 1")
	evalAssign(t, env, main, "plain", "plain + 1")
	evalAssign(t, env, main, "G", "G + 1")
	require.Equal(t, "list(3) [6, 7, 2]", evalShow(t, env, main, "[held, plain, G]"))

	env.s.Unblock()
	env.finish()
	require.Equal(t, "main 6 7 6 2\n", env.s.Output())
}

// The body of a generator that is running keeps its locals on the stack of the
// generator, its parameters in captures, and the frames below it are on the stack of
// whoever resumed it: all of them can be read and written.
func TestEvaluateInAGeneratorBodyAndBelowIt(t *testing.T) {
	src := `
import "dbg"

func gen(a) {
	var i = 0
	while i < 2 {
		dbg.pause()
		dbg.tick()
		yield i + a
		i = i + 1
	}
}

func main() {
	var mine = 7
	for v in gen(10) {
		print("v", v, mine)
	}
}
`
	env := varsStart(t, src)
	frames := env.frames()
	require.Equal(t, []string{"gen (iterator)", "$next", "main", "<program>"}, varsFrameNames(frames))
	body, below := frames[0], frames[2]

	require.Equal(t, "list(2) [10, 0]", evalShow(t, env, body, "[a, i]"))
	evalAssign(t, env, body, "i", "1")
	evalAssign(t, env, body, "a", "a + 100")
	require.Equal(t, "list(2) [110, 1]", evalShow(t, env, body, "[a, i]"))

	require.Equal(t, "7", evalShow(t, env, below, "mine"))
	evalAssign(t, env, below, "mine", "mine + 1")

	// The loop yields i + a = 111, and ends after i = 2.
	env.finish()
	require.Equal(t, "v 111 8\n", env.s.Output())
}

// A call in an expression runs the program's functions, with the effects they have: the
// output, and the changes to the globals, which are real and stay.
func TestEvaluateACallWithSideEffects(t *testing.T) {
	src := `
import "dbg"

var G = 100

func bump(n) {
	G = G + n
	print("bump", n)
	return G
}

func main() {
	dbg.pause()
	dbg.tick()
	print("main", G)
}
`
	env := varsStart(t, src)
	top := env.top()

	require.Equal(t, "211", evalShow(t, env, top, "bump(5) + bump(1)"))
	require.Equal(t, "bump 5\nbump 1\n", env.s.Output(), "the calls ran, in the stop")
	require.Equal(t, "106", evalShow(t, env, top, "G"))
	require.Equal(t, "106", env.vars(top, debugger.ScopeGlobals)[0].Value)

	env.finish()
	require.Equal(t, "bump 5\nbump 1\nmain 106\n", env.s.Output())
}

// The value of an expression is a variable to the client: a summary, a type, and, for
// a collection, a handle and the counts of its children, which are fetched like those
// of any variable.
func TestEvaluateGivesAVariable(t *testing.T) {
	src := `
import "dbg"

func main() {
	var xs = [10, 20, 30]
	dbg.pause()
	dbg.tick()
	dbg.pause()
	dbg.tick()
	print("xs", xs)
}
`
	env := varsStart(t, src)
	top := env.top()

	three := evalOf(t, env, top, "1 + 2")
	require.Equal(t,
		debugger.Variable{Name: "1 + 2", Value: "3", Type: "Int", Kind: debugger.KindResult}, three)

	list := evalOf(t, env, top, `[1, "two", [3, 4], {k: 5}]`)
	require.Equal(t, `list(4) [1, "two", list(2), map(1)]`, list.Value)
	require.Equal(t, "List", list.Type)
	require.NotZero(t, list.Handle)
	require.Equal(t, 4, list.IndexedCount)
	require.Zero(t, list.NamedCount)
	children := env.children(list.Handle)
	require.Equal(t, []string{"[0]", "[1]", "[2]", "[3]"}, varsNames(children))
	require.Equal(t, []string{"1", `"two"`, "list(2) [3, 4]", "map(1) {k: 5}"}, []string{
		children[0].Value, children[1].Value, children[2].Value, children[3].Value})
	require.Equal(t, []string{"[0]", "[1]"}, varsNames(env.children(children[2].Handle)), "and so on")

	// The collection of the program is the value, and not a copy of it: a client that
	// asks twice gets the same handle, and it is the variable's.
	xs := evalOf(t, env, top, "xs")
	require.Equal(t, env.local("xs").Value, xs.Value)
	require.Equal(t, xs.Handle, evalOf(t, env, top, "xs").Handle)

	// A string that a summary cuts has its full text as a child.
	long := evalOf(t, env, top, `"`+strings.Repeat("a", 300)+`"`)
	require.Contains(t, long.Value, "(300 chars)")
	require.Equal(t, []string{"full"}, varsNames(env.children(long.Handle)))

	// A handle is good until the program runs again, and not after.
	env.resume()
	_, err := env.e.Children(list.Handle, 0, 0)
	require.ErrorIs(t, err, debugger.ErrStaleHandle)
	env.finish()
}

// Every time limit and the lack of one, in a bubble where time is fake: an evaluation
// of the repl context takes as long as it takes, and one of any other context is
// aborted after EvalTimeout, with the program as it was.
func TestEvaluateTimeLimits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		src := `
import "dbg"

func slow(n) {
	sleep(n)
	return n * 2
}

func main() {
	dbg.pause()
	dbg.tick()
}
`
		env := varsStart(t, src)
		top := env.top()

		start := time.Now()
		require.Equal(t, "4", evalShow(t, env, top, "slow(2)"))
		require.Equal(t, 2*time.Second, time.Since(start), "a call that blocks is waited for")

		for _, evalCtx := range []debugger.EvalContext{
			debugger.EvalWatch, debugger.EvalHover, debugger.EvalClipboard, debugger.EvalVariables,
		} {
			start = time.Now()
			_, err := env.e.Evaluate(context.Background(), top.ID, "slow(3600)", evalCtx)
			require.ErrorIs(t, err, debugger.ErrEvalTimeout, evalCtx.String())
			require.ErrorIs(t, err, vm.ErrEvalAborted)
			require.ErrorIs(t, err, context.DeadlineExceeded)
			require.Equal(t, debugger.EvalTimeout, time.Since(start), evalCtx.String())
		}

		// The program is stopped as it was, and the next evaluation works.
		require.Equal(t, debugger.StateStopped, env.e.State())
		require.Equal(t, "3", evalShow(t, env, top, "1 + 2"))

		// A context that the caller passes ends it too.
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		start = time.Now()
		_, err := env.e.Evaluate(ctx, top.ID, "slow(3600)", debugger.EvalRepl)
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.NotErrorIs(t, err, debugger.ErrEvalTimeout)
		require.Equal(t, 5*time.Second, time.Since(start))

		_, err = env.e.Evaluate(context.Background(), top.ID, "1", debugger.EvalContext(0))
		require.ErrorIs(t, err, debugger.ErrInvalidEvalContext)
		env.finish()
	})
}

// Pause cancels an evaluation that is running, and does not end the stop: the
// evaluation fails, nothing is reported to the client, and the frames and handles
// of the stop are good. While it ran, no other evaluation could be made.
func TestEvaluateCancelledByPause(t *testing.T) {
	src := `
import "dbg"

func main() {
	var x = 1
	dbg.pause()
	dbg.tick()
	print("x", x)
}
`
	env := varsStart(t, src)
	top := env.top()
	locals := env.scope(top, debugger.ScopeLocals).Handle
	ctx := context.Background()

	done := evalBlocking(t, env, top)

	// One at a time: the other two ways to evaluate fail at once, and so does a second
	// evaluation.
	_, err := env.e.Evaluate(ctx, top.ID, "1", debugger.EvalRepl)
	require.ErrorIs(t, err, debugger.ErrEvalInProgress)
	require.ErrorIs(t, env.e.Assign(ctx, top.ID, "x", "2"), debugger.ErrEvalInProgress)
	_, err = env.e.SetChildExpr(ctx, locals, "x", "2")
	require.ErrorIs(t, err, debugger.ErrEvalInProgress)

	require.NoError(t, env.e.Pause())
	err = evalEnded(t, done)
	require.ErrorIs(t, err, debugger.ErrEvalCancelled)
	require.ErrorIs(t, err, vm.ErrEvalAborted)
	require.Equal(t, debugger.StateStopped, env.e.State(), "the stop did not end")

	// Still the same stop, with the same frames, and a new evaluation is possible.
	require.Equal(t, top, env.top())
	require.Equal(t, "1", env.local("x").Value)
	require.Equal(t, "3", evalShow(t, env, top, "1 + 2"))

	// And nothing was sent: the next event is that of the resume.
	require.NoError(t, env.e.Continue())
	dbgtest.Expect[debugger.Continued](env.s)
	require.NoError(t, env.s.WaitExit())
	require.Equal(t, "x 1\n", env.s.Output())
}

// What resumes the program cancels the evaluation that runs, and waits for it to end
// first: Continue, a step, and Terminate. The evaluation fails with the error that
// says why, and the program goes on as the resume says.
func TestEvaluateCancelledByAResume(t *testing.T) {
	src := `
import "dbg"

func main() {
	var x = 1
	dbg.pause()
	dbg.tick()
	x = x + 1
	print("x", x)
}
`
	tests := []struct {
		name   string
		resume func(e *debugger.Engine) error
		cause  error
	}{
		{"continue", func(e *debugger.Engine) error { return e.Continue() }, debugger.ErrEvalCancelled},
		{"step", func(e *debugger.Engine) error {
			return e.StepOver(1, debugger.GranularityStatement)
		}, debugger.ErrEvalCancelled},
		{"terminate", func(e *debugger.Engine) error { return e.Terminate() }, debugger.ErrTerminated},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := varsStart(t, src)
			done := evalBlocking(t, env, env.top())

			require.NoError(t, tt.resume(env.e))
			err := evalEnded(t, done)
			require.ErrorIs(t, err, tt.cause)
			if tt.name != "terminate" {
				// Terminate also injects its error, which can reach the expression before
				// the abort does: the cause is the same.
				require.ErrorIs(t, err, vm.ErrEvalAborted)
			}

			switch tt.name {
			case "step":
				stopped := env.waitStopped()
				require.Equal(t, debugger.StopStep, stopped.Reason)
				require.Equal(t, varsLine(t, src, "x = x + 1"), env.top().Line)
				env.finish()
				require.Equal(t, "x 2\n", env.s.Output())
			case "terminate":
				require.ErrorIs(t, env.s.WaitExit(), debugger.ErrTerminated)
			default:
				require.NoError(t, env.s.WaitExit())
				require.Equal(t, "x 2\n", env.s.Output())
			}
		})
	}
}

// A step that waits for the stop, because the owner of the stop is busy with a function,
// is asked for until it has armed the resume, and no evaluation can begin meanwhile: it
// fails with ErrNotStopped. One that began after the step had cancelled the evaluations
// that existed was cancelled by nobody: it ran in the stop that the step had resumed, or
// kept the step waiting behind it, for as long as it took, which is for ever for a call
// that blocks. The test runs in a bubble, where it can tell that a call has reached the
// queue, and fails by a timeout and not by a hang.
func TestStepRefusesEvaluationsWhileItWaitsForTheStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		src := `
import "dbg"

func main() {
	var x = 1
	dbg.pause()
	dbg.tick()
	x = x + 1
	print("x", x)
}
`
		env := varsStart(t, src)
		top := env.top()

		// The owner of the stop runs a function that does not return.
		busy := make(chan struct{})
		release := make(chan struct{})
		held := make(chan error, 1)
		go func() {
			held <- env.e.WhileStopped(func(debugger.StopInfo) {
				close(busy)
				<-release
			})
		}()
		<-busy

		// The step is asked for, and its function waits in the queue. Then an evaluation
		// is asked for.
		stepped := make(chan error, 1)
		go func() {
			stepped <- env.e.StepOver(env.co, debugger.GranularityStatement)
		}()
		synctest.Wait()
		evaluated := make(chan error, 1)
		go func() {
			_, err := env.e.Evaluate(context.Background(), top.ID, "dbg.block()", debugger.EvalRepl)
			evaluated <- err
		}()
		synctest.Wait()
		close(release)
		require.NoError(t, <-held)

		await := func(done <-chan error, what string) error {
			t.Helper()
			select {
			case err := <-done:
				return err
			case <-time.After(dbgtest.DefaultTimeout):
				t.Fatalf("%s did not end within %v", what, dbgtest.DefaultTimeout)
				return nil
			}
		}
		require.ErrorIs(t, await(evaluated, "the evaluation"), debugger.ErrNotStopped)
		require.NoError(t, await(stepped, "the step"))

		stopped := env.waitStopped()
		require.Equal(t, debugger.StopStep, stopped.Reason)
		require.Equal(t, varsLine(t, src, "x = x + 1"), env.top().Line)
		env.finish()
		require.Equal(t, "x 2\n", env.s.Output())
	})
}

// A failure of the expression, of the text, or of the kind of text, leaves the program
// as it was: the same frames and variables, and it can be stepped and continued. This is
// true of a runtime error and of a stack overflow, which the expression cannot catch.
func TestEvaluateFailuresLeaveTheProgramSteppable(t *testing.T) {
	src := `
import "dbg"

func rec(n) {
	return rec(n + 1) + 1
}

func main() {
	var x = 1
	dbg.pause()
	dbg.tick()
	x = x + 1
	print("x", x)
}
`
	env := varsStart(t, src)
	top := env.top()
	before := env.frames()

	var raised *vm.RuntimeError
	require.ErrorAs(t, evalFails(t, env, top, "1 / 0"), &raised)
	require.Equal(t, "divide by zero", raised.Message())
	require.ErrorIs(t, evalFails(t, env, top, "rec(0)"), vm.ErrStackOverflow)
	require.ErrorAs(t, evalFails(t, env, top, "nosuch + 1"), new(*compiler.EvalError))
	require.ErrorIs(t, evalFails(t, env, top, "x = 3"), debugger.ErrNotAnExpression)
	err := env.e.Assign(context.Background(), top.ID, "x // not part of the lvalue", "3")
	require.Error(t, err, "that is not an assignment, whatever the text looks like")
	err = env.e.Assign(context.Background(), top.ID, "rec", "1")
	require.ErrorAs(t, err, new(*compiler.EvalError), "a function is read-only")

	require.Equal(t, before, env.frames())
	require.Equal(t, "1", env.local("x").Value, "the assignment did not run")
	require.Equal(t, "3", evalShow(t, env, top, "1 + 2"))

	require.NoError(t, env.e.StepOver(1, debugger.GranularityStatement))
	stopped := env.waitStopped()
	require.Equal(t, debugger.StopStep, stopped.Reason)
	require.Equal(t, varsLine(t, src, "x = x + 1"), env.top().Line)
	env.finish()
	require.Equal(t, "x 2\n", env.s.Output())
}

// The effects of a failed expression are real, and a variable that is not lifted is
// written back after it failed too (spec 11.2 step 2): the assignment it made before
// it failed is in the variable, and the program sees it.
func TestEvaluateCopiesOutAfterAFailedEvaluation(t *testing.T) {
	src := `
import "dbg"

func main() {
	var x = 1
	dbg.pause()
	dbg.tick()
	print("x", x)
}
`
	env := varsStart(t, src)

	err := evalFails(t, env, env.top(), "(func() { x = 5; return 1 / 0 })()")
	require.ErrorIs(t, err, vm.ErrDivideByZero)
	require.Equal(t, "5", env.local("x").Value)

	env.finish()
	require.Equal(t, "x 5\n", env.s.Output())
}

// Evaluation needs the program to be stopped, like the rest of the data view: running,
// before it has started, and after it has exited are errors that say so, and a frame
// from an earlier stop is stale.
func TestEvaluateRequiresAStop(t *testing.T) {
	ctx := context.Background()

	// Running.
	busy := dbgtest.New(t, engineBusyProgram)
	engineExpectStarted(t, busy)
	busy.WaitTicks(1)
	_, err := busy.Engine().Evaluate(ctx, 0, "1", debugger.EvalRepl)
	require.ErrorIs(t, err, debugger.ErrNotStopped)
	require.ErrorIs(t, busy.Engine().Assign(ctx, 0, "x", "1"), debugger.ErrNotStopped)
	_, err = busy.Engine().SetChildExpr(ctx, 1, "x", "1")
	require.ErrorIs(t, err, debugger.ErrNotStopped)

	// At the start gate, where the program has not started.
	waiting := dbgtest.New(t, engineBusyProgram, dbgtest.WaitForStart())
	engineExpectStarted(t, waiting)
	_, err = waiting.Engine().Evaluate(ctx, 0, "1", debugger.EvalRepl)
	require.ErrorIs(t, err, debugger.ErrNotStopped)
	require.ErrorIs(t, err, debugger.ErrNotStarted)

	// A frame of a stop that is over, and after the program has exited.
	env := varsStart(t, `
import "dbg"

func main() {
	dbg.pause()
	dbg.tick()
	dbg.pause()
	dbg.tick()
}
`)
	first := env.top()
	env.resume()
	_, err = env.e.Evaluate(ctx, first.ID, "1", debugger.EvalRepl)
	require.ErrorIs(t, err, debugger.ErrStaleHandle)
	_, err = env.e.Evaluate(ctx, debugger.FrameID(-1), "1", debugger.EvalRepl)
	require.ErrorIs(t, err, debugger.ErrInvalidHandle)
	env.finish()
	_, err = env.e.Evaluate(ctx, 0, "1", debugger.EvalRepl)
	require.ErrorIs(t, err, debugger.ErrNotStopped)
	require.ErrorIs(t, err, debugger.ErrExited)
}

// The values that a step out returned are $ret in the frame it stopped in, which an
// expression can use like a variable that cannot be assigned.
func TestEvaluateReturnValuesOfAStepOut(t *testing.T) {
	s := stepStopAt(t, stepProgram, "var sum = a + b")
	stepOut(t, s, stepProgram)
	e := s.Engine()
	ctx := context.Background()
	top, _ := stepFrame(t, e, 1)
	frame := top.ID

	got, err := e.Evaluate(ctx, frame, "$ret[0] * 10", debugger.EvalRepl)
	require.NoError(t, err)
	require.Equal(t, "30", got.Value)

	// It is the list that the Locals scope shows, so its elements are read-only too.
	ret, err := e.Evaluate(ctx, frame, "$ret", debugger.EvalRepl)
	require.NoError(t, err)
	require.Equal(t, "list(1) [3]", ret.Value)
	_, err = e.SetChild(ret.Handle, "[0]", vm.NewInt(4))
	require.ErrorIs(t, err, debugger.ErrReadOnly)

	err = e.Assign(ctx, frame, "$ret", "[1]")
	require.ErrorAs(t, err, new(*compiler.EvalError))

	// Another stop has no $ret.
	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
}

// An expression cannot write the elements of $ret either: it gets a copy of the list,
// made for the evaluation, so what it assigns is lost with the copy, and $ret is what
// the function returned, for the data view and for the next evaluation.
func TestEvaluateCannotWriteReturnValues(t *testing.T) {
	s := stepStopAt(t, stepProgram, "var sum = a + b")
	stepOut(t, s, stepProgram)
	e := s.Engine()
	ctx := context.Background()
	top, _ := stepFrame(t, e, 1)

	require.NoError(t, e.Assign(ctx, top.ID, "$ret[0]", "99"))

	require.Equal(t, "list(1) [3]", varsFind(t, stepLocals(t, e, 1), "$ret").Value)
	got, err := e.Evaluate(ctx, top.ID, "$ret[0]", debugger.EvalRepl)
	require.NoError(t, err)
	require.Equal(t, "3", got.Value)

	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
}

// The new value of a child is an expression, evaluated in the frame that the handle
// belongs to, and then assigned as SetChild does: in a scope, in a list, in a map, and
// in the collection that an evaluation gave.
func TestSetChildExprEvaluatesInTheFrameOfTheHandle(t *testing.T) {
	src := `
import "dbg"

func inner() {
	var local = 0
	dbg.pause()
	dbg.tick()
}

func outer() {
	var a = 1
	var b = 41
	var xs = [10, 20, 30]
	var m = {k: 1}
	inner()
	print("outer", a, b, xs, m)
}

func main() {
	outer()
}
`
	env := varsStart(t, src)
	frames := env.frames()
	require.Equal(t, []string{"inner", "outer", "main", "<program>"}, varsFrameNames(frames))
	top, outer := frames[0], frames[1]
	ctx := context.Background()

	set := func(h debugger.Handle, name, expr string) debugger.Variable {
		t.Helper()
		got, err := env.e.SetChildExpr(ctx, h, name, expr)
		require.NoError(t, err, "setting %s to %s", name, expr)
		require.Equal(t, name, got.Name)
		return got
	}

	// b is a variable of outer and not of inner, where the program stopped: the
	// expression is evaluated in the frame of the handle. The locals are not lifted,
	// and `b * 2` reads the variable that it assigns.
	locals := env.scope(outer, debugger.ScopeLocals).Handle
	require.Equal(t, "42", set(locals, "a", "b + 1").Value)
	require.Equal(t, "82", set(locals, "b", "b * 2").Value)

	// An element of a list and an entry of a map.
	xs := varsFind(t, env.vars(outer, debugger.ScopeLocals), "xs")
	require.Equal(t, "40", set(xs.Handle, "[1]", "xs[0] + xs[2]").Value)
	m := varsFind(t, env.vars(outer, debugger.ScopeLocals), "m")
	require.Equal(t, "3", set(m.Handle, "k", "len(xs)").Value)

	// The collection that an evaluation gave belongs to the frame it was evaluated in,
	// and is the program's own list.
	res := evalOf(t, env, outer, "xs")
	require.Equal(t, "82", set(res.Handle, "[2]", "b").Value)

	// What is refused: a register, a handle that is a frame id, a child that is not
	// there, and a text that does not compile, which assigns nothing.
	registers := env.scope(top, debugger.ScopeRegisters).Handle
	_, err := env.e.SetChildExpr(ctx, registers, "ip", "1")
	require.ErrorIs(t, err, debugger.ErrReadOnly)
	_, err = env.e.SetChildExpr(ctx, debugger.Handle(outer.ID), "a", "1")
	require.ErrorIs(t, err, debugger.ErrInvalidHandle)
	_, err = env.e.SetChildExpr(ctx, locals, "nosuch", "1")
	require.ErrorIs(t, err, debugger.ErrNoSuchChild)
	_, err = env.e.SetChildExpr(ctx, locals, "a", "nosuch")
	require.ErrorAs(t, err, new(*compiler.EvalError))

	env.finish()
	require.Equal(t, "outer 42 82 [10 40 82] {k: 3}\n", env.s.Output())
}

// An evaluation can leave code behind that the program calls later: a function that
// the expression made. The program index does not know it, and a step never stops in
// code that it does not know, by statement or by instruction, though the code runs: the
// step goes on until the next place that it knows.
func TestStepDoesNotStopInCodeOfAnEvaluation(t *testing.T) {
	src := `
var cb = nil

func main() {
	print("start")
	cb(1)
	cb(2)
	print("after")
}
`
	s := stepStopAt(t, src, `print("start")`)
	e := s.Engine()
	top, _ := stepFrame(t, e, 1)

	lambda := "func(n) {\n\tvar a = n\n\tprint(\"in\", a)\n}"
	require.NoError(t, e.Assign(context.Background(), top.ID, "cb", lambda))

	// By statement: the step into the first call ends at the second, past the two
	// statements of the lambda.
	g := debugger.GranularityStatement
	require.Equal(t, stepAt{Name: "main", Text: "cb(1)", Depth: 2}, stepInto(t, s, src, g))
	require.Equal(t, stepAt{Name: "main", Text: "cb(2)", Depth: 2}, stepInto(t, s, src, g))
	require.Equal(t, "start\nin 1\n", s.Output(), "the lambda ran")

	// By instruction, which stops at every instruction that it knows: every stop is in
	// main.
	found := false
	for range 20 {
		at := stepInto(t, s, src, debugger.GranularityInstruction)
		require.Equal(t, "main", at.Name)
		if at.Text == `print("after")` && !at.Mid {
			found = true
			break
		}
	}
	require.True(t, found, "the step did not get to the statement after the calls")
	require.Equal(t, "start\nin 1\nin 2\n", s.Output())

	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "start\nin 1\nin 2\nafter\n", s.Output())
}

// Breakpoints are off while an expression runs: a call of a function that has one does
// not stop and does not count a hit, and the breakpoint is hit when the program itself
// gets there.
func TestEvaluateDoesNotStopAtBreakpoints(t *testing.T) {
	src := `
func helper(n) {
	var twice = n * 2
	return twice + 1
}

func main() {
	var x = 5
	print("a", x)
	print("b", helper(x))
}
`
	s := bpStart(t, src)
	e := s.Engine()
	first := bpSetAt(t, e, src, `print("a", x)`)
	inHelper := bpSetAt(t, e, src, "var twice = n * 2")
	bpRun(t, s)
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, first.ID)
	top, _ := stepFrame(t, e, 1)

	got, err := e.Evaluate(context.Background(), top.ID, "helper(x)", debugger.EvalRepl)
	require.NoError(t, err)
	require.Equal(t, "11", got.Value)
	require.Zero(t, bpMustGet(t, e, inHelper.ID).HitCount)

	// The next event is the program's own stop at the breakpoint.
	bpContinue(t, s)
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, inHelper.ID)
	require.Equal(t, 1, bpMustGet(t, e, inHelper.ID).HitCount)
	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "a 5\nb 11\n", s.Output())
}
