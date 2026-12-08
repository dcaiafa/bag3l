# Tasks: explicit native errors

The design is `docs/errors.md`; section numbers below refer to it. Its section
2 lists the decisions that are settled, and section 10 the work items these
tasks implement.

## How to run this

- One phase, seven tasks, four waves:
  1. **T1** alone: the Go API and the library types that every other task
     uses.
  2. **T2, T3, T4 and T5 in parallel**, after T1 is merged. They classify the
     errors of different packages (see "Files" under each task); the overlaps
     are listed below.
  3. **T6**, the flip, after all of wave 2 is merged.
  4. **T7**, the docs, after T6.
- **Why the flip is last.** Design section 10 says items 1 to 3 land together,
  because making every native error a fault before the builtins build typed
  errors would leave the branch red. This order keeps every merge green
  instead: until T6, a plain error is still catchable (with the root type), so
  wave 2 can turn the catchable errors of section 6.8 into typed errors
  without breaking anything. T6 then makes every remaining plain error a
  fault. A test written in wave 2 that expects a fault (`catch e` does not
  catch) cannot pass before T6, so wave 2 writes none; those tests are T6's.
- Full test command: `make test` (it runs the suite a second time with
  `-tags bag3ldebug`). Every task leaves it green.
- Test output is noisy by design (see "Tests" in `CLAUDE.md`): judge a run by
  its `FAIL` / `ok` lines.
- **Overlaps in wave 2.** T3 and T5 both edit `lib/str/str.go` (T3:
  `str.lines`; T5: `str.join`). T4 and T5 both edit `lib/global` (T4:
  `sleep.go`, `prompt.go`; T5: the iterator natives). T2 and T4 both touch
  stream errors: T2 owns the readers and writers of files and standard I/O,
  T4 those of a `Process`. Each junior lists in its report every hunk it
  changed in a file that existed before.
- New files in `lib/core` get a prefix per task: T1 `errors.go`, T2
  `io_errors*.go`, T5 `close*.go`.
- Generated files: after editing a `*.stubgen`, run `go generate ./lib/<pkg>/`
  and commit the `*.stubgen.go`; never edit it. `lib/testdata/exports.golden`
  is regenerated after a merge, not merged by hand (`go test ./lib -run
  TestExportsGolden -update`; read the diff).
- Golden files of the debugger (transcripts, frames) may change where they
  show the type of a builtin's error (`error_type("")` becomes
  `error_type("not found")`, for instance), and after T6 where the `runtime`
  filter stops on errors that were catchable before. Rewrite them with
  `-update` (see "Debugger" in `CLAUDE.md`) and check that every hunk is one of
  these two changes.
- **Messages do not change** (D9). A test that compared a builtin's message
  before still passes. A typed error wraps the Go error with `vm.WrapError`,
  never with `fmt.Errorf` around it, and never with `vm.NewError(t,
  err.Error(), nil)`, which would drop `Unwrap`.
- **Bag3l errors pass through** (D11, section 6.7). A classifying helper
  leaves alone an error that is or wraps a `*vm.RuntimeError`. A junior that
  finds a native which rewraps such an error with `%v` fixes it with `%w` (or
  returns it as is), and reports it.
- `T6` is what the rest of the language builds on. After it is merged, have a
  fresh agent review `internal/vm/runtime_error.go`, the wrap sites in
  `internal/vm/vm.go` and `SignalError` against sections 6.2, 6.7 and 6.9
  before starting T7.
- Tests are bag3l snippets run by `internal/btesting` (`RunSubO`,
  `RunSubErr`), or Go tests where a snippet cannot reach (a host builtin, an
  injected error). Each task lists its tests; that list is the scope.

## Tasks

- [ ] **T1 Go API and library types.** Design sections 5, 6.2 (`WrapError`
  and `Message()` only) and 6.7 (the `lib/core` block).
  - Files: `internal/vm/runtime_error.go`, new `lib/core/errors.go`,
    `lib/error/error.stubgen` (and its `.stubgen.go`),
    `lib/testdata/exports.golden`.
  - `vm.WrapError(t *ErrorType, err error, data Value) *RuntimeError`: an
    error of type `t` (nil: `RootErrorType`) with `Err` set to `err`, no
    stack. Until T6 the `Recoverable` field still exists: set it to true.
  - `Message()`: `Err.Error()` when `Err` is set, otherwise the rule it has
    now. `NewError` never sets `Err`, so its messages do not change.
  - Do **not** change `Recoverable`, `newRuntimeError`, `wrapRuntimeError`,
    the wrap sites or `SignalError`: that is T6.
  - `lib/core/errors.go`: the five types and `IOError`, `ParseError`,
    `ContextError` exactly as section 6.7 declares them. `nil` and `io.EOF`
    are returned unchanged (compare `io.EOF` with `==`, as a reader would),
    and so is an error that is or wraps a `*vm.RuntimeError`.
  - `lib/error`: export `IO`, `NotFound`, `Parse`, `Exec` and `Timeout` as
    stubgen constants, like `Error` (``const IO ErrorType =
    `#core.IOErrorType` ``, with `lib/core` imported in the spec). If the
    generator does not accept the import or the constant, stop and report;
    do not move the types into `internal/vm` without the tech lead.
  - Tests:
    - `internal/vm`: `WrapError` gives `Message() == err.Error()`,
      `ErrType() == t`, `errors.Is(rerr, sentinel)` through it, and a nil
      `t` is the root type. `WrapError` of a `*RuntimeError` (a typed one,
      and one with a stack) returns a new error: type `t`, the inner
      `Message()` without its stack, no stack of its own, and `errors.As`
      reaches the inner one. Do not add a guard that returns the inner error
      (section 6.2, "`WrapError` overrides").
    - `lib/core`: each helper on `nil`, `io.EOF`, an `fs.ErrNotExist` error
      (`NotFound`), another error (`IO` / `Parse`), a `*RuntimeError` and an
      error wrapping one with `%w` (unchanged); `ContextError` on
      `context.DeadlineExceeded` (`Timeout`) and `context.Canceled`
      (unchanged).
    - `lib/error`: `error.NotFound.parent == error.IO`, the descriptions of
      section 5, and a host builtin returning `vm.WrapError(core.IOErrorType,
      ...)` is caught by `catch e of error.IO` with the Go error's text as its
      message (extend `host_error_test.go`).

- [ ] **T2 Files, file system and standard I/O.** Design section 6.8 (the
  `error.IO` and `error.NotFound` rows, and "Streams").
  - Files: `lib/file`, `lib/path/filepath`, `lib/os`, `lib/io`,
    `lib/intrinsic/home.go`, new `lib/core/io_errors*.go` if a shared reader
    or writer wrapper is needed.
  - The builtins of the `error.IO` row return `core.IOError(err)` for the
    errors the design lists. Their other errors (open options, `seek`'s
    whence, `filepath.match`, `filepath.rel`, a `mkdir_temp` pattern with a
    separator, writer-call usage) stay plain: they become faults in T6.
  - **Streams.** The reader that `GetNativeReader` returns and the writer
    that `GetNativeWriter` returns, for files, standard input, standard
    output and standard error, wrap their Go errors with `core.IOError`.
    Write a small wrapper type (`Read`/`Write` that pass `io.EOF` through and
    classify everything else) and use it there, so that every consumer
    (`read`, `lines`, `io.out`, `sha1`, `discard`, ...) gets a typed error
    without being edited. `print`, `log` and `probe` write through the
    standard output and error of `lib/io`: classify there, so that
    `lib/global` is not edited. If a consumer bypasses `GetNativeReader` /
    `GetNativeWriter` (reads an `*os.File` directly), report it and classify
    in the consumer.
  - The wrapper must keep whatever interfaces the consumers type-assert on
    the native reader or writer (`io.ReaderFrom`, `io.WriterTo`, `Fd()`,
    ...): check them, and say in the report which ones you kept.
  - Tests (bag3l snippets on temporary files):
    - `file.open` and `file.read_all` of a missing path: `catch e of
      error.NotFound`, message unchanged.
    - `file.create` in a directory that does not exist (`NotFound`), and
      `filepath.mkdir` of a path that exists (`IO`, not `NotFound`).
    - one `filepath` and one `os` builtin (`os.set_workdir` of a missing
      directory).
    - a stream: reading a file that was closed (`read(f)` after `close(f)`)
      is `error.IO`.
    - a `stream()` of a generator that throws a typed error, consumed by
      `read`: the program catches the generator's own type (the wrapper does
      not reclassify it).

- [ ] **T3 Parsers.** Design section 6.8 (the `error.Parse` row).
  - Files: `lib/int`, `lib/float`, `lib/encoding/json`,
    `lib/encoding/base64`, `lib/encoding/csv`, `lib/time` (`time.parse`
    only), `lib/str/str.go` (`str.lines` only).
  - Each builtin of the row returns `core.ParseError(err)` for the parse
    failure. Specifically:
    - `int.parse`: a `*strconv.NumError` for the input is `Parse`. An invalid
      base is the caller's: check the base before calling `strconv` and
      return a plain error for it.
    - `int.into` of a string: the error of `String.ToInt` is `Parse`. Leave
      its `MakeNonRecoverableError` for a value that is not convertible
      alone: T6 removes it.
    - `json.decode`: the parse error is `Parse`; a reader's error wrapped
      with `%w` stays the reader's (the helper already does this).
    - `base64.decode`: `base64.CorruptInputError`, from a string or a
      reader, is `Parse`; the "invalid mode" error stays plain.
    - `csv.decode`: a `*csv.ParseError` and a record without a requested
      column are `Parse`; the option errors stay plain, and the reader's
      errors pass through. `csv.encode` is unchanged.
    - `time.parse`: `*time.ParseError` is `Parse`. `time.in` and
      `time.load_location` are unchanged (faults after T6).
    - `str.lines`: `bufio.ErrTooLong` is `Parse`; the reader's errors pass
      through.
  - Tests: per builtin above, malformed input caught with `catch e of
    error.Parse`, message unchanged. For `json.decode` and `csv.decode`, also
    a `stream()` of a generator that throws a typed error: the program
    catches the generator's type, not `Parse`.

- [ ] **T4 Exec, timeouts and prompt.** Design sections 6.8 (the
  `error.Exec` and `error.Timeout` rows, "Exec", "Cancellation"), 6.9 (the
  `prompt` paragraph) and 6.10 (the `exec` and `prompt` bullets).
  - Files: `lib/exec`, `lib/global/sleep.go`, `lib/global/prompt.go`.
  - `sleep`: return `core.ContextError(ctx.Err())`.
  - `Process`:
    - a failure to start (`cmd.Start`, the pipes) is `error.Exec` with no
      data;
    - a non-zero exit seen while reading is `error.Exec` with the exit status
      as `e.data` (an Int), and the message it has now (status plus the tail
      of standard error);
    - a kill by a signal that the `Process` did not send is `error.Exec`
      with no data;
    - a read or write error on its pipes is `error.IO`;
    - an error of a Bag3l stdin reader, or of the writer of its standard
      error, passes through unchanged;
    - the context's error goes through `core.ContextError`.
  - **First error wins** (6.10): a later error replaces only `nil` and
    `io.EOF`, and the status of a kill that the `Process` sent itself never
    replaces anything. This is the race in which `Wait`'s `signal: killed`
    overwrites the stdin error or the deadline.
  - `exec.read_all`: start failure and kill as above; a non-zero exit is
    still its result, not an error.
  - `prompt`: in the validator wrapper, an error with a type
    (`rerr.ErrType() != nil`) becomes the validation message, as now; any
    other error ends the prompt and propagates unchanged. Survey re-asks
    whenever a validator returns an error and has no way to abort, so the
    wrapper stores the error and returns nil (survey accepts the answer and
    returns), and `prompt` then returns the stored error instead of the
    answer. Survey's errors other than
    `terminal.InterruptErr` (no terminal, end of input) are `core.IOError`;
    `InterruptErr` stays plain (a fault after T6).
  - Tests:
    - `sleep` inside `co.run_with_timeout` is caught by `catch e of
      error.Timeout` (follow `lib/co/run_with_timeout_test.go`, which uses
      `synctest` for the deadline).
    - `read(exec.exec(["sleep", "5"]))` inside a short `co.run_with_timeout`
      is `error.Timeout`, not `error.Exec` (a real process: keep the timeout
      short, no `synctest`).
    - a command that does not exist: `error.Exec`, `e.data == nil`.
    - `sh -c 'echo oops >&2; exit 3'` read to the end: `error.Exec`,
      `e.data == 3`, message unchanged.
    - the hazard: a stdin `stream()` whose generator throws a typed error,
      into a command that keeps running (`sh -c 'cat >/dev/null; sleep 3'`):
      the program catches the generator's type. Run it enough times, or
      arrange the timing, to show that the kill no longer wins.
    - `prompt` needs a terminal, so its snippets test only what it rejects
      before asking (`lib/global/prompt_test.go`). Test the validator wrapper
      from Go instead, through a constructor exported for tests
      (`NewPromptValidatorForTest` in a `fortest.go` file): a callback that
      throws a typed error makes the validator return an error with that
      message and stores nothing; a callback that fails with a fault (`1 /
      0`) makes it return nil and stores the fault, which is what `prompt`
      returns.

- [ ] **T5 Close errors.** Design section 6.10 (the "Close errors" bullet).
  - Files: new `lib/core/close.go`, `lib/core/core.go` (`CloseReader`),
    `lib/core/list_from_iter.go`, and in `lib/global` the iterator natives
    the bullet lists (`batch`, `filter`, `flatten`, `map`, `probe`, `take`,
    `next`, `first`, `print`/`print_iter`, `print_table`, `reduce`, `stat`,
    `has`, `mapreduce`), `lib/str/str.go` (`str.join` only).
  - `core.CloseIter(m, iter, &err)` as section 6.10 declares it, and use it
    at every `defer m.IterClose(...)` the bullet lists. The `Close` methods of
    the iterators of `batch`, `filter`, `flatten`, `map`, `probe_iter` and
    `take` return the error of closing their source; the closes in `filter`
    and `next` that drop it return it when nothing else failed.
  - `core.CloseReader` returns the error of `Close`, and its callers report
    it when nothing else failed (the same rule). Find them with `grep -rn
    CloseReader lib`.
  - Leave `$close_iter` with `throw_on_error` false as it is: it drops the
    error on purpose.
  - Leave alone the closes on an error path (another error is already
    leaving): they are correct.
  - Tests: one table-driven test in `lib/global` (and one in `lib/str` for
    `str.join`) that runs each native above on a generator that yields two
    values and throws a typed error from a `defer` when it is closed early or
    at its end, and expects the program to catch that type. One case where
    the native's own error and the close error both happen: the native's
    error wins. One case for `CloseReader` through `read` of a `stream()` of
    such a generator.

- [ ] **T6 The flip.** Design sections 6.1 (last paragraph but one), 6.2,
  6.5 (`resume`), 6.7, 6.9, 7 (`ErrorInfo.Recoverable`) and 8.2.
  - Files: `internal/vm` (`runtime_error.go`, `vm.go`, `error_type.go`,
    `debug.go`, `debug_eval.go`), `internal/stub/stub.go`,
    `internal/debugger` (`engine_errors.go`, `err_bp_hook.go`, `err_bp.go`,
    `dapserver/exec_exception.go`), `lib/int/int.go`, `lib/global/mod.go`,
    `lib/str/str.go` (`repeat` only), and the tests and goldens that change.
  - `RuntimeError`: remove the field `Recoverable`; add the method
    `Recoverable()` (`errType != nil`); `ErrType()` returns `errType` (nil
    for a fault). `NewError` and `WrapError` stop setting the field.
  - `newRuntimeError(err)` and `wrapRuntimeError(vm, &err)` lose the
    `recoverable` parameter: a plain error is a fault. Update the five call
    sites in `vm.go` and `debug_eval.go`.
  - Remove `NonRecoverableError` and `MakeNonRecoverableError`. Their call
    sites return the wrapped error itself: `internal/stub/stub.go`
    (`ErrInsufficientArgs`, `ErrTooManyArgs`, `ErrInvalidArg`),
    `ErrStackOverflow`, `ErrIteratorRunning`, `error_type.go`,
    `debug_eval.go` (two), the debugger's `ErrTerminated`, `mod`,
    `str.repeat`, `int.into`. Update the comments that describe them.
  - `newInjectedRuntimeError` (and so `SignalError`): an error that is or
    wraps a `*RuntimeError` as it is; any other a fault, marked injected.
    Update `SignalError`'s doc comment (an interrupt is a fault, D10).
    `cmd/bag3l/main.go` needs no change.
  - The debugger: `ErrorInfo.Recoverable` from the method; `DebugWillCatch`
    and the DAP server use it.
  - `go build ./...` must show no reference to the removed names; `grep -rn
    NonRecoverable` finds none outside history.
  - Tests:
    - `tests/interrupt_test.go`: an injected plain error is not caught by
      `catch e`, the defers of the frames it leaves run, and `Run` returns
      it. An injected `vm.NewError(...)` is caught by its type.
    - `lib/error/host_error_test.go`: a host builtin returning a plain error
      raises a fault (`catch e` does not catch it); one returning
      `vm.WrapError` is caught and `errors.Is` sees through it from Go.
    - one case per bullet of section 8.2 that `catch e` no longer catches
      (pick one builtin per bullet); turn the existing tests that asserted
      the opposite (the "not set up" tests of `lib/accum`, and any other the
      suite finds) into such cases.
    - `catch e of error.Error` does not catch `1 / 0` (if
      `tests/try_catch_test.go` does not already say so).
    - Rewrite the debugger goldens that change (see "How to run this") and
      read every hunk.

- [ ] **T7 Docs.** Design section 10, item 6.
  - Files: `docs/vm.md`, `docs/debugger.md`, `CLAUDE.md`,
    `internal/stub/README.md`, `internal/stub/stubgen/README.md`.
  - `docs/vm.md`, "Try / catch / throw": replace the "TODO (audit pending)"
    note and the description of recoverability with the rule of D7 and D8,
    pointing at `docs/errors.md` sections 6.7 and 6.8; `NonRecoverableError`
    no longer exists.
  - `docs/debugger.md` section 9.4: the `runtime` filter stops on every
    fault, which now includes a builtin used wrongly, an interrupt and any
    plain error of a native.
  - `CLAUDE.md`, "Conventions": rewrite the paragraph on runtime errors. A
    new VM-level or native error is a plain `error` (a fault); a builtin
    makes an error catchable only with `vm.WrapError`, `vm.NewError` or the
    helpers of `lib/core/errors.go`, following `docs/errors.md` section 6.8;
    `vm.MakeNonRecoverableError` is gone.
  - The two stub READMEs: one paragraph on how a builtin returns a catchable
    error, pointing at the design.
  - No tests. Check the docs against the code as merged; where T1 to T6
    recorded a difference from the design in their notes, the docs follow
    the code.

## Notes from earlier tasks

(The tech lead adds a note here, or under the task that uses it, after each
merge.)
