#!/bin/bash
# run_e7.sh: part A of E7, every study in one run (about an hour on a quiet machine; nothing else
# should run meanwhile). S is the scratch directory that setup.sh made.
#   S=/some/scratch ./run_e7.sh > $S/results/run_e7.log 2>&1
: "${S:?set S to the scratch directory of setup.sh}"
cd "$S" || exit 1
echo "start $(date -Is)"
run() { echo "--- $1 $(date -Is)"; ./run_study.sh "$@"; }
# flag absent, E1's method: baseline against the current build, four layouts each, the A/A copy and
# the baseline with the go directive of the current tree
run fib             $S/scripts/fib.b3     3524578       20
run loops           $S/scripts/loops.b3   360018800534  16
run loops-gogcoff   $S/scripts/loops.b3   360018800534  14 -env GOGC=off
run natcall         $S/scripts/natcall.b3 96000000      12
run natcall-gogcoff $S/scripts/natcall.b3 96000000      12 -env GOGC=off
run gen             $S/scripts/gen.b3     4499998500000 12
run gen-gogcoff     $S/scripts/gen.b3     4499998500000 12 -env GOGC=off
# start-up, and compile time and memory of the always-on debug information
echo "--- startup $(date -Is)"; ./run_startup.sh 500
echo "--- retained heap $(date -Is)"
for t in base cur; do echo "== $t"; $S/bin/e1compile-$t -retained $S/gen/big.b3; done > $S/results/retained.txt 2>&1
$S/bin/e1compile-base -retained $S/gen/disasm/main.b3 >> $S/results/retained.txt 2>&1
$S/bin/e1compile-cur -retained $S/gen/disasm/main.b3 >> $S/results/retained.txt 2>&1
./run_compile_all.sh
# flag present, attached and running freely: E4's harness
echo "--- flag present $(date -Is)"
(cd $S/w4 && ./run_flagpresent.sh)
echo "end $(date -Is)"
