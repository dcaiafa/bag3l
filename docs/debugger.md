# Debugger

Status: **implemented** (phases 0 to 8 of `docs/debugger_plan.md`). The final
sign-off, evaluation E7, ran, and one part of its bar is not met: without the
debug flag, an allocating program on one CPU is slower than before the debugger
(section 18). Sections 20 and 21 say what is done and what is open. This document specifies the Bag3l debugger: the debug
information the compiler emits, the hooks the VM exposes, the remote debug API,
and the debugger client built into the `bag3l` CLI (a TUI and a scriptable line
mode). Where the implementation settled something that the design left open, the
section says so under "Details fixed by the implementation".

The quick start below is for people who use the debugger. The rest is the
specification, and assumes familiarity with `docs/vm.md`.

## Quick start

**Debug a program.** `bag3l --debug prog.b3 [args...]` (or `bag3l --debug -c 'code'`)
runs the program under the debugger and stops at its first statement; `--no-stop`
runs it at once. In a terminal this opens the full-screen interface (section 16):
Source, Variables, Watch and Stack panes, and a Console and an Output pane below (what
the program prints is in Output). `?` or `F1` lists every key. The first ones:

| Key | Does |
| --- | --- |
| `n`, `s`, `o` | Step over, into, out (`F10`, `F11`, `Shift-F11`) |
| `c`, `Ctrl-c` | Continue (`F5`); pause a running program |
| `j`, `k`, `12G` | Move the cursor in Source; go to line 12 |
| `b` | Set or clear a breakpoint at the cursor's line (`F9`) |
| `p`, `w` | Print, or add to Watch, the identifier at the cursor |
| `:` | The command prompt (`Esc` leaves it), for any command of section 15: `break count`, `break wc.b3:12`, `print xs[0]`, `set n = 5`, `watch n`, `catch throw on`, `bt`, `locals`, `help` |
| `Tab`, `Ctrl-w 1`..`9` | Next pane; a pane by the number in its title |
| `q` | Quit |

The program of `bag3l --debug` has no terminal: the command `stdin TEXT` (the key `i` in
Output, or `--stdin=FILE`) gives it what it reads. A program that needs a terminal is
debugged with two, as follows.

**Attach to a program that is running.** The debug flag is the only way to turn the
debugger on. The program then waits for a debugger before it runs anything:

```
$ bag3l --debug-listen=4711 prog.b3
bag3l: debugger listening on 127.0.0.1:4711 token=3f9c…e1

$ bag3l --debug-attach=4711        # asks for the token (not echoed), or --token=T, --token-file=PATH
```

`PORT` listens on the loopback interface only, and `unix:PATH` on a socket that only
its owner can open. Another address (`0.0.0.0:4711`) is allowed, with a warning: there is no
TLS, so the token and the session cross the network in clear. On a shared host prefer
`unix:PATH`, or an SSH tunnel to one (section 5). Anybody who can read the debuggee's stderr has the
token: where that is logged, give `--debug-token-file=PATH` (a file only you can read)
instead. `--debug-nowait` starts the program at once, to attach to it later. Quitting an
attach session leaves the program running.

**Scripts and CI** (line mode). `--no-tui` selects it, and it is what a run gets when stdin
or stdout is not a terminal, and with `--exec` or `--json`:

```
$ bag3l --debug --no-tui -x 'break count; continue; print path; bt' wc.b3 notes.txt   # section 17
```

`-x CMDS` (`--exec`) runs `;`-separated commands once connected, `--init FILE` those of a file
(one to a line, `#` starts a comment, a line that starts with `-` may fail), and `--json` writes
one JSON object for each result and event (section 17.1). When the commands are used up and stdin
is not a terminal, the debugger ends a program it launched and leaves an attached one running. A
command that fails ends the script with status 3.

**Configuration.** `$XDG_CONFIG_HOME/bag3l/debugger.yaml` (`~/.config/bag3l/debugger.yaml`)
remaps keys, sets colors and the start layout, and lists commands to run at start (section 14.1).
The history of the commands is in `$XDG_STATE_HOME/bag3l/debug_history`. Only `bag3l --debug` and
`bag3l --debug-attach` read them.

**Other clients.** The debuggee speaks the Debug Adapter Protocol, so an editor can attach to it:
section 13.6 has a setup for nvim-dap.

## Contents

1. [Goals and non-goals](#1-goals-and-non-goals)
2. [Decisions](#2-decisions)
3. [Architecture](#3-architecture)
4. [Command line](#4-command-line)
5. [Transport and security](#5-transport-and-security)
6. [Debug information](#6-debug-information)
7. [VM changes](#7-vm-changes)
8. [Execution control](#8-execution-control)
9. [Breakpoints](#9-breakpoints)
10. [Inspection and mutation](#10-inspection-and-mutation)
11. [Expression evaluation](#11-expression-evaluation)
12. [Coroutines and iterators](#12-coroutines-and-iterators)
13. [Remote API (DAP)](#13-remote-api-dap)
14. [Debugger client: common behavior](#14-debugger-client-common-behavior)
15. [Command language](#15-command-language)
16. [TUI](#16-tui)
17. [Line mode](#17-line-mode)
18. [Performance requirements](#18-performance-requirements)
19. [Testing](#19-testing)
20. [Milestones](#20-milestones)
21. [Risks and open points](#21-risks-and-open-points)
22. [Future work](#22-future-work)

## 1. Goals and non-goals

### Goals

- Debug a Bag3l program running in **another process, possibly on another
  machine**, through a remote API that provides all debugger primitives.
- The API is **off by default**. No listener exists unless the debuggee was
  started with an explicit command-line flag. There is no environment
  variable, config file, or in-script way to turn it on.
- The `bag3l` CLI is itself a complete debugger client, with a TUI and a
  line-oriented mode sharing one command language.
- Source-level and IL-level (bytecode) debugging as two modes of the same
  session: source view, disassembly, stepping at statement, line and
  instruction granularity.
- Inspect and **modify** variables, parameters, captures, globals, collection
  elements and operand-stack slots.
- Evaluate arbitrary Bag3l expressions in the scope of any frame.
- Breakpoints on lines (including inline positions inside a line),
  functions, IL addresses, errors, and data changes.
- First-class view of coroutines and suspended generators.
- A program run without the debug flag pays nothing for the debugger's
  existence.

### Non-goals (v1)

- Conditional breakpoints, hit counts and logpoints (see
  [Future work](#22-future-work); the design leaves room for them).
- Reverse execution / record and replay.
- Frame control: forced return, jump / set-next-statement, run-to-cursor.
- TLS on the transport. Remote use goes through an SSH tunnel or a trusted
  network.
- Multiple simultaneous clients on one debuggee.
- Debugging Go code of native functions. Native frames are opaque.
- Attaching to a process that was started without the flag.
- Hot code reload / edit-and-continue.

## 2. Decisions

| Topic | Decision |
| --- | --- |
| Wire protocol | Debug Adapter Protocol (DAP), spoken natively by the debuggee, plus a small set of `bag3l/*` custom requests. |
| Enabling | `--debug-listen=ADDR` system flag on the debuggee. Flag only. |
| Session start | Launch (`bag3l --debug prog.b3`) and attach (`bag3l --debug-attach=ADDR`). |
| Security | Loopback by default; non-loopback bind must be spelled out; every session authenticates with a token. No TLS. |
| Evaluation | Full Bag3l expressions, including calls with side effects. |
| Breakpoints | Line/inline, function, instruction, error (throw / uncaught / runtime), data (watchpoints). |
| Concurrency | Coroutines are DAP threads; all-stop model. Suspended generators are inspectable values. |
| Client UI | Bubble Tea TUI; gdb/delve command vocabulary; vim-style navigation; function keys. |
| Scriptability | Line mode (`--no-tui`), `--exec`, `--init`, optional JSON output. |
| Debug info | Always emitted by the compiler (programs are compiled from source on every run). |

## 3. Architecture

```
 debugger process (bag3l --debug / bag3l --debug-attach)        debuggee process (bag3l --debug-listen)
┌──────────────────────────────────────────┐         ┌───────────────────────────────────────────┐
│  TUI (Bubble Tea)     Line mode          │         │  DAP server  (goroutine per connection)   │
│        │                  │              │         │        │ commands        ▲ events         │
│        └── command language ──┐          │   DAP   │        ▼                 │                │
│                               ▼          │◄───────►│  debug engine: breakpoints, stepping,     │
│  session model ◄──────── DAP client      │ TCP or  │  handles, eval, watchpoints               │
│  (threads, frames, bps, sources)         │  unix   │        │ hooks / inspection API           │
└──────────────────────────────────────────┘ socket  │        ▼                                  │
                                                     │  internal/vm  (interpreter, scheduler)    │
 Other DAP clients (nvim-dap, VS Code) ─────────────►│                                           │
                                                     └───────────────────────────────────────────┘
```

The debuggee is the DAP *debug adapter*: there is no separate adapter
process. Any DAP client that can connect to a socket can debug a Bag3l
program; the built-in client is one such client and uses nothing a third-party
client could not use.

### Packages

| Package | Role |
| --- | --- |
| `internal/vm` | The hook points, trap flag and `OpBreak` (`debug.go`), the inspection API over coroutines, frames and stacks (`inspect.go`), evaluation on a scratch coroutine (`debug_eval.go`), the debug tables, the disassembler and instruction addresses. They need access to unexported state; `docs/vm.md` has the file map. |
| `internal/fiber` | The scheduler's `Hold` / `Release`, `RunExclusive` and `Snapshot` (7.5). |
| `internal/compiler`, `internal/ast`, `internal/parser` | Emit the debug tables. `compiler.CompileEval` compiles an expression in the scope of a stopped frame (`parser.ParseEvalUnit` parses it); `parser.Tokens` is the lexer's entry point for source highlighting. |
| `internal/debugger` | The engine: breakpoint table, stepping state machine, stop/resume protocol, variable handles, watchpoints, eval. No network or DAP types. |
| `internal/debugger/dapserver` | Listener, authentication, DAP request/response/event mapping onto the engine. |
| `internal/debugger/dapwire` | Shared by `dapserver` and `client`: size-bounded `Content-Length` framing, the `bag3l/*` message types, the go-dap codec extended with them, helpers that stamp and address messages. |
| `internal/debugger/filematch` | Shared by the engine's program index and `client`: which file of the program a name stands for (spec 9.1: exact, the same path written differently, or a suffix on whole path components). Imports nothing of the debugger. |
| `internal/debugger/sanitize` | Makes text that comes from the debuggee fit to be shown on a terminal (16.4). A leaf package that both front ends use. |
| `internal/debugger/client` | DAP client and the session model shared by both front ends. |
| `internal/debugger/cmdlang` | Command parsing, abbreviation, completion, help. Front-end independent; imports no other debugger package. |
| `internal/debugger/cmds` | The executor of the command language: runs a parsed command against the session and answers with a structured result, which line mode and the TUI show and `--json` marshals. Imports no UI package. |
| `internal/debugger/config` | `debugger.yaml` and the history file (14.1). Reads and checks plain data; imports `client` and `cmdlang`, never `tui`. |
| `internal/debugger/launch` | Starts the debuggee for `bag3l --debug` and attaches to it: the private directory, the child process and its pipes, `restart`, `signal`, `stdin`. Imports no UI package. |
| `internal/debugger/linemode` | Line-oriented front end. |
| `internal/debugger/tui` | Bubble Tea front end. |
| `internal/debugger/dbgtest` | Test support only: runs a program under an engine and drives it. |
| `internal/debugger/dapserver/daptest`, `.../daptest/dapschema` | Test support only: a DAP test client, a recorder of the wire and an in-memory listener; a validator of messages against the DAP JSON schema (E6). |
| `internal/debugger/tui/tuitest` | Test support only: a fake session and executor, a harness with no terminal, golden frames, a real Bubble Tea program for the few tests that need one. |
| `cmd/bag3l` | `--debug-*` flags (the debuggee's, `--debug` and `--debug-attach`), the debugger's flags, and the wiring of the front ends. |
| `tests/debugger` | End-to-end transcripts: `bag3l --debug --no-tui` run through the built binary against golden files (19). |

New dependencies: `github.com/google/go-dap` v0.12.0 (message types and
JSON codec; framing is our own, in `dapwire`, because go-dap's reader
cannot be bounded: see `docs/debugger_notes/S5.md`),
and Bubble Tea v2 with Lip Gloss v2 and Bubbles v2 (import paths
`charm.land/bubbletea/v2`, `charm.land/lipgloss/v2`, `charm.land/bubbles/v2`;
v1 cannot decode `Shift-F11` or the modern key encodings). The module is
on Go 1.26, so the TUI uses the current v2 releases that spike S6 checked
on its upgrade path (bubbletea v2.2.0, lipgloss v2.1.1, bubbles v2.2.2 or
newer), not the older set the spike pinned for Go 1.24
(`docs/debugger_notes/S6.md` sections 3.5 and 3.6). The front ends also use
`github.com/charmbracelet/x/ansi` (a fixed release: see 21),
`github.com/charmbracelet/colorprofile` and `golang.org/x/term`; `gopkg.in/yaml.v3`,
which the module had already, reads `debugger.yaml`. The debuggee side (`internal/debugger`,
`dapserver`, `dapwire`) must not import any TUI package, and does not.

Note: the existing `bag3ldebug` build tag (per-instruction stack assertions)
is unrelated to this feature.

## 4. Command line

### Debuggee flags

System flags, given before the script path like `-c` and `-p`.

| Flag | Meaning |
| --- | --- |
| `--debug-listen=ADDR` | Enable the remote debug API and listen on `ADDR`. The only way to enable it. |
| `--debug-nowait` | Start running immediately instead of waiting for a client. |
| `--debug-token-file=PATH` | Read the session token from `PATH` instead of generating one. |

`--debug-nowait` and `--debug-token-file` are errors without
`--debug-listen`.

`ADDR` forms:

| Form | Binds |
| --- | --- |
| `PORT`, `:PORT` | `127.0.0.1:PORT` (never all interfaces) |
| `localhost:PORT`, `127.0.0.1:PORT`, `[::1]:PORT` | loopback |
| `HOST:PORT` with a non-loopback host, e.g. `0.0.0.0:4711` | that address; prints a warning to stderr |
| `unix:PATH` | Unix domain socket created with mode `0600` |

Port `0` picks a free port. On startup the debuggee prints exactly one line
to stderr:

```
bag3l: debugger listening on 127.0.0.1:4711 token=3f9c…e1
```

(`token=` is omitted when `--debug-token-file` was given.)

By default the debuggee **waits**: it compiles the program, opens the
listener, and does not execute any instruction until a client has attached
and sent `configurationDone`. Compile errors are reported and the process
exits as usual before the listener opens.

Details fixed by the implementation (`cmd/bag3l/debug.go`):

- With the flag, SIGINT and SIGTERM end the program through the engine, as `terminate`
  does, whether it waits at the start, is stopped or runs: a program that waits for a client
  would otherwise never see the error that the ordinary handler injects. Without the flag
  they do what they always did.
- After the program has ended the process stays up for at most 2 s, for an attached client
  to read the end of the session (`exited`, `terminated`) and leave: closing the listener at
  once could lose what is still in the TCP buffers.
- The packages of the debugger are linked into every `bag3l`, and nothing of them runs
  without `--debug-listen`, `--debug` or `--debug-attach`. Linking `net` made the default build
  dynamically linked (the C library's resolver); `CGO_ENABLED=0` or `-tags netgo` gives a
  static binary again. Which the default build should be is not decided (21).

### Debugger flags

```
bag3l --debug [debugger-flags] program.b3 [program-args…]
bag3l --debug [debugger-flags] -c '<code>'
bag3l --debug-attach=ADDR [debugger-flags]
```

`--debug` (short `-d`) launches the program under the debugger, and `--debug-attach=ADDR`
(or `--debug-attach ADDR`) attaches to a debuggee that listens. They are flags of `bag3l`,
and so are the flags of the debugger below: like every flag of `bag3l` they come before the
program, and what follows the program is its own. The flags of a mode are errors without it,
the two modes cannot be combined, and neither can be combined with `--debug-listen`,
`--debug-nowait`, `--debug-token-file` or `-p`. `--debug-attach` takes neither a program nor `-c`.

| Flag | Applies to | Meaning |
| --- | --- | --- |
| `--token=T`, `--token-file=PATH` | `--debug-attach` | Session token. If neither is given, prompt for it (no echo). |
| `--no-tui` | both | Line mode. Implied when stdin or stdout is not a terminal, and by `--exec` and `--json`. |
| `--exec=CMDS`, `-x CMDS` | both | Line mode: run `;`-separated debugger commands after connecting. Repeatable. |
| `--init=FILE` | both | Run commands from a file after connecting (before `--exec`, after the `startup` commands of the configuration, 14.1). In the TUI they run in the console. |
| `--json` | both | Line mode only: one JSON object per command result / event. |
| `--no-stop` | both | Do not stop at entry. |
| `--stdin=FILE` | `--debug` | Connect the debuggee's stdin to `FILE`. |

The TUI (section 16) is the front end when stdin and stdout are both terminals and none of
`--no-tui`, `--exec` and `--json` is given; otherwise the front end is line mode (section 17).

### Launch (`bag3l --debug`)

1. Create a private directory (`0700`) under `$XDG_RUNTIME_DIR` (fallback:
   the OS temp dir, then `/tmp`: the first whose path is short enough for a
   Unix socket) containing a token file (`0600`, 128 random bits) and a
   socket path.
2. Spawn `bag3l --debug-listen=unix:<dir>/sock --debug-token-file=<dir>/token
   <program and args>` in its own process group, with stdout and stderr
   piped to the debugger and stdin connected to a pipe (or `--stdin`).
3. Connect (retrying until the socket exists or the child exits), attach,
   stop at entry.
4. On exit, kill the child if still alive and remove the directory. The
   child is also killed if the debugger dies (stdin pipe EOF plus
   `Pdeathsig` where available).

The launch path uses exactly the attach primitives; it only adds process
management and output capture.

Limitation: the launched debuggee has no terminal. Scripts that need one
(e.g. `prompt`) should be debugged with two terminals: `--debug-listen` in
one, `bag3l --debug-attach` in the other.

Details fixed by the implementation (`internal/debugger/launch`, `cmd/bag3l`, whose
documentation is the reference):

- `Pdeathsig` is Linux only: on other Unix systems the child has only the pipe of its stdin to
  tell it that the debugger has gone, so a debugger killed with SIGKILL leaves the debuggee,
  and Windows is not supported (`launch` fails with `errors.ErrUnsupported`). On every system
  a debugger killed with SIGKILL cannot remove its directory, and the processes that the
  debuggee started outlive it.
- The debugger does not ask the debuggee to forward its output: the pipes carry all of it,
  including what the processes that the program starts write on the file descriptors.
- Exit status of `bag3l --debug` (`bag3l --debug-attach` has the same ones that apply). The program's
  exit code if it ended: 0, or 1 for an error, which ending it with `kill` is. 0 if the
  debugger ended a program that was alive (`quit`, or the end of the input). 3 if a command of
  `--init` or `--exec` failed (17). 128 plus the number of the signal if SIGTERM or SIGHUP
  ended the debugger, which gives the terminal back, ends the debuggee and removes the
  directory first. 2 if the debugger could not start (a flag, the configuration file, the token,
  the connection), or the debuggee ended before the debugger attached to it (a compile error,
  with the debuggee's own status, which is 2 as for `bag3l`). 1 if the session ended in an
  error.

## 5. Transport and security

The debug API can read and rewrite program state and evaluate arbitrary
code. Reaching it is equivalent to controlling the process.

- **No flag, no listener.** Without `--debug-listen` no socket is opened, no
  debugger goroutine is started, and the VM's debugger pointer is nil.
- **Token.** Random 128 bits, hex-encoded, generated at startup unless read
  from `--debug-token-file`. That file must be a regular file (a symbolic link is
  followed, and its target is the one that is checked) that group and others can neither
  read nor write, of at most 4 KiB. The token is its content without one trailing
  newline, and must be valid UTF-8 and not empty. The debuggee refuses any other file,
  and its messages never contain the token. The length of a token is not checked
  (`docs/debugger_notes/E2.md`, I1): a short one in a token file is a weak one.
- **Authentication** happens in the DAP `attach` (or `launch`) request
  arguments: `{"token": "…"}`. Before a successful attach the server
  answers only `initialize`; anything else, a wrong token, or a pre-auth
  message larger than 64 KiB closes the connection. Comparison is constant
  time. A wrong token is answered with an error response and then the
  connection is closed. After a failed attempt the server sleeps 1 s
  before accepting again and logs the peer address to stderr. A peer has
  10 s, absolute, to complete `initialize` and `attach`; then the
  connection is closed.
- **One client at a time.** A second connection while a client is attached
  is refused with a DAP error response and closed: the server reads the
  second peer's first message (pre-auth limit and deadline), answers it
  with the error and closes; if nothing readable arrives in time it closes
  silently.
- **Framing.** Standard DAP `Content-Length` framing. The declared length
  is checked against the limit (64 KiB until `attach`/`launch` succeeds,
  16 MiB after) before the body is read or allocated. An over-limit frame,
  a malformed header or a header line over 512 bytes closes the connection
  (the stream cannot be resynchronized, so there is no error response).
  Other header fields are ignored.
- **Disconnects.**
  - `disconnect` with `terminateDebuggee: false`: all breakpoints and
    watchpoints are removed, the program resumes, the listener keeps
    accepting (re-attach is allowed).
  - `disconnect` with `terminateDebuggee: true`, or `terminate`: the VM is
    shut down through the existing `SignalError` path and the process exits.
  - Connection lost without `disconnect`: state is preserved (a stopped
    program stays stopped, breakpoints stay set) until a client re-attaches.
- Remote use: bind a non-loopback address explicitly on a trusted network,
  or keep loopback and use `ssh -L`. There is no TLS: the token and the session cross a
  non-loopback network in clear. The startup line prints a generated token on stderr, so
  anybody who can read the debuggee's stderr (a log file, a CI log) has it: give
  `--debug-token-file` where stderr is logged. A client that connects to a fixed port
  while the debuggee is not up sends its token to whoever listens there (the debuggee
  refuses to start on a port that is taken), so prefer port `0` or `unix:PATH` to a fixed
  port. On a shared host forward to a Unix socket: a tunnel to a TCP port on the remote
  loopback is open to every user of that host.

Details fixed by the implementation (`internal/debugger/dapserver`, whose
package documentation is the reference):

- One connection at a time is past its first message, whether it is
  attached or still authenticating; any other is refused with a `busy`
  error. A peer therefore cannot try tokens while a client is attached,
  and the 1 s pause bounds the guess rate. Before a successful attach a
  peer learns only the `initialize` response and one generic
  authentication error; any other request closes the connection without
  an answer.
- `localhost` binds `127.0.0.1` only and is never resolved; use `[::1]`
  for IPv6. A host name that resolves to a non-loopback address gets the
  warning. A unix socket is created in a private directory, set to `0600`
  and then linked to its final name, so it never exists with another mode.
- The price of the one slot: a peer that can reach the port and keeps an
  idle connection open, reconnecting when its 10 s end, can keep a client
  from attaching for as long as it does so. It learns nothing and cannot
  disturb a client that is attached. On a shared host use `unix:PATH`; a
  client treats `busy` as transient and retries (E2, finding F3).
- `disconnect` without `terminateDebuggee` detaches (also for a `launch`
  session, since the program always comes from the debuggee's command
  line). A program that has not started yet is started on detach.
- A client that attaches to a stopped or exited program receives the
  `stopped`, or `exited` and `terminated`, events after
  `configurationDone`. Attaching after exit is allowed.
- The `exited` event's exit code is 0 for a clean exit and 1 for any
  error, including termination by the debugger.

## 6. Debug information

Today the only metadata is a per-`Fn` line table (`ip → file, line`). The
debugger needs more. All of it is produced by the compiler on every
compilation and stored alongside the code; none of it is read on the
interpreter's hot path.

### 6.1 Position table

`Location` gains a column and a statement flag:

```go
type Location struct {
    ip       int
    filename int   // literal index
    lineNum  int
    col      int
    fn       int
    stmt     bool  // ip is the first instruction of a statement
}
```

- A new entry is appended when file or line changes, or when the
  instruction is a statement start (two adjacent statement starts on one
  line each get an entry), and for the instruction after a statement start,
  so an entry flagged `stmt` covers exactly one instruction and the entry
  covering any ip says whether that ip is a statement start. Column is
  recorded for statement starts; it is a 1-based byte offset.
- `Emitter` gets `MarkStmt(pos)`, called by the statement nodes listed in
  `docs/debugger_notes/S4.md` section 2.3 at the start of their Emit pass
  (`IfSection` rather than `IfStmt`, `VarDeclInit` rather than
  `VarDeclStmt`, `ForStmt` through its rewrite; a package-level `FuncStmt`
  is not a statement). The next instruction emitted **in the same `Fn`** is
  flagged `stmt`, and its entry takes file, line and column from the mark,
  not from the instruction. A zero position (synthesized statement) and the
  end of every `StmtBlock` cancel a pending mark. A statement that emits no
  instruction (`var x` without initializer) has no statement start.
- Loop headers: `while` has a statement start at the first instruction of
  its predicate (hit every iteration); `for` has one on entry and one at the
  `next` call of its continue block (N+1 stops on the `for` line).
- Statement starts are the only places source-level stepping stops and the
  only places source breakpoints bind.
- `getLocation` uses binary search.

### 6.2 Function table

Per `Fn`:

| Field | Meaning |
| --- | --- |
| `name` | Existing display name. |
| `kind` | `func`, `closure`, `iterBody`, `deferThunk`, `pkgMain`. |
| `declPos`, `endPos` | Source extent of the function. |
| `parent` | Enclosing `Fn`, if any. |
| `params` | `[]{name, index, lifted}` |
| `locals` | `[]{name, slot, lifted, declPos, scopeStart, scopeEnd}` — `scopeStart` is the ip after the variable's initialization; `scopeEnd` is the end of the enclosing block. |
| `captures` | `[]{name, index, origin}` — `origin` says whether the captured variable is a parameter or local of the user-visible enclosing function. |

Notes from the S4 survey (`docs/debugger_notes/S4.md`):

- The table is read through `(*vm.Fn).DebugInfo()`. It also carries
  `NumLocals` (all local slots, temporaries included) and each parameter's
  `declPos`. A function without a table reports kind `unknown`.
- A `defer` thunk's `declPos` is the `defer` keyword, but its instructions
  keep an empty position (positioning them would reorder the literal pool
  and change the bytecode of existing programs).
- `kind`: `$init` / `$main` are `pkgMain`; the synthesized `main` of a
  simple script is `func`, and that script's top-level functions are
  `closure`s of it; lambdas and nested functions are `closure`.
- `endPos` is the position of the function's closing token, recorded on
  `ast.Func` by the parser (no node had an end position before).
- `locals` ranges are half-open ip ranges `[scopeStart, scopeEnd)`.
  `scopeStart` is the ip after the declaration's last store. A variable
  declared by the last statement of an inner block has an empty range. For
  the function body's own block `scopeEnd` is the instruction count, so the
  synthesized epilogue `OpRet` is covered and a stop on it still shows the
  function's locals.
- The table also records `prologueEnd`, the ip after `OpInitCallFrame` and
  the last `OpLiftArg`. Parameters are readable only from there on (before
  it `bp` is not set and lifted parameters are not boxed yet).
- Name lookup at an ip is innermost first: among locals whose range
  contains the ip, the greatest `scopeStart`; then parameters; then
  captures.
- `captures.origin` is `(param | local | capture, index)` relative to
  `parent` and can itself be a capture (a `defer` inside a generator, a
  lambda inside a thunk); consumers follow the chain through wrapper
  functions to reach the user-visible function. A parameter the body never
  references is not captured, so it is not visible inside an `iterBody`.

Facts this relies on (true today, must stay true or the table must change):
local slots are never reused within a function, so a slot maps to at most
one named variable; compiler temporaries (list/map literal builders, `for`
loop internals) have `$`-prefixed names (`$arr`, `$obj`, `$iter`, `$ok`,
`$e`), which no user identifier can have. They are left out of the table
and shown only in IL views as `$local<N>`.

`iterBody` and `deferThunk` functions are compiler-synthesized wrappers
(`Func.RunPass` rewrites a yielding function into an outer function
returning an inner iterator body; `defer` wraps its statement). Their
captures with `origin` in the wrapped function are presented to the user as
ordinary parameters/locals. Their `Fn` names stay `$anon` / `$defer`; the
frame names shown to the user (`gen (iterator)`, `f (defer)`) are derived
from `kind` and `parent`.

### 6.3 Package table

Per `CompiledPackage`:

- `globals`: `[]{name, index, declPos}`.
- `functions`: name → literal index (already available as `Symbols`, for
  source packages too, including `$init` and `$main`; a typed accessor is
  added).
- `imports`: local name → index into `Deps`, kept as two tables: per
  source file (explicit imports are scoped to a file; the key is the file
  name exactly as recorded in positions) and package-scope (the main
  package's automatic imports). The file of an ip is found through the
  position table, not through the function's `declPos`.
- `sources`: `[]{path, sha256, text}` for every file compiled into the
  package, including the `<inline>` pseudo-file of `-c`. `path` is exactly
  what the compiler was given (the CLI argument verbatim, a joined module
  path for imported packages), so it is usually relative to the working
  directory at compile time.

Source text is retained **only when the debugger is enabled** (the compiler
gets a `RetainSources` option set by `cmd/bag3l` when `--debug-listen` is
present). Everything else is always emitted.

The debuggee is the authority for source text: a remote client may not have
the files, or may have different versions.

## 7. VM changes

### 7.1 Trap flag

`VM.interrupt` (an `int32` loaded atomically at the top of every instruction)
becomes a bitmask:

| Bit | Meaning |
| --- | --- |
| `intrError` | An error was injected by `SignalError` (existing behavior). One-shot. |
| `intrDebug` | The debugger wants control before the next instruction. Sticky: stays set while stepping, while a pause or safepoint is requested, and while any watchpoint is active. |

`processInterrupt` clears only `intrError`. When `intrDebug` is set it calls
`m.dbg.OnTrap()` before the instruction at `co.ip` executes. The fast path
is one atomic load and one compare with zero.

Details settled by spike S2 (`docs/debugger_notes/S2.md`):

- `processInterrupt` is split into a fast path small enough to inline into
  the interpreter loop and an out-of-line slow path. Before the debugger it
  did not inline, so every instruction paid a call; the split is a net
  speed-up and a test guards that the fast path keeps inlining.
- Every writer preserves the other bit: `SignalError` sets `intrError`
  with an atomic OR, the error path clears it with an atomic AND, and
  `SetDebugTrap` uses the same pair for `intrDebug`.
- An injected error is delivered first; `OnTrap` is skipped when that left
  an error pending for the running coroutine (the loop returns the error
  instead of executing the instruction) and when no debugger is set.
- The interrupt check that `resumeWithoutRecovery` runs on its exit paths
  only delivers errors. No instruction follows there, so it never traps.
- The trap is taken before the fetch. A stop in `OnTrap` at an ip that
  holds `OpBreak` is followed on resume by `OnBreak` for the same ip, so
  the engine keeps a skip-once mark per (coroutine, ip) to avoid reporting
  a step stop and then a breakpoint hit for one instruction. The mark is
  set only for stops the user was told about: a safepoint that happens to
  land on a patched site must not swallow the breakpoint hit that follows.
- `SignalError` no longer captures a stack trace on the signalling
  goroutine (a data race that predates the debugger); the stack is filled
  in at the raise site on the VM's goroutine.

### 7.2 `OpBreak`

Breakpoints are implemented by patching. Setting a breakpoint at `(fn, ip)`
saves `fn.instrs[ip]` in the engine's table and overwrites its opcode with
`OpBreak`. The interpreter's `case OpBreak` calls `m.dbg.OnBreak()`, which
returns the original instruction; the loop then dispatches that instruction
without re-fetching, so resuming from a breakpoint needs no single-step
dance and an unpatched program never checks for breakpoints. The dispatch
is a `goto` to a label placed before the opcode `switch` (the shape chosen
by spike S2). `OnBreak` must never return `OpBreak`.

The VM side is `(*Fn).PatchBreak(ip)`, which replaces the whole
instruction and returns the original, and `(*Fn).RestoreInstr(ip, instr)`.
Patching an ip that already holds `OpBreak` panics, so several breakpoints
on one site must share one patch in the engine's table. The `OpBreak` case
does not check for a debugger: every VM that runs a patched function must
have one attached. `(*Fn).Instrs()` returns the current bytecode, patches
included; inside a hook `(*VM).DebugCurrent()` gives the running
coroutine's function and ip.

Per the repo convention this touches the `OpCode` enum, the interpreter
loop, and `computeMaxStack` (which must panic on `OpBreak`: patching happens
after stack bounds are computed, so it can never legitimately see one).
Disassembly always shows the original instruction.

Instructions are patched only at a safepoint (see 7.5).

### 7.3 Hook interface

```go
// Implemented by internal/debugger; nil when debugging is not enabled.
type Debugger interface {
    OnTrap(m *VM)                          // intrDebug set; before instr at co.ip
    OnBreak(m *VM) Instr                   // OpBreak hit; returns original instr
    OnError(m *VM, err *RuntimeError)      // first time an error is raised
    OnNativeCall(m *VM, fn Callable)       // only when native breakpoints exist
    OnCoroutineStart(m *VM, id uint32)
    OnCoroutineExit(m *VM, id uint32, err error)
    OnExit(m *VM, err error)
}
```

- Hooks are synchronous and never run concurrently with each other; a hook
  stops the world by not returning. `OnTrap`, `OnCoroutineStart` and
  `OnCoroutineExit` run on the coroutine's own fiber. Coroutine ids are
  fiber ids (`fiber.Fiber.ID()`; the main coroutine is 1; ids can have
  gaps).
- `OnCoroutineStart` runs before the coroutine's first instruction.
  `OnCoroutineExit` runs after its function finished, with the error it
  ended with.
- `OnExit` is called exactly once per `Run`, on the goroutine that called
  `Run`, after every coroutine exited and the VM shut down; also when `Run`
  fails before starting.
- An error injected with `SignalError` while a coroutine is stopped in a
  hook is delivered at the next instruction boundary: the instruction the
  coroutine was stopped before still runs. If that instruction is a
  blocking native call, the call starts with an already-cancelled context
  (`VM.Block` checks for a pending injected error), so terminating a
  stopped program does not wait for it.
- `OnError` is called from `wrapRuntimeError` at the point it first captures
  a stack (`rerr.Stack == nil`), i.e. at the raise site, before defers run
  and before any frame is popped. For an error returned by a native
  function the native frame is still on the call stack.
  Inside the hook `DebugCurrent()` reports the failing function and the ip
  of the failing instruction; for a native error the top frame is the
  native one, so there is no function. A rethrow of a caught error value
  (`catch e { throw e }`) is the same error and does not fire again.
- `OnError` also fires for an error injected with `SignalError`, once, in
  the first coroutine that raises it; `(*RuntimeError).Injected()` tells
  them apart. A coroutine blocked in a native call when the error is
  injected first raises the native's own cancellation error (not marked
  injected), so the engine tracks its own "terminating" state.
- `OnNativeCall` is called from `callExtFn` when the flag set by
  `VM.SetNativeCallHook` is on (one field test per native call when
  debugging is off), after the native frame is pushed and before the
  function runs. Native iterators advanced by `next` / `for` call their
  `Next` function directly, not through `callExtFn`, and are not hooked;
  the call that creates the iterator is.

### 7.4 Inspection API

`internal/vm/inspect.go` exports read/write access for the engine (the
hook plumbing is in `debug.go`). All of it is valid only while the world is
stopped. The API works on explicit handles (`DebugCoroutine`, `DebugFrame`)
that resolve on every call, so nothing it returns points into a stack.
Reads of another coroutine's frames from the engine's goroutine need a
happens-before edge before that coroutine resumes; `Scheduler.Release`
provides it.

- Enumerate coroutines (id, state, blocked-in native function if any).
- Enumerate a coroutine's frames: `Fn`/native callable, `ip`, `bp`, `nArg`,
  `argSlots`, `nLocals`, captures, try/catch depth, pending defers, iterator.
- Read/write a frame's argument, local and temporary slots; read/write
  through `ValueRef` boxes; read/write globals of a package.
- Read the instructions, position table and debug tables of an `Fn`.
- Inspect an `ILIterator`: state, saved `ip`, its stack, captures.

**Frames below an iterator frame.** While an `ILIterator` body runs,
`co.stack` is the iterator's stack and the host stack is held only in a Go
local of `resumeILIterator`. To let the debugger read slots of the frames
underneath, `resumeILIterator` records the host stack and `sp` on the pushed
frame (`frame.hostStack`, `frame.hostSp`). The inspection API resolves each
frame's slots against the right backing array by walking these links.

### 7.5 Stopping the world, safepoints

The scheduler is cooperative: at most one fiber executes Bag3l code. The
debugger exploits that.

`fiber.Scheduler` gains:

- `Hold() (idle <-chan struct{})` / `Release()`: while held, the scheduler
  does not dispatch any program fiber. Fibers that finish a blocking
  operation queue as ready and wait. `Hold` never waits and nests (a stop
  and a safepoint can overlap). The returned channel is closed when the
  scheduler is held and no fiber is active; a pause is `Hold()`, set
  `intrDebug`, then wait for either the hook to park or `idle`. A fiber
  started directly by the active fiber (`SwitchToNew`) is not a dispatch
  and still starts at once; `intrDebug` stops it at its first instruction.
  `Release` without a matching `Hold` panics.
- `RunExclusive(f *Fiber) (ran bool)`: while held and the world is stopped,
  run the debugger-owned fiber `f` as the logically active fiber (used by
  eval; see section 11). `f` may block and may start fibers. It returns
  `false` without running `f` when the scheduler's `Run` is not live (the
  program has exited). Calling it while the active fiber is executing
  rather than parked is a caller error the scheduler cannot detect.
  Releasing the last hold while it runs panics, so the engine must cancel
  and await an evaluation before resuming.

The exact invariants are in `docs/debugger_notes/S1.md` section 3. A hold
taken before `Run` starts does not delay the first fiber, so the pre-start
gate is the main coroutine's `OnCoroutineStart` hook: the engine parks
there, before the first instruction and with `Run` live, and takes the
hold from inside the hook. The engine reaches the scheduler through
`VM.DebugHold` / `VM.DebugRelease`.

The engine (`internal/debugger`, whose package documentation is the
reference for its states, stop protocol and locking) runs every function
that touches the stopped program on the goroutine that owns the stop: the
parked fiber's own goroutine, or the engine's watcher goroutine when the
world is idle.

**The world is stopped** when the scheduler is held and either the active
fiber is parked inside a debugger hook, or no fiber is active (every
coroutine is blocked in native code).

A **safepoint** is a short stop that does not produce a `stopped` event: the
engine sets `intrDebug`, the VM parks at the next instruction (or the world
is already idle), the engine performs the mutation (patching `OpBreak`,
installing a watchpoint), and execution continues. Every engine operation
that touches VM state runs either at a safepoint or while stopped; the DAP
server goroutine never touches VM state directly.

Consequences to document for users:

- Native blocking operations already in flight (I/O, `sleep`, subprocesses)
  keep running while the program is stopped; only their results are held.
  Wall-clock timeouts can therefore expire during a stop.
- A pause requested while every coroutine is blocked takes effect
  immediately; the reported coroutine is blocked inside a native frame.
- A pause (or a breakpoint change, which needs a safepoint) cannot take
  effect while the running coroutine is inside a long native call that
  does not block through the scheduler: it waits for the call to return.
- Terminating the debuggee injects an error that is not catchable, so a
  `try` in the program cannot swallow it.
- Resume order: after a stop in a hook the parked coroutine continues
  first; after an idle stop, coroutines continue in the order their
  blocking operations completed.

## 8. Execution control

All-stop model: one stop stops every coroutine; `continue` resumes all.

| Operation | Stops when |
| --- | --- |
| continue | breakpoint, watchpoint, error stop, pause, exit |
| step into (statement / line) | next statement start in the stepping coroutine, at any depth |
| step over (statement / line) | next statement start in the stepping coroutine at depth ≤ the starting depth |
| step out | the stepping coroutine is back in a frame that was below the stepping frame when the step began; stops at the instruction after the call |
| step instruction (into) | after one instruction; enters calls |
| step instruction (over) | next instruction at depth ≤ the starting depth |
| pause | before the next instruction of whichever coroutine runs next, or immediately if none is running |

Details:

- **Depth** is `len(co.callStack)`.
- **Line** granularity additionally requires, at the starting depth, the
  `(file, line)` to differ from the starting one: a statement start at a
  greater depth (step into) or a lower one stops the step whatever its line.
  **Statement** granularity stops at the next statement start even on the
  same line. Lines are compared only at statement starts, which always have
  a real position (instructions of synthesized code can map to an empty
  position).
- Stepping never stops inside native frames. Step-into over a native call
  that calls back into Bag3l code (`map(xs, fn)`, a pipeline stage) stops at
  the first statement of the callback. Step-over skips it.
- Generators: step-over a `for x in gen()` header skips the generator body
  (it runs at a deeper depth); step-into stops inside the body at the first
  statement start reached after its resume point (the resume ip itself need
  not be a statement start).
- A step belongs to one coroutine. Other coroutines run freely while the
  step is in progress; if one of them hits a breakpoint the step is
  cancelled and that stop is reported.
- If the stepping frame returns out of the coroutine's last frame, the step
  ends when the coroutine exits and the program continues.
- **Return values.** A step-out stop reports the values the callee returned
  (read from the stack at `OpRet`) as `$ret` (`$ret[0]`, …), shown at the
  top of the Locals scope until the next resume.
- **Entry.** With stop-at-entry the first stop is at the first statement
  executed by the program (package initializers of dependencies run as
  ordinary code and are debuggable). For a program whose main package has
  global initializers that statement is in `<init>`, before `main`.
- **Exit.** When `VM.Run` returns the engine sends `exited` (exit code) and
  `terminated`.

Details fixed by the implementation (`internal/debugger/step*.go`, whose
documentation is the full reference):

- A step is asked for one coroutine, which need not be the one that stopped.
  Anything else that stops the program ends it (a breakpoint, a pause, the entry)
  and is the stop that is reported; a pause that was waiting for the world to stop
  where the step ends is satisfied by the step's stop. A step also ends, with no
  stop, when its coroutine exits and when the program is terminated.
- A coroutine that is blocked in a native function, or ready, has the native frame
  on top of its call stack: the starting depth counts it, and the starting line is
  that of the innermost Bag3l frame, at its call. The step ends after the native
  function returns, at the first statement start of the frame that called it, on
  whatever line, since the depth is lower.
- Line granularity compares lines at the starting depth only, so a step into enters
  a one-line lambda that the line calls: a statement start in a deeper frame stops
  it, whatever its line. What it passes over is a statement on the starting line at
  the starting depth, as the next calls of the callback that the step began in, which
  a native function makes. A step over never reaches a deeper frame.
- Step out takes no granularity, and stops at the first instruction the coroutine
  runs in a frame that was below the stepping frame when the step began: the nearest
  frame of Bag3l code under it (the native functions between have no instructions),
  or one under that. A frame that a native function makes afterwards does not stop
  it, at any depth: the callback being called again, the lambda of the next stage of
  a pipeline. So when the stepping frame was called by a native function (a callback
  of `map`), the stop is in the Bag3l frame that called the native function, after it
  has returned, whatever else the natives call meanwhile. A step out of `main` stops
  in the program's own function, which has no source. Frames are told apart by their
  depth, function, generator and the base of their slots: the VM gives a frame no id.
- A step never stops in code the program index does not know (a closure that an
  evaluation made and that outlived it: spec 21), at any granularity.
- `$ret` is a list of the values of the callee's `return` statement, all of them
  (also the ones the caller does not keep, or a call that is a statement), so
  `$ret[0]` is the first even when there is one. It exists when the callee returned
  at least one value and the stop is the instruction after its call: not when it
  ended by an error, not when a native function called it, and a generator's `yield`
  is not a return. A step out that begins before the instruction that returns
  (`stepi`, an instruction breakpoint) reports it too. It is read-only, its elements
  included (`$ret[0]` cannot be assigned), and only the innermost frame of the
  stepping coroutine has it.

## 9. Breakpoints

All breakpoint kinds can be set before the program starts and while it runs
(applied at a safepoint). Each has a stable id, can be disabled without
being deleted, and counts its hits (reported, not yet usable as a
condition).

Rules fixed by the implementation (`internal/debugger/breakpoints*.go`):

- A request that cannot be bound is still a breakpoint: it is listed as
  unverified, with a message saying why.
- A site is patched only while at least one enabled breakpoint is bound to
  it, and several breakpoints on one site share the patch. A disabled
  breakpoint costs nothing.
- Replacing the breakpoints of a file (or all function or instruction
  breakpoints) keeps the id, enabled flag and hit count of every request
  that was already there, identified by what was asked for (file and
  requested line and column, function name, address), gives new ids to the
  rest, and deletes what is no longer listed. Ids are never reused.
- When a breakpoint coincides with an entry, pause or step stop at the
  same instruction, the stop that was reached first is the one reported
  and the breakpoint's hit is neither reported nor counted. Hits during a
  debugger evaluation or while the program is being terminated are not
  counted either.
- When several kinds hit at once the reported reason is the source
  breakpoint's, then the function breakpoint's, then the instruction
  breakpoint's; the ids of all of them are reported.
- When the program exits every instruction is restored. Breakpoints set
  afterwards are recorded but patch nothing.

### 9.1 Source breakpoints

- Location: `file:line` or `file:line:col`.
- Binding: the statement start on that line with the smallest column; with a
  column, the statement start at or after that column on that line. This
  gives **inline breakpoints**: in `xs | filter(func(x) { return x > 2 })`
  a column inside the lambda binds to its body, not to the pipeline
  statement. `breakpointLocations` lists the candidates on a line.
- A line with no statement start binds to the next line that has one in the
  same file; the adjusted position is reported back. The same happens for
  a column past the last statement start of its line: only statement-start
  columns bind, so a column in the middle of a statement moves forward.
- One source position can be a statement start at several instructions
  (the `for` header: on entry and per iteration). A breakpoint there is
  patched at every one of them.
- File matching: exact path as recorded by the compiler first; otherwise a
  unique suffix match on path components (so `wc.b3:10` and remote absolute
  paths both work). Ambiguity is an error listing the candidates. The
  suffix relation is checked in both directions, so an absolute client
  path matches a recorded relative one; when one recorded path is itself a
  suffix of another (`main.b3` and `p/main.b3`) an absolute path can match
  both and is ambiguous. `bag3l/status` reports the debuggee's working
  directory so a client can turn its paths into the recorded form.
- A breakpoint in a file that is not part of the program is reported as
  unverified (all packages are compiled before execution, so there is no
  late loading to wait for).

### 9.2 Function breakpoints

- Names: `f` (main package), `pkg.f`, builtins such as `str.split` or
  `print`. `pkg` is a package's full name or a unique suffix of it
  (`hex.encode` for `encoding/hex`). A plain `f` is looked up among the
  main package's functions first, including the named functions of a
  script without `func main` (which are closures of the synthesized
  `main`), then among the global builtins; a user function shadows a
  builtin of the same name.
- Bag3l functions: binds to the first statement start after
  `OpInitCallFrame`, so parameters are padded and readable. For a generator
  it binds to the outer function (the call), not each resume. A function
  with no statement start (empty body, declarations only, the outer
  function of a generator) binds to the first instruction after
  `OpInitCallFrame`.
- Native functions: stop in `OnNativeCall` with the native frame on top;
  its arguments are shown as `arg0…argN`.
- Anonymous closures cannot be named; use a source breakpoint.

Details fixed by the implementation (`internal/debugger/native_bp.go`):

- A breakpoint on a native function is verified and has no position: no
  file, line, address or `instructionReference`; its function is the
  qualified name (`str.split`, `$global.print`).
- The VM's native-call hook is on exactly while at least one enabled
  breakpoint is bound to a native function.
- The stop is before the function runs; writing `arg0…argN` there changes
  the call. A step or pause stop at the calling instruction and the
  breakpoint's stop are two stops. A hit ends a step in progress.
- Two names that reach one function (`hex.encode`, `encoding/hex.encode`)
  are two breakpoints, both reported and counted.
- Not seen: the `next` and close functions of a native iterator advanced
  by `next` or `for` (the call that makes the iterator is seen).

### 9.3 Instruction breakpoints

Bind to an exact `(fn, ip)`; see the address format in 13.3. They stop
before the instruction executes.

### 9.4 Error breakpoints

Three independent filters:

| Filter | Stops on | Default (built-in client) |
| --- | --- | --- |
| `runtime` | Uncatchable runtime errors: nil dereference, divide by zero, stack overflow, type errors, … | on |
| `uncaught` | A `throw` (or catchable native error) that no enclosing `try` will catch | on |
| `throw` | Every `throw` and catchable native error, caught or not | off |

- The stop happens at the raise site, before unwinding: the failing frame,
  its locals and its operand stack are intact. Resuming lets the error
  propagate exactly as it would have.
- "Will be caught" is decided at raise time (`VM.DebugWillCatch`) by
  scanning the coroutine's frames for an active `tryCatch`. Two kinds of
  entry do not count: the implicit `try` the compiler wraps around every
  `for` loop to close its iterator (it always rethrows), and the entries of
  a frame that is running its defers. It is exact for pure Bag3l stacks and
  best-effort across native frames (native code may swallow or rethrow an
  error).
- The error is available as `$error` (message, thrown value, recoverable
  flag) until the next resume.
- Errors raised inside debugger evaluations never trigger these.

Details fixed by the implementation (`internal/debugger/err_bp*.go`):

- An error that is not recoverable is for `runtime` alone; a recoverable
  one that will be caught is for `throw` alone; one that will not be
  caught is for `uncaught` and `throw`, and with both on the stop is
  reported for `uncaught`.
- The filters are engine state, all off until a client sets them. Setting
  them replaces the whole set, works in every state, and applies to the
  next error raised. A detach turns them off with the breakpoints.
- `$error` is the error value as a `catch` block would get it: its summary
  is the message and its children are `error` (the thrown value) and
  `stack`. Whether it is recoverable is part of the stop's description,
  not a child. It is read-only. It is listed in the Locals of the
  innermost Bag3l frame of the stopped coroutine, and evaluable there and
  in the native frames above it (the raise site of a native error).
- No stop for: an error injected from outside, any error once the program
  is being terminated, a rethrow of an error already reported.

### 9.5 Data breakpoints (watchpoints)

Stop when a storage location's value changes.

- Watchable locations: a local, parameter, capture or global; a list
  element `xs[i]`; a map entry `m.k` / `m[k]`.
- Trigger: change detection, not write detection. After each instruction
  the engine compares the location's current value with the last seen one:
  `==` semantics for `TraitEq` types, identity otherwise. Mutating the
  *contents* of a collection held in a watched variable does not trigger;
  watch the element instead.
- The stop is reported after the instruction that made the change, with old
  and new values.
- Lifetime:
  - non-lifted local/parameter: removed automatically when its frame exits
    (the client is told via a `breakpoint` event);
  - lifted variable or capture: follows the `ValueRef` box;
  - global: until deleted;
  - element/entry: the watchpoint holds a reference to the container
    (keeping it alive); a deleted entry or out-of-range index counts as a
    change to "absent".
- Cost: while any watchpoint is active the VM runs with `intrDebug` set and
  takes the hook on every instruction. The engine skips the comparison
  unless the previous instruction was a store or a call. This is expected
  to be several times slower than free running and is stated in the UI.
  Measured in E4 (`docs/debugger_notes/E4.md`), one watchpoint that never
  fires against free running with the debugger attached: 3.0x to 5.9x for a
  global, and up to 13.8x for a local of the running frame in a store-heavy
  loop (each comparison builds the frame view). The call of the hook on
  every instruction, not the comparison, is 72% to 84% of the added time.

Details fixed by the implementation (`internal/debugger/data_bp*.go`, whose
header comment in `data_bp.go` is the reference):

- A target is resolved at a stop, from a variables handle and a child
  name or from an lvalue (`name`, `c[i]`, `c.m`; a negative index counts
  from the end; an index or entry that is absent can be watched). Strings
  and values that are not lists or maps have no watchable elements. The
  captures of a function value are watchable. A local of a suspended
  generator is not.
- Same value: `==` for int, float, bool and str (an int and a float by
  value; NaN is the same as NaN), `==` of the type for other `TraitEq`
  types, identity otherwise.
- The comparison runs after a store, an initialization of a local or
  global, a call, and an instruction that runs an iterator, and whenever
  the previous instruction is not known (a coroutine switch, a return, a
  function entry, the end of a stop). The stop is reported for the
  coroutine running at that point.
- An entry stop, the end of a step or a pause at the same instruction
  wins over a change: the change is neither reported nor counted, and is
  not reported later. A breakpoint at that instruction is skipped when
  the watchpoint stop came first.
- A watchpoint on a frame variable is removed when its frame exits or its
  coroutine ends, with an event. A frame has no identity the VM keeps, so
  a disabled one cannot be followed while the program runs: enabling it
  after the program has run removes it. A target of a frame variable is
  good only for the stop it was resolved in; set later it is listed
  unverified.
- A change made by the debugger (an evaluation, a set) is not reported.
- A watchpoint on a lifted local follows the box it was set on: when the
  declaration runs again (the next loop iteration or call) the variable
  has a new box, and the watchpoint stays on the old one.
- While the program is being terminated watchpoints report nothing and do
  not hold the trap.

## 10. Inspection and mutation

### 10.1 Scopes

For a Bag3l frame:

| Scope | Contents |
| --- | --- |
| Locals | `$ret` / `$error` when present; parameters in declaration order; named locals whose scope contains the frame's ip; for synthesized frames, captures originating in the wrapped function. Extra arguments beyond the declared parameters appear as `args[N]`. |
| Captures | Variables captured from enclosing functions, by name. |
| Globals | Named globals of the frame's package. |
| IL Stack | Every slot of the frame from `bp - argSlots` to `sp`, labelled `arg`, `local` (with name if any) or `tmp`, with the raw slot content (boxes shown as boxes). |
| Registers | `ip`, `sp`, `bp`, `nArg`, `argSlots`, `nLocals`, try depth, pending defers, call depth. |

A local that is in scope by position but whose initialization has not run
yet is not shown. Native frames have one scope, Arguments.

### 10.2 Value rendering

| Type | Summary | Children |
| --- | --- | --- |
| nil, bool, int, float | literal | — |
| str | quoted, escaped; truncated at 200 chars with total length | full text on request |
| list | `list(len)` + preview | indexed, paged |
| map | `map(len)` + preview | entries in insertion order; non-string keys shown as `[key]` |
| func / closure | `func name` + declaration position | captures by name |
| iterator | see section 12 | |
| error | message | `error` value, raise-site stack |
| regex | pattern | — |
| native objects | `String()` and `Type()` | — |

Every value reports its `Type()`. Children are fetched lazily, so cyclic
structures are safe. Every variable carries an `evaluateName` that
re-evaluates to it (`xs[3].name`).

Details fixed by the implementation (`internal/debugger/values*.go`,
`scopes*.go`, `frames*.go`):

- Each name appears once in Locals: the innermost variable of that name (a
  local hides a parameter of the same name, and an inner local hides an outer
  one). The list is in declaration order, parameters first, and not in the order
  of that lookup. A hidden variable has no `evaluateName`, and neither do extra arguments,
  IL slots, registers, or map entries whose key has no literal form (a list,
  NaN, an infinity: `nil` and the floats, ints, bools and strings have one).
- Frame names: `<lambda>` for a function literal, `<init>` for a package
  initializer, `<program>` for the program's entry function, the exported
  name for a native function (`str.fields`, `print`). A native function that no
  package exports, such as the `next` of the iterator that `map` returns, has the
  name of its Go function, as a stack trace shows it (`lib.(*mapIter).Next-fm`;
  E3, N1).
- A frame at an instruction that the compiler synthesized (where `finish` stops
  after a generator body, a callback of a `for`, or a deferred call) has no
  position of its own: it shows the nearest earlier position of its function,
  with no column. One with none before it, such as `<program>`, shows none.
- A truncated string shows its first 200 characters and the total length,
  and has one child, `full`, with the whole text. Collection previews show
  at most five elements; nested collections appear as `list(n)` / `map(n)`.
  So does the collection that an error in a preview (an element, a value or a
  key) was thrown with, since the two can hold each other; an error on its own
  shows that collection's preview as its message.
- The renderer never calls a collection's own `String()`: a list that
  contains itself overflows the Go stack there (a bug that predates the
  debugger; `print` of such a list crashes the process).
- Captures of a closure value and the fields of an error are read-only.
  Arguments of a native frame can be assigned.

### 10.3 Setting values

Anything shown as a variable can be assigned, with the new value given as a
Bag3l expression evaluated in the frame's scope:

- locals, parameters, captures (through the box when lifted), globals;
- list elements and map entries (via `SetIndex`, so the type's own rules
  apply: strings are immutable, list indices must be in range; an entry whose
  key is NaN is refused, since no lookup finds that key);
- IL Stack slots (IL mode; writes the raw slot, refused for slots holding a
  box).

Read-only symbols (functions, imports, constants) are refused. Assignment
through an arbitrary lvalue expression is also available (`set
cfg.retries[0] = n + 1`).

## 11. Expression evaluation

Used by `print`, `set`, watch expressions, `whatis`, and the values of
`setVariable`.

### 11.1 Semantics

- Any Bag3l **expression**, with the full language: operators, indexing,
  optional access, literals, lambdas, pipelines, calls to program functions
  and builtins. Side effects are real.
- Name resolution, innermost first, matching the language's own scoping:
  debugger pseudo-variables (`$ret`, `$error`), locals/parameters/captures
  visible at the selected frame's ip, the imports of the file containing
  that ip, globals and functions of the frame's package, package-scope
  imports, the `global` package. Any frame of any coroutine can be the
  scope, including frames below native frames and frames of blocked
  coroutines.
- `$` is not valid in Bag3l identifiers. The lexer's grammar
  lets an identifier start with `$`, and the lexer wrapper keeps `$name` an
  identifier only when compiling a debugger expression and only for the
  pseudo-variable names in scope; in ordinary programs it remains the same
  lexical error as before.
- A closure captures only what its body references, so a variable of an
  enclosing function that the selected frame's function never mentions is
  not available in that frame.
- Without a frame (program not started, or a native-only context)
  resolution starts at the main package's globals; no file's imports are
  visible, only package-scope ones.
- A frame stopped before the end of its prologue has no usable variables
  yet: only package-level names resolve there.
- An expression evaluates to exactly one value. A call to a function that
  returns nothing fails at run time with the language's own error; the
  client may present that case specially.
- Assignments to resolved variables inside the expression's lambdas write
  to the real variables.

### 11.2 Mechanism

1. **Compile.** `compiler.CompileEval(scope, text)` parses the text with
   the ordinary unit parser, requires a single expression statement (or a
   single assignment for `set`) and compiles `return <expr>` as the body of
   a closure in a synthetic *eval package*. Each frame variable the
   expression references becomes a capture of that closure. The eval
   package aliases the frame package's globals array and lists the frame
   package and its `Deps` as its own dependencies, so global, function and
   import references compile to the ordinary opcodes. Names are resolved
   from the retained debug tables by a standalone resolver, never from the
   original compiler scopes. Compile errors are returned as values
   (position in the text and message), not logged. Compilation reads only
   immutable data, so it may run while the program runs (see
   `docs/debugger_notes/S3.md`). The VM must exist before the first
   compile, because the eval package shares the globals storage that
   `NewVM` allocates. The result lists the variables to bind in capture
   order (`compiler.EvalProgram.Captures`).
2. **Bind.** The engine builds the closure's capture list. A lifted
   variable or a capture of the frame contributes its existing `ValueRef`
   box. A non-lifted variable is **copied in and out**: it is bound to a
   fresh box holding its value, and after the evaluation (also a failed
   one) the box is written back to the slot, resolved afresh. A pointer
   into the stack is not used: it would dangle in a closure that outlives
   the evaluation and lose writes if the owning stack is reallocated. The
   one visible difference from aliasing is that a closure created by the
   expression that outlives it keeps a detached copy of a non-lifted
   variable. The write-back is skipped for a suspended generator's slot
   if the expression resumed that generator.
3. **Run.** The closure runs on a scratch coroutine (own operand stack and
   call stack) via `Scheduler.RunExclusive`, with `m.co` saved and restored
   around it. Program coroutines stay held. An error or stack overflow in
   the expression unwinds only the scratch coroutine and is reported as the
   evaluation's failure; the debuggee's coroutines are untouched apart from
   whatever side effects the expression had.

Rules during an evaluation:

- Breakpoints, watchpoints, stepping and error stops are disabled.
- If the expression blocks (I/O, `sleep`), the debugger waits; no program
  coroutine is scheduled meanwhile.
- A coroutine started by the expression runs until it first blocks or
  finishes, then is held like any other. It belongs to the program: it
  does not inherit the evaluation's cancellation or deadline.
- Cancellation: a `pause` request (Ctrl-C in the client) aborts the
  evaluation by injecting an error into the scratch coroutine and then
  cancelling its blocking context, in that order. The injection is
  targeted at the scratch coroutine (`SignalError` is not used: it reaches
  every coroutine and cancels every blocked operation), is non-recoverable
  so a `try` in the expression cannot swallow it, and captures no stack on
  the signalling goroutine.
- The scratch coroutine runs on its own fiber (`VM.DebugEval`). While an
  evaluation runs the VM does not call `OnTrap`, `OnError` or
  `OnNativeCall`, neither for the scratch coroutine nor for program
  coroutines the expression starts. `OnBreak` is still called at a patched
  site, because only the engine knows the original instruction, and must
  return it without stopping (`VM.DebugEvaluating()` tells the hook).
  `OnCoroutineStart` / `OnCoroutineExit` are reported for coroutines the
  expression starts, never for the scratch coroutine, which is also
  invisible to the inspection API. The inspection API takes coroutines
  explicitly, because `m.co` is the scratch coroutine while an evaluation
  runs.
- A coroutine started by the expression that never blocks keeps the
  evaluation from returning, and a cancellation cannot interrupt it.
- One evaluation at a time: a second one fails while the first runs. The
  engine holds the scheduler for the whole evaluation and must cancel and
  await it before resuming.
- Timeouts: `watch` and `hover` contexts abort after 1 s; `repl` has none.
- Evaluation requires the world to be stopped. `evaluate` while running is
  an error.

Details fixed by the implementation (`internal/debugger/eval.go`):

- The engine evaluates only at a stop. Before the program has started
  (the start gate) an evaluation fails as "not stopped"; the scope
  "without a frame" of 11.1 is what frame id 0 and a native frame give
  at a stop.
- The `clipboard` and `variables` contexts have the 1 s limit of `watch`
  and `hover`. An assignment (`set`, `setExpression`, an
  expression-valued `setVariable`) has none.
- An assignment is not an expression: `evaluate` of `x = 1` is refused
  without running, and `set` is the way to assign.
- Any resume (continue, a step, terminate) cancels a running evaluation
  and waits for it to end, as `pause` cancels it without ending the stop.
- An expression-valued assignment to a variable or a child evaluates the
  expression first, so its side effects remain when the assignment is
  then refused.
- A pseudo-variable is bound to a copy: an assignment into `$ret` from
  an expression does not change what `$ret` shows.

## 12. Coroutines and iterators

### 12.1 Coroutines

- Each coroutine is a DAP thread; the thread id is the fiber id. Names:
  `main`, or `co <id>: <entry function>`. That is the name on the wire and in
  `--json`; the text of line mode shows the entry function next to the id
  (`<lambda>`), without the `co <id>:`.
- States: `running` (the one that hit the stop), `ready`, `blocked` (with
  the native function it is blocked in), `exited`. A blocked coroutine can
  become ready during a stop, when its native operation completes: the
  hold stops dispatch, not the operation.
- Every coroutine's call stack, scopes and variables are inspectable while
  stopped, and usable as an evaluation scope.
- `thread` events report start and exit. DAP's `thread` event has no field for
  an error, so an exit caused by one is told by an `output` event of category
  `console` that comes first, with the message (13.5).
- Selecting a coroutine in the client changes which stack is shown; it does
  not change which coroutine runs next (scheduling is not controllable).

Details fixed by the implementation (`internal/debugger/coroutines.go`):

- The list that `threads` and `bag3l/coroutines` show (`Engine.Coroutines`) is
  read from the stopped program, so it exists only at a stop. It holds the live
  coroutines, by id. A coroutine that has exited is not in it: `exited` is the
  client's state, which learns of the exit from the `thread` event and may go
  on showing the coroutine.
- `main` is the coroutine with id 1. The entry function is named as the
  coroutine's outermost frame is (10.2): `<lambda>` for a function literal.
- When the world stops idle, with every coroutine blocked, no coroutine is
  `running`; the stop reports the lowest blocked one.
- A state is read once, when the list is made. A coroutine whose native
  function has returned, while the hold keeps it from running, is `ready` and
  has no blocked-in function. A later list in the same stop can show a
  `blocked` coroutine `ready`, and never the reverse.
- The top location is that of the innermost Bag3l frame, so a `blocked` or
  `ready` coroutine shows where it called the native function from. The list
  gives that frame's id, which `scopes` takes.
- The `CoroutineExited` event carries the error the coroutine ended with,
  whatever it is: its text is the message followed by the raise-site stack
  (`vm.RuntimeError.Message()` gives the message alone), and an exit that
  `Terminate` causes carries `ErrTerminated`.

### 12.2 Generators (`ILIterator`)

A generator value expands to:

| Child | Meaning |
| --- | --- |
| `state` | `suspended at file:line`, `not started`, `running`, `finished`, `closed` |
| `function` | The user function it came from |
| locals | Its named locals and captured parameters, read from the iterator's own stack |
| `defers` | Number of pending defers |

The VM does not distinguish a generator that ran to its end from one that
failed or was closed early, so `finished` and `closed` are one state,
shown as `finished`.

Locals of a suspended generator can be modified like any others. A running
generator's frame also appears in the call stack of the coroutine running
it, named `<fn> (iterator)`.

Native iterators show only their type and closed state.

Details fixed by the implementation (`internal/debugger/gen_values.go`,
`gen_scope.go`):

- Locals are children only while the generator is suspended. A running
  generator shows `state` and `function` (its locals and defers are those
  of its frame in the call stack); one that has not started or has
  finished shows `state`, `function` and `defers` = 0. A generator that
  has not started does not show its parameters.
- Captures that are variables of enclosing functions are not children. An
  expression in the generator's scope reads them all the same.
- A local named `state`, `function` or `defers` is shown as
  `state (local)`. The children have no evaluate name.
- Setting a local with an expression evaluates it in the generator's
  scope, at the yield it is suspended at.
- A handle belongs to the generator in the state it was given out in. A
  write through it after the generator was resumed (even to the same
  `yield`), finished or closed fails and writes nothing; asking for the
  variable again gives a handle that writes.

## 13. Remote API (DAP)

The debuggee implements the Debug Adapter Protocol over the socket.
Anything not listed here is unsupported and answered with an error
response.

### 13.1 Session sequence

```
client                                   debuggee
  │ ── initialize ─────────────────────────► │
  │ ◄───────────────── capabilities ──────── │
  │ ── attach {token, …} ──────────────────► │   (or launch: same semantics)
  │ ◄───────────────── success ───────────── │   wrong token: error + close
  │ ◄───────────────── initialized (event) ─ │
  │ ── setBreakpoints / set…Breakpoints ───► │
  │ ── configurationDone ──────────────────► │   program starts if it was waiting
  │ ◄───────────────── stopped (entry) ───── │   if stopOnEntry
```

`attach` / `launch` arguments:

| Argument | Type | Default | Meaning |
| --- | --- | --- | --- |
| `token` | string | — | Required. |
| `stopOnEntry` | bool | `false` | Stop at the first statement (only if the program has not started). |
| `forwardOutput` | bool | `false` | Send what the program writes through the VM's stdout/stderr writers as `output` events (in addition to writing it normally). Output written directly to the file descriptors by subprocesses is not captured. |
| `sourceReferences` | bool | `false` | Give every source a `sourceReference` so the client always fetches text from the debuggee. |

`launch` exists so editors that spawn the debuggee themselves and insist on
a launch configuration work; the program and its arguments always come from
the debuggee's own command line.

If the program is already running (`--debug-nowait`, or a re-attach), the
sequence is the same and `configurationDone` starts nothing.

### 13.2 Capabilities

Supported (`true`): `supportsConfigurationDoneRequest`,
`supportsFunctionBreakpoints`, `supportsInstructionBreakpoints`,
`supportsDataBreakpoints`, `supportsBreakpointLocationsRequest`,
`supportsSetVariable`, `supportsSetExpression`, `supportsEvaluateForHovers`,
`supportsClipboardContext`,
`supportsCompletionsRequest`, `supportsDisassembleRequest`,
`supportsSteppingGranularity`, `supportsExceptionInfoRequest`,
`supportsLoadedSourcesRequest`, `supportsDelayedStackTraceLoading`,
`supportsTerminateRequest`, `supportTerminateDebuggee`,
`supportsValueFormattingOptions` (hex for ints). Also
`supportedChecksumAlgorithms: ["SHA256"]`.

`exceptionBreakpointFilters`: `runtime` (default on), `uncaught` (default
on), `throw` (default off).

Not supported (`false`/absent): conditional breakpoints, hit conditions, log
points, step back, restart frame, goto targets, restart request, modules,
read/write memory, single-thread execution requests, step-in targets.

### 13.3 Requests

| Request | Notes |
| --- | --- |
| `initialize`, `attach`, `launch`, `configurationDone` | 13.1 |
| `disconnect`, `terminate` | Section 5 |
| `setBreakpoints` | Source breakpoints; `column` honored; replies with bound line/column and `instructionReference` |
| `breakpointLocations` | Statement starts in the requested range |
| `setFunctionBreakpoints` | 9.2 |
| `setInstructionBreakpoints` | 9.3 |
| `setExceptionBreakpoints` | 9.4 |
| `dataBreakpointInfo`, `setDataBreakpoints` | 9.5; `accessTypes: ["write"]`; `dataId` is an opaque string, `null` when the location cannot be watched |
| `threads` | Coroutines |
| `stackTrace` | Paged (`startFrame`, `levels`). Frames carry `instructionPointerReference`; native frames have no source and `presentationHint: "subtle"` |
| `scopes`, `variables` | Section 10; `variables` is paged for lists and maps; IL Stack and Registers scopes have `presentationHint: "registers"` and are `expensive` |
| `setVariable`, `setExpression` | 10.3 |
| `evaluate` | Section 11; contexts `repl`, `watch`, `hover`, `clipboard`, `variables` |
| `completions` | Names visible in the frame, members of the value left of a `.`, package symbols |
| `continue` | Always `allThreadsContinued: true` |
| `next`, `stepIn`, `stepOut` | `granularity`: `statement`, `line`, `instruction` |
| `pause` | Also cancels a running evaluation |
| `disassemble` | Below |
| `source` | Text by `sourceReference` or by `source.path` |
| `loadedSources` | Every compiled file with `checksums` (SHA-256) |
| `exceptionInfo` | Message, filter id, whether catchable, raise-site stack |

Handles (`variablesReference`, `frameId`) are valid until the next resume,
as usual for DAP. All ids and handles are positive; 0 means none.

Error responses set `message` (short) and `body.error` (`id`, `format`,
`showUser`). Requests that need the program to be stopped fail with
`message: "notStopped"`.

Columns in the position table are byte offsets. The DAP layer converts
them to and from the client's column unit (UTF-16 code units by default)
using the retained source text.

**Instruction addresses.** A `memoryReference` /
`instructionPointerReference` is a string: `0x` followed by 16 lowercase
hex digits (DAP treats an address without the prefix as decimal). One
address unit is one instruction, so DAP's `offset` and `instructionOffset`
add up. The 64-bit value is:

```
bits 63..48  package index
bits 47..24  function literal index within the package (24 bits, the
             existing OpNewIter limit)
bits 23..0   ip
```

The package index is the package's position in the program's list of packages (the
main package is the last), not `CompiledPackage.Index`, which is 0 for every builtin
package.

`disassemble` returns, per instruction: address, mnemonic with decoded
operands, `symbol` (function name at ip 0), and source location when the
position table has an entry starting there. Operands are symbolized:
variable names for local/arg/capture/global loads and stores, literal values
for `LoadLiteral`, target ips for jumps, `narg`/`nret`/`expand` for calls.
Offsets that fall outside the function yield DAP "invalid" filler
instructions. Patched instructions are shown as the original.

### 13.4 Events

`initialized`, `stopped` (reasons: `entry`, `step`, `breakpoint`, `function
breakpoint`, `instruction breakpoint`, `data breakpoint`, `exception`,
`pause`; always `allThreadsStopped: true`; `hitBreakpointIds` filled),
`continued`, `thread`, `breakpoint` (only for a watchpoint that the debuggee
removed by itself, reason `removed`, 9.5: the other breakpoints are bound, or
not, when their request is answered, since every package is compiled before the
program runs), `output` (categories `stdout`, `stderr`, `console` for debugger
notices), `exited`, `terminated`.

### 13.5 Custom requests

For what DAP cannot express. All are optional for a client.

| Request | Purpose |
| --- | --- |
| `bag3l/coroutines` | Coroutine list with state, blocked-in function, entry function, top location |
| `bag3l/functions` | Functions matching a filter: name, package, kind, source range, base address, instruction count |
| `bag3l/functionAt` | The function containing an address or a source position (lets a client disassemble a whole function without guessing bounds) |
| `bag3l/packages` | Packages with their imports and global names |
| `bag3l/status` | State (`waiting`, `running`, `stopped`, `exited`), stop reason, program path and arguments, working directory, VM version, protocol version; at a stop at data breakpoints, what changed |

`bag3l/status` carries a protocol version integer; the built-in client
refuses a debuggee with a different major version.

Details fixed by the implementation (`internal/debugger/dapserver`):

- `setExceptionBreakpoints` replaces the whole filter set and works in
  every state. An unknown filter id fails the request and changes
  nothing. A `filterOptions` entry with a condition, and every
  `exceptionOptions` entry, is answered unverified and not set. The
  entries of the response have no ids.
- The `stopped` event of an error stop has `description` (`runtime error`,
  `uncaught error` or `caught error`: the kind of the error, not the
  filter) and `text` (the message, cut at 4,096 characters).
- `exceptionInfo`: `exceptionId` is the filter that stopped the program
  (only `runtime` is an error no `try` can catch); `breakMode` is `always`
  if a `try` will catch the error and `unhandled` if not; `description`
  and `details.message` are the message; `details.typeName` is
  `runtime error` or `error`; `details.evaluateName` is `$error`;
  `details.stackTrace` is the innermost 50 frames, one to a line.
- The built-in client keeps the filter set like its breakpoints (sent at
  start and on reattach, so `restart` keeps it) and starts with `runtime`
  and `uncaught` on. A program that ends with an uncaught error therefore
  stops at the raise site first; `bag3l --debug --exec continue` on such a
  program ends at that stop.
- `dataBreakpointInfo` needs a stop. With a `variablesReference` it is about
  the child of that value called `name` (a variable of a scope, an element of
  a list, an entry of a map); without one, `name` is an lvalue, evaluated in
  the scope of `frameId` (0 is the program's own scope) like an `evaluate`,
  with its effects for the container and the index of an element. A location
  that cannot be watched, and a name that the container has no child of, are
  answered with `dataId: null` and a `description` that says why. A text that
  does not compile, a stale reference, an evaluation that fails and a program
  that is not stopped are errors, as for `evaluate`. A location that can be
  watched has `accessTypes: ["write"]` and a `description` that names it and
  says where it is (`n (local of main)`, `xs[2] (element of a list)`).
- A `dataId` is an opaque string: a prefix that is random for each run of the
  debuggee and a number, so that one of another run is not taken for one of
  this. The server keeps the table from the strings it gave to the engine's
  targets, and bounds it: it remembers the last 1,000 that no data breakpoint
  uses, the oldest forgotten first, and every one that the last
  `setDataBreakpoints` named (a request names at most 10,000, as for the other
  breakpoints), because a client sends the whole set again on every change. A
  clean detach clears the table with the breakpoints; a lost connection leaves
  both.
- `setDataBreakpoints` replaces the data breakpoints, works in every state of
  the program, and answers an entry for each one of the request, in order. A
  `condition`, a `hitCondition`, an `accessType` that is not `write` (none is
  `write`) and a `dataId` that the table does not have are not set, and are
  answered unverified with a message, as the other breakpoint requests do; so
  is a variable of a frame that the program has run since it was found, which
  the engine cannot bind (spec 9.5).
- The `stopped` event of a stop at data breakpoints has the reason `data
  breakpoint`, the thread that made the change and `hitBreakpointIds`. Its
  `description` says what changed (`n changed`, and `(and N more)` if several
  did) and its `text` has a line for each change, `n: 0 → 4` (`<absent>` for
  the value of a location that has none), at most 20. DAP has no place for
  the old and the new value, so `bag3l/status` has them while the program is
  stopped there: `dataChanges`, a list in the order of `hitBreakpointIds`, of
  `id`, `description`, `old` and `new` (`value` and `type`, or `absent`), at
  most 1,000.
- A watchpoint that the engine removes (the frame of its variable exited, or
  its coroutine ended) is told with a `breakpoint` event of reason `removed`
  whose breakpoint has the `id` of the watchpoint, `verified: false` and the
  reason as its `message`. One that the client deletes or replaces is not.

- A `sourceReference` is 1 + the position of the file among the program's
  source files, the same for the life of the debuggee. A source with no
  file to read (`<inline>`) always has one. `Source.path` is the path the
  compiler recorded, often relative to the debuggee's working directory
  (`bag3l/status` reports it); `pathFormat: "uri"` is not supported.
- `threads` answers while the program runs, from the coroutines the server
  has seen start and exit, with the names `main` / `co N`; at a stop the
  names are the engine's.
- A coroutine that ends with an error is reported by an `output` event of
  category `console`, sent before its `thread` exited event (DAP has no
  field for the error). A client with `forwardOutput` also gets the
  program's own report of it in category `stderr`.
- `next` / `stepIn` / `stepOut` without `granularity` step by `statement`.
- A breakpoint with `condition`, `hitCondition` or `logMessage` is not set
  and is answered unverified with a message.
- `disassemble` and `breakpointLocations` work in any state.
  `breakpointLocations` on a file that is not part of the program answers
  an empty list. Filler instructions have `presentationHint: "invalid"`.
- Output is forwarded one `output` event per write, only to an attached
  client that asked for it; nothing written while no such client is
  attached is kept. A subprocess that was handed the file descriptor
  itself is not captured.
- Sizes a client controls are bounded: a page of `variables` or
  `stackTrace` has at most 10,000 items whatever `count` / `levels` ask
  for, `disassemble` at most 4,096 instructions, and a request that sets
  more than 10,000 breakpoints is refused. The text of an expression
  (`evaluate`, `setExpression`, the value of `setVariable`, `completions`)
  is at most 64 KiB, and `completions` answers at most 1,000 items.
- `evaluate` with a context it does not know, or none, is `repl`. Its
  failures have their own `message` and error id: `compile error` (11,
  with `line` and `column` of the first problem in `body.error.variables`,
  in the client's units), `runtime error` (12, the message and the stack),
  `timeout` (13), `evaluation in progress` (14), `cancelled` (10, after a
  `pause`), `not an expression` for an assignment. The `clipboard` context
  gives the same summary as the others.
- `setExpression` assigns and then evaluates the expression again to
  answer the new value, so the subexpressions of the lvalue run twice. If
  that reading fails the response is still a success, with a value that
  says it is unavailable.
- `completions` needs a stop. It offers the names visible in the frame,
  the symbols of a package after `pkg.`, and after `path.` (identifiers
  and `.name` steps only, evaluated with the 1 s limit) the keys of a map
  that are identifiers. The match is by prefix and case sensitive. Every
  item carries `start`.
- With `format.hex` integers are shown as `0xff` and `-0xff`; names of map
  keys and counts stay decimal.
- A variable that is a parameter of its frame's function has the attribute
  `bag3l.param` in `presentationHint.attributes`, and one that is an
  argument the caller passed beyond the parameters (`args[N]`) has
  `bag3l.extraArg`; `readOnly` goes with them where it applies. A client
  tells the parameters from the locals in the Locals scope by them.
- `bag3l/coroutines` needs a stop (`notStopped` otherwise). The bodies of
  the `bag3l/*` requests are defined in `dapwire/code_messages.go`.

### 13.6 Using another client

Evaluation E6 (`docs/debugger_notes/E6.md`) tried two clients that are not ours. The
requests that VS Code sends were replayed with the test client, and everything the debuggee
wrote was checked against the DAP JSON schema (`go test ./cmd/bag3l -run
TestDebuggeeAgainstTheDAPSchema`); VS Code itself was not run. Neovim 0.12.6 with `nvim-dap`
(commit `cfa2d58`) was run headless in ten scripted sessions
(`docs/debugger_notes/E6/run.sh`), with this setup:

```lua
local dap = require("dap")

-- nvim has no filetype for .b3 files, and nvim-dap offers the configurations of
-- the filetype of the buffer.
vim.filetype.add({ extension = { b3 = "bag3l" } })

dap.adapters.bag3l = { type = "server", host = "127.0.0.1", port = 4711 }
dap.configurations.bag3l = {{
  type = "bag3l", request = "attach", name = "Attach",
  token = function() return vim.fn.inputsecret("token: ") end,
  stopOnEntry = true, forwardOutput = true,
}}
```

Run `bag3l --debug-listen=4711 /absolute/path/prog.b3`, open the file in nvim, set
breakpoints and `:DapContinue`: it asks for the token that the debuggee printed. Without the
`vim.filetype.add` line `:DapContinue` in a `.b3` buffer says "No configuration found".

- Name the script by an absolute path. The paths of the frames and the sources are the ones
  the compiler recorded, which are relative when the program was started with a relative
  path. nvim-dap takes every path for an absolute one, and cannot show where the program
  stopped in a file with a relative path ("Invalid cursor line"); with
  `sourceReferences = true` in the configuration it shows the stop in a buffer of the
  debuggee's text instead. The same relative paths make a breakpoint in `p/main.b3` of a
  program that also has `main.b3` ambiguous (9.1).
- Through nvim-dap these work: attach and the token, source breakpoints, continue and the
  three steps, the stack, scopes and variables (with paging), evaluate in the debug console,
  on hover and as a watch, `setVariable`, the stop at an error and `exceptionInfo`, stops in a
  coroutine (a thread), `disconnect`, `terminate` and attaching again. Over a Unix socket
  (`type = "pipe"`, `--debug-listen=unix:PATH`) attach, a stop at an error and `terminate` were
  tried.
- `:DapPause` right after attaching to a program that is running offers no thread, because
  nvim-dap asks for the threads only after a `stopped` or a `thread` event:
  `require("dap").pause(1)` does it.

## 14. Debugger client: common behavior

Shared by the TUI and line mode (`internal/debugger/client`).

- **Session model.** Mirrors threads, the selected coroutine and frame,
  breakpoints, watch expressions and sources; refreshed on every `stopped`
  event; invalidated on resume.
- **Sources.** Always requested from the debuggee (`sourceReferences:
  true`) and cached by checksum, so local and remote sessions behave the
  same.
- **Current context.** Commands that need a frame use the selected frame of
  the selected coroutine; a stop selects the stopping coroutine and its top
  Bag3l frame (skipping native frames on top).
- **Mode.** `source` or `il`. It decides what the unqualified stepping keys
  do and which views are shown; explicit commands (`step` vs `stepi`) work
  in either mode.
- **Running state.** While the program runs, commands that need a stop
  fail with a clear message; breakpoint commands, `pause`, `kill`, `detach`
  and UI commands work.
- **Launch-mode extras.** Captured stdout/stderr with stream tags; sending
  lines to the debuggee's stdin; `restart` (kill, respawn with the same
  arguments, re-apply breakpoints and watch expressions); `signal` to
  deliver SIGINT/SIGTERM to the debuggee. Ctrl-C never reaches the debuggee
  implicitly: it means *pause* (or cancel the running evaluation).
- **Watchpoints.** A watchpoint (spec 9.5) is an entry of the breakpoint list,
  with an id of the same sequence and the commands of the others, and its hits
  are counted from `hitBreakpointIds`. It is tied to the run of the program that
  it was set in. The debuggee removes one whose frame exited, and says so with a
  `breakpoint` event: the entry leaves the list, and the client tells the user.
  A reconnection to the same debuggee sends the entries with the rest of the list,
  and a debuggee that still knows the locations keeps them. A restart is another
  run, which does not: it answers each entry unverified, and the entries stay in
  the list, not bound, until they are deleted. The client does not look for the
  locations again.
- **Persistence.** Command history in `$XDG_STATE_HOME/bag3l/debug_history`.
  Configuration in `$XDG_CONFIG_HOME/bag3l/debugger.yaml`: key bindings,
  colors, layout, default error filters, startup commands. Section 14.1 has
  the format of both.
- **After exit.** The client stays open showing the exit code and output;
  `restart` is available in launch mode. `break`, `delete`, `enable`, `disable` and
  `clear` go on working, also when the debuggee has gone: they change the client's
  list, which a restart sends to the new program.
- **Reconnection.** In attach mode, a connection that is lost (or that `detach`
  ended) leaves the client open with the last state it had. `reconnect`
  connects again with the address and the token of the first connection and
  attaches the session to the debuggee, which kept its state (spec 5): a program
  that was stopped is stopped again, and the breakpoints are sent to it, as a
  restart sends them to a new program.

### 14.1 The configuration file and the history file

Both are in the user's directories of the XDG specification, which a variable can move:

| File | Where | If the variable is not set, is empty or is not an absolute path |
| --- | --- | --- |
| Configuration | `$XDG_CONFIG_HOME/bag3l/debugger.yaml` | `~/.config/bag3l/debugger.yaml` |
| History | `$XDG_STATE_HOME/bag3l/debug_history` | `~/.local/state/bag3l/debug_history` |

Without a home directory there is neither file. `bag3l --debug` and `bag3l --debug-attach` read the
configuration, and no other command does.

**Reading the file.** The file is read first, before the program is launched or the connection is
made, before the token is asked for and before the terminal is touched. A file that does not exist is
not a mistake: it is the same as an empty one. One that cannot be read, is not YAML, or says something
that cannot work ends the command with status 2 and a message on the standard error for each mistake,
in the order of the file, of the form

```
FILE:LINE: KEYS: what is wrong
```

where `KEYS` is the path of keys that leads to the value: `keys[2].keys[0]` is the first key sequence
of the third entry of `keys`, `colors.match.fg` the color of the role `match`, `startup[0]` the first
startup command (lists count from 0). There is no `LINE` where the YAML parser gives none.

What can only be told with the key map of the TUI in hand (an action that does not exist, a key that is not
one, a key map that has a conflict: see `keys` below) is checked right after, and said in the same form. It is
checked in line mode as well, which has no keys of its own: the file is one for both front ends, and a mistake in
it must not wait for the TUI to be run. Each step lists all the mistakes that it finds, and not only the first; the
second runs once the file is right as far as the first can tell.

The file is a mapping of sections and of one setting, and every one of them is optional:

```yaml
keys: []             # the key bindings
colors: {}           # the colors of the roles of the theme
layout: default      # the layout that the TUI starts with
inline_values: false # whether the Source pane shows the values of variables at the end of its lines
error_filters: []    # the error filters that a session starts with
startup: []          # commands to run when the debugger starts
```

Everything in it is checked. A field that is not one described here (so a misspelled name is an error,
and not a setting that does nothing), one that is given twice, an alias (`*name`) and a value of
another kind than the one that is described are mistakes. A section with nothing in it (`keys:` with
its entries commented out) is not there. YAML reads some text as other than a string: write in quotes a
key sequence such as `":"`, `"?"`, `"#"`, `"] c"` and `"1"`, and a color that starts with `#`. The
message of a value of the wrong kind says so.

An example that uses all of it:

```yaml
keys:
  # The breakpoint also on x. The keys that an entry gives are all that the action has.
  - {group: global, action: breakpoint.toggle, keys: [f9, b, x]}
  # Delete in Watch and Breakpoints, and also with the Delete key.
  - group: pane
    panes: [watch, breakpoints]
    action: item.delete
    keys: [d, delete]
  # Take the keys of an action away.
  - {group: global, action: view.redraw, keys: []}
colors:
  accent: {fg: bright_cyan}
  match: {fg: "#ffcc00", bold: true, underline: false}
layout: data
inline_values: true
error_filters: [runtime, uncaught, throw]
startup:
  - break main
  - -focus variables
```

**`keys`.** The key map is the one of spec 16.3. The section is a list of entries, each of which says
the keys of one action, and replaces the bindings of the default map that have the same `group`,
`action` and `arg`: what the file does not say stays as it is, and several entries with the same group,
action and arg replace those bindings together, so that one action can have other keys in other panes.
An entry whose group, action and arg are not those of any binding of the default map is a mistake: the
actions are fixed, and an entry can only change their keys. So is one of the group `pane` that lists a pane
where the action is not in force by default (the list of actions below says where it is): the key would do
nothing, and the help would list it. The key map that results must work: a binding
that conflicts with another (a key sequence that is the start of a longer one, one that two actions have
in the same pane, one that starts with a digit from 1 to 9, which is a count) is refused, and the message
names the key sequences and the entries.

| Field | Meaning |
| --- | --- |
| `group` | Required: `global` (the debugger carries the action out, whichever pane has the focus), `navigation` (offered to the focused pane, whichever it is) or `pane` (offered to the panes that `panes` lists). |
| `panes` | For `pane` only, and then required: a list of the panes where the action is in force, which are those that the list of actions below gives for it, or some of them, out of `source`, `disassembly`, `variables`, `watch`, `ilstack`, `stack`, `coroutines`, `breakpoints`, `output`, `console`. |
| `action` | Required: the name of the action, one of those below. |
| `arg` | The argument of the action, where it has one: the direction of `focus.dir` and the number of `focus.number`. |
| `keys` | Required: the key sequences that trigger the action, as a list; `[]` leaves it with none. |
| `help` | The text of the help overlay for these keys. Without it, the text of the binding that the entry replaces. |
| `may_decline` | `true` if the pane may decline the action and the next binding of the same keys then runs; the one of the default map is kept if the field is not there. |

A key sequence is the names of keys separated by blanks: `j`, `ctrl+w h`, `] c`, `f10`, `shift+f11`. A
key is a character, or one of `enter`, `tab`, `backspace`, `esc`, `space`, `up`, `down`, `left`,
`right`, `insert`, `delete`, `pgup`, `pgdown`, `home`, `end`, `f1` to `f24`; `ctrl+`, `alt+`, `shift+`,
`meta+`, `hyper+` and `super+` come before the name. The capital letter that shift makes is written as
the capital (`G`, not `shift+g`), and a letter with another modifier in lower case (`ctrl+w`). The help
overlay shows the keys of the map that is in force, whatever the file says.

The actions, by group (the panes are those where a `pane` action is in force by default):

- `global`: `command.open`, `run.continue`, `run.step_over`, `run.step_into`, `run.step_out`,
  `run.pause`, `run.restart`, `breakpoint.toggle`, `breakpoint.enable`, `view.mode`, `frame.up`,
  `frame.down`, `coroutine.next`, `coroutine.prev`, `view.exec_point`, `focus.next`, `focus.prev`,
  `focus.dir` (`arg`: `left`, `down`, `up` or `right`), `focus.number` (`arg`: `1` to `9`), `view.zoom`,
  `help.toggle`, `view.redraw`, `app.quit`.
- `navigation`: `nav.down`, `nav.up`, `nav.left`, `nav.right`, `nav.half_down`, `nav.half_up`,
  `nav.page_down`, `nav.page_up`, `nav.top`, `nav.bottom`, `nav.center`, `search.start`, `search.next`,
  `search.prev`, `cancel`.
- `pane`: `source.open_file`, `source.goto_definition` and `source.inline_values` (source), `disasm.browse`
  (disassembly), `value.print` and `watch.add_cursor` (source, variables), `tree.toggle` and `value.edit`
  (variables, watch, ilstack), `value.data_breakpoint` and `value.copy` (variables), `watch.add` (watch),
  `item.delete` (watch, breakpoints), `item.select` (stack, coroutines), `item.goto` (breakpoints),
  `breakpoint.enable` (breakpoints), `output.stdin` (output).

The keys of the console line (Up, Down, `Ctrl-r`, Tab) and the keys that answer a question are not in
the map, and cannot be changed.

**`colors`.** A mapping from the name of a role of the theme to what the file changes of how the role
looks: `fg`, the color of the text, and the attributes `bold`, `faint`, `italic`, `reverse` and
`underline`, each `true` or `false`. A role that the file names changes only in the fields that it
gives; the others stay as they are by default, so that `{fg: magenta}` leaves the attributes alone. The
roles are `border`, `border_focus`, `title`, `title_focus`, `tab_active`, `tab_inactive` (the chrome),
`dim`, `bold`, `reverse`, `match`, `error`, `warning`, `success`, `accent`, `stderr` (the text of the
panes) and `keyword`, `string`, `number`, `comment` (the tokens of the source). A color is one of: the 16
ANSI colors by name (`black`, `red`, `green`, `yellow`, `blue`, `magenta`, `cyan`, `white`, and each of
them with `bright_` before it), which the terminal's own theme sets, as the default theme does; a number
from 0 to 255, which is an entry of the palette of 256 colors; `"#rrggbb"`; or `default`, the color that
the terminal uses for text. With `NO_COLOR` the colors are dropped and the attributes are kept (spec
16.4), those of the file too.

**`layout`.** The name of the layout that the TUI starts with: `default`, `il`, `wide` or `data`
(spec 16.1), in any case. Without it the layout is that of the mode of the session.

**`inline_values`.** `true` or `false`: whether the Source pane shows the inline values (spec 16.2) from the
start. Without it they are off, as with `false`; the key `v` shows and hides them whatever the file says. Line
mode has no Source pane, and takes no notice of it.

**`error_filters`.** The error filters that a session starts with, as a list of `runtime`, `uncaught`
and `throw` (spec 9.4): the ones that are listed are on and the others are off, so that `[]` turns all of
them off. Without the section the defaults are in force (`runtime` and `uncaught`). They are applied
before the program is started, in both front ends, and the `catch` command changes them afterwards.

**`startup`.** Commands of the command language (spec 15), as a list: one line each, which may have
several commands separated by `;`. They are parsed when the file is read, and a command that is not one
is a mistake. They run once, when the debugger starts, before the commands of `--init`, in the way that
those run (spec 17, 16.3): once the program is stopped at its entry and the stop is shown (nothing is
waited for if it is running), without a prompt, with what asks for confirmation taken as agreed, and
the first command that fails ends them, and `--init` with them (line mode ends with status 3 as it does
for `--init`; the TUI shows the error and goes on), unless it starts with `-`. A command that works in
one front end only (`layout`, `focus`) fails in the other, so it is written with the `-`. A run with
`--exec` or `--json` is a script's or a tool's, and does not run them: its results, the transcript or the
objects of spec 17.1, are what its own commands make. The `error_filters` are in force in it all the same.

**The history.** One file for line mode and for the console of the TUI, the lines that the user typed to
run commands, the oldest first, one to a line. Nothing else goes in it: not what the debuggee wrote, not
the answers to questions, not a line that a key asked the console to run (`p` for `print`), and not the
commands of `--init`, `--exec` or `startup`. A blank line, one that is the same as the one before, one
that is longer than 4,096 bytes, one that is not UTF-8 and one that has a control character are not
kept, and are left out when the file is read. The debugger reads it when it starts, for the editor of
line mode (only when it reads the commands from a terminal, and not with `--json`) and for the console
of the TUI, which start with its entries; each line typed is added to the file when it is typed, so that a
debugger that is killed has lost nothing, and the file is shared by the debuggers that run together.
It keeps 1,000 entries, the last ones, and the file has at most 2,000 lines: when it would have more, it is
written again with the entries that are kept, in a new file that takes the place of the old. It can hold
what was typed in a command, a password in an expression, so the file is made with mode `0600` and its
directory with `0700` (and a file that is written again has `0600`). A history that cannot be read or
written is never an error of the debugger: it is a warning on the standard error (before the terminal is
taken, or after it is given back, for what fails while the TUI is up), and the history of the run is kept
in memory.

## 15. Command language

One language for the TUI prompt, line mode, `--exec` and `--init` files.

- Commands may be abbreviated to any unambiguous prefix; the listed short
  forms always win.
- An empty line repeats the previous stepping or `list` command.
- `#` starts a comment in scripts. `;` separates commands in `--exec`.
- `help` lists commands; `help CMD` shows usage and examples.
- Tab completes command names, locations, file names, function names and
  expressions (via `completions`).

Details fixed by the implementation (`internal/debugger/cmdlang`, whose
package documentation is the full reference):

- Command words are lower case. Resolution order: exact name, listed short
  form, unambiguous prefix. Sub-keywords (`info` kinds, `catch` filters,
  `on`/`off`, mode names) may be abbreviated the same way.
- `;` and `#` are not special inside the string literals and brackets of
  an expression (`print`, `set`, `whatis`, `display`, `watch`). `stdin`
  takes the rest of the line verbatim, so it must be the last command of a
  `;` list.
- `nexts` and `steps` take an optional count like `next` and `step`.
  `finish` counts as a stepping command for the empty-line repeat;
  `continue` does not repeat.
- `catch` shows all filters; `catch FILTER` shows one; `catch FILTER
  on|off` changes one; `catch on|off` changes all.
- `delete`, `enable` and `disable` take blank-separated ids. `undisplay`
  without a number removes every watch expression.
- `print` flags come before the expression; `--` ends them. `set` splits
  at the first top-level `=`; compound assignment is not accepted.
- In a location, a trailing `:N` or `:N:C` makes it a file location; a
  name without a colon is a function, and `PKG.FUNC` splits at the last
  dot.
- `reconnect` is for a session that has no connection, one that was lost or that
  `detach` ended, and fails for any other state: a connection that is open holds
  the debuggee's one slot, and a program that has exited has no debuggee to
  connect to. A debuggee that has not noticed that its client is gone refuses the
  connection as busy, which the client tries again for a few seconds. The command
  answers once connected, without waiting for the program: what the debuggee is
  doing comes as the events of the session.
- The executor (`internal/debugger/cmds`, whose `doc.go` lists the choices made where this
  section is silent) has three that a user meets. `finish` steps out of the innermost frame
  of the selected coroutine, not of the selected frame: a step out has no frame to choose
  (8). `globals PKG` answers for the package of the selected frame only, which is the only
  one whose globals the debuggee can read (an expression names what the file of the frame
  imports); any other package fails as "not available yet", and `info packages` has the
  names of the globals of every package. A `break *FUNC+IP` whose function does not exist
  or whose ip is out of it is an error and makes no breakpoint, where a hex address that
  binds nothing, and a function name that is not found, are breakpoints that are listed
  unbound (9).
- A column in a location counts UTF-16 code units, as the debuggee reports them (bytes, for
  ASCII text).

### Locations

| Form | Meaning |
| --- | --- |
| `N` | Line `N` of the file being viewed |
| `+N`, `-N` | Relative to the current line |
| `FILE:N`, `FILE:N:C` | Line (and column) in a file; unique path suffix allowed |
| `FUNC`, `PKG.FUNC` | Function entry |
| `*ADDR` | IL address: hex address, or `FUNC+IP` |

### Execution

| Command | Short | Action |
| --- | --- | --- |
| `continue` | `c` | Resume |
| `next [N]` | `n` | Step over a line, `N` times |
| `step [N]` | `s` | Step into |
| `finish` | `fin` | Step out; prints `$ret` |
| `nexts`, `steps` | | Statement-granularity variants |
| `nexti [N]` | `ni` | Step one instruction over calls |
| `stepi [N]` | `si` | Step one instruction into calls |
| `pause` | | Stop the program |
| `restart` | `r` | Launch mode: restart the program |
| `reconnect` | | Attach mode: connect to the debuggee again |
| `signal SIG` | | Launch mode: send a signal |
| `kill` | | Terminate the debuggee |
| `detach` | | Disconnect, leave the debuggee running |
| `quit` | `q` | Launch: kill and exit. Attach: detach and exit (asks when stopped) |

### Breakpoints

| Command | Short | Action |
| --- | --- | --- |
| `break [LOC]` | `b` | Set a breakpoint (default: current line) |
| `watch LVALUE` | | Set a data breakpoint |
| `catch [runtime\|uncaught\|throw] [on\|off]` | | Show or change error filters |
| `breakpoints` | `bl` | List all breakpoints and watchpoints with hit counts |
| `delete [ID…]` | `d` | Delete (all if no id, with confirmation) |
| `enable ID…`, `disable ID…` | | Toggle |
| `clear LOC` | | Delete breakpoints at a location |

Details fixed by the implementation (`internal/debugger/cmds`):

- `watch` needs a stop. The debuggee finds the location in the selected frame
  (`dataBreakpointInfo`), and the command answers the new entry of the list, a
  breakpoint whose target is of the kind `data`. A location that cannot be
  watched fails the command and says why. Two `watch` commands for one location
  are two watchpoints, with two ids. `breakpoints` lists the watchpoints with
  the others; `delete`, `enable` and `disable` work on them by id, and `clear
  LOC` does not touch them, since they have no place in the code.
- A stop at watchpoints answers the command that waited for it with the ids
  of the watchpoints that changed and, for each, the location and the values
  before and after.

### Stack and coroutines

| Command | Short | Action |
| --- | --- | --- |
| `backtrace [N]` | `bt` | Call stack of the selected coroutine; `-a` for all coroutines |
| `frame [N]` | `f` | Show or select a frame |
| `up [N]`, `down [N]` | | Move between frames |
| `coroutines` | `cos` | List coroutines |
| `coroutine [ID]` | `co` | Show or select a coroutine |

### Data

| Command | Short | Action |
| --- | --- | --- |
| `print EXPR` | `p` | Evaluate and pretty-print; `-d N` limits depth, `-x` hex ints, `-r` raw string without quoting |
| `set LVALUE = EXPR` | | Assign |
| `whatis EXPR` | | Type of the value |
| `display EXPR`, `undisplay [N]` | | Add/remove a watch expression (shown at every stop) |
| `locals`, `args`, `captures` | | Scopes of the selected frame |
| `globals [PKG]` | | Package globals |
| `stack` | | IL operand stack of the selected frame |
| `regs` | | Frame registers |

Details fixed by the implementation (`internal/debugger/cmds`, whose
`doc.go` has the rest):

- `print` shows the value and, for a collection, its parts one level
  deep (`-d N` for more, `-d 0` for the summary alone), at most 100
  parts per value, with a line that says how many were left out. `-r`
  applies to a value that is a string: all of its text, unquoted.
- A call of a function that returns nothing is reported as "the
  expression has no value" (the call was made).
- `set` prints the new value; `whatis` the type name.
- `display` evaluates at once when stopped, and keeps an expression that
  fails (a name may resolve in a later frame). The displays are shown
  after every stop, numbered, each evaluated in the `watch` context in
  the selected frame; one that fails shows its error. `undisplay` with
  no number deletes all.
- Ctrl-C during an evaluation sends `pause`, which cancels it; the
  program stays stopped.

### Code

| Command | Short | Action |
| --- | --- | --- |
| `list [LOC]` | `l` | Show source around a location / continue listing |
| `disassemble [FUNC\|LOC]` | `dis` | Disassemble a function (default: current), marking the current ip and breakpoints |
| `info sources\|functions [RE]\|packages` | | Program structure |
| `status` | | Session state |

### Client

| Command | Action |
| --- | --- |
| `mode source\|il` | Switch mode |
| `source FILE` | Run commands from a file |
| `stdin TEXT` | Launch mode: send a line to the debuggee |
| `layout NAME`, `focus PANE` | TUI only |
| `help [CMD]` | Help |

## 16. TUI

### 16.1 Layout

Default layout, source mode:

```
┌ Source  examples/wc.b3 ──────────────────────────┬ Variables ────────────────────┐
│   10  func count(path) {                         │ ▾ Locals                      │
│ ● 11    var n = 0                                │     path  "notes.txt"         │
│ ▶ 12    for line in file.lines(path) {           │     n     0                   │
│   13      n += len(str.fields(line))             │ ▸ Captures                    │
│   14    }                                        │ ▸ Globals                     │
│   15    return n                                 ├ Watch ────────────────────────┤
│   16  }                                          │   len(totals)  3              │
│                                                  ├ Stack ────────────────────────┤
│                                                  │ ▶ count      wc.b3:12         │
│                                                  │   <lambda>   wc.b3:21         │
│                                                  │   map        <native>         │
│                                                  │   main       wc.b3:21         │
├ Console ─────────────────────────────────────────┴───────────────────────────────┤
│ Breakpoint 1, count (path="notes.txt") at wc.b3:11                               │
│ (b3db) next                                                                      │
│ (b3db) █                                                                         │
├──────────────────────────────────────────────────────────────────────────────────┤
│ STOPPED step │ main │ wc.b3:12 │ source │ 127.0.0.1:4711            F1 help      │
└──────────────────────────────────────────────────────────────────────────────────┘
```

IL mode splits the code area and swaps Watch for the operand stack:

```
┌ Source  examples/wc.b3 ──────────────────────────┬ Variables ────────────────────┐
│ ▶ 13      n += len(str.fields(line))             │ …                             │
├ Disassembly  count ──────────────────────────────┼ IL Stack ─────────────────────┤
│   wc.b3:13                                       │  5 tmp    "a b c"             │
│   0014  LoadLocal     0        ; n               │  4 tmp    <native str.fields> │
│   0015  LoadLiteral   3, 2     ; len             │  3 tmp    <native len>        │
│   0016  LoadLiteral   7, 4     ; str.fields      │  2 tmp    0                   │
│ ▶ 0017  LoadLocal     2        ; line            │  1 local  n     0             │
│   0018  Call          1, 1                       │  0 arg    path  "notes.txt"   │
│   0019  Call          1, 1                       ├ Stack ────────────────────────┤
│   001a  EvalBinOp     Add                        │ …                             │
```

Panes: **Source**, **Disassembly**, **Variables** (tree: Locals, Captures,
Globals, Registers), **Watch**, **IL Stack**, **Stack**, **Coroutines**,
**Breakpoints**, **Output** (debuggee stdout/stderr), **Console** (command
prompt and results). Stack/Coroutines/Breakpoints share a tabbed area;
Console/Output share another. Predefined layouts: `default`, `il`, `wide`
(code only + console), `data` (large variables pane). Every pane title
shows the pane's number (`1 Source`, `4 Stack  5 Coroutines
6 Breakpoints`); panes are numbered in reading order of the layout,
including tabs that are not on top, and keep their numbers while zoomed.

The layout adapts to the terminal size. Below 90 columns the panes stack
vertically. Narrower than 80 columns or shorter than 20 rows, only code
and console are shown. Smaller than 30×8 the screen shows `too small: need
30x8`.

### 16.2 Panes

**Source**

- Syntax highlighting using the Bag3l lexer; line numbers.
- Gutter: `●` breakpoint, `○` disabled, `◌` unverified, `▶` execution
  point, `▷` the selected (non-top) frame's line. Inline breakpoints are
  marked inside the line at their column.
- Follows the selected frame; scrolling away does not change the frame.
- Optional inline values, off by default (the setting `inline_values` of the
  configuration file, 14.1, or the key `v`, turns them on): after a stop, the
  lines of the current function show the current values of the variables they
  assign, dimmed at the end of the line (what they are and how they are found
  is in 16.3, "Details fixed by the implementation").
- Shows a banner when a native frame is selected ("no source: native
  function `map`").

**Disassembly**

- Function listing with source lines interleaved at statement starts,
  symbolized operands, jump targets, breakpoint and current-ip markers.
- Follows the selected frame's function; can browse any function.

**Variables / Watch / IL Stack**

- Expandable tree, lazy children, paging for large collections ("… 4,900
  more").
- Values that changed since the previous stop are highlighted.
- Edit in place: a prompt pre-filled with the current value; the entry is a
  Bag3l expression.
- Watch entries can be added, edited, removed; errors are shown inline.

**Stack / Coroutines / Breakpoints**

- Selecting a frame or coroutine updates every other pane.
- Coroutines show state and top location; blocked ones show the native
  function.
- Breakpoints show id, kind, location, enabled state, hit count; toggling
  and deleting in place.

**Output / Console**

- Output: scrollback (default 10,000 lines), stderr tinted and marked with `!` in the
  gutter, searchable, follows the tail unless scrolled. A launched program's stdout and
  stderr are read from two pipes, so between two stops the pane can show them in another
  order than the program wrote them (17).
- Console: command prompt with history (`↑`/`↓`, `Ctrl-r` search), kept
  between runs (14.1), Tab completion, results and stop notices.

**Status bar**: run state and stop reason (`STOPPED breakpoint 2`,
`STOPPED runtime error: divide by zero`, `STOPPED watch 3: n 0 → 4`,
`RUNNING`, `EXITED 1`), selected coroutine, location, mode, connection.

### 16.3 Input model

Two input states, as in vim:

- **Normal**: keys act on the focused pane and trigger global actions.
- **Command**: the console prompt has focus; entered with `:` and left with
  `Esc`. `Enter` on an empty prompt repeats the last stepping command.
  `Enter` runs the line and stays in Command. The terminal cursor sits on
  the prompt in Command and is hidden in Normal. Function keys keep their
  global meaning in Command. `/` (search), `e` (edit value), `a` (add
  watch) and `i` (stdin line) open a one-shot prompt on the console line
  that returns to Normal on `Enter` or `Esc`.

Global keys (Normal state):

| Key | Action |
| --- | --- |
| `:` | Command prompt |
| `F5`, `c` | Continue |
| `F10`, `n` | Step over (line in source mode, instruction in IL mode) |
| `F11`, `s` | Step into (same rule) |
| `Shift-F11`, `o` | Step out |
| `Ctrl-c` | Pause / cancel evaluation |
| `R` | Restart the program after it ended (launch mode); reconnect after the connection ended (attach mode) |
| `F9`, `b` | Toggle breakpoint at the cursor (source line, column-aware with a count prefix; IL address in Disassembly) |
| `B` | Enable/disable breakpoint at the cursor |
| `m`, `F4` | Toggle source / IL mode |
| `K`, `J` | Frame up / down |
| `]c`, `[c` | Next / previous coroutine |
| `.` | Jump to the execution point |
| `Tab`, `Shift-Tab` | Next / previous pane |
| `Ctrl-w h/j/k/l` | Focus pane in a direction |
| `Ctrl-w 1`…`9` | Focus pane by number (the number is in the pane's title) |
| `Ctrl-w z` | Zoom the focused pane (toggle) |
| `F1`, `?` | Help overlay listing the active bindings |
| `Ctrl-l` | Redraw |
| `q` | Quit (with confirmation) |

Navigation in any pane:

| Key | Action |
| --- | --- |
| `j`/`k`, `↓`/`↑` | Line down / up |
| `h`/`l`, `←`/`→` | Scroll horizontally; collapse / expand in trees |
| `Ctrl-d`/`Ctrl-u` | Half page |
| `Ctrl-f`/`Ctrl-b`, `PgDn`/`PgUp` | Page |
| `gg`, `G`, `NG` | Top, bottom, line `N` |
| `zz` | Center the cursor line |
| `/`, `n`, `N` | Search forward; next / previous match |

Details fixed by the implementation (`internal/debugger/tui`, `cmd/bag3l`):

- `Ctrl-c` is the key that pauses, since the terminal is raw and sends no signal. A
  SIGINT that comes from outside does what the key does, and the debugger is not ended
  by one or by two: `q` quits. SIGTERM and SIGHUP end the debugger, which gives the
  terminal back, ends the debuggee (launch mode) and removes its directory, and exits
  with 128 plus the number of the signal.
- `q` asks one question, by what quitting does: `Quit the debugger and end the program?`
  in launch mode, `Quit the debugger? The program keeps running.` in attach mode, and for
  an attached program that is stopped `The program is stopped, and quitting lets it run.
  Quit anyway?`, which is the question that the `quit` command asks (that command, when
  typed, asks nothing in launch mode). The answer yes runs `quit` as agreed to.
- `R` is hinted at the right of the status bar (`R restart`, `R reconnect`) when it can be
  used: the program of a launched debuggee has exited or its debuggee is gone, or the
  connection of an attach was lost. It runs `restart` or `reconnect` as if it was typed,
  which the console shows. While the program is alive the key does not restart it, and
  says so: the command `restart` does, so that a key that was pressed by mistake does not
  end the program.
- A failing command of `--init` is shown in the console, ends the script as in line mode, and
  the TUI goes on: the exit status is not 3. The status is that of line mode otherwise:
  the exit code of the program if it ended, 0 if the debugger ended a live program or
  detached.
- What a launched program writes is shown in the Output pane, and not on the terminal; what it
  writes while there is no screen (the errors of a program that does not compile, what it
  writes as it ends after the debugger quit) is written to the terminal.
- `gf` is a picker over the files that the program was compiled from (the session's list of sources). The
  user types in the one-shot prompt of the console line, `open file: `, and while it is open the Source pane
  draws, in place of the file, a line that counts the files that match and under it their paths, the best
  first, with the characters that matched painted and the first one marked `›` and in reverse video: Enter
  opens it. The match is fuzzy: the characters typed have to be in the path in that order, though not next
  to each other; a character scores more if it follows the one before it, if it starts a part of the path
  (after `/`, `.`, `_`, `-`, or at its start) or if it is in the name of the file and not in its
  directories, and less for each character that is skipped. Of equal scores the shorter path comes first,
  then the one that the session lists first, which is also the order with nothing typed. Typed blanks are
  left out, and a capital makes the match case sensitive, as it does for a search. Enter opens the first
  file at its first line (a file that is shown already keeps its cursor); text that no file matches is said
  on the status bar and the prompt stays, with the text; with nothing typed Enter closes the picker, and so
  does Esc, which leaves the pane as it was. A click anywhere but on the console ends the prompt too, as it
  does for every prompt, and is not a click on the lines that the list covers. The prompt has no key to move
  through the list, so a file that is not the first is reached by typing more of its path. Paths are made safe
  to show (16.4). A program with no source files says so.
- `gd` takes the identifier that `p` and `w` take (the first of the line, or the one at the column that a
  count says, with the names before it that are joined to it by dots) and looks it up among the functions
  that the debuggee lists (`bag3l/functions`, answered in any state of the program that has a connection).
  A name without a dot is a function of the package of the file that is shown, or else of the main package;
  `pkg.f` is the function `f` of the package that `pkg` names, or whose name ends in `/pkg` (9.2). A function
  counts if it has a name that is written: declared at the top level of its package, or inside another
  function (the named functions of a script are closures of its main); function literals, thunks, generator
  bodies and the functions that the compiler makes do not. With one, the pane shows the line where it is
  declared, in its file, as a go-to does (`.` goes back to the frame). With none (a variable, a name that
  nothing declares, a native function, which has no source) or several (two helpers that different functions
  declare), or if the request fails, the status bar says so (`no definition of map in the program`, `helper
  is ambiguous: a.b3:20, a.b3:30`, three places at most) and the pane stays as it was. A package that an
  import gave another name (`import g "greet"`, `g.hello`) is not found by that name.
- The inline values (16.2) are off until the setting `inline_values` of the configuration file (14.1), which sets
  the field `InlineValues` of the TUI's `Config`, is true, or the key `v` turns them on; `v` turns them off
  again. At a stop, and when another frame or coroutine is selected, the
  Source pane reads the Locals and Captures scopes of the selected frame in one request (`scopes`, and
  `variables` of each of the two that has variables, as the Variables pane asks for them; that pane keeps its
  tree to itself, so they are asked for again). The request is dropped if the program runs or another frame is
  selected before it is answered, and while the program runs no line has a value. A line shows, after two
  spaces and a `»`, `name = value` for each variable that it assigns and that the frame has a value for, in
  the order that they are written: so a `var` that has not run yet shows nothing, and a global, which is in
  neither scope, is not shown. A statement that starts in the line assigns the names that it declares with
  `var`, gives a value to with `=`, `+=`, `-=`, `*=`, `/=`, `%=`, `++` or `--`, takes as the variables of a
  `for`, or names after `catch`; `a.b = 1` and `a[0] = 1` assign none. Only the lines of the function that the
  selected frame is in show values, since another function may use the same names for other variables. They
  are found from the tokens of the file: the lines of the body of the function, between its braces, less the
  lines of the functions that are declared inside it (the first line of such a function stays, since it may
  be a statement of the outer one); at the top level of a script, the lines that no function has. A value is
  the summary that the debuggee gives (10.2), made safe to show (16.4) and cut at 200 cells. The text of a
  line is dimmed, and cut at the right edge of the pane, with `…`, if what the line leaves of the width is 20
  cells or more, and else at the width of the pane, which scrolling to the right shows. They are shown in the
  file of the frame only.

Rules that resolve overlaps between the tables (found by spike S6,
`docs/debugger_notes/S6.md` section 7.4):

- A leading digit is a count prefix (`12G`, `5j`), which is why focus by
  number and zoom live under `Ctrl-w`: a bare digit or a bare `z` would
  collide with counts and with `zz`. There is no chord timeout.
- `?` is the help overlay only. A backward search is `N` after `/pattern`.
- While the focused pane has an active search, `n` and `N` move between
  matches; otherwise `n` steps over and `N` is unbound. `Esc` clears the
  search, `F10` always steps over, and the status bar shows the active
  search (`/pattern [2/10]`).
- The function keys are aliases: every action has a letter key, which is
  the primary binding, and the help overlay lists both. Terminals and
  multiplexers claim some keys (`F11` toggles fullscreen in many, `Ctrl-b`
  is tmux's default prefix), so `PgUp` is the portable page-up. Under tmux
  with the default prefix `Ctrl-b` has to be typed twice (E5 saw both).
- Alt combinations are not bound by default. A terminal sends `Alt-n` as `Esc` and `n`,
  and the input reader waits about 50 ms after an `Esc` for the rest of an escape
  sequence, so a key that follows `Esc` that closely is read as an Alt chord and
  ignored. Only input typed by a program is that fast (E5, O1).
- The keys that arrive together with the key that opens a one-shot
  prompt (`/`, `a`, `e`, `i`) belong to the prompt: typing ahead is safe.
- On a status bar too narrow for both, the active search takes the place
  of the `R restart` / `R reconnect` hint; a message takes the place of
  the search.

Pane-specific:

| Pane | Key | Action |
| --- | --- | --- |
| Source | `gf` | Open a file from the program (fuzzy picker) |
| Source | `gd` | Go to the definition of the function under the cursor |
| Source | `v` | Show / hide the inline values (16.2): the current values of the variables that a line assigns, at its end |
| Disassembly | `gd` | Show another function (prompt for its name) |
| Source, Variables | `p` | Print the identifier / variable under the cursor in the console |
| Source, Variables | `w` | Add it to Watch |
| Variables, Watch, IL Stack | `Enter`, `Space` | Expand / collapse |
| Variables, Watch, IL Stack | `e` | Edit value |
| Variables | `W` | Set a data breakpoint on the entry |
| Variables | `y` | Copy value (OSC 52); the status bar says `copied N bytes`, since delivery cannot be confirmed. Under tmux nothing is copied unless `set -g set-clipboard on` is set; `p` prints the value instead |
| Watch | `a`, `d` | Add, delete |
| Stack, Coroutines | `Enter` | Select |
| Breakpoints | `Enter`, `Space`, `d` | Go to, toggle, delete |
| Output | `i` | Type a line to the debuggee's stdin (launch mode) |

Mouse (optional, on by default): click to focus and place the cursor, wheel
to scroll, click in the gutter to toggle a breakpoint, click a tree arrow
to expand. A click on a pane title or a tab label focuses that pane or
brings the tab to the front. The wheel scrolls the pane under the pointer
without moving focus. Mouse events are ignored while an overlay is open.

All bindings are remappable in `debugger.yaml` (14.1); the help overlay is
generated from the active map.

### 16.4 Behavior requirements

- The UI never blocks on the network: requests are asynchronous, the panes
  show a pending state, and stale responses (from before a resume) are
  discarded.
- A stop repaints within 50 ms of the client receiving the `stopped` event
  on a local session, with at least the location; scopes and stacks fill
  in as they arrive. E5 measured a median of 15 ms and a worst case of 35 ms
  after a stop on a 5,000-line file.
- While the program runs the Output pane keeps updating and navigation
  keeps working.
- Connection loss is shown in the status bar; the client offers reconnect
  (attach mode: the `reconnect` command and its key, hinted at the right of the
  status bar) and keeps the last known state readable.
- Colors come from the 16-color palette by default so terminal themes
  apply; `NO_COLOR` is honored. With `NO_COLOR` the colors are dropped and
  the text attributes (bold, dim, italic, reverse, underline) are kept, those
  that the configuration file sets (14.1) too; no state is conveyed by color
  alone.
- All text that comes from the debuggee or its files (output, variable
  names and values, error messages, frame names, source text) is sanitized
  before display: escape sequences and other control characters are
  removed, tabs become spaces, invalid UTF-8 becomes U+FFFD; the
  bidirectional controls (U+202A-202E, U+2066-2069) and the line and
  paragraph separators (U+2028, U+2029) are removed too, since they can
  reorder or split a row. A debuggee
  must not be able to change the title, move the cursor, switch terminal
  modes, color the interface or crash it.

## 17. Line mode

`--no-tui`, or automatically when stdin or stdout is not a terminal, and with `--exec` or `--json`.

- A `(b3db) ` prompt reading commands from stdin; the same language as the
  TUI prompt.
- Stops print a one-line reason followed by the source line (or the
  instruction in IL mode), then `display` expressions.
- Debuggee output (launch mode) is interleaved, prefixed `out|` / `err|`
  when stdout is not a terminal.
- `--exec` / `--init` commands run first (after the `startup` commands of the
  configuration, 14.1, which a run with `--exec` or `--json` does not have);
  if stdin is not a terminal and the commands are exhausted, the client exits
  with the debuggee's exit code (launch) or detaches (attach).
- A failing command in `--exec`/`--init` aborts with exit status 3 unless
  prefixed with `-`.
- `--json`: every command result and every event is one JSON object per
  line on stdout (`{"type":"stopped","reason":"breakpoint","file":…}`,
  `{"type":"result","command":"print","value":…}`); human-readable text is
  suppressed. This is the interface for CI and for tools driving the
  debugger. Section 17.1 defines the objects.

Example:

```
$ bag3l --debug --no-tui -x 'break count; continue; print path; bt' wc.b3 notes.txt
Breakpoint 1 at wc.b3:11 (count)
Breakpoint 1, count (path="notes.txt") at wc.b3:11
11	  var n = 0
"notes.txt"
#0  count      wc.b3:11
#1  main       wc.b3:21
```

The example is abbreviated: the stop at the entry of the program comes first
(the commands run after it is shown), and the stack ends with a frame for the
program, `#2  <program>`. `tests/debugger/testdata/wc` is the example as the
command writes it.

Details fixed by the implementation (`cmd/bag3l`, `internal/debugger/linemode`):

- When input and output are both terminals (and not with `--json`) the
  commands are read with a line editor: Tab completion, history (1,000
  lines, kept between runs in the history file, 14.1), the usual editing keys. The terminal is in raw mode only
  while the prompt is up, so Ctrl-C during a command is still SIGINT; at
  the prompt it prints `^C` and pauses a running program. Output that
  arrives while a line is being typed is written above it.
- Ctrl-C ends the wait of a command that runs the program (`continue`, a step) by pausing
  the program, unless it stopped by then. The first one waits until the program has left the
  stop that the command began at, so that the resume it asks for is not dropped (E3, F8); a
  second one ends the command at once, and leaves the program as it is.
- Tab completes command names and fixed keywords, expressions (through
  `completions`, only at a stop), locations (the program's files as
  `FILE:` and its named functions), and for `source` the debugger's own
  files. One candidate is inserted, several are completed to their
  common prefix, and a second Tab lists them (at most 100). A lookup has
  1 s; on any failure nothing is offered.
- A signal that ends the debugger, or a panic in the front end, restores
  the terminal first. SIGKILL cannot.

- The file of `--init` is read before the debuggee is started or the
  connection is made, and one that cannot be read ends the command with
  status 2. Its commands run first (but for the `startup` commands of the
  configuration, which come before), wherever the flag is written, and then
  those of each `--exec`, in the order those flags were given. They run as the
  commands of `source` do: without a
  prompt, and with what asks for confirmation taken as agreed. `-x` takes
  the next argument as its value unless it starts with `-`: a command with
  the ignore-failure prefix is written `--exec=-CMD`.
- A stop at watchpoints is shown as `Watchpoint 3, main () at wc.b3:15` (`Watchpoints 3
  and 4` for several), the line of source, and a line for each change, `Watchpoint 3: n
  changed from 0 to 4`. The removal of a watchpoint by the debuggee is shown when it
  happens, `Watchpoint 3 (n) was removed: the frame of the variable has exited`. The
  program runs several times slower while a watchpoint is enabled (spec 9.5), which is
  said once, when the first one becomes active (`watch`, or `enable`), and again for the
  first one after there were none, but not at the stops.
- A command that fails is shown (`Error: script.cmds:7: ...`; `--exec:2` is
  the second `--exec`) and ends the scripts, unless it starts with `-`. The
  command then ends the program (launch) or detaches (attach), as it does
  at the end of the input, and exits with status 3, which is not the program's
  exit code. A signal that ends the command is not a failure of the command
  that it cuts short.
- After the scripts, line mode reads the commands from standard input as it
  does without them: at a terminal, with the prompt; otherwise to the end of
  the input, which is where it exits (or detaches). An input that is not a
  terminal and never ends (a pipe that nobody closes) keeps the debugger
  waiting after the scripts: `</dev/null` is an input that has no commands.
  When it ends, the status of `bag3l --debug` is the exit code of the program
  if the program had exited, and 0 if the program was alive and the debugger
  ended it.
- In launch mode `quit` and `kill` end the program without the debuggee
  reporting the error that ends it (`terminated by the debugger`) or its
  stack. `quit` shows nothing of the end of the program but what the program
  writes as it ends (its deferred calls), which it is given a moment to do;
  `kill` shows the exit. A signal that the debuggee turns into the same
  termination (`signal SIGTERM`) is not reported either.
- In launch mode the output of the program is read from pipes, apart from the
  events of the session. A stop, an exit and the start or end of a coroutine
  are shown after the output that the program wrote before them (the
  debugger reads what the pipes have first), which is what makes a transcript
  the same every time. The output of the standard output and that of the
  standard error are read apart, so that what the program writes on both
  between two stops can be shown in either order, and what it writes after an
  event that does not stop it, a coroutine that starts, can be shown before
  the event.

### 17.1 JSON output

`--json` makes line mode write one JSON object per line on standard output,
and nothing else: no prompt, no question to answer (a command that asks for
consent is taken as agreed, and a `notice` says so) and no text. What ends the
command before the session starts (a flag, a connection, a program that does
not compile) is written on standard error, as it is without `--json`. The lines are
in the order that the text would be: each object is what line mode shows at that
point, so that a reader sees what a person would see, and a command's object
(a `result`, a `stopped`, an `exited` or an `error`) comes after the events
that happened while it ran.

Every object has a string `type`. **A reader ignores the members it does not
know, and the types it does not know: members may be added to any object, and
types may be added.** A member that is empty, zero or false is left out where
the tables say "if". The members of `result` and `stopped` are the exported
fields of the types of `internal/debugger/cmds/result.go`, with the names of
their `json` tags.

Strings carry the text of the debuggee as it is: a tab stays a tab, a byte
that is not UTF-8 becomes U+FFFD, and the control characters, DEL and the C1
controls are written as `\u` escapes, so that showing the stream on a terminal
cannot be used to drive it, whatever the debuggee wrote (16.4). The output of
the program is cut in lines: an `output` object is one line, with its
newline, and what is left of a line when something else is written, or at the
end, is an object of its own without one.

| `type` | Written when | Members |
| --- | --- | --- |
| `result` | A command answered, other than by a stop or the exit | `command`, `kind`, and the members of the kind |
| `stopped` | The program stopped | `command` if a command waited for the stop, `reason`, `description` and `text` if any, `coroutine`, `breakpoints` if any, `error` at an error stop (`filter`, `message`, `catchable`, `willBeCaught`), `changes` at a stop at watchpoints (`breakpoint`, `expr`, `old` and `new`: `value` and `type`, or `absent` for a location that has no value), `frame` if known, `ret` if `finish` has it, `displays` if the session has display expressions (as in the result of `display`, below), then `function`, `file` and `line` of the frame, and the members of a frame below |
| `exited` | The program ended | `command` if a command waited for it, `exitCode` |
| `error` | A command failed | `command` if it is known, `where` in a script (`FILE:LINE`), `message` |
| `output` | The debuggee wrote | `stream` (`stdout`, `stderr`, or `console` for a notice of the debuggee), `text` |
| `coroutine` | A coroutine of the program started or ended | `event` (`started` or `exited`), `id` |
| `watchpoint` | The debuggee removed a watchpoint by itself | `event` (`removed`), `breakpoint` (as in the result of `watch`), `reason` |
| `disconnected` | The connection to the debuggee was lost | `message` |
| `notice` | The debugger says something | `text` |

`command` is the canonical name of the command as spec 15 gives it (`backtrace`
for `bt`). A `stopped` object that no command waited for (the stop at the
entry, a breakpoint hit while the prompt waited) has no `command`. Stops
and exits are never `result` objects.

A `frame` has `index` (0 is the innermost frame), `id` (the number that the
debuggee gave it, valid until the program runs again), `function`, `native` and
`selected` if true, `file`, `line`, `column` (in UTF-16 units) and `address`
(`0x` and 16 hex digits, of the instruction) if known. A `stopped` object,
and a `result` of kind `frame` or `coroutine`, are about a frame, and also have
`args` (the arguments of the function of the frame, as `name`, `value` and
`type` if known; `[]` if none) and either `source` (the text of the line, in
source mode) or `instruction` (`ip` and `text`, in IL mode), where the debugger
knows them.

The kinds of `result` (`Kind()` of the Go type; the type has the members):

| `kind` | `command` | Members |
| --- | --- | --- |
| `breakpoint` | `break` | `breakpoint`: `id`, `target` (`kind`, then `file`, `line`, `column`, `function`, `address` or `expr`), `enabled`, `verified`, `message` if any, `bound` (`file`, `line`, `column`, `address`), `inFunction` if known, `description` of a watchpoint, `hits` |
| `watchpoint` | `watch` | `breakpoint`: as above, with the target of kind `data` and its `expr`; `bound` is empty |
| `breakpoints` | `breakpoints` | `breakpoints`: a list of the above |
| `deleted` | `delete`, `clear` | `ids` |
| `toggled` | `enable`, `disable` | `enabled`, `ids` |
| `backtrace` | `backtrace` | `all`, `stacks`: `coroutine`, `name`, `frames`, `total` |
| `frame` | `frame`, `up`, `down` | `frame`, `total` (of the stack), the members of a frame |
| `coroutines` | `coroutines` | `coroutines`: `id`, `name`, `state`, `blockedIn` and `entry` if any, `function`, the position of the coroutine, `selected` if true |
| `coroutine` | `coroutine` | `coroutine`, `frame` if known, the members of a frame |
| `variables` | `locals`, `args`, `captures`, `globals`, `stack`, `regs` | `scope`, `frame`, `variables`: `name`, `value`, `type` if any, `hasChildren` if true; `total` |
| `listing` | `list` | `file`, `lines`: `number`, `text`, `current` if true, `breakpoints` if any; `total` |
| `disassembly` | `disassemble` | `function`, the position of the function, `instructions`: `address`, `text`, `file`, `line`, `column`, `current`, `breakpoints`; `total` |
| `sources` | `info` | `sources`: `path`, `checksum` |
| `functions` | `info` | `functions`: `name`, `kind`, the position, `instructions` |
| `packages` | `info` | `packages`: `name`, `builtin` if true, `imports`, `globals` |
| `status` | `status` | `state`, `stop`, `exited`, `error`, `selected`, `mode`, `debuggee`, `debuggeeError` |
| `mode` | `mode` | `mode` |
| `help` | `help` | `topic` if the help is of a command, `text` |
| `filters` | `catch` | `filters`: `name`, `on` (the filters the command was about, as they are after it) |
| `value` | `print` | `expr`, `value`: `value` (the summary), `type` if known, `raw` and `note` for a string asked for with `-r`, `total` (how many parts the value has) and `children` (the parts that `print` read, each with `name` and the same members) |
| `assigned` | `set` | `value`: `name`, `value`, `type` if known (what the location holds afterwards) |
| `type` | `whatis` | `expr`, `typeName` |
| `display` | `display` | `display`: `id`, `expr`, and `value` and `type`, or `error`; none of the three for an expression that was added while the program was not stopped |
| `undisplayed` | `undisplay` | `ids` |
| `detached` | `detach` | none |
| `reconnected` | `reconnect` | none |
| `signaled` | `signal` | `signal` |
| `stdin` | `stdin` | `bytes` |
| `quit` | `quit` | `detached` or `killed` if the debuggee was left running, or ended |
| `source` | `source` | `file`, written when the commands of the file have run |

One example of each type (the long ones cut with `…`):

```
{"type":"stopped","command":"continue","reason":"function breakpoint","coroutine":1,"breakpoints":[1],"frame":{"index":0,"id":8,"function":"count","selected":true,"file":"wc.b3","line":11,"column":3,"address":"0x0016000001000001"},"function":"count","file":"wc.b3","line":11,"args":[{"name":"path","value":"\"notes.txt\"","type":"str"}],"source":"  var n = 0"}
{"type":"result","command":"break","kind":"breakpoint","breakpoint":{"id":1,"target":{"kind":"function","function":"count"},"enabled":true,"verified":true,"bound":{"file":"wc.b3","line":11,"column":3,"address":"0x0016000001000001"},"inFunction":"count","hits":0}}
{"type":"result","command":"args","kind":"variables","scope":"Arguments","frame":{…},"variables":[{"name":"path","value":"\"notes.txt\"","type":"str"}],"total":1}
{"type":"result","command":"print","kind":"value","expr":"path","value":{"value":"\"notes.txt\"","type":"str"}}
{"type":"result","command":"display","kind":"display","display":{"id":1,"expr":"path","value":"\"notes.txt\"","type":"str"}}
{"type":"stopped","command":"next","reason":"step","coroutine":1,"frame":{…},"function":"count","file":"wc.b3","line":12,"args":[…],"source":"  for line in file.open(path) | str.lines() {","displays":[{"id":1,"expr":"path","value":"\"notes.txt\"","type":"str"}]}
{"type":"stopped","command":"finish","reason":"step","coroutine":1,"frame":{…},"ret":[{"name":"$ret[0]","value":"3","type":"Int"}],"function":"main","file":"wc.b3","line":21,"args":[],"source":"  var total = count(notes)"}
{"type":"output","stream":"stdout","text":"3\n"}
{"type":"coroutine","event":"exited","id":1}
{"type":"watchpoint","event":"removed","breakpoint":{"id":2,"target":{"kind":"data","expr":"n"},"enabled":true,"verified":true,"bound":{},"description":"n (local of count)","hits":1},"reason":"the frame of the variable has exited"}
{"type":"exited","command":"continue","exitCode":0}
{"type":"error","where":"--exec:1","message":"unknown command \"frob\" (try \"help\")"}
{"type":"error","command":"frame","message":"frame: no such frame: 9 (2 of the 2 frames are loaded)"}
{"type":"notice","text":"Interrupted"}
{"type":"disconnected","message":"client: the connection to the debuggee was lost: EOF"}
```

The order of an `output` object against the objects of the events is not
the order in which the debuggee did things in every case (see above): a
`stopped` or `exited` object comes after all the output written before it, but
an `output` and a `coroutine` object that follow each other can be swapped.

## 18. Performance requirements

- **Flag absent.** The interpreter loop executes no more per-instruction
  work than before the debugger, and in fact less: the atomic load of the
  interrupt word, now inlined (it was a function call per instruction).
  `callExtFn` adds one test of a boolean field. No goroutines, sockets or
  per-instruction work. The remaining cost of the debugger's existence is
  linked code (the VM and compiler changes alone grew the stripped CLI by
  about 146 KiB; the debugger and DAP packages add to it when linked) and
  the DAP package's initialization (measured in S5: about 23 KiB in 124
  allocations, 40 microseconds per process start).
- **Flag present, running freely** (attached or not, breakpoints set but
  not hit): same as flag absent, plus the cost of executing `OpBreak` only
  at breakpoint sites.
  E4 measured it for an attached debugger: within 0.2% where the collector
  does not run, and 1.32x for an allocating program with the default
  collector on one CPU (1.03x on all CPUs), because the debuggee's live
  heap is larger. E7 measured 0.99x to 1.04x, on one CPU as well: by then
  the run without a debugger had itself become slower there (below).
- **Stepping / watchpoints active**: one hook call per instruction;
  accepted. E4 measured about 100 cycles per VM instruction with one
  watchpoint (the factors are in section 9.5).
- **Debug info**: emitted unconditionally; compile time and memory growth
  must be measured and reported. Measured in E1
  (`docs/debugger_notes/E1.md`) on a generated 5,000-line program: compile
  time +4% to +8%, memory retained after compiling +122% (about 167 bytes
  per source line; the position table is just over half of it), peak RSS
  of a one-shot compile +11%.

Evaluation E1 measured the flag-absent case against the baseline: the
interpreter is 13% faster on the call-heavy script and 5% to 7% faster on
the loop-heavy one. Two things it found apply to every later performance
judgement. The same machine code at a different address moves run time by
up to about 3% on this interpreter, so comparisons are made over several
code layouts and on retired instructions, not on one build's wall time.
And the module's `go` directive is itself a variable: moving it to 1.26
changed the runtime's default settings and costs about 50 microseconds per
process start, independently of the debugger.

Evaluation E7 (`docs/debugger_notes/E7.md`) measured the finished debugger
against the baseline, and **the flag-absent bar is not met in one case**. An
allocating program that has one CPU (`taskset`, `GOMAXPROCS=1`, a container
with a quota of one CPU) and the default collector is slower than the
baseline: +15.5% on the loop-heavy script, +30.6% on one that calls native
functions, +12.4% on one that runs generators. The interpreter is not slower:
the call-heavy script is 12.4% faster, and every script is faster than the
baseline with `GOGC=off` or with two or more CPUs (1% to 6%). The step is at
the commit that made the TUI the front end of `bag3l --debug` and `bag3l --debug-attach`
(`3517a6f`): since then the TUI's packages are linked into every `bag3l`
process, and their initializers allocate about 64 KB more at start. E7 read
the cause from the collector's trace and did not prove it: with one CPU the
mark phase of a collection goes from about 4 ms to 10 ms, and the program runs
with the write barrier on for 47% of its time instead of 21%. The same linking
costs every process 0.7 ms at start (1.1 ms to 1.8 ms for `print(1)`), 6.2 MB
of resident memory, and takes the CLI from 11.0 MB to 19.9 MB; the peak RSS of
a one-shot compile is 34% to 39% above the baseline. What to do about it is
not decided (section 21).

Verification follows the repo rule for VM performance claims: build the CLI
before and after, and time the same scripts with both binaries — a
call-heavy one (recursive `fib`) and a loop-heavy one — without the flag,
and with the flag while running freely. The acceptance bar is no
measurable regression without the flag (within run-to-run noise).

## 19. Testing

- **Engine tests** (`internal/debugger`): a session of `internal/debugger/dbgtest`
  compiles a snippet, runs it under an engine in-process and hands the test the
  events (the tests of the program index use `internal/btesting`); they assert stop
  locations, scopes and values. One test per stepping rule in section 8
  (native callbacks, generators, coroutine switches, step-out values) and
  per breakpoint kind.
- **VM and debug-info tests** (`tests/`, `internal/vm`): the hooks, the inspection
  API, evaluation and the `OpBreak` patches against a recording fake `Debugger`
  (`tests/debugger_*_test.go`, `tests/eval_*_test.go`); statement starts, variable
  scope ranges and synthesized wrapper mapping, for every statement kind
  (`position_table`, `function_debug_info`, `package_debug_info`); the disassembler
  and its golden file (`tests/disasm_test.go`); and that the interrupt check still
  inlines (`internal/vm/zero_cost_test.go`).
- **Protocol tests** (`dapserver`, `client`): a Go DAP client over an in-memory
  connection (`dapserver/daptest`) covering the handshake, authentication failures,
  every request in 13.3, re-attach, and connection loss while stopped; fuzz tests of
  the framing and of what a peer can send before it has attached; and the requests
  that VS Code sends, replayed against the built binary and checked against the DAP
  JSON schema (`cmd/bag3l`, `TestDebuggeeAgainstTheDAPSchema`, E6).
- **Eval tests**: reads and writes of locals, lifted variables, captures
  and globals; calls; blocking calls; errors and stack overflow inside an
  evaluation leaving the debuggee intact; cancellation (`tests/eval_*_test.go`,
  `tests/debugger_eval_test.go`, `internal/debugger/eval_test.go`).
- **End-to-end**: line-mode transcripts (`--exec` and `--init` scripts against
  sample programs, golden output), including launch-mode output capture and
  `--json`: `tests/debugger` runs them through the built binary, and its
  `README.md` says how to add a case. The subprocess tests of `cmd/bag3l` run the
  debugger modes and the flags.
- **TUI**: the harness of `internal/debugger/tui/tuitest` for key handling and pane
  state against a fake session, golden frames for the layouts, a real Bubble Tea
  program (`teatest`) for the few tests that need one, and tests of the built binary
  in a pseudo-terminal (`cmd/bag3l/tui_linux_test.go`, `pty_linux_test.go`). E5 drove
  it under tmux.
- **Security**: no listener without the flag (process has no listening
  socket); `:PORT` binds loopback only; token-file permission check.
- Everything runs under `make test`, i.e. also with `-tags bag3ldebug`,
  which validates stack bounds with `OpBreak` patched in.
- A golden file is rewritten by running its test with `-update` (`go test ./tests/debugger
  -update`, the same in `internal/debugger/tui`, `linemode` and `cmdlang`, and `go test ./tests
  -run TestDisassembleGolden -update`). Read the difference before committing it: the test says only
  that the output is as it was.

## 20. Milestones

All eight are done: phases 0 to 8 of `docs/debugger_plan.md`, which has the tasks
and, under "Status and handoff", the record of what changed on the way. Most were
checked by an evaluation, whose report is in `docs/debugger_notes/` (S1 to S6 are
the spikes that came before). What is still open is at the end of section 21.

1. **Debug info and VM hooks.** Position table with columns and statement
   flags, function/package tables, trap flag, `OpBreak`, hook interface,
   inspection API, scheduler hold. Performance check. Done; E1 measured it
   (the interpreter is not slower without the flag, 18).
2. **Engine.** Stop/resume, safepoints, source/function/instruction
   breakpoints, stepping at all granularities, scopes and variables,
   coroutines. Done.
3. **DAP server and flags.** `--debug-listen`, token, handshake, requests
   and events for everything in milestone 2, disassembly, sources. Done; E2
   audited the listener and the wire.
4. **Line-mode client.** `attach`, `debug` (launch), command language,
   `--exec`/`--init`/`--json`. From here the feature is testable end to
   end. Done; E3 checked sections 8 to 10 and 12.1 against it, and its
   findings were fixed.
5. **Evaluation and mutation.** `CompileEval`, scratch coroutine,
   `evaluate`, `setVariable`, `setExpression`, completions, watch
   expressions. Done.
6. **Error and data breakpoints**, generator inspection, `$ret`/`$error`,
   and breakpoints on native functions. Done; E4 measured the cost of a
   watchpoint.
7. **TUI.** Done; E5 drove it in tmux, and what it found was fixed.
8. **Polish.** Configuration file, key remapping, history, the Source pane's
   extras (`gf`, `gd`, inline values), third-party client verification
   (E6: nvim-dap was run, and VS Code's requests were replayed against the DAP
   schema; VS Code itself was not run), user documentation (the quick start at
   the top, and the packages and commands in `CLAUDE.md`). Done.

The final sign-off, **E7** (`docs/debugger_notes/E7.md`), ran: the race
detector, E2's listener checks and the walk of the goals of section 1 and the
tests of section 19 meet its bar, and the performance without the flag does
not, on one CPU (sections 18 and 21).

## 21. Risks and open points

Each risk says where it stands. What is still open is the last list.

- **Eval on a scratch coroutine** depends on `Scheduler.RunExclusive` and on
  `m.co` being safely swappable while the stopped fiber is parked.
  Reviewed by spike S1 (`docs/debugger_notes/S1.md`): it is safe provided
  the evaluation restores `m.co` before control returns to the parked
  fiber, which `VM.DebugEval` does (11.2). The spike also found that
  `SignalError` captured a stack trace from the signalling goroutine, a data
  race with the interpreter that predates the debugger; it is fixed as part of
  the trap-flag work.
- **Eval package linking.** Resolved by spike S3 and built as it says
  (`compiler.CompileEval`): aliasing the frame package's globals and reaching
  its functions through a dependency slot works without changes to `ast`,
  `symbol` or emit code. The fallback of appending literals to the frame's own
  package was rejected (it grows the package on every evaluation and races with
  a running program).
- **Closures created by an evaluation** that outlive it belong to the eval
  package, which has no debug tables; if one is later stepped into, the
  engine treats its frame as opaque, and a step never stops in it (8).
- **"Uncaught" prediction** is exact for pure Bag3l stacks and best-effort
  when native frames sit between the raise site and a `try`.
- **Native errors and catchability.** The pending audit in `docs/vm.md`
  (which native errors are runtime faults) affects which filter a native
  error falls under. The debugger classifies by the `Recoverable` flag at
  raise time, so it follows whatever the audit decides. The audit is still
  to be done.
- **Watchpoint cost** is per-instruction. E4 (`docs/debugger_notes/E4.md`)
  measured it (9.5, 18): 3.0x to 5.9x for a global, and up to 13.8x for a local
  of the running frame in a store-heavy loop, against a bar of 20x. The
  alternative, write barriers in the store opcodes and in `List`/`Map` mutation
  paths, which is faster but touches the hot path, is not recommended. E4 also
  named two cheap inefficiencies in the hook, 17% to 31% of the time that a
  watchpoint adds, and left them as they are.
- **Terminal renderer and hostile text.** Spike S6 found that a CSI
  sequence with more than 32 parameters in displayed text panics the
  renderer of Bubble Tea v2.0.2 with `x/ansi` before v0.11.10, leaving the
  terminal in the alternate screen. The TUI pins a fixed `x/ansi` (v0.12.0) and
  sanitizes all debuggee text (16.4).
- **Key bindings** were first verified in a pseudo-terminal only: S6 had no tmux
  or terminal emulator, and the per-terminal key table in its report is partly
  from documentation. E5 ran every key of 16.3 under tmux 3.8, at 120x40 and
  80x24, with `extended-keys` off and on (`docs/debugger_notes/E5.md`): of 91 rows
  80 work, 4 were broken and have been fixed, 2 are unreliable under tmux
  (`Ctrl-b` and `y`; 16.3 says what to use), and 5 could not be run. It had no
  terminal emulator, so what emulators do with `F10`, `F11`, `Ctrl-w` and
  `Alt-1`..`9` is still unknown, which is why every action has a letter key.
- **Launched debuggee has no TTY.** A pty-backed launch would fix
  interactive scripts; deferred.
- **Subcommand names** `debug` / `attach` shadow scripts with those exact
  names as the first argument.
- **Windows.** Unix sockets and process groups in launch mode need an
  equivalent (loopback TCP plus token file); not designed here. `bag3l --debug`
  fails there with `errors.ErrUnsupported`. Nothing of the debugger was run on
  Windows or macOS, which only cross-build.

Still open. The plan's "Notes for the remaining tasks", the ones marked "Open",
and the reports have the details; this is the short list.

- **Without the flag, an allocating program on one CPU is slower than
  before the debugger** (E7, finding F1): 12% to 31% with the default
  collector, against a bar of 2%. It is faster than before with two or more
  CPUs, with `GOGC=off`, and when it does not allocate. Not decided: section
  18 has the numbers and the cause that E7 found.
- **E7's coverage walk** found no test that an environment variable, the
  configuration file or an argument of the script cannot turn the listener
  on (checked by reading the code and by probing the binary), and no run
  with a debugger on another machine.
- **Defects filed against the debugger:** #46 (`Terminate` at an error stop), #47 (a
  watchpoint stop shown at the declaration line of the function), #48
  (`TestDebugEvalStress` is flaky; `TestConsoleWritesEachStopOnceInARealProgram` in
  `tui` is too, about once in 500 runs). Bugs of the language found on the way are
  filed too (#30 to #41, #44 and #45) and are not the debugger's to fix.
- **For the user to decide:** whether the default build of the CLI stays dynamically
  linked (4); a relative `Source.path`, which editors cannot show, and which makes an
  absolute path that ends like two recorded paths ambiguous (13.6, 9.1; E6 F1, F2,
  E3 N12); the idle unauthenticated peer that can keep a client from attaching (5;
  E2 F3, accepted for now) and E2's other hardening notes (no minimum token length,
  the owner of a token file and the directory of a Unix socket are not checked).
- **Not verified:** VS Code itself and every client but nvim-dap (E6, section 7);
  the terminal emulators (above); anything on macOS or Windows.
- **Known limits.** The line editor has no SIGWINCH handling, misaligns its candidate
  list for wide characters and leaves bracketed paste off (T5.4c). E5's observations
  O2 (at 120x40 the execution line is the last row of Source), O6 (in IL mode at 80x24
  Source has 3 rows) and O7 (16.2). The handle table of the engine gains an entry for
  each `evaluate` that gives a collection, with no cap until the program next runs,
  and `pause` cannot cut a long compile short (T5.4a). SIGINT and SIGTERM do not end the
  debuggee while a long safepoint function runs, which the cap of 10,000 breakpoints in
  a request bounds (E2).

## 22. Future work

- Conditional breakpoints, hit-count conditions and logpoints: the engine
  already evaluates expressions in a frame's scope; conditions run inside
  the debuggee at the breakpoint without a client round trip.
- Run-to-cursor, forced return, set-next-statement.
- Reverse execution by recording.
- TLS and multiple read-only observers.
- Stops nested inside evaluations.
- Pty-backed launch mode.
