#!/bin/bash
# Compile + run of a program whose main does nothing, with the real CLI binaries.
# usage: run_compile_cli.sh <name> <program.b3> <expect> <rounds> <pinned|unpinned>
S=${S:?set S to the scratch directory of setup.sh}
B=$S/bin
name=$1; prog=$2; expect=$3; rounds=$4; mode=$5
if [ "$mode" = pinned ]; then read CPU SIB < <(python3 -I $S/quietpair.py 5 2>/dev/null); pin="-cpu $CPU -sibling $SIB"; else pin="-cpu -1"; fi
$S/bench/bench run -runs $rounds -q $pin -script $prog -expect "$expect" -out $S/results/$name.jsonl \
  -bin base=$B/bag3l-baseline -bin cur=$B/bag3l-current -bin copy=$B/bag3l-baseline-copy -bin ctl126=$B/bag3l-ctl126 \
  2> $S/results/$name.log
tail -1 $S/results/$name.log
python3 -I $S/compile/analyze_compile.py $S/results/$name.jsonl base cli > $S/results/$name.md
