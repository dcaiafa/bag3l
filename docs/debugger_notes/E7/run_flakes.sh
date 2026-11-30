#!/bin/bash
# run_flakes.sh: how often the tests that failed in the repeated full suite (run_suite_repeat.sh) fail on
# their own, and with other copies of the same load running. Run it from the checkout under test.
#   cd CHECKOUT && OUT=/some/dir /path/to/run_flakes.sh
OUT=${OUT:-./e7-flakes}
mkdir -p "$OUT"
: > "$OUT/summary.txt"
one() { # name pkg test count tags(optional) copies
  local name=$1 pkg=$2 test=$3 n=$4 tags=$5 copies=${6:-1}
  local t0=$(date +%s) i
  for i in $(seq "$copies"); do
    go test -count="$n" ${tags:+-tags $tags} -run "^$test\$" "./$pkg" > "$OUT/$name-$i.log" 2>&1 &
  done
  wait
  local fails=$(cat "$OUT/$name"-*.log | grep -c '^--- FAIL')
  printf '%-58s %4d runs x %d copies: %3d failures, %d s\n' "$test ($pkg${tags:+, tags $tags})" "$n" "$copies" "$fails" $(( $(date +%s) - t0 )) | tee -a "$OUT/summary.txt"
}
one rs1 internal/debugger/tui TestRealSession 3000
one rs8 internal/debugger/tui TestRealSession 500 "" 8
one rp1 internal/debugger/tui TestRestartAfterTheProgramExited 3000
one rp1t internal/debugger/tui TestRestartAfterTheProgramExited 3000 bag3ldebug
one rp8 internal/debugger/tui TestRestartAfterTheProgramExited 500 "" 8
one rp8t internal/debugger/tui TestRestartAfterTheProgramExited 500 bag3ldebug 8
one lc1 cmd/bag3l TestLaunchCtrlCPausesAndSignal 1000
one lc4 cmd/bag3l TestLaunchCtrlCPausesAndSignal 300 "" 4
one lc4t cmd/bag3l TestLaunchCtrlCPausesAndSignal 300 bag3ldebug 4
echo "flakes done" | tee -a "$OUT/summary.txt"
