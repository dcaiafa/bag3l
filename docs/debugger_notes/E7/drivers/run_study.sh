#!/bin/bash
# usage: run_study.sh <name> <script> <expect> <rounds> [extra bench run flags, e.g. -env GOGC=off]
# Interleaved study of the baseline and the current build, each in LAYOUTS (default
# L0 L1 L2 L3), plus the A/A copy of the baseline and the baseline with only its go
# directive bumped. The CPU pair is the quietest one when the study starts (CPU/SIB
# override it). BENCH_FLAGS adds flags to the harness (-maxattempts, -gate, -maxstall:
# after that many discarded runs in a row the harness exits with status 3 and the
# study is resumed, from its first incomplete round, on the then quietest pair).
# RESUME=1 resumes an existing study.
# Output: results/<name>.jsonl (raw), results/<name>.log (progress), results/<name>.md (report).
S=${S:?set S to the scratch directory of setup.sh}
name=$1; script=$2; expect=$3; rounds=$4; shift 4
B=$S/bin
bins=""
for L in ${LAYOUTS:-L0 L1 L2 L3}; do
  b=$B/bag3l-baseline; c=$B/bag3l-current
  if [ $L != L0 ]; then b=$B/bag3l-baseline-$L; c=$B/bag3l-current-$L; fi
  bins="$bins -bin base.$L=$b -bin cur.$L=$c"
done
bins="$bins -bin copy=$B/bag3l-baseline-copy -bin ctl126=$B/bag3l-ctl126"
resume=""
[ -n "$RESUME" ] && resume="-resume"
saveCPU=$CPU; saveSIB=$SIB
while true; do
  if [ -n "$saveCPU" ]; then CPU=$saveCPU; SIB=${saveSIB:--2}; else read CPU SIB < <(python3 -I $S/quietpair.py 10 2>/dev/null); fi
  $S/bench/bench run -runs $rounds -cpu $CPU -sibling $SIB $BENCH_FLAGS $resume -script $script -expect "$expect" \
    -out $S/results/$name.jsonl "$@" $bins 2>> $S/results/$name.log
  rc=$?
  [ $rc -eq 0 ] && break
  if [ $rc -ne 3 ]; then echo "bench failed with status $rc" >&2; exit $rc; fi
  echo "pair $CPU+$SIB disturbed, picking another" >> $S/results/$name.log
  resume="-resume"; saveCPU=""
done
$S/bench/bench report -in $S/results/$name.jsonl -ref base.L0 -ga base -gb cur -title "$name" > $S/results/$name.md
tail -1 $S/results/$name.log
