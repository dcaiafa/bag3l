# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Overview

Bag3l is a scripting language implemented in Go. The `bag3l` CLI compiles and
runs `.b3` programs on a custom stack-based VM. The standard library lives
under `lib/`: every builtin is declared in a `.stubgen` spec, and the code that
checks its arguments and registers it is generated from the spec.

`specs/` holds the internal design documents (for contributors). `docs/` is
reserved for the user documentation, whose system `specs/docs.md` designs.

## Common commands

- Build the CLI: `go build ./cmd/bag3l`
- Run a script: `go run ./cmd/bag3l path/to/program.b3`
- Run an inline command: `go run ./cmd/bag3l -c "<bag3l code>"`
- CPU profile a run: `go run ./cmd/bag3l -p cpu.prof program.b3`
- Time the benchmark programs: `make bench`
- Debug a program: `go run ./cmd/bag3l --debug program.b3` (the TUI at a terminal;
  `--no-tui -x 'break main; continue; bt'` for line mode). `bag3l --debug-listen=0
  program.b3` makes a program a debuggee and `bag3l --debug-attach=ADDR` attaches to it
  (see "Debugger" below).
- All tests: `make test` (runs `go test ./...` normally and again with
  `-tags bag3ldebug`, which enables per-instruction VM assertions)
- Tests for one package: `go test ./tests` or `go test ./lib/global`
- Single test: `go test ./tests -run TestForLoop`
- Regenerate stub code: `go generate ./lib/<pkg>/` for one package (`./...`
  does all of them)
  - The directive of each `lib/<pkg>` (`//go:generate go run
    ../../internal/stub/stubgen <pkg>.stubgen`) runs the in-tree tool at
    `internal/stub/stubgen` on its `<pkg>.stubgen`.
- Regenerate parser/lexer: `lox .` inside `internal/parser` or
  `internal/stub/parser2` (`go generate` does not run it); the grammars are
  `parser.lox` and `lexer.lox` (loxlex toolchain — produces `*.gen.go`).
- Build and check the documentation: `go run ./internal/doc/docgen -lint -o
  out.json` writes the JSON and prints the errors and the warnings (the JSON is
  not committed); `go test ./internal/doc` checks the documentation and runs its
  examples.
  - `go run ./internal/doc/docgen -o FILE.gz` writes what the binary embeds: the
    JSON, compact and gzipped. `make build` writes it to
    `internal/doc/docdata/docs.json.gz`, which is not committed.
- Build the CLI with the documentation: `make build` writes `./bag3l`, and
  `make install` installs it. Both run `docgen` and build with the tag
  `bag3ldocs`, which embeds the file that `docgen` writes. A plain `go build`,
  `go install` or `go run` makes a binary without documentation.
- Read the documentation: `bag3l --doc-get KEY` prints the page of one thing
  (`print`, `str.to_upper`, `errors#faults`), and `bag3l --doc-search TERM`
  lists what matches a term. `bag3l --docs [KEY]` browses it all in a
  full-screen viewer at a terminal. All three need a binary with the
  documentation, such as the `./bag3l` of `make build`.

## Architecture

The runtime, compiler, and standard library live under `internal/` and `lib/`;
code depends on those packages directly (e.g. `internal/vm`, `internal/compiler`).
The `vm` package conventionally names the VM-instance value `m` (e.g.
`func f(m *vm.VM, ...)`) to avoid colliding with the `vm` package selector.

Pipeline from source to execution:

1. **Parse** (`internal/parser`): A loxlex-generated lexer/parser
   (`lexer.gen.go`, `parser.gen.go`) consumes `.b3` source and produces an AST
   in `internal/ast`. Grammar lives in `parser.lox` / `lexer.lox`; regenerate
   with `lox .`. `$` is not valid in an identifier and is a lexical error in
   a program. The lexer's grammar does let an `ID` start with `$`, and the
   hand-written wrapper (`lexer.go`) rejects it everywhere except in a debugger
   expression (`parser.ParseEvalUnit`), for the names it is given (`$ret`,
   `$error`).
2. **Compile** (`internal/compiler`): Resolves imports via `internal/mod`
   (package resolver) and `internal/fs` (pluggable filesystem), runs scope
   analysis (`internal/scope`, `internal/symbol`), and emits bytecode using
   `internal/vm/emitter.go` into `vm.CompiledPackage` / `vm.Program`. Errors
   flow through `internal/errlogger`. `compiler.CompileEval`
   (`internal/compiler/eval.go`) compiles one expression for the debugger in the
   scope of a stopped frame, from the debug tables and without touching the
   program; see "Expressions in the scope of a frame" in `specs/vm.md`.
3. **Execute** (`internal/vm`): Stack-based VM (`vm.go`, `instr.go`) with
   first-class iterators (`iterator.go`), regex, maps (`Map`), lists
   (`List`), closures, and types (`type.go`) that each have a table of what
   their values can do (`traits.go`). A program creates types of its own
   (`program_type.go`). Concurrency uses cooperative coroutines built on
   `internal/fiber`. Read/write streaming uses `Reader`/`Writer` abstractions
   backed by `internal/ioqueue` / `internal/bytequeue`. See `specs/vm.md` for
   the runtime architecture in depth: data structures, calling convention,
   instruction set, iterators, defer/try-catch, coroutines, and known quirks.
4. **Metadata** (`internal/meta`): `@info`, `@param`, `@flag` directives at the
   top of a script declare program-level metadata consumed by `cmd/bag3l` to
   build per-program flag/arg parsing (see `cmd/bag3l/flags.go`).

`internal/doc` builds the user documentation from the `.stubgen` specs and
`docs/`, and checks it; `internal/doc/docgen` is its command. See
`specs/docs.md`.

`bag3l --doc-get` and `--doc-search` print that documentation from a file that
the binary embeds. `internal/doc/model` holds the Go types of the JSON, which
encode and decode. `internal/doc/docdata` embeds `docs.json.gz` (only with the
tag `bag3ldocs`) and loads it. `internal/doc/lookup` resolves keys and searches.
`internal/doc/render` turns a thing, or the list of a search, into lines of
styled spans and writes them as ANSI or as plain text. `cmd/bag3l/doc.go` has
the flags, their messages and their exit statuses. See `specs/doc_cli.md`.

`bag3l --docs` shows the same pages in `internal/doc/viewer`, a Bubble Tea
model with links to follow, a history and searches; `cmd/bag3l/docs.go` runs it
at the terminal. `internal/tuikit` is what it shares with the debugger's TUI
(paints and key names), and `tuikit/tuikittest` makes key presses for their
tests. See `specs/docs-tui.md`.

Outside tests, none of these packages (`viewer` included), and nothing in
`cmd/bag3l`, imports `internal/doc` or `internal/stub/parser2`: the binary
carries the built documentation, never the code that parses its sources.
`TestDependencies` (`cmd/bag3l/deps_test.go`) checks it with `go list -e
-deps`, with and without `-tags bag3ldocs`. The golden files of
`internal/doc/render` are rewritten by running its tests with `-update` (`go
test ./internal/doc/render -update`), and the golden frames of the viewer with
`go test ./internal/doc/viewer -update`; read the diff before committing.

### Builtin library (`lib/`)

`lib.RegisterAll` (`lib/lib.go`) registers the bag3l packages: `global`,
`accum`, `buf`, `co`, `encoding/base64`, `encoding/csv`, `encoding/hex`,
`encoding/json`, `error`, `exec`, `file`, `float`, `int`, `io`, `list`, `maps`,
`math`, `os`, `path/filepath`, `prompt`, `runtime`, `str` and `time`. The
symbols of `lib/global` (registered as `$global`) need no import. `lib/core`
(Go code that several builtins share) and `lib/testexec` (a program that the
tests of `lib/exec` run) are not bag3l packages.

Every builtin is written with **stubgen**: each package has a `<pkg>.stubgen`
file declaring the bag3l-visible function signatures, overloads, and types, and
`go generate` produces `<pkg>.stubgen.go` with the argument checking, overload
dispatch and `Exports` table. The package implements each declared function as
`name0`, `name1`, ... (one per overload). `lib/global` is the model package;
see `internal/stub/README.md` for the language reference.

`lib/intrinsic` holds the builtins that only the compiler's rewrites call:
`$close_iter`, `$concat`, `$format` and `$home`. They are declared under plain
names, and `RegisterAll` adds the `$` prefix when it puts them in `$global`, so
a program cannot name them. `RegisterAll` also adds `$exec` (for exec literals),
an alias of `exec.Exec`, and `$iterate` and `$next` (for the `for` statement),
aliases of the builtins `iterate` and `next`. A rewrite never calls a builtin by
its plain name, which a program can declare.

To add a builtin to `lib/<pkg>`:

1. Declare it in `<pkg>.stubgen`.
2. Give it a doc comment there, with a summary and an example that uses it
   (see "Documentation" below).
3. Implement it as `name0` (`name1`, ... for more overloads) in `lib/<pkg>`.
4. Run `go generate ./lib/<pkg>/` and commit `<pkg>.stubgen.go`; never edit it.
5. Test it in `lib/<pkg>/<name>_test.go` with snippets run by
   `internal/btesting`: a case per overload and per error it returns.

A new package is also registered in `RegisterAll` (`lib/lib.go`).

A spec also declares types. A `type` whose Go type is the package's own is
exported, so that a program names it (`buf.Buffer`), and a `func` with the name
of an exported type is its constructor, which a call of the type runs, and which
is implemented as `Buffer0`; `internal/stub/README.md` has the rules.

`internal/stub/stubgen/README.md` has the details. A function that cannot be
written as typed overloads is declared loosely
(`func sort(v Any?, args ...Any) List`), dispatches by hand in `name0`, and has
a `// REVISIT:` comment saying what stubgen cannot express:
`grep -rn REVISIT lib` finds them, and section 8 of `specs/stubgen_plan.md` says
what stubgen would need for each.

**Documentation.** A builtin is documented by a doc comment on its declaration
in the spec (`//` lines right above it; the rules are in `specs/docs.md`
section 4). Topics, the pages about a theme, are the files of `docs/topics/`,
and the builtin value types (`Str`, `List`, ...) the files of `docs/types/`.
The JSON that `docgen` writes from all of it is not committed.

### Debugger

`bag3l --debug PROGRAM` launches a program under the debugger, and `bag3l --debug-attach=ADDR`
attaches to one started with `bag3l --debug-listen=ADDR PROGRAM` (the only way to turn
the debug API on; it speaks DAP). Both open the TUI at a terminal and line mode
otherwise (`--no-tui`, `--exec`, `--init`, `--json`). `specs/debugger.md` describes
how it works (its quick start is the user's view, and section 20 lists its known
limitations). The VM side
(hooks, `OpBreak`, inspection, evaluation, debug tables) is in `specs/vm.md`.

Packages under `internal/debugger` (the debuggee side, `.` and `dapserver`, must not
import `tui`):

- `.`: the engine (stop/resume, breakpoints, stepping, variables, evaluation,
  watchpoints); read the package doc in `engine.go` first
- `dapserver`, `dapwire`: the debuggee's DAP server; the framing and codec it shares
  with `client`
- `client`: the DAP connection and the session model that both front ends use
- `cmdlang`: parsing, completion and help of the command language; `cmds`: its executor
- `linemode`, `tui`: the two front ends; `launch`: starts the debuggee for `bag3l --debug`
- `config`: `debugger.yaml` and the history file; `filematch`, `sanitize`: leaf helpers
- test support only: `dbgtest`, `dapserver/daptest` (with `dapschema`), `tui/tuitest`

The flags are wired in `cmd/bag3l` (`debug.go`, `debugger_flags.go`, `debug_cmd.go`,
`attach.go`, `tui_session.go`). Golden files (transcripts, frames, help text,
disassembly) are rewritten by running their test with `-update`, e.g. `go test
./tests/debugger -update` (also `./internal/debugger/tui`, `linemode` and `cmdlang`, and
`go test ./tests -run TestDisassembleGolden -update`); read the diff before committing.
`tests/debugger` runs end-to-end transcripts through the built binary: its `README.md`
says how to add a case.

### Tests

- `tests/` holds end-to-end language tests — each `*_test.go` exercises a
  language feature (`for`, `if`, `try/catch`, pipelines, etc.) by compiling
  and running snippets, with its own helpers in `tests/util_test.go`.
- `lib/**/*_test.go` covers individual builtin functions with bag3l snippets
  run by `internal/btesting` (`RunSubO`, `RunSubErr`); only the `lib/exec`
  tests use `lib/testexec`, as the external command they run.
- No test lists the builtins. `TestEveryBuiltinHasAnExample` (`internal/doc`)
  requires a doc example that uses each function, constant and exported type of
  a spec, and `TestDocExamples` compiles them all, so a builtin that is declared
  and not registered fails there.
- A test that is not about a builtin must not depend on which builtins or
  packages exist, how many there are, or their order (the package index in an
  instruction address, the output of `info packages`): adding or removing one
  must not break it.
- Test output is noisy by design: a test that expects a runtime error still
  prints the error and its stack trace to stderr, so a passing run contains
  lines like "divide by zero". Judge a run by `FAIL` / `ok` lines, not by
  error text.
- There are no Go benchmarks. `make bench` builds the CLI and times the
  `.b3` programs of `bench/` (`fib` is call-heavy, `loops`, `natcall` and
  `gen` allocate, `ops` runs operators that are found in the table of a
  type); `bench/run.sh` documents `RUNS`, `PREFIX` (e.g.
  `PREFIX="taskset -c 0"`) and `BAG3L` (time another binary). To back a
  performance claim about the VM, time the same programs with a binary built
  before the change and one built after it, plus a program that exercises
  the feature being changed. One build's wall time moves by about 3% with
  code layout alone, so compare over several code layouts.

## Conventions

- What a value can do (be called, indexed, iterated, added, written as text,
  ...) is a function in the table of its type, `vm.Traits` (`specs/types.md`,
  sections 11 and 13). A new type of Go is a `type` in a spec or a
  `vm.NewType`, and gets its table with `SetTraits` in an `init`. A native
  asks the table (`vm.IsCallable`, `vm.MakeIterator`, `m.ToText`, `m.Index`,
  ...) and never asserts a Go interface for what a value can do: a value of a
  type that a program created implements none. A function of the table can be
  one of the program, so it can block, fail, and change what the native is
  reading.
- Adding or changing an opcode touches four places in `internal/vm`: the
  `OpCode` enum in `instr.go`, the interpreter loop in `vm.go`, the
  stack-effect switch in `computeMaxStack` (`stack_depth.go`), and the
  disassembler's table `opInfos` in `disasm.go`, which gives the opcode its
  name and the shape of its operands. `computeMaxStack` panics at compile time
  on an unknown opcode, and `TestOpCodeNamesCoverTheEnum` and
  `TestEveryOpcodeHasADisassemblyRule` fail until `opInfos` has an entry. A new
  operator (`Op`, the operand of `OpEvalBinOp`) needs its name in `binOpNames`.
  Run `make test` afterwards — its `bag3ldebug` pass checks the computed stack
  bound on every instruction.
- An error is catchable by `try`/`catch` if and only if it has a type
  (`specs/errors.md`, D7). One that has none is a fault (stack overflow, nil
  dereference, divide by zero, a builtin used wrongly, an interrupt): no clause
  catches it, `error.Error` included, and the defers of the frames it leaves
  still run, and the iterator of every `for` loop it leaves is closed. A typed
  clause (`catch e is T`) catches the errors of type `T` and of its
  descendants.
  A plain Go `error` that the VM or a native returns is a fault (D8), so a new
  VM-level error, and a builtin's error for a mistake of the caller (an argument
  of the wrong type or value, an object in the wrong state), is just a plain
  `error`. A builtin makes an error catchable only with `vm.WrapError`,
  `vm.NewError` or a helper of `lib/core/errors.go` (`core.IOError`,
  `core.ParseError`, `core.ContextError`), and only for a failure that
  `specs/errors.md` section 6.8 lists: a failure of the environment or of input
  data, never a mistake of the caller. An error that Bag3l code raised passes
  through a native unchanged: return it as it is, or wrap it with `%w`, never
  with `%v`. A native that closes an iterator or a reader while an error of its
  own is leaving combines the two errors with `vm.CleanupError` (`core.CloseIter`
  does it for an iterator): the error that is leaving goes on, unless the close
  fails with a fault while that error has a type, because a fault is never lost
  to an error that a clause can catch (D12). There is no
  `vm.MakeNonRecoverableError`: a plain error is already a fault. `specs/vm.md`
  ("Try / catch / throw") says how the VM applies the rule.
- After modifying a `*.stubgen` spec, run `go generate ./lib/<pkg>/`; after
  modifying a `*.lox` grammar, run `lox .` in its directory. Commit the
  regenerated `*.gen.go` / `*.stubgen.go` files alongside the source.
- Editing `parser.lox` almost always requires matching changes to the
  hand-written action methods in `parser.go` (lox separates grammar from Go
  code and type-checks one against the other). Regenerate the parser by
  running `lox .` inside `internal/parser` — it reports grammar conflicts and
  exits non-zero on error. Lox authoring rules worth knowing:
  - Every production needs an action method named `on_<rule>` or
    `on_<rule>__<suffix>`; all actions for a rule must return the same Go type.
  - Lox infers each term's type from these action signatures, so changing a
    rule's return type (or a production's terms) ripples into the callers'
    parameter types — regenerate and fix the resulting compile errors.
  - `@list(x, sep)` yields `[]T` where `T` is `x`'s action return type; a
    bare-token rule whose action returns the token is matched by one method.
  - `_onBounds` (defined on the parser type) auto-sets every AST node's
    position from its boundary tokens, so actions usually don't `SetPos`.
