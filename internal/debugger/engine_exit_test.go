package debugger_test

import (
	"sync"
	"testing"
	"testing/synctest"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

var blockingCloserType = vm.NewType("closer")

// blockingCloser is a value that the program registers to be closed when the VM
// shuts down, and whose Close waits for the test. It is how a test holds the VM
// in the window between the exit of the last coroutine and OnExit: Run closes
// what the program left open after the scheduler has drained and before it tells
// the debugger that it is done.
type blockingCloser struct {
	entered chan struct{}
	release chan struct{}
}

func (c *blockingCloser) String() string    { return "closer" }
func (c *blockingCloser) Type() *vm.Type    { return blockingCloserType }
func (c *blockingCloser) Traits() vm.Traits { return vm.TraitNone }

func (c *blockingCloser) Close() error {
	close(c.entered)
	<-c.release
	return nil
}

// Requests that arrive when every coroutine has exited and Run is shutting down
// have nothing left to stop. A pause is dropped, without a stop, and a function
// that waits for a safepoint is run when the program has exited, on the goroutine
// that ran Run, after the VM has shut down: it is not lost and nothing waits for
// ever. The window is held open deterministically, by a closer that blocks.
func TestRequestsWhileTheVMShutsDownResolveAtExit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		closer := &blockingCloser{entered: make(chan struct{}), release: make(chan struct{})}
		s := dbgtest.New(t, `
import "dbg"

func main() {
	dbg.register_closer()
}
`, dbgtest.WithNative("register_closer", func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
			m.RegisterCloser(closer)
			return nil, nil
		}))
		e := s.Engine()

		engineExpectStarted(t, s)
		<-closer.entered // Run is in shutdown: the coroutine has exited, OnExit has not run.
		require.Equal(t, debugger.StateRunning, e.State())
		exited := dbgtest.Expect[debugger.CoroutineExited](s)
		require.Equal(t, debugger.CoroutineExited{ID: 1}, exited)

		require.NoError(t, e.Pause())
		require.Equal(t, debugger.StateStopping, e.State())

		var ran bool
		var runGoroutineSeesExited debugger.State
		var wg sync.WaitGroup
		var safepointErr error
		wg.Go(func() {
			safepointErr = e.AtSafepoint(func() {
				ran = true
				runGoroutineSeesExited = e.State()
			})
		})
		synctest.Wait() // The call has registered, and waits: nothing can stop.
		require.False(t, ran, "the function ran with the VM still shutting down")
		require.Empty(t, s.Pending(), "a pause was reported, though there was nothing to stop")

		close(closer.release)
		require.NoError(t, s.WaitExit())
		wg.Wait()
		require.NoError(t, safepointErr)
		require.True(t, ran, "the function was lost at exit")
		require.Equal(t, debugger.StateExited, runGoroutineSeesExited, "it ran when the program had exited")

		require.Equal(t, []debugger.Event{
			debugger.CoroutineStarted{ID: 1},
			debugger.CoroutineExited{ID: 1},
			debugger.Exited{},
			debugger.Terminated{},
		}, s.Events(), "no stop: the pause resolved to the exit")
	})
}

// A run that ends while a stop is wanted but nobody has been told: the safepoint
// functions and the pause that were waiting are settled, in the order they came,
// and the hold is given back, so that the scheduler of the finished VM is clean.
func TestExitSettlesWhatWasWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		closer := &blockingCloser{entered: make(chan struct{}), release: make(chan struct{})}
		s := dbgtest.New(t, `
import "dbg"

func main() {
	dbg.register_closer()
}
`, dbgtest.WithNative("register_closer", func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
			m.RegisterCloser(closer)
			return nil, nil
		}))
		e := s.Engine()

		<-closer.entered

		const callers = 5
		var mu sync.Mutex
		var order []int
		var wg sync.WaitGroup
		for i := range callers {
			wg.Go(func() {
				err := e.AtSafepoint(func() {
					mu.Lock()
					defer mu.Unlock()
					order = append(order, i)
				})
				if err != nil {
					t.Errorf("AtSafepoint: %v", err)
				}
			})
			synctest.Wait() // This one is queued before the next is started.
		}
		require.Empty(t, order)

		close(closer.release)
		require.NoError(t, s.WaitExit())
		wg.Wait()

		mu.Lock()
		defer mu.Unlock()
		require.Equal(t, []int{0, 1, 2, 3, 4}, order, "the functions run in the order they were asked for")
		engineCheckEventOrder(t, s.Events())
		require.Zero(t, engineCountStops(s.Events()))
	})
}
