# E6: the nvim-dap sessions

The scripts of the second part of evaluation E6 (`docs/debugger_notes/E6.md`, the report): scripted
headless sessions of Neovim with `nvim-dap` against a real `bag3l --debug-listen`, recorded on the wire
and checked against the DAP JSON schema. (The first part, the replay of VS Code's request sequence, is a
Go test: `go test ./cmd/bag3l -run TestDebuggeeAgainstTheDAPSchema`.)

## Rerun

    docs/debugger_notes/E6/run.sh                          # all the sessions
    E6_SCENARIOS="main exception" docs/debugger_notes/E6/run.sh

It needs `go`, `git`, `nvim` (0.12.6 was used) and, once, the network: it fetches `nvim-dap` at the commit it
was written against (`cfa2d58`) into its work directory with `git fetch --depth 1`. With
`NVIM_DAP_DIR=/path/to/a/checkout` it fetches nothing. It prints a transcript of each session and ends
with a line `RESULT <session>: PASS` or `FAIL <why>` for each; the exit status is 1 if any failed.

| Variable | Meaning |
| --- | --- |
| `E6_WORK` | the work directory (default: a new directory under `$TMPDIR`); the logs are in `$E6_WORK/out` |
| `E6_PORT` | the port of the snippet (default 4711); it must be free, and the snippet is rewritten to it |
| `E6_SCENARIOS` | the sessions to run, from the table below |
| `NVIM_DAP_DIR` | a checkout of nvim-dap |
| `E6_NVIM` | the nvim to run (`NVIM` would not do: nvim exports that one to the programs it runs from a terminal; the script unsets it) |

**It touches nothing of the user's Neovim**: nvim runs with `--clean` and `-u` the `init.lua` here, and its
config, data, state and cache directories (`XDG_*`) are under the work directory.

## What a session is

For each one `run.sh` starts a debuggee (`bag3l --debug-listen=0`, in a directory of its own), `dapproxy` in
front of it on the port of the snippet, and a headless nvim that runs `session.lua`. `dapproxy` forwards
every byte unchanged, writes each frame to `out/<session>.wire.log` and checks it against the schema; the
nvim log is `out/<session>.nvim.log`, and nvim-dap's own log `out/<session>.dap.log`. Tokens and the work
directory are replaced by `<token>` and `<work>` in the logs. `transcripts/` has the logs of the run that the
report quotes.

| Session | Program | What it does |
| --- | --- | --- |
| `main` | `prog.b3`, started with an absolute path | The list of E6: `:DapContinue` in a buffer with no filetype (no configuration), then with the filetype: attach with the token typed at the prompt, a breakpoint, continue, stack, scopes, variables (a page of a list), the frame above, evaluate (console, hover, watch, an error), `setVariable`, step into / out / over, `disconnect` (the program goes on and prints what the changed variable makes it print) |
| `relative` | `prog.b3`, started with a relative path | The paths of the frames are relative. `EXPECT-BROKEN`: nvim-dap cannot show the stop |
| `srcref` | the same, `sourceReferences = true` in the configuration | nvim-dap shows the stop in a buffer filled from the debuggee |
| `ambiguous` | `fm/main.b3` and `fm/p/main.b3`, relative | E3 finding N12. `EXPECT-BROKEN`: the breakpoint in `p/main.b3` is refused as ambiguous |
| `ambiguous_absolute` | the same, started with an absolute path | both breakpoints bind, and the program stops in `p/main.b3` |
| `exception` | `fail.b3` | the stop at a runtime error, `exceptionInfo` (nvim-dap asks for it itself), and the end of the program by the error |
| `terminate` | `fail.b3` | the end of the session by `terminate` |
| `unix` | `fail.b3`, `--debug-listen=unix:...` | the same over a Unix socket (nvim-dap's `pipe` adapter) |
| `coroutine` | `co.b3` | a stop in a coroutine, which is a thread other than the main one |
| `reattach` | `sleeper.b3` | disconnect, attach again to the program that runs, pause (`:DapPause` has no thread to offer), terminate |

`PASS` / `FAIL` lines are checks of what nvim-dap ends up with. A check that says `EXPECT-BROKEN` asserts a
behavior that the report calls a finding: when it fails, the finding has been fixed, and the report and the
check need updating.

## The files

| File | |
| --- | --- |
| `run.sh` | builds `bag3l` and `dapproxy`, fetches nvim-dap, runs the sessions, writes the verdicts |
| `init.lua` | the configuration of nvim: the snippet of spec 13.6 between `BEGIN` and `END` markers, as it is in the spec (port aside), and what the sessions need around it |
| `session.lua` | the sessions (one function each) and their checks |
| `dapproxy/` | the recording proxy (`go run ./docs/debugger_notes/E6/dapproxy -h`); its validator is `internal/debugger/dapserver/daptest/dapschema` |
| `prog.b3`, `fail.b3`, `co.b3`, `sleeper.b3`, `fm/` | the programs |
| `transcripts/` | the logs of the run of the report |

## Traps

- A headless nvim whose script fails waits for a key at "Press ENTER": `run.sh` runs it under `timeout 90`,
  and `session.lua` catches its own errors and ends with `qa!` or `cquit 1`.
- The prompt of the snippet (`vim.fn.inputsecret`) reads the typeahead: the session puts the token there with
  `feedkeys(..., "t")`, as a person typing would.
- After a failed attach the debuggee does not accept a client for 1 s (spec 5); nothing here sends a wrong token to
  a debuggee that a session is about to use.
- Unix socket paths are at most about 100 characters long, so the `unix` session puts its sockets in a
  directory of its own under `$XDG_RUNTIME_DIR` (or `/tmp`), which it removes.
