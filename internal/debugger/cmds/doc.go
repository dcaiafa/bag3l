// Package cmds executes the commands of the debugger's command language (docs/debugger.md
// section 15, parsed by internal/debugger/cmdlang) against a debugging session
// (internal/debugger/client), and answers each with a structured Result: the one place
// where what a command does is decided, for the two front ends that show the answers,
// line mode and the TUI, and for --json, which marshals them. It renders nothing, reads
// no input, asks no questions, and imports no UI package. layout and focus, which are
// about what a front end shows, are the front end's.
//
// # Using it
//
// New takes a Config: the Session, and a Launch if the debugger started the debuggee
// (bag3l debug), which is what restart, signal and stdin need and what quit looks at.
// Execute runs one *cmdlang.Command, and returns a Result or an *Error. The executor
// is safe for concurrent use, so a front end may execute pause while another command
// waits for the program. A script runner honors Command.IgnoreFailure itself: the
// executor does not look at it.
//
// # Results and errors
//
// A Result is one of the types of result.go, as a value: Stop, Exited, Backtrace and so
// on. They hold data, with exported fields that have their names in JSON, and Kind
// gives a stable name for each. An *Error has the command and the cause; errors.Is
// finds the class of the cause: client.ErrNotStopped and its kin for the commands that
// need a stop (the running-state rule of spec 14), ErrNotAvailableYet, ErrLaunchOnly,
// the errors of the session about a coroutine, frame or breakpoint that does not
// exist, and the error of the context.
//
// A command whose consequences the user is to agree to is answered with
// ConfirmationNeeded, and has done nothing. The front end asks in its own way, and runs
// the command again with ExecuteConfirmed if the answer is yes.
//
// # Running the program
//
// continue, next, step, finish, nexts, steps, nexti and stepi, and restart, wait for
// the next stop, and answer it: a Stop with the reason, the coroutine, the breakpoints
// that were hit and the frame that the stop selected (for finish also $ret), or Exited
// if the program ended. A step with a count N is repeated, and ends early at a stop
// that is not the end of a step, which is the one that is answered; only the last stop
// is. The executor subscribes to the session before it sends the request, and the wait
// ends when the context is done. That is no error of the session: the answer is an
// *Error that wraps the error of the context, the program goes on running, and the
// session is as it was. A front end that cancels the wait when the user types Ctrl-C
// follows with pause, which waits for the stop that it asks for.
//
// The subscription of the executor is its own. A front end that also follows the
// notifications of the session (the output of the program, the stops that come when no
// command waits for them) gets the Stopped that a command answers as well, and shows
// it once.
//
// # Locations
//
// Resolve turns a location of spec 15 into a Target, which is what the breakpoint
// methods of the session take: a file and a line (and a column), a function name, or an
// instruction address. "N", "+N" and "-N", and break without a location, are relative
// to Current: what SetView said the user looks at, or the source line of the selected
// frame. SetView is for the list command: what it shows is looked at until a command
// runs the program or selects a frame or a coroutine, which ends it. A front end that
// does these by itself calls ClearView. "*FUNC+IP" is the address of an instruction of
// a function, which the debuggee tells (bag3l/functions).
//
// # Where spec 15 is silent
//
// These are choices, not requirements; each is covered by a test.
//
//   - up and down move N frames and stop at the last frame there is, which is an error
//     only if the selected frame is that one already. frame, up and down show the frame.
//   - finish steps out of the innermost frame of the selected coroutine: a step out
//     has no frame to choose (spec 8).
//   - delete without ids asks for confirmation unless the list is empty. clear LOC
//     deletes the breakpoints that were asked for at the line, or were bound to it, at
//     the column if LOC has one; a function by the name that it was given; an
//     instruction by its address.
//   - break without a location is at the current line of the source in either mode.
//   - kill waits for the program to exit, and answers Exited. pause answers the stop
//     that the program is in, if it is stopped.
//   - quit in attach mode detaches, after confirmation if the program is stopped,
//     since detaching makes it run; in launch mode it ends the program, and asks
//     nothing. The front end exits when it gets Quit; the executor does not close the
//     session.
//   - signal sends SIGINT or SIGTERM (spec 14), and no other.
//   - A column is passed on as it is written: the debuggee counts UTF-16 code units
//     (cmdlang counts bytes, which is the same for ASCII).
//
// # Adding a command
//
// A command has its case in Executor.dispatch, which sends it to the method of its
// group: take the arguments with argsOf, answer with a Result of result.go (a new
// type has a Kind and exported fields), return errors as they come, since execute
// makes the *Error of them. A command that needs a stop calls needStop first. Waiting
// for a stop is await, with a Subscription made before the request that runs the
// program. The commands that are not written yet are answered by the placeholder.
package cmds
