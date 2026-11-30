| Row | Result | 120x40 (ek off/on) | 80x24 (ek off/on) | client 120x40 (ek off/on) | Evidence |
| --- | --- | --- | --- | --- | --- |
| **Global keys (16.3)** | |  |  |  | |
| `:` Command prompt | works | ok/ok | ok/ok | -/- |  |
| `F5`, `c` Continue | works | ok/ok | ok/ok | -/- |  |
| `F10`, `n` Step over (line / instruction) | works | ok/ok | ok/ok | -/- |  |
| `F11`, `s` Step into | works | ok/ok | ok/ok | -/- |  |
| `Shift-F11`, `o` Step out | works | ok/ok | ok/ok | -/- |  |
| `Ctrl-c` Pause / cancel evaluation | works | ok/ok | ok/ok | -/- |  |
| `R` Restart / reconnect | works | ok/ok | ok/ok | -/- |  |
| `F9`, `b` Toggle breakpoint (line, column with a count, IL address) | works | ok/ok | ok/ok | -/- |  |
| `B` Enable / disable breakpoint | works | ok/ok | ok/ok | -/- |  |
| `m`, `F4` Toggle source / IL | works | ok/ok | ok/ok | -/- |  |
| `K`, `J` Frame up / down | works | ok/ok | ok/ok | -/- |  |
| `]c`, `[c` Next / previous coroutine | works | ok/ok | ok/ok | -/- |  |
| `.` Jump to the execution point | works | ok/ok | ok/ok | -/- |  |
| `Tab`, `Shift-Tab` | works | ok/ok | ok/ok | -/- |  |
| `Ctrl-w h/j/k/l` | works | ok/ok | ok/ok | -/- |  |
| `Ctrl-w 1`..`9` | works | ok/ok | ok/ok | -/- |  |
| `Ctrl-w z` Zoom | works | ok/ok | ok/ok | -/- |  |
| `F1`, `?` Help overlay | works | ok/ok | ok/ok | -/- |  |
| `Ctrl-l` Redraw | works | ok/ok | ok/ok | -/- |  |
| `q` Quit (with confirmation) | works | ok/ok | ok/ok | -/- |  |
| **Navigation keys (16.3)** | |  |  |  | |
| `j`/`k`, `Down`/`Up` | works | ok/ok | ok/ok | -/- |  |
| `h`/`l`, `Left`/`Right` (scroll; collapse / expand in trees) | works | ok/ok | ok/ok | -/- |  |
| `Ctrl-d`/`Ctrl-u` | works | ok/ok | ok/ok | -/- |  |
| `Ctrl-f`/`Ctrl-b`, `PgDn`/`PgUp` (with `send-keys`; `Ctrl-b` under tmux's prefix: see the last rows) | works | ok/ok | ok/ok | -/- |  |
| `gg`, `G`, `NG`, counts | works | ok/ok | ok/ok | -/- |  |
| `zz` | works | ok/ok | ok/ok | -/- |  |
| `/`, `n`, `N` | works | ok/ok | ok/ok | -/- |  |
| **Pane-specific keys (16.3)** | |  |  |  | |
| Source `gf` | broken | FAIL/FAIL | FAIL/FAIL | -/- | S-gf: gf (Source): a fuzzy picker of the program's files; known: T8.2 (gf flashes "open a file: not implemented yet") |
| Source `gd` | broken | FAIL/FAIL | FAIL/FAIL | -/- | S-gd: gd (Source): jumps to the definition of the function under the cursor; known: T8.2 (gd flashes "go to definition: not implemented yet") |
| Disassembly `gd` | works | ok/ok | ok/ok | -/- |  |
| Source, Variables `p` | works | ok/ok | ok/ok | -/- |  |
| Source, Variables `w` | works | ok/ok | ok/ok | -/- |  |
| Variables, Watch, IL Stack `Enter`, `Space` | works | ok/ok | ok/ok | -/- |  |
| Variables, Watch, IL Stack `e` | works | ok/ok | ok/ok | -/- |  |
| Variables `W` | works | ok/ok | ok/ok | -/- |  |
| Variables `y` (the program writes OSC 52 and the status bar says `copied N bytes`; under tmux see the last rows) | works | ok/ok | ok/ok | -/- |  |
| Watch `a`, `d` | works | ok/ok | ok/ok | -/- |  |
| Stack, Coroutines `Enter` | works | ok/ok | ok/ok | -/- |  |
| Breakpoints `Enter`, `Space`, `d` | works | ok/ok | ok/ok | -/- |  |
| Output `i` (launch mode; refused in attach mode) | works | ok/ok | ok/ok | -/- |  |
| **Mouse (16.3)** | |  |  |  | |
| Mouse: click focuses and places the cursor | works | ok/ok | ok/ok | -/- |  |
| Mouse: gutter click toggles a breakpoint | works | ok/ok | ok/ok | -/- |  |
| Mouse: click on a tree arrow | works | ok/ok | ok/ok | -/- |  |
| Mouse: click on a tab label | works | ok/ok | ok/ok | -/- |  |
| Mouse: wheel scrolls the pane under the pointer, focus stays | works | ok/ok | ok/ok | -/- |  |
| Mouse: ignored while an overlay is open | works | ok/ok | ok/ok | -/- |  |
| **Input model and the rules that resolve overlaps (16.3)** | |  |  |  | |
| Command state: `Enter` runs the line and stays; empty `Enter` repeats the last step | works | ok/ok | ok/ok | -/- |  |
| Command state: cursor on the prompt in Command, hidden in Normal | works | ok/ok | ok/ok | -/- |  |
| Function keys keep their meaning in Command | works | ok/ok | ok/ok | -/- |  |
| One-shot prompts `/` `e` `a` `i` return to Normal on `Enter` or `Esc` | works | ok/ok | ok/ok | -/- |  |
| Console: history, `Ctrl-r`, Tab completion | works | ok/ok | ok/ok | -/- |  |
| A leading digit is a count; `Ctrl-w N` / `Ctrl-w z` | works | ok/ok | ok/ok | -/- |  |
| No chord timeout | works | ok/ok | ok/ok | -/- |  |
| `?` is help only | works | ok/ok | ok/ok | -/- |  |
| `n`, `N` with a search: next / previous match; without: step over; `Esc` clears; `F10` steps | works | ok/ok | ok/ok | -/- |  |
| The status bar shows the active search (`/pattern [i/N]`) | broken | FAIL/FAIL | FAIL/FAIL | -/- | F5-wrap: n past the last match wraps: the status bar still shows the search indicator (/line 77 [1/4]) (+ F5-ended) |
| Alt combinations are not bound | works | ok/ok | ok/ok | -/- |  |
| Pending keys are shown, `Esc` cancels them | works | ok/ok | ok/ok | -/- |  |
| Type-ahead: the text typed in the same burst as `/`, `a`, `e`, `i` goes to the prompt (a bracketed paste does) | broken | FAIL/FAIL | FAIL/FAIL | FAIL/FAIL | T-slash: /line 77 typed in one burst: the search is for "line 77" (the status bar shows /line 77 [1/4]) (+ T-add, T-slash-q, T-edit-q, T-stdin-q, RC-burst) |
| **Details fixed by the implementation (16.3)** | |  |  |  | |
| `Ctrl-c` pauses; a SIGINT from outside is `Ctrl-c`, two do not end the debugger | works | ok/ok | ok/ok | -/- |  |
| SIGTERM and SIGHUP end the debugger: terminal restored, debuggee ended, exit 128+n | works | ok/ok | ok/ok | -/- |  |
| `q` asks one question per mode (launch; attach; attach, program stopped) | works | ok/ok | ok/ok | -/- |  |
| `R` is hinted when it can be used; refused while the program is alive | works | ok/ok | ok/ok | -/- |  |
| `--init`: a failing command is shown and ends the script; the TUI goes on | works | ok/ok | ok/ok | -/- |  |
| Launched program's output in the Output pane; no screen: on the terminal | works | ok/ok | ok/ok | -/- |  |
| **Behavior requirements (16.4)** | |  |  |  | |
| 16.4 The UI never blocks; panes show a pending state; stale answers dropped | works | ok/ok | ok/ok | -/- |  |
| 16.4 A stop repaints within 50 ms, with at least the location | works | ok/ok | ok/ok | -/- |  |
| 16.4 While the program runs, Output updates and navigation works | works | ok/ok | ok/ok | -/- |  |
| 16.4 Connection loss in the status bar; reconnect offered; last state readable | works | ok/ok | ok/ok | -/- |  |
| 16.4 Colors from the 16-color palette | works | ok/ok | ok/ok | -/- |  |
| 16.4 NO_COLOR honored; attributes kept; no state by color alone | works | ok/ok | ok/ok | -/- |  |
| 16.4 Text from the debuggee is sanitized | works | ok/ok | ok/ok | -/- |  |
| **Layout and panes (16.1, 16.2)** | |  |  |  | |
| 16.1 Layout adapts: side by side at 90, stacked below, code and console below 80x20, too small below 30x8 | works | ok/ok | ok/ok | -/- |  |
| 16.1 Predefined layouts default, il, wide, data | works | ok/ok | ok/ok | -/- |  |
| 16.1 Pane titles carry numbers, in reading order, kept while zoomed | works | ok/ok | ok/ok | -/- |  |
| 16.2 Source: gutter marks, banner for a native frame, follows the frame | works | ok/ok | ok/ok | -/- |  |
| 16.2 Variables: changed values marked, paging | works | ok/ok | ok/ok | -/- |  |
| 16.2 Output: scrollback 10,000, stderr marked and tinted, searchable, follows the tail | works | ok/ok | ok/ok | -/- |  |
| 16.2 Status bar: run state and stop reason | works | ok/ok | ok/ok | -/- |  |
| 16.2 IL mode: Disassembly and IL Stack follow the frame, browse, search | works | ok/ok | ok/ok | -/- |  |
| 16.4 Resize while the program runs or an overlay is open | works | ok/ok | ok/ok | -/- |  |
| **Terminals and multiplexers (S6 7.3): through a real tmux client, and what cannot be tested here** | |  |  |  | |
| `Ctrl-b` (page up) typed through a real tmux client with the default prefix | unreliable | - | - | - | swallowed (RC-ctrl-b: the cursor stays on line 100) and the next key goes to tmux (RC-ctrl-b-next); `Ctrl-b Ctrl-b` delivers one (RC-ctrl-b-ctrl-b); substitute `PgUp` (RC-pgup) |
| A lone `Esc` (65 ms median with `send-keys`, 77 ms through a real client) and `Alt+key` right behind it | works | ok/ok | ok/ok | ok/ok |  |
| Keys through a real tmux client: `F1`, `F5`, `F10`, `F11` as an xterm sends them, a lone `Esc`, mouse reports forwarded by tmux | works | -/- | -/- | ok/ok |  |
| `extended-keys on` with a program that asks for modifyOtherKeys (`Ctrl-c`, `Ctrl-w`, `Shift-Tab` in `CSI 27;m;k~` form) | works | -/- | -/- | -/ok |  |
| `y` (OSC 52) with tmux's default `set-clipboard external` | unreliable | - | - | - | the program writes OSC 52 (S-y-osc) and says `copied 2 bytes` (S-y-status), but through a real tmux client nothing reaches the terminal and no tmux buffer is set (RC-osc52-default, RC-osc52-buffer); with `set-clipboard on` it does (RC-osc52-on) and the buffer has the value (RC-osc52-buffer2); substitute (S6): `p` prints the value in the console |
| `F11`, `Shift-F11` in GNOME Terminal, Konsole, Windows Terminal, xfce4-terminal (fullscreen) | untestable | - | - | - | no terminal emulator on the machine, and tmux sees the key only after the emulator did; substitutes `s`, `o` stay as S6 7.3 says |
| `F10` (menu accelerator), `F1` (help of the terminal, media keys), `F5`/`F9`/`F4` (reload, media keys) | untestable | - | - | - | same; substitutes `n`, `?`, `c`, `b`, `m` |
| `Ctrl-w` closing the tab of a browser-hosted terminal; `Alt-1`..`9` switching terminal tabs | untestable | - | - | - | needs that terminal; Alt chords are not bound (X-alt), `Tab`/`Shift-Tab` and `:focus PANE` are the alternatives |
| Source inline values (optional, 16.2) | not run | - | - | - | T8.2 has not built them |
| A stale answer (from before a resume) dropped, observed directly | not run | - | - | - | needs a debuggee that delays an answer; B-stale only shows that a pending evaluation does not hold up a step |
