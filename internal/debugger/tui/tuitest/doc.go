// Package tuitest is the test support of package tui: a fake debugging session and executor, a
// harness that drives the application on the goroutine of the test, with no terminal and no
// Bubble Tea program, and golden frames. Every pane task tests its pane through it; the test in
// example_test.go shows the whole of it.
//
// # The harness
//
// New makes an application on fakes, and sends it the size of the screen. Key sends key presses by
// the names of the key map ("j", "ctrl+w", "f10", "esc"), Type sends text, Send any other message,
// Resize a new size. Each of them runs the commands that the application returns, the commands that
// their messages return, and the notifications that the fake session made, until nothing is left,
// so that when it returns the screen is what a user would see, and there is nothing to wait for:
// no sleeps, and no polling. Frame is the screen as plain text (Styled has the escape sequences),
// Line and Status are rows of it, Cursor is where the terminal's cursor is. A pane is tested through
// the whole application and not alone, since the keys, the focus, the sizes and the chrome are the
// root's: press the keys of the pane, read the frame, read the calls that the fake session got.
// Config.Panes puts a pane of the test in the place of one that is not under test.
//
// A step fails the test if a request is left outstanding (App.Outstanding), since an answer that
// the test did not see is a mistake in it; a test that keeps a request in flight on purpose sets
// Harness.AllowInFlight. A command that does not end within five seconds fails the test, with a
// message that says what it waited for, so that a hang is never silent.
//
// # The fake session
//
// A Session is the session of a program that has not started. A test moves it: Stop, Run, Exit and
// Disconnect change the run state and make the notifications that the real session makes, and the
// harness delivers them (call Harness.Settle after them); SetStack, SetCoroutines and SetSource give
// it the data of a stop; SetMode changes the mode, as the key does. What the application calls is
// recorded (Calls, CallsOf), so a test says that a key made the right call with the right
// arguments. The calls that need a stop fail without one, as the real ones do (*client.StateError),
// and Fail makes a method return an error. Query runs its function with the connection that
// SetConn gave, nil by default: a test that needs the requests of the debuggee makes its own
// client.Conn over an in-memory transport.
//
// Gate holds the calls of a method until it is opened, which is how a test keeps a request in
// flight: a pane asks for what it shows with Env.Async, the call waits at the gate, the test makes
// the program run, and Harness.Release opens the gate and delivers the answer, which the application
// drops, as the epoch has moved. SetLatency makes each call take time, with a timer: test
// that in a testing/synctest bubble, where the time is fake and the test is instant.
//
// An Executor answers each command with what the test scripted for its name (On, OnFunc), fails
// the others, and records what ran (Executed).
//
// # Golden frames
//
// RequireGolden compares a frame with testdata/<name of the test>.golden, and writes it with the
// flag -update: read the diff of the files before they are committed. Name the subtests by size and
// state ("default_120x40"), keep what is drawn the same from run to run (no time, no paths of the
// machine), and a change of a marker or a title is a line in a diff.
package tuitest
