#!/usr/bin/env bash
# Times the benchmark programs of this directory with the bag3l CLI.
#
#   bench/run.sh [SCRIPT.b3 ...]      (default: every *.b3 here)
#
# Environment:
#   BAG3L   the binary to time. Default: build ./cmd/bag3l into a temporary
#           directory, so that the working tree is what is measured.
#   RUNS    runs of each program (default 5). The minimum and the median of
#           the wall time are printed.
#   PREFIX  a command to run the binary under, e.g. PREFIX="taskset -c 0" for
#           the one-CPU case of docs/debugger_notes/E7.md.
#
# One build's wall time moves by about 3% with the layout of the code alone
# (docs/debugger_notes/E1.md): this is a quick look, and a claim needs the
# harness of docs/debugger_notes/E7.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
root=$(dirname "$here")
runs=${RUNS:-5}

bin=${BAG3L:-}
if [ -z "$bin" ]; then
	tmp=$(mktemp -d)
	trap 'rm -rf "$tmp"' EXIT
	bin=$tmp/bag3l
	(cd "$root" && go build -o "$bin" ./cmd/bag3l)
fi

if [ $# -eq 0 ]; then
	set -- "$here"/*.b3
fi

printf '%-12s %10s %10s   (%d runs%s)\n' program 'min (s)' 'median (s)' "$runs" "${PREFIX:+, under $PREFIX}"
for script in "$@"; do
	times=()
	for _ in $(seq "$runs"); do
		start=$(date +%s%N)
		# shellcheck disable=SC2086
		${PREFIX:-} "$bin" "$script" > /dev/null
		end=$(date +%s%N)
		times+=($(((end - start) / 1000)))
	done
	sorted=($(printf '%s\n' "${times[@]}" | sort -n))
	min=${sorted[0]}
	median=${sorted[$((runs / 2))]}
	printf '%-12s %10s %10s\n' "$(basename "$script" .b3)" \
		"$(printf '%d.%03d' $((min / 1000000)) $((min % 1000000 / 1000)))" \
		"$(printf '%d.%03d' $((median / 1000000)) $((median % 1000000 / 1000)))"
done
