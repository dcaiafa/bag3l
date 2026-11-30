#!/bin/bash
# run_tests_repeat.sh: part B of E7, the repetitions. Run it from the checkout under test.
#   cd CHECKOUT && OUT=/some/dir /path/to/run_tests_repeat.sh
# 5 more runs of `make test` (no cache), 5 more of the race run, and the two known flaky tests many
# times each (rates are compared with the plan's: about 1 in 500 for the TUI test).
OUT=${OUT:-./e7-tests-repeat}
mkdir -p "$OUT"
: > "$OUT/summary.txt"
for i in 1 2 3 4 5; do
  GOFLAGS=-count=1 make test > "$OUT/make-test-$i.log" 2>&1
  echo "make test run $i: exit $?, ok lines $(grep -c '^ok ' "$OUT/make-test-$i.log"), FAIL lines $(grep -c '^FAIL\|^--- FAIL' "$OUT/make-test-$i.log")" | tee -a "$OUT/summary.txt"
done
for i in 1 2 3 4 5; do
  go test -race -count=1 ./internal/fiber/... ./internal/vm/... ./internal/debugger/... > "$OUT/race-$i.log" 2>&1
  echo "race run $i: exit $?, ok lines $(grep -c '^ok ' "$OUT/race-$i.log"), FAIL lines $(grep -c '^FAIL\|^--- FAIL' "$OUT/race-$i.log"), race reports $(grep -c 'WARNING: DATA RACE' "$OUT/race-$i.log")" | tee -a "$OUT/summary.txt"
done
go test -count=5000 -run '^TestConsoleWritesEachStopOnceInARealProgram$' ./internal/debugger/tui > "$OUT/flake-tui.log" 2>&1
echo "TestConsoleWritesEachStopOnceInARealProgram x5000: exit $?, failures $(grep -c '^--- FAIL' "$OUT/flake-tui.log")" | tee -a "$OUT/summary.txt"
go test -count=5000 -run '^TestDebugEvalStress$' ./tests > "$OUT/flake-evalstress.log" 2>&1
echo "TestDebugEvalStress x5000: exit $?, failures $(grep -c '^--- FAIL' "$OUT/flake-evalstress.log")" | tee -a "$OUT/summary.txt"
go test -race -count=1000 -run '^TestDebugEvalStress$' ./tests > "$OUT/flake-evalstress-race.log" 2>&1
echo "TestDebugEvalStress -race x1000: exit $?, failures $(grep -c '^--- FAIL' "$OUT/flake-evalstress-race.log"), race reports $(grep -c 'WARNING: DATA RACE' "$OUT/flake-evalstress-race.log")" | tee -a "$OUT/summary.txt"
echo "repeat done" | tee -a "$OUT/summary.txt"
