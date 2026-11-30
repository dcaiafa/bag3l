#!/bin/bash
# The four main studies, one after the other. Each is a/b/c with their A/A copies.
source "$(dirname "$0")/env.sh"
cd $W
./run_study.sh fib        fib.b3    3524578      30
./run_study.sh stores     stores.b3 10           30
./run_study.sh loops      loops.b3  360018800534 30
./run_study.sh loops-gogcoff loops.b3 360018800534 24 --env GOGC=off
for n in fib stores loops loops-gogcoff; do
  ./bench/bench report -in results/$n.jsonl -title "$n" -pair c/b -pair b/a -pair c/a -pair a2/a -pair b2/b -pair c2/c > results/$n.report.md
done
echo ALL DONE >> results/run_all.log
