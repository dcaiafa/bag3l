#!/usr/bin/env bash
# realclient.sh: the checks that `tmux send-keys` cannot make, with a real tmux client.
#
#   BAG3L=/path/to/bag3l XDG_RUNTIME_DIR=... ./realclient.sh [-o OUTDIR] [-e off|on]
#
# send-keys hands a key to the pane without going through the key tables of tmux (the prefix) or
# its input parser (extended keys, the mouse, the timing of Esc). Here a tmux client runs in a pty
# (attach_client.py), and the bytes of an xterm are written to its terminal. The checks:
#   prefix   Ctrl-b is the prefix of tmux: it is swallowed; Ctrl-b Ctrl-b sends one; PgUp does not need it
#   mouse    the mouse reports of the terminal reach the TUI through tmux's own forwarding
#   keys     the bytes of F1, F5, F10, F11, Shift-F11 and Ctrl-c as an xterm sends them
#   esc      the time that a lone Esc takes (escape-time of tmux plus the decoder of the TUI)
#   extkeys  with extended-keys on, an xterm that honors modifyOtherKeys sends Ctrl-c as CSI 27;5;99~
set -u
export LC_ALL=C.UTF-8
HERE=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
BAG3L=${BAG3L:?set BAG3L to the bag3l binary}
OUT=$HERE/out
EK=off
while getopts o:e: opt; do
  case $opt in
    o) OUT=$OPTARG ;;
    e) EK=$OPTARG ;;
    *) exit 2 ;;
  esac
done
mkdir -p "$OUT"
OUT=$(cd "$OUT" && pwd)
WORK=$OUT/work
RESULTS=$OUT/results-realclient.tsv
SOCK=${SOCK:-e5rc-$$}
CONFIG=realclient-120x40-ek-$EK
W=120
H=40
export BAG3L OUT WORK RESULTS SOCK W H EK CONFIG
rm -rf "$WORK"
mkdir -p "$WORK"
cp "$HERE"/samples/*.b3 "$WORK"/
"$HERE/samples/gen_big.sh" "$WORK/big.b3"
: >"$RESULTS"

# shellcheck source=lib.sh
source "$HERE/lib.sh"
# shellcheck source=scenarios.sh
source "$HERE/scenarios.sh"

FIFO=$OUT/rc.fifo
CLOG=$OUT/rc-client.log
CPID=""

# attach: a real client of the session s, 120x40, whose keyboard is the FIFO.
attach() {
  rm -f "$FIFO"
  mkfifo "$FIFO"
  python3 -I "$HERE/attach_client.py" "$SOCK" "$SESS" "$W" "$H" "$FIFO" "$CLOG" &
  CPID=$!
  exec 7>"$FIFO"
  local i
  for i in $(seq 1 50); do
    [ "$(tm display-message -p -t "$SESS" '#{session_attached}')" = 1 ] && return 0
    sleep 0.1
  done
  return 1
}

# detach: end the client.
detach() {
  printf 'quit\n' >&7 2>/dev/null
  exec 7>&-
  wait "$CPID" 2>/dev/null
  rm -f "$FIFO"
}

# typed BYTES: write the bytes (printf escapes) to the terminal of the client, as a keyboard does.
typed() { printf "$1" >&7; }

trap 'detach 2>/dev/null; cleanup_server' EXIT

echo "== $CONFIG ($("$TMUX_BIN" -V), extended-keys $EK)"
boot "$EK"

# ---------------------------------------------------------------------------
# prefix: Ctrl-b
tui big.b3 || exit 1
attach || {
  rec RC0 FAIL "no client attached"
  exit 1
}
sleep 0.5
check RC-attached "a client is attached to the session (the window follows it: 120x40)" '[ "$(tm display-message -p -t "$SESS" "#{window_width}x#{window_height}")" = 120x40 ]'
typed '100G'
sleep 0.4
is RC-start "100G typed through the client: Ln 100" 100 "$(ln)"
typed '\002'
sleep 0.5
is RC-ctrl-b "Ctrl-b (page up) typed alone: swallowed by tmux's prefix, the cursor does not move" 100 "$(ln)"
typed 'n'
sleep 0.4
is RC-ctrl-b-next "the key after the prefix (n: next-window in tmux, which the TUI would take as step over) goes to tmux, not to the TUI (still Ln 100, still STOPPED entry)" 100 "$(ln)"
check RC-ctrl-b-next2 "the status bar still says STOPPED entry: n did not step the program" 'status_has "STOPPED entry"'
typed '\002\002'
sleep 0.5
check RC-ctrl-b-ctrl-b "Ctrl-b Ctrl-b: tmux sends one Ctrl-b to the program: a page up (Ln about 71)" '[ "$(ln)" -lt 100 ] && [ "$(ln)" -ge 60 ]'
typed '\033[6~'
sleep 0.4
typed '\033[5~'
sleep 0.4
check RC-pgup "PgDn then PgUp: page keys do not need the prefix (back to the same line)" '[ "$(ln)" -lt 100 ] && [ "$(ln)" -ge 60 ]'

# ---------------------------------------------------------------------------
# keys as an xterm sends them
typed 'gg'
sleep 0.3
typed '\033[21~'
wait_line 9 3000
check RC-F10 "F10 as an xterm sends it (ESC[21~): steps over (line 9)" 'at_line 9'
typed '\033[23~'
wait_line 10 3000
check RC-F11 "F11 (ESC[23~): steps into (line 10)" 'at_line 10'
typed '\033OP'
sleep 0.4
check RC-F1 "F1 (ESC O P): the help overlay opens" 'has "Keys of the"'
typed '\033'
sleep 0.4
check RC-esc "a lone Esc closes the overlay" '! has "Keys of the"'
typed '\033[15~'
wait_status 'EXITED' 5000
check RC-F5 "F5 (ESC[15~): continues to the end (EXITED 0)" 'status_has "EXITED 0"'

# ---------------------------------------------------------------------------
# paste and bursts (F1 of the report): the same text as a bracketed paste, and as a burst of keys
detach
tui big.b3 || exit 1
attach || exit 1
sleep 0.5
typed '/'
sleep 0.3
typed '\033[200~line 77\033[201~'
sleep 0.4
check RC-paste-prompt "a bracketed paste of 'line 77' into the open search prompt: the whole text is in the prompt" 'row "$((CH - 3))" | grep -q "^│ /line 77"'
typed '\r'
sleep 0.4
check RC-paste-search "Enter: the search is for line 77 (status bar /line 77 [1/4])" 'status_has "/line 77 [1/4]"'
typed '\033'
sleep 0.3
typed '/line 77'
sleep 0.4
check RC-burst "the same text as a burst of keys written to the client in one write (F1): the prompt has /line 77" 'row "$((CH - 3))" | grep -q "^│ /line 77"'
typed '\033'
sleep 0.3
typed '\033[200~qc\033[201~'
sleep 0.5
check RC-paste-normal "a bracketed paste of qc in Normal state does nothing (no quit question, no continue: STOPPED entry)" 'status_has "STOPPED entry" && ! status_has "Quit the debugger"'

# ---------------------------------------------------------------------------
# the mouse through tmux
detach
tui sample.b3 || exit 1
attach || exit 1
sleep 0.5
tm display-message -p -t "$SESS" '#{mouse_any_flag} #{mouse_sgr_flag}' >/dev/null
r=$(($(src_row 22) + 1))
typed "\\033[<0;21;$((r + 1))M\\033[<0;21;$((r + 1))m"
sleep 0.5
check RC-mouse-click "a click sent to tmux as an xterm sends it reaches the TUI (Source cursor on line 22)" '[ "$(ln)" = 22 ]'
typed "\\033[<0;3;$((r + 1))M\\033[<0;3;$((r + 1))m"
sleep 0.5
check RC-mouse-gutter "a gutter click through tmux sets a breakpoint (● on line 22)" '[ "$(bpmark 22)" = "●" ]'
typed "\\033[<65;21;$((r + 1))M\\033[<65;21;$((r + 1))M\\033[<65;21;$((r + 1))M"
sleep 0.5
check RC-mouse-wheel "the wheel through tmux scrolls the Source pane" '[ "$(first_src_line)" -gt 6 ]'

# ---------------------------------------------------------------------------
# Esc timing
vals=()
for i in $(seq 1 20); do
  typed '\033OP'
  sleep 0.3
  t0=$(now_us)
  typed '\033'
  lat_poll "$t0" '[[ $s != *"Keys of the"* ]]' && vals+=("$LAT_US")
  sleep 0.1
done
rec RC-esc-time PASS "a lone Esc through a real client, until the overlay is gone: $(stats esc-real "${vals[@]}")"

# ---------------------------------------------------------------------------
# OSC 52 (y in Variables) through tmux: does it reach the terminal?
detach
tui data.b3 || exit 1
attach || exit 1
sleep 0.5
for i in 1 2 3 4; do
  typed 'n'
  sleep 0.3
done
typed '\0272'
sleep 0.3
typed 'j'
sleep 0.3
o52=$'\e]52;'
n0=$(wc -c <"$CLOG")
typed 'y'
sleep 0.7
tail -c +$((n0 + 1)) "$CLOG" >"$OUT/rc-osc52-default.bin"
check RC-osc52-default "y with the default set-clipboard ($(tm show-options -sv set-clipboard)): the terminal of the client receives OSC 52 (ESC ] 52 ;)" 'grep -aqF "$o52" "$OUT/rc-osc52-default.bin"'
rec RC-osc52-buffer PASS "tmux paste buffer after y with set-clipboard $(tm show-options -sv set-clipboard): '$(tm show-buffer 2>/dev/null)'"
tm set-option -s set-clipboard on
n0=$(wc -c <"$CLOG")
typed 'y'
sleep 0.7
tail -c +$((n0 + 1)) "$CLOG" >"$OUT/rc-osc52-on.bin"
check RC-osc52-on "y with set-clipboard on: the terminal receives OSC 52" 'grep -aqF "$o52" "$OUT/rc-osc52-on.bin"'
rec RC-osc52-buffer2 PASS "tmux paste buffer after y with set-clipboard on: '$(tm show-buffer 2>/dev/null)'"

# ---------------------------------------------------------------------------
# extended keys (only with -e on: an xterm sends these forms when tmux asked for extended keys)
if [ "$EK" = on ]; then
  detach
  tui spin.b3 || exit 1
  attach || exit 1
  sleep 0.5
  typed 'c'
  wait_status RUNNING 3000
  typed '\033[27;5;99~'
  wait_status 'STOPPED pause' 3000
  check RC-ek-ctrl-c "extended-keys on: Ctrl-c as modifyOtherKeys sends it (ESC[27;5;99~) pauses" 'status_has "STOPPED pause"'
  typed 'c'
  wait_status RUNNING 3000
  typed '\003'
  wait_status 'STOPPED pause' 3000
  check RC-ek-ctrl-c2 "extended-keys on: a plain Ctrl-c byte (0x03) from a terminal that ignores the request pauses too" 'status_has "STOPPED pause"'
  typed '\033[27;5;119~2'
  sleep 0.4
  check RC-ek-ctrl-w "extended-keys on: Ctrl-w 2 with Ctrl-w as ESC[27;5;119~: focus on Variables" 'focus | grep -q Variables'
  typed '\033[27;2;9~'
  sleep 0.4
  check RC-ek-btab "extended-keys on: Shift-Tab as ESC[27;2;9~ moves the focus back (to Source)" 'focus | grep -q Source'
fi
detach
cleanup_server
echo "results: $RESULTS"
awk -F'\t' '{ n[$3]++ } END { for (k in n) printf "%s=%d ", k, n[k]; print "" }' "$RESULTS"
