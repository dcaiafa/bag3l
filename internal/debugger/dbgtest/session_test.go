package dbgtest_test

import (
	"fmt"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/stretchr/testify/require"
)

// recordingTB is a testing.TB that records the failures instead of failing: the
// harness reports problems through the T it is given, and these tests need to see
// the reports. Fatalf panics with the message, which is how it ends the caller.
type recordingTB struct {
	testing.TB

	mu     sync.Mutex
	errors []string
}

type fatalPanic string

func (r *recordingTB) Errorf(format string, args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.errors = append(r.errors, fmt.Sprintf(format, args...))
}

func (r *recordingTB) Fatalf(format string, args ...any) {
	panic(fatalPanic(fmt.Sprintf(format, args...)))
}

func (r *recordingTB) reports() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.errors...)
}

// The leak check finds goroutines of the VM that outlive a session, and reports
// none when the session shut down: it is what stands behind "no goroutine leak" in
// every test. A goroutine that is none of the VM's, the engine's or the harness's,
// and that was not there when the session was created, is not a leak.
func TestLeakCheckFindsALeakAndNotAnythingElse(t *testing.T) {
	rec := &recordingTB{TB: t}
	s := dbgtest.New(rec, `
import "dbg"

func main() {
	dbg.block()
}
`)
	s.WaitBlocked(1)

	// os/signal starts a goroutine of its own, for the life of the process, the first
	// time it is used: one that the session did not start, that is not in the
	// baseline if this is the first use, and that has nothing of the engine in it.
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGUSR2)
	defer signal.Stop(sigs)

	// The program is blocked: its fiber's goroutine, and the scheduler's, are
	// alive and belong to the session.
	stacks := s.LeakedForTest()
	require.NotEmpty(t, stacks, "the goroutines of a running program are not seen")
	all := strings.Join(stacks, "\n")
	require.Contains(t, all, "internal/fiber.(*Scheduler).Block")
	require.NotContains(t, all, "os/signal", "a goroutine of the runtime's is not the session's")

	// Shut the session down: nothing is left.
	s.Unblock()
	require.NoError(t, s.WaitExit())
	s.Close()
	require.Empty(t, rec.reports())
	require.Empty(t, s.LeakedForTest())
}

// Close that finds goroutines of the engine still alive reports it, with their
// stacks. It runs in a synctest bubble so that the goroutine is known to be in
// the engine when Close looks: once everything is blocked, it is.
func TestCloseReportsALeak(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		defer dbgtest.LeakRetriesForTest(20)()

		rec := &recordingTB{TB: t}
		s := dbgtest.New(rec, `func main() {}`, dbgtest.NoRun())

		// A goroutine that waits for the engine to shut down, which it cannot, since
		// the program is not run: the session closes without it having ended.
		var wg sync.WaitGroup
		wg.Go(func() { _ = s.Engine().Wait() })
		synctest.Wait()

		s.Close()
		reports := rec.reports()
		require.Len(t, reports, 1)
		require.Contains(t, reports[0], "goroutine(s) of the engine or the VM are alive")
		require.Contains(t, reports[0], "(*Engine).Wait")

		// Run the program so that the goroutine ends.
		s.Run()
		require.NoError(t, s.WaitExit())
		wg.Wait()
	})
}

// A wait for an event that never comes fails the test with the events that did,
// within the timeout, in fake time.
func TestNextEventTimesOutWithTheEventsSeen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		rec := &recordingTB{TB: t}
		s := dbgtest.New(rec, `
import "dbg"

func main() {
	dbg.block()
}
`, dbgtest.WaitForStart(), dbgtest.WithTimeout(5*time.Second))
		defer s.Close()

		dbgtest.Expect[debugger.CoroutineStarted](s)

		var message string
		func() {
			defer func() {
				r := recover()
				message = string(r.(fatalPanic))
			}()
			s.NextEvent(0)
		}()
		require.Contains(t, message, "no event within 5s")
		require.Contains(t, message, "CoroutineStarted{1}")

		// Close terminates the program, which is waiting at the gate.
		s.Close()
		require.Empty(t, rec.reports())
	})
}

// Expect says what it got when the event is not the expected one.
func TestExpectReportsTheWrongEvent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		rec := &recordingTB{TB: t}
		s := dbgtest.New(rec, `func main() {}`)
		defer s.Close()

		var message string
		func() {
			defer func() {
				r := recover()
				message = string(r.(fatalPanic))
			}()
			dbgtest.Expect[debugger.Terminated](s)
		}()
		require.Contains(t, message, "expected an event of type debugger.Terminated")
		require.Contains(t, message, "CoroutineStarted{1}")
	})
}

// Sessions that share a compiled program, one at a time, each get a VM and an
// engine of their own, and the program runs the same way in each.
func TestSessionsShareACompiledProgram(t *testing.T) {
	prog := dbgtest.Compile(t, map[string]string{dbgtest.MainFile: `
func main() {
	print("hello")
}
`})
	for range 3 {
		s := dbgtest.NewProgram(t, prog)
		require.NoError(t, s.WaitExit())
		require.Equal(t, "hello\n", s.Output())
		s.Close()
	}
}
