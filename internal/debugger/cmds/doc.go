// Package cmds executes the commands of the debugger's command language (specs/debugger.md
// section 15, parsed by internal/debugger/cmdlang) against a debugging session
// (internal/debugger/client), and answers each with a structured Result: the one place
// where what a command does is decided, for the two front ends that show the answers,
// line mode and the TUI, and for --json, which marshals them. It renders nothing, reads
// no input, asks no questions, and imports no UI package. layout and focus, which are
// about what a TUI shows, are the TUI's: the executor answers them with ErrTUIOnly.
//
// # Using it
//
// New takes a Config: the Session, a Launch if the debugger started the debuggee
// (bag3l --debug), which is what restart, signal and stdin need and what quit looks at, and
// a Reconnect if the debugger attached to it (bag3l --debug-attach) and knows how to connect
// again, which is what reconnect needs.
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
// # Error filters
//
// catch shows and changes the error filters of spec 9.4 (runtime, uncaught and throw),
// which the session holds (Session.ErrorFilters) and sends to the debuggee, and answers an
// ErrorFilterList: the filters that it was about, as they are after it. A program that
// raises an error one of the filters that are on is for stops at the raise site, and the
// answer of the command that waited for it is a Stop with the reason "exception": its
// Description is the kind of the error ("runtime error", "uncaught error" or "caught error",
// as the debuggee says it), its Text the message, and its Error (StopError) says which
// filter stopped the program, and whether a try/catch can catch an error of the kind and
// whether one will. The frames of the stop are the raise-site stack, and $error is the
// error, in the expressions that the stop's frames evaluate (spec 9.4).
//
// # Data breakpoints
//
// watch LVALUE sets a data breakpoint, a watchpoint (spec 9.5), which stops the program when the
// value of a location changes. It needs a stop: the debuggee finds the location in the
// selected frame (dataBreakpointInfo), and the command answers a WatchpointAdded, the new entry
// of the breakpoint list, whose Breakpoint has the target of kind "data" and the description
// that the debuggee gave of the location ("n (local of main)"). A location that cannot be
// watched fails with ErrNotWatchable and the reason. The entry is in the list like the other
// breakpoints: breakpoints shows it, with its hits, and delete, enable and disable work on it
// by its id (clear LOC does not: a watchpoint has no place in the code). A stop at one is a
// Stop with the reason "data breakpoint", the ids of the watchpoints that changed, and Changes,
// the old and the new value of each. A watchpoint on a variable of a frame goes when the frame
// exits, which the debuggee tells and the session passes on as a WatchpointRemoved
// (WatchpointRemovedOf makes the one a front end shows); and the program runs several times
// slower while one is enabled, which the front end says.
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
// # Evaluating
//
// print, set, whatis, display and undisplay evaluate Bag3l expressions in the selected
// frame of the selected coroutine (spec 11), or in no frame if the stop has none to select
// (a native frame is taken for none by the debuggee). They need a stop, except display and
// undisplay, which change the list of display expressions that the session keeps. print
// answers a Printed: the value as the debuggee renders it, and below it, down to the depth
// of -d, the tree of its parts, read with the variables request, as many as PrintChildLimit
// of the parts of each value (ValueNode.Total says how many there are). set answers an
// Assigned, whatis a TypeOf, display a DisplayAdded and undisplay an Undisplayed.
//
// The requests of a command are all one query of the session, so that what arrives after
// the program ran again is dropped, and the command fails with client.ErrStale. A query
// returns the error of one of its requests as it is, so the commands turn what the
// debuggee says when the program ran after the query began (it is not stopped, the
// reference is from before) into client.ErrStale themselves.
//
// The expression of a command runs for as long as it takes, since a user can end it: when
// the context of the command ends, the command asks the debuggee to cancel the evaluation
// (a pause, which leaves the stop as it is), waits for it to end, and returns the error of
// the context, so that the next command is not refused because one is still in progress.
//
// Displays evaluates the display expressions for a front end to show at a stop (line
// mode shows them after every stop that it shows, and the TUI has its pane of them): each
// in the selected frame, in the watch context (a limit of a second), all in one query. An
// expression that fails, with a compile error, a runtime error or a timeout, is a Display
// with the reason in Error and does not fail the rest; what is not its doing does (the
// program is not stopped, it ran meanwhile, the connection is gone).
//
// mode, source, layout, focus and help are about the front end. mode sets the mode of the
// session and answers ModeSet. source answers RunScript with the name of the file: reading
// it, running its commands, what a failing one does to the rest and how scripts nest are
// the front end's, which owns the loop. help answers Help with the text of cmdlang.
//
// # Completing
//
// Completer, which NewCompleter makes for an executor, is the cmdlang.ArgCompleter of the front
// ends: it completes the arguments that only the session knows (spec 15, "Tab completes"),
// which are expressions, locations and the file of source. It asks the debuggee through
// Session.Query (the completions request, at a stop), and bag3l/functions, and the session for
// the files that it listed. Every call has a deadline, and any failure is no candidates:
// the prompt that asks is never held for long. Its documentation says what each kind of
// argument is completed with.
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
//   - watch watches the location that the lvalue names in the selected frame, and the
//     expression is evaluated for the container and the index of an element, as print
//     does, with its effects (the watch limit of a second, and a pause cancels it). An
//     element past the end of a list and an entry that a map does not have can be
//     watched: their value is absent until they are there. Two watch commands for one
//     location are two watchpoints, with two ids. The entry that watch adds is in the list
//     after the program exits or the debuggee is gone, like the others, but watch itself
//     needs a stop.
//   - catch answers the same for all of its forms, the filters that it names (all three if
//     it names none) as they are after it: catch throw on is the throw filter, on. It works in
//     every state, and after the program has exited too (the session keeps the filters, and a
//     restart sends them); a debuggee that cannot be told is an error, as for break, and the
//     session has the change all the same.
//   - quit in attach mode detaches, after confirmation if the program is stopped,
//     since detaching makes it run; in launch mode it ends the program, and asks
//     nothing. The front end exits when it gets Quit; the executor does not close the
//     session.
//   - reconnect is for a session that has no connection, one that was lost or that detach
//     ended, and fails for any other state (a connection that is open holds the debuggee's one
//     slot, and a program that has exited has no debuggee to connect to). It connects with
//     Config.Reconnect and answers Reconnected, without waiting for the program: what the
//     debuggee is doing comes as the events of the session, as it does for a program that
//     was running or stopped at the start. In launch mode, and where there is no Reconnect,
//     it fails with ErrAttachOnly.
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
//     debuggee gives the values of (an expression names only what the file of the frame
//     imports, so print cannot reach the others in general): any other package fails with
//     ErrNotAvailableYet. info packages has the names of the globals of every package.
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
//   - print shows the value and one level of its parts when it has no -d (DefaultPrintDepth),
//     so a list or a map is listed and a collection inside it is its summary. -d 0 is the
//     summary alone. The summary of the debuggee is the first line whatever the depth is,
//     although the preview of a collection in it (five parts) says some of what the tree
//     does. A string has no tree: the summary cuts it at 200 characters, and -r is how its
//     whole text is read. -x asks the debuggee for hexadecimal integers, in the summaries of
//     the whole tree; the names of the parts stay decimal (spec 13.5).
//   - print -r is about the value that print is asked for. If that is a string, the answer
//     is its whole text, as it is, with no quotes (the debuggee gives at most 1,048,576
//     characters of a string, and ValueNode.Note says that it cut it); the parts of a
//     collection are shown as they always are, since a raw string among its neighbours
//     could not be told from them. For any other value it changes nothing.
//   - set answers with the value that the lvalue has afterwards, which the debuggee reads
//     back (setExpression: its side effects happen twice), and the position of a compile
//     error is in the text "LVALUE = EXPR" that the command was given. whatis answers the
//     type alone, as print says it (Value.Type), and evaluates the expression: its side
//     effects are real.
//   - A call that returns nothing is a runtime error of the language, whose text says that
//     a call "was expected to return at least 1 values" and not that an expression is to
//     have a value. The commands say so (the call was made, and so were its effects), and
//     the error still is client.ErrEvalRuntime. The match is on the text of the language's
//     own error, as the debuggee has no other marker for it, and only if the error was
//     raised by the function that the expression calls: the same text from deeper in the
//     stack is an error of the program, and is shown as the language says it.
//   - display evaluates the expression at once if the program is stopped, as a stop does,
//     and adds it all the same if it fails (a name that is not in scope in this frame may
//     be in the next that the program stops in). Where it is not stopped the expression is
//     only added. undisplay without a number removes every display and does not fail if
//     there is none; a number that no display has is ErrNoSuchDisplay.
//   - Display numbers are the session's watch numbers, from 1, and are not used again once
//     the display is removed.
//   - Tab completes what spec 15 lists: expressions (at a stop only), locations (the files, as
//     "FILE:", and the functions: plain in the main package, "pkg.f" in the others) and the file
//     of source (the debugger's own file system, which is what that argument is). It does not
//     complete the ids of breakpoints, coroutines and displays, the package of globals, the
//     names of layouts and panes: the spec does not list them.
//
// # Adding a command
//
// A command has its case in Executor.dispatch, which sends it to the method of its
// group: take the arguments with argsOf, answer with a Result of result.go (a new
// type has a Kind and exported fields), return errors as they come, since execute
// makes the *Error of them. A command that needs a stop calls needStop first, and one
// that asks the debuggee about the stop does it in Session.Query (inFrame, for a scope of
// the selected frame). Waiting for a stop is await, with a Subscription made before the
// request that runs the program. A command that is not written yet is answered with
// ErrNotAvailableYet in dispatch.
package cmds
