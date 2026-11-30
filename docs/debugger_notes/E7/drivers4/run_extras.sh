#!/bin/bash
# The studies of section 5 and the unpinned check of section 3.5: a watchpoint on a local variable of the
# running frame (d), and the loops program run on all CPUs. (The ablation of section 4.4 is run_ablation.sh and
# the several watchpoints of section 5.2 run_nwatch.sh; this file first held them too, and they failed at their
# warm-up, for two defects of the variants and of stores4.b3 that were fixed afterwards.)
# The loops studies use GOGC=off (the interpreter alone: section 3.5).
source "$(dirname "$0")/env.sh"
cd $W
./run_study.sh locals-stores stores.b3 10           12 --configs b,c,d,b2,c2,d2
./run_study.sh locals-loops  loops.b3  360018800534 12 --configs b,c,d,b2,c2,d2 --env GOGC=off
# the collector: loops with the default collector, the harness not pinning anything (all CPUs)
python3 mkconfig.py --script $W/scripts/loops.b3 --result 360018800534 --bin $W/bin/bag3l --configs a,b,a2,b2 > results/unpinned.study.json
./bench/bench run -config results/unpinned.study.json -runs 12 -cpu -1 -out results/unpinned.jsonl -timeout 3m 2> results/unpinned.log
for n in locals-stores locals-loops; do
  ./bench/bench report -in results/$n.jsonl -pair c/b -pair d/b -pair d/c -pair b2/b -pair c2/c -pair d2/d > results/$n.report.md
done
./bench/bench report -in results/unpinned.jsonl -pair b/a -pair a2/a -pair b2/b > results/unpinned.report.md
echo EXTRAS DONE >> results/run_extras.log
