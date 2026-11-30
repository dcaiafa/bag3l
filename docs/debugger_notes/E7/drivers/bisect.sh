#!/bin/bash
# bisect.sh: where does a flag-absent slowdown of an allocating program come from? Builds the CLI at
# each commit of COMMITS (git archive of each: the repository R is only read) and times a script
# (default loops.b3, default collector) with each of them, with the baseline and its A/A copy, in
# E1's harness, pinned. Extra arguments go to `bench run` (for example -env GOGC=off).
#   S=... R=... COMMITS="8219aac 496e72e ..." ROUNDS=8 NAME=bisect-loops ./bisect.sh
: "${S:?set S}" "${R:?set R to any checkout of the repository}"
COMMITS=${COMMITS:-"8219aac 496e72e f1d7bcc e1c9ea5 508c46e 4ecb304 646a777 a668a03 b2826b2 5c1afed"}
NAME=${NAME:-bisect-loops}
SCRIPT=${SCRIPT:-$S/scripts/loops.b3}
EXPECT=${EXPECT:-360018800534}
mkdir -p "$S/bisect"
bins=""
for c in $COMMITS; do
  if [ ! -x "$S/bin/bag3l-$c" ]; then
    mkdir -p "$S/bisect/$c"
    git -C "$R" archive "$c" | tar -x -C "$S/bisect/$c"
    (cd "$S/bisect/$c" && go build -trimpath -buildvcs=false -o "$S/bin/bag3l-$c" ./cmd/bag3l) || exit 1
  fi
  bins="$bins -bin $c=$S/bin/bag3l-$c"
done
read CPU SIB < <(python3 -I "$S/quietpair.py" 5 2>/dev/null)
"$S/bench/bench" run -runs "${ROUNDS:-8}" -q -cpu "$CPU" -sibling "$SIB" -script "$SCRIPT" -expect "$EXPECT" \
  -out "$S/results/$NAME.jsonl" "$@" -bin base="$S/bin/bag3l-baseline" $bins -bin copy="$S/bin/bag3l-baseline-copy" 2> "$S/results/$NAME.log"
"$S/bench/bench" report -in "$S/results/$NAME.jsonl" -ref base > "$S/results/$NAME.md"
tail -1 "$S/results/$NAME.log"
