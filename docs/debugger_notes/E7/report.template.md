# E7: final sign-off

Evaluation `E7` of `docs/debugger_plan.md`, on spec sections 1, 5, 18 and 19 of `docs/debugger.md`. Branch `task/E7`, at commit `5c1afedaad9e3c7f152dca9d991e4337b026446a` (the head of `debugger`); baseline `dc90a1326ce8fe41a0fb2a7595d846f93e3d2d73`. Method of E1 (`docs/debugger_notes/E1.md`), E4's harness for the attached case, E2's listener checks. Nothing in the repository was changed except this report and `docs/debugger_notes/E7/` (the harness, the probes, the coverage map and the data); nothing was fixed (the task says to report); `go.mod` was not touched; nothing was pushed.

**Question.** (A) Does the performance bar of E1 still hold, now that everything is merged: no slowdown above 2% without the debugger; and what does an attached, freely running debugger cost, and what do the always-on debug tables cost to compile? (B) Are `make test` and the race detector over `internal/fiber`, `internal/vm` and `internal/debugger` clean? (C) Do E2's listener checks still pass against the built binary? (D) Is every goal of spec 1 and every item of the test list of spec 19 covered by a test, or listed as a gap?

## 1. Summary

| part | verdict |
|---|---|
| **A. Performance, flag absent (the Bar)** | **NOT MET with E1's method (one CPU, default collector); met without the collector and with all CPUs.** The interpreter is as much faster than the baseline as E1 found (`fib` -12.4%, and -7.3% / -1.9% / -4.2% for `loops` / `natcall` / `gen` with `GOGC=off`), but with the default collector on one CPU the allocating scripts are slower: **`loops` +15.5%** (a script of E1's Bar), `natcall` +30.6%, `gen` +12.4%; retired instructions +20.6%, +35.1%, +15.1%; A/A within 0.7%. With all 16 CPUs: `loops` -5.2%, `natcall` -1.2%, `gen` -4.7%. It comes in with one commit, `3517a6f` (the TUI becomes the default front end of `debug` and `attach`; merged as `a668a03`), which links the TUI's packages into every `bag3l` process: the commit before it is -8.8%, it is +17.4%. |
| **A. Flag present, attached, running freely** | Reported. Within 1.2% of free running where no collector runs (E4: within 0.2%): `fib` 0.999x, `stores` 0.988x, `loops` `GOGC=off` 0.998x. On all CPUs 1.032x (E4 1.029x). On one CPU with the default collector **1.039x, not E4's 1.317x**, because the program without the debugger is now as slow as with it (finding F1). |
| **A. Debug information (compile time and memory)** | Reported. Compile time +4.1% to +6.4% (E1: +4% to +8%; the 20% line is not near); retained heap +116% (E1 +122%); allocated per compile +14%; one-shot compile peak RSS +34% pinned / +39% unpinned (E1: +11%: the process itself, not the tables). |
| **B. Tests** | **Met on the task's commands.** `make test` is green in both passes (74 `ok` lines, 0 `FAIL`); the race detector over `internal/fiber`, `internal/vm` and `internal/debugger` reports **0 races in 6 runs**; `go vet` has only its known finding. **Caveats:** the full suite repeated 20 times has a red test in 5 of 40 package runs, on three tests that the plan does not list (`TestRestartAfterTheProgramExited` fails by itself in 1 run in 190, `TestRealSession`, `TestLaunchCtrlCPausesAndSignal`), the listed `TestDebugEvalStress` failed once in 51 passes, and **`go test -race ./cmd/bag3l` (outside the task's list) reports 3 data races, all in the pseudo-terminal test helper** (14 tests fail under it): F5, F6. |
| **C. Listener** | **Met.** E2's checks rerun against the built binary: **155 PASS, 0 FAIL** (bind addresses of 35 forms, Unix sockets, 37 token-file checks, the gate: 72 of 74 pre-auth requests unanswered, 38 frame checks, output forwarding, slow peers, F3 as accepted, and the launcher's private directory). Three environment reads are new since E2 (`NO_COLOR`, `XDG_RUNTIME_DIR` in `launch/privatedir.go`, `XDG_CONFIG_HOME`/`XDG_STATE_HOME`); none enables a listener. |
| **D. Coverage walk** | 58 claims (22 of the goals, 36 of the test list): **53 covered, 1 partial, 4 gaps**; 227 tests cited, all exist, all pass. Gaps: another machine (G1b); no test that an environment variable (G2b), a configuration file (G2c) or a script (G2d) cannot turn the listener on; goal 9 "pays nothing" has structural tests only and is, measured, not true (G9a). |

Findings, one line each (section 7): **F1** the Bar fails on one CPU with the default collector, from `3517a6f`; **F2** start-up +0.7 ms (+71%), the CLI +80% in size and +6.2 MB resident, since the TUI is linked in; **F3** one-shot compile peak RSS +34% to +39% (E1 +11%); **F4** E4's 1.32x for the attached case is gone because F1 moved the flag-absent case; **F5** `go test -race ./cmd/bag3l`: 3 data races in the pty test helper, 14 tests fail; **F6** three flaky tests that the plan does not list, and `TestDebugEvalStress` (listed) failed once in the full suite; **F7** the four gaps and the partial of part D; **F8** text of the spec and the plan that is out of date after this report.

## 2. What was measured and how

### 2.1 Machine, toolchain, binaries

- The machine of E1 and E4: Intel Core i7-10700K (8 cores, 16 threads), Linux 7.3.6-arch1-1, 32 GB, no swap, `intel_pstate` (HWP, `powersave`, turbo on), `go version go1.27.4-X:nodwarf5`, `GOAMD64=v1`, `CGO_ENABLED=1`, `perf_event_paranoid=2` (user-mode hardware counters of the harness's children), no `perf`, no `hyperfine`. It was quiet (load average 0.2 to 1.0) while the studies ran, apart from the shell that started them; the foreign-load filter of the harness discarded 0 to 5 runs per study (the counts are in the tables).
- **Baseline** `dc90a1326ce8fe41a0fb2a7595d846f93e3d2d73` (`go 1.24` in `go.mod`), built from a detached worktree of that commit. **Current** `5c1afedaad9e3c7f152dca9d991e4337b026446a`, the head of branch `debugger` when this evaluation started (`go 1.26.0`), built from the worktree of this evaluation. Every CLI binary is built with `-trimpath -buildvcs=false`, so two binaries differ by code only.
- As in E1: `bag3l-baseline-copy` is the byte-identical copy of the baseline (the A/A control: same sha256 `c8ca7a2a...`), and `bag3l-ctl126` is the baseline sources built with the `go` directive of the current tree (through `-modfile`: nothing in the worktree is edited), which separates what the directive does (E1 section 2.3). Four code layouts per tree: `L0` is the real build, `L1` to `L3` the same code at other addresses, made with `go build -overlay` (a padding function of 1, 9 and 68 pairs of statements before `resumeWithoutRecovery`): the interpreter loop moves by 96, 320 and 1,984 bytes and its code does not change.

```
@@include E7:results/layouts.txt@@
```

The normalized disassembly of the interpreter loop has one hash for the four layouts of a tree (baseline `c43c4c78...`, 3,083 instructions: **the same hash and size as E1's baseline**, so the baseline is the same machine code; current `5772c87f...`, 3,187 instructions, where E1's `8219aac` had `fd39a183...` and 3,188: the loop changed by one instruction since), and `ctl126` has the baseline's hash. Retired instructions are identical across the layouts of a tree in the studies where no collector runs, which is the second proof that only addresses differ.

### 2.2 The method, and the three places where it differs from E1's run

The harness is E1's (`bench`, rebuilt from the appendix of `E1.md` and run unchanged): ten binaries per study (four layouts of each tree, the A/A copy, `ctl126`) run once per round in an order that rotates, pinned to one CPU of the quietest hyperthread pair (`quietpair.py`), with its sibling watched; a run during which other tasks used the pinned CPU for more than 1 ms or 1% of the run (the sibling for more than 2%) is discarded and redone; user-mode cycles, retired instructions, branches and branch misses come from `perf_event_open`; statistics are the median of the per-round ratios with a 95% bootstrap interval over rounds, **layout-averaged**: the mean over the four layouts of each tree of its per-layout median, current against baseline. The scripts are E1's: `fib`, `loops` (default collector and `GOGC=off`), `natcall` and `gen` (the same two ways). The studies are `run_e7.sh`.

Differences: (1) The machine was quiet, so every study ran with E1's strict thresholds (E1 had to relax them from the middle of its `loops` study) and four layouts (E1 used three for `natcall` and `gen`). (2) More rounds than E1 for `loops` (16 against its 12). (3) **Added to E1's method: studies with the harness not pinning anything** (`run_unpinned.sh`; all 16 CPUs, `GOMAXPROCS=16`; no foreign-load filter applies to them, the machine was quiet), because the first result of this evaluation is about the collector, which on one CPU competes with the program (section 3.2).

## 3. Part A: performance

### 3.1 Flag absent: baseline against the current build (E1's method; the Bar)

**Question.** Does a program run without `--debug-listen` run slower than before the debugger, by more than 2%? Seven studies: E1's `fib`, `loops`, `natcall` and `gen`, the last three with the default collector and with `GOGC=off`. Every number is the layout-averaged median of the four layouts of each tree (section 2.2); `A/A copy` is the byte-identical copy of the baseline against `base.L0`; the cycles and the retired instructions are the cross-checks that do not depend on the clock or the layout.

@@include E7:results/summary-flag-absent.md@@

(Δ is current against baseline: negative is faster. "Worst current layout vs best baseline layout" is the bound that does not depend on layout luck. The same studies in the form of E1 section 3, per layout and with the hardware counters, are `results/fib.md`, `results/loops.md`, and so on.)

What the table says:

- **Without the collector the interpreter is as much faster as E1 found, or more**: `fib` -12.4% (E1: -13.0%), `loops` with `GOGC=off` -7.3% (E1: -6.7%), `natcall` with `GOGC=off` -1.9% (E1: -2.5%), `gen` with `GOGC=off` -4.2% (E1: -4.8%); cycles and retired instructions agree (-12.3% and -7.8% on `fib`; -7.4% and -7.4% on `loops`). The inlined interrupt check is still there, and the later tasks (evaluation executor, engine, hooks) cost nothing the interpreter's loop shows.
- **With the default collector on one CPU the three scripts that allocate are slower, not faster**: `loops` **+15.5%** (E1: -4.9%), `natcall` **+30.6%** (E1: +0.3%), `gen` **+12.4%** (E1: -4.2%). The A/A copy is within 0.7% of the baseline in every study and the control with the current `go` directive within 1.9%, so the effect is not noise, not the layout (the baseline's four layouts span 1.2% to 1.7% of wall time on these scripts, the current build's 0.3% to 1.3%; the worst current layout is +13.3% to +31.9% over the best baseline layout) and not the `go` directive. It is in the retired instructions too: **+20.6%** (`loops`), +35.1% (`natcall`), +15.1% (`gen`) more instructions than the baseline executes, where `GOGC=off` gives -7.4%, -3.9% and -6.9%. The extra work is the collector's (section 3.2).

**Verdict for the Bar: not met.** E1's bar is "no slowdown above 2% without the debugger": it holds for `fib` and for the three `GOGC=off` studies (the configuration S2 and E1 call precise), and it does **not** hold for `loops` with the default collector, which is one of the two scripts of E1's Bar (+15.5%, interval [+15.05%, +15.97%]), nor for `natcall` and `gen`, the two extras whose 2% line E1 marked. What the failure is about, and is not about, is the next section: it appears only when the process has one CPU.

### 3.2 Flag absent: where the slowdown comes from

The studies that follow ask one question each, with the same binaries; every one of them is a file of `results/` and a command of section 9.

**(a) Only with the collector on, and only on one CPU.** `GOGC=off` removes it (table above, the cross-check columns). With the harness not pinning anything, all 16 CPUs, the collector's threads run beside the program and **the Bar is met on every script** (`run_unpinned.sh`, four layouts of each tree, the A/A copy and the control, 12 rounds):

@@include E7:results/summary-unpinned.md@@

@@include E7:results/gomaxprocs.md@@

**(b) It came in with one commit.** E1's measurement was of an early commit and E4's of the commit before the TUI; neither could have seen it. `bisect.sh` builds the CLI at ten commits of the branch (`git archive` of each, the repository only read) and times `loops` with the default collector on one CPU, 8 rounds, against the baseline and its A/A copy (`results/bisect-loops.md`; first table, the columns are the minimum, the median, the spread, and the change of the median against `base` with its interval):

@@include E7:results/bisect-loops.md :: ^\| binary \| min :: ^Hardware@@

The commits are, in order: `8219aac` (the commit E1 measured), `496e72e` (T5.2, merged after it), `f1d7bcc` (the E1 merge), `e1c9ea5` (T3.2, the debugger is linked into the CLI), `508c46e` (the E2 merge), `4ecb304` (T4.4, `bag3l debug`), `646a777` (the E4 merge: T6 done), **`a668a03` (T7.7b: "the TUI is the default front end of debug and attach")**, `b2826b2` (T7.8) and `5c1afed` (this evaluation). The curve is flat at -6% to -9% from the commit E1 measured to the commit E4 measured (the debugger engine, the DAP server and the client are linked in all of them) and steps to +15% to +17% at `a668a03`. (One point, `4ecb304`, reads -2.0% with a wide interval: a few of its eight rounds were slow, its minimum, -6.3%, is that of its neighbors.) With `GOGC=off` the same ten commits are all faster than the baseline by 3% to 7% (`results/bisect-loops-gogcoff.md`), as they should be.

@@include E7:results/bisect2-loops.md :: ^\| binary \| min :: ^Hardware@@

The commit that shows it is not the merge but the one commit inside T7.7b that wires the TUI in. The same study on the commit before it and on it (`bisect2`): `123fbd5` (T7.7a, the merge before T7.7b) **-9.2%**, `f918604` (the parent of the wiring commit) **-8.8%**, **`3517a6f` ("bag3l: make the TUI the default front end of debug and attach") +17.4%**. Its initializers allocate 215,032 bytes in 1,427 allocations (`f918604`: 151,168 and 1,214).

**(c) What that commit links, and what it costs at start-up.** Before `a668a03` the TUI's packages (Bubble Tea v2, lipgloss, ultraviolet, `x/ansi`, `go-runewidth`, the width tables, and later the YAML of the configuration) are in the module but not in the CLI; from the commit that wires the TUI into `bag3l debug` and `bag3l attach` (`3517a6f`) they are linked into every `bag3l` process, with or without `--debug-listen`, and their package initializers run at every start. `GODEBUG=inittrace=1` (`results/inittrace.txt`) gives what the initializers of the whole binary allocate:

```
@@include E7:results/inittrace.txt@@
```

The baseline allocates 122,728 bytes in 1,079 allocations at start, the commit E4 measured 151,328 (+23%), the current build 222,912 bytes in 1,516 allocations (**+82% bytes, +40% allocations**) and its initializers take 0.52 ms against the baseline's 0.32 ms. The jump from `646a777` to `a668a03` is +63.5 KB and +211 allocations. The largest initializers in the current build are `go-runewidth` (97 us), `gopkg.in/yaml.v3` (67), `mgutz/ansi` (48), `charmbracelet/x/ansi` (45), `go-dap` (40), `survey/terminal` (28) and `lipgloss` (19); `go-runewidth`'s `init` paints a 2.2 MB lookup table (`strictWidthLUT`).

**(d) What the collector does** (`GODEBUG=gctrace=1`, one CPU, `diag_gc.py`):

```
@@include E7:results/diag-gc-loops.txt@@
```

`natcall`, baseline then current: 87 and 101 collections, mark phases 4.3 and 10.0 ms (median), 23% and 49% of the run in a mark phase. `gen`: 53 and 59, 5.0 and 9.2 ms, 25% and 41%. (`results/diag-gc-natcall.txt`, `results/diag-gc-gen.txt`.)

In the baseline, and in the commit before the TUI, the concurrent mark phase of a collection is short (median 4.4 and 4.1 ms), the program runs with the write barrier on for about a fifth of its time, and the live heap after a collection is under 1 MB (gctrace prints whole megabytes, rounded down: 0 MB). In the current build the median mark phase is **10.0 ms, the length of the scheduler's preemption interval**, the program is in a mark phase **47% of its time** (`natcall` 49%, `gen` 41%), the live heap after a collection is 1 MB or more, and there are 19% more collections (133 against 112 on `loops`; 101 against 87 on `natcall`; 59 against 53 on `gen`). With one P the mark worker gets the CPU only when the interpreter, which never blocks, is preempted; a cycle that has more to mark than the mutator's assists finish lasts a whole interval, and for that time every pointer the interpreter stores pays the write barrier and every allocation is born marked. That is the mechanism that E4 (section 3.5) read from its trace for the attached debuggee ("a reading of the trace, not something that was verified": it is not verified here either, the trace only shows the durations); what is new is that after `3517a6f` it applies to every run. It looks like a cliff and not a slope: the commits before it, whose initializers allocate 28 KB (+23%) more than the baseline's, collect like the baseline, and the commit that wires the TUI in, which allocates 64 KB more again, is 17% slower.

**What this does and does not say.** It is not a slower interpreter (every study without the collector is faster than the baseline, and the CPU-bound script `fib` is 12% faster). It is a change in the cost of the collector for an allocating program that has one CPU: a container whose CPU quota is one CPU would get `GOMAXPROCS=1` from the `containermaxprocs` default that the `go 1.26` directive brings (E1 section 2.3; not tried here), `taskset -c N` and `GOMAXPROCS=1` do the same, and E1's and E4's method pins to one CPU. On a machine whose program may use several CPUs the Bar is met (table in (a)). Whether the one-CPU case matters is for the user to decide; this report only says that the plan's own method (pinned to one CPU, default collector, `loops`) fails the bar it set, by 15.5% against 2%.

### 3.3 Flag present, attached, running freely (spec 18; compared with E4)

**Question.** What does an attached debugger cost a program that runs freely (no breakpoint, the debug bit clear)? E4's harness (windows of a run under `bag3l debug --no-tui --exec next`, started with `continue`), E4's scripts, one binary, so layout cancels: `a` is `bag3l SCRIPT`, `b` is the same under the debugger, `abase` is the baseline binary without a debugger, `a2` and `b2` are the A/A copies. 30 rounds (24 for `GOGC=off`, 16 unpinned). `b/a` is what E4 called (b)/(a); `a/abase` is the flag-absent comparison again (one layout, E4's scripts with a `main`); `b/abase` is the attached debuggee against the program before the debugger.

@@include E7:results/summary-flag-present.md@@

- **E4's numbers are reproduced** where the collector does not get in the way: `fib` 0.999x (E4 0.999x), `loops` with `GOGC=off` 0.998x (1.002x), `stores` 0.988x (1.001x; the cycles are 0.994x and the retired instructions 1.000x, the interval of the wall time is [0.981x, 0.994x] and the A/A pairs say the noise is about 0.7%), and with all CPUs `loops` 1.032x (1.029x). Where no collector runs the retired instructions of `b` exceed those of `a` by 1.3 to 1.7 million in 6.6 to 23 billion, which is the debugger client's own work in the window.
- **The one number that moved is `loops` with the default collector on one CPU: 1.039x, where E4 found 1.317x.** Not because the attached debuggee got faster (E4's `b` took 2.79 s, now 2.77 s) but because `a` got slower (2.12 s then, 2.67 s now: 26% more, the step of section 3.2). The mechanism E4 gave for its 1.32x ("the debuggee's live heap is larger") is the one that now also holds for a program run without the flag, and spec 18's sentence "E4 measured it for an attached debugger: ... 1.32x for an allocating program with the default collector on one CPU" is no longer the difference between flag absent and flag present: both are in the slow regime.
- Against the program before the debugger (`b/abase`): `fib` 0.88x, `stores` 0.73x and `loops` with `GOGC=off` 0.94x (faster, as without the debugger), `loops` with the default collector on one CPU **1.21x**.

### 3.4 Compile time and memory of the always-on debug information (E1 section 5)

Same method as E1 (`e1compile`, in-process compiles of the generated 4,981-line program and of the repo's largest program, `tests/testdata/disasm/main.b3`, 159 lines; fresh-process runs of the CLI; the retained heap). E1's column is `E1.md` sections 5.2 and 5.3.

| measure | E1 | E7 |
|---|---:|---:|
| compiler's own work, 4,981 lines, collector off while compiling (median ms, base to cur) | 16.68 to 17.40, **+4.2%** [+3.7%, +4.8%] | 16.28 to 17.30, **+6.3%** [+5.5%, +6.9%] |
| the same, default collector in the timed region | 26.2 to 27.3, +4.3% [+2.7%, +5.8%] | 25.9 to 27.0, **+4.1%** [+2.7%, +4.9%] |
| retired instructions of that process, collector off / on | +5.9% / +4.0% | +4.9% / +3.2% |
| repo's largest program, 159 lines (ms) | 0.565 to 0.612, +7.9% | 0.571 to 0.611, **+6.4%** |
| allocated per compile, 4,981 lines | 10.37 to 11.84 MB (+14%) | 10.37 to 11.84 MB (+14%) |
| heap retained after the compile (bytes) | 682,232 to 1,514,864, **+122%** | 724,680 to 1,563,192, **+115.7%** |
| fresh CLI process, compile and run of an empty main, pinned, default collector: wall (median ms) | +16.6% | 25.03 to 28.66, **+14.4%** [+13.0%, +15.2%] |
| the same, unpinned | +7.9% | 21.00 to 23.43, **+11.6%** [+10.8%, +12.3%] |
| the same, `GOGC=off` | +4.8% | 18.34 to 20.26, **+10.3%** [+9.9%, +10.7%] |
| CPU time of that process, unpinned (user+sys) | +18.5% [+11.7%, +22.4%] | 33.8 to 37.4, **+13.6%** [+10.0%, +17.5%] |
| peak RSS of that process, pinned / unpinned | +11.7% / +11.4% | 19.5 to 26.0 MB, **+33.7%** / 21.2 to 29.6 MB, **+38.7%** |

**The compiler's own work grows by 4% to 6.4%, well under the 20% line** (the plan's condition for "say so prominently"); a fresh process, which also pays the start-up of section 3.5 (0.7 ms of 18 to 29 ms), grows by 10% to 14%, and the CPU time of the whole process, the nearest figure to the line in E1 (+18.5%), is +13.6% now. Memory is where it costs, as in E1: the retained heap more than doubles (+0.84 MB for 4,981 lines). One figure got worse than E1's: the **peak RSS of a one-shot compile is +33.7% to +38.7%, not +11%**, and the difference is not the debug tables (they are the same +0.84 MB) but the process itself: @@include E7:results/rss-idle.md@@ The full tables are `results/compile-*.md`.

### 3.5 Start-up and binary size (E1 sections 6 and 7)

`print(1)`, 500 interleaved rounds, pinned (`run_startup.sh`):

@@include E7:results/startup.md :: ^\| binary \| min :: ^Hardware@@

Retired user-mode instructions of a process that prints `1` and exits: 2.1 million in the baseline, 3.7 million now (**+80%**); wall time 1.1 ms to 1.8 ms (**+71%**, +0.7 ms), where E1 found +3.5% (+48 us), all of it the `go` directive, and spec 18 says "the DAP package's initialization (measured in S5: about 23 KiB in 124 allocations, 40 microseconds per process start)". What is linked now is the whole client side (section 3.2 (c)). The `ctl126` control (the baseline with the current `go` directive) is +2.4% and the A/A copy +4.1% in this study (millisecond-scale noise, E1 section 7), so the +71% is the code.

@@include E7:results/size.md@@

### 3.6 Verdict A

- **Flag absent, E1's method (one CPU): Bar NOT MET.** `loops` with the default collector +15.5% (the Bar's script), `natcall` +30.6% and `gen` +12.4% (extras); `fib` -12.4% and the three `GOGC=off` studies -1.9% to -7.3% are met. With all CPUs available the Bar is met on every script (-1.2% to -5.2%).
- **Flag present, attached, running freely: reported.** Within 1.2% of free running where no collector runs (0.999x, 0.988x, 0.998x); 1.04x with the default collector on one CPU (E4: 1.32x, because the flag-absent case now has the same collector regime); 1.03x on all CPUs (E4: 1.03x).
- **Debug information: reported.** Compile time +4.1% to +6.4% (under the 20% line), retained heap +116%, one-shot compile peak RSS +34% to +39% (E1: +11%).

## 4. Part B: tests

**Question.** Is the branch green (`make test`, and `go test -race` over `internal/fiber`, `internal/vm` and `internal/debugger`), and does the race detector report anything? The plan names two known flakes, `TestDebugEvalStress` (issue #48) and `TestConsoleWritesEachStopOnceInARealProgram` (about 1 run in 500); they are findings only if they fail more often than the plan says.

**What was run** (`run_tests.sh`, `run_tests_repeat.sh`, `run_suite_repeat.sh`, `run_flakes.sh`; commit `5c1afed`, Go 1.27.4, 16 CPUs, nothing else running; the test cache is off, `GOFLAGS=-count=1`):

| step | command | result |
|---|---|---|
| build | `go build ./...` | exit 0 |
| vet | `go vet ./...` | exit 1 with **one finding**: `cmd/bag3l/main.go:200:2: misuse of unbuffered os.Signal channel as argument to signal.Notify` (issue #40; the plan's State says the line is 200) |
| make test | `GOFLAGS=-count=1 make test` | exit 0: 74 `ok` lines (37 packages, twice: as shipped and with `-tags bag3ldebug`), 0 `FAIL`, 12 s |
| race | `go test -race -count=1 ./internal/fiber/... ./internal/vm/... ./internal/debugger/...` | exit 0: 16 `ok`, 0 `FAIL`, **0 race reports**, 21 s |

**Repetitions**, to see what a single run cannot:

- **The race run five more times: 5 clean, 0 race reports** (6 runs of the three packages in all), and `TestDebugEvalStress` alone under `-race` 1,000 times: 0 failures, 0 reports.
- **`make test` five more times: 4 clean and one that failed in its first pass**, on `TestDebugEvalStress` (`tests/debugger_eval_synctest_test.go:901`, `a coroutine was stopped in its hook`: the run had 18 cycles and every stop was an idle one, while the assertion expects the first stop to be in a hook). Alone it failed 0 times in 5,000 runs; in the 51 full-suite passes of this evaluation (the 11 of `make test` and the 40 of the suite repetition below) it failed once. The plan lists it as known (#48) and gives it no rate to compare with.
- **`TestConsoleWritesEachStopOnceInARealProgram` alone, 5,000 runs: 8 failures** (1 in 625; `console_pane_test.go:366`, `expected: 5, actual: 4`), at the plan's rate of about 1 in 500.
- **The whole suite 20 times in a row, plain and with `-tags bag3ldebug`** (40 package runs of every package): three tests that are **not** on the plan's list failed (the table: how many of the 40 package runs, and how many runs of the test on its own and with copies of itself running, `run_flakes.sh`):

@@include E7:results/flakes.md@@


The first two are tests of the TUI against a real debuggee and the third a subprocess test of `bag3l debug`; all three wait on other processes. Run on their own, many times (`run_flakes.sh`): **`TestRestartAfterTheProgramExited` fails by itself, 32 times in 6,000 (0.5%, 1 in 190: 13 in 3,000 plain and 19 in 3,000 with the tag), twice as often as the plan's known flake, and 144 times in 8,000 (1.8%) with eight copies of it running**; `TestRealSession` never failed alone (0 of 3,000) and failed 12 times in 4,000 with eight copies running; `TestLaunchCtrlCPausesAndSignal` never failed alone (0 of 1,000) nor with four copies (0 of 2,400), and failed once in the 40 suite runs. `TestRealSession` times out after 5 s waiting for the breakpoint it set with a key to be bound (`real_debuggee_test.go:184`); `TestRestartAfterTheProgramExited` finds, in the frame after the program ended, the console showing `terminated by the debugger` and a stack where it expects `Program exited with code 0` (`real_debuggee_test.go:236`); `TestLaunchCtrlCPausesAndSignal` sees `Program exited with code 1` in the output before `Sent SIGTERM to the debuggee` (`debugcmd_test.go:344`), i.e. the exit notice can come before the reply of the command that caused it, which the test does not expect. Whether each is the test's timing or the product's ordering was not decided here (F6).

**One more race run, outside the task's list**: `go test -race -count=1 ./tests/ ./cmd/bag3l/`: `./tests` is clean; **`./cmd/bag3l` reports 3 data races**, all in the pseudo-terminal helper of its tests, and 14 of its tests fail under the detector (F5).

**Verdict B: the bar (no race report, `make test` green) is met on the task's commands:** `make test` is green in both passes and in 4 of its 5 repetitions (the failure is the known `TestDebugEvalStress`), the race detector found nothing in 6 runs over the three trees, and `go vet` has only its known finding. The sign-off comes with two caveats the plan did not have: the suite is flaky in three more places (F6), and the detector is not clean over `cmd/bag3l` (F5).

## 5. Part C: the listener checks of E2, rerun

**Question.** Is there still no way to reach the debug API of a bag3l process without the flag and the token, now that the client, the launcher, the TUI and the configuration file are merged? E2 audited the DAP server at `3a83c3b` (T3.1 to T3.4). E2's "From E2" note in the plan says E7 repeats the listener checks only (not the sizes and times a client controls, section 10 of E2, and not the fuzz targets: those are run by `make test`).

**What was run.** The greps of E2 sections 3.1 and 3.2 against this tree, and `listener/probe.py` (this directory), which does against the built binary `bag3l-current` (commit `5c1afed`) what E2's probes P1 to P6 did: raw sockets and its own `Content-Length` framing, so it shares no code with the project. 10 groups, 155 checks: **155 PASS, 0 FAIL** (`results/listener.txt`, one line per check).

### 5.1 The greps (E2 3.1, 3.2), and what is new since E2

```
$ grep -rn 'net\.Listen\|\.Listen(\|ListenUnix\|ListenTCP\|ListenConfig\|ListenPacket\|net/http\|\.Serve(' --include='*.go' . | grep -v _test.go
internal/debugger/dapserver/listen.go:40    lc.Listen(...)                  <- TCP, in openListener   (as E2)
internal/debugger/dapserver/listen.go:107   net.ListenUnix("unix", ...)      <- Unix socket, listenUnix (as E2)
docs/debugger_notes/E6/dapproxy/main.go:48  net.Listen(network, address)     <- NEW since E2: E6's recording proxy
```

The two sites of E2 are the only ones in the code that `bag3l` links. The new one is E6's `dapproxy`, a separate `package main` under `docs/` that `go build ./...` builds and `go list -deps ./cmd/bag3l` does not contain (it is a test tool: it sits between an editor and a debuggee and records the session). `dapserver.New` still has one caller outside tests, `cmd/bag3l/debug.go:154`, reached only when `--debug-listen` was parsed as a system flag. `go list -deps ./cmd/bag3l | grep -i 'net/http\|expvar\|daptest\|dbgtest'` finds nothing. `lib/` has no reference to a debugger package, to `SetDebugger`, `SetDebugTrap` or `PatchBreak`.

```
$ grep -rn 'os\.Getenv\|os\.LookupEnv\|os\.Environ' --include='*.go' . | grep -v _test.go      (outside docs/)
lib/testexec/testexec.go:33            a helper binary of the tests                                  (as E2)
lib/global/env.go:11,18                the script's own env() function                               (as E2)
lib/exec/exec.go:540                   the parent's environment handed to a subprocess               (as E2)
internal/debugger/tui/theme.go:160     NO_COLOR: the TUI draws no colors                             NEW
internal/debugger/launch/privatedir.go:41   XDG_RUNTIME_DIR: where `bag3l debug` makes its private directory   NEW (the one the plan says the grep will find)
internal/debugger/config/paths.go:35   XDG_CONFIG_HOME, XDG_STATE_HOME: where debugger.yaml and the history are   NEW
```

None of the three new reads can turn a listener on: `NO_COLOR` selects a theme, and the other two select a directory for files that only `bag3l debug` and `bag3l attach` (the client side) read or write. `launch` is the code of `bag3l debug`, which starts the debuggee itself, with `--debug-listen=unix:<private dir>/...` on its command line, so the listener of a launched debuggee exists because the user typed `bag3l debug`, with the directory chosen by the variable; the debuggee of a plain `bag3l prog.b3` never reads `XDG_RUNTIME_DIR`. `loadUserConfig` (the file) has two callers, `attach` and `debug`; the main run path never reads it.

### 5.2 Against the binary (`probe.py`)

| group | what it does | result |
|---|---|---|
| `nolisten` | no flag, with 11 enabling-looking variables (`BAG3L_DEBUG_LISTEN`, `BAG3L_DEBUG_ADDR`, `DEBUG`, `DAP`, ...), `BAG3L_DEBUG_TOKEN_FILE=/dev/null` and a `debugger.yaml` with `listen`, `debug_listen`, `debug-listen` keys: the process holds no `socket:` descriptor, `ss` lists nothing for its pid, stderr is empty; `--debug-listen` after the script is the program's flag (`invalid flag`, exit 2); `!flag debug-listen` does not parse; `!flag debug_listen` is another flag and opens nothing; `--debug-nowait` and `--debug-token-file` without `--debug-listen` are errors | 7 of 7 |
| `bind` | the 19 forms of ADDR that bind, started with `--debug-listen=ADDR -c 'print(1)'`, the pid's listening socket read with `ss -ltnp` and compared with E2's table (loopback forms bind loopback; `0.0.0.0`, `[::]`, the LAN address `192.168.8.199`, `docker0` and a bridge, this host's name, `0x0` get the "not a loopback address" warning, `0x7f000001` and `[::ffff:127.0.0.1]` do not); the 16 forms that must be refused exit 2 and open nothing | 35 of 35, every row as E2's |
| `unix` | `unix:PATH` under umasks 000, 077, 022: type socket, mode 0600, owner ours; SIGTERM removes it; SIGKILL leaves it and the next start replaces a socket nobody listens on; a socket in use, a regular file, a symlink and a directory at the path are refused and left alone; a relative path becomes absolute; 25 starts under umask 0 watched with a tight `lstat` loop: the final name was never seen with another mode than 0600 and the hidden directory never with another than 0700; no hidden directory left | 17 of 17 |
| `token` | 31 token-file cases (modes 0600 / 0400 / 0700 accepted, 0200 and the 10 modes with a group or other bit refused; no newline, CRLF, two newlines, 4,096 bytes accepted; empty, newline only, 4,097 bytes, invalid UTF-8 refused; a symlink is judged by its target; directory, FIFO, `/dev/null`, `/dev/zero`, missing file, `/etc/passwd` refused; one character is accepted: E2's I1), and 6 checks of where the token goes: generated tokens are 32 hex digits and differ; with a token file the startup line has no `token=`; a planted secret is in none of 16 responses (10 of them failures, with 5 kinds of bad token), nor in stdout, stderr, `cmdline` or `environ` | 37 of 37 |
| `gate` | 37 commands (every request the server registers, the DAP ones it does not, an unknown name, an empty one) sent on a fresh connection, straight away and after a good `initialize`: **72 of 74 got no answer** and the other two are `attach` and `launch` with no token (the one generic error); `initialize`'s answer holds no pid, path or token; 10 kinds of bad token get one and the same answer; the program has not started after all that; a second client gets `busy` and is closed while the attached one goes on | 5 of 5 |
| `frames` | 30 malformed or oversized pre-auth frames (HTTP line, 1 MB with no line end, `Content-Length` of 2^64, 2^63, 16 MiB, 65,537 with and without a body, the 65,536-byte body that is valid, 12 malformed headers, 7 malformed messages, `[` x 40,000, an object nested 5,000 deep that is valid) and 5 after attach (2^64, 16 MiB + 1, an HTTP line, a header without a colon, an event sent by the client): closed or answered as E2 found; then 3 checks: the process stays alive at under 200 MB after the pre-auth cases and after all of it; an unknown command and arguments of the wrong type are answered and the connection is kept | 38 of 38 |
| `output` | a peer that sent only `initialize` is sent nothing; an authenticated client without `forwardOutput` gets 0 output events in 1.5 s (258 with it, none replayed to a later one without it) | 4 of 4 |
| `launch` | what `bag3l debug` makes when it starts a program (T4.4, after E2): a directory `b3d-*` under `$XDG_RUNTIME_DIR` that is `0700` and ours, with the token file and the socket in it, both `0600`; the debuggee (the one child) listens on that socket and on no TCP port, the debugger on nothing; SIGKILL of the debugger ends the debuggee and leaves the directory (documented); a debugger that ends normally removes its own | 8 of 8 |
| `slow` | a peer that sends nothing, one byte a second, or `initialize` and then nothing is cut at 10 s (10.0 to 10.1 s) | 3 of 3 |
| `f3` | F3, E2's accepted finding, is as it was: one idle unauthenticated peer that reconnects when its 10 s end keeps a client that retries every 250 ms from attaching for 22 s (88 `busy` answers, 0 attached). The built-in client treats `busy` as transient (`client.TestBusyIsRetried`) | 1 of 1 (as accepted) |

Not rerun, as the plan says: E2 section 10 (the sizes and numbers a client controls) and section 11 (the fuzz targets, which `make test` runs over their seeds). `evaluate`, `completions` and expression `setVariable` / `setExpression` were not merged when E2 ran; E2 asked for their sizes and times to be audited when they landed (the plan gave that to T5.4) and limits E7 to the listener checks: **no audit of them was done here** (section 10).

**Verdict C: no way to reach the API without the flag and the token. Bar met.**

## 6. Part D: the coverage walk

**Question.** Is every item of the Goals list (spec 1) and of the test list (spec 19) covered by a test that exists and passes, or explicitly a gap?

**Method.** Each item was split into its claims (spec 1 "Goals" has nine items, which split into 22 claims; spec 19 has nine bullets, which split into 36), and each claim was matched to the tests that exercise it: by the test names and doc comments, by reading the ones whose name does not say what they check, and, for the requests of 13.3, by the syntax tree (`coverage/testgraph`, a Go program that lists, for every function of the test files, what it calls, which strings it holds and which `dap.*` types it uses, so that raw strings that hold Bag3l source do not fool a text search; `coverage/requests.py`; `results/requests.txt`: all 30 requests of 13.3 and the five `bag3l/*` of 13.5 are sent by at least one test, 19 of the 35 by five tests or fewer). `coverage/map.tsv` is the map; `coverage/check.py` checks that every test it names exists (**227 distinct tests in 16 packages, 0 missing**) and, with `--run`, runs them and says which did not pass (**227 run, 227 PASS**: `results/coverage-check.txt`). Tests are named by directory and name (`internal/debugger/dapserver`: `TestX`), as that is what `go test` takes.

Status: **53 covered, 1 partial, 4 gaps** (the gaps and the partial are bold in the table).

@@run python3 -I docs/debugger_notes/E7/coverage/table.py docs/debugger_notes/E7/coverage/map.tsv@@

### 6.1 The gaps

- **G1b, "possibly on another machine".** Nothing in the suite or in the evaluations connects from a second host. What is tested is the bind (`TestNewBindsTheDocumentedAddress`: `0.0.0.0` and `[::]` bind and warn, the other forms are loopback) and a client of the same host over TCP and over a Unix socket. E2 (section 13) and this evaluation checked non-loopback binds with `ss`, on the host's own address.
- **G2b, G2c, G2d: no environment variable, no configuration file, no in-script way to turn the listener on.** No test asserts any of the three. The property holds by construction and was checked here against the built binary and by `grep` (section 5.1: the only enabling code is `--debug-listen`, parsed as a system flag; the three environment reads that are new since E2 select a directory and a theme; the configuration file has no such key and is read only by `attach` and `debug`; a script cannot declare the flag and a flag after the script is the program's), but a regression, say a new `os.Getenv` in `runDebugged`, would be caught by `listener/probe.py` and by nothing in `make test`. The cheapest tests would be one subprocess test that starts `bag3l` with `BAG3L_DEBUG_LISTEN` and the other variables set and a `debugger.yaml` with listen keys, and looks for a listening socket as `TestNoDebugFlagNoListener` does, and one that runs a script with the flag after its path. Not written (the task says not to).
- **G9a, "a program run without the flag pays nothing" (partial).** What is tested is structural (`TestProcessInterruptFastPathInlines`, `TestDebuggerIsLastFieldOfVM`, the hooks do nothing without a debugger, no listener without the flag). **The cost itself is not a test and, measured, it is not zero** (part A: +0.7 ms at start-up, +82% allocated by the initializers, and the one-CPU collector effect). No test counts the goroutines of a flag-less run, which spec 18 says is none: measured here with a `SIGQUIT` dump, the baseline has 11 goroutines and the current build 12, and the extra one is `GOMAXPROCS updater (idle)` of the `go 1.26` directive (E1 section 2.3), not the debugger's.

A walk of the claims turned up no other item without a test. Three things the walk did not do: it did not judge how thoroughly each listed test covers its claim (a covering test can be thin: `stepIn` and `stepOut` are sent by two tests of the server, `TestPauseAndContinue` and `TestSteppingRequests`, and `source`, `loadedSources` and `breakpointLocations` by one each, `TestCodeSources` and `TestCodeBreakpointLocations`); it did not walk the goals' *behavior* beyond what the tests say (E3 and E5 did that for the commands and the TUI); and the 227 tests cited are a selection, not the 1,363 of the repository.

## 7. Findings

Nothing below was fixed. Each has a reproduction.

**F1. Without the flag, an allocating program that has one CPU is 12% to 31% slower than before the debugger; the Bar of E1 fails by 15.5% on `loops`.** Section 3.1 and 3.2. Cause: the commit `3517a6f` links the TUI's packages into every `bag3l` process (their initializers allocate 64 KB more, and the live heap after a collection is 1 MB or more where it was under 1 MB), and with `GOMAXPROCS=1` the collector's mark phase then lasts the scheduler's whole 10 ms interval (47% of the run with the write barrier on, 21% before). Only with the collector (`GOGC=off`: faster than the baseline in all ten commits) and only with one CPU (all CPUs: -1.2% to -5.2%). Reproduction, without the harness (the scripts are `scripts/loops.b3` and `scripts/natcall.b3`):

```
BASE=dc90a13 CUR=5c1afed        # go build -trimpath -buildvcs=false -o bin/bag3l-<name> ./cmd/bag3l   in a checkout of each
taskset -c 3 bin/bag3l-baseline scripts/loops.b3        # 2.3 s
taskset -c 3 bin/bag3l-current  scripts/loops.b3        # 2.7 s (+16%)
GOMAXPROCS=1 ... or GOGC=off ...                         # the first keeps it, the second removes it
GODEBUG=gctrace=1 taskset -c 3 bin/bag3l-current scripts/loops.b3 2>&1 >/dev/null | grep -c '^gc '       # 133 against 112
```

`results/repro.txt` has a run of exactly this; the harness's own numbers are in section 3.1. For the user to decide: accept it (and say so in spec 18), or take the TUI's initialization out of the path of a plain run (lazy initializers, or a debugger client that is not the interpreter's binary). Whether a one-CPU container is a case to protect is a product question; the plan's method says it is.

**F2. Start-up and size.** `print(1)` takes 1.8 ms where the baseline takes 1.1 ms (+71% [+68%, +74%], +1.6 million retired instructions, +80%); the initializers of the linked packages allocate 222,912 bytes in 1,516 allocations where the baseline's allocate 122,728 in 1,079; an idle process holds 6.2 MB more resident memory; the CLI file is 19.9 MB against 11.0 MB (**+80%**, stripped **+83.8%**, +6.2 MB). Spec 18 says the DAP initialization costs "40 microseconds per process start" and that the debugger and DAP packages add to a 146 KiB growth. Reproduction: `results/startup.md`, `results/size.md`, `GODEBUG=inittrace=1 bin/bag3l-current -c 'print(1)'`.

**F3. A one-shot compile's peak RSS grows by 34% (pinned) to 39% (unpinned), not the 11% of E1** (section 3.4), because the process itself starts 6.2 MB bigger; the debug tables are +0.84 MB as in E1. Compile time (+4% to +6%) is under the 20% line.

**F4. E4's number for the attached case does not reproduce**, for the reason in F1: `loops`, default collector, one CPU: `b/a` 1.039x against E4's 1.317x (`a` is 26% slower than it was, `b` is as it was). The text of spec 18 ("1.32x for an allocating program with the default collector on one CPU (1.03x on all CPUs), because the debuggee's live heap is larger") describes what is now true of a run without the flag too.

**F5. The race detector reports 3 data races in `cmd/bag3l`'s test helper** (not in the task's list of packages, which is clean, but a race report is a finding). `go test -race -count=1 ./cmd/bag3l` (`results/race-tests-cmd.txt`): in `pty_linux_test.go`, `(*atATerminal).drained` (the helper added by `fce3d44`, "pty tests wait for the terminal to drain after exit") calls `os.File.Fd()` on the pseudo-terminal master from a goroutine of its own while another goroutine reads the same file (`startAtATerminal`, `startTUI`) or the test's cleanup closes it (`openPty`); `Fd` reads the file descriptor field that `Close` and the end of `Read` write. 14 tests of the package fail under `-race` (`TestHistoryPersistsInTheLineEditor`, `TestDebugTUIHonorsNoColor`, `TestDebugAttachedClientReceivesTheExit`, ...); the same tests pass without it. Production code is not involved; `./tests` is clean under `-race` (`results/race-tests-cmd.txt` line 1).

**F6. Flaky tests that the plan does not list.** Full suite repeated 20 times, plain and with `-tags bag3ldebug` (`run_suite_repeat.sh`, 40 package runs; `results/suite-repeat.txt`, `results/flakes.md`), then each test that failed alone and with copies of itself running (`run_flakes.sh`, `results/flakes-summary.txt`; the table is in section 4): **`TestRestartAfterTheProgramExited` (`internal/debugger/tui`) fails alone in 0.5% of its runs (1 in 190) and in 1.8% with eight copies running; `TestRealSession` (same package) fails 0.3% of its runs with eight copies running and 0 of 3,000 alone; `TestLaunchCtrlCPausesAndSignal` (`cmd/bag3l`) failed once in 40 suite runs and never alone (0 of 3,000).** Between them they failed in 5 of the 40 suite runs, so about one full run in eight has a red test that is not one of the two the plan knows. The known `TestConsoleWritesEachStopOnceInARealProgram` failed 8 times in 5,000 (1 in 625, the plan's 1 in 500) and `TestDebugEvalStress` once in the 51 full-suite passes (0 in 5,000 alone). Reproduction: `go test -count=3000 -run '^TestRestartAfterTheProgramExited$' ./internal/debugger/tui` (about 13 failures; add `-tags bag3ldebug` for 19), or `go test -count=500 ...` from eight shells at once; `OUT=... docs/debugger_notes/E7/run_flakes.sh` runs them all.

**F7. Gaps of part D**: four gaps and a partial, section 6.1.

**F8. Text that is out of date after this report** (not edited: the task says not to fix): spec lines 3 to 5 ("the final sign-off, evaluation E7, is still to run"), section 20 (the paragraph "The final sign-off, **E7**, is not done"), the first item of "Still open" in section 21, section 18 ("E7 measures this case again", the start-up figure, and the "same as flag absent" sentence), the checkbox of E7 and "State" in `docs/debugger_plan.md`; `CLAUDE.md` has no such text.

## 8. Where the spec and the plan are wrong or incomplete

1. **Spec 18, "Flag absent".** "No goroutines, sockets or per-instruction work. The remaining cost of the debugger's existence is linked code (... about 146 KiB ...) and the DAP package's initialization (... 40 microseconds per process start)." Today the linked code is 6.2 MB (stripped), a process start costs 0.7 ms and 100 KB more, and an allocating program on one CPU pays up to 31% (F1, F2). It is true that no debugger goroutine exists (a `SIGQUIT` dump of an idle process: 11 goroutines in the baseline, 12 now, the extra one being the runtime's `GOMAXPROCS updater` that the `go 1.26` directive brings) and that no socket does (`TestNoDebugFlagNoListener`).
2. **Spec 18, "Flag present".** "same as flag absent, plus the cost of executing `OpBreak` only at breakpoint sites" holds literally: `b/a` is 0.988x to 0.999x where no collector runs and 1.03x with all CPUs. "E4 measured ... 1.32x ..." should say that the case is the same for flag absent since `3517a6f`.
3. **Spec 18, last paragraph**: "The acceptance bar is no measurable regression without the flag (within run-to-run noise)" is not met for the default collector on one CPU, and the paragraph's advice (judge layout-averaged, on retired instructions) is what shows it: the A/A control is within 0.7%.
4. **Spec 18, "Debug info"**: "peak RSS of a one-shot compile +11%" is +34% to +39% now (F3); compile time "+4% to +8%" is +4.1% to +6.4%; "memory retained after compiling +122%" is +116%.
5. **The plan's E1 task** (a bar of "no slowdown above 2% without the debugger") says nothing about the collector, the number of CPUs or the command line; the three results (E1: `loops` -4.9%; E4: its `a` took 2.12 s, 7% under the baseline's 2.29 s; E7: +15.5%) are each right for the commit they measured. A line in spec 18 that says which configurations the bar is for (one CPU with the default collector is the strict one) would have caught F1 at T7.7b.
6. **Spec 19 and the plan's State** do not list the flaky tests of F6 or the helper's data race (F5).

## 9. Reproduce

Everything lives under `docs/debugger_notes/E7/` (its `README.md` lists it). `S` is a scratch directory, `R` a checkout of `5c1afed`, `BASE` a worktree of `dc90a13`.

```
git worktree add --detach $BASE dc90a1326ce8fe41a0fb2a7595d846f93e3d2d73
S=$S R=$R BASE=$BASE docs/debugger_notes/E7/setup.sh                    # harnesses, ten CLI binaries, e1compile, w4: 20 s with a warm build cache
S=$S $S/run_e7.sh > $S/results/run_e7.log 2>&1                           # part A: the seven studies, start-up, compile, E4's studies. About 55 minutes
S=$S R=$R $S/run_after.sh > $S/results/run_after.log 2>&1                # unpinned studies, the bisect, the listener probe, the coverage check, the suite 20 times. About 25 minutes
S=$S R=$R $S/run_after2.sh > $S/results/run_after2.log 2>&1              # the collector's trace, the narrowed bisect, GOMAXPROCS, reproduction. About 10 minutes
cd $R && OUT=$S/results/tests docs/debugger_notes/E7/run_tests.sh        # part B (build, vet, make test without the cache, the race run)
cd $R && OUT=$S/results/tests-repeat docs/debugger_notes/E7/run_tests_repeat.sh
cd $R && OUT=$S/results/flakes docs/debugger_notes/E7/run_flakes.sh
S=$S docs/debugger_notes/E7/tools/collect_results.sh                      # into docs/debugger_notes/E7/results
git worktree remove $BASE
```

Commands of single results: `S=$S python3 -I $S/summarize.py fib loops loops-gogcoff natcall natcall-gogcoff gen gen-gogcoff` (section 3.1), `python3 -I docs/debugger_notes/E7/coverage/check.py docs/debugger_notes/E7/coverage/map.tsv --run` (part D), `BAG3L=$S/bin/bag3l-current python3 -I docs/debugger_notes/E7/listener/probe.py` (part C).

## 10. What could not be run, and the limits

- **A second host, a second user, other operating systems**: as in E2 (section 13), the non-loopback binds were read with `ss` on this host's own addresses and Unix socket modes were read as the owner; nothing ran on macOS or Windows.
- **The sizes and times a client controls on `evaluate`, `completions` and expression `setVariable`** (E2 section 10 for the handlers that were merged later): the plan's note gave that audit to T5.4 and E7 reruns the listener checks only; **not audited here**.
- **`perf`** is not installed: no profile, no cache or front-end counters; the collector's behavior is read from `GODEBUG=gctrace=1` and the initializers' from `GODEBUG=inittrace=1`. The mechanism of F1 (the write barrier on for 47% of the run) is read from the durations of the mark phases; it was not verified by changing the live heap on purpose.
- **E1's ablation builds** (`cur-nofn`, `cur-nopos`, `cur-nodebug`) were not rebuilt: the compile figures are for the whole of the debug information, which is what the plan asks. **`SetRetainSources(true)`** (what the flag adds to a compile) was not measured.
- **One machine, one CPU model, one toolchain**; the layout control is four padded builds per tree. The bisect is of one layout per commit (the effect, 17 points, is far over the layout noise, 3 points).
- **VS Code, terminal emulators**: not run (E6 and E5 say so).
- The binary is built from a worktree of the branch (`-trimpath -buildvcs=false`); the baseline's loop address, size and normalized-code hash are E1's (`0x55b240`, 14,245 bytes, `c43c4c78...`), so the baseline is the same code as E1's.

