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
//     line are those of the function, as args gives them. The expressions of display are
//     to follow (T5.4).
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
//     never reaches the debuggee.
//   - A command that needs consent (delete without ids, quit while the program is stopped)
//     asks on a terminal, and is taken as agreed otherwise, with the question on the output
//     and the answer. A script is taken as agreeing too.
//   - An empty line repeats the last stepping command or list; the repeat of list goes on
//     where it ended (spec 15).
//   - Columns are aligned, in the style of the example: backtrace, breakpoints, coroutines and
//     the listings of info. The lines of list and disassemble are marked B where a breakpoint
//     is and > where the selected frame is.
//   - At the end of the input a newline ends the line of the prompt, which a terminal does
//     not echo, if there is a prompt. Nothing else is written for it.
//
// # Text of the debuggee
//
// Everything that comes from the debuggee or from its files is passed through Sanitize before it
// is shown (spec 16.4), whatever it is: source, names, values, messages, output. A new
// result is rendered by one function of render.go, and sanitizes each string of it that
// the debuggee gave. The rendering is separate from the loop: the loop gives a renderer
// what it has to show, and writes what it returns. --json is a renderer to come.
package linemode
