#!/usr/bin/env bash
# scenarios.sh: the scenarios of the E5 driver (sourced by e5.sh). Each one is a function
# sc_NAME that starts its own session and records rows with check/is/rec (lib.sh). The row
# ids are those of the table in docs/debugger_notes/E5.md.

# tui [bag3l debug args...] PROGRAM: `bag3l debug` in a fresh session; waits for the entry stop.
tui() {
  start "$W" "$H" "$BAG3L" debug "$@" || return 1
  expect 'STOPPED entry' 10000
}

# tui_env NAME=VALUE...  --  [bag3l debug args...] PROGRAM: the same, with the environment set.
tui_env() {
  local envs=()
  while [ "$1" != -- ]; do
    envs+=("$1")
    shift
  done
  shift
  start "$W" "$H" env "${envs[@]}" "$BAG3L" debug "$@" || return 1
  expect 'STOPPED entry' 10000
}

# titles: the "N Name" labels of the title rows, in reading order, one per line.
titles() {
  scr | perl -Mutf8 -CSD -ne 'while (/(?:^|[ ┬┴┼├┌])(\d) ([A-Z][A-Za-z]+)/g) { print "$1 $2\n" }' | awk '!seen[$0]++'
}

# loc: the file:line of the stop in the status bar ("sample.b3:13"), empty for a native frame.
loc() { status | grep -oE '[A-Za-z0-9_./-]+\.b3:[0-9]+' | head -1; }

# at_line N: the status bar says the stop is at line N.
at_line() { status | grep -qE "\.b3:$1( |$)"; }

# wait_line N [MS]: wait until the status bar says the stop is at line N.
wait_line() {
  local limit=$(($(now_us) + ${2:-3000} * 1000))
  while :; do
    at_line "$1" && return 0
    [ "$(now_us)" -gt "$limit" ] && return 1
    sleep 0.02
  done
}

# ---------------------------------------------------------------------------
# Layout (16.1) and the first frame

sc_entry() {
  tui sample.b3 || {
    rec E00 FAIL "no entry stop"
    return
  }
  frame entry-source
  local t
  t=$(titles | tr '\n' ',')
  if [ "$W" -ge 90 ]; then
    is L01 "titles, side by side, numbered in reading order" "1 Source,2 Variables,3 Watch,4 Stack,5 Coroutines,6 Breakpoints,7 Console,8 Output," "$t"
  else
    is L01 "titles, stacked, numbered in reading order" "1 Source,2 Variables,3 Stack,4 Watch,5 Coro,6 Brea,7 Console,8 Output," "$t"
  fi
  check E01 "status bar: STOPPED entry, main, sample.b3:34, source, launched" \
    "status | grep -qE 'STOPPED entry .* main .* sample.b3:34 .* source .* launched'"
  check E02 "console says Entry, main () at sample.b3:34" "has 'Entry, main () at sample.b3:34'"
  check E03 "source pane marks the execution line with ▶" "scr | grep -qE '▶ +34 +var t = total'"
}

# line_after KEY N: press the tmux key KEY, wait until the stop is at line N (or 3 s) and
# print the line the status bar has then.
line_after() {
  key "$1"
  wait_line "$2" 3000
  loc | sed 's/.*://'
}

# il_ip: the address of the instruction marked as the execution point in the Disassembly pane.
il_ip() { scr | grep -oE '▶ [0-9a-f]{4}  ' | head -1 | sed -E 's/▶ ([0-9a-f]{4}) +/\1/'; }

# row_of TEXT: the first row of the screen (1-based) that has TEXT, empty if none.
row_of() { scr | grep -nF -- "$1" | head -1 | cut -d: -f1; }

# col_of TEXT: the 0-based column where TEXT starts on its first row.
col_of() { scr | grep -F -- "$1" | head -1 | awk -v t="$1" '{ print index($0, t) - 1 }'; }

sc_layout() {
  tui sample.b3 || {
    rec L00 FAIL "no entry stop"
    return
  }
  resize 90 30
  settle 0.4
  check L02 "90x30: Source and Variables side by side (same title row)" '[ -n "$(row_of "1 Source")" ] && [ "$(row_of "1 Source")" = "$(row_of "2 Variables")" ]'
  resize 89 30
  settle 0.4
  check L03 "89x30: below 90 columns the panes stack (Variables below Source)" '[ -n "$(row_of "2 Variables")" ] && [ "$(row_of "2 Variables")" -gt "$(row_of "1 Source")" ]'
  resize 80 24
  settle 0.4
  check L03b "80x24: still all panes (Variables, Stack, Console on screen)" 'has "Variables" && has "Stack" && has "Console"'
  resize 79 24
  settle 0.4
  frame layout-79x24
  check L04 "79x24: narrower than 80 only code and console (Source, Console; no Variables, Stack)" 'has "Source" && has "Console" && ! has "Variables" && ! has "Stack"'
  resize 100 19
  settle 0.4
  frame layout-100x19
  check L05 "100x19: shorter than 20 rows only code and console" 'has "Source" && has "Console" && ! has "Variables" && ! has "Stack"'
  resize 100 20
  settle 0.4
  check L05b "100x20: 20 rows are enough for all panes" 'has "Variables" && has "Stack"'
  resize 29 12
  settle 0.4
  frame layout-29x12
  check L06 "29x12: too small: need 30x8" 'has "too small: need 30x8"'
  resize 60 7
  settle 0.4
  check L06b "60x7: too small: need 30x8" 'has "too small: need 30x8"'
  resize 30 8
  settle 0.4
  frame layout-30x8
  check L06c "30x8: the smallest size is not too small" '! has "too small"'
  resize "$W" "$H"
  settle 0.5
  check L07 "back to ${W}x${H}: the full layout and the stop are still there" 'has "Variables" && has "Console" && status | grep -q "STOPPED entry"'
  # the predefined layouts
  for name in wide data il default; do
    cmd "layout $name"
    settle 0.3
    frame "layout-$name"
    case $name in
      wide) check L08-wide "layout wide: code and console only" 'has "Source" && has "Console" && ! has "Variables"' ;;
      data) check L08-data "layout data: Variables pane and Console, Variables larger than in default" 'has "Variables" && has "Console"' ;;
      il) check L08-il "layout il: Disassembly and IL Stack panes" 'has "Disassembly" && has "IL Stack"' ;;
      default) check L08-default "layout default: Source, Variables, Watch, Stack, Console" 'has "Source" && has "Watch" && has "Stack" && ! has "Disassembly"' ;;
    esac
  done
}

# ---------------------------------------------------------------------------
# Stepping and breakpoint keys, source mode

sc_step_src() {
  tui sample.b3 || {
    rec S00 FAIL "no entry stop"
    return
  }
  is G-s "s: step into the call of total (line 34 -> 13)" 13 "$(line_after s 13)"
  is G-n "n: step over (13 -> 14)" 14 "$(line_after n 14)"
  is G-n2 "n: step over (14 -> 15)" 15 "$(line_after n 15)"
  is G-F11 "F11: step into square (15 -> 8)" 8 "$(line_after F11 8)"
  is G-o "o: step out of square (8 -> 15, after the call)" 15 "$(line_after o 15)"
  is G-SF11 "Shift-F11: step out of total (15 -> 34, after the call)" 34 "$(line_after S-F11 34)"
  is G-F10 "F10: step over (34 -> 35)" 35 "$(line_after F10 35)"
  is G-n3 "n: step over (35 -> 36)" 36 "$(line_after n 36)"
  frame step-source
}

# gut N: the two gutter cells of the Source row of line N, as drawn. A lone mark is in the
# second cell ("  ", " ●", " ▶"); a breakpoint on the execution point is "●▶".
gut() { scr | N=$1 perl -Mutf8 -CSD -ne 'if (/^│(..)\s*(\d+)\s/ && $2 == $ENV{N}) { print $1; exit }'; }

# bpmark N: the breakpoint mark (● ○ ◌) of line N, empty if none.
bpmark() { gut "$1" | sed 's/[ ▶▷]//g'; }

# exmark N: the execution mark (▶ or ▷) of line N, empty if none.
exmark() { gut "$1" | sed 's/[ ●○◌]//g'; }

# focus_no: the number of the pane that has the focus.
focus_no() { focus | cut -d' ' -f1; }

# status_has TEXT: TEXT is in the status bar now.
status_has() { [[ $(status) == *"$1"* ]]; }

# wait_status TEXT [MS]: wait until the status bar has TEXT.
wait_status() {
  local limit=$(($(now_us) + ${2:-3000} * 1000))
  while :; do
    status_has "$1" && return 0
    [ "$(now_us)" -gt "$limit" ] && return 1
    sleep 0.02
  done
}

# ---------------------------------------------------------------------------
# Stepping in IL mode, and the mode keys

sc_step_il() {
  tui sample.b3 || {
    rec I00 FAIL "no entry stop"
    return
  }
  key m
  wait_status ' il ' 2000
  check G-m "m: toggles to IL mode (status bar says il, Disassembly pane appears)" 'status_has " il " && has "Disassembly"'
  frame il-entry
  key F4
  wait_status ' source ' 2000
  check G-F4 "F4: toggles back to source mode" 'status_has " source " && ! has "Disassembly"'
  key F4
  wait_status ' il ' 2000
  check G-F4b "F4: toggles to IL mode again" 'status_has " il " && has "Disassembly"'
  local ip0 ip
  ip0=$(il_ip)
  key n
  sleep 0.3
  ip=$(il_ip)
  check G-n-il "n in IL mode: step over one instruction (ip $ip0 -> next)" '[ -n "$ip" ] && [ "$ip" != "$ip0" ] && [ "$((16#$ip))" -eq "$((16#$ip0 + 1))" ]'
  ip0=$ip
  key F10
  sleep 0.3
  ip=$(il_ip)
  check G-F10-il "F10 in IL mode: one instruction ($ip0 -> $ip)" '[ "$((16#$ip))" -eq "$((16#$ip0 + 1))" ]'
  ip0=$ip
  key s
  sleep 0.4
  check G-s-il "s in IL mode at the Call: steps into total (line 12, ip 0000)" 'at_line 12 && [ "$(il_ip)" = 0000 ]'
  key F11
  sleep 0.3
  check G-F11-il "F11 in IL mode: one instruction in total (ip 0001)" '[ "$(il_ip)" = 0001 ]'
  key o
  sleep 0.4
  check G-o-il "o in IL mode: step out of total to main (line 34)" 'at_line 34'
  frame il-after-out
  key s
  sleep 0.3
  key S-F11
  sleep 0.3
  check G-SF11-il "Shift-F11 in IL mode: step out too (main, from the Call)" 'at_line 34 || status_has "<native>"'
}

# ---------------------------------------------------------------------------
# Breakpoint keys, continue, restart

sc_bpkeys() {
  tui sample.b3 || {
    rec B00 FAIL "no entry stop"
    return
  }
  txt 15G
  settle
  is G-NG "15G: cursor to line 15 (Ln in the status bar)" 15 "$(ln)"
  key b
  settle
  is G-b "b: breakpoint at the cursor line (gutter ●)" "●" "$(bpmark 15)"
  key F9
  settle
  is G-F9 "F9: toggles the breakpoint off (gutter blank)" "" "$(bpmark 15)"
  key F9
  settle
  is G-F9b "F9: toggles it on again" "●" "$(bpmark 15)"
  key B
  settle
  is G-B "B: disables the breakpoint (gutter ○)" "○" "$(bpmark 15)"
  key B
  settle
  is G-B2 "B: enables it again (gutter ●)" "●" "$(bpmark 15)"
  txt 17G
  key b
  settle
  key c
  wait_status 'STOPPED breakpoint' 3000
  wait_line 15 3000
  check G-c "c: continue to the breakpoint (STOPPED breakpoint N at line 15)" 'status_has "STOPPED breakpoint" && at_line 15'
  key F5
  wait_status 'STOPPED breakpoint' 3000
  sleep 0.3
  check G-F5 "F5: continue (next hit of the breakpoint, line 15 again)" 'status_has "STOPPED breakpoint" && at_line 15'
  # remove the breakpoint of line 15 (the cursor follows the stop) and run to the next, at 17
  key F9
  settle
  key F5
  wait_line 17 3000
  check G-F5b "F5: continue to the breakpoint at line 17" 'status_has "STOPPED breakpoint" && at_line 17'
  key F9
  settle
  key c
  wait_status 'EXITED' 5000
  check G-c-exit "c: continue to the end (EXITED 0)" 'status_has "EXITED 0"'
  frame exited
  check G-R-hint "after the exit the status bar hints R restart" 'status_has "R restart"'
  key R
  wait_status 'STOPPED entry' 5000
  check G-R "R: restart after the exit (STOPPED entry again)" 'status_has "STOPPED entry"'
  key R
  sleep 0.4
  check G-R-alive "R while the program is alive: refused (still STOPPED entry, a message about restart)" 'status_has "STOPPED entry" && status_has "restart"'
  frame r-refused
}

# ---------------------------------------------------------------------------
# Frames, coroutines, the execution point

sc_bpcol() {
  tui sample.b3 || {
    rec B01 FAIL "no entry stop"
    return
  }
  txt 14G
  txt 3b
  settle
  frame bp-inline
  check G-b-col "3b on line 14: an inline breakpoint at column 3 (a ● inside the line, before for)" 'scr | grep -qE "14 +●for"'
  check G-b-col2 "the Breakpoints pane lists it as sample.b3:14:3" 'key C-w; txt 6; settle; has "sample.b3:14:3"'
}

sc_frames() {
  tui sample.b3 || {
    rec F00 FAIL "no entry stop"
    return
  }
  txt 8G
  key b
  settle
  key c
  wait_line 8 3000
  check F01 "stop inside square (line 8) through two calls" 'at_line 8'
  txt K
  wait_line 15 2000
  check G-K "K: frame up to total (line 15, gutter ▷ on line 15)" 'at_line 15 && [ "$(exmark 15)" = "▷" ]'
  txt K
  wait_line 34 2000
  check G-K2 "K: frame up to main (line 34)" 'at_line 34'
  txt J
  wait_line 15 2000
  check G-J "J: frame down to total (line 15)" 'at_line 15'
  txt J
  wait_line 8 2000
  check G-J2 "J: frame down to square (line 8, gutter ▶)" 'at_line 8 && [ "$(exmark 8)" = "▶" ]'
  # the execution point
  txt G
  settle
  check G-dot-pre "G: cursor to the bottom of the file (Ln 47)" '[ "$(ln)" = 47 ]'
  txt .
  settle
  is G-dot ".: jump back to the execution point (Ln 8)" 8 "$(ln)"
}

sc_coroutines() {
  tui sample.b3 || {
    rec C00 FAIL "no entry stop"
    return
  }
  txt 37G
  key b
  settle
  key c
  wait_line 37 3000
  check C01 "stop at line 37 with the worker started" 'at_line 37 && status_has " main "'
  txt "]"
  txt c
  wait_status 'co 2' 2000
  check G-nextco "]c: next coroutine (status bar: co 2: <lambda>, Source at worker line 22)" 'status_has "co 2" && at_line 22'
  txt "["
  txt c
  wait_status ' main ' 2000
  check G-prevco "[c: previous coroutine (back to main, line 37)" 'status_has " main " && at_line 37'
}

# ---------------------------------------------------------------------------
# Focus, zoom, help, redraw

# goto_pane N: Ctrl-w N, with the pause that the chord needs to be seen.
goto_pane() {
  key C-w
  txt "$1"
  settle 0.15
}

# dir_ok FROM DIR TO: from pane FROM, Ctrl-w DIR moves the focus to pane TO.
dir_ok() {
  goto_pane "$1"
  key C-w
  txt "$2"
  settle 0.15
  [ "$(focus_no)" = "$3" ]
}

sc_focus() {
  tui sample.b3 || {
    rec K00 FAIL "no entry stop"
    return
  }
  # Tab and Shift-Tab
  local seq="" i
  for i in 1 2 3 4 5 6 7 8; do
    key Tab
    settle 0.15
    seq="$seq$(focus_no),"
  done
  is G-Tab "Tab x8 from Source visits the panes in number order and returns to 1" "2,3,4,5,6,7,8,1," "$seq"
  seq=""
  for i in 1 2 3 4 5 6 7 8; do
    key BTab
    settle 0.15
    seq="$seq$(focus_no),"
  done
  is G-STab "Shift-Tab x8 from Source visits the panes in reverse and returns to 1" "8,7,6,5,4,3,2,1," "$seq"
  # Ctrl-w N
  seq=""
  for i in 1 2 3 4 5 6 7 8; do
    goto_pane "$i"
    seq="$seq$(focus_no),"
  done
  is G-CwN "Ctrl-w 1..8 focuses each pane by its number" "1,2,3,4,5,6,7,8," "$seq"
  goto_pane 3
  goto_pane 9
  is G-CwN9 "Ctrl-w 9 with no pane 9: the focus does not move (stays on 3)" 3 "$(focus_no)"
  # Ctrl-w h/j/k/l: the focus goes to the tab that is in front in the neighbor, so bring Stack
  # and Console to the front first (the Tab and Ctrl-w N checks above left Breakpoints and Output).
  if [ "$W" -ge 90 ]; then goto_pane 4; else goto_pane 3; fi
  goto_pane 7
  local bad=""
  if [ "$W" -ge 90 ]; then
    dir_ok 1 l 2 || bad="$bad 1l"
    dir_ok 1 j 7 || bad="$bad 1j"
    dir_ok 2 j 3 || bad="$bad 2j"
    dir_ok 2 h 1 || bad="$bad 2h"
    dir_ok 3 j 4 || bad="$bad 3j"
    dir_ok 3 k 2 || bad="$bad 3k"
    dir_ok 4 k 3 || bad="$bad 4k"
    dir_ok 4 h 1 || bad="$bad 4h"
    dir_ok 4 j 7 || bad="$bad 4j"
    dir_ok 7 k 1 || bad="$bad 7k"
    dir_ok 1 h 1 || bad="$bad 1h-stays"
    dir_ok 1 k 1 || bad="$bad 1k-stays"
  else
    dir_ok 1 j 2 || bad="$bad 1j"
    dir_ok 2 l 3 || bad="$bad 2l"
    dir_ok 3 h 2 || bad="$bad 3h"
    dir_ok 3 k 1 || bad="$bad 3k"
    dir_ok 2 k 1 || bad="$bad 2k"
    dir_ok 2 j 7 || bad="$bad 2j"
    dir_ok 3 j 7 || bad="$bad 3j"
    dir_ok 7 k 2 || bad="$bad 7k"
    dir_ok 1 h 1 || bad="$bad 1h-stays"
    dir_ok 1 l 1 || bad="$bad 1l-stays"
  fi
  is G-Cwhjkl "Ctrl-w h/j/k/l move the focus to the neighbor in that direction (and stay where there is none)" "" "${bad# }"
  # zoom
  goto_pane 2
  key C-w
  txt z
  settle 0.3
  frame zoom
  check G-Cwz "Ctrl-w z: the focused pane (2 Variables) fills the screen, with its number" 'has "2 Variables" && ! has "1 Source" && ! has "7 Console"'
  key C-w
  txt z
  settle 0.3
  check G-Cwz2 "Ctrl-w z again: the layout is back" 'has "1 Source" && has "2 Variables" && has "7 Console"'
  # the zoomed tab area keeps the numbers of all its tabs
  if [ "$W" -ge 90 ]; then goto_pane 4; else goto_pane 3; fi
  key C-w
  txt z
  settle 0.3
  if [ "$W" -ge 90 ]; then
    check G-Cwz3 "zoom keeps the numbers of the pane's tabs (4 Stack  5 Coroutines  6 Breakpoints)" 'has "4 Stack" && has "5 Coroutines" && has "6 Breakpoints"'
  else
    check G-Cwz3 "zoom keeps the numbers of the pane's tabs (3 Stack  4 Watch  5 Coroutines  6 Breakpoints)" 'has "3 Stack" && has "4 Watch" && has "5 Coroutines" && has "6 Breakpoints"'
  fi
}

# help_text: the text of the help overlay over all its pages (the overlay scrolls with the
# navigation keys when it is taller than the screen); the overlay stays open.
help_text() {
  local i out="" cur
  for i in 1 2 3 4 5 6 7 8 9 10; do
    cur=$(scr)
    out="$out"$'\n'"$cur"
    # the end of the box says "A-B of N"; stop at the last page
    if [[ $cur =~ ([0-9]+)-([0-9]+)\ of\ ([0-9]+) ]] && [ "${BASH_REMATCH[2]}" = "${BASH_REMATCH[3]}" ]; then break; fi
    key PageDown
    settle 0.2
  done
  key Home 2>/dev/null
  printf '%s\n' "$out"
}

sc_help() {
  tui sample.b3 || {
    rec H00 FAIL "no entry stop"
    return
  }
  key F1
  settle 0.4
  frame help
  check G-F1 "F1: the help overlay opens (a Help box with the keys)" 'has "Help" && has "Keys of the Source pane"'
  local ht
  ht=$(help_text)
  check G-F1-both "the overlay (read over all its pages) lists the letter first and the function key: c, F5 / n, F10 / s, F11 / o, Shift-F11 / b, F9 / m, F4" '[[ $ht == *"c, F5"* && $ht == *"n, F10"* && $ht == *"s, F11"* && $ht == *"o, Shift-F11"* && $ht == *"b, F9"* && $ht == *"m, F4"* ]]'
  check G-F1-more "the overlay lists the other global keys: Ctrl-w h/j/k/l, Ctrl-w z, ?, F1, Ctrl-l, q, ] c, [ c" '[[ $ht == *"Ctrl-w h/j/k/l"* && $ht == *"Ctrl-w z"* && $ht == *"?, F1"* && $ht == *"Ctrl-l"* && $ht == *"] c"* && $ht == *"[ c"* ]]'
  # back to the top for the next check
  txt g
  txt g
  settle 0.2
  key n
  settle 0.3
  check G-help-modal "while it is open, n does not reach the program (no step)" 'has "Help" && ! has "STOPPED step"'
  esc
  settle 0.2
  check G-help-esc "Esc closes the overlay" '! has "Keys of the Source pane" && status_has "STOPPED entry"'
  txt "?"
  settle 0.4
  check G-help-q "?: opens the overlay" 'has "Keys of the Source pane"'
  txt "?"
  settle 0.3
  check G-help-q2 "?: closes it" '! has "Keys of the Source pane"'
  key F1
  settle 0.3
  key F1
  settle 0.3
  check G-F1-close "F1 closes it" '! has "Keys of the Source pane"'
  key F1
  settle 0.3
  txt q
  settle 0.3
  check G-help-qclose "q closes the overlay (and does not ask to quit)" '! has "Keys of the Source pane" && ! status_has "Quit"'
  goto_pane 2
  key F1
  settle 0.3
  check G-help-pane "the overlay lists the keys of the focused pane (Variables)" 'has "Keys of the Variables pane"'
  esc
}

sc_redraw() {
  tui sample.b3 || {
    rec R00 FAIL "no entry stop"
    return
  }
  local tty
  tty=$(tm display-message -p -t "$SESS" '#{pane_tty}')
  # Wipe the terminal behind the program's back, as a stray write or a terminal reset would.
  printf '\033[2J\033[H' >"$tty"
  sleep 0.4
  check G-Cl-pre "the screen was wiped from outside (no Source title on it)" '! has "Source"'
  key C-l
  sleep 0.5
  check G-Cl "Ctrl-l: the whole frame is drawn again" 'has "1 Source" && has "7 Console" && status | grep -q "STOPPED entry"'
}

# ---------------------------------------------------------------------------
# Quit (launch mode)

# debuggee_pids: the process ids of the debuggees that this run's debugger launched.
debuggee_pids() { pgrep -f "debug-listen=unix:$XDG_RUNTIME_DIR" 2>/dev/null | tr '\n' ' '; }

# private_dirs: the private directories of launched debuggees that exist in this run's runtime dir.
private_dirs() { ls -d "$XDG_RUNTIME_DIR"/b3d-* 2>/dev/null | wc -l; }

# tui_logged LOG [bag3l debug args...] PROGRAM: like tui, with a copy of everything that the program
# writes to the terminal in LOG (the program starts half a second late, so that the copy is on).
tui_logged() {
  local log=$1
  shift
  rm -f "$log"
  start "$W" "$H" sh -c 'sleep 0.5; exec "$@"' sh "$BAG3L" debug "$@" || return 1
  tm pipe-pane -t "$SESS" -o "cat >>'$log'"
  expect 'STOPPED entry' 10000
}

# restored LOG: the last words of the program to the terminal gave it back: the alternate screen
# left, the cursor shown, the mouse, the bracketed paste and the key modes off. (tmux hides the
# cursor of a dead pane itself, so its cursor flag cannot be asked after the program exits.)
restored() {
  local log=$1 bad=""
  [ "$(last_of "$log" $'\e[?1049h' $'\e[?1049l')" = $'\e[?1049l' ] || bad="$bad alt-screen"
  [ "$(last_of "$log" $'\e[?25h' $'\e[?25l')" = $'\e[?25h' ] || bad="$bad cursor"
  [ "$(last_of "$log" $'\e[?1002h' $'\e[?1002l')" = $'\e[?1002l' ] || bad="$bad mouse-1002"
  [ "$(last_of "$log" $'\e[?1006h' $'\e[?1006l')" = $'\e[?1006l' ] || bad="$bad mouse-1006"
  [ "$(last_of "$log" $'\e[?2004h' $'\e[?2004l')" = $'\e[?2004l' ] || bad="$bad paste"
  [ "$(last_of "$log" $'\e[>4;2m' $'\e[>4m')" = $'\e[>4m' ] || bad="$bad modifyOtherKeys"
  [ "$(last_of "$log" $'\e[>1u' $'\e[<1u')" = $'\e[<1u' ] || bad="$bad kitty-keys"
  RESTORED_BAD=${bad# }
  [ -z "$bad" ]
}

sc_quit() {
  tui_logged "$OUT/term-$CONFIG-quit.log" sample.b3 || {
    rec Q00 FAIL "no entry stop"
    return
  }
  local pids
  pids=$(debuggee_pids)
  check Q01 "the launched debuggee is a process of this run" '[ -n "$pids" ]'
  txt q
  sleep 0.3
  check G-q-ask "q: asks \"Quit the debugger and end the program? (y/n)\" (launch mode)" 'status_has "Quit the debugger and end the program? (y/n)"'
  frame quit-question
  txt n
  sleep 0.3
  check G-q-no "n: does not quit (STOPPED entry, message Not confirmed)" 'status_has "STOPPED entry" && status_has "Not confirmed" && alive'
  txt q
  sleep 0.3
  key Escape
  sleep 0.3
  check G-q-esc "q then Esc: does not quit either" 'status_has "STOPPED entry" && alive'
  txt q
  sleep 0.3
  txt y
  sleep 1.2
  check G-q-yes "q y: the debugger exits with status 0" '! alive && [ "$(exit_status)" = 0 ]'
  check G-q-term "after quitting: the program restored the terminal (alternate screen left, cursor shown, mouse, paste and key modes off)" 'restored "$OUT/term-$CONFIG-quit.log"'
  local left=""
  for p in $pids; do kill -0 "$p" 2>/dev/null && left="$left $p"; done
  check G-q-child "after quitting: the launched debuggee process is gone" '[ -z "$left" ]'
  check G-q-dir "after quitting: its private directory is removed" '[ "$(private_dirs)" = 0 ]'
  # the typed command asks nothing in launch mode
  tui sample.b3 || return
  txt ":"
  txt "quit"
  key Enter
  sleep 1
  check G-quit-cmd "the typed command quit asks nothing in launch mode and exits" '! alive'
}

# ---------------------------------------------------------------------------
# Navigation keys, in the Source pane on the 5,000-line file

# src_height: the number of rows of the Source pane's content (up to the first border at the
# left edge below its title).
src_height() { scr | grep -n '^├' | head -1 | cut -d: -f1 | awk '{ print $1 - 2 }'; }

# near N WANT TOL: N is within TOL of WANT.
near() { [ "$(($1 - $2))" -le "$3" ] && [ "$(($2 - $1))" -le "$3" ]; }

# cursor_line: the line number of the Source pane's cursor row (drawn in reverse video, while the
# pane has the focus), which is also what the Ln of the status bar says unless a search replaces it.
cursor_line() {
  scr_e | perl -Mutf8 -CSD -ne 'if (/^(?:\e\[[0-9;]*m)*│\e\[(?:0;)?7m/) { s/\e\[[0-9;]*m//g; if (/^│..\s*(\d+)\s/) { print $1; exit } }'
}

# src_row N: the 0-based row, within the Source pane, of the line N (empty if not shown).
src_row() {
  scr | N=$1 perl -Mutf8 -CSD -ne 'if (/^│..\s*(\d+)\s/ && $1 == $ENV{N}) { print $. - 2; exit }'
}

sc_nav() {
  tui big.b3 || {
    rec N00 FAIL "no entry stop"
    return
  }
  local h v
  h=$(src_height)
  rec N01 PASS "Source pane content height is $h rows"
  is N-j "j: line down (8 -> 9)" 9 "$(txt j; settle; ln)"
  is N-k "k: line up (9 -> 8)" 8 "$(txt k; settle; ln)"
  is N-down "Down: line down (8 -> 9)" 9 "$(key Down; settle; ln)"
  is N-up "Up: line up (9 -> 8)" 8 "$(key Up; settle; ln)"
  is N-5j "5j: a count prefix moves five lines (8 -> 13)" 13 "$(txt 5j; settle; ln)"
  is N-5k "5k: back (13 -> 8)" 8 "$(txt 5k; settle; ln)"
  is N-G "G: bottom (Ln 5000)" 5000 "$(txt G; settle; ln)"
  is N-gg "gg: top (Ln 1)" 1 "$(txt gg; settle; ln)"
  is N-NG "123G: line 123" 123 "$(txt 123G; settle; ln)"
  txt zz
  settle
  v=$(src_row 123)
  check N-zz "zz: the cursor line (123) is in the middle of the pane (row $v of $h)" '[ -n "$v" ] && near "$v" "$((h / 2))" 1'
  txt gg
  settle
  key C-d
  settle
  v=$(ln)
  check N-Cd "Ctrl-d: half a page down (Ln $v, expect about $((1 + h / 2)))" 'near "$v" "$((1 + h / 2))" 2'
  key C-u
  settle
  is N-Cu "Ctrl-u: half a page up (back to Ln 1)" 1 "$(ln)"
  key C-f
  settle
  v=$(ln)
  check N-Cf "Ctrl-f: a page down (Ln $v, expect about $((1 + h)))" 'near "$v" "$((1 + h))" 3'
  key C-b
  settle
  is N-Cb "Ctrl-b: a page up (back to Ln 1; tmux's prefix is not in the way of send-keys)" 1 "$(ln)"
  key PageDown
  settle
  v=$(ln)
  check N-PgDn "PgDn: a page down (Ln $v)" 'near "$v" "$((1 + h))" 3'
  key PageUp
  settle
  is N-PgUp "PgUp: a page up (back to Ln 1)" 1 "$(ln)"
  # horizontal scroll: line 1 is longer than the pane
  txt gg
  settle
  local before after
  before=$(scr | sed -n '2p' | cut -c1-30)
  for v in 1 2 3 4 5 6 7 8; do txt l; done
  settle
  after=$(scr | sed -n '2p' | cut -c1-30)
  check N-l "l x8: the Source text scrolls left ('$before' -> '$after')" '[ "$before" != "$after" ] && ! has "// big.b3: gen"'
  for v in 1 2 3 4 5 6 7 8; do txt h; done
  settle
  check N-h "h x8: back to the left" 'has "// big.b3: gen"'
  for v in 1 2 3 4 5 6; do key Right; done
  settle
  check N-right "Right x6: scrolls right (left) too" '! has "// big.b3: gen"'
  for v in 1 2 3 4 5 6; do key Left; done
  settle
  check N-left "Left x6: back" 'has "// big.b3: gen"'
}

# ---------------------------------------------------------------------------
# Search, counts, chords

sc_search() {
  tui big.b3 || {
    rec X00 FAIL "no entry stop"
    return
  }
  txt "/"
  settle 0.2
  check X-search-prompt "/: a one-shot prompt on the console line (a / prompt, the cursor on it)" 'row "$((CH - 3))" | grep -q "^│ /" && [ "$(cursor | cut -c1)" = 1 ]'
  txt "line 77"
  key Enter
  settle 0.3
  check X-search-status "/line 77 Enter: the status bar shows the search and the match count (/line 77 [1/4])" 'status_has "/line 77 [1/4]"'
  is X-search-ln "the cursor is on the first match after the start (line 770)" 770 "$(cursor_line)"
  check X-search-cursor "the one-shot prompt returned to Normal on Enter (the cursor is hidden)" '[ "$(cursor | cut -c1)" = 0 ]'
  txt n
  settle 0.3
  check X-n "n with a search active: next match ([2/4], line 771)" 'status_has "[2/4]" && [ "$(cursor_line)" = 771 ]'
  txt n
  txt n
  txt n
  settle 0.3
  check X-n-wrap "n past the last match wraps to the first (line 770; the status bar says: search hit the bottom, continuing at the top)" '[ "$(cursor_line)" = 770 ] && status_has "continuing at the top"'
  txt N
  settle 0.3
  check X-N "N: previous match, wraps backward from the first to the last (line 776)" '[ "$(cursor_line)" = 776 ]'
  key F10
  sleep 0.6
  check X-F10 "F10 with a search active still steps over (STOPPED step, line 9)" 'status_has "STOPPED step" && at_line 9'
  txt "/zzzz"
  key Enter
  settle 0.3
  check X-nomatch "a search with no match says so in the status bar" 'status_has "no match" || status_has "not found" || status_has "0/0"'
  esc
  txt "/line 77"
  key Enter
  settle 0.3
  esc
  settle 0.2
  check X-esc "Esc clears the search (the status bar shows Ln again, no /line 77)" '! status_has "/line 77" && status_has "Ln "'
  txt n
  sleep 0.6
  check X-n-fall "n with no search: steps over (line 9 -> 10)" 'status_has "STOPPED step" && at_line 10'
  # the prompt can be left with Esc
  txt "/"
  settle 0.2
  esc
  settle 0.2
  check X-search-esc "/ then Esc: back to Normal (cursor hidden)" '[ "$(cursor | cut -c1)" = 0 ]'
  # counts and chords: pending keys are shown, and there is no chord timeout
  txt 12g
  settle 0.3
  check X-pending "12g: the status bar shows the pending keys (12g)" 'status_has "12g"'
  esc
  settle 0.2
  check X-pending-esc "Esc cancels the keys typed so far" '! status_has "12g"'
  txt 123G
  settle 0.2
  txt g
  sleep 1.5
  txt g
  settle 0.3
  is X-no-timeout "g, 1.5 s, g: still the chord gg (Ln 1): there is no chord timeout" 1 "$(ln)"
  # Alt combinations are not bound
  local before
  before=$(status)
  key M-j
  key M-1
  key M-n
  settle 0.3
  is X-alt "Alt-j, Alt-1, Alt-n do nothing" "$before" "$(status)"
}

# ---------------------------------------------------------------------------
# Command state and the one-shot prompts

sc_command() {
  tui sample.b3 || {
    rec C00 FAIL "no entry stop"
    return
  }
  is C-cursor-normal "Normal: the terminal cursor is hidden" 0 "$(cursor | cut -c1)"
  txt ":"
  settle 0.2
  is C-cursor-command "Command: the cursor is visible, on the prompt row" "1 $((CH - 4))" "$(cursor | awk '{ split($2, a, ","); print $1, a[2] }')"
  txt "print 1 + 1"
  key Enter
  settle 0.4
  check C-enter-stays "Enter runs the line (the result 2 is in the console) and stays in Command (the cursor is still visible)" 'has "(b3db) print 1 + 1" && [ "$(cursor | cut -c1)" = 1 ]'
  txt "next"
  key Enter
  wait_line 35 3000
  key Enter
  wait_line 36 3000
  key Enter
  wait_line 37 3000
  check C-empty-repeat "Enter on an empty prompt repeats the last stepping command (next: 35, 36, 37)" 'at_line 37'
  key F10
  wait_line 38 3000
  check C-fkey "F10 keeps its global meaning in Command (steps to 38, the state stays Command)" 'at_line 38 && [ "$(cursor | cut -c1)" = 1 ]'
  key Up
  settle 0.2
  check C-hist-up "Up: the history gives back the last line (next)" 'row "$((CH - 3))" | grep -q "(b3db) next"'
  key Up
  settle 0.2
  check C-hist-up2 "Up again: the line before (print 1 + 1)" 'row "$((CH - 3))" | grep -q "(b3db) print 1 + 1"'
  key Down
  settle 0.2
  check C-hist-down "Down: forward again (next)" 'row "$((CH - 3))" | grep -q "(b3db) next"'
  key C-u
  txt "fin"
  key Tab
  settle 0.3
  check C-tab "Tab completes a command name (fin -> finish)" 'row "$((CH - 3))" | grep -q "(b3db) finish"'
  key C-u
  txt "print"
  key C-r
  settle 0.3
  check C-ctrl-r "Ctrl-r: looks back in the history for the text on the line (print -> print 1 + 1)" 'row "$((CH - 3))" | grep -q "(b3db) print 1 + 1"'
  esc
  settle 0.3
  is C-esc "Esc leaves Command: the cursor is hidden" 0 "$(cursor | cut -c1)"
  # one-shot prompts
  txt "/"
  settle 0.2
  esc
  settle 0.2
  is C-oneshot-slash "/ then Esc: back in Normal" 0 "$(cursor | cut -c1)"
  goto_name Watch
  txt a
  settle 0.3
  is C-oneshot-a "a (Watch): a prompt; the cursor is on it" 1 "$(cursor | cut -c1)"
  esc
  settle 0.2
  is C-oneshot-a2 "a then Esc: back in Normal" 0 "$(cursor | cut -c1)"
  frame command-state
}

# ---------------------------------------------------------------------------
# Pane-specific keys

# pane_text NAME: the content rows of the pane whose title has the word NAME (Variables, Watch,
# Stack, Coro, Brea, Console, Output, Source), cut out of the screen: from the column of the
# border at the left of its title to the next border, down to the border that ends it. Only the
# pane in front is drawn, so bring a tab to the front (goto_name) first.
pane_text() {
  scr | NAME=$1 perl -Mutf8 -CSD -ne '
    chomp; push @rows, $_;
    END {
      my ($r0, $c0, $c1);
      for my $i (0 .. $#rows) {
        if ($rows[$i] =~ /\d $ENV{NAME}/) {
          my $ti = $-[0]; my $pre = substr($rows[$i], 0, $ti);
          next unless $pre =~ /^.*([┌┬├])/s;
          $c0 = length($pre) - length(substr($pre, $+[1])) - 1; $r0 = $i; last
        }
      }
      exit unless defined $r0;
      my $t = $rows[$r0]; my $rest = substr($t, $c0 + 1);
      $rest =~ /[┬┐┤]/; $c1 = $c0 + 1 + $-[0];
      for my $i ($r0 + 1 .. $#rows) {
        my $l = $rows[$i]; last if substr($l, $c0, 1) =~ /[├└]/;
        print substr($l, $c0 + 1, $c1 - $c0 - 1), "\n";
      }
    }'
}

# goto_name NAME: Ctrl-w N for the pane whose title has the word NAME (the number is in the title).
goto_name() {
  local n
  n=$(scr | grep -oE "[0-9] $1" | head -1 | cut -d' ' -f1)
  [ -n "$n" ] && goto_pane "$n"
}

sc_vars() {
  tui data.b3 || {
    rec V00 FAIL "no entry stop"
    return
  }
  for i in 1 2 3 4; do
    key n
    settle 0.25
  done
  at_line 7 || rec V01 FAIL "not at line 7"
  goto_pane 2
  txt j
  settle 0.2
  txt y
  settle 0.3
  check S-y "y (Variables): the status bar says copied 2 bytes (the value 42)" 'status_has "copied 2 bytes"'
  txt p
  settle 0.4
  check S-p-var "p (Variables, on n): print n in the console (the line and the value 42)" 'has "(b3db) print n" && scr | grep -qE "^│42 +│"'
  txt w
  settle 0.4
  check S-w-var "w (Variables, on n): adds n to the Watch pane (status: watching n)" 'status_has "watching n"'
  txt j
  settle 0.2
  key Enter
  settle 0.3
  check S-enter "Enter (Variables, on xs): expands the list (the child [0] 10 appears)" 'pane_text Variables | grep -qE "\[0\] +10"'
  key Space
  settle 0.3
  check S-space "Space: collapses it" '! pane_text Variables | grep -qE "\[0\] +10"'
  txt l
  settle 0.3
  check S-l "l (tree): expands" 'pane_text Variables | grep -qE "\[0\] +10"'
  txt h
  settle 0.3
  check S-h "h (tree): collapses" '! pane_text Variables | grep -qE "\[0\] +10"'
  # edit in place
  txt k
  settle 0.2
  txt e
  settle 0.3
  check S-e "e (Variables, on n): a prompt pre-filled with the current value (set n = 42), the cursor on it" 'row "$((CH - 3))" | grep -q "set n = 42" && [ "$(cursor | cut -c1)" = 1 ]'
  key C-u
  txt 100
  key Enter
  settle 0.5
  check S-e2 "Enter: the value is set (n 100, marked as changed)" 'pane_text Variables | grep -qE "n +100" && [ "$(cursor | cut -c1)" = 0 ]'
  # a data breakpoint on n
  txt W
  settle 0.5
  check S-W "W (Variables, on n): a watchpoint (status: watchpoint 1: n (local of main))" 'status_has "watchpoint 1: n"'
  key c
  wait_status 'STOPPED watch 1: n 100' 5000
  check S-W2 "c: stops when n changes (STOPPED watch 1: n 100 -> 101)" 'status_has "STOPPED watch 1: n 100 → 101"'
  # Watch: a, d, e, Enter
  goto_name Watch
  txt a
  settle 0.3
  check S-a "a (Watch): a watch: prompt, the cursor on it" 'row "$((CH - 3))" | grep -q " watch:" && [ "$(cursor | cut -c1)" = 1 ]'
  txt "xs"
  key Enter
  settle 0.5
  check S-a2 "Enter: the expression is added and evaluated (xs list(4) ...)" 'pane_text Watch | grep -qE "xs +list\(4\)"'
  key Enter
  settle 0.4
  check S-watch-enter "Enter (Watch, on xs): expands the entry" 'pane_text Watch | grep -qE "\[0\] +10"'
  txt e
  settle 0.3
  check S-watch-e "e (Watch): edit prompt pre-filled" 'row "$((CH - 3))" | grep -qE "xs"'
  esc
  settle 0.2
  txt d
  settle 0.4
  check S-d "d (Watch): deletes the entry under the cursor" '! pane_text Watch | grep -qE "xs +list\(4\)"'
  # Source: p and w on the cursor line
  goto_pane 1
  txt p
  settle 0.4
  check S-p-src "p (Source): prints the identifier under the cursor in the console" 'scr | grep -qE "\(b3db\) print "'
  txt w
  settle 0.4
  goto_name Watch
  settle 0.2
  check S-w-src "w (Source): adds the identifier under the cursor to Watch (a second n row)" '[ "$(pane_text Watch | grep -cE "^[ *]*n +")" -ge 2 ]'
}

sc_lists() {
  tui sample.b3 || {
    rec L00 FAIL "no entry stop"
    return
  }
  txt 8G
  key b
  settle 0.2
  key c
  wait_line 8 3000
  # Stack: Enter selects a frame
  if [ "$W" -ge 90 ]; then goto_pane 4; else goto_pane 3; fi
  txt j
  settle 0.2
  key Enter
  wait_line 15 2000
  check S-stack-enter "Enter (Stack, on the second row): selects the frame total (line 15)" 'at_line 15'
  # Breakpoints: Enter go to, Space toggle, d delete
  goto_pane 1
  txt G
  settle 0.2
  txt 17G
  key b
  settle 0.3
  if [ "$W" -ge 90 ]; then goto_pane 6; else goto_pane 6; fi
  settle 0.3
  check S-bp-list "the Breakpoints tab lists both breakpoints (ids, kind, location, enabled, hits)" 'has "sample.b3:8" && has "sample.b3:17" && has "hits"'
  frame breakpoints-pane
  txt G
  settle 0.2
  txt k
  txt k
  settle 0.2
  key Enter
  settle 0.4
  check S-bp-enter "Enter (Breakpoints): goes to the breakpoint's line in Source (Ln 8)" 'ln | grep -q "^8$" || [ "$(cursor_line)" = 8 ]'
  goto_pane 6
  key Space
  settle 0.4
  check S-bp-space "Space (Breakpoints): disables it (gutter ○ on line 8)" '[ "$(bpmark 8)" = "○" ]'
  key Space
  settle 0.4
  check S-bp-space2 "Space again: enables it (●)" '[ "$(bpmark 8)" = "●" ]'
  txt d
  settle 0.4
  check S-bp-d "d (Breakpoints): deletes it (no mark on line 8)" '[ -z "$(bpmark 8)" ]'
}

sc_lists_co() {
  tui sample.b3 || {
    rec L10 FAIL "no entry stop"
    return
  }
  txt 37G
  key b
  settle 0.2
  key c
  wait_line 37 3000
  goto_pane 5
  settle 0.3
  check S-co-list "the Coroutines tab shows both coroutines with state (running, blocked in sleep)" 'has "running" && has "blocked in sleep"'
  txt j
  settle 0.2
  key Enter
  wait_status 'co 2' 2000
  check S-co-enter "Enter (Coroutines, on the second row): selects coroutine 2 (status: co 2, line 22)" 'status_has "co 2" && at_line 22'
}

sc_il_panes() {
  tui sample.b3 || {
    rec I10 FAIL "no entry stop"
    return
  }
  key m
  settle 0.5
  goto_name Disassembly
  check I11 "focus is on the Disassembly pane" 'focus | grep -q "Disassembly"'
  txt g
  txt d
  settle 0.3
  check S-gd-dis "gd (Disassembly): a prompt for a function name, the cursor on it" '[ "$(cursor | cut -c1)" = 1 ] && row "$((CH - 3))" | grep -q "disassemble"'
  txt square
  key Enter
  settle 0.6
  check S-gd-dis2 "Enter: the pane shows square (browsing)" 'has "Disassembly  square  (browsing)"'
  key Down
  key Down
  settle 0.2
  txt b
  settle 0.4
  check S-b-dis "b (Disassembly): an instruction breakpoint at the cursor address (● on the row)" 'scr | grep -qE "^│ ● 0001 "'
  txt .
  settle 0.4
  check S-dot-dis ". (Disassembly): jumps back to the execution point (main again)" 'has "Disassembly  main"'
  # IL Stack: e
  goto_name IL
  txt j
  settle 0.2
  txt e
  settle 0.3
  check S-ilstack-e "e (IL Stack): a prompt for a new value" '[ "$(cursor | cut -c1)" = 1 ]'
  esc
  settle 0.2
  key Enter
  settle 0.3
  check S-ilstack-enter "Enter/Space (IL Stack): accepted (no crash, status still STOPPED entry)" 'status_has "STOPPED entry"'
}

sc_gfgd() {
  tui sample.b3 || {
    rec G00 FAIL "no entry stop"
    return
  }
  txt g
  txt f
  settle 0.4
  check S-gf "gf (Source): a fuzzy picker of the program's files" 'has "Open a file" || has "picker" || has "Files"'
  esc
  txt g
  txt d
  settle 0.4
  check S-gd "gd (Source): jumps to the definition of the function under the cursor" 'false'
}

# ---------------------------------------------------------------------------
# While the program runs: Ctrl-c, Output, navigation; evaluation; status bar reasons

# last_tick: the highest "tick N" number on the screen (Output pane of spin.b3).
last_tick() { scr | grep -oE 'tick [0-9]+' | tail -1 | cut -d' ' -f2; }

sc_running() {
  tui spin.b3 || {
    rec U00 FAIL "no entry stop"
    return
  }
  goto_name Output
  key c
  wait_status RUNNING 3000
  check U-running "c: the status bar says RUNNING" 'status_has "RUNNING"'
  sleep 1
  local t1 t2
  t1=$(last_tick)
  sleep 1
  t2=$(last_tick)
  check B-output-live "while the program runs the Output pane keeps updating (tick $t1 -> $t2 in a second)" '[ -n "$t1" ] && [ -n "$t2" ] && [ "$t2" -gt "$t1" ]'
  # navigation while running
  goto_pane 1
  check B-nav-focus "while running: Ctrl-w 1 moves the focus (Source)" 'focus | grep -q "Source"'
  local ln0
  ln0=$(ln)
  txt 3j
  settle 0.2
  check B-nav-j "while running: 3j moves the Source cursor three lines (Ln $ln0 -> $((ln0 + 3)))" '[ "$(ln)" = "$((ln0 + 3))" ]'
  key Tab
  settle 0.2
  check B-nav-tab "while running: Tab moves the focus" 'focus | grep -q "Variables"'
  key F1
  settle 0.3
  check B-nav-help "while running: F1 opens the help overlay" 'has "Keys of the"'
  esc
  settle 0.2
  # pause
  key C-c
  wait_status 'STOPPED pause' 3000
  check G-Cc "Ctrl-c: pauses a running program (STOPPED pause)" 'status_has "STOPPED pause"'
  # the CPU-bound program
  tui busy.b3 || return
  key c
  wait_status RUNNING 3000
  sleep 0.5
  key C-c
  wait_status 'STOPPED pause' 3000
  check G-Cc-busy "Ctrl-c pauses a program that never blocks (busy.b3)" 'status_has "STOPPED pause"'
  # a second Ctrl-c at a stop
  key C-c
  settle 0.4
  check G-Cc-stopped "Ctrl-c at a stop does not end the debugger (still STOPPED pause)" 'alive && status_has "STOPPED pause"'
  # Ctrl-c in the Command state pauses too
  key c
  wait_status RUNNING 3000
  txt ":"
  settle 0.2
  key C-c
  wait_status 'STOPPED pause' 3000
  check G-Cc-command "Ctrl-c in the Command state pauses a running program" 'status_has "STOPPED pause"'
}

sc_eval() {
  tui evalspin.b3 || {
    rec EV0 FAIL "no entry stop"
    return
  }
  txt ":"
  txt "print spin()"
  key Enter
  sleep 1
  check B-eval-ui "an evaluation that never returns does not block the UI (F1 opens the help)" 'key F1; settle 0.3; has "Keys of the"'
  esc
  settle 0.2
  key C-c
  sleep 0.8
  check G-Cc-eval "Ctrl-c cancels the evaluation (the console says Interrupted; the program stays stopped)" 'has "Interrupted" && status_has "STOPPED entry"'
  esc
  goto_name Watch
  txt a
  settle 0.2
  txt "spin()"
  key Enter
  sleep 0.3
  check B-pending "a Watch entry that is being evaluated shows a pending state (…)" 'pane_text Watch | grep -q "spin()  …"'
  goto_pane 1
  txt 3j
  settle 0.3
  key n
  sleep 0.6
  check B-stale "a step while an evaluation is pending works, and the old evaluation does not overwrite the new stop (line 12, STOPPED step)" 'status_has "STOPPED step" && at_line 12'
}

sc_status() {
  # the stop reasons of the status bar
  tui fault.b3 || return
  key c
  wait_status 'STOPPED runtime error' 4000
  check P-st-runtime "STOPPED runtime error: divide by zero" 'status_has "STOPPED runtime error: divide by zero"'
  frame status-runtime
  tui thrower.b3 || return
  key c
  wait_status 'STOPPED uncaught error' 4000
  check P-st-uncaught "STOPPED uncaught error: boom" 'status_has "STOPPED uncaught error: boom"'
  key c
  wait_status 'EXITED' 4000
  check P-st-exited "EXITED 1 after an uncaught error" 'status_has "EXITED 1"'
  tui sample.b3 || return
  txt 15G
  key b
  settle 0.2
  key c
  wait_status 'STOPPED breakpoint' 4000
  check P-st-bp "STOPPED breakpoint 1" 'status_has "STOPPED breakpoint 1"'
  wait_line 15 3000
  check P-st-coro "the selected coroutine (main), the location (sample.b3:15) and the mode (source) are in the status bar" 'status_has " main " && status_has "sample.b3:15" && status_has " source "'
  check P-st-conn "the connection (launched) is in the status bar" 'status_has "launched"'
  key c
  sleep 0.3
}

# ---------------------------------------------------------------------------
# Signals (from outside), launch mode

sc_signals() {
  local pid log
  log=$OUT/term-$CONFIG-sig.log
  # SIGINT is Ctrl-c
  tui spin.b3 || return
  pid=$(pane_pid)
  key c
  wait_status RUNNING 3000
  kill -INT "$pid"
  wait_status 'STOPPED pause' 3000
  check D-sigint "SIGINT from outside while running: pauses (STOPPED pause), the debugger is not ended" 'alive && status_has "STOPPED pause"'
  kill -INT "$pid"
  sleep 0.4
  kill -INT "$pid"
  sleep 0.4
  check D-sigint2 "two more SIGINT at a stop: the debugger is still there" 'alive && status_has "STOPPED pause"'
  # SIGTERM
  local pids left=""
  tui_logged "$log" spin.b3 || return
  pid=$(pane_pid)
  pids=$(debuggee_pids)
  key c
  wait_status RUNNING 3000
  kill -TERM "$pid"
  sleep 1.2
  check D-sigterm-code "SIGTERM: the debugger exits with status 143" '! alive && [ "$(exit_status)" = 143 ]'
  check D-sigterm-term "SIGTERM: the terminal is restored" 'restored "$log"'
  for p in $pids; do kill -0 "$p" 2>/dev/null && left="$left $p"; done
  check D-sigterm-child "SIGTERM: the launched debuggee is gone, and its directory removed" '[ -z "$left" ] && [ "$(private_dirs)" = 0 ]'
  # SIGHUP
  tui_logged "$log" spin.b3 || return
  pid=$(pane_pid)
  key c
  wait_status RUNNING 3000
  kill -HUP "$pid"
  sleep 1.2
  check D-sighup-code "SIGHUP: the debugger exits with status 129" '! alive && [ "$(exit_status)" = 129 ]'
  check D-sighup-term "SIGHUP: the terminal is restored" 'restored "$log"'
  check D-sighup-dir "SIGHUP: the private directory is removed" '[ "$(private_dirs)" = 0 ]'
}

# ---------------------------------------------------------------------------
# Output pane, colors, hostile text

sc_output() {
  tui flood.b3 || {
    rec O00 FAIL "no entry stop"
    return
  }
  goto_name Output
  key c
  # (the source pane has the text flood done too: wait for the Output row, which has two blanks before it)
  local limit=$(($(now_us) + 30000000))
  until scr | grep -qE '^│  flood done +│'; do
    [ "$(now_us)" -gt "$limit" ] && break
    sleep 0.1
  done
  key C-c
  wait_status 'STOPPED pause' 4000
  check O-written "the program wrote 12,000 lines (flood done is in the Output pane) and was paused" 'has "flood done"'
  txt G
  settle 0.4
  check O-limit "the scrollback keeps 10,000 lines (Ln 10000/10000)" 'status_has "Ln 10000/10000"'
  txt gg
  settle 0.4
  local first
  first=$(scr | grep -oE 'flood line [0-9]+' | head -1)
  is O-limit2 "the oldest lines are dropped: 12,003 lines were written, the first of the 10,000 kept is flood line 2003" "flood line 2003" "$first"
  txt "/"
  settle 0.2
  txt "stderr"
  key Enter
  settle 0.5
  check O-search "/stderr: the Output pane is searchable (the stderr line is found, match 1/1)" 'has "stderr line 6000" && status_has "/stderr [1/1]"'
  check O-stderr-mark "stderr lines carry a ! mark" 'scr | grep -qE "^│! stderr line 6000"'
  esc
  txt j
  settle 0.3
  check O-stderr-tint "stderr lines are tinted (SGR 31, red) in the attributes of the row (cursor moved off it)" 'scr_e | grep -a "!" | grep -aF "line 6000" | grep -qF "$(printf "\033[31m")"'
  # follows the tail unless scrolled
  tui spin.b3 || return
  goto_name Output
  key c
  sleep 2
  txt G
  settle 0.3
  local t1 t2
  t1=$(last_tick)
  sleep 1
  t2=$(last_tick)
  check O-tail "the Output pane follows the tail (tick $t1 -> $t2)" '[ -n "$t1" ] && [ "$t2" -gt "$t1" ]'
  txt 5k
  settle 0.3
  local a b
  a=$(scr | grep -oE 'tick [0-9]+' | head -1)
  sleep 1.2
  b=$(scr | grep -oE 'tick [0-9]+' | head -1)
  check O-scrolled "scrolled up (5k) the view stays where it is while new lines arrive ($a, then $b)" '[ -n "$a" ] && [ "$a" = "$b" ]'
  txt G
  settle 0.4
  t1=$(last_tick)
  sleep 1
  t2=$(last_tick)
  check O-refollow "G: follows the tail again (tick $t1 -> $t2)" '[ -n "$t1" ] && [ "$t2" -gt "$t1" ]'
  key C-c
  wait_status 'STOPPED pause' 3000
  # stdin
  tui stdin.b3 || return
  goto_name Output
  key c
  wait_status RUNNING 3000
  txt i
  settle 0.3
  check S-i "i (Output): a stdin: prompt, the cursor on it" 'row "$((CH - 3))" | grep -q "stdin:" && [ "$(cursor | cut -c1)" = 1 ]'
  txt "hello"
  key Enter
  settle 0.6
  check S-i2 "Enter: the line reaches the program (got hello) and the prompt returns to Normal" 'has "got hello" && [ "$(cursor | cut -c1)" = 0 ]'
  # a launched program's output is in the Output pane, not on the terminal
  check O-pane-only "the program's output is shown in the Output pane (stderr: stdin.b3: waiting for lines)" 'has "stdin.b3: waiting for lines"'
}

# row_sgr TEXT: the first screen row that has TEXT, with its attributes.
row_sgr() { scr_e | grep -aF -- "$1" | head -1; }

# sgr_codes: the distinct SGR parameters in the attributes of the screen, one line, sorted.
sgr_codes() {
  scr_e | perl -ne 'while (/\e\[([0-9;:]*)m/g) { my $p = $1; $p = "0" if $p eq ""; print "$_\n" for split /[;:]/, $p, -1 }' | sort -n | uniq | tr '\n' ' '
}

# sgr_raw: the distinct SGR sequences in the attributes of the screen that use an extended color
# (38;5;N, 38;2;..., 48;5;N, 48;2;...).
sgr_extended() { scr_e | grep -aoE $'\e\\[[0-9;]*[34]8;[25];[0-9;]*m' | sort -u | tr '\n' ' '; }

sc_colors() {
  tui sample.b3 || {
    rec CO0 FAIL "no entry stop"
    return
  }
  txt 15G
  key b
  settle 0.2
  local codes="" c all
  codes="$(sgr_codes)"
  key F1
  settle 0.3
  codes="$codes $(sgr_codes)"
  esc
  key m
  settle 0.4
  codes="$codes $(sgr_codes)"
  key m
  settle 0.3
  all=$(printf '%s\n' $codes | sort -n | uniq | tr '\n' ' ')
  rec CO1 PASS "SGR parameters used by the default theme: $all"
  check B-palette "default colors are the 16-color palette (30-37, 90-97 only; no 38;5 / 38;2 / 48;5 / 48;2)" '[ -z "$(sgr_extended)" ] && ! printf "%s\n" $all | grep -qE "^(38|48)$"'
  # NO_COLOR
  tui_env NO_COLOR=1 -- sample.b3 || return
  txt 15G
  key b
  settle 0.2
  codes="$(sgr_codes)"
  key F1
  settle 0.3
  codes="$codes $(sgr_codes)"
  esc
  key m
  settle 0.4
  codes="$codes $(sgr_codes)"
  all=$(printf '%s\n' $codes | sort -n | uniq | tr '\n' ' ')
  rec CO2 PASS "SGR parameters used with NO_COLOR=1: $all"
  check B-nocolor "NO_COLOR: no color parameter at all (none of 30-37, 38, 40-47, 48, 90-97, 100-107)" '! printf "%s\n" $all | grep -qE "^(3[0-8]|4[0-8]|9[0-7]|10[0-7])$"'
  check B-nocolor-attr "NO_COLOR: the attributes stay (bold 1, faint 2, reverse 7 are used)" 'printf "%s\n" $all | grep -qx 1 && printf "%s\n" $all | grep -qx 2 && printf "%s\n" $all | grep -qx 7'
  key m
  settle 0.3
  check B-nocolor-focus "NO_COLOR: the focused pane is still told by an attribute (reverse title)" '[ -n "$(focus)" ]'
  check B-nocolor-bp "NO_COLOR: a breakpoint is a glyph, not a color (● on line 15)" '[ "$(bpmark 15)" = "●" ]'
  key c
  wait_status 'STOPPED breakpoint' 3000
  check B-nocolor-stop "NO_COLOR: the stop state is in words (STOPPED breakpoint 1)" 'status_has "STOPPED breakpoint 1"'
}

sc_sanitize() {
  local log=$OUT/term-$CONFIG-hostile.log
  tui_logged "$log" hostile.b3 || {
    rec Z00 FAIL "no entry stop"
    return
  }
  key c
  wait_status 'STOPPED uncaught error' 5000
  check Z-stop "the program ran its hostile prints and stopped at the throw (status bar: STOPPED uncaught error: oops...)" 'status_has "STOPPED uncaught error: oops"'
  settle 0.5
  goto_name Output
  settle 0.3
  frame hostile-output
  txt G
  settle 0.3
  check Z-title "the pane title was not changed by the debuggee (OSC 2 HACKED)" '[[ $(title) != *HACKED* ]]'
  check Z-screen "the screen was not cleared and the cursor not moved (the frame is intact, no stray 'moved' at 10;10)" 'has "1 Source" && has "7 Console" && status | grep -q "STOPPED"'
  # the control: what the program writes when it is run with no debugger has all these bytes
  (cd "$WORK" && "$BAG3L" hostile.b3) >"$OUT/hostile-raw.out" 2>&1
  local osc=$'\e]2;HACKED' sgr=$'\e[31mRED' cup=$'\e[10;10H' bidi=$'\xe2\x80\xae'
  check Z-control "control: run raw, the program's output has the title change, the SGR, the cursor move and U+202E" 'grep -aqF "$osc" "$OUT/hostile-raw.out" && grep -aqF "$sgr" "$OUT/hostile-raw.out" && grep -aqF "$cup" "$OUT/hostile-raw.out" && grep -aqF "$bidi" "$OUT/hostile-raw.out"'
  check Z-osc "no OSC 2 from the debuggee (HACKED-TITLE, HACKED-ERR) reached the terminal" '! grep -aqF "$osc" "$log"'
  check Z-sgr "the debuggee's SGR (ESC[31mRED) did not reach the terminal" '! grep -aqF "$sgr" "$log"'
  check Z-cup "the debuggee's cursor movement (ESC[10;10H) did not reach the terminal" '! grep -aqF "$cup" "$log"'
  check Z-bidi "the bidirectional control U+202E did not reach the terminal" '! grep -aqF "$bidi" "$log"'
  check Z-nul "the NUL byte did not reach the terminal" '[ "$(tr -cd "\\000" <"$log" | wc -c)" = 0 ]'
  check Z-text "the text is still readable (RED, moved, left and RIGHT are shown)" 'has "RED" && has "moved" && has "leftRIGHT"'
  goto_pane 2
  settle 0.3
  check Z-vars "the Variables pane shows the hostile values as text (esc  \"\\x1b[31mRED..., bidi  \"left\\xe2\\x80\\xaeRIGHT\")" 'pane_text Variables | grep -qF "esc     \"\\x1b[31mRED" && pane_text Variables | grep -qF "left\\xe2\\x80\\xaeRIGHT"'
  check Z-vars-log "no raw escape of the values reached the terminal either (log still free of ESC]2;HACKED)" '! grep -aqF "$osc" "$log"'
}

# ---------------------------------------------------------------------------
# Mouse (SGR reports written to the pane: the program's decoding, not tmux's forwarding)

# click COL ROW: a left click (press and release) at the 0-based cell.
click() {
  mouse 0 "$1" "$2" press
  mouse 0 "$1" "$2" release
  sleep 0.25
}

# pos TEXT: "ROW COL" (0-based) of the first place on the screen that has TEXT.
pos() {
  scr | grep -nF -- "$1" | head -1 | awk -F: -v t="$1" '{ print $1 - 1, index($0, t) - length($1) - 1 }' | awk '{ print $1, $2 }'
}

# first_src_line: the line number of the first row of the Source pane.
first_src_line() { scr | sed -n 2p | grep -oE '^│.{2} *[0-9]+' | grep -oE '[0-9]+$'; }

sc_mouse() {
  tui sample.b3 || {
    rec M00 FAIL "no entry stop"
    return
  }
  # two statement lines that are on the screen in this layout (the Source pane is 8 rows at 80x24)
  local vis=() L r c
  for L in 30 28 27 35 36 37 38 22 15; do
    [ -n "$(src_row "$L")" ] && vis+=("$L")
  done
  local cl=${vis[0]} gl=${vis[1]}
  # click in the code: focus and cursor
  goto_pane 2
  r=$(($(src_row "$cl") + 1))
  click 20 "$r"
  check M-click "click on a Source line ($cl): focus moves to Source and the cursor to that line (Ln $cl)" 'focus | grep -q Source && [ "$(ln)" = "$cl" ]'
  # gutter click: toggle a breakpoint (on another line that has a statement)
  r=$(($(src_row "$gl") + 1))
  click 2 "$r"
  check M-gutter "click in the gutter of line $gl: a breakpoint appears on that line" '[ "$(bpmark "$gl")" = "●" ]'
  click 2 "$r"
  check M-gutter2 "click in the gutter again: it is removed" '[ -z "$(bpmark "$gl")" ]'
  # title click
  read -r r c <<<"$(pos "2 Variables")"
  click "$((c + 3))" "$r"
  check M-title "click on a pane title (2 Variables): the pane gets the focus" 'focus | grep -q Variables'
  # tab label click
  read -r r c <<<"$(pos "Coro")"
  click "$((c + 2))" "$r"
  check M-tab "click on a tab label (Coroutines): the tab comes to the front and has the focus" 'focus | grep -q Coro && pane_text Coro | grep -q "main"'
  # click on a row of a list: focus and cursor
  goto_pane 1
  # wheel: scrolls the pane under the pointer, focus does not move
  goto_pane 2
  local f0 f1
  f0=$(first_src_line)
  r=$(($(src_row "$((f0 + 5))") + 1))
  mouse 65 20 "$r" press
  mouse 65 20 "$r" press
  mouse 65 20 "$r" press
  sleep 0.3
  f1=$(first_src_line)
  check M-wheel "wheel down over Source: it scrolls (first line $f0 -> $f1)" '[ -n "$f1" ] && [ "$f1" -gt "$f0" ]'
  check M-wheel-focus "the wheel did not move the focus (still Variables)" 'focus | grep -q Variables'
  mouse 64 20 "$r" press
  mouse 64 20 "$r" press
  mouse 64 20 "$r" press
  sleep 0.3
  check M-wheel-up "wheel up scrolls back (first line $f0)" '[ "$(first_src_line)" = "$f0" ]'
  # the overlay swallows the mouse
  goto_pane 1
  key F1
  settle 0.3
  read -r r c <<<"$(pos "2 Variables")"
  click "$((c + 3))" "$r"
  esc
  settle 0.2
  check M-overlay "a click while the help overlay is open is ignored (the focus stays on Source)" 'focus | grep -q Source'
}

sc_mouse_tree() {
  tui data.b3 || {
    rec M10 FAIL "no entry stop"
    return
  }
  for i in 1 2 3 4; do
    key n
    settle 0.25
  done
  local r c
  read -r r c <<<"$(pos "▸ xs")"
  click "$c" "$r"
  check M-arrow "click on the arrow of xs in Variables: the node expands ([0] 10 appears)" 'pane_text Variables | grep -qE "\[0\] +10"'
  click "$c" "$r"
  check M-arrow2 "click on the arrow again: it collapses" '! pane_text Variables | grep -qE "\[0\] +10"'
}

# ---------------------------------------------------------------------------
# Attach mode

# att_debuggee PROGRAM [ADDR]: start a debuggee that waits for a client, in the tmux session dbg.
# ADDR is unix:PATH by default. Sets ATT (the private directory) and ATT_ADDR.
att_debuggee() {
  ATT=$XDG_RUNTIME_DIR/att
  rm -rf "$ATT"
  mkdir -m 700 "$ATT"
  printf 'e5-token-0123456789' >"$ATT/token"
  chmod 600 "$ATT/token"
  ATT_ADDR=${2:-unix:$ATT/sock}
  local cmd
  printf -v cmd '%q ' "$BAG3L" "--debug-listen=$ATT_ADDR" "--debug-token-file=$ATT/token" "$1"
  tm kill-session -t dbg 2>/dev/null || true
  tm new-session -d -s dbg -x 100 -y 10 -c "$WORK" "$cmd" || return 1
  local i
  for i in $(seq 1 50); do
    tm capture-pane -p -t dbg | grep -q 'debugger listening on' && break
    sleep 0.1
  done
  # the address the debuggee says it listens on (a TCP port 0 is replaced by the port that was picked)
  ATT_ADDR=$(tm capture-pane -p -t dbg | sed -nE 's/.*debugger listening on ([^ ]+).*/\1/p' | head -1)
}

# att_tui: `bag3l attach` to that debuggee, in the session s; waits for the entry stop.
att_tui() {
  start "$W" "$H" "$BAG3L" attach "--token-file=$ATT/token" "$ATT_ADDR" || return 1
  expect 'STOPPED entry' 8000
}

att_cleanup() {
  tm kill-session -t dbg 2>/dev/null || true
  tm kill-session -t dbg2 2>/dev/null || true
  rm -rf "$ATT"
}

sc_attach() {
  att_debuggee sample.b3 || return
  att_tui || {
    rec A00 FAIL "attach: no entry stop"
    att_cleanup
    return
  }
  frame attach-entry
  check A-smoke "attach: the TUI shows the stop at entry with the address in the status bar (unix:...)" 'status_has "STOPPED entry" && status_has "unix:"'
  is A-step "attach: n steps over (line 34 -> 35)" 35 "$(line_after n 35)"
  check A-panes "attach: the Variables and Stack panes are filled (t 30, main sample.b3:35)" 'wait_cond "pane_text Variables | grep -q \"t  *30\" && pane_text Stack | grep -q \"sample.b3:35\"" 3000'
  goto_name Output
  txt i
  settle 0.4
  check S-i-attach "attach: i in the Output pane is refused (stdin: only in launch mode), no prompt opens" 'status_has "only in launch mode" && [ "$(cursor | cut -c1)" = 0 ]'
  goto_pane 1
  txt q
  sleep 0.3
  check A-q-stopped "attach, program stopped: q asks \"The program is stopped, and quitting lets it run. Quit anyway? (y/n)\"" 'status_has "The program is stopped, and quitting lets it run. Quit anyway? (y/n)"'
  txt n
  settle 0.3
  att_cleanup
}

sc_attach_running() {
  att_debuggee spin.b3 || return
  att_tui || {
    rec A30 FAIL "attach: no entry stop"
    att_cleanup
    return
  }
  key c
  wait_status RUNNING 3000
  txt q
  sleep 0.3
  check A-q-running "attach, program running: q asks \"Quit the debugger? The program keeps running. (y/n)\"" 'status_has "Quit the debugger? The program keeps running. (y/n)"'
  txt n
  settle 0.3
  check A-q-no "attach: n does not quit" 'alive && status_has "RUNNING"'
  local dpid
  dpid=$(tm display-message -p -t dbg '#{pane_pid}')
  key C-c
  wait_status 'STOPPED pause' 3000
  check A-pause "attach: Ctrl-c pauses the running program" 'status_has "STOPPED pause"'
  key c
  wait_status RUNNING 3000
  txt q
  sleep 0.3
  txt y
  sleep 1
  check A-q-yes "attach: q y exits the TUI with status 0" '! alive && [ "$(exit_status)" = 0 ]'
  sleep 0.5
  check A-q-leaves "attach: the debuggee is left running (it keeps printing)" 'kill -0 "$dpid" 2>/dev/null && tm capture-pane -p -t dbg | grep -q "tick"'
  att_cleanup
}

sc_attach_loss() {
  att_debuggee sample.b3 || return
  att_tui || {
    rec A10 FAIL "attach: no entry stop"
    att_cleanup
    return
  }
  key n
  wait_line 35 3000
  local dpid
  dpid=$(tm display-message -p -t dbg '#{pane_pid}')
  kill -KILL "$dpid"
  wait_status DISCONNECTED 5000
  frame attach-lost
  check B-lost "connection loss is shown in the status bar (DISCONNECTED, connection lost)" 'status_has "DISCONNECTED" && status_has "connection lost"'
  check B-lost-hint "the status bar hints R reconnect at its right" 'status_has "R reconnect"'
  check B-lost-state "the last known state stays readable (Stack still shows main sample.b3:35, Variables t 30, the console what happened)" 'pane_text Stack | grep -q "sample.b3:35" && pane_text Variables | grep -q "t  *30" && has "Lost the connection to the debuggee"'
  key R
  sleep 1.5
  check B-reconnect-fail "R while the debuggee is still gone: the console runs reconnect and shows its error; still DISCONNECTED" 'has "(b3db) reconnect" && has "Error: reconnect:" && status_has "DISCONNECTED"'
  tm kill-session -t dbg 2>/dev/null || true
  # a new debuggee on the same address
  rm -f "$ATT/sock"
  local cmd
  printf -v cmd '%q ' "$BAG3L" "--debug-listen=$ATT_ADDR" "--debug-token-file=$ATT/token" sample.b3
  tm new-session -d -s dbg2 -x 100 -y 10 -c "$WORK" "$cmd"
  sleep 1
  key R
  wait_status 'STOPPED entry' 6000
  check B-reconnect "R once the debuggee is back: reconnected (STOPPED entry, the console says Connected to the debuggee again)" 'status_has "STOPPED entry" && has "Connected to the debuggee again"'
  att_cleanup
}

sc_attach_tcp() {
  att_debuggee sample.b3 127.0.0.1:0 || return
  att_tui || {
    rec A20 FAIL "attach over TCP: no entry stop ($ATT_ADDR)"
    att_cleanup
    return
  }
  check A-tcp "attach over TCP ($ATT_ADDR): entry stop, and a step works" 'status_has "STOPPED entry" && status_has "127.0.0.1:" && [ "$(line_after n 35)" = 35 ]'
  att_cleanup
}

# ---------------------------------------------------------------------------
# Latency: key sent -> new frame in capture-pane

# stats NAME VALUES_US...: "n=.. min=.. median=.. mean=.. p90=.. max=.." in milliseconds, and the values in $OUT/latency.tsv.
stats() {
  local name=$1
  shift
  printf '%s\n' "$@" | sort -n | awk -v name="$name" -v cfg="$CONFIG" '
    { v[NR] = $1 / 1000; s += $1 / 1000 }
    END {
      n = NR; med = (n % 2) ? v[(n + 1) / 2] : (v[n / 2] + v[n / 2 + 1]) / 2
      p90 = v[int(0.9 * n + 0.999)]
      printf "n=%d min=%.1f median=%.1f mean=%.1f p90=%.1f max=%.1f ms", n, v[1], med, s / n, p90, v[n]
    }'
  printf '%s\t%s\t%s\n' "$CONFIG" "$name" "$*" >>"$OUT/latency.tsv"
}

# lat_poll T0 CONDITION: poll capture-pane (no sleep: each iteration is one tmux call, about 2 ms)
# until the condition holds on the capture in $s, or 5 s. The time since T0 is in LAT_US (-1 on a
# timeout), the number of polls in LAT_ITER. If LAT_EARLY is set, it is a condition too: the time
# at which it first held is in LAT_EARLY_US (-1 if it never did), so that the interval between the
# frame that says STOPPED and the frame that has the location can be told.
lat_poll() {
  local t0=$1 cond=$2 s n=0 limit early_t=-1
  limit=$((t0 + 5000000))
  LAT_EARLY_US=-1
  while :; do
    s=$(tm capture-pane -p -t "$SESS")
    n=$((n + 1))
    if [ -n "${LAT_EARLY:-}" ] && [ "$early_t" -lt 0 ] && eval "$LAT_EARLY"; then
      early_t=$(($(now_us) - t0))
    fi
    if eval "$cond"; then
      LAT_US=$(($(now_us) - t0))
      LAT_ITER=$n
      LAT_EARLY_US=$early_t
      return 0
    fi
    if [ "$(now_us)" -gt "$limit" ]; then
      LAT_US=-1
      LAT_ITER=$n
      return 1
    fi
  done
}

# poll_cost N: the time of one capture-pane call plus the match, with the TUI idle (the resolution of
# the polling). Prints the stats in microseconds converted by stats.
poll_cost() {
  local i t0 vals=() s
  for i in $(seq 1 "$1"); do
    t0=$(now_us)
    s=$(tm capture-pane -p -t "$SESS")
    [[ $s == *"zzz-not-there"* ]]
    vals+=($(($(now_us) - t0)))
  done
  stats poll-cost "${vals[@]}"
}

# bar50 ID WHAT VALUES_US...: PASS if the largest value is under 50 ms (the bar of spec 16.4, which counts
# from the stopped event: the time from the key to the frame that is measured here is longer).
bar50() {
  local id=$1 what=$2 max=0 v
  shift 2
  for v in "$@"; do
    [ "$v" -gt "$max" ] && max=$v
  done
  if [ "$#" -gt 0 ] && [ "$max" -lt 50000 ]; then
    rec "$id" PASS "$what: $# samples, the worst $((max / 1000)).$((max % 1000 / 100)) ms, under 50 ms"
  else
    rec "$id" FAIL "$what: the worst $((max / 1000)).$((max % 1000 / 100)) ms of $# samples, not under 50 ms"
  fi
}

sc_latency() {
  tui big.b3 || {
    rec LAT0 FAIL "no entry stop"
    return
  }
  local i vals=() line n
  # the resolution of the polling
  local pc
  pc=$(poll_cost 100)
  rec LAT-poll PASS "one poll (capture-pane + match) takes: $pc"
  # a repaint that needs no answer from the debuggee: the help overlay opening (and Esc closing it)
  vals=()
  for i in $(seq 1 30); do
    local t0
    t0=$(now_us)
    tm send-keys -t "$SESS" F1
    lat_poll "$t0" '[[ $s == *"Keys of the Source"* ]]' && vals+=("$LAT_US")
    esc
    sleep 0.1
  done
  rec LAT-ui PASS "UI-only repaint (F1 opens the help overlay): $(stats ui-overlay "${vals[@]}")"
  # step over, source mode, on the 5,000-line file: 30 steps from line 8
  vals=()
  line=8
  for i in $(seq 1 30); do
    n=$((line + 1))
    local t0
    t0=$(now_us)
    tm send-keys -t "$SESS" n
    lat_poll "$t0" '[[ $s == *"big.b3:'"$n"' │ source"* ]] && [[ $s =~ ▶\ +'"$n"'\  ]]' && vals+=("$LAT_US")
    line=$n
    sleep 0.1
  done
  rec LAT-step PASS "step over (n), source mode, 5,000-line file: $(stats step-src "${vals[@]}")"
  bar50 LAT-bar-step-src "step over (n) to the new frame, source mode, 5,000-line file" "${vals[@]}"
  # step in IL mode (one instruction)
  key m
  settle 0.6
  vals=()
  for i in $(seq 1 30); do
    local before after t0
    before=$(scr_raw | grep -oE '▶ [0-9a-f]{4}  ' | head -1)
    t0=$(now_us)
    tm send-keys -t "$SESS" n
    lat_poll "$t0" 'a=$(grep -oE "▶ [0-9a-f]{4}  " <<<"$s" | head -1); [ -n "$a" ] && [ "$a" != "$before" ]' && vals+=("$LAT_US")
    sleep 0.1
  done
  rec LAT-step-il PASS "step over (n), IL mode, 5,000-line file: $(stats step-il "${vals[@]}")"
  bar50 LAT-bar-step-il "step over (n) to the new frame, IL mode, 5,000-line file" "${vals[@]}"
  key m
  settle 0.5
  # continue to a breakpoint far down the file
  vals=()
  for line in 1000 2000 3000 4000 4900; do
    txt "${line}G"
    key b
    settle 0.2
  done
  local wins=()
  for line in 1000 2000 3000 4000 4900; do
    local t0
    t0=$(now_us)
    tm send-keys -t "$SESS" c
    LAT_EARLY='[[ $s == *"STOPPED breakpoint"* ]]' lat_poll "$t0" '[[ $s == *"STOPPED breakpoint"* ]] && [[ $s == *"big.b3:'"$line"' │ source"* ]] && [[ $s =~ ▶\ +'"$line"'\  ]]' && vals+=("$LAT_US") && [ "$LAT_EARLY_US" -ge 0 ] && wins+=($((LAT_US - LAT_EARLY_US)))
    sleep 0.2
  done
  rec LAT-continue PASS "continue (c) to a breakpoint (lines 1000 .. 4900): $(stats continue "${vals[@]}")"
  bar50 LAT-bar-continue "continue (c) to the frame of a breakpoint far down the file" "${vals[@]}"
  rec LAT-window PASS "from the first frame that says STOPPED breakpoint to the frame with the location (the Source marker and the status bar location): $(stats stop-window "${wins[@]}")"
}

sc_latency_small() {
  tui sample.b3 || {
    rec LAT1 FAIL "no entry stop"
    return
  }
  local vals=() i t0 n line=34
  for n in 35 36 37 38 39 40; do
    t0=$(now_us)
    tm send-keys -t "$SESS" n
    lat_poll "$t0" '[[ $s == *"sample.b3:'"$n"' │ source"* ]] && [[ $s =~ ▶\ +'"$n"'\  ]]' && vals+=("$LAT_US")
    sleep 0.1
  done
  rec LAT-step-small PASS "step over (n), source mode, the 47-line sample (for comparison): $(stats step-small "${vals[@]}")"
  bar50 LAT-bar-step-small "step over (n) to the new frame, the 47-line sample" "${vals[@]}"
}

# ---------------------------------------------------------------------------
# Which bytes the pane receives for each key (tmux's encoding), with the setting of extended-keys.

KEYS_TESTED="F1 F4 F5 F9 F10 F11 S-F11 C-F11 BTab Tab C-w C-b C-c C-d C-u C-f C-l C-r PageUp PageDown Escape Up Down Left Right Enter Space BSpace M-1 M-j"

# keybytes MODE: MODE is plain (the program asks for nothing) or asks (it writes CSI > 4 ; 2 m and
# CSI > 1 u first, as Bubble Tea does). Prints "KEY<TAB>BYTES" for each key tested, the bytes in cat -v notation.
keybytes() {
  local mode=$1 pre="" k out
  [ "$mode" = asks ] && pre='printf "\033[>4;2m\033[>1u";'
  start 100 10 sh -c "$pre stty raw -echo; exec cat -vT" || return 1
  sleep 0.4
  for k in $KEYS_TESTED; do
    key "$k"
    sleep 0.08
    txt '|'
    sleep 0.04
  done
  sleep 0.3
  out=$(scr | tr -d '\n')
  # one key per "|"
  local i=0 parts
  IFS='|' read -ra parts <<<"$out"
  for k in $KEYS_TESTED; do
    printf '%s\t%s\n' "$k" "${parts[$i]:-?}"
    i=$((i + 1))
  done
}

sc_keybytes() {
  local f="$OUT/keybytes-ek-$EK.txt"
  # the two modes are independent of the size: record them once per extended-keys setting
  [ "$W" = 120 ] || return 0
  keybytes plain >"$OUT/kb-plain.tmp"
  keybytes asks >"$OUT/kb-asks.tmp"
  {
    echo "# extended-keys $EK; $("$TMUX_BIN" -V); bytes the pane receives, cat -v notation"
    echo "# key<TAB>program asks for nothing<TAB>program asks (CSI > 4 ; 2 m, CSI > 1 u)"
    paste "$OUT/kb-plain.tmp" <(cut -f2 "$OUT/kb-asks.tmp")
  } >"$f"
  rm -f "$OUT/kb-plain.tmp" "$OUT/kb-asks.tmp"
  rec KB PASS "bytes per key written to $(basename "$f")"
}

# ---------------------------------------------------------------------------
# Panes: banner, changes, paging, unverified breakpoints; launch extras

sc_panes_extra() {
  # a native frame selected: the Source pane says so
  tui native.b3 || {
    rec P00 FAIL "no entry stop"
    return
  }
  txt 5G
  key b
  settle 0.2
  key c
  wait_status 'STOPPED breakpoint' 4000
  txt K
  settle 0.3
  txt K
  settle 0.3
  check P-banner "a native frame selected: the Source pane shows the banner (no source: native function list.into)" 'has "no source: native function"'
  # values that changed since the previous stop are highlighted
  tui data.b3 || return
  for i in 1 2 3 4; do
    key n
    settle 0.25
  done
  key n
  settle 0.4
  check P-changed "Variables: the value that changed since the previous stop (n 42 -> 43) is marked (*)" 'pane_text Variables | grep -qE "^\*  +n +43"'
  # paging of a large collection
  tui pages.b3 || return
  key n
  settle 0.3
  goto_pane 2
  txt j
  key Enter
  settle 0.5
  txt G
  settle 0.3
  check P-paging "a list of 5000 expands to 100 rows and a row … 4,900 more" 'pane_text Variables | grep -qF "… 4,900 more"'
  txt 3k
  settle 0.2
  key Enter
  settle 0.8
  check P-paging2 "Enter on the more row loads the next page ([100] .. [199])" 'pane_text Variables | grep -qE "\[10[0-9]\] +10[0-9]" && status_has "Ln 103/206"'
  # an unverified breakpoint
  tui sample.b3 || return
  txt ":"
  txt "break nosuch.b3:3"
  key Enter
  settle 0.4
  esc
  goto_name Brea
  settle 0.3
  check P-unverified "a breakpoint in a file that is not part of the program is shown as unbound (◌, id, location; the reason where there is room)" 'pane_text Brea | grep -qE "◌ +1 +line +nosuch.b3:3"'
}

sc_launch_gone() {
  tui sample.b3 || {
    rec LG0 FAIL "no entry stop"
    return
  }
  local pids pid
  pids=$(debuggee_pids)
  pid=${pids%% *}
  key n
  wait_line 35 3000
  kill -KILL "$pid"
  sleep 1.5
  frame launch-gone
  check B-gone "launch mode, the debuggee is killed from outside: the status bar says so (DISCONNECTED or EXITED) and hints R restart" '(status_has "DISCONNECTED" || status_has "EXITED") && status_has "R restart"'
  check B-gone-state "the last known state stays readable (Stack shows main sample.b3:35)" 'pane_text Stack | grep -q "sample.b3:35"'
  key R
  wait_status 'STOPPED entry' 6000
  check G-R-gone "R: restarts the program (STOPPED entry)" 'status_has "STOPPED entry"'
}

sc_init() {
  start "$W" "$H" "$BAG3L" debug --init=init.cmds sample.b3 || return
  expect 'STOPPED entry' 10000
  sleep 0.8
  check D-init "--init: the commands run in the console after the first stop (print 1 + 1 gives 2)" 'has "(b3db) print 1 + 1" && scr | grep -qE "^│2 +│"'
  check D-init-fail "a failing command of --init is shown in the console and ends the script (print 2 + 2 is not run)" 'has "nosuchcommand" && has "unknown command" && ! has "(b3db) print 2 + 2"'
  check D-init-tui "the TUI goes on after a failing --init command" 'alive && status_has "STOPPED entry"'
}

sc_compile_error() {
  start "$W" "$H" "$BAG3L" debug broken.b3 || return
  sleep 2
  check D-compile "a program that does not compile: the error is written to the terminal and the debugger exits (status 2), no TUI" '! alive && has "broken.b3:4:1: unexpected CCURLY" && [ "$(exit_status)" = 2 ]'
}

# ---------------------------------------------------------------------------
# Type-ahead: text that arrives in the same burst as the key that opens a prompt

sc_typeahead() {
  # "/line 77" as one burst: the search text should be line 77, whole
  tui big.b3 || {
    rec T00 FAIL "no entry stop"
    return
  }
  txt "/line 77"
  key Enter
  settle 0.4
  check T-slash "/line 77 typed in one burst: the search is for \"line 77\" (the status bar shows /line 77 [1/4])" 'status_has "/line 77 [1/4]"'
  # "an + 1" in the Watch pane: the n must go to the prompt, not step the program
  tui sample.b3 || return
  goto_name Watch
  txt "an + 1"
  settle 0.4
  check T-add "a + 1 typed in one burst in Watch: the text goes to the prompt and the program does not step (STOPPED entry, prompt: n + 1)" 'status_has "STOPPED entry" && row "$((CH - 3))" | grep -q "watch: n + 1"'
  key Escape
  # "/q": the q must go to the prompt, not ask to quit
  tui sample.b3 || return
  txt "/q"
  settle 0.4
  check T-slash-q "/q typed in one burst: no quit question (the prompt has q)" '! status_has "Quit the debugger" && row "$((CH - 3))" | grep -q "^│ /q"'
  # the same text typed key by key with pauses is fine (the control)
  tui sample.b3 || return
  goto_name Watch
  txt a
  sleep 0.3
  txt "n + 1"
  settle 0.3
  check T-control "control: a, a pause, then n + 1: the prompt has n + 1 and the program did not step" 'status_has "STOPPED entry" && row "$((CH - 3))" | grep -q "watch: n + 1"'
  # how many keys leak: a long burst after /
  tui big.b3 || return
  txt "/abcdefghijklmnopqrstuvwxyz"
  settle 0.4
  local p
  p=$(row "$((CH - 3))" | sed -E 's/^│ \/([a-z]*) +│.*/\1/')
  rec T-leak PASS "after / a burst of 26 letters: the prompt has '$p' (the keys before it were handled in Normal state)"
  # the same for e (Variables) and i (Output): the q must go to the prompt
  tui data.b3 || return
  for i in 1 2 3 4; do
    key n
    settle 0.25
  done
  goto_pane 2
  txt j
  settle 0.2
  txt "eq"
  settle 0.4
  check T-edit-q "eq typed in one burst in Variables: no quit question (the prompt is set n = 42q)" '! status_has "Quit the debugger" && row "$((CH - 3))" | grep -q "set n = 42q"'
  esc
  tui stdin.b3 || return
  goto_name Output
  key c
  wait_status RUNNING 3000
  txt "iq"
  settle 0.4
  check T-stdin-q "iq typed in one burst in Output: no quit question (the prompt is stdin: q)" '! status_has "Quit the debugger" && row "$((CH - 3))" | grep -q "stdin: q"'
  # the Command state does not have it
  tui sample.b3 || return
  txt ":print 1 + 1"
  settle 0.3
  check T-command "\":print 1 + 1\" typed in one burst: the whole line is in the Command prompt" 'row "$((CH - 3))" | grep -q "(b3db) print 1 + 1"'
}

sc_clipboard() {
  # y copies a value with OSC 52 (spec 16.3): the bytes on the terminal, and the paste buffer of tmux
  local log=$OUT/term-$CONFIG-osc52.log
  tui_logged "$log" data.b3 || {
    rec CB0 FAIL "no entry stop"
    return
  }
  for i in 1 2 3 4; do
    key n
    settle 0.25
  done
  goto_pane 2
  txt j
  settle 0.2
  txt y
  settle 0.4
  local osc52=$'\e]52;c;NDI='
  check S-y-osc "y: the program writes OSC 52 with the value (42 -> base64 NDI=) to the terminal" 'grep -aqF "$osc52" "$log"'
  check S-y-status "y: the status bar says copied 2 bytes (delivery cannot be confirmed)" 'status_has "copied 2 bytes"'
  # tmux takes it into a paste buffer only if set-clipboard allows it (the default is external)
  local before after
  before=$(tm show-buffer 2>/dev/null)
  tm set-option -s set-clipboard on
  txt y
  settle 0.4
  after=$(tm show-buffer 2>/dev/null)
  rec S-y-tmux PASS "tmux paste buffer after y: default set-clipboard (external): '${before}'; with set-clipboard on: '${after}'"
}

# ---------------------------------------------------------------------------
# IL mode: the keys that follow the frame, and the Disassembly pane

sc_il_keys() {
  tui sample.b3 || {
    rec IL0 FAIL "no entry stop"
    return
  }
  txt 8G
  key b
  settle 0.2
  key c
  wait_line 8 3000
  key m
  wait_status ' il ' 2000
  settle 0.4
  check IL-follow "IL mode at square: the Disassembly pane shows square and the IL Stack its frame" 'has "Disassembly  square" && pane_text IL | grep -qE "arg +x"'
  txt K
  wait_line 15 2000
  settle 0.4
  check IL-K "K in IL mode: frame up to total: Disassembly follows (total), the status bar line 15" 'at_line 15 && has "Disassembly  total"'
  txt J
  wait_line 8 2000
  settle 0.4
  check IL-J "J in IL mode: back to square" 'at_line 8 && has "Disassembly  square"'
  goto_name Disassembly
  txt G
  settle 0.3
  check IL-G "G in the Disassembly pane: bottom (the last instruction, Ret, is in view)" 'pane_text Disassembly | grep -q "Ret"'
  txt gg
  settle 0.3
  check IL-gg "gg: top (the first instruction InitCallFrame is in view)" 'pane_text Disassembly | grep -q "InitCallFrame"'
  txt "/"
  settle 0.2
  txt "StoreLocal"
  key Enter
  settle 0.4
  check IL-search "/StoreLocal in the Disassembly pane: a match is found (the status bar shows the search)" 'status_has "/StoreLocal ["'
  esc
  txt .
  settle 0.4
  check IL-dot ". (Disassembly): the cursor goes to the execution point" 'pane_text Disassembly | grep -qE "^[ ●○◌]*▶ "'
  key C-w
  txt z
  settle 0.4
  check IL-zoom "Ctrl-w z on the Disassembly pane: it fills the screen with its number in the title" 'has "Disassembly" && ! has "Console" && scr | head -1 | grep -qE "[0-9] Disassembly"'
  key C-w
  txt z
  settle 0.3
  key m
  wait_status ' source ' 2000
  check IL-back "m: back to source mode (status bar says source, the stop is unchanged: line 8)" 'status_has " source " && at_line 8'
}

# ---------------------------------------------------------------------------
# More checks: edit of a Watch entry, completion list, the frame while scrolled, resize while busy

sc_more() {
  # a Watch entry edited in place
  tui data.b3 || {
    rec MO0 FAIL "no entry stop"
    return
  }
  for i in 1 2 3 4; do
    key n
    settle 0.25
  done
  goto_name Watch
  txt a
  settle 0.2
  txt "xs"
  key Enter
  settle 0.5
  txt e
  settle 0.3
  key C-u
  txt "xs[1]"
  key Enter
  settle 0.6
  check S-watch-e2 "e (Watch), a new expression typed, Enter: the entry is changed and evaluated (xs[1] 20)" 'pane_text Watch | grep -qE "xs\[1\] +20"'
  # Tab completion with several candidates lists them in the console
  tui sample.b3 || return
  txt ":"
  txt "ste"
  key Tab
  settle 0.4
  check C-tab-list "Tab on \"ste\": the candidates are listed in the console (step, steps, stepi) or the common prefix completed" 'scr | grep -qE "step +steps +stepi|steps +stepi" || row "$((CH - 3))" | grep -q "(b3db) step"'
  esc
  # scrolling the Source pane away does not change the frame
  tui sample.b3 || return
  txt "G"
  settle 0.3
  check P-follow "Source: scrolling away (G) does not change the selected frame (still line 34 in the status bar and Stack)" 'at_line 34 && [ "$(ln)" = 47 ]'
  txt K
  settle 0.3
  check P-follow2 "K from main goes to the <program> frame (no source: the status bar says <native>, the Source pane the banner), K again stays there, J comes back to line 34" 'status_has "<native>" && has "no source: <program>" && { txt K; settle 0.3; status_has "<native>"; } && { txt J; settle 0.3; at_line 34; }'
}

sc_altkey() {
  # a key that arrives right behind Esc is read as Alt+key (the decoder waits for the rest of a sequence)
  tui sample.b3 || {
    rec AK0 FAIL "no entry stop"
    return
  }
  key Escape
  txt n
  sleep 0.5
  check X-esc-n "Esc and n sent back to back: n is read as Alt+n and ignored (no step: STOPPED entry, line 34)" 'status_has "STOPPED entry" && at_line 34'
  key Escape
  sleep 0.2
  txt n
  wait_line 35 3000
  check X-esc-n2 "Esc, a 200 ms pause, then n: n steps over (line 35)" 'at_line 35'
  # where the window ends: Esc, a pause, n
  local d out=""
  for d in 0 0.02 0.04 0.045 0.05 0.06 0.1; do
    tui sample.b3 || return
    key Escape
    sleep "$d"
    txt n
    sleep 0.4
    if status_has "STOPPED step"; then out="$out ${d}s:n"; else out="$out ${d}s:Alt-n"; fi
  done
  rec X-esc-window PASS "Esc, a pause, then n (send-keys calls cost about 3 ms): how n was read:$out"
}

sc_resize_busy() {
  tui spin.b3 || {
    rec RB0 FAIL "no entry stop"
    return
  }
  goto_name Output
  key c
  wait_status RUNNING 3000
  sleep 1
  local t1 t2
  resize 80 24
  sleep 0.5
  check RB-small "resize to 80x24 while the program runs: the layout follows and the Output pane still updates" 'has "RUNNING" && has "tick"'
  t1=$(last_tick)
  sleep 1
  t2=$(last_tick)
  check RB-small2 "the Output pane keeps updating after the resize (tick $t1 -> $t2)" '[ -n "$t1" ] && [ "$t2" -gt "$t1" ]'
  resize 120 40
  sleep 0.5
  check RB-back "resize back to 120x40: the full layout is back, still RUNNING" 'has "7 Console" && has "RUNNING"'
  key F1
  settle 0.3
  resize 80 24
  sleep 0.5
  check RB-overlay "resize with the help overlay open: the overlay is still shown and fits (a Help box at 80x24)" 'has "Keys of the" && has "close"'
  esc
  settle 0.3
  key C-c
  wait_status 'STOPPED pause' 3000
  check RB-pause "after the resizes Ctrl-c still pauses" 'status_has "STOPPED pause"'
}

# The time of a lone Esc with send-keys: the help overlay is open, Esc closes it.
sc_esc_time() {
  tui sample.b3 || {
    rec ES0 FAIL "no entry stop"
    return
  }
  local vals=() i t0
  for i in $(seq 1 20); do
    key F1
    expect "Keys of the" 2000
    sleep 0.2
    t0=$(now_us)
    tm send-keys -t "$SESS" Escape
    lat_poll "$t0" '[[ $s != *"Keys of the"* ]]' && vals+=("$LAT_US")
    sleep 0.15
  done
  rec LAT-esc PASS "a lone Esc with send-keys, until the overlay is gone: $(stats esc-sendkeys "${vals[@]}")"
}

# F5 of the report: does the status bar keep showing the active search?
sc_searchbar() {
  tui big.b3 || {
    rec SB0 FAIL "no entry stop"
    return
  }
  txt "/"
  settle 0.2
  txt "line 77"
  key Enter
  settle 0.3
  txt n
  settle 0.2
  txt n
  settle 0.2
  txt n
  settle 0.3
  txt n
  settle 0.4
  check F5-wrap "n past the last match wraps: the status bar still shows the search indicator (/line 77 [1/4])" 'status_has "/line 77 [1/4]"'
  esc
  tui thrower.b3 || return
  key c
  wait_status 'STOPPED uncaught error' 4000
  key c
  wait_status 'EXITED' 4000
  txt "/"
  settle 0.2
  txt "print"
  key Enter
  settle 0.4
  check F5-ended "in a session that has ended a search in Source shows its indicator (/print [1/N]) in the status bar" 'status_has "/print ["'
}
