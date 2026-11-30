#!/bin/bash
# setup.sh: builds everything evaluation E7 measures, in a scratch directory.
#
#   S=/some/scratch R=/path/to/current/checkout BASE=/path/to/baseline/checkout ./setup.sh
#
# S     scratch directory (any file system with room: a few hundred MB plus the Go build cache)
# R     a checkout of the commit to measure ("current"); only read
# BASE  a checkout of the baseline commit dc90a1326ce8fe41a0fb2a7595d846f93e3d2d73; only read
#       (git worktree add --detach $BASE dc90a1326ce8fe41a0fb2a7595d846f93e3d2d73)
#
# Afterwards $S/bin has the CLI binaries of E1's method (names as in E1.md), $S/w4 is the
# directory of E4's harness (env.sh, bench, bin/bag3l and bin/bag3l.copy, scripts), and $S has the
# drivers of E1. Every CLI binary is built with -trimpath -buildvcs=false, so that two builds
# differ by code only.
set -eu
D=$(cd "$(dirname "$0")" && pwd)
: "${S:?set S to the scratch directory}" "${R:?set R to the checkout of the current commit}" "${BASE:?set BASE to the checkout of the baseline}"
mkdir -p "$S"/{bin,results,gen,layouts,compile,emptygo,scripts,bench,base,cur} "$S"/w4/{bin,scripts,results,bench}
B=$S/bin
BUILD="go build -trimpath -buildvcs=false"

echo "== harness of E1 and the drivers"
cp "$D"/bench/{go.mod,main.go,sys_linux.go,stats.go} "$S/bench/"
(cd "$S/bench" && go build -o bench .)
cp "$D"/scripts/* "$S/scripts/"
cp "$D"/drivers/* "$S/"
cp "$D"/drivers/analyze_compile.py "$S/compile/"
cp "$D"/drivers/mklayout.py "$D"/drivers/normdis.py "$S/layouts/"
cp "$D"/gen/gen.py "$S/gen/"
cp "$D/run_e7.sh" "$S/"
chmod +x "$S"/*.sh

echo "== the CLI binaries: baseline, current, the A/A copy, and the baseline with the go directive of the current tree"
(cd "$BASE" && $BUILD -o "$B/bag3l-baseline" ./cmd/bag3l)
(cd "$R" && $BUILD -o "$B/bag3l-current" ./cmd/bag3l)
cp "$B/bag3l-baseline" "$B/bag3l-baseline-copy"
# ctl126: the baseline sources with only the go directive of the current go.mod, through -modfile
# (nothing in the checkout is edited)
GOV=$(awk '$1=="go"{print $2}' "$R/go.mod")
sed "s/^go .*/go $GOV/" "$BASE/go.mod" > "$S/ctl126.mod"
cp "$BASE/go.sum" "$S/ctl126.sum"
(cd "$BASE" && $BUILD -modfile="$S/ctl126.mod" -o "$B/bag3l-ctl126" ./cmd/bag3l)

echo "== layouts L1..L3 (pad sizes 1, 9, 68) of both trees, through go build -overlay"
for spec in L1:1 L2:9 L3:68; do
  L=${spec%:*}; n=${spec#*:}
  python3 "$S/layouts/mklayout.py" "$BASE/internal/vm/vm.go" "$n" "$S/layouts/base-vm-$L.go" "$S/layouts/base-overlay-$L.json"
  (cd "$BASE" && $BUILD -overlay="$S/layouts/base-overlay-$L.json" -o "$B/bag3l-baseline-$L" ./cmd/bag3l)
  python3 "$S/layouts/mklayout.py" "$R/internal/vm/vm.go" "$n" "$S/layouts/cur-vm-$L.go" "$S/layouts/cur-overlay-$L.json"
  (cd "$R" && $BUILD -overlay="$S/layouts/cur-overlay-$L.json" -o "$B/bag3l-current-$L" ./cmd/bag3l)
done

echo "== the interpreter loop: address, size and the hash of its normalized code, per binary"
for b in "$B"/bag3l-baseline "$B"/bag3l-baseline-L? "$B"/bag3l-current "$B"/bag3l-current-L? "$B"/bag3l-ctl126; do
  printf '%-28s ' "$(basename "$b")"
  go tool nm -n -size "$b" | grep 'resumeWithoutRecovery$' | tr '\n' ' '
  python3 "$S/layouts/normdis.py" "$b"
done > "$S/results/layouts.txt"
cat "$S/results/layouts.txt"

echo "== hellogo (the floor of a Go process), the generated program, the repo's largest program"
cp "$D"/emptygo/{main.go,go.mod} "$S/emptygo/"
(cd "$S/emptygo" && go build -trimpath -o "$B/hellogo" .)
python3 "$S/gen/gen.py" 5000 > "$S/gen/big.b3"
mkdir -p "$S/gen/disasm/greet"
cp "$R/tests/testdata/disasm/main.b3" "$S/gen/disasm/"
cp "$R/tests/testdata/disasm/greet.b3" "$S/gen/disasm/greet/"
wc -l "$S/gen/big.b3" "$S/gen/disasm/main.b3" "$S/gen/disasm/greet/greet.b3"

echo "== scratch trees for the compile harness (git archive; the checkouts are not touched)"
git -C "$BASE" archive HEAD | tar -x -C "$S/base"
git -C "$R" archive HEAD | tar -x -C "$S/cur"
for t in base cur; do
  mkdir -p "$S/$t/cmd/e1compile"
  cp "$D/compile/e1compile_main.go.txt" "$S/$t/cmd/e1compile/main.go"
done
cp "$D/compile/zz_e1stats_base.go.txt" "$S/base/internal/vm/zz_e1stats.go"
cp "$D/compile/zz_e1stats_cur.go.txt" "$S/cur/internal/vm/zz_e1stats.go"
for t in base cur; do (cd "$S/$t" && $BUILD -o "$B/e1compile-$t" ./cmd/e1compile); done
cp "$B/e1compile-base" "$B/e1compile-base-copy"

echo "== E4's harness and drivers (the directory W of E4.md section 9 is \$S/w4)"
W=$S/w4
cp "$D"/bench4/{go.mod,main.go,sys_linux.go,stats.go} "$W/bench/"
(cd "$W/bench" && go build -o bench .)
cp "$D"/scripts4/* "$W/scripts/"
cp "$D"/drivers4/* "$W/"
chmod +x "$W"/*.sh
cat > "$W/env.sh" <<EOF
export S=$S W=$W R=$R
EOF
cp "$B/bag3l-current" "$W/bin/bag3l"
cp "$B/bag3l-current" "$W/bin/bag3l.copy"
sha256sum "$B"/bag3l-* | sed "s|$B/||"
echo "setup done"
