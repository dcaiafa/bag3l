// Package cmds executes the commands of the debugger's command language (docs/debugger.md
// section 15, parsed by internal/debugger/cmdlang) against a debugging session
// (internal/debugger/client), and answers each with a structured Result: the one place
// where what a command does is decided, for the two front ends that show the answers,
// line mode and the TUI, and for --json, which marshals them. It renders nothing, reads
// no input, asks no questions, and imports no UI package. layout and focus, which are
// about what a TUI shows, are the TUI's: the executor answers them with ErrTUIOnly.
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
// ErrTUIOnly, the errors of the session about a coroutine, frame or breakpoint that
// does not exist, and the error of the context.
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
// # Looking at the program
//
// locals, captures, stack and regs answer a VariableList: the variables of the scope of
// that name (Locals, Captures, IL Stack and Registers, spec 10.1) of the selected frame,
// with the value and the type as the debuggee renders them, and whether the value has
// children, which the list does not expand. args and globals answer one too. They read the
// scope through Session.Query, so that what arrives after the program ran again is dropped
// (client.ErrStale), and the first page of it that the debuggee gives, which is 10,000
// variables at most: Total is how many the scope has. They need a stop, as do the
// commands of "Stack and coroutines".
//
// list answers a SourceListing, and disassemble a Disassembly: the lines and the
// instructions, with the marks that the session knows of. A line is marked when the
// selected frame is at it, and has the ids of the enabled breakpoints that are bound to it
// (and of the source breakpoints that the debuggee could not bind, which are asked for
// it); an instruction is marked the same way, with the address that the debuggee bound the
// breakpoints to. info answers a SourceList, a FunctionList or a PackageList, and status
// a Status. These commands work in every state of the program, given a connection to ask
// (status and info sources do without). Only the forms that go by the selected frame need
// a stop: list without a location, or with a line that has no file, and disassemble
// without a function.
//
// mode, source, layout, focus and help are about the front end. mode sets the mode of the
// session and answers ModeSet. source answers RunScript with the name of the file: reading
// it, running its commands, what a failing one does to the rest and how scripts nest are
// the front end's, which owns the loop. help answers Help with the text of cmdlang.
//
// # Where spec 15 is silent
//
// These are choices, not requirements; a test covers each, except the number of
// instructions that disassemble lists at most.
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
//   - kill waits for the program to exit and for the debuggee to close the connection,
//     which it does once it has told the end of the program, and answers Exited: the
//     session is over when it returns, and the commands that follow find the connection
//     closed, whatever the speed of the debuggee. pause answers the stop that the program
//     is in, if it is stopped.
//   - break, delete, enable, disable and clear work after the program has exited, also
//     when the debuggee is gone (it closes the connection at the end of the session of a
//     program that was ended): the session's list has the change, which is all that can be
//     made (spec 9: breakpoints set after the exit are recorded and patch nothing, and a
//     restart sends the list), so they succeed. A breakpoint that break adds then is not
//     bound, and says that the program has exited. Any other error of the session still
//     fails the command.
//   - quit in attach mode detaches, after confirmation if the program is stopped,
//     since detaching makes it run; in launch mode it ends the program, and asks
//     nothing. The front end exits when it gets Quit; the executor does not close the
//     session.
//   - signal sends SIGINT or SIGTERM (spec 14), and no other.
//   - A column is passed on as it is written: the debuggee counts UTF-16 code units
//     (cmdlang counts bytes, which is the same for ASCII).
//   - args of a native frame is its Arguments scope. A frame of Bag3l code has no such
//     scope: its parameters are in Locals, with the locals, where the debuggee marks them
//     (the attributes bag3l.param and bag3l.extraArg of the presentation hint, spec 13.3).
//     So args lists the variables of Locals that carry one: the parameters, and the
//     arguments that the caller passed beyond them (args[N]). A parameter that a local of
//     the same name hides, where the local is in scope, is not in Locals and is not
//     listed: the local is in its place, and is no argument. A frame that is still in its
//     prologue has no variables in Locals, and so no arguments.
//   - globals PKG is about the package of the selected frame, the only one whose globals the
//     debuggee gives the values of (the others are read through evaluation, T5.4): any
//     other package fails with ErrNotAvailableYet. info packages has the names of the
//     globals of every package.
//   - list shows ten lines, five of them before the line that it is about: the line of the
//     location, where a function is declared, or the line of the statement that an address
//     is in. A page that would start before the file does is the first ten lines, and one
//     that would start after its end is an error. The view that list sets is that line, or
//     for a list that continues the sixth line of the new page, so that list +10 and list
//     -10 are the next page and the one before; it is never past the lines shown.
//   - A list without a location continues the last listing if the view is still the one that
//     it set. If the program ran, or a frame or a coroutine was selected, or the front end
//     set the view, it is about the current line instead.
//   - disassemble lists a function from its first instruction, at most 65,536 of them. A
//     location that is not a function's name stands for the function that has the place.
//     An instruction has a line where the position table has an entry that starts at it.
//   - info functions takes a regular expression (Go's syntax) and finds it anywhere in the
//     qualified name of a function ("main.add"), as the help of cmdlang shows: "^str"
//     is the functions of the package str. The functions that the compiler made, such as
//     "main.$init", are listed. info sources and info packages list what the debuggee
//     says, the builtin packages included.
//   - status does not fail for any state of the program: if the debuggee cannot be asked
//     for its own status, that part is left out and DebuggeeError says why.
//   - mode has no form that shows the mode: cmdlang makes its argument mandatory. status
//     has it.
//
// # Adding a command
//
// A command has its case in Executor.dispatch, which sends it to the method of its
// group: take the arguments with argsOf, answer with a Result of result.go (a new
// type has a Kind and exported fields), return errors as they come, since execute
// makes the *Error of them. A command that needs a stop calls needStop first, and one
// that asks the debuggee about the stop does it in Session.Query (inFrame, for a scope of
// the selected frame). Waiting for a stop is await, with a Subscription made before the
// request that runs the program. print, set, whatis, display, undisplay, watch and catch
// are answered with ErrNotAvailableYet in dispatch until the tasks that need evaluation
// and the error filters write them.
package cmds
