# E7: harness, probes and data

Everything that evaluation E7 ran; `docs/debugger_notes/E7.md` is the report (generated from
`report.template.md` and `results/` by `tools/build_report.py`). Nothing here is linked into the
repository's packages: the Go modules in `bench`, `bench4`, `emptygo` and `coverage/testgraph` have
their own `go.mod`, and the two files that must live inside the tree while they run (`compile/`) end
in `.txt`.

| Path | What it is |
| --- | --- |
| `setup.sh` | Builds everything in a scratch directory `S`: the harnesses, the baseline and current CLI binaries, their layout variants, the A/A copy, the control with the current `go` directive, the compile harness for both trees, E4's directory `S/w4`. |
| `run_e7.sh` | Part A, every study of E1's method and E4's harness, in order (about an hour on a quiet machine). |
| `run_after.sh`, `run_after2.sh` | What the first results asked for: the same scripts with the harness not pinning anything, the collector's trace, a bisect over commits (`drivers/bisect.sh`), the number of Ps, a reproduction without the harness; the listener probe, the coverage check, the suite twenty times. |
| `run_tests.sh`, `run_tests_repeat.sh`, `run_suite_repeat.sh`, `run_flakes.sh` | Part B: build, vet, `make test` without the cache, the race run; repetitions and the known flaky tests; the whole suite N times; how often the tests that failed in it fail alone and with copies of themselves. |
| `listener/probe.py` | Part C: E2's listener checks (and the launcher's directory) against a built binary, with raw sockets and no project code. |
| `coverage/` | Part D: `map.tsv` (goal or test-list item, status, the tests that cover it), `check.py` (every name exists; `--run` also runs them), `table.py` (the Markdown of the report), `testgraph/` and `requests.py` (which test sends which request of spec 13.3). |
| `results/` | What the runs wrote: the reports of the studies (`*.md`), the raw data (`raw/*.jsonl.gz`), the summary tables, the probe output, the logs of parts B to D, `requests.txt`. `w4/` has E4's harness reports. |
| `bench/`, `drivers/`, `scripts/`, `gen/`, `emptygo/`, `compile/` | E1's harness, drivers, benchmark programs, 5,000-line program generator, start-up floor and compile harness, taken from the appendices of `docs/debugger_notes/E1.md` with `tools/extract_appendix.py`. Changed: the drivers read `S` from the environment instead of a fixed path, and `summarize.py` imports `os` for it. New: `drivers/run_unpinned.sh`, `bisect.sh`, `diag_gc.py`. |
| `bench4/`, `drivers4/`, `scripts4/` | E4's harness (windows through an attached debugger), drivers and programs, from the appendices of `docs/debugger_notes/E4.md`. `drivers4/run_flagpresent.sh` is new. |
| `tools/` | `extract_appendix.py` (how the sources above were taken from the reports), `collect_results.sh`, `build_report.py`, `flagpresent_table.py`, `flakes_table.py`. |

## Rerun

```
S=/some/scratch                        # any file system with room; the Go build cache grows too
R=/path/to/checkout/of/the/commit/to/measure
BASE=/path/to/checkout/of/dc90a1326ce8fe41a0fb2a7595d846f93e3d2d73     # git worktree add --detach $BASE dc90a13...
S=$S R=$R BASE=$BASE docs/debugger_notes/E7/setup.sh
S=$S $S/run_e7.sh > $S/results/run_e7.log 2>&1       # nothing else should run on the machine
S=$S R=$R $S/run_after.sh > $S/results/run_after.log 2>&1
S=$S R=$R $S/run_after2.sh > $S/results/run_after2.log 2>&1
S=$S python3 -I $S/summarize.py fib loops loops-gogcoff natcall natcall-gogcoff gen gen-gogcoff   # the headline tables
cd $R && OUT=/some/dir docs/debugger_notes/E7/run_tests.sh                        # part B
BAG3L=$S/bin/bag3l-current python3 -I docs/debugger_notes/E7/listener/probe.py nolisten bind unix token gate frames output launch slow f3
python3 -I docs/debugger_notes/E7/coverage/check.py docs/debugger_notes/E7/coverage/map.tsv --run
```

The studies need `perf_event_open` for user-mode counters (`perf_event_paranoid` of at most 2), a
machine with hyperthread pairs (`quietpair.py` picks the quietest), and Linux.
