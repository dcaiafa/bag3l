// Package client is the debugger's end of the debugger protocol (specs/debugger.md
// sections 5, 13 and 14): the connection that the debugger process opens to a
// debuggee, authenticates and speaks DAP over, through internal/debugger/dapwire. It
// is what both front ends (the TUI and line mode) share, and it knows neither: no UI
// package is imported here, and a Conn holds nothing of the debugging session but the
// connection (the threads, the selected frame, the breakpoints and the sources are
// the session model's, which is built on it).
//
// Importing the package starts no goroutine and opens no socket. Connect does.
//
// # Connecting
//
// Connect dials the address (a TCP address or a Unix socket: Config.Addr has the
// forms, which are those of --debug-listen), and opens the session as spec 13.1 says:
// initialize, attach with the token, the initialized event. It then asks
// bag3l/status, and refuses a debuggee that speaks another version of the protocol
// than this client with a *VersionError (spec 13.5). A debuggee that is busy with
// another client (spec 5: one slot) is tried again a few times, after a random wait
// (Config.BusyRetries, Config.BusyDelay): the refusal is a transient state, as the
// peer that holds the slot may be only authenticating, or a client that is leaving.
// What it returns is attached, and the program has not been started or resumed: the
// caller sets the breakpoints and ends the configuration with ConfigurationDone, and
// the debuggee starts the program, if it was waiting. The attach options of the
// session are those of Config; the sources are always asked for with a
// sourceReference (spec 14).
//
// # Requests
//
// Call sends a request and waits for its response, and the other requests are Call
// with a type: Threads, StackTrace, Continue, Source, Coroutines and so on, one for
// each request that the debuggee handles, so that no caller builds a DAP message. A
// request takes a context. When it is done the request returns at once, and the
// response, if the debuggee sends one, is dropped on arrival: the connection is
// as it was, and the next request gets its own response. The debuggee is not told
// (the request may still be carried out). Any number of requests may be in flight,
// and the debuggee answers them in the order it read them, except pause, disconnect
// and terminate, which it answers at once. A request that the debuggee does not
// read, so that it cannot be written, fails after 30 seconds and ends the connection.
//
// A request that the debuggee answers with an error fails with a *RequestError,
// which wraps the class of the error that has one (ErrNotStopped, ErrBusy and so on).
// The requests that evaluate an expression (Evaluate, SetExpression, Completions, and
// SetVariable, whose value is one) need the program to be stopped, and fail with the
// classes of an evaluation as well: ErrEvalCompile, whose RequestError has the problems with
// their positions, and the position of the first in Variables, ErrEvalRuntime,
// ErrEvalTimeout, ErrEvalInProgress and ErrCancelled, which is what a Pause makes of an
// evaluation that it cut short.
//
// # Events
//
// The events of the debuggee arrive on Events, in order. The goroutine that reads the
// connection only queues them, so a consumer can make requests while it handles an
// event, and a slow one holds up nothing but itself (up to a bound).
//
// # Losing the connection
//
// A connection ends when Close or Detach is called, when the debuggee closes it after
// it has ended the session (the terminated event), and when it is lost: the debuggee
// went away, the network broke, or the debuggee sent what is not the protocol. Done is
// closed at that moment, which is the signal for a consumer that does not wait for
// anything else; the requests that were waiting, and the ones that follow, return Err,
// which is ErrClosed for an end that was expected, and otherwise an error that wraps
// ErrConnectionLost and the cause. When the debuggee ends the session or the
// connection is lost, the events that arrived are still delivered, and then Events is
// closed; Close drops them. A lost connection leaves the debuggee as it was, with its
// program stopped if it was stopped, and a client can attach again (spec 5).
//
// # Concurrency
//
// Everything on a Conn is safe for concurrent use. Close and Detach may be called
// from any goroutine, including the consumer of the events.
//
// # The session
//
// A Session is the model of the debugging session that both front ends share (spec
// 14), on top of a Conn that it owns: NewSession takes the attached Conn and starts the
// goroutine that drains its events, Start ends the configuration (after the breakpoints
// are set), and Close ends it all. It holds the coroutines; the selected coroutine and
// frame, with the stack of the coroutine; the breakpoint list; the watch expressions;
// the sources, and their text by checksum; the mode; and the run state: not started,
// running, stopped (why, and which breakpoints were hit), exited (the exit code) or
// disconnected (the error). The accessors return snapshots, and are safe for
// concurrent use. Close may be called at any time, from any goroutine: a Reattach that is
// in progress then fails with ErrSessionClosed, and the connection that it was given
// stays its caller's. The session parses no command and renders nothing.
//
// A stopped event makes the session fetch the coroutines and the stack of the one that
// stopped, and select that coroutine and its innermost frame of Bag3l code: the native
// frames on top are skipped. What a stop showed is gone when the program runs again (the
// continued event, or a continue or step that succeeded). The operations that need a
// stop (Continue, Next, StepIn, StepOut, SelectCoroutine, SelectFrame, Query) fail with
// a *StateError while it runs, which wraps ErrNotStopped.
//
// The breakpoints that a stop hit are those of the list that the event names, by the ids
// that the debuggee gave them: they are counted, and are in StopInfo.Breakpoints. A
// breakpoint that was added while the program ran may be hit before the answer that tells
// the session its id is recorded. The answer finds the stop that the program is in then,
// counts the hit and adds the breakpoint to the stop, which is told again as a
// StateChanged.
//
// Stale answers. A request about a stop that is answered after the program ran again
// has ids that are void and data that is out of date, and must never replace newer
// state. Every end of a stop (a resume, a new stop, the exit, the end of the connection)
// makes a new generation. What the session fetches for a stop, and what SelectCoroutine
// fetches, is applied to the model only if the generation is still the one it was asked
// in. Query, which a front end uses for its requests about a stop (scopes, variables),
// returns ErrStale if the generation changed while it ran, and its results are to be
// dropped. The operations that resume the program change the state when they succeed,
// unless the events have been taken first. Start is one of them, and does not mark as
// running a debuggee that Reattach has attached while it worked: that one has not been
// started.
//
// Notifications. A front end takes the changes from a Subscription, whose channel gets
// a typed Notification for each, in order. The session never waits for a subscriber, and
// never calls one: a notification is put in the subscription's buffer, so a subscriber
// cannot block the session or deadlock with it, and may call it from its own goroutine.
// One that lets the buffer fill is dropped (ErrLagged) and subscribes again.
//
// Breakpoints. The list is the session's, with ids of its own that do not change: the
// source breakpoints are sent a file at a time, the function and the instruction
// breakpoints as one set each, and what the debuggee made of each (bound or not, where,
// the message) is kept with it. A file is known by the path that the compiler recorded,
// which the session finds from the name it is given the way the debuggee does
// (internal/debugger/filematch), so that every spelling of a file is one set, and one
// does not replace what another sent. Because the list is complete, Reattach can send it
// to another debuggee, which is what a restart or a reconnection does. A debuggee keeps
// its breakpoints when the connection is lost, so it is also told what the list has not
// any more: the session remembers the sets that it sent, and Reattach sends each of them,
// empty if that is what the list says, and the function and the instruction sets always.
// A set whose request failed, or was ended by its context, may or may not have reached
// the debuggee, and is sent again with the next edit.
//
// Error filters. Which of the three filters of spec 9.4 (runtime, uncaught, throw) are on
// is the session's too: ErrorFilters reads the set and SetErrorFilters replaces it, in any
// state of the program and while there is no connection. A session starts with the defaults
// of the built-in client, runtime and uncaught on and throw off. The debuggee has them all
// off until it is told, so Start sends them, and Reattach sends them to the new debuggee,
// which is how a restart keeps what the user set; a change is sent at once. The debuggee
// turns them off when the client detaches, with the breakpoints.
//
// A stop at an error (the reason "exception") is fetched with the rest of the stop: the
// session asks exceptionInfo for the coroutine that stopped, and StopInfo.Exception says
// which filter stopped the program, the message of the error, whether a try/catch could
// catch it and whether one will. The raise-site stack is the stack of the stop, which has
// not been unwound.
//
// Data breakpoints. A watchpoint (spec 9.5) is an entry of the breakpoint list, of the kind
// DataBreakpoint, with an id of the same sequence, hits counted from hitBreakpointIds, and
// the commands that enable, disable and delete the others. It is made of a location that
// Conn.DataBreakpointInfo found, in a stop (AddDataBreakpoint), and the data breakpoints are
// sent as one set, the enabled ones, as the function breakpoints are. A stop at one (the
// reason "data breakpoint") is fetched with the rest of the stop: the session asks
// bag3l/status for the changes, and StopInfo.Changes has a change for each watchpoint that
// was hit, with the old and the new value of its location, the id of the entry in the list,
// and what it watches. A watchpoint is tied to the program that is running: when the debuggee
// removes one by itself, because the frame of its variable has exited or its coroutine has
// ended (the breakpoint event, reason "removed"), the entry leaves the list and the
// subscribers get a WatchpointRemoved notification, with the entry as it was. A Reattach
// sends the entries to the new debuggee with the rest of the list. A debuggee that is the
// same one, which the connection was lost to, still knows their locations and keeps them
// (their hit counts are the session's). Another run of the program, which is what a restart
// makes, does not know them: it answers each unverified, with a message, so the entries stay
// in the list, not bound, until they are deleted; they are not set again by themselves,
// since the variable that one watched belongs to the run that made it.
package client
