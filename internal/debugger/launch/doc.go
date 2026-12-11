// Package launch starts a debuggee for the debugger, as "bag3l --debug" does (specs/debugger.md
// section 4, "Launch"): it runs the bag3l command as a child process that listens for a
// debugger, attaches a session to it, and does what launch mode adds to the commands of
// the debugger (restart, signal and stdin, section 15). It is process management and
// nothing else: it renders nothing, reads no commands, imports no UI package, and attaches
// with the primitives of internal/debugger/client that "bag3l --debug-attach" uses.
//
// # Using it
//
// Start takes a Config and returns a Launcher, which has the session, attached to a
// debuggee that has not started its program: the caller makes the front end, with the
// Launcher as the Launch of internal/debugger/cmds, and then starts the program
// (Session.Start), as attach does. Exit says how the process of the debuggee ended, for
// the exit status of the command. Close ends it all.
//
// # What it does
//
// The private directory is made (mode 0700) under $XDG_RUNTIME_DIR, or in the temporary
// directory of the system, or in /tmp: the first that leaves a path short enough for the
// socket, which holds some 100 bytes, less what the debuggee needs to bind it (it binds
// it in a hidden directory next to the one it was given: internal/debugger/dapserver).
// The token (128 random bits, hex) is in a file there (mode 0600). The debuggee is the
// bag3l command (os.Executable, unless Config says another) run with
// --debug-listen=unix:DIR/sock, --debug-token-file=DIR/token and Config.Args. Its standard
// input is a pipe, or a file (Config.StdinFile), and its output is read from pipes.
//
// Start connects as soon as the socket exists, trying until it takes the connection or the
// debuggee ends: one that does (a compile error, a wrong flag) is an *ExitError with its
// exit code, after what it wrote has been delivered. The debuggee is not asked to forward
// its output, as in attach: the pipes carry it, and also what the processes that it starts
// write on its file descriptors, so nothing is shown twice.
//
// # Output
//
// Config.Output is called with what the debuggee writes on each stream, in order within a
// stream; the order between the two streams is the order in which they were read. A
// goroutine reads each, and the stops and the exit of the program arrive on the session,
// which is another path: what the caller shows has the order of arrival, not the order in
// which the debuggee did them, unless it has Settle called before it shows what the
// session tells. The line that the debuggee writes when it begins to listen is the
// launcher's, and is dropped. A character that two reads split is passed on whole.
//
// Settle reads what the pipes have already, which is everything that the program wrote
// before a stop or an exit that the session has told of, and passes it on before it
// returns. The reads of the goroutine that waits for the pipes and of Settle exclude one
// another, so that nothing is passed on out of order. The pipes do not have to end for
// that, which they do not until the debuggee has gone: a debuggee whose program has ended
// waits for its debugger to leave.
//
// # The debuggee and the debugger
//
// The debuggee is in a process group of its own: the Ctrl-C of a terminal, which goes to
// the group in front, does not reach it, and for the debugger it means pause (spec 14).
// Signal and the kills of Close and Restart go to the group, so that what the program
// started gets them too.
//
// A debuggee must not outlive its debugger. On Linux the kernel ends it when the debugger
// dies, however it dies (Pdeathsig, SIGKILL); that is when the thread that started the
// process ends, so a goroutine locked to its thread starts and waits for the process.
// The pipe of its standard input is closed by the kernel too, so a program that reads it
// finds the end. The other Unix systems have the pipe only: a debugger that dies without
// running its deferred functions (SIGKILL) leaves the debuggee, with the state it was
// in, and this is a gap of launch mode there. Nowhere can a killed debugger remove the
// private directory, and the processes of the group other than the debuggee outlive it.
// Where there are no Unix sockets and process groups (Windows) Start fails with
// errors.ErrUnsupported.
//
// # Ending and restarting
//
// Close ends the session, which for the debuggee is a debugger that left, and then the
// process. One whose program has ended waits for its debugger to go, two seconds at most:
// it is given three to end by itself, and its exit code is the program's. Any other is
// killed, with its group, and Exit says so. What it wrote is delivered before Close
// returns, and nothing after. The directory is removed.
//
// Restart kills the debuggee, starts the program again with the same arguments and the
// same directory, sets the session to the new debuggee (Session.Reattach sends it the
// breakpoints and the error filters) and starts the program, stopping at the entry if
// Config says so. A program
// that does not compile any more is an *ExitError, and Restart can be tried again.
package launch
