// Package linemode is the line-oriented front end of the debugger (docs/debugger.md
// section 17): a prompt that reads commands of the command language
// (internal/debugger/cmdlang), has them run by the executor (internal/debugger/cmds)
// against the session (internal/debugger/client), and shows what comes of it as text. It
// is the front end of "bag3l attach" and of "bag3l debug", until the TUI exists; the TUI is
// another front end of the same session and executor, and shares none of this code.
//
// # Using it
//
// New takes a Config: the session, the executor, where the commands are read from and
// where everything is written, whether those are terminals, the prompt, and a channel
// that delivers Ctrl-C. It subscribes to the session at once, so it is made before
// Session.Start. After Start, AwaitStop waits for the stop at the entry of the program (a
// program that was asked to stop there, and has not started), and shows it; Run then
// reads and runs commands until the user quits or the input ends, and says which
// (QuitResult says what a quit did to the debuggee). RunScript runs the commands of a
// text, which is what --init, --exec and the source command are: a command that fails
// ends it, unless it starts with "-" (spec 17). The code that launches a debuggee and
// captures its output hands it to DebuggeeOutput.
//
// The front end closes neither the session nor the executor, and does not detach: that is
// for the code that knows what the end of the input means (attach mode detaches, and leaves
// the program as it found it).
//
// # What is shown
//
// Where spec 17 is silent, these are the choices.
//
//   - A stop is a line with the reason and the place, as in the example of the spec, then
//     the line of the source, "N", a tab and the text, or in IL mode the instruction, as
//     "FUNCTION+IP", a tab and its text. The reasons are Breakpoint N, Watchpoint N,
//     Step, Entry, Paused and Error. finish adds the values of $ret. The arguments in the
//     line are those of the function, as args gives them. The expressions of display follow
//     the notice of the stop, one on each line as "1: n = 3", and as "2: x = <error: ...>"
//     for one that fails. Every stop that is shown has them, a command's own as well: the
//     executor evaluates them in the frame that the stop selected (cmds.Executor.Displays),
//     and a program that has run again, or ended, by then has no display to show.
//   - A command's own stop is shown once, as its answer, and so is the exit. The stops that
//     no command asked for are shown as they happen, and so is the output of the debuggee,
//     while a command runs and while the prompt waits: the text starts a line of its own,
//     and the prompt is written again after it. What a terminal has of the line that is
//     being typed stays on the screen where it was.
//   - The output of the debuggee is shown as it is on a terminal, and otherwise with each
//     of its lines prefixed out| or err|. A notice of the debuggee ("console") is a line
//     of its own, without a prefix, such as the report of a coroutine that ended in an error.
//   - Errors are written to the output as "Error: ..." (with the place in the script, for a
//     command of a script), and so is everything else: there is one stream, in order.
//   - Ctrl-C ends the wait for the program, and pauses it (spec 14); when no command waits it
//     pauses a program that runs, and otherwise does nothing but show the prompt again. It
//     never reaches the debuggee. A command that resumes the program (continue, the steps,
//     finish) is not ended before the session says that the program runs: the request may
//     be on its way, and the session says stopped until the debuggee has answered it, so
//     ending the command then would drop the resume, or leave the program running with no
//     pause. The first Ctrl-C waits for that and pauses the program once it runs, unless it
//     has stopped again by then, and a second one ends the command at once.
//   - A command that needs consent (delete without ids, quit while the program is stopped)
//     asks on a terminal, and is taken as agreed otherwise, with the question on the output
//     and the answer. A script is taken as agreeing too.
//   - An empty line repeats the last stepping command or list; the repeat of list goes on
//     where it ended (spec 15).
//   - print writes the summary of the value on a line, and below it its parts, indented by
//     two spaces for each level, "name = summary" with the names aligned, as deep as the
//     answer has them; a value with more parts than the answer holds ends its list with
//     "(N more not shown)". A string asked for raw is its text as it is. set writes
//     "lvalue = value", whatis the type, display the new expression as a stop shows it
//     (or "Display N: expr" if the program is not stopped), and undisplay "Deleted display N".
//   - Columns are aligned, in the style of the example: backtrace, breakpoints, coroutines and
//     the listings of info. The lines of list and disassemble are marked B where a breakpoint
//     is and > where the selected frame is.
//   - At the end of the input a newline ends the line of the prompt, which a terminal does
//     not echo, if there is a prompt. Nothing else is written for it.
//   - What quit asks for is not news: while it runs, nothing is shown of the end of the
//     program or of the session, and nothing is after it. The program's own output is.
//   - A wait that the end of the debugger cuts short (the context of the command is done)
//     is not shown as an error of the command: whoever ends the debugger says why.
//   - The output of the debuggee is read apart from the notifications of the session, and
//     can be behind them. Config.Settle, which the code that captures the output gives, is
//     called before a stop, the exit or an event of a coroutine is shown, so that the
//     output written before it is shown first. What the program writes after an event that
//     does not stop it (a coroutine that starts) can still come before the event.
//
// # Text of the debuggee
//
// Everything that comes from the debuggee or from its files is passed through Sanitize before it
// is shown (spec 16.4), whatever it is: source, names, values, messages, output. A new
// result is rendered by one function of render.go, and sanitizes each string of it that
// the debuggee gave. The rendering is separate from the loop: the loop gives a renderer
// what it has to show, and writes what it returns.
//
// # JSON
//
// Config.JSON swaps the text renderer for the one of render_json.go, which writes one JSON
// object per line and nothing else (spec 17.1): the answers of the commands, made of the
// result types of internal/debugger/cmds, which are the schema, the events, and the errors.
// There is no prompt and no question: a command that needs consent is taken as agreed, and a
// notice says so. The strings of the debuggee are not passed through Sanitize but are
// JSON-encoded, which escapes the control characters, DEL and the C1 controls: the stream is
// data, and cannot drive a terminal that shows it. The output of the debuggee is made into
// one object for each line, which it takes to complete it; a line that has no end when
// something else is written is made into an object without one. A new result type needs no
// code: it is marshaled, unless its fields are named "type", "command" or "kind", which
// the object has already (Help.Command is "topic", and the type of a value is "typeName" in
// the answer of whatis); the harness in tests/debugger requires that no member is there
// twice. The display expressions of a stop are the member "displays" of its object, a list of
// the cmds.Display of the stop, where spec 17.1 has no object for them.
package linemode
