#!/usr/bin/env bash
# Runs the scripted nvim-dap sessions of evaluation E6 (see README.md in this directory).
#
#   docs/debugger_notes/E6/run.sh                 all the sessions
#   E6_SCENARIOS="main exception" docs/debugger_notes/E6/run.sh
#
# For each session it starts a debuggee (bag3l --debug-listen=0), a recording proxy that is
# in front of it on the port of the snippet of spec 13.6 (4711), and a headless nvim that runs
# session.lua. It touches nothing outside its work directory: nvim's config, data, state and
# cache directories are under it too. It exits with status 1 if any session fails.
#
# Environment: E6_WORK (the work directory; default a new one under $TMPDIR), E6_PORT (default
# 4711), E6_SCENARIOS, NVIM_DAP_DIR (a checkout of nvim-dap; default: the pinned commit is
# fetched into the work directory), E6_NVIM (the nvim to run; default nvim). Not NVIM: nvim sets
# that one itself in the programs it runs from a terminal, and the script unsets it.

set -u -o pipefail

HERE=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
REPO=$(cd "$HERE/../../.." && pwd)
WORK=${E6_WORK:-$(mktemp -d "${TMPDIR:-/tmp}/e6.XXXXXX")}
PORT=${E6_PORT:-4711}
NVIM_BIN=${E6_NVIM:-nvim}
SCENARIOS=${E6_SCENARIOS:-"main relative srcref ambiguous ambiguous_absolute exception terminate unix coroutine reattach"}
NVIM_DAP_COMMIT=cfa2d58f4537aca6ca83e2de1a0d9f1491121264
NVIM_DAP_DIR=${NVIM_DAP_DIR:-$WORK/nvim-dap}
BIN=$WORK/bin
OUT=$WORK/out

die() { echo "run.sh: $*" >&2; exit 2; }

command -v "$NVIM_BIN" >/dev/null || die "NOT VERIFIED: $NVIM_BIN is not installed"
command -v go >/dev/null || die "go is not installed"
command -v git >/dev/null || die "git is not installed"

# The port of the snippet must be free: the proxy takes it, as the debuggee would.
if (exec 3<>"/dev/tcp/127.0.0.1/$PORT") 2>/dev/null; then
  die "port $PORT is in use; set E6_PORT to another (the snippet's port is rewritten to it)"
fi

mkdir -p "$BIN" "$OUT" "$WORK/xdg/config" "$WORK/xdg/data" "$WORK/xdg/state" "$WORK/xdg/cache"
echo "work directory: $WORK"

echo "== building bag3l and dapproxy"
(cd "$REPO" && go build -o "$BIN/bag3l" ./cmd/bag3l && go build -o "$BIN/dapproxy" ./docs/debugger_notes/E6/dapproxy) \
  || die "the build failed"

if [ ! -d "$NVIM_DAP_DIR/lua/dap" ]; then
  echo "== fetching nvim-dap at $NVIM_DAP_COMMIT"
  git init -q "$NVIM_DAP_DIR" \
    && git -C "$NVIM_DAP_DIR" fetch -q --depth 1 https://github.com/mfussenegger/nvim-dap "$NVIM_DAP_COMMIT" \
    && git -C "$NVIM_DAP_DIR" checkout -q FETCH_HEAD \
    || die "NOT VERIFIED: nvim-dap is not installed and could not be fetched (set NVIM_DAP_DIR to a checkout)"
fi
echo "nvim: $("$NVIM_BIN" --version | head -1), nvim-dap: $(git -C "$NVIM_DAP_DIR" rev-parse --short HEAD 2>/dev/null || echo unknown)"

# Nothing of the user's nvim is read or written, and a headless nvim started from a terminal of
# another nvim does not know of it.
unset NVIM NVIM_LISTEN_ADDRESS
export XDG_CONFIG_HOME=$WORK/xdg/config XDG_DATA_HOME=$WORK/xdg/data
export XDG_STATE_HOME=$WORK/xdg/state XDG_CACHE_HOME=$WORK/xdg/cache

# The configuration is the one of the repository, with the snippet's port if it is not 4711.
sed "s/port = 4711/port = $PORT/" "$HERE/init.lua" > "$WORK/init.lua"

# wait_for FILE PATTERN: waits until the file has a line that matches, up to 10 seconds.
wait_for() {
  local i
  for i in $(seq 1 200); do
    grep -q -- "$2" "$1" 2>/dev/null && return 0
    sleep 0.05
  done
  return 1
}

# The socket directory of the session that uses Unix sockets: a short path (the limit is about
# 100 characters), private.
UNIXDIR=
trap '[ -z "$UNIXDIR" ] || rm -rf "$UNIXDIR"' EXIT

failed=0

run_scenario() {
  local name=$1 ws=$WORK/ws/$1 program buffer want_exit want_stdout source_refs=0
  local listen=0 proxy_listen="127.0.0.1:$PORT" pipe=
  rm -rf "$ws"; mkdir -p "$ws"
  case $name in
    main)      cp "$HERE/prog.b3" "$ws/"; program=$ws/prog.b3; buffer=$ws/prog.b3
               want_exit=0; want_stdout=$'start\ntotal 102' ;;
    relative)  cp "$HERE/prog.b3" "$ws/"; program=prog.b3; buffer=$ws/prog.b3
               want_exit=0; want_stdout=$'start\ntotal 63' ;;
    srcref)    cp "$HERE/prog.b3" "$ws/"; program=prog.b3; buffer=$ws/prog.b3; source_refs=1
               want_exit=0; want_stdout=$'start\ntotal 63' ;;
    ambiguous) cp -r "$HERE/fm/." "$ws/"; program=main.b3; buffer=$ws/main.b3
               want_exit=0; want_stdout=p ;;
    ambiguous_absolute)
               cp -r "$HERE/fm/." "$ws/"; program=$ws/main.b3; buffer=$ws/main.b3
               want_exit=0; want_stdout=p ;;
    exception|terminate)
               cp "$HERE/fail.b3" "$ws/"; program=$ws/fail.b3; buffer=$ws/fail.b3
               want_exit=1; want_stdout=before ;;
    coroutine) cp "$HERE/co.b3" "$ws/"; program=$ws/co.b3; buffer=$ws/co.b3
               want_exit=0; want_stdout=$'worker 42\ndone' ;;
    reattach)  cp "$HERE/sleeper.b3" "$ws/"; program=$ws/sleeper.b3; buffer=$ws/sleeper.b3
               want_exit=1; want_stdout=ready ;;
    unix)      cp "$HERE/fail.b3" "$ws/"; program=$ws/fail.b3; buffer=$ws/fail.b3
               UNIXDIR=$(mktemp -d "${XDG_RUNTIME_DIR:-/tmp}/e6u.XXXXXX")
               listen=unix:$UNIXDIR/debuggee.sock; proxy_listen=unix:$UNIXDIR/proxy.sock; pipe=$UNIXDIR/proxy.sock
               want_exit=1; want_stdout=before ;;
    *) die "no session called $name" ;;
  esac

  echo
  echo "== session $name: bag3l --debug-listen=$listen $program (in $ws)"
  local dbg_out=$OUT/$name.debuggee.stdout dbg_err=$OUT/$name.debuggee.stderr
  local wire=$OUT/$name.wire.log nvim_log=$OUT/$name.nvim.log
  : > "$dbg_out"; : > "$dbg_err"

  (cd "$ws" && exec "$BIN/bag3l" --debug-listen="$listen" "$program") >"$dbg_out" 2>"$dbg_err" &
  local dbg=$!
  wait_for "$dbg_err" "debugger listening on" || { echo "the debuggee did not start: $(cat "$dbg_err")"; kill "$dbg" 2>/dev/null; failed=1; return; }
  local addr token
  addr=$(sed -n 's/^bag3l: debugger listening on \([^ ]*\) token=.*/\1/p' "$dbg_err")
  token=$(sed -n 's/.* token=\(.*\)$/\1/p' "$dbg_err")
  echo "the debuggee listens on $addr"

  "$BIN/dapproxy" -listen "$proxy_listen" -target "$addr" >"$wire" 2>&1 &
  local proxy=$!
  wait_for "$wire" "dapproxy: listening" || { echo "the proxy did not start: $(cat "$wire")"; kill "$dbg" "$proxy" 2>/dev/null; failed=1; return; }

  (cd "$ws" && E6_SCENARIO=$name E6_PROG=$buffer E6_TOKEN=$token NVIM_DAP_DIR=$NVIM_DAP_DIR \
    E6_SOURCE_REFERENCES=$source_refs E6_PIPE=$pipe timeout 90 "$NVIM_BIN" --headless --clean -u "$WORK/init.lua" \
    -c "luafile $HERE/session.lua" </dev/null) >"$nvim_log" 2>&1
  local nvim_rc=$?

  # The session has ended: stop the proxy, which writes its summary, and see what became of the debuggee.
  sleep 0.2
  kill -TERM "$proxy" 2>/dev/null; wait "$proxy"; local proxy_rc=$?
  local i
  for i in $(seq 1 100); do kill -0 "$dbg" 2>/dev/null || break; sleep 0.1; done
  local dbg_rc
  if kill -0 "$dbg" 2>/dev/null; then kill "$dbg"; wait "$dbg" 2>/dev/null; dbg_rc=killed; else wait "$dbg"; dbg_rc=$?; fi

  cp "$XDG_STATE_HOME/nvim/dap.log" "$OUT/$name.dap.log" 2>/dev/null
  sed -i -e "s/$token/<token>/g" -e "s|$WORK|<work>|g" "$dbg_err" "$wire" "$nvim_log" "$dbg_out" "$OUT/$name.dap.log" 2>/dev/null

  echo "-- what nvim said ($nvim_log)"
  cat "$nvim_log"
  echo "-- the wire, as the proxy saw it; frames cut at 200 characters ($wire has them whole)"
  cut -c1-200 "$wire" | grep -v '^# *$'
  echo "-- the debuggee: exit status $dbg_rc, stdout:"
  sed 's/^/   | /' "$dbg_out"
  echo "-- the debuggee's stderr:"
  sed 's/^/   | /' "$dbg_err"

  local verdict=PASS reasons=""
  [ "$nvim_rc" = 0 ] || { verdict=FAIL; reasons="$reasons nvim-checks-failed(rc=$nvim_rc)"; }
  [ "$proxy_rc" = 0 ] || { verdict=FAIL; reasons="$reasons schema-violations(rc=$proxy_rc)"; }
  [ "$dbg_rc" = "$want_exit" ] || { verdict=FAIL; reasons="$reasons debuggee-exit($dbg_rc,want $want_exit)"; }
  [ "$(cat "$dbg_out")" = "$want_stdout" ] || { verdict=FAIL; reasons="$reasons debuggee-stdout"; }
  # The debuggee reports an error of its own on stderr with this prefix; none is expected.
  ! grep -q '^bag3l: debugger: ' "$dbg_err" || { verdict=FAIL; reasons="$reasons debuggee-logged-an-error"; }
  echo "RESULT $name: $verdict$reasons"
  [ "$verdict" = PASS ] || failed=1
}

for s in $SCENARIOS; do
  run_scenario "$s"
done

echo
echo "logs: $OUT"
exit "$failed"
