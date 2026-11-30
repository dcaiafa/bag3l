#!/bin/bash
# run_after2.sh: the last measurements of part A, after run_after.sh: the collector's trace with the fixed
# parser, the bisect narrowed to the commit that wires the TUI into the CLI, how the slowdown depends on the
# number of Ps, and a reproduction that does not use the harness.
#   S=... R=... ./run_after2.sh > $S/results/run_after2.log 2>&1
: "${S:?set S}" "${R:?set R}"
cd "$S" || exit 1
B=$S/bin
echo "start $(date -Is)"
echo "--- the collector in the two binaries $(date -Is)"
CPUGC=${CPUGC:-15}
python3 -I $S/diag_gc.py $CPUGC $S/scripts/loops.b3 $B/bag3l-baseline $B/bag3l-646a777 $B/bag3l-current $B/bag3l-baseline $B/bag3l-646a777 $B/bag3l-current > $S/results/diag-gc-loops.txt 2>&1
python3 -I $S/diag_gc.py $CPUGC $S/scripts/natcall.b3 $B/bag3l-baseline $B/bag3l-current > $S/results/diag-gc-natcall.txt 2>&1
python3 -I $S/diag_gc.py $CPUGC $S/scripts/gen.b3 $B/bag3l-baseline $B/bag3l-current > $S/results/diag-gc-gen.txt 2>&1
echo "--- the bisect, narrowed: the commit before the TUI is wired in, and the one that wires it $(date -Is)"
R=$R COMMITS="123fbd5 f918604 3517a6f" NAME=bisect2-loops ./bisect.sh
GODEBUG_INIT=""
for c in 123fbd5 f918604 3517a6f; do
  printf '%-22s' "bag3l-$c"
  GODEBUG=inittrace=1 $B/bag3l-$c -c 'print(1)' 2>&1 | awk '/^init /{n++; bytes+=$(NF-3); allocs+=$(NF-1); t+=$5} END{printf "%d inits, %d bytes, %d allocs, %.3f ms\n", n, bytes, allocs, t}'
done >> $S/results/inittrace.txt
echo "--- the number of Ps: loops, default collector, the harness not pinning, GOMAXPROCS=N $(date -Is)"
for n in 1 2 4; do
  CPU=-1 SIB=-1 LAYOUTS="L0" ROUNDS=8 ./run_study.sh gomaxprocs-$n $S/scripts/loops.b3 360018800534 8 -env GOMAXPROCS=$n
done
python3 -I - "$S" > $S/results/gomaxprocs.md <<'PY'
import re, sys
S = sys.argv[1]
print("**The number of Ps decides it.** `loops` with the default collector, the harness not pinning anything, `GOMAXPROCS=N` in the environment (layout `L0` of each tree, the A/A copy, 8 rounds; `GOMAXPROCS=16` is the unpinned study above):\n")
print("| GOMAXPROCS | baseline median (s) | current median (s) | current against baseline (95% interval) | A/A copy |")
print("|---|---:|---:|---|---:|")
for n in (1, 2, 4):
    t = open("%s/results/gomaxprocs-%d.md" % (S, n)).read()
    def row(name):
        m = re.search(r"^\| " + re.escape(name) + r" \| ([\d.]+) \| ([\d.]+) \| [\d.]+% \| ([+-][\d.]+)% \| (\[[^\]]+\]) \|", t, re.M)
        return m.groups()
    b, c, k = row("base.L0"), row("cur.L0"), row("copy")
    print("| %d | %s | %s | **%s%%** %s | %s%% |" % (n, b[1], c[1], c[2], c[3], k[2]))
PY
cat $S/results/gomaxprocs.md
echo "--- a reproduction without the harness $(date -Is)"
python3 -I - $B $S/scripts/loops.b3 $CPUGC > $S/results/repro.txt <<'PY'
import statistics, subprocess, sys, time
B, script, cpu = sys.argv[1], sys.argv[2], sys.argv[3]
t = {"baseline": [], "current": []}
for i in range(7):
    for b in ("baseline", "current"):
        t0 = time.perf_counter()
        subprocess.run(["taskset", "-c", cpu, "%s/bag3l-%s" % (B, b), script], stdout=subprocess.DEVNULL, check=True)
        t[b].append(time.perf_counter() - t0)
print("taskset -c %s bag3l loops.b3, 7 alternating runs, wall seconds (min / median):" % cpu)
for b in t:
    print("  %-9s %.3f / %.3f" % (b, min(t[b]), statistics.median(t[b])))
print("  current / baseline (medians): %.3f" % (statistics.median(t["current"]) / statistics.median(t["baseline"])))
PY
cat $S/results/repro.txt
echo "end $(date -Is)"
