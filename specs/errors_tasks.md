# Tasks: explicit native errors

The design is `specs/errors.md`; section numbers below refer to it. Its section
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
  5. **T8**, faults and cleanup code, after T7. It was added when the review
     after T6 and T6 itself left two questions open, and the user decided
     both (design D12). After it is merged, a fresh agent reviews the
     changes to the unwinder against design 4.2, 6.5 and 6.10.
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

- [x] **T1 Go API and library types.** Design sections 5, 6.2 (`WrapError`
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

- [x] **T2 Files, file system and standard I/O.** Design section 6.8 (the
  `error.IO` and `error.NotFound` rows, and "Streams").
  - Files: `lib/file`, `lib/path/filepath`, `lib/os`, `lib/io`,
    `lib/intrinsic/home.go`, new `lib/core/io_errors*.go` if a shared reader
    or writer wrapper is needed.
  - The builtins of the `error.IO` row return `core.IOError(err)` for the
    errors the design lists. Their other errors (open options, `seek`'s
    whence, `filepath.match`, `filepath.rel`, a `mkdir_temp` pattern with a
    separator, writer-call usage) stay plain: they become faults in T6.
  - **Streams** (rewritten by the tech lead before wave 2: see "T2, before
    it started" in the notes, and design 6.8 "Streams" as it is now). The
    stream values classify their own errors: the `Read` and `Write` that a
    consumer calls on a `File`, on the standard input and on the standard
    output and error of `lib/io` return `core.IOError(err)`, with `io.EOF`
    unchanged. Every consumer (`read`, `lines`, `io.out`, `sha1`, `discard`,
    `print`, `log`, `probe`, ...) then gets a typed error without being
    edited, `lib/global` included. `GetNativeReader` and `GetNativeWriter`
    keep returning the raw `*os.File`: only `lib/exec` and the DAP server
    call them, to hand the file to a command.
  - These values embed an `*os.File`, so `io.WriteString` and `io.Copy` reach
    its `WriteString`, `ReadFrom` and `WriteTo` and bypass a `Write` or
    `Read` defined on the value. Define the three as well. `WriteString`
    classifies like `Write`. `ReadFrom(r)` and `WriteTo(w)` call the method of
    the `*os.File`, with the raw file of the other end, only when the other
    end is backed by an `*os.File` too (it is a `core.NativeReader` /
    `core.NativeWriter` whose native value is an `*os.File`), and return
    `core.IOError(err)`: both ends are files, so every error is an I/O
    error, and the copy keeps the kernel's fast path. Otherwise they copy
    with `io.Copy` over this value stripped of the method (`struct{
    io.Writer }{f}`, `struct{ io.Reader }{f}`), so that each end classifies
    its own errors and the error of the other end is returned unchanged.
  - Inside `lib/file` and `lib/io`, every read or write of an `*os.File` goes
    through the classifying value (`File.Call` and `write_to0` call `io.Copy`
    on a raw `*os.File` today). A writer installed with `SetStdout` or
    `SetStderr` that is a plain `io.Writer` is classified too, in
    `wrapWriter`; one that is already a `vm.Writer` is used as it is.
  - Say in the report which methods and interfaces of the stream values you
    kept, added or changed (`Fd()`, `io.ReaderFrom`, `io.WriterTo`, ...).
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
    - the `io.Copy` paths (`ReadFrom` / `WriteTo`), added by the tech lead:
      a file copied to a file (`dst(src)`) copies the bytes, and is
      `error.IO` when `dst` was closed; a file copied to a writer that is not
      a file, and a reader that is not a file copied to a closed file
      (`error.IO`); a `stream()` of a generator that throws a typed error
      written to a file (`file.write_to` and the writer call): the program
      catches the generator's type.
  - Lead notes:
    - Do not edit `lib/core/core.go` (T5 changes `CloseReader` and
      `WriterBase.Call` there): shared code goes in `lib/core/io_errors.go`.
    - T5 changes, in parallel, the `core.CloseReader(...)` lines of
      `read_all0` and `write_to0` (`lib/file/file.go`) and of `out0` and
      `err0` (`lib/io/io.go`). Leave those lines as they are.

- [x] **T3 Parsers.** Design section 6.8 (the `error.Parse` row).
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
  - Lead notes:
    - `json.decode` of a reader: classify the errors of the JSON decoder and
      of the parser only. An error that the input reader returned is returned
      unchanged, a plain Go error included: it is a fault by design (the
      error of a closed iterator under `stream()`, for instance), and
      `core.ParseError` around everything would make it an `error.Parse`. One
      test for it.
    - `int.parse` with an invalid base: the message stays what it is today.
    - T5 changes, in parallel, the `core.CloseReader(...)` lines of `decode1`
      (`lib/encoding/json/json.go`), of `csvIter.next` and `csvIter.close`
      (`lib/encoding/csv/csv.go`) and of the close of the `lines` iterator
      (`lib/str/str.go`). Leave those lines as they are.

- [x] **T4 Exec, timeouts and prompt.** Design sections 6.8 (the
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
  - Lead notes:
    - Keep "first error wins" in one method of `Process` (what `setError` is
      today), so that every site records an error through it.
    - T5 makes `core.CloseReader` return the error of `Close`, in parallel,
      and does not edit `lib/exec/exec.go`. Leave the three
      `core.CloseReader(p.stdin)` lines as they are: the tech lead wires the
      close error of the stdin reader into the `Process` after both tasks
      are merged.
    - T2 does not change what `GetNativeReader` and `GetNativeWriter` return
      (the raw `*os.File`), so the way a `Process` hands a file to the
      command stays as it is.

- [x] **T5 Close errors.** Design section 6.10 (the "Close errors" bullet).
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
  - Lead notes:
    - Do not edit `lib/exec/exec.go`: T4 rewrites the error handling of
      `Process` in parallel. Its three `core.CloseReader(p.stdin)` calls
      still compile when `CloseReader` returns an error, and the tech lead
      wires them after both tasks are merged.
    - Other tasks edit, in parallel, the functions around these call sites
      of `CloseReader`: `read_all0` and `write_to0` (`lib/file/file.go`, T2),
      `out0` and `err0` (`lib/io/io.go`, T2), `decode1`
      (`lib/encoding/json/json.go`, T3), `csvIter` (`lib/encoding/csv/csv.go`,
      T3) and the `lines` iterator (`lib/str/str.go`, T3). Change only what
      the close error needs there, and list each hunk in the report.

- [x] **T6 The flip.** Design sections 6.1 (last paragraph but one), 6.2,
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

- [x] **T7 Docs.** Design section 10, item 6.
  - Files: `specs/vm.md`, `specs/debugger.md`, `CLAUDE.md`,
    `internal/stub/README.md`, `internal/stub/stubgen/README.md`.
  - `specs/vm.md`, "Try / catch / throw": replace the "TODO (audit pending)"
    note and the description of recoverability with the rule of D7 and D8,
    pointing at `specs/errors.md` sections 6.7 and 6.8; `NonRecoverableError`
    no longer exists.
  - `specs/debugger.md` section 9.4: the `runtime` filter stops on every
    fault of the program, which now includes a builtin used wrongly and any
    plain error of a native. An interrupt is a fault too, but the engine
    does not stop at an error injected from outside, as 9.4 already says.
    (Corrected by the tech lead after the review: this bullet and design
    section 7 said that the filter stops on an interrupt.)
  - `CLAUDE.md`, "Conventions": rewrite the paragraph on runtime errors. A
    new VM-level or native error is a plain `error` (a fault); a builtin
    makes an error catchable only with `vm.WrapError`, `vm.NewError` or the
    helpers of `lib/core/errors.go`, following `specs/errors.md` section 6.8;
    `vm.MakeNonRecoverableError` is gone.
  - The two stub READMEs: one paragraph on how a builtin returns a catchable
    error, pointing at the design.
  - No tests. Check the docs against the code as merged; where T1 to T6
    recorded a difference from the design in their notes, the docs follow
    the code.
  - Lead notes:
    - Sweep the whole of `specs/vm.md` and `specs/debugger.md`, not only the
      sections named above, for statements that the code has made false:
      `NonRecoverableError`, `MakeNonRecoverableError`, the `Recoverable`
      field, an injected error or an interrupt that a `try` catches, a
      builtin's error that is catchable because it is a builtin's. The
      review found some in `specs/vm.md` outside "Try / catch / throw"
      (`grep -n "ecoverable\|SignalError\|interrupt" specs/vm.md`).
    - Where `specs/vm.md` lists quirks or limitations of the unwinder, add
      the three that design section 9 gained after the review (cleanup
      errors lost during unwinding, a fault and the iterator of a `for`
      loop, a typed error injected while a `try` is entered), each in a
      sentence that points at the design.
    - In `CLAUDE.md` change only the paragraph that the task names, and any
      other sentence that is now false.

- [x] **T8 Faults and cleanup code.** Design D12 and sections 4.2 (its last
  paragraph), 6.5 (from "For a fault" to its end), 6.6 (its last bullet),
  6.10 (the `exec` and "Close errors" bullets), 7 and 9, as the user's
  decisions changed them (`666d257`).
  - Files: `internal/vm` (`vm.go`: `resume` and `iterNext`; `try_catch.go`;
    `runtime_error.go`), `internal/ast/for_stmt.go`, `lib/intrinsic`
    (`close_iter.go`, `intrinsic.stubgen` and its `.stubgen.go`),
    `lib/core/close.go`, the natives of the "natives" bullet below,
    `lib/exec/exec.go` (`closeStdin` only), `specs/vm.md`, `specs/debugger.md`,
    `CLAUDE.md`, and the tests and goldens that change.
  - `vm.IsFault(err)` and `vm.CleanupError(err, cleanupErr)`, as section 6.5
    declares them, in `runtime_error.go`.
  - `resume`:
    - A fault is offered to the implicit entries only. `findImplicitCatch`
      (`try_catch.go`) returns the innermost entry of the frame whose handler
      `Fn.isImplicitCatch` knows, and `resume` enters it as it enters a
      clause that matched: `tryCatches` is truncated to its `base`, so a
      `try` of the program above it is left. No other entry is ever tested
      for a fault.
    - A defer that fails while an error unwinds the frame: `CleanupError`
      decides. When the fault of the defer goes on, it is the error of the
      frame as it is, with no `defer threw error` wrapper around it.
  - `iterNext`: the close after the `next` of a native iterator failed goes
    through `CleanupError`. When the error of the close goes on, it is
    wrapped (`wrapRuntimeError`) after the close: that is where it is raised.
  - `$close_iter(iter, leaving)`: the second parameter becomes the error
    that is leaving the loop (`Any?`), nil when the loop ended or broke, as
    section 6.10 says. The `for` rewrite passes `$e` in its handler and nil
    at the end of the loop.
  - Natives: `core.CloseIter` uses `CleanupError`. So does every native that
    closes an iterator or a reader while an error of its own is leaving and
    drops the error of the close. Find them with `grep -rnE
    '^\s*(m\.IterClose\(|[a-z.]+\.Close\(m\)|core\.CloseReader\()' lib`
    (a call whose result is not used) and `grep -rn closeErr lib` (the
    closures that T5 wrote). The `Close` of `flatten`, which closes two
    iterators, combines their errors with it too. Leave `Process.setError`
    as it is; in `Process.closeStdin` the error of the close replaces the
    recorded error when `CleanupError` says so, with `io.EOF` counting as no
    error.
  - Docs: `specs/vm.md` (the `for` paragraph, "Defer", "Errors and faults",
    and "Bugs and quirks": the two quirks that this task removes go, and the
    two that design section 9 gained come), `specs/debugger.md` 9.4, and the
    conventions paragraph of `CLAUDE.md`, wherever they now say otherwise.
  - Tests:
    - `tests/`: a fault in the body of a `for` over a generator runs the
      generator's defers, then those of the frame, and still ends the
      program. One case each for a builtin used wrongly (`sort(5)`), `1 / 0`
      and an interrupt (`SignalError` of a plain error, as
      `tests/interrupt_test.go` does). Two nested loops: the inner generator
      is closed first. A `try` of the program inside the loop, and one
      around it, with `catch e` and with `catch e of error.Error`: none
      catches the fault.
    - A defer that divides by zero while `throw "typed"` unwinds, under a
      caller's `catch e`: the program ends with `divide by zero`, and the
      clause does not run. The same with an interrupt that is delivered
      while such a defer runs. The other pairs keep the first error: an
      error with a type from a defer while a fault unwinds, an error with a
      type from a defer while another unwinds (the caller catches the
      first), and a fault from a defer while a fault unwinds.
    - A fault from a close while an error with a type is leaving ends the
      program, once per mechanism: the handler of `for` (`$close_iter`),
      `iterNext` (`for x in skip_while(gen(), func(v) { throw "typed" }) {}`
      with a defer of `gen` that divides by zero), `core.CloseIter` (a
      native of `lib/global`), the error path of a native (`filter`), a
      reader (`json.decode` of a `stream()` with malformed input), and the
      stdin of a `Process` that exits with a non-zero status. One case where
      the error of the close has a type: it is still dropped.
    - `internal/vm`: `IsFault` and `CleanupError` on nil, a plain error, an
      error with a type, a fault, and an error that wraps each with `%w`.
  - Goldens: the code of every `for` loop changes (the second argument of
    `$close_iter`), so `tests/testdata/disasm` and the debugger goldens that
    show instructions or addresses can change. Rewrite them with `-update`
    (see "Debugger" in `CLAUDE.md`) and read every hunk: each must be that
    change, or an address that it moved.

## Notes from earlier tasks

(The tech lead adds a note here, or under the task that uses it, after each
merge.)

### General

- Commits carry no `Co-Authored-By` line: the git-commit skill forbids it.
- `TestConsoleWritesEachStopOnceInARealProgram` (`internal/debugger/tui`)
  fails now and then when the machine is loaded (`expected 5, actual 4`). It
  did so before this project (about 12 runs in 150 under load at `ec29971`,
  none when run alone). A red `make test` that shows only this test is not
  caused by a task: run the test alone, then the suite again.
- `TestDebugEvalStress` (`tests`) is load-sensitive in the same way (`a
  coroutine was stopped in its hook: "0" is not greater than or equal to
  "1"`). With several suites running at once (load average above 30) it
  failed about 10 runs in 40, at `ec29971` as well as after T3; the package
  passes when it is run again.
- `TestRestartAfterTheProgramExited` (`internal/debugger/tui`) failed about
  3 runs in 30 when run alone, at `01d55e3` as well as on T2's branch.

### T1 (merged in `983b7ae`)

- `vm.WrapError(t, err, data)` is in `internal/vm/runtime_error.go`. It sets
  the field `Recoverable` to true until T6 removes the field. It has no
  guard for a nil `err`: the message is then the description of the type.
- `Message()` tests `Err` first: `Err.Message()` when `Err` is itself a
  `*RuntimeError` (a type assertion, not `errors.As`), `Err.Error()`
  otherwise, then the rule of an error that a type created. (Changed after
  the review: it now leaves out the stack of a `*RuntimeError` that `Err`
  is or wraps. See "Review after T6".)
- `lib/core/errors.go` has `IOErrorType`, `NotFoundErrorType`,
  `ParseErrorType`, `ExecErrorType`, `TimeoutErrorType`, and `IOError`,
  `ParseError`, `ContextError`. All three return unchanged a nil error,
  `io.EOF` (compared with `==`, so an error that wraps `io.EOF` is
  classified) and an error that is or wraps a `*vm.RuntimeError`.
  **Different from design 6.7:** `ContextError` leaves an error that is or
  wraps a `*vm.RuntimeError` alone too, also when it wraps
  `context.DeadlineExceeded`; the design's comment did not say.
- stubgen accepted the import of `lib/core` and the five constants:
  `error.IO`, `error.NotFound`, `error.Parse`, `error.Exec`,
  `error.Timeout`.
- For T6: the doc comments of `NewError`, `WrapError` and `ErrType` say
  "recoverable", and `lib/error/host_error_test.go` asserts the field
  `rerr.Recoverable`.

### T3 (merged in `e08363a`)

- `error.Parse` now comes from: `int.parse` and `float.parse` (the
  `*strconv.NumError`), `int.into` of a string (only `String.ToInt` fails),
  `json.decode`, `base64.decode` (string and reader overloads), `csv.decode`
  (a `*csv.ParseError`, and a record too short for a requested column),
  `time.parse`, `str.lines` (`bufio.ErrTooLong`).
- `json.decode`: `ParseJSON` reads through a `recordingReader`. When the
  input reader returned an error other than `io.EOF`, that error is the
  result (wrapped with `%w` under the same `couldn't parse JSON: ` prefix),
  whatever the decoder reported: the decoder can drop its reader's error
  and report the end of the input. Everything else is `error.Parse`, the
  empty input included (`couldn't parse JSON: EOF`).
- `int.parse` checks the base before it calls `strconv`, so `int.parse("",
  99)` now says `invalid base 99` and not `invalid syntax`. The text of the
  invalid-base error is what `strconv` gave.
- `csv.decode`: a negative column index is a mistake in the options and
  stays a plain error, with the message it had (`column -1 requested, ...`).
- For T6, these tests expect `catch e` to catch a plain error and become
  "not caught" cases: `TestIntParse/invalid_base_is_not_parse_error`,
  `TestBase64_DecodeErrors/invalid_mode_is_not_parse_error`,
  `TestCsvDecodeErrors/columns_not_integers_is_not_parse_error` and
  `.../negative_column_is_not_parse_error`, and `TestBuiltinError` in
  `lib/error` (it now uses `time.load_location("nowhere")`, because
  `int.into("x")` has a type). `TestJsonDecodeReaderPlainError` asserts on
  the error that `Run` returns, with no `catch`, and needs no change.

### T5 (merged in `0d81db3`)

- `core.CloseIter(m, iter, &err)` is in `lib/core/close.go`; it is used with
  `defer` and a named result. `core.CloseReader(r)` returns the error of
  `Close`, and `core.ListFromIter`, `core.ReadString` and `WriterBase.Call`
  report the close error when nothing else failed.
- **Not in the design:** `core.CloseReader` returns nil for `os.ErrClosed`
  (`6cc5783`), as the builtin `close` does. A second close of a file is
  not a failure of the native that closes it again, and after T6 it would
  be a fault.
- `lines` and `csv.decode` no longer close their reader in `Next` at the end
  of the input: the VM closes a native iterator right after its `Next`
  returns no values or an error, and returns the error of that close when
  `Next` returned none. `TestLinesFileToEnd` and `TestCsvDecodeFileToEnd`
  guard the single close.
- Beyond the task's list: `take`'s close when it reaches its count, and the
  `CloseReader` callers `discard` and `buf.read_from`.
- Left as they were: the close in `filter`'s `Next` after its callback
  failed (an error path), `$close_iter`, and the three
  `core.CloseReader(p.stdin)` calls of `lib/exec/exec.go`, which still drop
  the error until T4 is merged (see T4's lead notes).

### T2, before it started

- **Different from the design as it was written (6.8 "Streams", now
  corrected in `fed8f62`).** The design and T2 placed the classification in
  "the reader that `GetNativeReader` returns" and "the writer that
  `GetNativeWriter` returns". No consumer calls those methods: a consumer
  calls `Read` or `Write` on the stream value itself (`*file.File`,
  `stdinWrapper` and `stdoutWrapper` embed an `*os.File`), and only
  `lib/exec` and the DAP server's stderr forwarder call
  `GetNativeReader` / `GetNativeWriter`, to hand the raw `*os.File` to
  `exec.Cmd` so that the command inherits the descriptor. Wrapping what
  they return would classify nothing and would make `os/exec` copy the
  stream through a goroutine. The stream values classify in their own
  methods instead; T2's "Streams" bullets were rewritten to say so. The
  coordinator agreed to this before T2 started.

### T2 (merged in `b7947fe`)

- `core.IOFile` (`lib/core/io_errors.go`) embeds the `*os.File` and defines
  `Read`, `Write`, `WriteString`, `ReadFrom` and `WriteTo`, which classify
  with `core.IOError`. `file.File` and the `stdinWrapper` and `stdoutWrapper`
  of `lib/io` embed it, so `f.File` is still the raw `*os.File`, and
  everything else of the file (`Close`, `Seek`, `Stat`, `Fd`, `Name`, ...) is
  promoted as before. `core.IOWriter(w)` classifies a writer that is not a
  stream value; `wrapWriter` (`SetStdout`, `SetStderr`) uses it.
- **Different from T2's bullet:** `ReadFrom` and `WriteTo` take the kernel's
  copy when the other end embeds an `IOFile` (an unexported marker method),
  not when it is a `core.NativeReader` / `core.NativeWriter`. The DAP
  server's stderr forwarder is a `NativeWriter` whose `Write` tees the
  output, and a copy to its file would bypass it. Design 6.8 says so now
  (`9b55c96`).
- **Not in the design's table:** a `file.create_temp` pattern with a
  separator stays a plain error, like that of `filepath.mkdir_temp`
  (`0c5685a`, `core.HasPathSeparator`). The design lists it now.
- Classified with `core.IOError`: `file.create`, `open`, `create_temp`,
  `stat`, `seek`, `read_all`, `write_to` (its create and close), `remove`;
  `filepath.abs`, `eval_symlinks`, `is_dir`, `exists`, `rename`, `ls` (the
  `ReadDir` branch), `remove`, `remove_all`, `mkdir`, `mkdir_all`,
  `mkdir_temp`; `os.home_dir`, `get_workdir`, `set_workdir`; `$home`.
- Left as they were, and not in design 6.8: `close(f)` returns the error of
  closing the file as it is (a fault after T6, except "already closed",
  which it ignores); `filepath.ls("dir")` of a missing directory, without a
  trailing slash, goes through doublestar, which drops the error, and
  yields nothing.
- For T6: the tests that expect the second clause of `catch e of error.IO {
  ... } catch e { ... }` become "not caught" cases
  (`TestMkdirTempPatternWithASeparatorIsNotIO`,
  `TestCreateTempPatternWithASeparatorIsNotIO`).

### T4 (merged in `8dfd628`)

- `Process.setError` is the one place that records an error: the first one
  wins, and a later one replaces only nil and `io.EOF`. Each site classifies
  before it calls it: `startError(err)` (the pipes and `cmd.Start`:
  `error.Exec`, no data), `p.exitError(err)` (the status of `Wait`:
  `error.Exec`, with the exit status as data when the command exited and no
  data when a signal ended it; the message is the text of `Wait` and the
  tail of standard error, as before), `core.IOError` (a read of a pipe) and
  `core.ContextError` (the context). The errors of the stdin reader and of
  the stderr writer are recorded as they came. `Close` records the status
  of `Wait` only when it did not kill the command itself.
- The three loops start after `cmd.Start` succeeded. A command that fails
  to start has its pipes closed, and a loop that was already reading
  recorded `file already closed` before the failure to start (about one
  run in four, before T4).
- `Process.closeStdin` (the tech lead, after T4 and T5 were merged) closes
  the stdin reader once and records the error of the close through
  `setError`, at the three places that called `core.CloseReader(p.stdin)`.
  `TestExecStdinCloseErrorIsReported` covers it.
- `sleep` returns `core.ContextError(ctx.Err())`.
- `prompt`: `surveyValidator` (`lib/global/prompt.go`) has `Validate`, which
  turns an error with a type into the validation message and keeps any
  other error, returning nil, and `Err`, which `runPrompt` returns instead
  of the answer. `promptError` classifies survey's errors: the interrupt
  stays plain, and everything else is `error.IO`. It wraps `io.EOF` (the
  end of the terminal's input) with `vm.WrapError` itself, because
  `core.IOError` leaves `io.EOF` alone. For tests: `NewPromptValidatorForTest`
  and `PromptErrorForTest` in `lib/global/fortest.go`.
- **Different from the task:** the hazard test runs `cat >/dev/null; exec
  >&-; sleep 3`, not `cat >/dev/null; sleep 3`. With the task's command the
  old code passed too, three seconds late, because the command had exited
  before the `Process` killed it. Closing standard output wakes `Read` while
  the command still runs.
- Left as they were, and not in the design:
  - After its stdin reader fails, a `Process` notices only when the command
    next writes, closes its output, or the deadline passes: `Read` waits in
    its `select`, which does not watch the error. The error is the right
    one, but it can be late.
  - The validator wrapper asserts `ans.(string)`, which panics for a
    `select` or `multi-select` prompt that has `validate` (survey passes an
    `OptionAnswer`).
  - Survey's own usage errors (a `select` default that is not an option)
    become `error.IO` with the rest: survey does not tell them apart.

### T6 (merged in `a404e3f`)

- `RuntimeError.Recoverable()` is a method (`errType != nil`) and the field
  is gone; `ErrType()` returns nil for a fault. `newRuntimeError(err)` and
  `wrapRuntimeError(vm, &err)` have no `recoverable` parameter, and
  `newInjectedRuntimeError` returns a new fault, marked injected, for a
  plain error. `NonRecoverableError` and `MakeNonRecoverableError` are
  removed; `grep -rn NonRecoverable --include='*.go' .` finds nothing.
- `btesting.RunFault(t, prog, wantMsg)` and `RunSubFault` are new: the run
  must end with a fault (a `*RuntimeError` with no type) whose message is
  `wantMsg`, and `RunFault` returns what the program printed, the defers
  that ran included. The "not caught" cases use them, with the `try` kept
  around the call. `btesting`'s `run` returns the output of a failed run
  too.
- No classification was missing: every test that failed after the flip
  caught an error that design 6.8 does not list. The junior also provoked
  one failure per builtin of the table, and each had the type the table
  gives.
- No golden file of the debugger changed: the ones that show errors use
  only `throw "..."` and `1 / 0`.
- The 8.2 bullets and the test that covers each: an argument error
  (`TestLen/no_length`), a state error (`TestNotSetUp` of `lib/accum`,
  `TestExec/combined_output_conflicts_with_stderr`), a callback of the
  wrong shape (`TestSort/function_returns_int`), an operator error
  (`TestStatIterClosesIteratorOnFailure`, `TestSort/values_not_comparable`),
  `json.encode` of a cycle (`TestJsonEncodeCycle`), an invalid pattern or
  time zone (`TestRegex/invalid_pattern`, `TestBuiltinError`), calling nil
  or a closed iterator (`TestRunWithTimeout/nil`, `TestIterate/closed`), an
  interrupt (`TestInterrupt`). `filepath.match`, `filepath.rel` and
  `json.encode` of NaN have no test of their own.
- The tests that injected a plain error and expected the program to catch
  it now inject `vm.WrapError`; the debugger's test natives that must be
  catchable return `vm.WrapError` too.
- `prompt`: a plain error that a native returns inside the validator now
  ends the prompt, because `ErrType()` is nil for it. Before T6 it became
  the validation message.
- **Open, not in the design:** a fault that leaves a `for` loop does not
  close the loop's iterator, so the defers of a suspended generator do not
  run. The `for` rewrite closes its iterator in an implicit `try`, and a
  fault is never offered to a clause (design 4.2, 6.5). `1 / 0` always
  behaved so. Before T6 a plain native error and an interrupt were
  catchable, so the implicit clause closed the generator; now they are
  faults and it does not (`for x in gen() { sort(5) }`, and SIGINT during
  `for x in gen() {}`, no longer run `gen`'s defers). Reported to the
  coordinator, with two options: document it, or have `resume` offer a
  fault to the implicit entries only.

### Review after T6

A fresh agent reviewed `internal/vm/runtime_error.go`, the wrap sites and
`resume` in `internal/vm/vm.go`, `SignalError` and the delivery of an
injected error, `findCatch`, `DebugWillCatch`, the wrap sites of
`debug_eval.go` and `ErrorType.Call`, against design 6.2, 6.5, 6.7 and 6.9.
It ran its experiments on a copy and left the repository untouched. It found
the flip correct on every path an error is raised by, and:

- **Open, a design question (reported to the coordinator):** a fault raised
  by cleanup code while a typed error unwinds is lost, and a caller that
  catches the typed error lets the program go on. It is not a regression
  (the same at `ec29971`), and design section 9 listed the defer case as a
  limitation without saying that the lost error can be a fault. The reviewer
  suggests that a fault outrank a typed error in `resume`, at the two closes
  of `iterNext`, in `core.CloseIter` and in `$close_iter`. Not done: it
  changes design 6.10 and section 9. Section 9 now describes it.
- **Fixed (`81d197d`):** `Message()` showed the stack of a `*RuntimeError`
  that the wrapped error wraps with `%w`. It now leaves out the stack of a
  `*RuntimeError` that `Err` is or wraps (`messageOf`); design 6.2 says so.
- **Fixed, text only:** design section 7 and T7's bullet said that the
  `runtime` filter stops on an interrupt. The engine never stops at an
  injected error (`stopAtError`). The comments of `Injected`, of
  `SignalError` and of the `OnError` hook now say that only the fault that
  `SignalError` creates is marked, and that the VM takes over a
  `*RuntimeError` it is given (it writes its stack later, which is a data
  race for a host that keeps reading the value).
- **Recorded as a limitation (design section 9), not fixed:** a typed error
  injected between the instructions that enter a `try` with several clauses
  can be caught by a later clause than source order says.
- **Not done (hardening that the design does not ask for):** a builtin that
  returns a nil `*RuntimeError` inside the `error` interface crashes the VM
  (`wrapRuntimeError` dereferences it); `SignalError(nil)` injects a fault
  with the message `<no message>`; `errors.Join(plain, typed)` raises the
  typed error and drops the plain one; `tryCatch.Catches` is true for a
  fault and a catch-all, and only its two callers test `Recoverable()`.

### T7 (merged in `dff0b45`)

- `specs/vm.md`: "Try / catch / throw" has the paragraphs "The error value"
  and "Errors and faults" (D7, D8, D11, the close errors of 6.10, pointing
  at design 6.7, 6.8 and 6.10); the `for` paragraph, "Defer", "`SignalError`",
  "Debugger hooks" and "Debugger evaluation" say fault where they said
  non-recoverable; "Bugs and quirks" has the three limitations that design
  section 9 gained after the review.
- `specs/debugger.md` 9.4: the `runtime` row is every fault of the program
  and never an interrupt or the termination; "No stop for" says which
  injected errors are skipped. The bullet of section 20 on the pending audit
  of native errors is removed.
- `CLAUDE.md`: only the paragraph on runtime errors under "Conventions".
- The two stub READMEs have an "Errors" subsection, and the `time.parse`
  example of `internal/stub/README.md` returns `core.ParseError(err)`, as
  the code does.
- Not touched, because T7 does not list them: `specs/accum.md` (lines 97 and
  129 still say that a `try` catches the errors that a reducer's callbacks
  and `accum` return; the state errors of `accum` are faults now) and
  `specs/stubgen_plan.md` (it names `vm.MakeNonRecoverableError`). Both are
  the records of earlier projects. `CLAUDE.md`'s "Tests" section does not
  mention `btesting.RunFault`.
- Design section 1 says that a fault ends the program. In a coroutine
  started with `co.start` it ends that coroutine (section 9, and `specs/vm.md`
  says so).

### Left open after T7, and what became of it

The two decisions that T6 and the review after it left for the user are
taken, and are T8 (design D12, `666d257`):

1. A fault that leaves a `for` loop closes the loop's iterator: `resume`
   offers a fault to the implicit entries only.
2. A fault raised by cleanup code while an error with a type is leaving goes
   on: `vm.CleanupError`, in `resume`, `iterNext`, `core.CloseIter`,
   `$close_iter` and the natives that close on an error path.

Smaller items, none of them in the design: see "Left as they were" under T2
and T4, and "Not done" under "Review after T6". Two older limits of iterator
cleanup are in design section 9 since T8 was written: `return` in a `for`
body, and a generator that is closed while it is suspended in a `for` loop,
do not close the loop's iterator.

### T8 (merged in `be74c43`)

- `vm.IsFault(err)` and `vm.CleanupError(err, cleanupErr)` are in
  `internal/vm/runtime_error.go`. `CleanupError` is the only place that
  decides which of two errors goes on, and every site calls it.
- `resume` offers a fault to `findImplicitCatch` (`try_catch.go`) and never
  to `findCatch`. It enters the entry as it enters a clause that matched, so
  a `try` of the program above it is left without being entered. For a defer
  that fails while an error unwinds, the fault of the defer becomes the
  error of the frame as it is when `CleanupError` picks it.
- `iterNext` closes through `closeAfterError`, which wraps the error that
  goes on after the close.
- `$close_iter(iter, leaving)`: the second parameter is `Any?`. The `for`
  rewrite passes nil at the end of the loop and `$e` in its handler. stubgen
  no longer rejects a wrong second argument, so `close_iter0` returns an
  error that wraps `stub.ErrInvalidArg` for a value that is neither nil nor
  an error.
- The sites that now use `CleanupError`: `core.CloseIter` (so every native
  that defers it), `core.ReadString`, `file.read_all`, `file.write_to`,
  `json.decode`, `buf.read_from`, the `Next` of `map`, `take`, `flatten`,
  `probe_iter` and `filter`, the `Close` of `flatten`, and
  `Process.closeStdin`. `Process.setError` is unchanged.
- Still dropped on purpose: the closes in the `Next` of `map`, `take`,
  `flatten` and `probe_iter` when the source has ended (nothing is leaving,
  and the VM closed the source already).
- Only `tests/testdata/disasm.golden` changed among the goldens: four hunks,
  each the second argument of `$close_iter` (`NewBool` became `Nil` or
  `LoadLocal`). No address moved, and no debugger golden changed.
- **Different from the task's test list:** the case of a `Process` that
  exits with a non-zero status passes on the old code about nine runs in
  ten, because `Read` usually closes the stdin reader before `Close` records
  the status. The junior added a case with a deadline, where the
  `error.Timeout` is always recorded first; that one fails on the old code
  every time.
- `CLAUDE.md`: besides the clause on `for` loops, the conventions paragraph
  gained one sentence that tells the author of a native to combine the two
  errors with `vm.CleanupError` (`core.CloseIter` for an iterator).
- **Open, not in the design:** the error of closing a file is a plain error
  (design 6.8 does not list `close`), so it is a fault, and under D12 it now
  outranks an `error.IO` from the read that failed before it, in
  `file.read_all`, `file.write_to` and `core.ReadString`. It needs `close(2)`
  itself to fail with something other than "already closed". Classifying
  the close in `core.IOFile` (`Close` returning `core.IOError`) would make
  it an `error.IO`, as the rule of 6.8 suggests; it is the user's call.
  (Resolved after T8, below.)
- A limit that is older than this project, found while checking T8 and now
  in design section 9: a defer that fails leaves the defers of its frame
  that were declared before it uncalled (`runDefers` stops at the first
  error).

### Review after T8

A fresh agent reviewed the change of T8 (`git diff 11764fb..be74c43`) against
design D12 and sections 4.2, 6.5, 6.10, 7 and 9, read-only, with its
experiments on a copy. It found that no clause of a program can see a fault
on any path it tried, that the debug table `findImplicitCatch` reads is
always there, that `OnError` fires once per raise, and that a fault through
10,000 frames with a loop over a generator each does not crash. It confirmed
two defects by running them, and both are fixed (merged in `222c8d0`):

- **A fault entered a stale implicit entry, and the stale handler replaced
  it** (a regression of T8). A `break` or a `continue` inside a `try` in the
  body of a `for` left that try's entries on top; the `OpEndTry` of the loop
  removed them and left its own entry behind. A later fault in the frame
  entered it, and `$close_iter` on a `$iter` that was nil by then raised
  `invalid argument`, which replaced the fault, an interrupt included. Fixed
  in `OpEndTry`: it drops the entries on top whose handler address is below
  its own address, which are the ones of the statements inside it, and then
  truncates to the base of its own. An implicit entry is never left stale
  now. The same root turned an error with a type into that fault before T8
  as well; a `try` around both loops catches it now. Design 6.4, 6.5 and 9
  say so (`097e3b9`).
- **`Process.Close` dropped the error of closing its stdin reader** (older
  than T8). When a `Process` was closed early, by the loop that read it
  throwing or breaking, or by `close(p)`, a fault from a defer of the stdin
  generator was lost and the program went on. `closeStdin` returns the error
  of the close and `Close` returns it; it is still recorded for `Read`.
- Tests: `tests/stale_try_entries_test.go` and
  `TestExecEarlyCloseReturnsTheErrorOfClosingStdin`,
  `TestExecEarlyCloseInterruptDuringTheCloseOfStdin` in `lib/exec`. Each
  fails without its fix, except the two guards that say so in their
  comments.
- The cost of the extra work in `OpEndTry` is one comparison when nothing is
  stale; it runs once for each `try` statement and each `for` loop, not for
  each iteration.

Recorded as limitations in design section 9, and not fixed:

- An error with a type that a host injects replaces the error that a frame
  is returning, and the one that the handler of a `for` loop is about to
  rethrow, a fault included. `cmd/bag3l` and the debugger inject plain
  errors, so no host in the repository can see it.
- An interrupt that arrives in the few instructions between the entry of
  the handler of a `for` loop and its call of `$close_iter` leaves that
  loop's iterator open.
- `Process.setError` keeps the first error also against a fault that the
  stdin reader's `Read` raises later.

Not fixed, and older than this project: the entries that a `break` or a
`continue` leaves stay until the `OpEndTry` of the enclosing statement or
the end of the frame, so a loop that does `continue` inside a `try` on every
iteration grows `tryCatches` by one statement's entries each time until the
loop ends. Popping them where the `break` or `continue` is compiled would
remove the quirk at its root.

### After T8: the close of a file

The user decided the open item of T8: `core.IOFile` defines `Close`, which
returns `core.IOError` of the file's close. So `close(f)` of a file, of the
standard streams, and the closes in `file.read_all`, `file.write_to` (via
`CloseReader`) and `core.ReadString` raise `error.IO` when `close(2)` fails.
The error still wraps `os.ErrClosed` for a second close, so the builtin
`close` and `core.CloseReader` keep ignoring it. Design 6.8 ("Streams") says
so, and its section 9 no longer lists the item.
