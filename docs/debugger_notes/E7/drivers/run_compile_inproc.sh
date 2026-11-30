#!/bin/bash
# In-process compiles (e1compile, no VM): n compiles per process, interleaved processes.
# usage: run_compile_inproc.sh <name> <program.b3> <rounds> <compiles per process> [-gc]
S=${S:?set S to the scratch directory of setup.sh}
B=$S/bin
name=$1; prog=$2; rounds=$3; n=$4; shift 4
read CPU SIB < <(python3 -I $S/quietpair.py 5 2>/dev/null)
bins="-bin base=$B/e1compile-base -bin cur=$B/e1compile-cur -bin copy=$B/e1compile-base-copy"
for v in nofn nopos nodebug; do [ -x $B/e1compile-cur-$v ] && bins="$bins -bin cur-$v=$B/e1compile-cur-$v"; done
$S/bench/bench run -runs $rounds -q -cpu $CPU -sibling $SIB -keepout -out $S/results/$name.jsonl \
  -arg -n -arg $n ${1:+-arg $1} -arg $prog $bins 2> $S/results/$name.log
tail -1 $S/results/$name.log
python3 -I $S/compile/analyze_compile.py $S/results/$name.jsonl base inproc > $S/results/$name.md
