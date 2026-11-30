#!/bin/bash
# run_suite_repeat.sh N: the whole suite N times in a row (go test -count=1 ./..., then the same with
# -tags bag3ldebug), to see which tests fail under the load of the full suite and how often. Run it from
# the checkout under test; OUT is where the logs go (default ./e7-suite). Prints, per failing test, in how
# many of the 2N package runs it failed.
N=${1:-20}
OUT=${OUT:-./e7-suite}
mkdir -p "$OUT"
: > "$OUT/failures.txt"
for i in $(seq "$N"); do
  go test -count=1 ./... > "$OUT/plain-$i.log" 2>&1
  echo "run $i plain: exit $?" >> "$OUT/summary.txt"
  go test -count=1 -tags bag3ldebug ./... > "$OUT/tag-$i.log" 2>&1
  echo "run $i tag:   exit $?" >> "$OUT/summary.txt"
  grep -h '^--- FAIL' "$OUT/plain-$i.log" "$OUT/tag-$i.log" >> "$OUT/failures.txt"
done
echo "package runs: $((2 * N)); failing tests:"
sed 's/ (.*//' "$OUT/failures.txt" | sort | uniq -c | sort -rn
echo "(done)"
