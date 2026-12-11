// Package dapserver is the debuggee's end of the debugger protocol (specs/debugger.md
// sections 4, 5 and 13): the listener, the authentication of a client, the life of
// its session, and a dispatcher that maps the requests it sends onto the engine
// and onto handlers that other files register. It speaks DAP through
// internal/debugger/dapwire, and drives the engine of internal/debugger through the
// small interface Engine. It has no TUI and no command language.
//
// Importing the package starts no goroutine and opens no socket. New opens the
// listener and Start starts accepting: nothing exists before the debuggee
// is asked for it on the command line, and a New that fails leaves nothing behind.
//
// # Using it
//
// The engine takes its event handler when it is created, and the server takes the
// engine, so an EventSink goes between them (see EventSink):
//
//	sink := dapserver.NewEventSink()
//	eng, err := debugger.New(debugger.Config{
//		VM: m, Program: prog, WaitForStart: true, OnEvent: sink.Handle,
//	})
//	srv, err := dapserver.New(dapserver.Config{
//		Engine:  eng,
//		Events:  sink,
//		Addr:    "127.0.0.1:0",
//		Program: dapserver.ProgramInfo{Path: path, Args: args},
//		Stderr:  os.Stderr,
//	})
//	// Handler groups register here, and the lifecycle hooks.
//	go m.Run(nil)
//	err = srv.Start() // Prints the startup line.
//	...
//	srv.Close()
//
// # The session
//
// One connection is in one of three states:
//
//	pre-auth ──attach/launch, right token──► attached ──► closed
//	    │                                       │
//	    └──── anything else ───► closed         └─ configurationDone ─► configured
//
// Pre-auth. The server reads with a limit of 64 KiB per message, and the whole
// phase has one absolute deadline of 10 seconds, for reads and for writes (the
// replies of the phase too, so a peer that does not read cannot hold the server in
// one). The only request that is answered is initialize, once, with the
// capabilities of spec 13.2. attach or launch, which are the same, after it, with
// the right token, answers with a success response and then sends the initialized
// event, in that order on the wire. A wrong, missing or malformed token is answered
// with an error response, the same for all, and the connection is closed; the
// server then logs the peer's address (one line on Config.Stderr: never the token,
// never the frame) and waits one second before it admits another connection. The
// slot is given up and the pause begins in one step, and a connection is admitted or
// refused in one step with the look at the pause, so one that was accepted just
// before the failure cannot be admitted into the pause: it is refused, if it comes
// first, and waits, if it comes after. Everything else closes the connection and
// gets no answer: any other request,
// including a well-formed one (an unauthenticated peer is told as little as
// possible: the answer to initialize, and, for a failed attach, one generic error),
// a message that is not a request, a malformed or over-limit frame, a message that
// cannot be decoded, and the deadline. attach before initialize is "anything
// else".
//
// One client at a time. There is one slot, shared by the connection that
// authenticates and the client that is attached: at most one connection is ever
// past its first message. A connection that arrives while the slot is taken, by a
// client or by a peer that is still in pre-auth, is refused as spec 5 says: the
// server reads its first message (with the pre-auth limit and deadline), answers it
// with an error response ("busy") and closes; a peer that sends nothing in time, or
// something that cannot be answered, is closed in silence. A refused connection
// never gets as far as the token, so it learns nothing about it, and the attached
// client is not disturbed. The choice of one slot, and not of one connection in
// pre-auth beside one attached client, is deliberate: with two, a peer could try
// tokens while a client is attached, and the pause after a failed attempt would
// not bound the rate at which tokens are tried. At most 8 connections are refused
// at once; more are closed without being read. A peer that holds the slot by
// stalling in pre-auth holds it for no more than the 10 seconds, and a stalled peer
// is not told from a slow one: the answer to a client that finds the slot taken is
// to retry.
//
// Attached. The server reads with a limit of 16 MiB and no deadline (an idle client
// is not an error: the program may run for hours; a client that went away without a
// trace is found by TCP keep-alive in about 25 seconds). Every frame it writes
// has 30 seconds to be written, so that a client that stops reading is cut off, and
// does not hold anything up for ever. These rules replace the deadline of the
// phase before attach as soon as the token is accepted, before the attach hooks
// run: a slow hook, or a client that used most of its 10 seconds, does not make the
// response to attach fail. An error response is answered for what can be
// answered: a command that nothing handles, whether DAP has it or not (message
// "unsupported request", with the request's own request_seq and command), and
// arguments that do not decode. A frame that cannot be framed or decoded, or a
// message that is not a request, ends the session like a lost connection.
//
// configurationDone ends the configuration: the program starts if it was waiting
// at the gate (Engine.Start, with the client's stopOnEntry), and the events that
// were held for the client are sent, after the response. If the program is running
// already (--debug-nowait, or a client that attaches again) it starts nothing and
// succeeds.
//
// # What a client that attaches later learns
//
// The server keeps the picture of the program that the engine's events draw (it is
// fed every event, whether a client is attached or not). When a client attaches it
// is brought up to date from it, after configurationDone, like the stop of a
// program that has just been started: if the program is stopped, a stopped event
// with the reason, the coroutine and the breakpoints that were hit (as the stopped
// event that was forwarded to a client that was attached has them); if it has
// exited, exited and terminated. No
// event is held or lost: they go first, and what the program does from then on
// follows, in order. The client sees nothing but responses between initialized and
// the response to configurationDone, so it is never told of a stop before it has
// finished configuring. Using the server's picture, and not asking the engine
// when the client finishes configuring, means no stop is told twice or not at all
// when it races with the attach.
//
// A client that attaches after the program has exited is accepted. It is told
// exited and terminated after configurationDone, and can read bag3l/status (state
// "exited"): the server keeps answering as long as it runs.
//
// # Disconnecting
//
// There are three ways for a session to end (spec 5), and they leave different
// things behind:
//
//   - disconnect without terminateDebuggee (or with it absent: the debuggee was
//     not started by the debugger, since launch means the same as attach, so ending
//     it is not the default): the handlers end first (the requests that wait are
//     dropped, the context of the session is cancelled, and the handler that runs
//     is waited for until it returns), then the detach hooks run (the breakpoint
//     handlers remove everything they set there), the program resumes (it starts if
//     it never started, and continues if it is stopped; a stop that is on its way is
//     resumed when it arrives), the slot is released, the response is sent, and the
//     connection is closed. The listener keeps accepting. Because the slot is
//     released before the response, a client that attaches again as soon as it has
//     the response is accepted. The handlers end before anything else for two
//     reasons: a handler that was still running, or still to run, when the hooks
//     have removed everything could set it again, for a client that is gone; and
//     resuming the program waits for whatever the owner of the stop is running,
//     which can be the very handler that only its context stops. The requests that
//     were running or waiting are not answered: the response to disconnect is the
//     last thing the client is sent.
//
//   - disconnect with terminateDebuggee true, or terminate: Engine.Terminate. The
//     response is sent, exited and terminated follow when the engine produces them,
//     and the connection is closed after terminated has been sent, or when the
//     client closes it. If the program has exited already there is nothing to end
//     and no terminated to come, since the client has it, or is owed it: the
//     connection is closed after the response, and after what is owed.
//
//   - the connection is lost without a disconnect (end of stream, a reset, a framing
//     error): the state is preserved. A stopped program stays stopped, nothing is
//     resumed and nothing is removed (no hook of the detach kind runs; the hooks
//     for a lost connection do, once the handlers of the session have returned: the
//     connection is closed and their context is done), and the listener accepts a
//     new client, which, once it has configured, is told the stop.
//
// The exit code of the exited event is 0 when the program ended normally and 1
// when VM.Run returned an error, whatever it was, which is what the bag3l command
// itself exits with. Termination by the debugger is an error like the others.
//
// # Handlers
//
// Handler groups register what they handle with Register, one group to a file,
// before Start: a typed function from a request to a response. They never touch
// the connection. The server fills in the header of the response, turns the error
// a handler returns into an error response in one function (see RequestError),
// recovers a panic into one, and answers every command that has no handler with
// "unsupported request". Registered commands may not be the ones the server
// handles itself (initialize, attach, launch, configurationDone, disconnect and
// terminate); bag3l/status is registered by the server, with the same call.
//
// Lifecycle hooks (OnAttach, OnDetach, OnConnectionLost) tell a group when the
// client comes and goes. Every attach is paired with exactly one detach or
// one lost: a session that ends with a terminate is a lost one, and the server
// closing is neither. Session carries what the group needs of the client: the
// attach options (forwardOutput, sourceReferences, stopOnEntry) and the
// arguments of initialize (how it counts lines and columns).
//
// # Evaluation
//
// evaluate, setExpression, completions and setVariable, whose value is an expression, run
// the user's code in the stopped program (the handlers are in eval*.go and exec_stack.go,
// and RegisterExecution registers them). They call the engine with the context of the
// request, so that the end of the session ends the evaluation, and are registered
// DoNotHoldEvents: the events of the program go out while one runs. pause, terminate and
// disconnect are run by the goroutine that reads the connection, and reach the engine while
// one runs. A pause cancels the evaluation and the stop stays: the response of the
// evaluation is the error "cancelled". terminate, and disconnect with terminateDebuggee, end
// the program, and Engine.Terminate cancels the evaluation first and waits for it to end. A
// disconnect that detaches cancels it with the context of the session, and the request is not
// answered. The response of an evaluation that the end of the program cut short is written
// as soon as it is ready, which can be after the connection has been closed (it is closed
// when terminated has been sent): a client that ended the program does not wait for it.
//
// What a client controls is bounded. An expression, a value and the text of completions are
// at most 64 KiB, and a longer one is answered "invalid request" without being read. A result
// is described in a bounded number of characters, and its children are read in the pages that
// variables caps. The text of a compile error has at most 20 of its problems, and
// completions at most MaxCompletions items. The time that an evaluation takes is the
// engine's: none in the context repl, which a pause ends, and a second in the others.
//
// The failures are answered as eval_errors.go says: notStopped (the program is not stopped:
// it runs, has not started or has exited), "compile error" (the position of the problem is in
// the text, and in body.error.variables), "runtime error" (what the expression raised, with
// its stack), "timeout", "cancelled", "evaluation in progress", and "not an expression" for
// an assignment given to evaluate. dapwire has their messages and ids.
//
// # Events
//
// The engine's events are forwarded to the attached client, and to it only (never
// before authentication): Stopped as stopped (the reason's name, threadId the
// coroutine, allThreadsStopped, hitBreakpointIds the breakpoints that caused it, for
// a stop at an error the description, which is the kind of the error, and the text,
// which is its message: exec_exception.go, and for a stop at data breakpoints the description
// and the text that say what changed: exec_data.go), Continued as continued (allThreadsContinued),
// CoroutineStarted and CoroutineExited as thread (started, exited), Exited as exited and
// Terminated as terminated. Handler groups send the others with Server.SendEvent or
// Session.SendEvent (the execution group sends the breakpoint event, for a watchpoint that
// the engine removed). All events go through one ordered queue per client, which has
// one rule: an event that comes while a request is being handled is written after
// that request's response. A handler that resumes the program, or that starts it
// (configurationDone), is not overtaken by the stop it causes. The rule delays every
// event for as long as a handler runs, which for an evaluation of user code can be
// long: that is the price of never reordering, and a handler that can run long, and
// whose response causes no event that must follow it, is registered with
// DoNotHoldEvents, which keeps it from delaying anything.
//
// Sending an event only queues it: the call returns at once, whatever the client
// does, so the engine's event goroutine, the VM's and the handlers are never held up
// by a client that does not read (see Concurrency for who writes). The queue is
// bounded (65536 events): a client that lets that many pile up has its connection
// closed, as one that does not read for 30 seconds does.
//
// # Concurrency
//
// Each connection has a goroutine, which reads it, and, once attached, a worker
// goroutine, which handles the requests, one at a time, in the order they were
// read: their responses are written in that order. The goroutine that reads never
// runs a handler of a normal request. It hands the request to the worker, so that
// it can always read the next one. disconnect, terminate and the handlers
// registered Immediate (pause is one) are the exceptions: the goroutine that reads
// runs them, at once, even when the worker is busy with a slow handler, and their
// responses can overtake those of the requests that wait. A pause, then, reaches
// the engine while an evaluation runs. The worker's queue is bounded (1024
// requests): a client that sends more while a handler runs has its connection
// closed. The context of a request is done when the session ends, and a handler
// that can take long must watch it. A disconnect that detaches ends the session's
// handlers before it does anything else (see Disconnecting), and the hooks of the
// end of a session run after the handlers have returned, so a handler never runs
// beside a hook of its own session.
//
// Each attached client has one more goroutine, the writer of its events, which
// starts with the session and ends with it: the session's end closes the queue of
// events and the connection, and waits for it. It takes the events off the queue,
// in the order they were queued, and writes them, one at a time, and never while a
// request is being handled (see Events): the engine's event goroutine and
// everything else that sends an event only queues it. Responses are written by
// the worker or the reader. Every frame is one Write under the connection's write
// lock, so frames never mix, and sequence numbers increase in wire order. The rule
// of Events is about the events that come while a request is being handled: one that
// came just before it, and that the writer has taken off the queue already, is on
// its way, and may be written after the response.
//
// # Locks
//
// The order is: the hub's lock (one per server: the slot, the attached client, the
// picture of the program), then a client's outbox lock (the event queue and the
// holds on it), then the connection's write lock. The outbox lock is never held
// while a frame is written: the writer takes it to take an event off the queue and
// lets go of it before it writes, so the write lock is held by a write and by
// nothing else. Nothing that waits for something else is called with one of them
// held: the engine, a handler, a hook and a write to a client that can block (it
// ends at its deadline) are all called without the hub's lock. The server calls
// only engine methods that do not wait for the program (Start, Continue, Terminate,
// State, CurrentStop: Engine says so), and calls none of them with any of its own
// locks held, except the event handler, which holds none either. So a client that
// does not read delays nothing but its own writer: not the engine's event goroutine
// (it queues the events, and goes on), not the program, and not the engine's
// methods, and the engine's methods can never wait for the server.
//
// # Unix sockets
//
// A unix:PATH address is created with mode 0600 and is never reachable with another
// mode: see listenUnix. The abstract namespace is refused. The socket file is
// removed by Close, if it is still the one the server made.
package dapserver
