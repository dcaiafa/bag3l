#!/usr/bin/env bash
# e5.sh: the E5 driver. It drives the real TUI of bag3l (debug and attach) inside tmux and
# records, for each key of spec 16.3 and each requirement of 16.4, whether it worked.
#
#   BAG3L=/path/to/bag3l ./e5.sh [-o OUTDIR] [-m "120x40:off 80x24:on"] [scenario ...]
#
# A configuration is SIZE:EXTENDED_KEYS (tmux's extended-keys option: off, on). The default
# matrix is the four of 120x40 and 80x24, each with extended-keys off and on. With no
# scenario named, all run. The results go to OUTDIR/results.tsv (CONFIG, ID, PASS|FAIL|NOTRUN,
# evidence), the captured frames to OUTDIR/frames/, and the screen of each failure to
# OUTDIR/fail-CONFIG-ID.txt. See README.md.
set -u
export LC_ALL=C.UTF-8

HERE=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
BAG3L=${BAG3L:?set BAG3L to the bag3l binary (go build -o /some/dir/bag3l ./cmd/bag3l)}
OUT=$HERE/out
MATRIX="120x40:off 120x40:on 80x24:off 80x24:on"
while getopts o:m: opt; do
  case $opt in
    o) OUT=$OPTARG ;;
    m) MATRIX=$OPTARG ;;
    *) exit 2 ;;
  esac
done
shift $((OPTIND - 1))
SCENARIOS=("$@")

mkdir -p "$OUT"
OUT=$(cd "$OUT" && pwd)
WORK=$OUT/work
RESULTS=$OUT/results.tsv
SOCK=${SOCK:-e5-$$}
export BAG3L OUT WORK RESULTS SOCK

# shellcheck source=lib.sh
source "$HERE/lib.sh"
# shellcheck source=scenarios.sh
source "$HERE/scenarios.sh"

# The programs: the samples, and the generated 5,000-line file.
rm -rf "$WORK"
mkdir -p "$WORK"
cp "$HERE"/samples/*.b3 "$HERE"/samples/*.cmds "$WORK"/
"$HERE/samples/gen_big.sh" "$WORK/big.b3"
: >"$RESULTS"

trap cleanup_server EXIT

all_scenarios=$(declare -F | awk '$3 ~ /^sc_/ { sub(/^sc_/, "", $3); print $3 }' | sort)
[ ${#SCENARIOS[@]} -eq 0 ] && mapfile -t SCENARIOS <<<"$all_scenarios"

for cfg in $MATRIX; do
  size=${cfg%%:*}
  EK=${cfg##*:}
  W=${size%x*}
  H=${size#*x}
  CONFIG=$size-ek-$EK
  export W H EK CONFIG
  echo "== $CONFIG ($("$TMUX_BIN" -V), extended-keys $EK)"
  boot "$EK"
  for sc in "${SCENARIOS[@]}"; do
    echo "-- $sc"
    "sc_$sc"
    tm kill-session -t "$SESS" 2>/dev/null || true
  done
done
cleanup_server
echo "results: $RESULTS"
awk -F'\t' '{ n[$3]++ } END { for (k in n) printf "%s=%d ", k, n[k]; print "" }' "$RESULTS"
