// Package tuitest is the test support of package tui: a fake debugging session and executor, a
// harness that drives the application on the goroutine of the test, with no terminal and no
// Bubble Tea program, golden frames, and a real program for the few tests that need one. Every
// pane task tests its pane through the harness; the test in example_test.go shows the whole of it.
//
// # The harness
//
// New makes an application on fakes, and sends it the size of the screen (Prepare makes it and leaves
// it, and Start starts it, for a test of what the session does in between: a launched program stops at
// its entry after the application has subscribed, and before the program runs it). Key sends key
// presses by the names of the key map ("j", "ctrl+w", "f10", "esc"), Type sends text, Click, WheelUp
// and WheelDown use the mouse at a cell of the screen, Send any other message, Resize a new size. Each
// of them runs the commands that the application returns, the commands that their messages return, and
// the notifications that the fake session made, until nothing is left, so that when it returns the
// screen is what a user would see, and there is nothing to wait for: no sleeps, and no polling. Frame
// is the screen as plain text (Styled has the escape sequences), Line and Status are rows of it
// (Status leaves out the hint of the help, "F1 help", which the bar has at its right), Cursor is where
// the terminal's cursor is. A pane is tested through the whole application and not alone, since the
// keys, the focus, the sizes and the chrome are the root's: press the keys of the pane, read the
// frame, read the calls that the fake session got. Config.Panes puts a pane of the test in the place
// of one that is not under test.
//
// A step fails the test if a request is left outstanding (App.Outstanding), since an answer that
// the test did not see is a mistake in it; a test that keeps a request in flight on purpose sets
// Harness.AllowInFlight. It fails, and says so, for a request that a pane made with Env.Async or
// Env.Call and whose command it did not return (the root counts a request when it is made, so it
// would never be answered). A command that does not end within five seconds fails the test, with a
// message that says what it waited for, so that a hang is never silent.
//
// The harness plays the part of the runtime for the commands of Bubble Tea: tea.Batch, tea.Sequence
// (in order), tea.Quit, tea.ClearScreen, and tea.SetClipboard (Harness.Clipboard has the text, which
// is how a test sees a copy). A command that returns another message that only the runtime handles
// fails the test. A pane that sleeps, with tea.Tick or tea.Every, makes a command that the harness
// waits for in real time, up to the five seconds: test such a pane in a testing/synctest bubble, as
// for SetLatency below, and not with a sleep. The notifications of the fake session reach the
// application in one message, as the bridge of a program brings a burst of them.
//
// # The fake session
//
// A Session is the session of a program that has not started. A test moves it: Stop, Run, Exit and
// Disconnect change the run state and make the notifications that the real session makes, and the
// harness delivers them (call Harness.Settle after them); SetStack, SetCoroutines and SetSource give
// it the data of a stop (SetStackTotal says that the stack has more frames than it was given);
// SetMode changes the mode, as the key does. What the application calls is recorded (Calls,
// CallsOf), so a test says that a key made the right call with the right arguments. The calls that
// need a stop fail without one, as the real ones do (*client.StateError), and Fail makes a method
// return an error. Query runs its function with the connection that SetConn gave, nil by default: a
// test that needs the requests of the debuggee makes its own client.Conn over an in-memory transport.
//
// The breakpoints that the application adds are bound where it asked for them, and each is a hit
// for a Stop that names its id (StopInfo.Breakpoints), as the real session counts them; Unbind
// makes one that the debuggee could not bind. A test that needs more than that of the list (a
// breakpoint that was moved to another line, an entry that the real session would not make) wraps
// the Session and gives its own Breakpoints.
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
// # A real program
//
// A test that has to go from the keys to the end of the program (the message queue, the renderer, the
// goroutines of the commands, the bridge from the session) makes a Program with NewProgram: the
// application runs in a real tea.Program, through teatest, with a terminal of the size that the test
// gives and no sleep anywhere. The test is on one goroutine and the application on another, so it
// never reads the application directly. Key, Type and Send put messages in the queue; Settle
// brings the program to rest (the barrier of the S6 spike: the program has received every
// notification that the fake session made, has handled everything that was sent before a message
// that the application ignores, and App.Outstanding is zero); WaitFor and WaitForText wait for what
// the program does on its own, such as the call that a step key makes on a goroutine; and Observe,
// Frame and WaitFor run what the test asks on the goroutine of the program, which is the one way to
// look at the application, or at a pane that the test made, while it runs. Finish waits for the
// end and gives the application back. Use it for a few end to end tests, and the harness for the
// rest: run them under -race, which is where the mistakes of a test of this kind show.
//
// The config may have a real session and a real executor (a *client.Session and a *cmds.Executor, over
// a debuggee that the test runs in its process: real_debuggee_test.go of package tui has one). Then
// Program.Session and Program.Executor are nil, and Settle cannot know how many notifications the session
// made, so the test waits for what the screen shows (WaitForText) or for a state of the application or of the
// session (WaitFor), which is also what a user does.
//
// # Golden frames
//
// RequireGolden compares a frame with testdata/<name of the test>.golden, and writes it with the
// flag -update: read the diff of the files before they are committed. Name the subtests by size and
// state ("default_120x40"), keep what is drawn the same from run to run (no time, no paths of the
// machine), and a change of a marker or a title is a line in a diff.
package tuitest
