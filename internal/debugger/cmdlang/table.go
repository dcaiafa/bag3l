package cmdlang

import "slices"

// catchWords are the words catch accepts first: a filter, or on/off for all
// of them.
var catchWords = slices.Concat(catchFilters, onOff)

// commandTable is the command table: every command of spec 15, grouped by
// category in the order of the spec. Examples must parse as the command they
// belong to; a test checks it.
var commandTable = []CommandSpec{
	// Execution.
	{
		Name:     "continue",
		Short:    []string{"c"},
		Category: CategoryExecution,
		Usage:    "continue",
		Summary:  "Resume the program.",
		Help: `Resumes every coroutine. The program runs until it hits a breakpoint, a
watchpoint or an error stop, is paused with "pause", or exits.`,
		Examples: []string{"continue", "c"},
		parse:    parseNoArgs,
	},
	{
		Name:     "next",
		Short:    []string{"n"},
		Category: CategoryExecution,
		Usage:    "next [N]",
		Summary:  "Step over a line, N times.",
		Help: `Runs the selected coroutine to the next source line at the same or a
shallower call depth, so a call counts as a single step. With N, the
step is repeated N times (default 1).`,
		Examples:   []string{"next", "n 3"},
		Repeatable: true,
		parse:      parseCount,
		params:     []paramSpec{{Kind: ArgNone}},
	},
	{
		Name:     "step",
		Short:    []string{"s"},
		Category: CategoryExecution,
		Usage:    "step [N]",
		Summary:  "Step into.",
		Help: `Like "next", but stops inside the functions the line calls. Native
functions are never stepped into; a Bag3l callback they invoke is. With
N, the step is repeated N times (default 1).`,
		Examples:   []string{"step", "s 3"},
		Repeatable: true,
		parse:      parseCount,
		params:     []paramSpec{{Kind: ArgNone}},
	},
	{
		Name:     "finish",
		Short:    []string{"fin"},
		Category: CategoryExecution,
		Usage:    "finish",
		Summary:  "Step out; prints $ret.",
		Help: `Runs until the current function returns and stops at the instruction
after the call. The values it returned are shown as $ret.`,
		Examples:   []string{"finish", "fin"},
		Repeatable: true,
		parse:      parseNoArgs,
	},
	{
		Name:     "nexts",
		Category: CategoryExecution,
		Usage:    "nexts [N]",
		Summary:  "Statement-granularity variant of next.",
		Help: `Like "next", but stops at every statement start, even when the next
statement is on the same line. With N, the step is repeated N times
(default 1).`,
		Examples:   []string{"nexts", "nexts 2"},
		Repeatable: true,
		parse:      parseCount,
		params:     []paramSpec{{Kind: ArgNone}},
	},
	{
		Name:     "steps",
		Category: CategoryExecution,
		Usage:    "steps [N]",
		Summary:  "Statement-granularity variant of step.",
		Help: `Like "step", but stops at every statement start, even when the next
statement is on the same line. With N, the step is repeated N times
(default 1).`,
		Examples:   []string{"steps", "steps 2"},
		Repeatable: true,
		parse:      parseCount,
		params:     []paramSpec{{Kind: ArgNone}},
	},
	{
		Name:     "nexti",
		Short:    []string{"ni"},
		Category: CategoryExecution,
		Usage:    "nexti [N]",
		Summary:  "Step one instruction over calls.",
		Help: `Executes one IL instruction of the selected coroutine, treating a call
as a single instruction. With N, repeats N times (default 1). Works in
either mode but is most useful in IL mode.`,
		Examples:   []string{"nexti", "ni 4"},
		Repeatable: true,
		parse:      parseCount,
		params:     []paramSpec{{Kind: ArgNone}},
	},
	{
		Name:     "stepi",
		Short:    []string{"si"},
		Category: CategoryExecution,
		Usage:    "stepi [N]",
		Summary:  "Step one instruction into calls.",
		Help: `Executes one IL instruction of the selected coroutine and enters the
callee when it is a call. With N, repeats N times (default 1). Works in
either mode but is most useful in IL mode.`,
		Examples:   []string{"stepi", "si 4"},
		Repeatable: true,
		parse:      parseCount,
		params:     []paramSpec{{Kind: ArgNone}},
	},
	{
		Name:     "pause",
		Category: CategoryExecution,
		Usage:    "pause",
		Summary:  "Stop the program.",
		Help: `Stops every coroutine before the next instruction that would run.
Ctrl-C does the same; while an expression is being evaluated it cancels
the evaluation instead.`,
		Examples: []string{"pause"},
		parse:    parseNoArgs,
	},
	{
		Name:     "restart",
		Short:    []string{"r"},
		Category: CategoryExecution,
		Usage:    "restart",
		Summary:  "Launch mode: restart the program.",
		Help: `Kills the debuggee, starts it again with the same arguments and
re-applies the breakpoints and watch expressions.`,
		Examples:   []string{"restart", "r"},
		LaunchOnly: true,
		parse:      parseNoArgs,
	},
	{
		Name:     "reconnect",
		Category: CategoryExecution,
		Usage:    "reconnect",
		Summary:  "Attach mode: connect to the debuggee again.",
		Help: `Connects to the debuggee again, with the address and the token of the
first connection, after that was lost or ended. The debuggee keeps what
it had when a connection is lost, so a program that was stopped is still
stopped; the breakpoints of the client are sent to it again.`,
		Examples:   []string{"reconnect"},
		AttachOnly: true,
		parse:      parseNoArgs,
	},
	{
		Name:     "signal",
		Category: CategoryExecution,
		Usage:    "signal SIG",
		Summary:  "Launch mode: send a signal.",
		Help: `Delivers a signal to the debuggee process. SIG is a signal name such as
SIGINT or SIGTERM; the SIG prefix and the case are optional.`,
		Examples:   []string{"signal SIGTERM", "signal int"},
		LaunchOnly: true,
		parse:      parseSignal,
		params:     []paramSpec{{Kind: ArgKeyword, Keywords: signalNames}},
	},
	{
		Name:     "kill",
		Category: CategoryExecution,
		Usage:    "kill",
		Summary:  "Terminate the debuggee.",
		Help: `Terminates the debuggee. The client stays open and shows the exit code
and the output; in launch mode, "restart" starts the program again.`,
		Examples: []string{"kill"},
		parse:    parseNoArgs,
	},
	{
		Name:     "detach",
		Category: CategoryExecution,
		Usage:    "detach",
		Summary:  "Disconnect, leave the debuggee running.",
		Help: `Removes every breakpoint and watchpoint, lets the program run on and
disconnects. The debuggee keeps listening, so a client can attach again.`,
		Examples: []string{"detach"},
		parse:    parseNoArgs,
	},
	{
		Name:     "quit",
		Short:    []string{"q"},
		Category: CategoryExecution,
		Usage:    "quit",
		Summary:  "Launch: kill, exit. Attach: detach, exit.",
		Help: `In launch mode the debuggee is killed. In attach mode the client
detaches and the debuggee keeps running. Asks for confirmation when the
program is stopped.`,
		Examples: []string{"quit", "q"},
		parse:    parseNoArgs,
	},

	// Breakpoints.
	{
		Name:     "break",
		Short:    []string{"b"},
		Category: CategoryBreakpoints,
		Usage:    "break [LOC]",
		Summary:  "Set a breakpoint (default: current line).",
		Help: `Sets a breakpoint at LOC, or at the current line of the selected frame
when LOC is omitted. LOC is one of the forms listed under "Locations" in
"help". FILE:N:C sets an inline breakpoint on the statement that starts
at or after column C of line N. A line with no statement binds to the
next line that has one.`,
		Examples: []string{
			"break",
			"break 12",
			"break +3",
			"break wc.b3:12",
			"break wc.b3:12:7",
			"break count",
			"break str.split",
			"break *count+4",
			"b wc.b3:12",
		},
		parse:  parseBreak,
		params: []paramSpec{{Kind: ArgLocation}},
	},
	{
		Name:     "watch",
		Category: CategoryBreakpoints,
		Usage:    "watch LVALUE",
		Summary:  "Set a data breakpoint.",
		Help: `Stops when the value stored in LVALUE changes: a local, parameter,
capture or global, a list element such as xs[i], or a map entry such as
m.k or m["k"]. Changes are found by comparing values after each
instruction. Changing the contents of a collection held in a watched
variable does not trigger it: watch the element instead. While a
watchpoint is active the program runs several times slower.`,
		Examples: []string{"watch n", "watch xs[2]", "watch cfg.retries"},
		lex:      lexExpr,
		parse:    parseWatch,
		params:   []paramSpec{{Kind: ArgExpr, Rest: true}},
	},
	{
		Name:     "catch",
		Category: CategoryBreakpoints,
		Usage:    "catch [runtime|uncaught|throw] [on|off]",
		Summary:  "Show or change error filters.",
		Help: `Error filters decide which errors stop the program:

  runtime   uncatchable runtime errors: nil dereference, division by
            zero, stack overflow, type errors (default: on)
  uncaught  a throw that no enclosing try will catch (default: on)
  throw     every throw, caught or not (default: off)

"catch" shows all filters and "catch FILTER" shows one. Add on or off
to change a filter: "catch throw on". Without a filter name, on and
off apply to all of them: "catch off".`,
		Examples: []string{
			"catch",
			"catch throw",
			"catch throw on",
			"catch runtime off",
			"catch off",
		},
		parse: parseCatch,
		params: []paramSpec{
			{Kind: ArgKeyword, Keywords: catchWords},
			{Kind: ArgKeyword, Keywords: onOff, After: catchFilters},
		},
	},
	{
		Name:     "breakpoints",
		Short:    []string{"bl"},
		Category: CategoryBreakpoints,
		Usage:    "breakpoints",
		Summary:  "List breakpoints, watchpoints and hit counts.",
		Help: `Shows the id, kind, location, enabled state and hit count of every
breakpoint and watchpoint.`,
		Examples: []string{"breakpoints", "bl"},
		parse:    parseNoArgs,
	},
	{
		Name:     "delete",
		Short:    []string{"d"},
		Category: CategoryBreakpoints,
		Usage:    "delete [ID…]",
		Summary:  "Delete (all if no id, with confirmation).",
		Help: `Deletes the breakpoints and watchpoints with the given ids, separated by
blanks. Without ids, deletes all of them after asking for confirmation.`,
		Examples: []string{"delete 2", "delete 1 3", "delete", "d 2"},
		parse:    parseDelete,
		params:   []paramSpec{{Kind: ArgBreakpointID, Variadic: true}},
	},
	{
		Name:     "enable",
		Category: CategoryBreakpoints,
		Usage:    "enable ID…",
		Summary:  "Enable breakpoints.",
		Help: `Enables the breakpoints and watchpoints with the given ids, separated by
blanks.`,
		Examples: []string{"enable 2", "enable 1 3"},
		parse:    parseToggle,
		params:   []paramSpec{{Kind: ArgBreakpointID, Variadic: true}},
	},
	{
		Name:     "disable",
		Category: CategoryBreakpoints,
		Usage:    "disable ID…",
		Summary:  "Disable breakpoints without deleting them.",
		Help: `Disables the breakpoints and watchpoints with the given ids, separated
by blanks. They keep their ids and can be enabled again.`,
		Examples: []string{"disable 2", "disable 1 3"},
		parse:    parseToggle,
		params:   []paramSpec{{Kind: ArgBreakpointID, Variadic: true}},
	},
	{
		Name:     "clear",
		Category: CategoryBreakpoints,
		Usage:    "clear LOC",
		Summary:  "Delete breakpoints at a location.",
		Help: `Deletes every breakpoint set at LOC (see "Locations" in "help"). To
delete by id, use "delete".`,
		Examples: []string{"clear wc.b3:12", "clear count"},
		parse:    parseClear,
		params:   []paramSpec{{Kind: ArgLocation}},
	},

	// Stack and coroutines.
	{
		Name:     "backtrace",
		Short:    []string{"bt"},
		Category: CategoryStack,
		Usage:    "backtrace [-a] [N]",
		Summary:  "Call stack; -a for all coroutines.",
		Help: `Shows the call stack of the selected coroutine, innermost frame first.
With -a, shows the stacks of all coroutines. With N, shows only the
innermost N frames of each stack.`,
		Examples:      []string{"backtrace", "bt", "bt 5", "bt -a", "bt -a 3"},
		parse:         parseBacktrace,
		flags:         []flagSpec{{Name: "-a"}},
		flagsAnywhere: true,
		params:        []paramSpec{{Kind: ArgNone}},
	},
	{
		Name:     "frame",
		Short:    []string{"f"},
		Category: CategoryStack,
		Usage:    "frame [N]",
		Summary:  "Show or select a frame.",
		Help: `Without N, shows the selected frame. With N, selects frame N of the
selected coroutine; frame 0 is the innermost.`,
		Examples: []string{"frame", "f 1"},
		parse:    parseFrame,
		params:   []paramSpec{{Kind: ArgNone}},
	},
	{
		Name:     "up",
		Category: CategoryStack,
		Usage:    "up [N]",
		Summary:  "Select the caller's frame.",
		Help:     `Selects the frame N levels towards the caller (default 1) and shows it.`,
		Examples: []string{"up", "up 2"},
		parse:    parseCount,
		params:   []paramSpec{{Kind: ArgNone}},
	},
	{
		Name:     "down",
		Category: CategoryStack,
		Usage:    "down [N]",
		Summary:  "Select the callee's frame.",
		Help:     `Selects the frame N levels towards the callee (default 1) and shows it.`,
		Examples: []string{"down", "down 2"},
		parse:    parseCount,
		params:   []paramSpec{{Kind: ArgNone}},
	},
	{
		Name:     "coroutines",
		Short:    []string{"cos"},
		Category: CategoryStack,
		Usage:    "coroutines",
		Summary:  "List coroutines.",
		Help: `Lists every coroutine with its state (running, ready, blocked or exited)
and its top location. A blocked coroutine shows the native function it
is blocked in.`,
		Examples: []string{"coroutines", "cos"},
		parse:    parseNoArgs,
	},
	{
		Name:     "coroutine",
		Short:    []string{"co"},
		Category: CategoryStack,
		Usage:    "coroutine [ID]",
		Summary:  "Show or select a coroutine.",
		Help: `Without ID, shows the selected coroutine. With ID, selects it: the stack
and variable commands then refer to it. Selecting a coroutine does not
change which one runs next.`,
		Examples: []string{"coroutine", "co 3"},
		parse:    parseCoroutine,
		params:   []paramSpec{{Kind: ArgCoroutineID}},
	},

	// Data.
	{
		Name:     "print",
		Short:    []string{"p"},
		Category: CategoryData,
		Usage:    "print [-d N] [-x] [-r] [--] EXPR",
		Summary:  "Evaluate and pretty-print.",
		Help: `Evaluates the Bag3l expression EXPR in the selected frame and prints
the value. The expression may call functions; their side effects are
real.

  -d N   show at most N levels of nesting (0 shows only the summary)
  -x     show integers in hexadecimal
  -r     show a string value raw: all of its text, without quotes

The flags come before the expression. To print an expression that
starts with -d, -x or -r, put -- before it: print -- -x`,
		Examples: []string{
			"print path",
			"print -x n",
			"print -d 2 cfg",
			"print -r line",
			"print -x -d 1 xs",
			"print -- -x",
			"p len(totals)",
		},
		lex:    lexExpr,
		parse:  parsePrint,
		flags:  []flagSpec{{Name: "-d", Value: true}, {Name: "-r"}, {Name: "-x"}, {Name: "--"}},
		params: []paramSpec{{Kind: ArgExpr, Rest: true}},
	},
	{
		Name:     "set",
		Category: CategoryData,
		Usage:    "set LVALUE = EXPR",
		Summary:  "Assign.",
		Help: `Evaluates EXPR in the selected frame and assigns the value to LVALUE: a
local, parameter, capture or global, a list element or a map entry. Any
lvalue expression works: set cfg.retries[0] = n + 1

The command is split at the first "=" that is not part of ==, !=, <= or
>= and is not inside brackets or a string. Compound assignments such as
+= are not supported.`,
		Examples: []string{"set n = 0", "set xs[1] = n + 1", `set cfg.name = "x"`},
		lex:      lexExpr,
		parse:    parseSet,
		params:   []paramSpec{{Kind: ArgExpr, Rest: true, Assign: true}},
	},
	{
		Name:     "whatis",
		Category: CategoryData,
		Usage:    "whatis EXPR",
		Summary:  "Type of the value.",
		Help:     `Evaluates EXPR in the selected frame and prints the type of its value.`,
		Examples: []string{"whatis path", "whatis xs[0]"},
		lex:      lexExpr,
		parse:    parseExpr,
		params:   []paramSpec{{Kind: ArgExpr, Rest: true}},
	},
	{
		Name:     "display",
		Category: CategoryData,
		Usage:    "display EXPR",
		Summary:  "Show EXPR at every stop.",
		Help: `Adds EXPR to the watch expressions. They are evaluated and shown every
time the program stops. Remove one with "undisplay".`,
		Examples: []string{"display n", "display len(totals)"},
		lex:      lexExpr,
		parse:    parseExpr,
		params:   []paramSpec{{Kind: ArgExpr, Rest: true}},
	},
	{
		Name:     "undisplay",
		Category: CategoryData,
		Usage:    "undisplay [N]",
		Summary:  "Remove a watch expression.",
		Help:     `Removes watch expression number N. Without N, removes all of them.`,
		Examples: []string{"undisplay 2", "undisplay"},
		parse:    parseUndisplay,
		params:   []paramSpec{{Kind: ArgDisplayID}},
	},
	{
		Name:     "locals",
		Category: CategoryData,
		Usage:    "locals",
		Summary:  "Locals of the selected frame.",
		Help: `Shows $ret or $error when present, the parameters, and the named locals
in scope at the current instruction of the selected frame.`,
		Examples: []string{"locals"},
		parse:    parseNoArgs,
	},
	{
		Name:     "args",
		Category: CategoryData,
		Usage:    "args",
		Summary:  "Arguments of the selected frame.",
		Help: `Shows the arguments of the selected frame. For a native function they
are shown as arg0 to argN.`,
		Examples: []string{"args"},
		parse:    parseNoArgs,
	},
	{
		Name:     "captures",
		Category: CategoryData,
		Usage:    "captures",
		Summary:  "Captured variables of the selected frame.",
		Help: `Shows the variables the function of the selected frame captured from
the functions around it, by name.`,
		Examples: []string{"captures"},
		parse:    parseNoArgs,
	},
	{
		Name:     "globals",
		Category: CategoryData,
		Usage:    "globals [PKG]",
		Summary:  "Package globals.",
		Help: `Shows the named globals of package PKG, or of the package of the
selected frame when PKG is omitted.`,
		Examples: []string{"globals", "globals str", "globals path/filepath"},
		parse:    parseGlobals,
		params:   []paramSpec{{Kind: ArgPackage}},
	},
	{
		Name:     "stack",
		Category: CategoryData,
		Usage:    "stack",
		Summary:  "IL operand stack of the selected frame.",
		Help: `Shows every slot of the selected frame from its arguments up to the
stack pointer, labelled arg, local or tmp, with the raw content of the
slot.`,
		Examples: []string{"stack"},
		parse:    parseNoArgs,
	},
	{
		Name:     "regs",
		Category: CategoryData,
		Usage:    "regs",
		Summary:  "Frame registers.",
		Help: `Shows ip, sp, bp, nArg, argSlots, nLocals, the try depth, the pending
defers and the call depth of the selected frame.`,
		Examples: []string{"regs"},
		parse:    parseNoArgs,
	},

	// Code.
	{
		Name:     "list",
		Short:    []string{"l"},
		Category: CategoryCode,
		Usage:    "list [LOC]",
		Summary:  "Show source around LOC, or keep listing.",
		Help: `Shows the source lines around LOC (see "Locations" in "help"). Without
LOC, continues the previous listing.`,
		Examples: []string{
			"list",
			"list 40",
			"list +10",
			"list -10",
			"list wc.b3:12",
			"list count",
			"l",
		},
		Repeatable: true,
		parse:      parseList,
		params:     []paramSpec{{Kind: ArgLocation}},
	},
	{
		Name:     "disassemble",
		Short:    []string{"dis"},
		Category: CategoryCode,
		Usage:    "disassemble [FUNC|LOC]",
		Summary:  "Disassemble a function (default: current).",
		Help: `Disassembles the function named FUNC, or the function that contains LOC
(see "Locations" in "help"). Without an argument, disassembles the
function of the selected frame. The current ip and the breakpoints are
marked.`,
		Examples: []string{"disassemble", "dis count", "dis wc.b3:12", "dis *count+4"},
		parse:    parseDisassemble,
		params:   []paramSpec{{Kind: ArgLocation}},
	},
	{
		Name:     "info",
		Category: CategoryCode,
		Usage:    "info sources|functions [RE]|packages",
		Summary:  "Program structure.",
		Help: `  info sources         the source files of the program
  info functions [RE]  the functions, only those whose name matches the
                       regular expression RE if given
  info packages        the packages, with their imports and globals

A subcommand may be abbreviated: info func ^str`,
		Examples: []string{
			"info sources",
			"info functions",
			"info functions ^str",
			"info func split$",
			"info packages",
		},
		parse: parseInfo,
		params: []paramSpec{
			{Kind: ArgKeyword, Keywords: infoKinds},
			{Kind: ArgNone, Rest: true},
		},
	},
	{
		Name:     "status",
		Category: CategoryCode,
		Usage:    "status",
		Summary:  "Session state.",
		Help: `Shows the state of the session: whether the program is running or
stopped and why, the selected coroutine and frame, and the mode.`,
		Examples: []string{"status"},
		parse:    parseNoArgs,
	},

	// Client.
	{
		Name:     "mode",
		Category: CategoryClient,
		Usage:    "mode source|il",
		Summary:  "Switch mode.",
		Help: `Switches between source mode and IL mode. The mode decides what the
unqualified stepping keys do and which views are shown; "step" and
"stepi" work in either mode.`,
		Examples: []string{"mode il", "mode source"},
		parse:    parseMode,
		params:   []paramSpec{{Kind: ArgKeyword, Keywords: modeNames}},
	},
	{
		Name:     "source",
		Category: CategoryClient,
		Usage:    "source FILE",
		Summary:  "Run commands from a file.",
		Help: `Runs the commands in FILE like a script: one command per line, "#"
starts a comment and ";" separates commands on a line. A command that
starts with "-" does not stop the script when it fails.`,
		Examples: []string{"source setup.cmds"},
		parse:    parseSource,
		params:   []paramSpec{{Kind: ArgFile, Rest: true}},
	},
	{
		Name:     "stdin",
		Category: CategoryClient,
		Usage:    "stdin TEXT",
		Summary:  "Launch mode: send a line to the debuggee.",
		Help: `Sends TEXT and a newline to the standard input of the debuggee. TEXT is
the rest of the line, verbatim, after the one blank that follows the
command: ";" and "#" mean nothing in it, so stdin must be the last
command of a ";" list.`,
		Examples:   []string{"stdin hello world", "stdin 42"},
		LaunchOnly: true,
		lex:        lexVerbatim,
		parse:      parseStdin,
	},
	{
		Name:     "layout",
		Category: CategoryClient,
		Usage:    "layout NAME",
		Summary:  "TUI only: switch layout.",
		Help: `Switches the TUI to the layout NAME. The predefined layouts are default,
il, wide (code and console only) and data (a large variables pane).`,
		Examples: []string{"layout il", "layout default"},
		TUIOnly:  true,
		parse:    parseLayout,
		params:   []paramSpec{{Kind: ArgLayout}},
	},
	{
		Name:     "focus",
		Category: CategoryClient,
		Usage:    "focus PANE",
		Summary:  "TUI only: focus a pane.",
		Help: `Moves the focus to the pane PANE: Source, Disassembly, Variables, Watch,
IL Stack, Stack, Coroutines, Breakpoints, Output or Console.`,
		Examples: []string{"focus source", "focus IL Stack"},
		TUIOnly:  true,
		parse:    parseFocus,
		params:   []paramSpec{{Kind: ArgPane, Rest: true}},
	},
	{
		Name:     "help",
		Category: CategoryClient,
		Usage:    "help [CMD]",
		Summary:  "Help.",
		Help: `Without CMD, lists all commands. With CMD, a command name or an
abbreviation of one, shows its usage and examples.`,
		Examples: []string{"help", "help break", "help bt"},
		parse:    parseHelp,
		params:   []paramSpec{{Kind: ArgCommand}},
	},
}
