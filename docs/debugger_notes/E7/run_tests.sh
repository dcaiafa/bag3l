#!/bin/bash
# run_tests.sh: part B of E7. Run it from a checkout of the commit under test, with nothing else
# on the machine; OUT is a directory for the logs (default ./e7-tests).
#
#   cd CHECKOUT && OUT=/some/dir /path/to/run_tests.sh
#
# Writes OUT/{build,vet,make-test,race}.log and OUT/summary.txt (the lines of `go test` that start
# with ok, FAIL, --- FAIL, panic or WARNING: DATA RACE, and the wall time of each step).
OUT=${OUT:-./e7-tests}
mkdir -p "$OUT"
: > "$OUT/summary.txt"
step() { # name command...
  local name=$1; shift
  local t0=$(date +%s)
  "$@" > "$OUT/$name.log" 2>&1
  local rc=$?
  echo "== $name: exit $rc, $(( $(date +%s) - t0 )) s ($*)" | tee -a "$OUT/summary.txt"
  grep -E '^(FAIL|--- FAIL|panic:|WARNING: DATA RACE)|^ok |^\?|exit status' "$OUT/$name.log" \
    | grep -v '^?' | sed 's/\t[0-9.]*s$//' | sort | uniq -c | sort -rn | head -80 >> "$OUT/summary.txt"
  echo "   ok lines: $(grep -c '^ok ' "$OUT/$name.log")  FAIL lines: $(grep -c '^FAIL' "$OUT/$name.log")  race reports: $(grep -c 'WARNING: DATA RACE' "$OUT/$name.log")" | tee -a "$OUT/summary.txt"
}
git rev-parse HEAD | tee -a "$OUT/summary.txt"
go version | tee -a "$OUT/summary.txt"
step build go build ./...
step vet go vet ./...
step make-test env GOFLAGS=-count=1 make test   # -count=1: no cached results
step race go test -race -count=1 ./internal/fiber/... ./internal/vm/... ./internal/debugger/...
echo "tests done" | tee -a "$OUT/summary.txt"
