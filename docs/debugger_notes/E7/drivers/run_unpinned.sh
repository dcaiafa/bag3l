#!/bin/bash
# run_unpinned.sh: the allocating scripts of E1's method with the harness not pinning anything (all
# CPUs, the collector's threads on other cores: what a user sees). Same binaries, layouts and A/A
# copy as run_study.sh; no foreign-load filter (a pinned CPU is what it needs), so the machine must
# be quiet. Names: <script>-unpinned.
: "${S:?set S to the scratch directory of setup.sh}"
cd "$S" || exit 1
R=${ROUNDS:-12}
run() { echo "--- $1 $(date -Is)"; CPU=-1 SIB=-1 ./run_study.sh "$@"; }
run loops-unpinned   $S/scripts/loops.b3   360018800534  $R
run natcall-unpinned $S/scripts/natcall.b3 96000000      $R
run gen-unpinned     $S/scripts/gen.b3     4499998500000 $R
