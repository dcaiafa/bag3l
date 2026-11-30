#!/bin/bash
# run_flagpresent.sh: the "flag present, attached, running freely" studies of E7, with E4's harness.
# a: no debugger; b: attached, free running (E4.md section 2.3); abase: the baseline binary, no debugger
# (so b/abase is what the debugger's existence costs against the code before this work); a2, b2: the
# A/A copies. Run it from $S/w4 (setup.sh makes it) with nothing else on the machine.
source "$(dirname "$0")/env.sh"
cd $W
X="--configs a,b,abase,a2,b2 --extra abase=$S/bin/bag3l-baseline"
./run_study.sh fib           fib.b3    3524578      30 $X
./run_study.sh stores        stores.b3 10           30 $X
./run_study.sh loops         loops.b3  360018800534 30 $X
./run_study.sh loops-gogcoff loops.b3  360018800534 24 $X --env GOGC=off
for n in fib stores loops loops-gogcoff; do
  ./bench/bench report -in results/$n.jsonl -title "$n" -pair b/a -pair b/abase -pair a/abase -pair a2/a -pair b2/b > results/$n.report.md
done
# the collector: loops with the default collector, the harness not pinning anything (all CPUs)
python3 mkconfig.py --script $W/scripts/loops.b3 --result 360018800534 --bin $W/bin/bag3l --configs a,b,a2,b2 > results/unpinned.study.json
./bench/bench run -config results/unpinned.study.json -runs 16 -cpu -1 -out results/unpinned.jsonl -timeout 3m 2> results/unpinned.log
./bench/bench report -in results/unpinned.jsonl -title unpinned -pair b/a -pair a2/a -pair b2/b > results/unpinned.report.md
echo "flag present done" >> results/run_flagpresent.log
