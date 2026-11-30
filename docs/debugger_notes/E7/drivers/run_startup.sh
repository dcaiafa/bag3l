#!/bin/bash
# Start-up cost: print(1) with every binary, many rounds, pinned (hellogo is the floor of a Go process).
S=${S:?set S to the scratch directory of setup.sh}
B=$S/bin
rounds=${1:-500}
read CPU SIB < <(python3 -I $S/quietpair.py 5 2>/dev/null)
$S/bench/bench run -runs $rounds -q -cpu $CPU -sibling $SIB -script $S/scripts/hello.b3 -expect 1 \
  -out $S/results/startup.jsonl \
  -bin base=$B/bag3l-baseline -bin cur=$B/bag3l-current -bin copy=$B/bag3l-baseline-copy \
  -bin ctl126=$B/bag3l-ctl126 -bin hellogo=$B/hellogo 2> $S/results/startup.log
tail -1 $S/results/startup.log
$S/bench/bench report -in $S/results/startup.jsonl -ref base > $S/results/startup.md
