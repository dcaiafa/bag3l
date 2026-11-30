// Package cmdlang is the command language of the Bag3l debugger client (spec
// 15): the one language shared by the TUI prompt, line mode, --exec strings
// and --init files. It parses, abbreviates, completes and documents commands.
// It executes nothing, and it is pure: it works on strings, uses only the
// standard library, and imports no other debugger package, no TUI package,
// nothing of the VM and nothing of the network. All its functions are safe
// for concurrent use.
//
// # Entry points
//
// ParseLine parses one command and ParseScript splits and parses a script.
// Both produce a Command whose Args is a typed value (see Args), so that an
// executor never re-parses strings. Expressions are not parsed here, since
// only the debuggee can compile them: they are carried as trimmed text.
//
// The command table is data: Commands, Lookup and Resolve expose it, and
// HelpText, HelpFor and Complete are generated from it, so the parser, the
// help and completion cannot disagree. Complete calls an ArgCompleter, which
// the front ends implement, for the arguments only a session can complete.
//
// # Syntax
//
// A command is a line of text: a command word, then its arguments. A script
// is commands separated by newlines and ";". A "#" outside a string literal
// starts a comment that runs to the end of the line. A command that starts
// with "-" has IgnoreFailure set: in a script, its failure does not abort
// the script. There is no ambiguity between that prefix and a relative
// location such as "-3", which is an argument and never starts a command:
// "-break -3" is the break command, with the prefix, at the line 3 lines
// before the current one.
//
// Command words are lower case and case-sensitive. A word selects a command
// by, in order of precedence: its exact name, a short form listed in the
// table, the only command whose name it is a prefix of. So "c" is continue
// even though it is a prefix of several names, and "ne" is an error, an
// *AmbiguousCommandError that lists next, nexti and nexts. A word that
// selects nothing is an *UnknownCommandError. The command word is an
// identifier, so the arguments may follow it without a blank: "b*0x10".
//
// Which ";" and "#" belong to the debugger depends on the command:
//
//   - the commands that take an expression (print, set, whatis, display,
//     watch) skip string literals and brackets, so "print f(1; 2) # why"
//     has the expression "f(1; 2)";
//   - stdin takes the rest of the line verbatim, so nothing in it is
//     special, and it must be the last command of a ";" list;
//   - for every other command the first ";" or "#" ends it.
//
// The scanner that skips literals knows the forms of the Bag3l lexer
// (internal/parser/lexer.lox), without importing it: "…" strings, with a
// backslash escaping the next byte; backtick raw strings, which also cover
// the regex literal r`…`; format strings f"…{expr}…", which nest to any
// depth; exec literals e`…` with their quoted parts and {expr}
// interpolation; 'c' char literals; and the bracket pairs () [] {}. It is
// deliberately narrower than the lexer in one respect: a command is one
// line, so a literal must end on the line it starts on. A "//" is not a
// comment here, as it is in Bag3l code, because spec 15 makes "#" the
// debugger's comment. An unterminated literal or an unbalanced bracket is a
// syntax error of the command, and it never swallows the lines after it.
//
// # Locations
//
// ParseLocation parses the five forms of spec 15 into a Location:
//
//	N                line N of the file being viewed
//	+N, -N           relative to the current line
//	FILE:N, FILE:N:C line, and column, in a file
//	FUNC, PKG.FUNC   function entry
//	*ADDR            IL address: hex, or FUNC+IP
//
// Nothing is resolved against a program: FILE may be a path suffix, and
// whether a function exists is for the executor to find out. A location that
// ends in ":N" or ":N:C" is a file location, whatever precedes the colon
// (so "<inline>:3" works), and one without a colon is a function. That is
// what tells "a.b3:10", line 10 of a.b3, from "pkg.func": "a.b3" alone would
// be the function b3 of package a. The package may be a path, split from
// the function at the last dot, as in "path/filepath.join".
//
// # Where spec 15 is silent
//
// These are choices, not requirements; each is covered by a test.
//
//   - Counts and ids: next, step, nexts, steps, nexti, stepi, up and down
//     take a count of at least 1; frame takes a frame number from 0;
//     backtrace takes a frame count of at least 1; breakpoint, coroutine and
//     display ids are at least 1; print -d takes a depth from 0. Numbers are
//     decimal digits only, so "+3" and "1_000" are errors where a count is
//     expected.
//   - delete, enable and disable take ids separated by blanks; "1,2" is an
//     error, and so is enable or disable without an id.
//   - nexts and steps take an optional count like next and step, although
//     the spec's table does not list one.
//   - catch: "catch FILTER" shows the filter, "catch FILTER on|off" changes
//     it, and "catch on|off" changes all filters.
//   - set splits at the first top-level "=" not part of ==, !=, <= or >=.
//     A compound assignment such as "+=" before it is an error rather than a
//     split in the middle of an operator.
//   - print takes its flags before the expression. A word is a flag only if
//     it is exactly -d (followed by a depth), -x or -r, so "print -1" and
//     "print -xs" are expressions; "--" ends the flags for one that starts
//     with a flag, as in "print -- -x".
//   - The argument keywords (info's subcommands, catch's filters, on and
//     off, mode's names) accept unambiguous prefixes like command words do.
//   - signal accepts a name with or without the SIG prefix, in either case,
//     and reports it as "SIGINT"; which signals exist is for the executor.
//   - source, focus and the pattern of "info functions" take the rest of the
//     command literally: no quoting exists, so they cannot contain ";" or
//     "#". layout and globals take one word.
//   - stdin: exactly one blank separates the command from its text, which
//     may be empty.
//   - The commands an empty line repeats (CommandSpec.Repeatable) are next,
//     step, nexts, steps, nexti, stepi, finish, which is step out, and list;
//     continue is not one of them. The commands for launch mode only are
//     restart, signal and stdin; for attach mode only, reconnect; for the TUI
//     only, layout and focus.
//   - undisplay without a number means all displays, as delete without ids
//     means all breakpoints.
//   - help resolves its argument like a command word while parsing, so
//     HelpArgs.Command is a canonical name, and "help frob" is an
//     *UnknownCommandError.
//   - Completion offers function names as part of ArgLocation, since a
//     function is a form of location; there is no separate kind.
//   - Columns in errors and in ScriptCommand count bytes, from 1.
package cmdlang
