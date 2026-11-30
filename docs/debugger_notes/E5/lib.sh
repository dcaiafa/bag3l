#!/usr/bin/env bash
# lib.sh: helpers of the E5 driver (sourced by e5.sh). Needs bash 5 (EPOCHREALTIME),
# tmux 3.x, perl and gawk. Everything runs on a private tmux server (-L "$SOCK") that reads
# no user configuration (only the file that boot writes); nothing touches the default server.

TMUX_BIN=${TMUX_BIN:-/usr/bin/tmux}
SOCK=${SOCK:-e5-$$}
SESS=s

# The server reads TMUX_CONF when it starts (at the first new-session, not before: a server
# started with no session exits at once, and takes the options set on it along).
TMUX_CONF=${TMUX_CONF:-/dev/null}

tm() { "$TMUX_BIN" -L "$SOCK" -f "$TMUX_CONF" "$@"; }

now_us() { printf '%s' "${EPOCHREALTIME/./}"; }

# ---------------------------------------------------------------------------
# Server and session

# boot EXTENDED_KEYS: a fresh private server with no user configuration, only what this
# file sets: escape-time as the default of tmux 3.8 made explicit, extended-keys as asked,
# no status line, and the dead pane kept so that its last screen and exit status can be read.
boot() {
  tm kill-server 2>/dev/null || true
  TMUX_CONF=${OUT:-.}/tmux-$1.conf
  cat >"$TMUX_CONF" <<EOF2
set -s escape-time 10
set -s extended-keys $1
set -g status off
set -g remain-on-exit on
set -g history-limit 2000
EOF2
}

# start W H COMMAND...: a detached session of that size running the command (the words
# are quoted for sh) in $WORK. CW and CH are the size, for the helpers below.
start() {
  local w=$1 h=$2 cmd
  shift 2
  printf -v cmd '%q ' "$@"
  tm kill-session -t "$SESS" 2>/dev/null || true
  tm new-session -d -s "$SESS" -x "$w" -y "$h" -c "${WORK:-.}" "$cmd" || return 1
  CW=$w CH=$h
  export CW CH
  # the options are those of the configuration (a server that did not read it would be silent)
  if [ -n "${EK:-}" ] && [ "$(tm show-options -sv extended-keys)" != "$EK" ]; then
    echo "driver error: extended-keys is not $EK on the server" >&2
    return 1
  fi
}

# resize W H: a live resize of the window.
resize() {
  tm resize-window -t "$SESS" -x "$1" -y "$2"
  CW=$1 CH=$2
  export CW CH
}

# alive: the program of the pane is still running.
alive() { [ "$(tm display-message -p -t "$SESS" '#{pane_dead}' 2>/dev/null)" = 0 ]; }

# exit_status: the exit status of the program of a dead pane ("" while it is alive).
exit_status() { tm display-message -p -t "$SESS" '#{pane_dead_status}' 2>/dev/null; }

pane_pid() { tm display-message -p -t "$SESS" '#{pane_pid}'; }

# ---------------------------------------------------------------------------
# Keys

# key NAME...: tmux key names (F10 S-F11 C-w BTab PageUp Enter Escape Space Up Down ...).
key() { tm send-keys -t "$SESS" "$@"; }

# txt STRING: the characters of STRING, with no key-name lookup.
txt() { tm send-keys -t "$SESS" -l -- "$1"; }

# bytes HEX...: raw bytes (send-keys -H), e.g. bytes 1b 5b 41.
bytes() { tm send-keys -t "$SESS" -H "$@"; }

# mouse BUTTON COL ROW press|release: an SGR mouse report written to the pane, bypassing
# tmux's mouse handling (COL and ROW are 0-based cells). Button 0 is the left one, 64 the
# wheel up, 65 the wheel down.
mouse() {
  local fin=M seq
  [ "$4" = release ] && fin=m
  printf -v seq '\033[<%d;%d;%d%s' "$1" "$(($2 + 1))" "$(($3 + 1))" "$fin"
  # shellcheck disable=SC2046
  bytes $(printf '%s' "$seq" | od -An -tx1)
}

# ---------------------------------------------------------------------------
# The screen

# norm: reads a capture-pane -p and puts back the columns that tmux 3.8 folds into a tab.
# The TUI moves its cursor across blank cells with hard tabs (Bubble Tea does when the tty
# does not expand them) and tmux 3.8 keeps each of them as one \t in the capture.
norm() {
  perl -CSD -ne 'BEGIN { $w = $ENV{CW} } chomp;
    if (/\t/) { my ($o, $c) = ("", 0);
      for my $ch (split //) {
        if ($ch eq "\t") { my $n = (int($c / 8) + 1) * 8; $n = $w - 1 if $n > $w - 1; $o .= " " x ($n - $c); $c = $n }
        else { $o .= $ch; $c++ } }
      $_ = $o }
    print "$_\n"'
}

# scr: the screen as text, with the columns right.
scr() { tm capture-pane -p -t "$SESS" | norm; }

# scr_raw: the capture as tmux gives it (the fast one: no perl).
scr_raw() { tm capture-pane -p -t "$SESS"; }

# scr_e: the screen with its attributes.
scr_e() { tm capture-pane -p -e -t "$SESS"; }

# row N: row N (1-based) of the screen.
row() { scr | sed -n "${1}p"; }

# status: the status bar row of the TUI (the last but one).
status() { scr | sed -n "$((CH - 1))p"; }

# has TEXT: TEXT is on the screen now.
has() { local s; s=$(scr_raw); [[ $s == *"$1"* ]]; }

# expect TEXT [MS]: wait until TEXT is on the screen (default 3000 ms).
expect() {
  local limit=$(($(now_us) + ${2:-3000} * 1000)) s
  while :; do
    s=$(scr_raw)
    [[ $s == *"$1"* ]] && return 0
    [ "$(now_us)" -gt "$limit" ] && return 1
    sleep 0.02
  done
}

# gone TEXT [MS]: wait until TEXT is no longer on the screen.
gone() {
  local limit=$(($(now_us) + ${2:-3000} * 1000)) s
  while :; do
    s=$(scr_raw)
    [[ $s != *"$1"* ]] && return 0
    [ "$(now_us)" -gt "$limit" ] && return 1
    sleep 0.02
  done
}

# wait_cond CONDITION [MS]: poll the shell command CONDITION (a string, evaluated here) until it
# succeeds (default 3000 ms). For what a pane fetches after the stop, which the status bar
# does not wait for.
wait_cond() {
  local limit=$(($(now_us) + ${2:-3000} * 1000))
  while :; do
    eval "$1" && return 0
    [ "$(now_us)" -gt "$limit" ] && return 1
    sleep 0.05
  done
}

# settle: let the TUI finish what a key started (a repaint takes a few frames).
settle() { sleep "${1:-0.25}"; }

# esc: the Escape key, followed by a pause. The program tells a lone Escape from the start of
# an escape sequence by waiting (S6 section 3.3: 50 ms, and tmux's escape-time adds 10), so
# a key sent right behind Escape arrives as Alt+key and is lost: always pause after it.
esc() {
  key Escape
  sleep 0.15
}

# cmd TEXT: ":" (Command state), TEXT, Enter, and Escape back to Normal.
cmd() {
  txt ":"
  txt "$1"
  key Enter
  sleep 0.15
  esc
}

# focus: the title of the pane that has the focus (bold and reverse), as drawn.
focus() {
  scr_e | perl -CSD -ne 'while (/\e\[1;7m(?:\e\[\d+m)*([^\e]*)/g) { print "$1\n" }' | head -1
}

# focus_pane: the name of that pane without its number: "Source", "Stack", ...
focus_pane() { focus | sed -E 's/^[0-9]+ //; s/ .*//'; }

# cursor: "flag x,y" of the terminal cursor as tmux sees it (flag 1 = visible).
cursor() { tm display-message -p -t "$SESS" '#{cursor_flag} #{cursor_x},#{cursor_y}'; }

# title: the pane title that the program set with OSC 0/2 (the host name when it set none).
title() { tm display-message -p -t "$SESS" '#{pane_title}'; }

# ln: the "Ln N/M" of the status bar: prints N.
ln() { status | sed -nE 's/.*Ln ([0-9]+)\/[0-9]+.*/\1/p'; }

# loc: the "file:line" of the status bar (second to last field before the mode).
stop_line() { status | sed -nE 's/^[^│]*│[^│]*│[^│]*│ *[^│: ]*:([0-9]+).*/\1/p; t; s/.*[a-z0-9_]+\.b3:([0-9]+).*/\1/p' | head -1; }

# ---------------------------------------------------------------------------
# What the program wrote to the terminal

# last_of LOGFILE STRING...: of the strings, the one that occurs last in the file ("" if none).
last_of() {
  local f=$1
  shift
  perl -0777 -e 'open my $h, "<:raw", shift or exit; local $/; my $s = <$h>; my ($b, $n) = (-1, "");
    for my $a (@ARGV) { my $i = rindex($s, $a); if ($i > $b) { $b = $i; $n = $a } } print $n' "$f" "$@"
}

# ---------------------------------------------------------------------------
# Results

# rec ID PASS|FAIL|NOTRUN EVIDENCE...: one line in $RESULTS; a FAIL also saves the screen.
rec() {
  local id=$1 st=$2
  shift 2
  printf '%s\t%s\t%s\t%s\n' "$CONFIG" "$id" "$st" "$*" >>"$RESULTS"
  if [ "$st" = FAIL ]; then
    {
      echo "# $CONFIG $id: $*"
      scr
    } >"$OUT/fail-$CONFIG-$id.txt" 2>/dev/null
    printf '  FAIL %-8s %s\n' "$id" "$*" >&2
  else
    printf '  %-4s %-8s %s\n' "${st/PASS/ok}" "$id" "$*"
  fi
}

# check ID EVIDENCE CONDITION: PASS if the shell command CONDITION (a string, evaluated here,
# so the functions of this file are there) succeeds. EVIDENCE says what was expected.
check() {
  local id=$1 ev=$2
  if eval "$3"; then rec "$id" PASS "$ev"; else rec "$id" FAIL "$ev"; fi
}

# is ID NAME WANT GOT: PASS if the two strings are equal.
is() {
  if [ "$3" = "$4" ]; then rec "$1" PASS "$2: $4"; else rec "$1" FAIL "$2: want [$3] got [$4]"; fi
}

# frame NAME: save the screen in $OUT/frames/CONFIG-NAME.txt.
frame() {
  mkdir -p "$OUT/frames"
  scr >"$OUT/frames/$CONFIG-$1.txt"
}

# ---------------------------------------------------------------------------
# Cleanup

cleanup_server() { tm kill-server 2>/dev/null || true; }
