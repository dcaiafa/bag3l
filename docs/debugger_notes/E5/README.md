# E5 driver: the TUI in tmux

This directory has what is needed to repeat the evaluation of `docs/debugger_notes/E5.md`: a
driver that runs the real `bag3l debug` and `bag3l attach` TUI inside a private tmux server,
sends keys with `tmux send-keys`, reads the screen with `tmux capture-pane`, and writes one
line per check to a results file.

## Needs

- bash 5, tmux 3.x (run with 3.8), perl, gawk, `pgrep`, and python3 for `attach_client.py` and `table.py`.
- A `bag3l` binary: `go build -o /some/dir/bag3l ./cmd/bag3l` from the repository root.
- A short `XDG_RUNTIME_DIR` that the user owns: the launched debuggee listens on a Unix socket
  in a directory under it, and a socket path must be shorter than 108 bytes. The driver
  uses `$XDG_RUNTIME_DIR` as it is and checks that the debugger leaves no `b3d-*` directory in it,
  so give it an empty one:

      export XDG_RUNTIME_DIR=$(mktemp -d /run/user/$(id -u)/e5x-XXXXXX)

## Running it

    BAG3L=/some/dir/bag3l ./e5.sh -o /some/out                      # the whole matrix, all scenarios
    BAG3L=... ./e5.sh -o /some/out -m "120x40:off" step_src nav     # one configuration, two scenarios

A configuration is `COLSxROWS:EXTENDED_KEYS`. The default matrix is `120x40:off 120x40:on
80x24:off 80x24:on`. The scenarios are the `sc_*` functions of `scenarios.sh`; their names are
listed by `grep '^sc_' scenarios.sh`. A whole run of the matrix takes about 18 minutes.

The driver starts its own tmux server with `-L e5-PID` (override the name with `SOCK=...`) and
reads a configuration file that it writes into the output directory (`tmux-off.conf`,
`tmux-on.conf`), and no other: `escape-time 10` (the default of 3.8), `extended-keys off|on`,
`status off`, `remain-on-exit on`. It never touches the default server, and it kills its own
at the end (`tmux -L NAME kill-server`). The tmux server reads that file when it starts, which is
at the first `new-session`; a `set-option` before the first session is lost (a server with no
session exits at once). `start` in `lib.sh` checks `extended-keys` on the running server.

## Output

    OUT/results.tsv            CONFIG, ID, PASS|FAIL|NOTRUN, what was checked
    OUT/frames/                a few captured frames (CONFIG-NAME.txt)
    OUT/fail-CONFIG-ID.txt     the screen at the moment a check failed
    OUT/latency.tsv            every latency sample, in microseconds
    OUT/keybytes-ek-*.txt      which bytes the pane receives for each key (tmux's encoding)
    OUT/term-*.log             everything the program wrote to the terminal, in the runs that need it

`python3 -I table.py OUT/results.tsv [OUT/results-realclient.tsv]` prints the table of `E5.md`: one row for each row of
`rows.txt` (which lists the check ids behind it), the result in each configuration, and the evidence of a failure.

## The data in `results/`

`results.tsv` is one run of the whole matrix (`./e5.sh`, all scenarios, four configurations); `results-realclient.tsv`
is `realclient.sh -e off` and `-e on`; `latency.tsv` has every latency sample in microseconds (CONFIG, name, values);
`keybytes-ek-*.txt` has the bytes that the pane receives for each key; `table.md` is `table.py`'s output for the
two result files; `frames/` has the frames that `E5.md` shows and the screens of some checks that failed.

## Files

| File | What it is |
| --- | --- |
| `e5.sh` | The driver: options, the matrix, the loop over scenarios. |
| `lib.sh` | Helpers: the private tmux server, `key`/`txt`/`bytes`/`mouse`, the screen (`scr`, with the tab columns of tmux 3.8 put back), `expect`, `focus`, `check`/`is`/`rec`. |
| `scenarios.sh` | The scenarios, one `sc_*` function each. |
| `attach_client.py`, `realclient.sh` | A real tmux client in a pty, for the checks that `send-keys` cannot make: the prefix of tmux (`Ctrl-b`), tmux's mouse forwarding, `Esc` timing, the bytes of an xterm, OSC 52. `realclient.sh -e off` and `-e on` run it for the two settings. |
| `table.py`, `rows.txt` | The table of the report: rows, and the check ids behind each. |
| `results/` | The data of the run that the report is about (see below). |
| `samples/` | The programs: `sample.b3` (functions, a loop, a coroutine, a caught throw, output), `data.b3`, `pages.b3`, `native.b3`, `spin.b3`, `busy.b3`, `flood.b3`, `stdin.b3`, `fault.b3`, `thrower.b3`, `hostile.b3`, `evalspin.b3`, `broken.b3`, `init.cmds`, and `gen_big.sh`, which writes the 5,000-line `big.b3`. |

## Things the driver has to know about tmux 3.8

- `capture-pane` keeps a hard tab that the program used to move its cursor over blank cells as one
  `\t`: the frame has fewer columns than the screen. `scr` puts the blanks back.
- `send-keys` does not go through tmux's prefix table or its input parser, so the prefix
  `Ctrl-b` and tmux's mouse handling need a real client (`realclient.sh`).
- A fake terminal that does not answer the queries of tmux (device attributes, version, colors) makes tmux hold a
  lone `Esc` for 500 ms instead of `escape-time` (the log of `tmux -vv` says "increasing delay (active query)"), whatever
  the program in the pane does. `attach_client.py` answers them like an xterm; without that the TUI looks half a second slow.
- A key sent right behind `Esc` arrives as `Alt+key`, because the program waits for the rest of an
  escape sequence: the driver pauses after every `Esc` (`esc` in `lib.sh`).
- The focus is not in the window title (the TUI sets none). The focused pane is the one whose title
  is drawn in reverse video; `focus` reads it from `capture-pane -e`.
