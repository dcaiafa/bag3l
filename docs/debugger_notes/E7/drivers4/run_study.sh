#!/bin/bash
# run_study.sh NAME SCRIPT RESULT ROUNDS [mkconfig.py options...]
# Runs one study on the quietest pair of hyperthreads, and writes results/NAME.{study.json,jsonl,log,report.md}.
source "$(dirname "$0")/env.sh"
name=$1; script=$2; result=$3; rounds=$4; shift 4
eval "$(python3 $W/quietpair.py 5)"
echo "study $name: cpu=$cpu sib=$sib hcpu=$hcpu rounds=$rounds" >&2
python3 $W/mkconfig.py --script $W/scripts/$script --result $result --bin $W/bin/bag3l "$@" > $W/results/$name.study.json || exit 1
$W/bench/bench run -config $W/results/$name.study.json -runs $rounds -cpu $cpu -sibling $sib -hcpu $hcpu \
    -out $W/results/$name.jsonl -timeout 3m -maxattempts 20 ${BENCH_FLAGS} 2> $W/results/$name.log
status=$?
echo "study $name finished with status $status" >> $W/results/$name.log
exit $status
