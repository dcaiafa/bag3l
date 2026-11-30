#!/bin/bash
# run_after.sh: the rest of part A (what the first results asked for), and parts B to D that need a quiet
# machine, after run_e7.sh. S, R (the current checkout) as for setup.sh.
#   S=... R=... ./run_after.sh > $S/results/run_after.log 2>&1
: "${S:?set S}" "${R:?set R}"
E7=$R/docs/debugger_notes/E7
cd "$S" || exit 1
B=$S/bin
echo "start $(date -Is)"
echo "--- fresh-process compile with the collector off $(date -Is)"
read CPU SIB < <(python3 -I $S/quietpair.py 5 2>/dev/null)
$S/bench/bench run -runs 100 -q -cpu $CPU -sibling $SIB -script $S/gen/big.b3 -expect ok -env GOGC=off \
  -out $S/results/compile-cli-pinned-gogcoff.jsonl \
  -bin base=$B/bag3l-baseline -bin cur=$B/bag3l-current -bin copy=$B/bag3l-baseline-copy -bin ctl126=$B/bag3l-ctl126 \
  2> $S/results/compile-cli-pinned-gogcoff.log
python3 -I $S/compile/analyze_compile.py $S/results/compile-cli-pinned-gogcoff.jsonl base cli > $S/results/compile-cli-pinned-gogcoff.md
$S/bench/bench report -in $S/results/startup-godebug.jsonl -ref base > $S/results/startup-godebug.md
echo "--- the same scripts with the harness not pinning anything $(date -Is)"
./run_unpinned.sh
echo "--- the collector in the two binaries $(date -Is)"
CPUGC=${CPUGC:-15}
python3 -I $S/diag_gc.py $CPUGC $S/scripts/loops.b3 $B/bag3l-baseline $B/bag3l-current $B/bag3l-ctl126 $B/bag3l-baseline $B/bag3l-current > $S/results/diag-gc-loops.txt 2>&1
python3 -I $S/diag_gc.py $CPUGC $S/scripts/natcall.b3 $B/bag3l-baseline $B/bag3l-current > $S/results/diag-gc-natcall.txt 2>&1
python3 -I $S/diag_gc.py $CPUGC $S/scripts/gen.b3 $B/bag3l-baseline $B/bag3l-current > $S/results/diag-gc-gen.txt 2>&1
echo "--- where the slowdown comes in: the CLI at ten commits $(date -Is)"
R=$R ./bisect.sh
echo "--- the same with the collector off"
R=$R NAME=bisect-loops-gogcoff ./bisect.sh -env GOGC=off
echo "--- init-time allocations, per binary $(date -Is)"
for b in $B/bag3l-baseline $B/bag3l-ctl126 $B/bag3l-8219aac $B/bag3l-496e72e $B/bag3l-f1d7bcc $B/bag3l-e1c9ea5 $B/bag3l-508c46e $B/bag3l-4ecb304 $B/bag3l-646a777 $B/bag3l-a668a03 $B/bag3l-b2826b2 $B/bag3l-5c1afed $B/bag3l-current; do
  [ -x $b ] || continue
  printf '%-22s' "$(basename $b)"
  GODEBUG=inittrace=1 $b -c 'print(1)' 2>&1 | awk '/^init /{n++; bytes+=$(NF-3); allocs+=$(NF-1); t+=$5} END{printf "%d inits, %d bytes, %d allocs, %.3f ms\n", n, bytes, allocs, t}'
done > $S/results/inittrace.txt
cat $S/results/inittrace.txt
echo "--- part C: the listener probe $(date -Is)"
BAG3L=$B/bag3l-current python3 -I $E7/listener/probe.py nolisten bind unix token gate frames output launch slow f3 > $S/results/listener.txt 2>&1
tail -2 $S/results/listener.txt
echo "--- part D: the cited tests run and pass $(date -Is)"
(cd $R && python3 -I $E7/coverage/check.py $E7/coverage/map.tsv --run) > $S/results/coverage-check.txt 2>&1
tail -3 $S/results/coverage-check.txt
echo "--- part B: the suite 20 times, and the race detector on the rest $(date -Is)"
(cd $R && OUT=$S/results/suite N=20 $E7/run_suite_repeat.sh 20) > $S/results/suite-repeat.txt 2>&1
cat $S/results/suite-repeat.txt
(cd $R && go test -race -count=1 ./tests/ ./cmd/bag3l/ > $S/results/race-tests-cmd.txt 2>&1; echo "race ./tests ./cmd/bag3l: exit $?"; tail -3 $S/results/race-tests-cmd.txt)
echo "end $(date -Is)"
