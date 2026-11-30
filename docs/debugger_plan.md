# Debugger implementation plan

Tasks file for implementing `docs/debugger.md` (the **spec**). Written for the
`go-tech-lead` agent, which delegates each task to a `go-dev-junior` agent.

Section references such as "spec 7.2" point into `docs/debugger.md`.

## How to run this plan

### Rules for the tech lead

- **Baseline.** Before the first task, record the current commit here:
  `Baseline commit: dc90a1326ce8fe41a0fb2a7595d846f93e3d2d73`. Performance evaluations compare against a
  binary built from it.
- **Order.** Tasks list their dependencies (`Deps`). A task may start when
  all of its dependencies are merged. `Parallel` names the tasks it may run
  alongside; anything not listed there runs alone with respect to tasks
  touching the same packages.
- **Verification.** After every merge run `go build ./...`, `go vet ./...`
  and **`make test`** (not just `go test ./...`: the second pass with
  `-tags bag3ldebug` checks stack bounds on every instruction). Test output
  is noisy by design; judge by `ok` / `FAIL` lines.
- **Task prompts.** Juniors have no context, but their worktree holds this
  file, the spec and the reports. Point each one at them; do not paste
  from them. Name: the task by its ID in this file; the spec sections in
  the task's `Spec` field, by number; the sections it needs of the reports
  of the spikes named in `Deps`; and the notes under "Status and handoff"
  that apply to the task. The API of the tasks it depends on is in "Where
  things are" and in the code's doc comments. Write out in the prompt only
  what is in none of those.
- **Tests.** Juniors add tests only when told to. Every task below lists
  the tests it must add, and the junior reads the list there. Ask for more
  only to cover a risk you can name.
- **Dependencies.** Juniors do not touch `go.mod` unless the task says so.
  The tasks that add a module say so explicitly.
- **Repo conventions** to pass on where relevant: a new opcode touches the
  `OpCode` enum, the interpreter loop and `computeMaxStack`; after editing a
  `*.lox` or `*.stubgen` file run `go generate ./...` and commit the
  generated files; the VM instance is named `m`; runtime errors are never
  catchable.
- **Progress.** When a task is merged and green, tick its checkbox and
  write what later tasks need from it under "Status and handoff" ("Where
  things are", "Facts that differ from the task texts", "Notes for the
  remaining tasks"). Commit that before starting a task that depends on
  it, so that its prompt can point at the note. Record anything that
  changes the spec in the spec, in its own commit. Bring "State" up to
  date at the end of the session.
- **Sessions.** One phase per session. A new session starts from this file,
  not from the previous session's context.

### Spikes (`S*`)

A spike answers a question before code depends on the answer.

- The junior works in a worktree and may write any throwaway code there.
- The deliverable is a report committed at `docs/debugger_notes/<ID>.md`
  with: the question, what was tried, the evidence (commands, output,
  measurements, the essential code as excerpts), a recommendation, and
  anything in the spec that turned out wrong.
- **Only the report is merged.** Prototype code is not merged; the
  implementation task redoes it properly using the report.
- Each spike has a **Gate**: the condition under which the plan continues
  unchanged. If the gate fails, stop and report to the user with the spike's
  evidence; do not redesign silently. If the gate passes but the report
  recommends small deviations from the spec, apply them to the spec in a
  separate commit before starting dependent tasks.

### Evaluations (`E*`)

An evaluation measures or audits work that is already merged. Same report
location and format as spikes. An evaluation that fails its **Bar** is a
stop-and-report condition unless the task says how to proceed.

### Task summary

| Phase | Tasks |
| --- | --- |
| 0. Spikes | S1 S2 S3 S4 S5 S6 |
| 1. Debug info and VM hooks | T1.1–T1.9, E1 |
| 2. Engine | T2.1–T2.6 |
| 3. DAP server and flags | T3.1–T3.4, E2 |
| 4. Line-mode client | T4.1–T4.5, E3 |
| 5. Evaluation and mutation | T5.1–T5.4 |
| 6. Error and data breakpoints, generators | T6.1–T6.4, E4 |
| 7. TUI | T7.1–T7.7, E5 |
| 8. Polish and sign-off | T8.1–T8.3, E6, E7 |

Suggested waves for phase 0: `S1 S2 S3 S4`, then `S5 S6`. `T4.2` (command
language) has no dependencies and can fill a free slot at any time.

---

## Status and handoff

Read this section before starting. It records where a first run of the plan
stopped and what a new tech lead cannot learn from the task texts alone.
**Where a note here and a task's text disagree, the note wins; where the
spec and a task's text disagree, the spec wins** (the spec was updated after
every spike and task; the task texts were not).

### State

- Integration branch: `debugger`. It is not pushed. `main` is an ancestor
  of it. No worktrees and no `task/*` branches are left over.
- The first run was stopped on purpose by the user after 24 of 55 tasks,
  not because something failed. The branch is green: `go build ./...`,
  `make test` (both passes), and `go test -race ./internal/debugger/...
  ./internal/vm/ ./internal/fiber/ ./tests/`.
- `go vet ./...` reports exactly one finding, at `cmd/bag3l/main.go:179`
  (unbuffered signal channel, issue #40; the line is now 189). It predates this work. Judge vet
  by "no new findings".
- Done: S1–S6, T1.1–T1.9, E1, T2.1–T2.6, T3.1–T3.4, E2, T4.1–T4.5, E3, T5.1–T5.4, T6.1–T6.4, E4, T7.1–T7.8, E5, T8.1–T8.3, E6. E7 ran; its bar is not met (part A). Their merge commits are `git log --merges dc90a13..debugger`.
- Second session: reviewed the engine independently and fixed what the
  review confirmed, then T2.4 and T2.6. **Phase 2 is complete.** T2.4 and
  T2.6 themselves were read by the tech lead (`step.go`, `step_hooks.go`,
  `coroutines.go` in full; `step_ret.go` and the tests not), not by an
  independent reviewer.
- Third session: reviewed the DAP server independently and fixed what
  the review confirmed, then T3.2, T3.3, T3.4 and E2. **Phase 3 is
  complete.** E2's bar is met (`docs/debugger_notes/E2.md`). T3.2, T3.3
  and T3.4 were read by the tech lead in part (the wiring, the shared
  helpers, the output forwarder; not every handler, not the tests) and
  exercised by E2 against the built binary, not reviewed line by line by
  an independent agent.
- Fourth session: T4.1 (as T4.1a, T4.1b), an independent review of the
  client and its fixes, T4.3 (as T4.3a, T4.3b, T4.3c), T4.4, T4.5, E3
  and the fixes for what E3 found. **Phase 4 is complete.** E3's report
  is `docs/debugger_notes/E3.md` (129 sentences: 111 pass, 5 fail, 13
  untestable; its "Resolution" section says how F1-F8 were settled).
  `internal/debugger/client` was reviewed line by line by a fresh
  agent. `cmds`, `linemode`, `launch` and the two subcommands were read
  by the tech lead in part (the executor's frame and its wait; not the
  renderers, the launcher or the tests) and exercised by E3 against the
  built binary, not reviewed line by line by an independent agent.
- Fifth session: T5.3, an independent review of engine evaluation and
  its fixes, then T5.4 as T5.4a, T5.4b, T5.4c. **Phase 5 is complete.**
  `internal/debugger/eval.go` and `eval_bind.go` were reviewed line by
  line by a fresh agent. T5.4a (the DAP handlers, `Engine.Complete`,
  `compiler.EvalNames`), T5.4b (`cmds/eval*.go`, the renderers) and
  T5.4c (the completer, the line editor) were read by the tech lead in
  part (the handlers, the engine's completion, the golden transcripts,
  the terminal wiring; not the editor, the completer or the tests), not
  by an independent agent.
- Sixth session: T6.3, T6.4, T6.1 (as T6.1a, T6.1b), T6.2 (as T6.2a,
  T6.2b) with an independent review of the watchpoint engine and its
  fixes, then E4. **Phase 6 is complete.** Merge commits:
  `git log --merges 99d5b9b..646a777`. E4's bar is met
  (`docs/debugger_notes/E4.md`: 3.0x to 5.9x against 20x). Only
  `internal/debugger/data_bp*.go` was reviewed line by line by a fresh
  agent. T6.1a, T6.1b, T6.3, T6.4 and T6.2b were read by the tech lead
  in part (the hook files, the hunks in files that existed before, the
  end-to-end transcripts; not every handler, not the tests), not by an
  independent agent.
- The root disk filled up during the sixth session. Build with `GOCACHE`
  on another file system if it is still full.
- `go vet`'s one finding is at `cmd/bag3l/main.go:200`.
- Seventh session: T7.1 (as T7.1a to T7.1e, with an independent review
  of the shell and its fixes), T7.4, T7.3 (as T7.3a, T7.3b), T7.2, T7.5
  (as T7.5a, T7.5b), T7.6, T7.7 (as T7.7a, T7.7b), E5, and T7.8 for
  what E5 found. **Phase 7 is complete.** Merge commits:
  `git log --merges a810a39..b2826b2`. E5's report is
  `docs/debugger_notes/E5.md` (91 rows: 80 work, 4 broken of which 2
  are fixed by T7.8 and 2 are T8.2's, 2 unreliable under tmux and now
  in spec 16.3, 3 untestable, 2 not run; its "Resolution" section says
  how each finding was settled). Only the shell of T7.1a and T7.1b was
  reviewed line by line by a fresh agent
  (`docs/debugger_notes/T7.1-review.md`). T7.1c, T7.1d, T7.1e, every
  pane, T7.7a, T7.7b and T7.8 were read by the tech lead in part (the
  reports, the golden frames, `cmd/bag3l/tui_session.go`, the hunks of
  `env.go` and `app.go`; not the panes line by line, not the tests)
  and exercised by E5 against the built binary, not by an independent
  agent.
- Known flake besides `TestDebugEvalStress`:
  `TestConsoleWritesEachStopOnceInARealProgram` in `tui` (about 1 run
  in 500).
- Eighth session: T8.1 (as T8.1a, T8.1b), T8.2, E6, T8.3 and E7.
  Every task of the plan has run. Merge commits:
  `git log --merges 318dcb4..debugger`. **E7's bar is not met in one
  part, and the run stopped there for the user to decide** (see "From
  E7" below): without the debug flag, an allocating program on one
  CPU with the default collector is 12% to 31% slower than the
  baseline, since the TUI was linked into the CLI (T7.7b, commit
  `3517a6f`). The other parts of E7 are met. No component of this
  phase was reviewed line by line by an independent agent: the tech
  lead read `config/history.go`, the `cmd/bag3l` wiring and the hunks
  in files that existed before, the golden frames and the reports;
  not `config`'s decoder, `tui/user_config_*.go`,
  `tui/source_extras_*.go` or the tests.
- Flakes E7 counted beyond the two known ones:
  `TestRestartAfterTheProgramExited` (about 1 run in 190),
  `TestRealSession` and `TestLaunchCtrlCPausesAndSignal` (under load
  only). About 1 run of the whole suite in 8 had a red test on E7's
  loaded machine.
- Ready to start: nothing. Open: the decision on E7's finding F1, and
  the open points of spec 21.

### Decisions the user made during the run

- Evaluation binds non-lifted frame variables by copy in / copy out, not
  by pointing into the stack (spec 11.2 step 2). Approved explicitly.
- The module is on **Go 1.26** (`go.mod`). `testing/synctest` is imported
  directly; no `//go:build go1.25` tags. Bubble Tea is taken at current v2
  releases, not the older versions spike S6 pinned.
- **tmux 3.8 is installed**, so E5 runs as specified. S6 never ran inside
  tmux (it was not installed then); its tmux driver script (S6.md appendix
  B) has never run against a real tmux.
- Pre-existing bugs found along the way are filed as GitHub issues #30–#41
  on `dcaiafa/bag3l`. They are **not** to be fixed inside debugger tasks.
  Two were fixed on this branch because the debugger needed them: the
  `SignalError` data race (T1.4) and a lexer hang on a lone backquote
  (T5.1, commit `016df4a`).
  Filed after the sixth session: #44 (a defer's error lost while another
  unwinds), #45 (`str.repeat` with a negative count panics), and three
  in the debugger itself: #46 (`Terminate` at an error stop), #47 (a
  watchpoint stop shown at the declaration line), #48
  (`TestDebugEvalStress` flaky).
- Commits follow the user's `git-commit` skill: plain ASCII, no
  `Co-Authored-By` line. Juniors must be told to commit and never push.
- After E3 (fourth session): a step into at line granularity enters a
  callee whose first statement is on the starting line (F1, the
  report's recommendation); a step out ends only in a frame that was
  below the stepping frame when the step began, so `finish` through
  chained natives stops in the Bag3l caller after the pipeline (F2,
  chosen by the tech lead at the user's request); the entry stop in
  `<init>` for a program with globals is right, and spec 8 says so.
- Parallelism follows the `Parallel` fields. The user allowed exceptions
  case by case (T5.1 alongside T1.5); tasks in different packages were
  also run together. Ask before going further than that.

### Where things are

The reference for every API below is its doc comments, not this plan.

| Area | Files | What is there |
| --- | --- | --- |
| VM hooks | `internal/vm/debug.go` | `Debugger` interface (all seven hooks wired), `SetDebugger`, `SetDebugTrap`, `SetNativeCallHook`, `DebugCurrent`, `DebugWillCatch`, `PatchBreak`, `RestoreInstr`, `Instrs` |
| VM inspection | `internal/vm/inspect.go`, `debug_values.go` | `DebugCoroutines`, `DebugCurrentCoroutine`, `DebugCoroutine`, `DebugFrame` (slots, variables, captures), globals, `ILIterator.DebugInfo` / `DebugFrame`, closure accessors |
| VM evaluation | `internal/vm/debug_eval.go`, `eval.go`, `debug_hold.go` | `DebugEval(ctx, callable, args, nret)`, `DebugEvaluating`, `NewClosure`, `AliasGlobals`, `DebugHold` / `DebugRelease` |
| Debug tables | `internal/vm/location.go`, `debug_info.go`, `pkg_debug_info.go`, `program.go` | `Fn.Locations`, `Fn.DebugInfo`, `CompiledPackage.DebugInfo`, `Fns`, `Program.MainFn` |
| Disassembly | `internal/vm/disasm.go`, `address.go` | `Disassemble`, `DisasmLine`, address encode / decode / format / parse, `Program.AddrOf` / `FnAt` |
| Scheduler | `internal/fiber/scheduler.go` | `Hold`, `Release`, `RunExclusive`, `Snapshot`, `Fiber.ID` |
| Eval compile | `internal/compiler/eval.go`, `eval_resolver.go`; `internal/parser` | `CompileEval(EvalScope, text)`, `ParseEvalUnit`, `$name` identifiers (`lexer.go`); `Compiler.SetRetainSources` |
| Engine | `internal/debugger/engine*.go`, `events.go` | States, stop protocol, `Start`, `Continue`, `Pause`, `Terminate`, `AtSafepoint`, `WhileStopped`, events. **Read the package doc at the top of `engine.go` first.** |
| Program index | `internal/debugger/index*.go` | `Engine.Index()`: file and line resolution, function lookup, `EntryIP`, `LocationOf`, addresses |
| Breakpoints | `internal/debugger/breakpoints*.go` | Set / add / delete / enable, `OriginalInstr`, `Stopped.HitBreakpointIDs` |
| Data view | `internal/debugger/frames*.go`, `scopes*.go`, `variables.go`, `values*.go`, `handles.go` | `Frames`, `Scopes`, `Children`, `SetChild`, `Summary`, handle table |
| Evaluation | `internal/debugger/eval.go`, `eval_bind.go` | `Engine.Evaluate(ctx, frame, text, EvalContext, opts...) (Variable, error)`, `Assign(ctx, frame, lvalue, expr) error`, `SetChildExpr(ctx, handle, name, expr, opts...) (Variable, error)`; `EvalRepl` / `EvalWatch` / `EvalHover` / `EvalClipboard` / `EvalVariables` (`String()` gives the DAP names), `EvalTimeout`; `ErrEvalInProgress`, `ErrEvalTimeout`, `ErrEvalCancelled`, `ErrNotAnExpression`, `ErrInvalidEvalContext`; `KindResult`. The comment at the top of `eval.go` is the reference. |
| Evaluation over DAP | `internal/debugger/dapserver/eval*.go`, `internal/debugger/eval_complete.go`, `internal/compiler/eval_names.go` | `evaluate`, `setExpression`, `completions` and expression-valued `setVariable`, registered by `RegisterExecution`; failures mapped in `eval_errors.go` (`dapwire.ErrIDEvalCompile` / `Runtime` / `Timeout` / `InProgress`, `MessageEval*`). `Engine.Complete(ctx, frame, text, cursor) (Completions, error)`; `compiler.EvalNames(scope)`. Client: `Conn.Evaluate`, `Conn.SetExpression`, `Conn.Completions`; `ErrCancelled`, `ErrEvalCompile`, `ErrEvalRuntime`, `ErrEvalTimeout`, `ErrEvalInProgress`, `RequestError.Variables`. |
| Line editor and completion | `internal/debugger/cmds/complete.go`, `internal/debugger/linemode/editor.go`, `complete.go`, `cmd/bag3l/line_tty.go` | `cmds.NewCompleter(executor, timeout)` gives a `cmdlang.ArgCompleter` backed by the session (`DefaultCompleteTimeout`); `linemode.Config.TTY` (`linemode.TTY`: `MakeRaw`, `Size`) turns the editor on, `Config.Completer` replaces the default completer; `stdTTY` in `cmd/bag3l` is the real terminal. A pty test is in `cmd/bag3l/pty_linux_test.go`. |
| Stepping | `internal/debugger/step*.go` | `Engine.StepInto` / `StepOver` / `StepOut(coroutineID, StepGranularity)`, `GranularityStatement` / `Line` / `Instruction`, `StopStep`, `ErrNoSuchCoroutine`, `ErrInvalidGranularity`; `$ret` in `step_ret.go`; `vm.(*Fn).InstrAt` |
| Coroutine list | `internal/debugger/coroutines.go` | `Engine.Coroutines()` (only at a stop): id, name, state, `BlockedIn`, `Entry`, `Top` frame with a frame id that `Scopes` takes |
| Engine test harness | `internal/debugger/dbgtest` | Sessions, `Expect[T]`, `dbg.tick` / `block` / `nap` natives, goroutine-leak check |
| Command language | `internal/debugger/cmdlang` | Parsing only; 50 commands; package doc is the reference |
| DAP wire | `internal/debugger/dapwire` | Bounded framing, `Conn`, codec with `bag3l/status`, `ErrorTo` |
| DAP server | `internal/debugger/dapserver` (+ `daptest`) | Listener, auth, lifecycle, `Register`, `OnAttach` / `OnDetach` / `OnConnectionLost`, `EventSink`. `doc.go` is the reference. |
| CLI wiring | `cmd/bag3l/debug.go` | `addDebugFlags`, `debugFlags.Validate`, `runDebugged(debugConfig)`: engine, sink and server are created there and only with `--debug-listen`. Handler groups register at the boxed comment in `runDebugged`. Subprocess tests in `debug_test.go` (binary built once in `TestMain`). |
| DAP code requests | `internal/debugger/dapserver/code*.go`, `dapwire/code_messages.go` | `RegisterCode(srv, eng)`: `breakpointLocations`, `disassemble`, `source`, `loadedSources`, the four `bag3l/*` requests (`dapwire.CmdCoroutines` / `CmdFunctions` / `CmdFunctionAt` / `CmdPackages` and their types). `sourceTable` with `codeGroup.sourceOf` / `resolve` maps a `dap.Source` to a file and back. `NewOutputForwarder(srv)` with `WrapStdout` / `WrapStderr`; `libio.SetStderr`, `vm.SetErrLogger`. |
| DAP execution requests | `internal/debugger/dapserver/exec*.go` | `RegisterExecution(srv, eng)`: the breakpoint, `threads`, `stackTrace`, `scopes`, `variables`, `setVariable` (literals), `continue`, step and `pause` handlers; the detach hook that clears breakpoints. `Server.OnEngineEvent(f)` lets a group observe engine events. `engineCall` / `engineDo` run an engine call that gives up when the request's context is done. `sourceLines.For(sess.Client())` converts lines and columns (the one conversion for the package); `sourceTable` (`Describe`, `PathOf`, `Text`, `codeGroup.resolve`) is the one source table. Test harness `startExec` in `exec_test.go`. |
| Client connection | `internal/debugger/client` (`conn.go`, `connect.go`, `requests*.go`, `errors.go`) | `Connect(ctx, Config)` gives an attached `*Conn`: `Call`, one typed method per request the server registers, `Events()`, `Done()`, `Err()`, `Close`, `Detach`, `Terminate`, `Capabilities`. Errors: `ErrClosed`, `ErrConnectionLost`, `ErrBusy`, `ErrAuthFailed`, `ErrNotStopped`, `ErrNotStarted`, `ErrExited`, `*RequestError`, `*VersionError`. `doc.go` is the reference. Test harness in `harness_test.go`. |
| Client session | `internal/debugger/client/session*.go` | `NewSession(ctx, SessionConfig{Conn, Mode, NotificationBuffer})`, `Start`, `Close`, `Reattach(ctx, conn)`; `State() RunState`; `Coroutines`, `Selection`, `Stack`, `SelectedFrame`, `SelectCoroutine`, `SelectFrame`; `Continue`, `Next`, `StepIn`, `StepOut`, `Pause`, `Terminate`, `Detach`; `Query(ctx, func(ctx, *Conn) error)`; the breakpoint list (`Add*Breakpoint`, `Enable` / `Disable` / `DeleteBreakpoints`, `ClearBreakpoints`, `Breakpoints`); watches; `Sources`, `SourceText`; `Mode` / `SetMode`; `Subscribe() *Subscription`. The "The session" section of `doc.go` is the reference. |
| Command executor | `internal/debugger/cmds` | `New(Config{Session, Launch})`, `Execute(ctx, *cmdlang.Command) (Result, error)`, `ExecuteConfirmed`, `Resolve(ctx, cmdlang.Location) (Target, error)`, `SetView` / `ClearView` / `Current`; result types with `Kind()` and json tags in `result.go`; `*cmds.Error`, `ErrNotAvailableYet`, `ErrLaunchOnly`; the `Launch` interface (`Restart`, `Signal`, `Stdin`) in `launch.go`. `doc.go` is the reference, and lists the choices made where spec 15 is silent. Test harness in `harness_test.go`. |
| Line mode | `internal/debugger/linemode` | `New(Config{Session, Executor, In, Out, InputIsTerminal, OutputIsTerminal, Prompt, Interrupts})`, `AwaitStop`, `Run(ctx) (End, error)`, `RunScript(ctx, name, text)`, `DebuggeeOutput(category, text)`, `Sanitize`, `*ScriptError`. Text rendering in `render.go` behind an unexported renderer interface. `doc.go` lists the choices made where spec 17 is silent. Golden transcript in `testdata/transcript.golden` (`-update`). |
| `bag3l attach` | `cmd/bag3l/attach.go`, `attach_test.go` | The subcommand, dispatched at the top of `main()`. Exit status 2 for a start-up failure, 1 for an error of the run. |
| Launch | `internal/debugger/launch` | `Start(ctx, Config{Args, Executable, StdinFile, StopOnEntry, Output})` gives a `*Launcher`: `Session()`, `Exit()`, `Close()`, and `cmds.Launch` (`Restart`, `Signal`, `Stdin`); `Exit{Code, Signal, Killed}`, `*ExitError`. `doc.go` is the reference. |
| `bag3l debug` | `cmd/bag3l/debug_cmd.go`, `line_session.go`, `debug_cmd_test.go` | The subcommand. `line_session.go` holds what `attach` and `debug` share: `addLineModeFlags`, `newLineSession`. `debugStatus` is the one place of the exit status (documented on `runDebugCommand`). |
| End-to-end harness | `tests/debugger` | `TestTranscripts` runs every case under `testdata/` through the built binary (`bag3l debug --no-tui --init script.cmds PROGRAM`) against `transcript.golden`; `-update` rewrites. `README.md` says how to add a case (header lines `#! program:`, `#! arg:`, `#! status:`). `attach_test.go` has the attach case. |
| Test compile helpers | `internal/btesting` | `CompileSource`, `CompileFiles` |
| VM-level debugger tests | `tests/debugger_*_test.go`, `tests/eval_*_test.go` | A recording fake `Debugger` in `debugger_hooks_test.go`; an eval harness that plays the engine in `eval_harness_test.go` |

Reports: `docs/debugger_notes/S1.md`–`S6.md` and `E1.md`. They are long
(1,000–3,000 lines). Point a junior at the sections it needs, by number.

### Facts that differ from the task texts

- The inspection API is in `inspect.go`, not `debug.go` (T1.7).
- `DebugEval` takes a ready callable and a context; it does not take
  captures or options (T5.2). The caller holds the scheduler for the whole
  call, and `Release` of the last hold during it panics.
- The scheduler API is `Hold() (idle <-chan struct{})`, `Release()`,
  `RunExclusive(f *Fiber) bool`.
- The start gate is the main coroutine's `OnCoroutineStart` hook, not a
  trap at the first instruction.
- Generators: `finished` and `closed` are one state (the VM cannot tell
  them apart).
- A package's index is its position in `Program.Packages`;
  `CompiledPackage.Index` is 0 for every builtin package. The `Deps` order
  of a non-main package is random per compilation.
- While an evaluation runs the VM suppresses `OnTrap`, `OnError` and
  `OnNativeCall` for every coroutine; `OnBreak` is still called and must
  return the original instruction without stopping (the engine does).
- Columns in the position table are 1-based byte offsets; DAP wants UTF-16
  units by default. The conversion belongs in the DAP layer (T3.3, T3.4).
- The debugger is chosen by flags of `bag3l`, not subcommands: `bag3l --debug`
  (short `-d`) for what the task texts call `bag3l debug`, and
  `bag3l --debug-attach=ADDR` for `bag3l attach ADDR`. The debugger's own flags
  (`--no-tui`, `--exec`/`-x`, `--init`, `--json`, `--no-stop`, `--stdin`,
  `--token`, `--token-file`) are system flags too, errors without their mode
  (`cmd/bag3l/debugger_flags.go`, spec 4 "Debugger flags"). Changed at the
  user's request after E7.

### Notes for the remaining tasks

- **T3.3, from T2.4.** The step methods are valid only at a stop, send
  `Continued` and then `Stopped{StopStep}`, and take any live coroutine,
  not only the one that stopped. `StepOut` ignores its granularity.
  `StepGranularity.String()` gives the DAP names; its zero value is
  invalid. `$ret` is one read-only list at the top of Locals of the
  stepping coroutine's innermost frame (`KindLocal`: there is no
  pseudo-variable kind). Spec 8, "Details fixed by the implementation",
  has the rest.
- **T5.3, from T2.4.** A step never stops in code the index does not
  know (a closure an evaluation made that outlived it). Nothing could
  make one yet, so that rule has no test: add one. `$ret` for evaluation
  comes from `step_ret.go` (`stepPseudoVars`).
- **E3, from T2.4 (settled: see "From E3 and its fixes").** Two places
  where the implementation followed one sentence of spec 8 against
  another. Step-into at line granularity passes over a callback or
  lambda that is on the starting line (the line rule wins; statement
  granularity stops in it). A step out of a frame that a native function
  called (a callback of `map`) stops only after that native returns, with
  no `$ret`.
- **T3.2 (CLI flags).** The CLI linked no debugger package before T3.2;
  it links them since (out of date: nothing of them runs without a
  debug flag or subcommand). Wire engine and server with `dapserver.NewEventSink` as the
  package doc shows. After the program exits, closing the server at once
  can lose unread data in TCP buffers: wait for the client or a short
  grace period. The server maps any error to exit code 1; refine here if
  the CLI's own exit codes differ.
- **T3.3, from T2.6.** `Engine.Coroutines` is valid only at a stop and
  lists live coroutines only (spec 12.1, "Details fixed by the
  implementation"). `threads` while the program runs must be answered
  from the server's own record of `CoroutineStarted` / `CoroutineExited`.
  `CoroutineExited.Err` carries the error, but `dapserver/events.go`
  sends the `thread` event without the message (DAP has no field for
  it): decide how it reaches the client, for example an `output` event.
- **From T3.2, for everything that tests the binary.** `VM.Run` is
  called after `srv.Start()`, so a fast client may or may not see the
  `thread` started event of coroutine 1: do not assert exact event
  sequences around start. After the program ends the process waits up to
  2 s (`exitGrace`) for the attached client to leave. SIGINT / SIGTERM
  call `Engine.Terminate` under the flag (a debuggee waiting at the gate
  would otherwise ignore them). Linking `net` made the default build of
  the CLI dynamic (libc resolver) where it was static; `CGO_ENABLED=0` or
  `-tags netgo` restores it. Not decided: report to the user.
- **From the review of the DAP server (third session), for every
  handler author.** `doc.go` is up to date with these.
  `Session.SendEvent` / `Server.SendEvent` only queue (one writer
  goroutine per client), so they may be called from the VM's goroutine.
  A detaching `disconnect` cancels the session context, drops the queued
  requests and waits for the running handler before the detach hooks
  run: a handler that can take long must watch `rc.Context()`, and its
  response is not sent once the context is done. `Session.Context()` is
  therefore done before the disconnect response is written; wait on
  `Session.Ended()` to know the client is gone. `stopped` carries
  `hitBreakpointIds`. Left as is: `terminate` (and `disconnect` with
  `terminateDebuggee`) call `Engine.Terminate` without cancelling the
  running handler, so they can wait behind a long evaluation (T5.4: make
  the evaluate handler end on `Terminate`, or cancel there).
- **From T3.4.** Output is forwarded only to an attached client that
  asked for `forwardOutput`, one `output` event per write, never
  buffered for a later client. Forwarded: everything through
  `libio.Stdout(m)` and `libio.Stderr(m)` (`print`, `out`, `log`,
  `probe`, `err`, what is piped to them) and the report of the error
  that ends a coroutine. Not forwarded: a subprocess given the file
  descriptor itself, the debugger's own stderr lines, compile errors.
  `disassemble` works in any state; its filler instructions carry
  `presentationHint: "invalid"` through a private response type (go-dap
  v0.12.0 lacks the field). A `<...>` path (`<inline>`) always gets a
  `sourceReference`. `Source.path` is the recorded path, often relative;
  `pathFormat: "uri"` is not supported. `breakpointLocations` on an
  unknown file answers an empty list. The body shapes of the `bag3l/*`
  requests are in `dapwire/code_messages.go` (the spec gives purposes
  only); T4.1 reads them there.
- **From T3.3.** Spec 13, "Details fixed by the implementation", has
  the decisions. Open ends for later tasks: the engine's waiting methods
  take no context (`engineCall` runs each on a goroutine and the detach
  hook waits for those; T5.3 could give them one); `ValueFormat.Hex` is
  passed by `variables` but the engine does not apply it (T5.4);
  `setExceptionBreakpoints` is unregistered although the capabilities
  advertise its filters, so a standard client gets an error response at
  attach until T6.1 (E6 will see it); no `breakpoint` events yet (T6.2).
- **T3.3 (execution and inspection requests).** Register handlers with
  `dapserver.Register`, one file per group. Register an `OnDetach` hook
  that calls `Engine.ClearBreakpoints` (spec 5). Use `DoNotHoldEvents` for
  handlers that can run long. All ids are positive and body slices
  non-nil (S5.md section 7 lists the go-dap pitfalls).
- **T3.4 (code, source, custom requests).** `bag3l/status` exists; add
  the other four custom requests to `dapwire.NewCodec`. Disassemble with
  `vm.Disassemble` and `Engine.OriginalInstr` as its `Original` lookup.
  Sources come from `PkgDebugInfo.Sources`.
- **T5.3 (engine evaluation).** Bind as `tests/eval_harness_test.go`
  does, but through the inspection API (`DebugFrame.Var` / `SetVar`,
  `Captures`). After it, `internal/vm/eval_fortest.go` can go. `Pause`
  must cancel the evaluation's context and wait for `DebugEval` to return
  before the stop can end. A coroutine started by the expression that
  never blocks keeps the evaluation from returning. Collection handles
  already record the frame they were reached from, for expression-valued
  `SetChild`.
- **From T5.3, for T5.4a.** The result of `Evaluate` is a `Variable`
  (`Value`, `Type`, `Handle` and counts for `Children`), so the handler
  answers as `variables` does. Frame id 0 is no frame (main package
  scope); a native frame is treated the same. A compile error is
  `*compiler.EvalError` (position in the text), a runtime error
  `*vm.RuntimeError`, an abort wraps `vm.ErrEvalAborted` with
  `ErrEvalTimeout`, `ErrEvalCancelled` or the context's error. `Pause`
  cancels a running evaluation and the stop stays; `Continue`, the steps
  and `Terminate` cancel it and wait. All contexts but `repl` have the
  1 s limit; `Assign` and `SetChildExpr` have none. `Assign` returns no
  value: `setExpression` reads it back with `Evaluate`. `Evaluate` of an
  assignment text is `ErrNotAnExpression`. A second evaluation fails at
  once with `ErrEvalInProgress`, also while the first waits for the
  stop. The three methods take a context, so a handler passes
  `rc.Context()`; the other waiting methods still take none. Results
  and their children have no evaluate name. `ValueFormat.Hex` is still
  not applied by the engine. Not audited: limits on the size of an
  expression text (100,000 nested parentheses do not crash).
- **From T5.3, for T6.1.** `$error` is bound from `pseudoVars`
  (`step_ret.go`) like `$ret`: adding it there makes it evaluable.
- **From T5.3, for T6.3.** No frame id names a suspended generator's
  frame yet; `evalTargetOfGenerator` (`eval_bind.go`) is the scope of
  one and is reached only through `EvaluateInGeneratorForTest`. Give it
  a real entry point. The write-back is skipped when the generator is no
  longer suspended or its `ILIteratorInfo.Resumes` count changed.
- **From T5.3.** `internal/vm/eval_fortest.go` is gone;
  `tests/eval_harness_test.go` uses the inspection API. `cmd/bag3l`
  `TestLaunchCompileError` was flaky ("write |1: broken pipe": it wrote
  a command to a debugger that could already have ended); fixed in the
  test.
- **From the review of engine evaluation (fifth session).** One fresh
  agent read `eval.go`, `eval_bind.go` and the hunks of T5.3 line by
  line. Its three confirmed bugs were fixed before T5.4a started: a
  step that did not cancel an evaluation registered after it was asked
  for (from the request for a step until it is armed or refused, a new
  evaluation fails with `ErrNotStopped`; a step refused with
  `ErrReentrant` cancels nothing); the write-back into a generator that
  the expression resumed to the same `yield` (`ILIteratorInfo.Resumes`);
  `$ret` writable through an expression (a list-valued pseudo-variable
  is bound to a copy per evaluation, so `set $ret[0] = 99` succeeds and
  changes nothing). Left as they are: `Pause` also cancels an
  evaluation that still waits for the stop behind another function; a
  second call gets `ErrEvalInProgress` even when the first is about to
  fail as not stopped; a nil context panics.
- **From T5.4a, for T5.4b and T5.4c.** Spec 13, "Details fixed by the
  implementation", has the wire decisions (error kinds, limits,
  `setExpression` reading back, what `completions` offers). The client
  errors are `errors.Is`-able (`client.ErrEvalCompile` and the others);
  a compile error carries line and column in `RequestError.Variables`.
  A call of a function that returns nothing has no marker: it is a
  runtime error whose text contains "expected to return at least 1
  values", and `print` must match the text to present it specially.
  `ValueFormat.Hex` works (`format.hex`; `-x`). There is no request for
  a raw or untruncated string: the summary cuts strings at 200
  characters, also in the `clipboard` context, so `print -r` reads the
  full text through the children of the value (the "full text" field,
  spec 10.2). `completions` needs a stop and a `Session.Query`.
- **From T5.4b, for T5.4c and T7.** New in `cmds`: results `Printed`
  (kind `value`, a tree of `ValueNode`), `Assigned`, `TypeOf`,
  `DisplayAdded`, `Undisplayed`, the type `Display`;
  `Executor.Displays(ctx) ([]Display, error)` gives the display
  expressions at a stop (a failing one has `Error` set), and the front
  end shows them after every stop it shows (`linemode/notify.go`);
  `DefaultPrintDepth`, `PrintChildLimit`, `ErrNoSuchDisplay`. Text
  rendering is in `linemode/eval_render.go`; the JSON shapes are in
  `tests/debugger/testdata/eval_json`. Ctrl-C during an evaluation: the
  executor sends `pause`, waits up to 5 s for the evaluation to end and
  returns `context.Canceled`. `globals PKG` for another package is
  still `ErrNotAvailableYet`; `watch` and `catch` too (phase 6).
- **From T5.4c, for T7 and T8.1.** `cmds.Completer` is front-end
  independent: the TUI console can use it with `cmdlang.Complete` as
  line mode does. A lookup runs on a goroutine that is abandoned at the
  deadline (client writes do not honor a context). History is in memory
  only (T8.1 persists it). Spec 17, "Details fixed by the
  implementation", has the rest.
- **From T5.4c, open.** No SIGWINCH handling (the width is read at each
  prompt); wide (CJK) characters misalign the candidate list; bracketed
  paste is off; not run on macOS or Windows (they cross-build); a panic
  in a goroutine outside the front end, or SIGKILL, leaves the terminal
  raw if a prompt is up.
- **From T5.4a, open.** The handle table gains an entry for every
  `evaluate` that gives a fresh collection, with no cap until the next
  resume. Compiling a 64 KiB chain of `.name` steps takes 1 to 2.5 s
  and `pause` cannot cut a compile short. `objectSummary` calls
  `String()` of native objects (a `lib.Buffer` copies itself for a
  200-character summary). `tests` `TestDebugEvalStress` failed once in
  a full parallel run of the junior's and passed 300 times alone: watch
  for it. The evaluate response can be lost when `terminate` closes the
  connection first.
- **T5.4.** `CompileEval` reads only immutable data, so `completions` can
  call it without a safepoint. An expression that calls a function
  returning nothing fails at run time; present that case specially.
- **T6.1 (error breakpoints).** `OnError` also fires for errors injected
  by `SignalError` (`RuntimeError.Injected()`), and a coroutine blocked in
  a native call raises the native's cancellation error first: ignore both
  through the engine's `terminating` state.
- **T6.3 (generators).** `values.go` renders an iterator summary and no
  children; adding children is one more handle kind.
- **T6.4 (native breakpoints).** The breakpoint table already keeps the
  `FuncRef` of a function breakpoint and reports native ones as
  unverified ("not supported yet"). Native iterators advanced by `next` /
  `for` do not pass through the native-call hook.
- **T7.1 (TUI shell).** Import paths are `charm.land/bubbletea/v2`,
  `charm.land/lipgloss/v2`, `charm.land/bubbles/v2`; take current releases
  (S6.md sections 3.5 and 3.6). S6.md section 9.2 lists additions to
  T7.1–T7.6, T8.1 and E5; apply them. All debuggee text is sanitized
  before display (spec 16.4).
- **From T7.1a, for T7.1b and every TUI task.** Package
  `internal/debugger/tui`; its `doc.go` and doc comments are the
  reference. Modules: `bubbletea/v2` v2.2.0, `lipgloss/v2` v2.1.1,
  `bubbles/v2` v2.2.2 (in `go.mod` but not imported yet: `go mod tidy`
  drops it until something imports it), `x/ansi` v0.12.0; `go 1.26.0`.
  Keys: `Binding`, `KeyMap` (`DefaultKeyMap`, `DefaultBindings`,
  `NewKeyMap`, `Validate() []Conflict`), `KeyName(tea.Key)`,
  `KeyParser.Feed(key, pane) Match`, `Action` (`ID`, `Arg`, `Count`,
  `Group`, `MayDecline`), the `Act*` ids. Panes never see a key, only
  an `Action`; a pane declines one that `MayDecline` (that is how `n`
  is next match or step over). `Esc` is `ActCancel` in the map.
  Layout: `Arrange(name, w, h) *Screen` is stateless (focus, front tab
  and zoom are the root's); `Screen.Slots`, `Panes`, `Number`,
  `Cycle`, `Neighbor`, `Zoom`, `Tabs`; `PaneID` and the `Pane*` ids;
  `Compose(w, h, []Region, *Theme)` draws borders and titles, panes
  draw only content in `Slot.Content`. `Theme` has every role paint
  already (chrome, dim, match, error, stderr, keyword, string, ...), so
  pane tasks do not edit `theme.go`. `SanitizeText` is for one line
  (it removes newlines; a tab is four spaces); the shared code is
  `internal/debugger/sanitize.Text`, which `linemode.Sanitize` calls.
  Decided where the spec is silent: the `data` layout and the stacked
  forms of `il` and `data`; `il` on a minimal terminal shows
  Disassembly; inactive tabs shrink to a cut title, then the number.
  Open: no key-label formatter for the help overlay; no mouse
  hit-test helper (use `Slot.Rect` / `Content`, `Tab.X` / `W`);
  `Compose`, `Tabs`, `Neighbor`, `Zoom` geometry and `Paint` have no
  committed tests (T7.1b's golden frames cover them).
- **From T7.1b, for T7.1c and T7.2-T7.7.** `tui/doc.go` ("The
  application", "Panes"), `pane.go`, `env.go`, `messages.go` and
  `tuitest/doc.go` are the reference. A pane task rewrites its
  `pane_X.go` and keeps the constructor `NewXPane(env *Env)`
  (`DefaultPanes` calls it; nothing else changes); the placeholder's doc
  comment lists the actions and messages the real pane gets. Panes get
  the client's notifications themselves (`client.Stopped`,
  `StateChanged`, ..., already sanitized), `ResyncMsg` (read it all
  again), their own `ResponseMsg`, `CommandMsg` / `CommandResultMsg`,
  `EchoMsg`, `GotoMsg`. `Env`: `Session`, `Executor`, `Theme`, `Async`
  (dropped if the program ran), `Call` (never stale: breakpoints,
  watches, stdin), `Prompt`, `Flash`, `FlashError`, `Echo`, `Exec`,
  `Goto`, `Focus`. Test with `tuitest.New(t, tui.Config{Panes:
  tuitest.TitlePanes(tui.PaneX)}, w, h)` so that other panes stay
  title-only; `tuitest.Session` and `Executor` are the fakes
  (`Calls`, `Gate`, `Stop`, `Emit`, ...), `RequireGolden` the frames.
  Different from the plan and S6: the console line (prompt) is the
  root's, on the last row of the console slot (`prompt.go`): T7.3 adds
  history, Ctrl-r and completion there; the mode toggle already
  switches between the `default` and `il` layouts and the step
  granularity (T7.6 does not); `breakpoint.toggle`, `breakpoint.enable`
  and `view.exec_point` go to the focused pane, then to the code pane
  of the mode; `Session` has no `Subscribe` (`Config.Subscribe` is the
  seam, nil means the real session's); "F1 help" is not in the status
  bar yet (T7.1c). Open: `source FILE` (`RunScript`) is not run;
  output is not coalesced under a flood; the watchpoint slowdown
  notice is the console pane's; `Query` on the fake gives a nil
  `*client.Conn` unless `SetConn` is used.
- **From T7.1c, for T7.2-T7.7 and E5.** `help.go` (overlay generated
  from the key map, `KeyLabel`), `mouse.go`, `tuitest/program.go`. A
  pane that wants the mouse implements `MouseHandler`
  (`HandleMouse(PaneMouse) tea.Cmd`, content-relative cells, left click
  or wheel with `Delta` of `WheelLines`; see `pane.go`); the root does
  the hit test, the focus and the tabs. `Config.NoMouse` turns it off.
  `tuitest.NewProgram` runs the App in a real `tea.Program` (`Settle`,
  `WaitFor`, `WaitForText`, never sleeps); `Harness.Click` / `WheelUp` /
  `WheelDown`. No program entry point was needed: `App` is a
  `tea.Model` and alt screen and mouse mode are fields of its `View`,
  so T7.7 runs `tea.NewProgram(app).Run()` and reads
  `app.QuitResult()`. `teatest/v2` is a pseudo-version; `-update` is
  one flag shared with Bubble Tea's golden package. `Harness.Status()`
  cuts the "F1 help" hint. Open: the help does not follow a focus
  change while it is open; nothing was run in a real terminal (E5).
- **From the review of the TUI shell (seventh session).** One fresh
  agent read T7.1a and T7.1b line by line:
  `docs/debugger_notes/T7.1-review.md` has the findings and the
  decision on each. Task **T7.1d** carries the decisions out before the
  pane tasks start.
- **From T7.1d, for T7.2-T7.7.** Every decision of the review is
  carried out, except that a request still counts in `Outstanding`
  when its command is built (return every command `Env` makes). What a
  pane author must know, all documented in `pane.go` and in the
  placeholder's own doc comment: `AreaMsg{Visible, W, H}` tells one
  pane that it is shown or hidden (fetch only while visible and on
  becoming visible; a pane starts hidden at 0x0, and Console and Output
  can get H = 0); the order is `SetSize`, `SetFocused`, `AreaMsg`, and
  `ResyncMsg` comes before any size; read a stop's data on
  `client.Stopped` (a stop starts one epoch, at its `StateChanged`; a
  later `SelectionChanged` starts another); Ctrl-C at a stop cancels the
  `Async` requests, which answer `context.Canceled`;
  `Env.PromptWith(PromptMsg{Label, Initial, Submit, Cancel, Change})`;
  notifications arrive in batches but each pane still gets them one by
  one. Console line: the Console pane implements
  `LineHandler.HandleLine(Action, LineState) (*LineEdit, tea.Cmd)` for
  `ActLineHistoryPrev` / `Next` / `Search` and `ActLineComplete`
  (Command state only), answers later with `Env.EditLine`, and
  `CommandMsg.Typed` tells a typed line from `Env.Exec`. `Session` has
  `ErrorFilters`, `SetErrorFilters` and `Conn()`. The harness runs
  `tea.Sequence`, fails on a Bubble Tea message it does not know, and
  has `Harness.Clipboard` for OSC 52. For T7.7: call `App.Close()` when
  `Run` returns. Function keys do nothing in a one-shot prompt; Ctrl-C
  in Command pauses.
- **From T7.1e, for T7.2-T7.6.** `tui/scroller.go`: every pane holds a
  `*Scroller` (`NewScroller(ScrollerConfig{Env, Row, Text, Follow,
  NoHScroll})`), which has the navigation of spec 16.3 with counts, the
  search (literal, smart case, through the one-shot prompt, declines
  `n` when none is active), `ScrollBy` for the wheel, `SetRows`, `Grow`,
  `SetGutter`, `Cursor`, `SetCursor`, `EnsureVisible`, `Center`,
  `Visible`, `StatusHint`. Its doc comments are the reference. Not
  built: dropping rows at the head (T7.3b adds it for Output's ring).
- **Rules for the pane tasks (T7.2-T7.6), which run in parallel in one
  package.** A task edits only its own `pane_X.go`, new files whose
  names start with its pane's name (`source_*.go`, `console_*.go`, ...)
  and its own tests and golden frames. Every new package-level
  identifier starts with the pane's name (`sourceRow`, `stackItem`), so
  that two tasks cannot collide. A change that a shared file needs is
  reported, not made, unless the task's entry here says otherwise.
- **From T7.4, for T7.7 and E5.** The three list panes share
  `stack_list.go`. Selecting from a pane goes through `Env.Async` and
  clears the executor's view; Breakpoints declines `breakpoint.toggle`
  so that `b` reaches the code pane, toggles with Space and `B`, and
  Enter goes to Source (or Disassembly in IL mode for an address).
  Open: the fake session cannot make hit counts, unbound entries or a
  `Stack.Total` beyond the frames (the tests wrap it in `stackScript`);
  the Scroller draws the cursor row in reverse without the row's own
  attributes, so a dimmed native frame under the cursor is not dim.
- **From T7.3a, for T7.7 and E5.** The Console pane takes its text
  from `linemode/text.go` (`ResultText`, `StopText`, `FailureText`,
  `RemovedText`, `DisconnectedText`), so line mode and the TUI print
  the same. Stops are written from `client.Stopped` only, after their
  lookups (5 s deadline), with later rows queued behind them. `source
  FILE` runs each command through `Env.Exec`. Open, for T7.7 to
  settle in the shell: the root passes a nil result for `Stop`, so
  `finish` does not show `$ret`, and `pause` at a stop shows nothing;
  `Env` does not expose `Config.Prompt` (the echo uses
  `DefaultPrompt`); a script command that needs consent asks on the
  status bar, where spec 17 takes it as agreed; a program already
  stopped when the TUI attaches is not written to the console at the
  first `ResyncMsg`; the console re-seats its window by hand when its
  ring drops rows (use the scroller's head drop once T7.3b adds it).
- **From T7.2, for T7.7, T8.2 and E5.** The Source pane is
  `pane_source.go` and `source_*.go`; its doc comment lists the choices
  made where the spec is silent (gutter with breakpoint and arrow
  together, `b` with a count as a column, `p` / `w` on the first
  identifier of the line or the one at the count's column, the text
  loaded with `Env.Call`). New: `parser.Tokens(text) ([]Span, error)`
  (`internal/parser/tokens.go`), the lexer's exported entry point for
  highlighting. `gf` and `gd` flash "not implemented" (T8.2); inline
  values are not built (T8.2). Open: the pane does not call
  `Executor.SetView`, so `break N` and `list` in the console stay
  relative to the frame's file, not to a file being browsed; the fake
  session binds every breakpoint as asked (the tests wrap it).
- **From T7.5a, for T7.5b, T7.7 and E5.** `tree.go` (with
  `tree_nodes.go`, `tree_draw.go`): `NewTree(TreeConfig{Env, Pane,
  Load, PageSize})`, `TreeNode`, `TreeEntry`, `SetRoots`, `Clear`,
  `NextStop` (the baseline of changed values), `Abandon`, `SetNotice`,
  `Cursor`, `HandleResponse`; a pane embeds `*Tree` as it would a
  `Scroller`, and the doc comments are the guide. Helpers of the same
  package that T7.5b can use: `variablesLoad`, `variablesNode`,
  `variablesRef`, `treeErrorText`; `variables_debuggee_test.go` is a
  scripted DAP debuggee over `net.Pipe` for `Session.SetConn`. A
  changed value has `*` in a gutter cell and a bold value. The
  Variables pane leaves the IL Stack scope out (it is T7.5b's pane).
  Both the Variables pane (on `W`) and the Console can say the
  watchpoint slowdown notice: T7.7 keeps one.
- **From T7.3b, for T7.7 and E5.** The Output pane is `pane_output.go`
  and `output_log.go`: a ring of 10,000 rows, a line that has not ended
  drawn live below the last row while the pane follows the tail,
  stderr marked with `!` in the gutter, `i` sends `stdin TEXT` through
  `Env.Exec`. `Scroller.DropHead(k)` drops rows at the head and keeps
  the reader's view (the Console can use it in place of its own
  re-seating). For T7.7: deliver the launcher's pipe text to the App as
  `tui.NotificationMsg` holding `client.Output{Category: "stdout"}` or
  `"stderr"`; the pane needs nothing else. Open: neither `Env` nor the
  executor says whether the debugger launched the program, so `i` in
  attach mode fails only after the line is typed; the live row ignores
  the sideways scroll and the search.
- **From T7.5b, for T7.7 and E5.** Watch (`pane_watch.go`,
  `watch_*.go`) shows `Session.Watches`, which `display`, `undisplay`
  and `w` all change, and evaluates each with `Conn.Evaluate` in the
  watch context, one at a time, only while visible; while the program
  runs the rows stay, dim, under the title "Watch (stale)"; `e` on a
  root removes and adds the watch (it moves to the end). IL Stack
  (`pane_il_stack.go`, `il_stack_*.go`) reads the "IL Stack" scope:
  `idx role name value`, top first. Open: the Console also evaluates
  the displays at every stop, so with the Watch pane visible each
  expression runs twice per stop (T7.7 settles it); the tree has no
  `SetCursor` and no stale marker of its own; an evaluation cancelled
  by the client keeps running in the debuggee.
- **From T7.6, for T7.7 and E5.** The Disassembly pane is
  `pane_disasm.go` and `disasm_*.go`: it asks the executor for
  `disassemble *ADDR` (or a name, to browse) in one `Env.Async`, keeps
  one listing, and asks nothing while hidden. `b` / `B` change only
  instruction breakpoints at the cursor address. A browsed function, a
  `GotoMsg` with an address and a console `disassemble` stay until the
  next stop, selection change or `.`. Open: no key opens the browse
  prompt; the pane handles the action `DisasmActionBrowse`
  ("disasm.browse") and T7.7a binds it.
- **From T7.7a, for T7.7b, E5 and T8.** Every item of T7.7a is done.
  New: `Config.Launched` (T7.7b sets it for `bag3l debug`; without it
  `i` in Output is refused), `Env.PromptText`, `Env.Launched`,
  `Env.Visible(PaneID)`, `Env.ExecConfirmed`, `ResyncMsg.Stopped`;
  `CommandResultMsg.Result` is no longer nil for a stop or an exit;
  `tuitest.Prepare` / `Harness.Start`, `Session.Unbind`,
  `Session.SetStackTotal`. `gd` in Disassembly opens the browse prompt
  (spec 16.3 has the row). Open: the step keys call the session
  directly, so `o` shows no `$ret` (only the `finish` command does);
  `placeholder.go` is dead code; the Source pane does not tell the
  executor its view again after the root clears it while the program
  runs; the stop at the start can be written twice if the app
  subscribes while a stop is being fetched.
- **From T7.7b, for E5 and T8.** The TUI is the front end of
  `bag3l debug` and `bag3l attach` when stdin and stdout are terminals
  and none of `--no-tui`, `--exec` / `-x`, `--json` is given
  (`tui.Selection.UseTUI`; `cmd/bag3l/tui_session.go` `runTUI`). New:
  `client.Session.Reconnect`; the command `reconnect` (attach only,
  `CommandSpec.AttachOnly`, `cmds.Config.Reconnect`, also wired in
  line mode); key `R` (`ActRestart`) runs `restart` or `reconnect`
  once the session has ended and is refused while the program is
  alive; `tui.OutputSink` carries a launched debuggee's output to the
  Output pane; only the bridge's own `NotificationMsg` re-arms
  `listen`. Settled where the spec was silent, and written into spec
  4, 14, 15, 16.3, 16.4, 17, 17.1: `q` asks one question per mode; a
  SIGINT from outside is Ctrl-C; SIGTERM / SIGHUP exit 128+n with the
  terminal restored; SIGQUIT restores it and is re-raised; `--init`
  runs as `source FILE` after the first stop is fetched, and a failing
  command does not end the TUI. Open: on quit in launch mode the last
  frame flashes `EXITED 1  R restart`; after an exit Stack and
  Variables say "exited" (the session clears the stop); the panic
  path was checked by hand only; `source FILE` cannot take a path
  with `;` or `#`. The pty tests are `cmd/bag3l/tui_linux_test.go`.
- **From E5, for T8.** Report: `docs/debugger_notes/E5.md`; the driver
  and the samples are in `docs/debugger_notes/E5/` (its README says how
  to rerun and lists the traps of driving tmux). 91 rows: 80 work, 4
  broken, 2 unreliable, 3 untestable, 2 not run; no row differs between
  `extended-keys` off and on or between 120x40 and 80x24. Repaint after
  a stop on a 5,000-line file: median 15 ms, worst 35 ms. Broken: `gf`
  and `gd` in Source (T8.2), F1 and F5 (T7.8). Unreliable: `Ctrl-b`
  under tmux's prefix and `y` under tmux's default `set-clipboard`;
  spec 16.3 now says both. Left for T8, none against a spec sentence:
  O1 a key within 50 ms of `Esc` is read as an Alt chord; O2 at 120x40
  the execution line sits on the last row of Source (no lines of
  context below it); O6 in IL mode at 80x24 Source has 3 rows; O7
  stdout and stderr of a launched program can swap order in Output.
  No terminal emulator was on the machine, so what emulators do with
  `F10`, `F11`, `Ctrl-w` is still unknown.
- **From T7.8, for T8.** `Env.Prompt`, `Env.PromptWith` and `Env.Focus`
  now return nil: the request is recorded and the root applies it
  before the `Update` that made it returns (`App.applyRequests`), so
  keys typed ahead go to the prompt. This replaces "return every
  command `Env` makes" of T7.1d for these three; it still holds for
  `Async` and `Call`. `PromptMsg` and `FocusMsg` sent as messages
  still work. The status bar keeps the search indicator beside a hint
  (a pane's search hint must start with "/"). Open:
  `TestConsoleWritesEachStopOnceInARealProgram` (`tui`) fails about
  once in 500 runs, on the branch before T7.8 too; it is probably the
  double write of the start stop noted under T7.7a.
- **T4.1 (client).** `dapserver/daptest` has a DAP test client built on
  `dapwire`; it is the seed of the real client.
- **From T4.1a, for T4.1b and every user of `client.Conn`.** `Connect`
  returns after `initialized` and the version check, with the program
  not started: set breakpoints, then call `ConfigurationDone`. The
  consumer must drain `Events()` (in its own goroutine) or `Close`; the
  queue holds 65,536 events and overflow ends the connection as lost.
  After a loss the queued events are still delivered, then the channel
  closes. An end after `Close`, `Detach` or a `terminated` event is
  `ErrClosed`; anything else wraps `ErrConnectionLost`. `Terminate`
  leaves the connection open until the debuggee closes it. A cancelled
  request is not cancelled in the debuggee (no DAP `cancel`). To order
  a response against events compare `Seq`: both grow in wire order. A
  filler line of `Disassemble` has `Instruction == "invalid"`.
  `Config.Dial` is the seam for an in-memory transport in tests.
- **From T4.1b, for T4.3, T4.4, T5.4 and T7.** The step methods act on
  the selected coroutine and return when the request is answered: the
  count of `next N` and the wait for the next stop are the executor's
  job, through `Subscribe`. A stop publishes `StateChanged` at once and
  `Stopped` only after coroutines and stack are fetched; `Selection`
  and `Stack` are empty in between. Requests about a stop (scopes,
  variables, later evaluate) go through `Session.Query`, which answers
  `ErrStale` if the program ran meanwhile. A subscription is a buffered
  channel (16,384 by default); one that fills is closed with
  `ErrLagged` and must subscribe again. Breakpoint ids are the
  client's and stable; disabled breakpoints are left out of what is
  sent; hit counts are counted by the client from `hitBreakpointIds`;
  breakpoint commands work while disconnected and `Reattach` sends the
  list (this is what `restart` uses). `Stack` is the first page (up to
  10,000 frames). While the program runs the coroutine list is only
  what `thread` events said since the last stop. After the program
  exits the state stays `Exited` and a `Disconnected` notification
  still follows. Watches are stored, not evaluated (T5.4).
- **From the review of the client (fourth session).** One fresh agent
  read `internal/debugger/client` line by line after T4.1b; its five
  findings were fixed before T4.3a started (stale sets after
  `Reattach`, two spellings of one file, `Close` during `Reattach`, a
  hit missed when the stop outruns the answer to the set, `Start`
  during `Reattach`). What follows from the fixes: the file matching of
  the engine's `ResolveFile` now lives in the leaf package
  `internal/debugger/filematch` (`NewSet`, `Set.Match`), shared by the
  engine and the client; a stop can be published a second time as
  `StateChanged` with more `Breakpoints` (a late hit); `Reattach` can
  return `ErrSessionClosed` and then the conn stays the caller's to
  close; `Start` returns nil and leaves `NotStarted` if a `Reattach`
  intervened. Left open: `Reattach` to a program whose recorded paths
  differ does not re-key the entries of the list (T4.4 `restart` runs
  the same program, so it does not meet this).
- **From T4.3a, for T4.3b.** Add cases to `Executor.dispatch`
  (`executor.go`) and use `argsOf`, `needStop`, `selectedFrame`,
  `findFunction` and `await`. Delete `placeholder.go` and
  `TestPlaceholderCommands`. `print`, `set`, `whatis`, `display`,
  `undisplay`, `watch` and `catch` stay `ErrNotAvailableYet`.
- **From T4.3a, for T4.3c and T7.** The executor neither starts nor
  closes the session, and never prompts: a command that needs consent
  answers `ConfirmationNeeded` and the front end calls
  `ExecuteConfirmed`. A resuming command waits for the stop and returns
  it as a `Stop`; the same stop is also a `Stopped` notification, so
  print it once. Cancelling the context ends only the wait (the error
  is `context.Canceled`, the program still runs): the front end then
  executes `pause`, which may run while another command waits. `Stop`
  carries neither the function's arguments nor the source text: the
  text comes from `Session.SourceText`. Before the first stop a front
  end can `SetView` the main file. A wait whose subscription lagged
  ends with an error and is not resumed.
- **From T4.3a, for T4.4.** Implement `cmds.Launch`: `Restart(ctx)` must
  `Reattach` and `Start` (the executor then waits for the stop);
  `Signal(ctx, "SIGINT"|"SIGTERM")`; `Stdin(ctx, text)`. With a `Launch`
  set, `quit` kills without asking.
- **From T4.3a, small and open.** The `quit` help in `cmdlang` says it
  asks for confirmation in both modes (attach only, per spec 15);
  `cmdlang.Location.Col` is documented as a byte column while the
  debuggee counts UTF-16 units; `breakpoints` makes one
  `bag3l/functionAt` round trip per verified breakpoint. Spec 3's
  package table has no row for `cmds` (T8.3).
- **From T4.3b, for T4.3c and T7.** New results in `cmds/result.go`:
  `VariableList`, `SourceListing`, `Disassembly`, `SourceList`,
  `FunctionList`, `PackageList`, `Status`, `ModeSet`, `RunScript`,
  `Help`. Text in listings and values is raw debuggee text: sanitize it
  before display (spec 16.4). `Total` larger than the list means more
  exist. An empty line after `list` must run `list` with no argument
  (it continues); repeating `list LOC` shows the same page. There is no
  single-instruction request: for the stop line in IL mode run
  `disassemble` and take the instruction with `Current`; for the
  function's arguments on the stop line run `args`. `source FILE`
  answers `RunScript{File}` and the front end reads and runs the file.
  `layout` and `focus` answer `ErrTUIOnly`. `mode` needs its argument;
  `status` shows the mode.
- **From T4.3b, for T5.4.** `globals PKG` answers only for the package
  of the selected frame; another package is `ErrNotAvailableYet`,
  because DAP has no way to the globals of another package (evaluate,
  or a new request). The server marks parameters with the
  presentation-hint attributes `dapwire.AttrParam` (`bag3l.param`) and
  `dapwire.AttrExtraArg` (`bag3l.extraArg`); `args` relies on them
  (spec 13.5).
- **From T4.3c, for T4.4 and T4.5.** `linemode.New` subscribes at once:
  call it before `Session.Start`. `Run` never detaches or kills; the
  caller decides (attach detaches on `EndInput`). T4.4 feeds the child's
  pipes to `DebuggeeOutput("stdout" | "stderr", text)`, which tags
  `out|` / `err|` unless the output is a terminal. `RunScript` is for
  `--init`, `--exec` and `source`: a failing command without `-`
  returns `*ScriptError{Name, Line, Err}`, already printed (T4.5 maps
  it to status 3); scripts run confirmed, without echo or prompt; a
  `quit` inside ends the script and `Run` then returns `EndQuit`.
  T4.5 adds a JSON renderer beside the text one and a Config switch.
  Errors are printed to `Out` as `Error: ...` (one ordered stream).
  `attach` asks for forwarded output.
- **From T4.3c, for T5.4.** `display` expressions go after the stop at
  the marked spot in `linemode/notify.go` (`showStop`).
- **From T4.3c, for E3.** The entry stop of a program with globals is in
  `<init>` (`Entry, <init> () at main.b3:4`), not in `main`: check it
  against spec 8. A Ctrl-C within milliseconds of `continue` can find
  the session still "stopped": line mode prints "Interrupted" and does
  not pause; a second Ctrl-C does.
- **From T4.3c, for T7.** `cmds` has no exported way to make a `Stop`
  from a `Stopped` notification (line mode runs `frame` for it).
  `linemode.Sanitize` can move to a leaf package.
- **From T4.4, for T4.5.** Add `--exec` / `-x`, `--init`, `--json` in
  `addLineModeFlags` (both subcommands get them); `newLineSession` is
  where a renderer is chosen; run scripts in `runDebugCommand` around
  `sess.Start` / `AwaitStop`; add status 3 in `debugStatus`. Today the
  end of the input kills a live program and exits 0. The debuggee's
  output arrives on pipes, so its order against stops is not
  guaranteed: a golden transcript must not depend on it.
- **From T4.4, decided where the spec is silent** (in `launch/doc.go`
  and on `runDebugCommand`). Launch does not ask for `forwardOutput`
  (the pipes carry everything). The directory is the first of
  `$XDG_RUNTIME_DIR`, the OS temp dir and `/tmp` that is short enough
  for a socket path. `Pdeathsig` on Linux only; other Unix has only the
  stdin pipe; Windows is `ErrUnsupported`. A debugger killed with
  SIGKILL leaves its directory. Exit status: the program's code if it
  ended; 0 if the debugger ended a live program; 2 for a debuggee that
  ended before attach (a compile error); 128+n for a signal to the
  debugger.
- **From T4.4, open.** `quit` and `kill` make the debuggee print the
  VM's report ("terminated by the debugger" and a stack) on stderr, and
  whether "Program exited" shows after `quit` is a race. A `continue`
  of a program that waits on stdin blocks the line-mode loop until
  Ctrl-C (send `stdin` first); the TUI does not have that limit.
  "Error: continue: context canceled" is printed when SIGTERM ends a
  waiting command. A compile error is printed twice by `bag3l` itself.
  E7's grep will find `os.Getenv("XDG_RUNTIME_DIR")` in
  `launch/private_dir.go`.
- **From T4.5.** `--exec` / `-x`, `--init` and `--json` are on both
  subcommands (`cmd/bag3l/line_session.go`). The JSON schema is spec
  17.1; the renderer is `linemode/render_json.go`. Status 3 for a
  failing script command, 2 for an unreadable `--init`. The debuggee no
  longer reports `debugger.ErrTerminated` (no stack after `quit` /
  `kill`). `Launcher.Settle` reads what the pipes hold before a stop,
  an exit or a coroutine event is shown, so output comes before the
  notice that follows it. Not ordered: stdout against stderr between
  two stops. The harness drops the racy "coroutine 1 started" line. The
  spec 17 example runs with `args` in place of `print path`
  (`testdata/wc`): **T5.4 restores `print path` there.** The JSON tag of
  `cmds.Help.Command` is `topic`.
- **From E3 and its fixes.** `ProgramIndex.PlaceOf` gives a synthesized
  instruction the nearest earlier position of its function (frames use
  it; `LocationOf` and the stepping rules do not). `kill` returns when
  the connection has ended, not at the `exited` event. Breakpoint
  commands succeed after the program has exited. A resuming command in
  line mode is not ended by the first Ctrl-C until the program has left
  the stop. Step out identifies the caller's frame by depth, function,
  generator and slot base (the VM gives a frame no id): a native that
  swallows the error that unwound the caller and calls the same
  function again at the same place would be taken for it. Open, from
  E3.md section 6, for the user or later tasks: N1 (native iterator
  frames named by Go symbols, e.g. `lib.(*mapIter).Next-fm`), N8
  (`finish` ignores the selected frame), N12 (an absolute path that
  ends like two recorded paths is ambiguous; editors send absolute
  paths, so E6 will meet it), N2 / N4 (coroutine list details for
  T7.4). The harness lacks `-c` cases, waits between commands, Ctrl-C
  and DAP-level assertions (E3.md section 8).
- **From E2 (`docs/debugger_notes/E2.md`).** Fixed: a `variables` page
  larger than `MaxChildren` (10,000) was honored and could allocate
  gigabytes (`pageRange` now caps every page); more than 10,000
  breakpoints in one request are refused. Open, for the user: finding F3,
  attach denial by an idle unauthenticated peer (accepted for now and
  written into spec 5; a redesign only if non-loopback use beyond a
  trusted network is wanted). Open, small: SIGINT / SIGTERM do not end
  the process while a long safepoint function runs (now bounded by the
  breakpoint cap); informational items I1-I9 (no minimum token length,
  owner of the token file and of the socket's directory not checked, no
  TLS). **T4.1:** the client must treat a `busy` error as transient and
  retry with jitter. **T5.4:** `evaluate`, `completions` and
  expression-valued `setVariable` were not in E2's scope: audit the sizes
  and times a client controls there when it lands (E7 reruns the
  listener checks only).
- **E2.** The server already has fuzz tests for framing, pre-auth and the
  attached read loop, and the decisions in spec 5 "Details fixed by the
  implementation". It was merged on the strength of its tests and report,
  without a line-by-line review.
- **From T6.3.** Handle kind `hkGenerator` (`gen_values.go`); spec 12.2,
  "Details fixed by the implementation", has the decisions.
  `ErrGeneratorChanged` is the error of a write through a stale handle
  (the DAP server passes it on as any `setVariable` failure).
  `handleEntry.Gen` carries the generator to every handle reached from
  its locals. `buildFrameVars(pseudo, df, info)` is `frameVarSets`
  without the engine. `suspendedFrame(it)` gives a suspended generator's
  frame at the yield's ip (the saved ip is one past it, outside a loop
  body's block: `evalTargetOfGenerator` had that bug).
  `EvaluateInGeneratorForTest` stays (T5.3's tests read a value that
  `SetChildExpr` cannot return). **For T6.2a:** a local of a suspended
  generator is not a watch target the spec lists; refuse it.
- **From T6.4.** Spec 9.2, "Details fixed by the implementation", has the
  decisions. The breakpoint table owns the native-call hook
  (`nativeSites` in `native_bp.go`, `newBreakpointTable(setNativeHook)`);
  `Engine.onNativeCall` stops through `stopHere` like `OnBreak`.
  `Engine.NativeCallsForTest()` counts hook calls. A verified breakpoint
  can now have no `Sites`: `dapserver` `breakpointOf` leaves
  `instructionReference` out for it. End-to-end case
  `tests/debugger/testdata/nativebp`. Open: `bt` in a native called by a
  native shows the N1 Go-symbol names.
- **From T6.1a, for T6.1b.** `Engine.SetErrorFilters(...ErrorFilter)`
  replaces the set (no arguments: all off), `ErrorFilters()` reads it;
  `FilterRuntime` / `FilterUncaught` / `FilterThrow`, `String()` gives
  the DAP ids, `ParseErrorFilter(id)`, `ErrInvalidErrorFilter`. Both work
  in any state without a safepoint. `ClearBreakpoints` turns the filters
  off, so the existing detach hook already covers them. A stop has
  reason `StopException` and `Stopped.Error` / `StopInfo.Error`
  (`*ErrorInfo{Filter, Message, Recoverable, WillBeCaught}`; also from
  `CurrentStop()`), which is what `exceptionInfo` answers from; the
  raise-site stack is `Frames` of the stopped coroutine. `Message` is
  raw debuggee text. `$error` is evaluable (`$error.error` is the thrown
  value). Spec 9.4, "Details fixed by the implementation", has the rest.
  To do in T6.1b: `dapserver` sends no text or description with an
  exception stop yet; the `BreakpointKind` comment in `breakpoints.go`
  still says a later task adds the exception kinds.
- **From T6.1a, pre-existing and not fixed (for the user).** A defer that
  throws while another error unwinds loses its "defer threw error ...
  while handling error" text. `Terminate` at an error stop makes `Run`
  return the original error, not `ErrTerminated`, when no instruction
  runs afterwards in that coroutine.
- **From T6.1b, for T6.2b, T7 and E6.** `dapserver/exec_exception.go`
  has the two handlers; spec 13, "Details fixed by the implementation",
  has the wire decisions. Client: `Conn.SetExceptionBreakpoints`,
  `Conn.ExceptionInfo`; `client.ErrorFilter`, `DefaultErrorFilters`;
  `Session.ErrorFilters` / `SetErrorFilters`, the `ErrorFiltersChanged`
  notification, `StopInfo.Exception`. `cmds`: `catch` (`catch.go`),
  result `ErrorFilterList` (kind `filters`), `Stop.Error *StopError`,
  and `cmds.StopOf(client.StopInfo) Stop` (the exported way to make a
  `Stop` from a notification that T4.3c's note said was missing). The
  session file `session_filters.go` is the pattern for T6.2b's client
  state. Because the defaults are on, a test that runs a failing program
  to its end needs a second `continue`.
- **From T6.1b, open.** The console notice `coroutine "main" ended with
  an error` and the `err|` lines of the report can swap order under
  load, so no golden transcript ends with a fatal error. The comment at
  `scopes_vars.go:18` is stale. `str.repeat("x", -1)` crashes the
  debuggee with a Go panic (pre-existing, not filed).
- **From T6.2a, for T6.2b.** `data_bp.go`'s header comment is the
  reference; spec 9.5, "Details fixed by the implementation", has the
  decisions. `Engine.WatchTargetOfChild(h, name)` and
  `WatchTargetOfExpr(ctx, frame, text)` resolve a `WatchTarget` at a stop
  (`Kind`, `Description`, `Scope`, `IsZero`); a refusal is
  `*NotWatchableError{Reason}` (`errors.Is` `ErrNotWatchable`), which is
  the `dataId: null` case; a compile error stays `*compiler.EvalError`.
  The server must keep its own table from `dataId` strings to targets.
  `SetDataBreakpoints([]WatchTarget)` replaces under the spec 9 rules (a
  stale or zero target is listed unverified with a message);
  `AddDataBreakpoint`; delete, enable and clear are the existing calls.
  `BreakpointData` kind, `Breakpoint.Watch *WatchInfo`. A stop has reason
  `StopDataBreakpoint` and `Stopped.Data []DataChange{ID, Description,
  Old, New DataValue{Absent, Value, Type}}`. The event
  `WatchpointRemoved{Breakpoint, Reason}` is what the `breakpoint` event
  (reason `removed`) is sent for. `TrapForTest()`,
  `WatchComparisonsForTest()`. The engine has one writer of the trap bit
  (`setTrapLocked`, decided in `syncTrapLocked`).
- **From the review of data breakpoints (sixth session).** One fresh
  agent read `data_bp*.go` and the hunks of T6.2a line by line, and found
  no race and no trap-bit bug. Its two confirmed bugs were fixed before
  T6.2b started: a re-enabled frame watchpoint attaching to a later
  invocation's variable, and a stale unverified request pinning its
  location against a fresh target (a disabled watchpoint on a frame
  variable can be enabled only in the stop that disabled it; later it is
  removed with the event, reason "the program has run since the
  watchpoint was disabled"; a fresh target for the same variable takes
  over its id, flag and hits). Left as they are: after an evaluation
  or a set at a stop taken in the middle of an instruction (an error
  stop, an idle pause), a change that a native made before it failed or
  blocked is not reported; a change made by a native that drives a
  generator is reported some instructions late (at the next store or
  call in the body); a watchpoint on a lifted local goes dead silently
  when the declaration runs again and keeps the trap set (spec 9.5 says
  so now; a UI could say it); `Duration(0)` to `Int(0)` is "same" while
  the reverse is a change.
- **From T6.2b, for E4, T7 and E6.** The junior wrote the spec text
  itself (13.5, 14, 15, 17, 17.1). `dapserver/exec_data.go` has the two
  handlers and the `dataId` table (ids carry a per-run prefix; the last
  1,000 unused ids and every id of the last set are kept; a clean detach
  clears it). Old and new values travel in `bag3l/status.dataChanges`
  (`dapwire.DataChange`), since DAP's `stopped` has only text. Client:
  `Conn.DataBreakpointInfo`, `Conn.SetDataBreakpoints`, kind
  `DataBreakpoint`, `Session.AddDataBreakpoint`, `StopInfo.Changes`, the
  `WatchpointRemoved` notification. `cmds`: `watch` (`watch.go`), results
  `WatchpointAdded` (kind `watchpoint`), `Stop.Changes`,
  `WatchpointRemovedOf`, `ErrNotWatchable`. On `restart` and on a
  reattach to a new process watchpoints stay listed, unbound, until
  deleted. Line mode says once that the program is slowed when the first
  watchpoint becomes active (`linemode/notify.go`): the TUI needs its own
  notice. End-to-end cases `tests/debugger/testdata/watch` and
  `watch_json`. Open: a watchpoint stop after the last statement of a
  function shows the function's declaration line (the return instruction
  maps there); `breakpoints` prints an unbound entry as
  "(not bound MESSAGE)" without a colon.
- **From E4, for T7, E7 and the user.** Report: `docs/debugger_notes/E4.md`
  (the harness, scripts and throwaway diffs are in its appendices; the
  scratch copy is gone). One watchpoint on a global that never changes
  costs 3.04x (`fib`), 5.88x (`stores`) and 2.99x (`loops`, `GOGC=off`)
  over free running attached; the A/A control is within 0.2%. Not fixed,
  for the user to decide (section 7 of the report): two atomic counters
  that only `TrapsForTest` and `WatchComparisonsForTest` read, and the
  `trapSite` built for every instruction, are 17% to 31% of the added
  time; a watchpoint on a local of the running frame costs up to 13.8x
  (two frame views per comparison), so the TUI's notice (T7) should not
  say only "several times". For E7: attached and free running is 1.32x
  on an allocating program with the default collector on one CPU (1.03x
  on all CPUs, 1.00x with `GOGC=off`), which spec 18 did not expect. The
  S2 scripts have no global: E4 added `var watched = 0` and a
  `func main()`.
- **E4, E7.** Use E1's method (E1.md; the harness source is in its
  appendices, the scratch copy is gone): several code layouts per build,
  retired instructions as well as wall time, an A/A control. One build's
  wall time is not evidence: layout alone moves it by about 3%. E1
  measured commit `8219aac`; T5.2 and everything after it are not in its
  numbers.
- **From T8.1a, for T8.1b and T8.3.** Package
  `internal/debugger/config` (its `doc.go` and spec 14.1 are the
  reference; it imports `client` and `cmdlang`, never `tui`):
  `LoadDefault()`, `Load(path)`, `Parse(file, data)` give a `*Config`
  with `Keys []Binding`, `Colors map[string]Look`, `Layout`,
  `ErrorFilters`, `Startup`; every mistake is listed as
  `FILE:LINE: KEYS: msg` (`*config.Error`; `Pos.Errorf` makes one, so
  T8.1b's errors read alike; `Binding.KeyPos` / `ActionPos` are there
  for them). `keys` is a list of entries (group, panes, keys, action,
  arg, help, may_decline), so a path reads `keys[2].keys[0]`. An entry
  replaces the default bindings of the same (group, action, arg);
  `keys: []` unbinds. Action names, key syntax and `KeyMap.Validate`
  conflicts are **not** checked yet (T8.1b); `config.Groups()`,
  `Panes()`, `LayoutNames()`, `ColorRoles()` are copies of `tui`'s
  names with no test that they agree (T8.1b adds it). History:
  `LoadHistory(path)`, `History.Lines` / `Add` / `Err`, 1,000 entries,
  mode 0600; `linemode.Config.History` and `tui.Config.History` take
  it. `cmd/bag3l/user_config.go` has the wiring; `userCfg` is in scope
  in `runAttach` and `runDebugCommand` and is not yet passed into
  `tuiConfig`. Startup commands run before `--init` and not with
  `--exec` / `--json`; in the TUI they travel as one `tui.ScriptMsg`.
  An invalid file ends `attach` / `debug` with status 2 before the
  connection. Open: two debuggers that rewrite the history file can
  lose each other's newer lines.
- **From T8.2, for T8.1b and T8.3.** Files
  `internal/debugger/tui/source_extras_*.go`; spec 16.3, "Details
  fixed by the implementation", has the choices. `gf` uses the
  one-shot prompt and draws the matches in place of the file (own
  subsequence matcher; no Up / Down in the list: Enter opens the
  first). `gd` resolves the identifier that `p` / `w` take through
  `bag3l/functions`. Inline values: `tui.Config.InlineValues` (off by
  default), `Env.InlineValues()`, action `ActInlineValues`
  ("source.inline_values", key `v` in Source). `debugger.yaml` got
  its setting, `inline_values`, with T8.1b. Open: globals are not shown inline; `gd`
  does not follow an import alias that differs from the package name.
- **From E6, for T8.3, E7 and the user.** Report:
  `docs/debugger_notes/E6.md`; scripts and transcripts in
  `docs/debugger_notes/E6/` (`run.sh` fetches nvim-dap into a scratch
  directory). The bar is met: 710 frames of the replayed VS Code
  sequence and 497 frames of ten headless nvim-dap sessions validate
  against the DAP schema (`cmd/bag3l/dap_schema_test.go`,
  `TestDebuggeeAgainstTheDAPSchema`; the validator is
  `dapserver/daptest/dapschema`, the schema is vendored in its
  `testdata/`). VS Code itself was not run. Spec 13.6 is rewritten
  and no longer "to be verified" (the snippet needed
  `vim.filetype.add`). Not fixed, for the user to decide: F1 a program
  started with a relative path reports relative `Source.path`s, which
  nvim-dap cannot show (workarounds: an absolute path, or
  `sourceReferences = true`); F2 is N12 of E3 met by a real client,
  and a fix of F1 fixes it; F4 `:DapPause` after attaching to a
  running program offers no thread (the debuggee could send `thread`
  events at attach). The note "setExceptionBreakpoints unregistered"
  above is out of date.
- **From T8.1b, for T8.3.** `tui.Config.UserConfig *config.Config`;
  `tui.CheckUserConfig(cfg)` checks what `config` cannot (action
  names, key syntax, the pane of an action, `KeyMap.Validate`) and
  `cmd/bag3l`'s `loadUserConfig` runs both for `attach` and `debug`,
  line mode included (status 2). Files `tui/user_config_*.go`;
  `themeRoles` in `theme.go` is the one table of color roles.
  `NO_COLOR` drops the file's colors and keeps its attributes. The
  file's layout is only the start layout. Added after T8.2 merged: the
  top-level boolean `inline_values` (`config.Config.InlineValues`).
  Spec 14.1 has all of it. The pty helper of `cmd/bag3l` now waits
  for the terminal to drain after an exit (`atATerminal.drained`).
- **From T8.3, for E7.** The spec has a quick start at its top, a
  status line, a full package table (spec 3), and sections 20 and 21
  say what is done and what is open; `CLAUDE.md` has a "Debugger"
  part. Left as they are: `help globals` promises the globals of any
  package and `help quit` does not say that the confirmation is
  attach only (help strings; spec 15 says what happens). Not verified
  anywhere: terminal emulators (`F10`, `F11`, `Ctrl-w`), VS Code
  itself, macOS and Windows.
- **From E7, for the user.** Report: `docs/debugger_notes/E7.md`;
  harness, probes, coverage map and data in `docs/debugger_notes/E7/`
  (its README says how to rerun). Part A, the bar (no slowdown above
  2% without the flag): **not met** by E1's method (one CPU, default
  collector): `loops` +15.5%, `natcall` +30.6%, `gen` +12.4%; `fib`
  is 12.4% faster, and with `GOGC=off`, or with two or more CPUs,
  every script is faster than the baseline. A bisection puts the step
  at `3517a6f` (T7.7b, the TUI wired into `debug` and `attach`): the
  TUI's packages are linked into every `bag3l` process, their
  initializers allocate 64 KB more, and on one CPU the collector's
  mark phase goes from 4.4 ms to 10 ms (47% of the run with the write
  barrier on). The mechanism is read from the GC trace, not proved.
  Also: process start 1.1 ms to 1.8 ms, the CLI 11.0 MB to 19.9 MB,
  peak RSS of a one-shot compile +34% to +39%. Attached and running
  freely: 0.99x to 1.04x. Part B: `make test` green, no race in
  `fiber`, `vm`, `debugger`; the races E7 found in `cmd/bag3l`'s pty
  helper (added in this session) are fixed. Part C: E2's listener
  checks 155 pass, 0 fail. Part D: 58 claims of spec 1 and 19, 53
  covered, 1 partial, 4 gaps (no second host; no test that an
  environment variable, `debugger.yaml` or a script argument cannot
  turn the listener on: checked by grep and probe only). Spec 18 and
  the spec's status line say what E7 found.
- **T8.3.** `CLAUDE.md` already names the disassembler as the fourth place
  an opcode touches, and mentions `CompileEval` and `ParseEvalUnit`.

### How the first run went, and what to do differently

The first run was a single session of about ten hours. What it taught is
now written into the `go-tech-lead` and `go-dev-junior` agent definitions
(in the user's `~/.claude/agents/`, not in this repository), and the user
approved those changes. This section keeps the record, a summary of the
rules, and what is specific to this plan.

What happened:

- A junior took 30 to 100 minutes and 350k to 800k tokens per task, and
  produced two to four times as much test code as code. Much of that came
  from the tech lead's prompts asking for more than the task: mutation
  sweeps, timing studies per task, fuzz runs, long test lists.
- The tech lead's context grew by about 30k tokens per task and reached
  about 725k. Its largest parts were the juniors' final reports (about a
  quarter), the prompts written for them (about a fifth) and documents
  read in full (about a sixth). Three spike reports were read twice.
- Juniors were sometimes refused permission to write a report file
  ("Subagents should return findings as text"), and a usage limit cut some
  off mid-task.

What the agent definitions now say, in short:

- A prompt points at files and does not paste from them. It asks for the
  tests the task lists, plus tests for a risk the tech lead can name.
  Performance is left to the tasks that are about it (here, the E-tasks),
  and fuzzing to parsers and wire input.
- A junior's final message is at most about 40 lines.
- A task whose non-test code would pass about 1,000 lines is split.
- Each phase runs in a fresh session. What later tasks need is written
  into this file after each merge.
- The tech lead reads this file in full, and of the spec and the reports
  only the sections the session's tasks touch.
- A component that many later tasks build on is reviewed by a fresh agent
  before those tasks start.
- A junior refused permission to write a report returns it between `BEGIN`
  / `END` marker lines, and the tech lead saves it verbatim. An
  interrupted junior is resumed with a message, not replaced.
- Nothing a later task needs may live only in the scratch directory, which
  can be wiped between sessions.
- Two tasks extending one package in parallel each get a file-name prefix
  and list every hunk they change in shared files.
- For a docs-only merge (a spike or evaluation report), build and vet are
  enough; the full tests run at the next code merge.

Specific to this plan:

- The engine (T2.1, T2.2, T2.3, T2.5) had that independent review at the
  start of the second session, by two fresh agents (engine core and
  breakpoints; index and data view). What they confirmed was fixed
  before T2.4 and T2.6 started: a fatal stack overflow rendering an error
  and a collection that hold each other; `SetChild` on a NaN map key;
  `Terminate` not ending a program stuck in a defer (every call now
  injects the error again); `Pause` pre-empting the entry stop; `Pause`
  dropped during a resume. Two findings were left as they are:
  - Map entries whose names collide (keys cut at 200 characters, or
    equal previews): `SetChild` addresses the first. Known, commented in
    `setMapChild`.
  - Breakpoints set before the VM runs stay patched in the `*vm.Program`
    if the VM is never run: nothing but `OnExit` and `ClearBreakpoints`
    restores them. An embedder that abandons a launch must call
    `ClearBreakpoints` (T3.2).
- The DAP server (T3.1) had that review at the start of the third
  session, by one fresh agent. Fixed before T3.3 and T3.4 started:
  handlers running during and after the detach hooks; a detach hanging
  behind a long handler; `SendEvent` blocking on a client that does not
  read; `hitBreakpointIds` dropped; `terminate` after exit never closing
  the connection; attach hooks inside the pre-auth deadline; a window in
  the pause after a failed attempt. Left as documented: one idle
  unauthenticated connection holds the only slot for up to 10 s and can
  take it again at once, so a peer that can reach the port can keep a
  client from attaching (it learns nothing). Matters for non-loopback
  binds; E2 should weigh it.
- The full test command is `make test`.
- The file map in `docs/vm.md` conflicts on almost every merge: keep both
  rows.

---

## Phase 0 — Spikes

### - [x] S1 — Scheduler hold and exclusive execution

- **Deps:** none. **Parallel:** S2 S3 S4 S5 S6.
- **Spec:** 7.5, 11.2, 21 (first bullet).
- **Question:** Can the world be stopped and a debugger-owned evaluation run
  safely with the current `fiber.Scheduler` and `VM.co` handling?
- **Do:**
  1. Read `internal/fiber/scheduler.go`, `internal/vm/vm.go`
     (`newCoroutine`, `StartCoroutine`, `Block`, `Call`, `resume`),
     `internal/vm/coroutine.go`.
  2. Prototype `Scheduler.Hold()`, `Release()` and `RunExclusive(fn)` with
     the semantics of spec 7.5: while held no program fiber becomes active;
     fibers finishing a `Block` queue as ready and wait; `RunExclusive` runs
     `fn` as the only schedulable fiber, and `fn` itself may call `Block`.
  3. Prototype in `internal/vm` a function that, while a program coroutine
     is parked (simulate the park with a channel inside a native function
     called by a test script), runs a closure on a scratch coroutine: own
     stack and call stack, `m.co` saved and restored.
  4. Exercise, with tests in the worktree: a pure evaluation; one that calls
     `sleep`; one that starts a coroutine; one that fails with a runtime
     error; one that overflows the stack; cancelling a blocked evaluation;
     the case where every program coroutine is blocked when the hold is
     requested. Run them with `-race`.
- **Report must answer:** the exact scheduler API and its invariants; where
  `m.co` is read while a fiber is parked; whether `processInterrupt` /
  `pendingErr` need changes for cancellation; any deadlock or race found and
  how it was resolved; whether the scratch coroutine needs its own fiber.
- **Gate:** all seven scenarios pass under `-race` with a design that does
  not add work to the interpreter loop.

### - [x] S2 — Interpreter hooks at zero cost

- **Deps:** none. **Parallel:** S1 S3 S4 S5 S6.
- **Spec:** 7.1, 7.2, 18.
- **Question:** Can the trap bit and `OpBreak` be added without slowing a
  program that runs without the debugger?
- **Do:**
  1. Build the baseline CLI. Write two benchmark scripts in the scratch
     area: recursive `fib(32)` and a loop-heavy one (nested `for` with
     arithmetic and list indexing, ~2 s).
  2. Prototype: `VM.interrupt` as a bitmask with a sticky debug bit handled
     in `processInterrupt`; `OpBreak` in the enum, the loop and
     `computeMaxStack`; a `dbg` field that is nil. Try at least two ways of
     dispatching the original instruction from `case OpBreak` (re-dispatch
     with `goto` to a label before the `switch`; a helper executing a single
     instruction) and keep the one with the best codegen.
  3. Time both scripts with baseline and prototype binaries: 10 runs each,
     report min and median. Also time the prototype with the debug bit set
     and a no-op hook, to quantify the stepping cost.
- **Report must answer:** the chosen dispatch shape (code excerpt); the
  numbers; whether `processInterrupt` still inlines (`go build
  -gcflags=-m`).
- **Gate:** without the debugger, median times are within run-to-run noise
  of the baseline (state the noise you measured; a slowdown above 2% on
  either script fails the gate).

### - [x] S3 — Compiling an expression in a frame's scope

- **Deps:** none. **Parallel:** S1 S2 S4 S5 S6.
- **Spec:** 11.1, 11.2, 21 (second bullet).
- **Question:** How does `compiler.CompileEval` produce a closure whose free
  variables are captures bound to an existing frame, and that can reach the
  frame package's globals, functions and imports?
- **Do:**
  1. Read `internal/compiler/package.go`, `internal/ast/context.go`
     (`FindSymbol`), `internal/ast/func_base.go`, `internal/symbol`,
     `internal/scope`, `internal/parser/parser.lox`.
  2. Determine how to parse a bare expression (existing entry point, a
     wrapper such as `return <expr>`, or a new grammar start rule).
  3. Prototype end to end for one case: given a compiled program, a function
     and an ip in it, compile `x + len(ys) + g` where `x` is a non-lifted
     local, `ys` a lifted local and `g` a package global, plus a call to a
     package function and to an imported package function. Run the result
     with `VM.Call` from a native test function and check the value.
  4. Try both linking strategies of the spec (synthetic eval package
     aliasing globals; appending literals to the frame's own package) far
     enough to compare them.
- **Report must answer:** the parse approach; which linking strategy and
  why; what symbol information must be kept per package and per function
  for it to work (feeds T1.2, T1.3); how assignment to a captured frame
  variable compiles; how pseudo-variables `$ret` / `$error` can be injected;
  how compile errors surface (the default `ConsoleErrLogger` prints to
  stderr, which is wrong here).
- **Gate:** the prototype evaluates the test expression correctly, reads and
  writes all three variable kinds, and needs no change to how ordinary
  programs are compiled beyond retaining symbol tables.

### - [x] S4 — AST survey for debug information

- **Deps:** none. **Parallel:** S1 S2 S3 S5 S6.
- **Spec:** 6.1, 6.2, 6.3.
- **Question:** Where exactly must the compiler record statement starts,
  variable scopes and synthesized functions?
- **Do:** read every file in `internal/ast` and produce, without changing
  code:
  1. the list of AST node types that are statements, with the file and the
     place in each Emit pass where `MarkStmt` belongs (include loop headers:
     which instruction should a step stop on for each iteration of `for` and
     `while`?);
  2. every call site of `Func.NewLocal`, `NewParam`, `NewCapture`,
     classified as user-named or compiler temporary;
  3. every place the compiler synthesizes a function or rewrites the tree
     (`Func.RunPass` Rewrite for generators, `defer`, pipelines, exec
     expressions, format strings, package main/init), with the `kind` each
     should get and how its captures map back to user variables;
  4. confirmation or refutation of "local slots are never reused within a
     function";
  5. what `token.Pos` column and end-position information is actually
     available on nodes (is there an end position at all?);
  6. how file names are recorded (`pos.Filename`: absolute, relative to
     what?).
- **Gate:** none of the findings invalidate spec section 6. If slots are
  reused, or statements cannot be identified, stop.

### - [x] S5 — `go-dap` evaluation

- **Deps:** none. **Parallel:** any.
- **Spec:** 5, 13.
- **Question:** Does `github.com/google/go-dap` fit, or do we need our own
  message types?
- **Do:** in a scratch module (not the repo's `go.mod`), write a server and
  a client over `net.Pipe` that exchange: `initialize`; `attach` with custom
  arguments (`token`, `stopOnEntry`); a custom request `bag3l/status` with a
  custom response body; a `stopped` event; `disassemble`;
  `setInstructionBreakpoints`; `dataBreakpointInfo`. Check how unknown
  commands decode, whether message size can be bounded before the body is
  read (pre-auth 64 KiB limit, 16 MiB overall), and the module's
  dependency footprint and Go version requirement against `go 1.24`.
- **Report must answer:** use it as is, use it with a custom codec for
  custom requests and size limits, or write our own types (estimate the
  size).
- **Gate:** any of the three outcomes is acceptable; the report picks one.
  T3.1 follows the pick.

### - [x] S6 — Bubble Tea feasibility

- **Deps:** none. **Parallel:** any.
- **Spec:** 16.
- **Question:** Can Bubble Tea deliver the layout and input model of spec
  16, and how should the TUI be structured and tested?
- **Do:** in a scratch module, prototype with static fake data: the default
  layout of spec 16.1 with resize handling; pane focus (`Tab`,
  `Ctrl-w h/j/k/l`); multi-key chords (`gg`, `]c`, count prefixes such as
  `12G`); function keys including `Shift-F11`; Normal/Command input states
  with a text input; a 5,000-line scrolling source view with a gutter; an
  expandable tree; mouse click and wheel; one `teatest` golden test. Run it
  inside `tmux` and note which keys do not arrive.
- **Report must answer:** Bubble Tea major version to use and why; the pane
  interface (methods, messages) recommended for T7.1; how to keep rendering
  fast for large sources; which key bindings of spec 16.3 are unreliable in
  common terminals and what to substitute; the `teatest` approach.
- **Gate:** the layout, chords and input states work. Unreliable individual
  keys are not a failure: list replacements.

---

## Phase 1 — Debug info and VM hooks

Two chains run in parallel: compiler side `T1.1 → T1.2 → T1.3`, VM side
`T1.4 → T1.5 → T1.6 → T1.7`. `T1.8` is independent. Merge conflicts in
`internal/vm/vm.go` between the chains are expected and are the tech lead's
to resolve.

### - [x] T1.1 — Position table with columns and statement starts

- **Deps:** S4. **Parallel:** T1.4, T1.8.
- **Spec:** 6.1.
- **Do:** extend `vm.Location` with `col` and `stmt`; add
  `Emitter.MarkStmt(pos)`; call it from every statement node listed in the
  S4 report; append a location entry when file, line or `stmt` changes;
  replace the linear scan in `getLocation` with binary search. Add exported
  read access needed by later tasks: `(*Fn).Locations()` returning a copy of
  the table as an exported struct (`IP, File, Line, Col, Stmt`).
- **Tests:** for each statement kind, compile a snippet and assert the set
  of `(line, col)` statement starts; a one-line lambda inside a pipeline
  yields two statement starts on the same line in two functions; existing
  stack-trace tests still pass; `getLocation` boundary cases (ip before
  first entry, after last).
- **Also:** remove the `getLocation` linear-scan item from "Bugs and quirks"
  in `docs/vm.md`.

### - [x] T1.2 — Function debug table

- **Deps:** T1.1, S3, S4. **Parallel:** T1.4–T1.8.
- **Spec:** 6.2.
- **Do:** record per `Fn`: `kind`, `declPos`, `endPos` (if S4 found no end
  position, record the position of the last emitted instruction and say so
  in a comment), `parent`, `params`, `locals` with scope ip ranges,
  `captures` with `origin`. Emit through new `Emitter` methods called from
  `internal/ast`. Export read-only accessors on `*Fn` (`DebugInfo()`
  returning an exported struct).
- **Tests:** params and locals of a plain function; block-scoped locals have
  disjoint ranges; a local's range starts after its initialization; lifted
  flags; closure captures by name; a generator's iterator body is
  `iterBody` with the user function as parent and its captured parameters
  marked with `origin`; `defer` thunk likewise; compiler temporaries have no
  name.

### - [x] T1.3 — Package debug table and source retention

- **Deps:** T1.2. **Parallel:** T1.4–T1.8.
- **Spec:** 6.3.
- **Do:** record per `CompiledPackage`: named globals, function name →
  literal index, import name → dep index, and the source file list with
  SHA-256. Add `Compiler.SetRetainSources(bool)`; when set, keep each file's
  text (including `<inline>`). Whatever extra symbol information the S3
  report requires for `CompileEval` is recorded here too. Export read-only
  accessors.
- **Tests:** globals, functions and imports of a two-package program;
  sources present with text only when retention is on; hash matches the
  file; `-c` style in-memory program.

### - [x] T1.4 — Trap flag and `Debugger` hook interface

- **Deps:** S2. **Parallel:** T1.1–T1.3, T1.8.
- **Spec:** 7.1, 7.3.
- **Do:** following the S2 report, turn `VM.interrupt` into a bitmask
  (`intrError`, `intrDebug`); add the `vm.Debugger` interface of spec 7.3
  and `VM.SetDebugger`; add `VM.SetDebugTrap(bool)` (atomic, callable from
  any goroutine); call `OnTrap` before the instruction when the debug bit is
  set; call `OnCoroutineStart` / `OnCoroutineExit` / `OnExit`. `SignalError`
  behavior must be unchanged.
- **Tests** (in `internal/vm` or `tests/`, using a recording fake
  `Debugger`): `OnTrap` fires once per instruction while the bit is set and
  never when clear; clearing it from inside the hook stops the calls;
  `SignalError` still interrupts a running and a blocked program with the
  debug bit both set and clear; coroutine start/exit and exit callbacks
  fire with the right ids and errors.

### - [x] T1.5 — `OpBreak`

- **Deps:** T1.4. **Parallel:** T1.1–T1.3, T1.8.
- **Spec:** 7.2.
- **Do:** add `OpBreak` (enum, loop, `computeMaxStack` panics on it) using
  the dispatch shape chosen in S2. Add `(*Fn).PatchBreak(ip) Instr` /
  `(*Fn).RestoreInstr(ip, Instr)` and `(*Fn).Instrs()` (copy; exported
  `Instr` accessors `Op()`, `Op1()`, `Op2()`).
- **Tests:** a patched instruction calls `OnBreak` and then executes the
  original with identical program results; patch on the first instruction
  (`OpInitCallFrame`), on a jump, on a call, on `OpRet`, inside a generator
  body and inside a `try`; restoring removes the hook; the whole suite
  passes with `-tags bag3ldebug`.

### - [x] T1.6 — Error and native-call hooks

- **Deps:** T1.5. **Parallel:** T1.1–T1.3, T1.8.
- **Spec:** 7.3, 9.4 (first two bullets).
- **Do:** call `OnError` from `wrapRuntimeError` when it first captures a
  stack; call `OnNativeCall` from `callExtFn` behind a nil check plus an
  engine-controlled flag (`VM.SetNativeCallHook(bool)`). Add
  `VM.DebugWillCatch(err *RuntimeError) bool`: scans the current
  coroutine's frames for an active `tryCatch`, false for non-recoverable
  errors.
- **Tests:** `OnError` fires exactly once per raised error (not on
  re-wraps) for: `throw`, divide by zero, nil call, an error returned by a
  native function; at the time of the call the failing frame is still on
  the call stack with its locals; `DebugWillCatch` for caught, uncaught and
  runtime errors, including a throw inside a callback invoked by a native
  function inside a `try`.

### - [x] T1.7 — Inspection API

- **Deps:** T1.2, T1.6. **Parallel:** T1.3, T1.8.
- **Spec:** 7.4.
- **Do:** new file `internal/vm/debug.go`. Record `hostStack` / `hostSp` on
  the frame pushed by `resumeILIterator`. Export, documented as valid only
  while the world is stopped: coroutine enumeration (id, state, blocking
  native function); frame enumeration per coroutine with the fields of spec
  7.4; slot read/write for args, locals and temporaries resolved against the
  correct backing array; `ValueRef` read/write; package globals read/write;
  `ILIterator` state, saved ip, locals and captures.
- **Tests** (stop the program from a fake `Debugger` hook and inspect):
  args/locals/temporaries of a three-deep call stack; extra arguments beyond
  declared parameters; a frame **below** a running generator frame reads its
  own locals correctly; a suspended generator's locals; lifted variables
  through boxes; writes are observed by the program after resume; a
  coroutine blocked in `sleep` is reported as blocked with the native
  function's name.

### - [x] T1.8 — Scheduler hold and exclusive execution

- **Deps:** S1. **Parallel:** all of phase 1.
- **Spec:** 7.5.
- **Do:** implement in `internal/fiber` the API the S1 report settled on
  (`Hold`, `Release`, `RunExclusive` or its replacement), with doc comments
  stating the invariants.
- **Tests** (`internal/fiber`, with `-race`): held scheduler does not
  dispatch ready fibers; a fiber finishing `Block` while held resumes only
  after `Release`; `RunExclusive` runs while held, may `Block`, and nothing
  else is dispatched meanwhile; `Hold` when no fiber is active returns
  immediately; `Release` without `Hold` panics or is a documented no-op
  (pick per S1); existing scheduler tests pass.

### - [x] T1.9 — Disassembler

- **Deps:** T1.5, T1.3. **Parallel:** T1.7, T1.8.
- **Spec:** 13.3 ("Instruction addresses" and the paragraph after it), 16.1
  (IL mockup).
- **Do:** in `internal/vm`, `Disassemble(fn *Fn, from, count int) []DisasmLine`
  with mnemonic, decoded operands, and symbolic comment (variable names from
  the debug table, literal values, jump targets, call `narg`/`nret`/`expand`,
  binary operator names). Takes an optional "original instruction" lookup
  so patched sites print the original. Add the 64-bit address
  encode/decode helpers.
- **Tests:** golden disassembly of a small function covering every operand
  shape in `docs/vm.md` "Instruction format"; address round-trip at field
  limits; a patched instruction prints as the original.

### - [x] E1 — Phase 1 performance and size check

- **Deps:** T1.1–T1.9.
- **Spec:** 18.
- **Do:** with the S2 scripts, time baseline vs current (10 runs, min and
  median). Measure compile time and peak RSS for the largest `.b3` program
  in the repo (or a generated 5,000-line one) before and after, to quantify
  always-on debug info.
- **Bar:** no slowdown above 2% without the debugger. Debug-info overhead
  is reported, not gated; if compile time grows by more than 20% say so
  prominently so the user can reconsider "always emitted".

---

## Phase 2 — Engine (`internal/debugger`)

The engine has no network and no DAP types. Its API is Go calls plus an
event channel/callback. All engine tests compile snippets with
`internal/btesting` and drive the engine in-process.

### - [x] T2.1 — Engine core: stop, resume, safepoints

- **Deps:** T1.4, T1.7, T1.8. **Parallel:** T2.2, T4.2.
- **Spec:** 7.5, 8 (pause, entry, exit rows and bullets), 14 is not needed.
- **Do:** `debugger.Engine` created with a `Config` struct (VM, program,
  wait-for-start flag). Implements `vm.Debugger`. Provides: `Start()` /
  wait-until-configured gate before the first instruction; stop protocol
  (park the active fiber in the hook, hold the scheduler, emit a `Stopped`
  event with reason and coroutine id); `Continue()`; `Pause()` including the
  all-blocked case; `AtSafepoint(func())` used by every state mutation;
  `Exited` / `Terminated` events; `Terminate()` through `SignalError`. Also a
  small test harness package `internal/debugger/dbgtest` (run a snippet
  under an engine, wait for the next event with a timeout).
- **Tests:** stop at entry then continue to exit; pause a busy loop; pause
  while the only coroutine sleeps; safepoint runs while running and while
  stopped; continue after the program exited is an error; terminate while
  stopped and while running; no goroutine leak after exit (`-race`).

### - [x] T2.2 — Program index

- **Deps:** T1.3, T1.9. **Parallel:** T2.1, T4.2.
- **Spec:** 9.1 (binding and file matching), 9.2 (names), 13.3 (addresses).
- **Do:** pure lookup structure built from a `*vm.Program`: file →
  statement starts (line, col, fn, ip) sorted; file resolution by exact path
  then unique path-suffix; `ResolveLine(file, line, col)` implementing the
  binding rules including "next line with a statement"; candidates on a line
  (for `breakpointLocations`); function lookup by `f` / `pkg.f` including
  builtins; address ↔ `(fn, ip)`; function containing an address or a
  source position; function listing with filter.
- **Tests:** each binding rule of spec 9.1 including inline lambda columns,
  ambiguous suffix error, unknown file; function names across packages and
  builtins; address lookups.

### - [x] T2.3 — Source, function and instruction breakpoints

- **Deps:** T2.1, T2.2, T1.5. **Parallel:** T2.5.
- **Spec:** 9 (intro), 9.1, 9.2 (Bag3l functions only), 9.3.
- **Do:** breakpoint table with stable ids, enabled flag, hit count,
  verified flag and bound location. Set/replace per source file (DAP-style
  "replace all breakpoints of this file"), set function breakpoints, set
  instruction breakpoints. Patch and unpatch at safepoints; several
  breakpoints on one `(fn, ip)` share one patch. `OnBreak` emits `Stopped`
  with the ids hit. Removing everything restores every instruction.
- **Tests:** hit a line breakpoint in a function, in a loop (hit count), in
  a lambda via column, in a generator body, in a second coroutine; function
  breakpoint stops after parameter padding with parameters readable;
  instruction breakpoint; disable/enable; set while running; two
  breakpoints at one location; clearing restores the original instruction.

### - [x] T2.4 — Stepping

- **Deps:** T2.3. **Parallel:** T2.5, T2.6.
- **Spec:** 8 (whole section).
- **Do:** step into / over / out at `statement`, `line` and `instruction`
  granularity for a given coroutine, as a state machine driven by `OnTrap`.
  The debug trap bit is set only while a step, pause or safepoint is
  pending. Capture return values at `OpRet` for step-out (`$ret`).
- **Tests:** one test per row of the table in spec 8 and per bullet under
  "Details": native callback (`map` with a lambda) for step-into vs
  step-over; generator header for step-into vs step-over; recursion
  (step-over stays at the same depth); a breakpoint in another coroutine
  cancels the step; step-out of the coroutine's last frame; `$ret` values
  for single and multiple returns; statement vs line granularity on a line
  with two statements; stepping from a breakpoint does not re-hit it.

### - [x] T2.5 — Scopes, variables and handles

- **Deps:** T2.1, T1.7. **Parallel:** T2.3, T2.4, T2.6.
- **Spec:** 10.1, 10.2, 10.3 (without expression parsing: this task's
  setter takes a `vm.Value`).
- **Do:** handle table invalidated on resume; `Frames(coroutine, start,
  count)` with user-facing frame names (wrapper frames named after the user
  function); `Scopes(frame)`; `Children(handle, start, count)` for scopes,
  lists, maps, closures, errors; value summaries and type names per spec
  10.2; `evaluateName` construction; `SetChild(handle, name, value)` for
  every assignable kind with the refusals of spec 10.3.
- **Tests:** each scope's contents at a stop inside nested blocks (a local
  not yet initialized is absent); wrapper frames merge origin captures into
  Locals; extra args as `args[N]`; paging of a 1,000-element list; map with
  non-string keys; cyclic list expands lazily; string truncation; each
  setter kind and each refusal; handles from before a resume are rejected.

### - [x] T2.6 — Coroutines

- **Deps:** T2.1, T1.7. **Parallel:** T2.4, T2.5.
- **Spec:** 12.1.
- **Do:** coroutine list with id, name, state, blocked-in function, entry
  function and top location; `CoroutineStarted` / `CoroutineExited` events;
  frames and scopes of non-running coroutines through the T2.5 API.
- **Tests:** three coroutines in running, ready and blocked states at a
  breakpoint; names; exit with an error carries the message; inspecting
  locals of a blocked coroutine.

---

## Phase 3 — DAP server and flags

### - [x] T3.1 — Listener, authentication, session lifecycle

- **Deps:** S5, T2.1. **Parallel:** T2.3–T2.6, T4.2.
- **Spec:** 4 (`ADDR` forms, startup line), 5, 13.1, 13.2.
- **Go module change:** add the DAP dependency chosen by S5 (if any).
- **Do:** `internal/debugger/dapserver`. `Config` struct (engine, address,
  token or token file, stderr writer). Address parsing with the loopback
  rules; token generation / token-file reading with the permission check;
  framing with the two size limits; pre-auth state machine; `initialize`
  with the capabilities of spec 13.2; `attach` / `launch` argument
  decoding; `initialized` event; `configurationDone`; single-client rule;
  `disconnect` / `terminate` / connection-loss semantics; a request
  dispatcher that later tasks register handlers with (one file per handler
  group); every unregistered command gets an error response.
- **Tests** (client over `net.Pipe` or loopback): each `ADDR` form resolves
  to the documented bind address; wrong token closes; request before
  attach closes; oversized pre-auth message closes; second client refused;
  the three disconnect behaviors; re-attach after disconnect; unix socket
  mode `0600`; token file readable by group is refused.

### - [x] T3.2 — Debuggee CLI flags

- **Deps:** T3.1. **Parallel:** T3.3, T3.4.
- **Spec:** 4 ("Debuggee flags"), 5 (first bullet), 6.3 (source retention).
- **Do:** in `cmd/bag3l`: `--debug-listen`, `--debug-nowait`,
  `--debug-token-file` as system flags with the documented validation; when
  enabled, set `RetainSources`, create the engine and server, print the
  startup line, wait for `configurationDone` unless `--debug-nowait`. When
  absent, none of this code runs and no debugger packages are initialized
  beyond being linked.
- **Tests** (run the built binary as a subprocess): without the flag the
  process has no listening socket (connect to a would-be port fails; on
  Linux also check `/proc/<pid>/net` or `ss` if available); with
  `--debug-listen=0` the startup line appears and the program does not run
  until a client attaches and configures; `--debug-nowait` runs
  immediately; flag validation errors.

### - [x] T3.3 — Execution and inspection requests

- **Deps:** T3.1, T2.3, T2.4, T2.5, T2.6. **Parallel:** T3.2, T3.4.
- **Spec:** 13.3 (rows: `setBreakpoints`, `setFunctionBreakpoints`,
  `setInstructionBreakpoints`, `threads`, `stackTrace`, `scopes`,
  `variables`, `setVariable` with literal values only for now, `continue`,
  `next`, `stepIn`, `stepOut`, `pause`), 13.4.
- **Do:** handlers mapping these requests and the engine's events onto DAP.
  `setVariable` accepts only literals (nil, bool, int, float, quoted
  string) until T5.4.
- **Tests:** a scripted DAP session per request against sample programs,
  asserting response bodies and the event sequence (`stopped`, `continued`,
  `thread`, `exited`, `terminated`).

### - [x] T3.4 — Code, source and custom requests; output forwarding

- **Deps:** T3.1, T2.2, T1.9. **Parallel:** T3.2, T3.3.
- **Spec:** 13.1 (`forwardOutput`, `sourceReferences`), 13.3
  (`breakpointLocations`, `disassemble`, `source`, `loadedSources`), 13.5.
- **Do:** those handlers; the five `bag3l/*` requests; output forwarding by
  wrapping the VM's stdout writer (`lib/io`) and the VM error logger when
  the client asked for it. First find out how stderr-bound output is
  produced in `lib/` and state in the task report what is and is not
  forwarded.
- **Tests:** disassemble around a function boundary yields filler
  instructions; source by reference and by path; checksums; each custom
  request; `print` output arrives as `output` events and still reaches the
  real stdout.

### - [x] E2 — Security evaluation

- **Deps:** T3.1–T3.4.
- **Spec:** 1 (second goal), 4, 5.
- **Do:** audit the merged code and test against the built binary: every
  code path that opens a listener and what guards it; no environment
  variable or script-reachable function enables debugging (`grep` for
  `os.Getenv`, and for references to the debugger packages from `lib/`);
  bind addresses for each `ADDR` form using `ss -ltn`; token handling
  (constant-time compare, not logged when read from a file, file modes);
  behavior under malformed frames, huge `Content-Length`, slow-loris
  pre-auth connections; what an unauthenticated peer can learn.
- **Bar:** no way to reach the API without the flag and the token. Any
  finding is fixed (small) or reported (structural) before phase 4 ships.

---

## Phase 4 — Line-mode client

### - [x] T4.1 — DAP client and session model

- **Deps:** T3.3, T3.4. **Parallel:** T4.2.
- **Spec:** 14 (session model, sources, current context, mode, running
  state).
- **Do:** `internal/debugger/client`: connection, request/response
  correlation with contexts, event stream; `Session` holding threads,
  selected coroutine/frame, breakpoints (client-side list that is re-sent
  per file), watch expressions, source cache by checksum, mode, run state;
  refresh on `stopped`, invalidation on resume; protocol-version check via
  `bag3l/status`. Front ends observe the session through a subscription
  API (no UI imports).
- **Tests:** against a real in-process engine+server: attach, stop,
  selection defaults (top Bag3l frame, skipping native frames), frame
  selection, breakpoint bookkeeping across files, stale responses after a
  resume are dropped, connection loss is reported.
- **Split (fourth session, for size).** Each part goes through the whole
  per-task loop, in order:
  - [x] **T4.1a — connection.** `client.Conn`: dial (tcp / unix), the
    authentication and attach handshake of spec 13.1, request / response
    correlation with contexts, the event stream, `busy` retried with
    jitter, the protocol-version check through `bag3l/status`, typed
    wrappers for the requests the server registers, connection loss.
    Tests: attach, a request cancelled by its context, `busy` retry,
    version mismatch, connection loss is reported.
  - [x] **T4.1b — session model.** `client.Session` on top of `Conn`:
    everything else in "Do", and the remaining tests.

### - [x] T4.2 — Command language

- **Deps:** none. **Parallel:** anything.
- **Spec:** 15 (whole section).
- **Do:** `internal/debugger/cmdlang`: a command table (name, short form,
  argument grammar, help text, flags such as `print -d N -x -r`), parsing of
  a line into a typed command value, unambiguous-prefix abbreviation with
  listed short forms taking precedence, location parsing (all five forms),
  `;` splitting that respects string literals and brackets in expressions,
  comment handling, `help` text generation, completion of command names and
  a hook for argument completion. No execution here.
- **Tests:** table-driven parse tests for every command and location form;
  ambiguous and unknown commands; `-` prefix (ignore-failure) for scripts;
  help output golden.

### - [x] T4.3 — Command executor, line mode, `bag3l attach`

- **Deps:** T4.1, T4.2. **Parallel:** none.
- **Spec:** 4 ("Debugger subcommands": attach, `--token`, `--token-file`,
  `--no-tui`, `--no-stop`), 15, 17 (first three bullets).
- **Do:** `internal/debugger/cmds`: executes parsed commands against a
  `Session` and returns structured results (used by both front ends) for
  every command of spec 15 except those needing evaluation (`print`, `set`,
  `whatis`, `display`, `watch`), `catch`, and launch-only ones; those
  return "not available yet". `internal/debugger/linemode`: prompt loop,
  rendering of results and stop notices, empty line repeats. `cmd/bag3l`:
  the `attach` subcommand with token prompt. Until T7.7, `attach` always
  uses line mode.
- **Tests:** executor tests per command against an in-process debuggee;
  line-mode transcript test (scripted stdin, golden stdout) covering
  break, continue, next, step, finish, bt, frame, up/down, locals, args,
  globals, stack, regs, list, disassemble, coroutines, info, breakpoints,
  delete, enable/disable, mode.
- **Split (fourth session, for size).** Each part goes through the whole
  per-task loop, in order:
  - [x] **T4.3a — executor, part 1.** `internal/debugger/cmds`: the
    executor's frame (dispatch on the `cmdlang` command value, the result
    types, location resolution, the running-state rule of spec 14, "not
    available yet") and the commands of spec 15 "Execution", "Breakpoints"
    and "Stack and coroutines". Executor tests for those commands.
  - [x] **T4.3b — executor, part 2.** The commands of spec 15 "Data",
    "Code" and "Client". Executor tests for those commands.
  - [x] **T4.3c — line mode and `bag3l attach`.** `linemode` and the
    `attach` subcommand; the transcript test.

### - [x] T4.4 — Launch mode: `bag3l debug`

- **Deps:** T4.3. **Parallel:** none.
- **Spec:** 4 ("Launch"), 14 (launch-mode extras, after exit).
- **Do:** private directory, token file, unix socket, child spawn in its
  own process group, output capture with stream tags, stdin pipe and
  `--stdin`, connect with retry, cleanup, child killed if the parent dies;
  commands `restart`, `signal`, `kill`, `stdin`; `-c` support.
- **Tests** (subprocess): output of `print` and of a spawned process both
  captured; exit code propagated; `restart` re-applies breakpoints; killing
  the debugger kills the child; the directory is removed; compile error in
  the program is shown and the client exits non-zero.

### - [x] T4.5 — Scripting: `--exec`, `--init`, `--json`

- **Deps:** T4.4. **Parallel:** none.
- **Spec:** 17 (remaining bullets and the example).
- **Do:** the three flags, exit-status rules, non-terminal stdin behavior,
  `out|` / `err|` prefixes, JSON output for every result and event with a
  documented schema (add the schema as a subsection of spec 17). Create the
  end-to-end harness `tests/debugger/`: sample `.b3` programs plus command
  scripts with golden transcripts, run through the built binary.
- **Tests:** the example of spec 17 reproduces; failing command aborts with
  status 3, `-` prefix continues; JSON lines parse and match golden.

### - [x] E3 — Conformance evaluation: execution control and inspection

- **Deps:** T4.5.
- **Spec:** 8, 9.1–9.3, 10, 12.1.
- **Do:** write sample programs exercising pipelines, generators, closures,
  `defer`, `try`/`catch`, coroutines and multi-package imports; drive them
  through `bag3l debug --no-tui` and compare observed behavior with every
  normative sentence of the listed spec sections. Add the scripts as golden
  transcripts to `tests/debugger/` where they pass.
- **Bar:** report a table of sentence → pass / fail / untestable. Failures
  that are implementation bugs become fix tasks the tech lead schedules
  immediately; failures that show the spec is wrong or impractical are
  reported to the user.

---

## Phase 5 — Evaluation and mutation

### - [x] T5.1 — `compiler.CompileEval`

- **Deps:** S3, T1.3. **Parallel:** T5.2.
- **Spec:** 11.1, 11.2 step 1.
- **Do:** implement per the S3 report: parse an expression (and an
  assignment `lvalue = expr` for `set`), resolve names against a scope
  description (function, ip, package, pseudo-variables), produce a callable
  plus the ordered list of variables to bind as captures. Compile errors
  are returned as values (position within the expression text + message),
  never printed. If the grammar changes, regenerate and commit generated
  files.
- **Tests:** resolution order of spec 11.1 including shadowing by block
  scope at a given ip; unknown name error; read-only symbol assignment
  error; lambdas and pipelines inside expressions; an expression that only
  uses globals compiles without a frame.

### - [x] T5.2 — Scratch-coroutine executor

- **Deps:** S1, T1.8, T1.7. **Parallel:** T5.1.
- **Spec:** 11.2 step 3, "Rules during an evaluation".
- **Do:** in `internal/vm`: `DebugEval(callable, caps, opts)` running on a
  scratch coroutine under `RunExclusive`, returning values or the error;
  cancellation handle (inject error + cancel blocking context); hooks
  disabled for the duration (breakpoints are skipped by executing the
  original instruction, error and trap hooks suppressed).
- **Tests:** the seven S1 scenarios as permanent tests; an evaluation that
  calls a function containing a breakpoint does not stop; program state is
  intact after a failing evaluation (stack depth, `sp`, pending errors).

### - [x] T5.3 — Engine evaluation

- **Deps:** T5.1, T5.2, T2.5. **Parallel:** none.
- **Spec:** 11 (whole section), 10.3 (last paragraph).
- **Do:** `Engine.Evaluate(frame, text, context)` → value handle;
  `Engine.Assign(frame, lvalueText, exprText)`; capture binding (existing
  boxes for lifted variables, slot pointers for the rest); `$ret` /
  `$error` binding; timeouts per context; cancel on pause; "requires
  stopped" error; expression-valued `SetChild`.
- **Tests:** reads and writes of non-lifted locals, lifted locals,
  parameters, captures and globals from the top frame, a lower frame, a
  frame below a native frame, a blocked coroutine and a suspended
  generator; a call with side effects; blocking call; timeout in `watch`
  context; cancellation; runtime error and stack overflow inside the
  expression leave the debuggee steppable afterwards.

### - [x] T5.4 — Evaluation over DAP and in the client

- **Deps:** T5.3, T4.3. **Parallel:** none.
- **Spec:** 13.3 (`evaluate`, `setVariable`, `setExpression`,
  `completions`), 15 ("Data" table).
- **Do:** the four DAP handlers (lift the literal-only restriction of
  T3.3); client commands `print` (with `-d`, `-x`, `-r` and multi-line
  pretty-printing), `set`, `whatis`, `display` / `undisplay` (re-evaluated
  at each stop); Tab completion in line mode via `completions`.
- **Tests:** DAP session tests per handler; transcript tests for the
  commands; completion of locals, map members after `.`, package symbols.
- **Split** (fifth session, approved by the user), run in this order,
  none in parallel:
  - [x] **T5.4a — DAP.** The four handlers in `dapserver` (`evaluate`,
    expression-valued `setVariable`, `setExpression`, `completions`),
    whatever the engine lacks for `completions`, `ValueFormat.Hex`, and
    the typed methods on `client.Conn`. `terminate` must not wait behind
    a long evaluation. Tests: DAP session tests per handler; completion
    of locals, map members after `.`, package symbols.
  - [x] **T5.4b — Commands.** `print` (`-d`, `-x`, `-r`, multi-line
    pretty-printing), `set`, `whatis`, `display` / `undisplay` in `cmds`
    and both renderers of `linemode`; watches evaluated at each stop.
    Tests: transcript tests for the commands; `print path` restored in
    `tests/debugger/testdata/wc`.
  - [x] **T5.4c — Tab completion in line mode.** An argument completer
    for `cmdlang.Complete` backed by the session (expressions through
    `completions`), and a line editor for a terminal input
    (`golang.org/x/term` is already a dependency). Tests: the completer
    against a session; the editor against a pseudo-input.

---

## Phase 6 — Error and data breakpoints, generators

`T6.1`, `T6.3`, `T6.4` may run in parallel; `T6.2` runs after `T6.1`.

Split for size (sixth session). Each part goes through the whole per-task
loop:

- [x] **T6.1a** — the engine half of T6.1 (`internal/debugger` only): the
  three filters, the stop at the raise site, `$error`, what the engine
  exposes for `exceptionInfo`. Tests: the engine-level ones of T6.1.
  Parallel: T6.3, T6.4.
- [x] **T6.1b** — the rest of T6.1, after T6.1a: `setExceptionBreakpoints`
  and `exceptionInfo`, `stopped` reason `exception`, the client's requests
  and session state, the `catch` command with its text and JSON rendering,
  the built-in client's defaults. Tests: handler tests, and an end-to-end
  transcript case under `tests/debugger`.
- [x] **T6.2a** — the engine half of T6.2, after T6.1b: targets, change
  detection, lifetimes and auto-removal, the stop report. Tests: all of
  T6.2's.
- [x] **T6.2b** — the rest of T6.2, after T6.2a: `dataBreakpointInfo`,
  `setDataBreakpoints`, the `breakpoint` event, the client's list, the
  `watch` command, the notice that execution is slowed. Tests: handler
  tests, and an end-to-end transcript case.

### - [x] T6.1 — Error breakpoints

- **Deps:** T1.6, T5.4. **Parallel:** T6.3, T6.4.
- **Spec:** 9.4, 13.3 (`setExceptionBreakpoints`, `exceptionInfo`), 15
  (`catch`).
- **Do:** engine filters `runtime` / `uncaught` / `throw`; stop at the raise
  site; `$error`; DAP handlers and `stopped` reason `exception`; `catch`
  command; built-in client defaults (runtime and uncaught on).
- **Tests:** each filter on and off for: caught throw, uncaught throw,
  divide by zero, native error inside `try`, throw inside a native callback;
  locals of the failing frame readable at the stop; continuing lets `catch`
  blocks and defers run as without the debugger; errors in evaluations do
  not stop.

### - [x] T6.2 — Data breakpoints

- **Deps:** T6.1. **Parallel:** none.
- **Spec:** 9.5, 13.3 (`dataBreakpointInfo`, `setDataBreakpoints`), 15
  (`watch`).
- **Do:** watch targets (variable, list element, map entry) resolved from a
  variables handle or from an lvalue expression; change detection in
  `OnTrap` with the store/call filter; lifetimes and auto-removal with a
  `breakpoint` event; stop report with old and new values; UI notice that
  execution is slowed while a watchpoint is active.
- **Tests:** each target kind; change by direct store, by compound
  assignment, by a native function mutating a list, from another coroutine;
  same-value write does not trigger; frame exit removes a local's
  watchpoint; lifted variable watched after its frame returned; deleted map
  entry; disabled watchpoint costs no per-instruction hook (trap bit clear).

### - [x] T6.3 — Generator inspection

- **Deps:** T2.5, T5.3. **Parallel:** T6.1, T6.4.
- **Spec:** 12.2, 10.2 (iterator row).
- **Do:** render `ILIterator` values with state, function, locals and
  defers; allow setting a suspended generator's locals; name running
  generator frames `<fn> (iterator)`; native iterators show type and closed
  state.
- **Tests:** not started, suspended (with file:line), running, finished and
  closed generators; modifying a suspended generator's local changes its
  next yield.

### - [x] T6.4 — Native function breakpoints

- **Deps:** T2.3, T1.6. **Parallel:** T6.1, T6.3.
- **Spec:** 9.2 (native functions).
- **Do:** resolve builtin names through the program index; enable the
  native-call hook only while such a breakpoint exists; stop with the
  native frame on top and `arg0…argN` in an Arguments scope.
- **Tests:** `break str.split` (or another stubgen builtin) and a global
  builtin; arguments visible; hook flag is off when no native breakpoint is
  set; step-out from the native frame returns to the caller.

### - [x] E4 — Watchpoint cost

- **Deps:** T6.2.
- **Spec:** 9.5 (cost), 21 (watchpoint bullet).
- **Do:** time the S2 scripts with one watchpoint on a global that never
  changes, against free running with the debugger attached.
- **Bar:** report the slowdown factor. Above 20× recommend, with an
  estimate, the write-barrier alternative of spec 21 and leave the decision
  to the user; do not implement it.

---

## Phase 7 — TUI (`internal/debugger/tui`)

May start once T4.3 is merged; it does not need phases 5–6 to begin, but
T7.5 needs T5.4 for value editing and watch expressions. Panes live in one
file each so T7.2–T7.6 can run in parallel (at most four at a time).

### - [x] T7.1 — Application shell

- **Deps:** S6, T4.3. **Parallel:** phase 5 and 6 tasks.
- **Spec:** 16.1 (layouts, small-terminal rule), 16.3 (input states, global
  keys, navigation keys), 16.4.
- **Go module change:** add Bubble Tea, Lip Gloss and Bubbles at the
  versions S6 chose.
- **Do:** root model; the pane interface from the S6 report; layout engine
  with the four named layouts and zoom; focus handling; key map structure
  with chords and count prefixes, defined as data (so T8.1 can remap it);
  Normal/Command states; status bar; help overlay generated from the key
  map; asynchronous bridge from `client.Session` subscriptions to Bubble
  Tea messages with stale-response dropping; a fake session and a `teatest`
  helper for the pane tasks. Panes are placeholders that render their
  title.
- **Tests:** layout golden frames at 120×40, 80×24 and 70×18; focus
  movement; chord and count parsing; state transitions; status bar text for
  each run state.
- **Split (seventh session)** into five tasks that run one after the
  other, following the build order of S6.md section 10.2:
  - **T7.1a — Foundations** (steps 1, 2, 3 and 6): the module change
    (current releases, see the T7.1 note under "Notes for the remaining
    tasks"), then the parts with no session behind them: `key_map.go`,
    `key_parser.go` (`Binding`, `KeyMap`, `Validate`, `KeyParser`,
    `KeyName`, the default map of spec 16.3), `layout.go`, `compose.go`,
    `theme.go` (`Paint`, `NO_COLOR`), `sanitize.go`. Tests: chord and
    count parsing; `Validate` on the default map; the tiling property
    test; sanitizing.
  - **T7.1b — Application** (steps 4, 5, 8 and the fake session of
    step 7; Deps: T7.1a): `pane.go`, `env.go` (the pane interface,
    messages, the epoch, `Env.Async`, `Outstanding()`), the bridge from
    `client.Session` (behind an interface that a fake can implement),
    `app.go` (root model, dispatch, focus, zoom, tabs, Normal / Command
    and the one-shot prompts, status bar), `tuitest/` with the fake
    session and the synchronous harness, placeholder panes. Tests: the
    golden frames at the three sizes; focus movement; state
    transitions; status bar text for each run state; stale-response
    dropping.
  - **T7.1c — Help, mouse, teatest** (Deps: T7.1b): the help overlay
    generated from the key map (with the key-label formatter), mouse
    routing (S6.md 4.11), the `teatest` helper with the barrier of
    S6.md 8.4 and the program entry point it needs. Tests: help golden
    frame; click to focus, tab click, wheel without focus; the
    key-decoding table through a real `tea.Program`; one end-to-end
    `teatest` run.
  - **T7.1d — Review fixes** (Deps: T7.1c): carry out the decisions of
    `docs/debugger_notes/T7.1-review.md`. Tests: one regression test
    for each confirmed defect and for decisions 7, 8, 13 and 15.
  - **T7.1e — Scroller** (Deps: T7.1d; added in the seventh session so
    that ten panes do not each write the navigation of spec 16.3):
    `scroller.go`, a viewport over a list of rows that every pane
    embeds: cursor and offset, every `nav.*` action with counts,
    horizontal scroll, the wheel, search (`search.start` through the
    one-shot prompt, next / previous, wrap, `cancel`, the status hint
    `/pattern [2/10]`), and drawing through a callback that gives one
    row. Tests: each navigation action on 5,000 rows; search wraps and
    declines `n` when no search is active; sizes 0 and 1.

### - [x] T7.2 — Source pane

- **Deps:** T7.1. **Parallel:** T7.3–T7.6.
- **Spec:** 16.2 (Source), 16.3 (navigation; `b`, `B`, `.`, `gf`, `gd`,
  `p`, `w`).
- **Do:** source view with line numbers, lexer-based highlighting (reuse
  the lexer in `internal/parser`; fall back to plain text on lex errors),
  gutter markers including inline breakpoint marks, execution and
  selected-frame markers, follow-frame behavior, search, native-frame
  banner, breakpoint toggling at the cursor. `gf` and `gd` may be left as
  "not implemented" messages for T8.2.
- **Tests:** golden frames for markers; navigation keys on a 5,000-line
  file; toggling a breakpoint issues the right session call; search wraps.

### - [x] T7.3 — Console and Output panes

- **Deps:** T7.1. **Parallel:** T7.2, T7.4–T7.6.
- **Spec:** 16.2 (Output / Console), 15.
- **Do:** prompt with history and reverse search, Tab completion, command
  execution through `cmds` with results rendered into the scrollback, stop
  notices, empty-Enter repeat; Output pane with scrollback limit, stderr
  tint, follow-tail, search, and `i` to send a stdin line in launch mode.
- **Tests:** command round trip against the fake session; history; output
  ring-buffer limit; follow-tail stops when scrolled up.
- **Split (seventh session):** **T7.3a — Console** (`pane_console.go`,
  `console_*.go`; history, Ctrl-r and completion through `LineHandler`;
  results rendered into the scrollback; stop notices, displays, the
  watchpoint slowdown notice; `source FILE`) and **T7.3b — Output**
  (`pane_output.go`, `output_*.go`; it may add dropping rows at the
  head to `scroller.go`). They may run in parallel.

### - [x] T7.4 — Stack, Coroutines and Breakpoints panes

- **Deps:** T7.1. **Parallel:** T7.2, T7.3, T7.5, T7.6.
- **Spec:** 16.2 (Stack / Coroutines / Breakpoints), 16.3 (`K`, `J`, `]c`,
  `[c`, pane keys).
- **Do:** the three tabbed list panes; selection updates the session;
  breakpoint toggle/delete/go-to in place.
- **Tests:** selection propagates; native frames rendered dimmed without a
  location; breakpoint list reflects session changes.

### - [x] T7.5 — Variables, Watch and IL Stack panes

- **Deps:** T7.1, T5.4. **Parallel:** T7.2–T7.4, T7.6.
- **Spec:** 16.2 (Variables / Watch / IL Stack), 16.3 (`e`, `W`, `y`, `a`,
  `d`, expand keys).
- **Do:** lazy tree with paging, changed-value highlighting between stops,
  in-place edit prompt, watch add/edit/delete with inline errors, IL stack
  view with slot roles, data breakpoint on an entry (calls the session;
  shows an error if the debuggee lacks support), copy via OSC 52.
- **Tests:** expand/collapse and paging against the fake session; changed
  highlighting; edit issues `setVariable`; watch error rendering.
- **Split (seventh session):** **T7.5a — Variables** (`pane_variables.go`,
  `variables_*.go`, and the tree shared by the three panes in
  `tree.go`: lazy children, paging, expansion kept by path across
  stops, changed-value highlighting) and **T7.5b — Watch and IL Stack**
  (Deps: T7.5a; `pane_watch.go`, `pane_il_stack.go` on that tree).

### - [x] T7.6 — Disassembly pane and IL mode

- **Deps:** T7.1. **Parallel:** T7.2–T7.5.
- **Spec:** 16.1 (IL mockup), 16.2 (Disassembly), 14 (mode).
- **Do:** function listing with interleaved source lines, symbolized
  operands, current-ip and breakpoint markers, instruction breakpoint
  toggle, browse another function; mode toggle switching layout and the
  meaning of the step keys.
- **Tests:** golden frame of the IL layout; step keys issue instruction
  granularity in IL mode and line granularity in source mode.

### - [x] T7.7 — Wiring, mouse, reconnect

- **Deps:** T7.2–T7.6. **Parallel:** none.
- **Spec:** 4 (`--no-tui`), 14 (launch extras, after exit), 16.3 (mouse),
  16.4.
- **Do:** make the TUI the default front end of `bag3l debug` and
  `bag3l attach` when stdout is a terminal; Ctrl-C as pause/cancel; quit
  confirmations; exit screen with `restart`; mouse support; connection-loss
  indicator and reconnect in attach mode; `NO_COLOR`.
- **Tests:** `teatest` session against a real in-process debuggee: stop at
  entry, set a breakpoint with a key, continue, step, quit.
- **Split (seventh session):**
  - **T7.7a — Loose ends of the panes** (in `internal/debugger/tui`
    only). What the pane tasks left open, each in the note of its task
    under "Notes for the remaining tasks": the result of a resuming
    command reaches the console, so `finish` shows `$ret` and `pause`
    at a stop says so, still printing a stop once (T7.3a); `Env` gives
    the prompt text and whether the debugger launched the program
    (T7.3a, T7.3b); a program already stopped when the TUI starts is
    written to the console (T7.3a); a script's commands that need
    consent take it as agreed, as spec 17 says (T7.3a); the watchpoint
    slowdown notice is said once, by the console (T7.5a); with the
    Watch pane in the layout the console does not evaluate the
    displays again at a stop (T7.5b); the Source pane tells the
    executor the file it shows (`SetView`), so that `break N` and
    `list` are about it (T7.2); a key for the Disassembly browse prompt
    (T7.6); the console drops rows with `Scroller.DropHead` (T7.3b);
    the fake session can make hit counts, unbound breakpoints and a
    stack total (T7.4, T7.2, T7.6: their tests keep their wrappers);
    `doc.go` describes the real panes. Tests: one for each behavior
    changed.
  - **T7.7b — Wiring** (Deps: T7.7a): the rest of T7.7 as written
    above (the mouse is done in T7.1c).

### - [x] E5 — TUI evaluation

- **Deps:** T7.7.
- **Spec:** 16.
- **Do:** drive the real TUI inside `tmux` (`tmux send-keys`,
  `tmux capture-pane`) through a scripted session on a sample program, at
  two terminal sizes, in both modes; capture frames into the report; check
  every key in the tables of spec 16.3 and every behavior requirement of
  16.4; measure repaint latency after a stop on a 5,000-line file.
- **Bar:** report a table of binding/requirement → works / broken /
  unreliable in this terminal. Broken items become fix tasks; unreliable
  keys get the S6 substitutes and a spec update.

### - [x] T7.8 — Fixes for what E5 found

- **Deps:** E5. Added by the tech lead in the seventh session.
- **Spec:** 16.3.
- **Do:** `docs/debugger_notes/E5.md` section 8: F1 (a key typed in the
  same burst as the key that opens a one-shot prompt is handled in
  Normal state), F5 (the status bar loses the search indicator after a
  wrap and once the program has ended), O3 (the screen shows through
  the margin of the help overlay).
- **Tests:** a pty test that writes `/abc` and Enter in one write; one
  for `a` in Watch; a prompt that never arrives does not swallow keys;
  the two status bar cases.

---

## Phase 8 — Polish and sign-off

### - [x] T8.1 — Configuration, key remapping, history

- **Deps:** T7.7. **Parallel:** T8.2.
- **Spec:** 14 (persistence), 16.3 (last paragraph).
- **Do:** `debugger.yaml` (use the existing `gopkg.in/yaml.v3`): key
  bindings, colors, default layout, default error filters, startup
  commands; validation with clear errors; history file. Document the file
  format in a new subsection of spec 14.
- **Tests:** remapped key takes effect and appears in the help overlay;
  invalid config reports the offending key; history persists across runs
  (temp XDG dirs).
- **Split** (eighth session, for size). Both parts may run alongside
  T8.2:
  - [x] **T8.1a — Configuration file and history** (Deps: T7.7): a new
    package `internal/debugger/config` that finds, reads and validates
    `debugger.yaml` (every section, including the key, color and layout
    sections as data: names and values are checked as far as the
    package can without importing `tui`) and reads and writes the
    history file; `cmd/bag3l` loads it for `attach` and `debug` and
    applies what is front-end independent: default error filters,
    startup commands (before `--init`), history in the line editor and
    in the TUI console. The file format goes into a new subsection of
    spec 14. Tests: an invalid config reports the offending key;
    history persists across runs (temp XDG dirs); a startup command
    runs.
  - [x] **T8.1b — Keys, colors and layout in the TUI** (Deps: T8.1a):
    the TUI takes its key map, theme and default layout from the
    loaded configuration (`KeyMap.Validate` at load, S6.md section
    9.2); errors name the offending key. Tests: a remapped key takes
    effect and appears in the help overlay; a binding that
    `KeyMap.Validate` refuses is reported with its key; a color and a
    layout from the file show in a golden frame.

### - [x] T8.2 — Source-pane extras

- **Deps:** T7.7. **Parallel:** T8.1.
- **Spec:** 16.2 (inline values), 16.3 (`gf`, `gd`).
- **Do:** optional inline values, file picker, go-to-definition for
  functions (via `bag3l/functions`).
- **Tests:** golden frame with inline values; picker filtering; `gd` jumps.

### - [x] T8.3 — Documentation

- **Deps:** T8.1, T8.2, E3, E5. **Parallel:** E6.
- **Do:** update `docs/debugger.md` (status line, every deviation recorded
  during the plan, remove "to be verified" notes that were verified);
  update `docs/vm.md` (file map, `OpBreak`, interrupt bitmask, frame host
  stack links, scheduler hold); update `CLAUDE.md` (debugger commands,
  package map, the fourth place a new opcode touches: the disassembler);
  add a user-facing quick start to the top of `docs/debugger.md`.

### - [x] E6 — Third-party client interoperability

- **Deps:** T6.4. **Parallel:** T8.x.
- **Spec:** 13, 13.6.
- **Do:** if `nvim` with `nvim-dap` is available on the machine, run a
  headless scripted session (attach with token, breakpoint, continue,
  stack, scopes, variables, step, evaluate, disconnect) and record the
  transcript. Independently, replay the request sequence VS Code sends on
  attach (from the DAP specification's overview) with the Go test client
  and check every response validates against the DAP JSON schema.
- **Bar:** schema validation passes. If no third-party client is available,
  say so plainly in the report: that part is then **not verified** and the
  nvim-dap snippet in spec 13.6 keeps its "to be verified" note.

### - [ ] E7 — Final sign-off (ran in the eighth session; the bar is not met: see "From E7")

- **Deps:** everything.
- **Spec:** 1, 18, 19.
- **Do:** rerun E1's measurements against the baseline; run `make test` and
  `go test -race ./internal/fiber/... ./internal/vm/... ./internal/debugger/...`;
  rerun E2's listener checks; walk the Goals list of spec 1 and the test
  list of spec 19 and mark each item covered (with the test name) or not.
- **Bar:** performance bar of E1 still holds; no race reports; every goal
  covered or explicitly listed as a gap in the final report to the user.
