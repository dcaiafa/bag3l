# End-to-end tests of the debugger

`go test ./tests/debugger` builds the `bag3l` command, and runs each case of
`testdata/` through it, in the directory of the case and with no standard input, as

    bag3l --debug --no-tui --init script.cmds [extra arguments] program [program arguments]

It compares what the command writes (its standard output, and then its standard
error, if it wrote any) with `transcript.golden` of the case, and its exit
status with the one the case expects (0 unless it says). It also requires that
the debugger left nothing behind in its runtime directory.

## Adding a case

1. Make the directory `testdata/NAME/` with the program, and `script.cmds`, the
   debugger commands (spec 15; `#` starts a comment, `;` separates commands).
   The program is the only `.b3` file of the directory; a case with more files
   (imported packages) says which is the program, in the header. Anything the
   program reads goes in the directory, whose files are the ones it sees.
2. Run `go test ./tests/debugger -run 'TestTranscripts/NAME' -update`, which
   writes `transcript.golden`.
3. Read `transcript.golden`. It is what the debugger wrote, and the test says
   only that it still does. Commit the directory.

`-update` rewrites the goldens of the cases that it runs, and the one of the
attach test (`testdata/attach.golden`).

## The header of the script

The lines of the script that start with `#!` are the header, `#! key: value`:

| Key | Meaning |
| --- | --- |
| `program` | The program, and its arguments, separated by blanks: `#! program: wc.b3 notes.txt`. Default: the only `.b3` file. |
| `arg` | One more argument for `bag3l --debug`, as it is written, before the program: `#! arg: --json`, `#! arg: --exec=break 5; continue`. Repeat it for more; `-x` and its value are two. |
| `status` | The exit status that the command must end with. Default: 0. |

The commands of the script run first (`--init`), then each `--exec`, in order.
A script that ends is what ends the debugger: it ends the program that is alive
(status 0), or the status is the program's exit code if it had ended, or 3 if a
command failed.

## What is normalized, and what a transcript can depend on

- The directory of the case is `<dir>`, the runtime directory `<tmp>`, and the
  version of the debuggee that `status` shows `<version>`.
- In `--json` cases the ids of frames and the addresses are masked, and every
  line must parse as an object with a known `type`, with no member twice. The
  start of coroutine 1 is dropped: the debugger sees it only if it attached
  before the program began, which it does not tell.
- The output of the program is shown before the stop or the exit that follows
  it. Three things are not ordered: what the program writes on its standard
  output and on its standard error between two stops, what it writes while a
  command evaluates an expression (`print f()`), against the answer of the
  command, and (`--json`) what it writes after a coroutine starts, against the
  event of the coroutine. Keep those out of a case, or put a stop between them.
- `info packages` lists the packages of the standard library, which change with
  it: it does not make a good golden. A program that imports a package of its
  own has it as a directory next to the program, `import "//util"` for
  `util/util.b3`.
- An instruction address has the index of its package, which changes with the
  packages of the standard library. Only `$global` has a fixed one, 0.

## Cases that depend on time

The cases whose names start with `e3_` (conformance of execution control and
inspection) keep their order of events the same on a loaded machine in one of three
ways:

- a margin of a factor of ten or more between sleeps: `e3_coroutine_step` has a worker
  that wakes up in 30 ms and a main that sleeps for 500 ms;
- sleeps of an hour, which a script never waits for: the program is ended by the end of the
  script (`e3_coroutines`), and the script has no command that waits for its exit;
- a coroutine that is made ready, and not blocked, by a main that is busy for longer than
  the coroutine's sleep (`e3_coroutine_ready`).

A new case that sleeps should do the same.

## What a case cannot do

- Run `-c` code: a case needs a `.b3` file.
- Wait between two commands, or interrupt one: `pause`, an idle stop, a coroutine that
  becomes ready during a stop, and a breakpoint set while the program runs are not
  testable here.
- Name the directory of the case in the script, so a breakpoint on an absolute path
  (spec 9.1) is not testable.
