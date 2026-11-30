# Plan: convert every builtin in `lib/` to stubgen

This is both the design and the tasks file for a `go-tech-lead` agent. It is
split into four phases. **Run one phase per session**, each with a fresh tech
lead: read sections 1 to 4, then only the phase you are running and the
handoff notes of the phases before it.

## 1. Goal and end state

Today 52 builtins are still hand-written native functions
(`func(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error)`) registered
through four tables in `lib/lib.go`: `GlobalPackage` (41), `BufPackage` (8),
`CoPackage` (2) and `MathPackage` (1). They parse their own arguments with the
helpers of `lib/util.go`.

When the plan is done:

- Every builtin is declared in a `.stubgen` file and implemented as `nameN`
  functions. No hand-written export table is left.
- `lib/lib.go` holds only `BuiltinRegistry` and `RegisterAll`.
- `lib/util.go` and the other Go files directly under `lib/` are gone. Their
  code lives in `lib/global`, `lib/intrinsic`, `lib/buf`, `lib/co`, `lib/math`
  and `lib/core`, and their tests moved with them.
- The set of exported names of every bag3l package is exactly what it is
  today (task P1-T1 adds a test that enforces this).
- Valid programs behave as before. What may change is listed in section 3.
- Every builtin converted by this plan has adequate tests (D5), including the
  ones that had none or too few before.

Stubgen references: `internal/stub/stubgen/README.md` (syntax, how to write
`nameN` functions) and `internal/stub/analysis/analysis.go` (the generator).
`lib/global` is the model of a converted package.

## 2. Decisions already made (do not reopen)

| # | Decision |
|---|----------|
| D1 | Functions too polymorphic for stubgen overloads are declared loosely (`func avg(args ...Any) Any`), keep their hand-written dispatch inside the implementation, and get a `// REVISIT:` comment. Stubgen is **not** extended for them. |
| D2 | The compiler-internal builtins (`$close_iter`, `$concat`, `$format`, `$home`) go to a new stubgen package `lib/intrinsic` under plain names. `RegisterAll` adds the `$` prefix when it merges them into `$global`. `$exec` stays an alias of `exec.Exec`, which stubgen already generates. |
| D3 | The argument errors of `internal/stub` become non-recoverable (not catchable by `try`), for every stubgen package. |
| D4 | A converted builtin keeps accepting `nil` wherever the legacy code did: use `Iter?`, `Reader?`, `Any?`. Functions converted before this plan are left as they are. |
| D5 | Every builtin this plan converts ends with adequate tests, whether it had tests before or not (requested by the user after Phase 1 started). Adequate means a case for: each call form (section 4.1, step 1); `nil` wherever it is accepted; the empty input (empty list, iterator, reader or string) where there is one; each error the implementation itself returns; each "Fix:" item; and each argument form the conversion newly rejects. A legacy test that misses some of these is extended. It does not mean exhaustive case matrices, fuzzing or timing. Where a task limits the tests for a stated reason (`prompt` needs a terminal, `shuffle` is random), the limit stands. Builtins converted before this plan are not audited. |

Two stubgen extensions are known to be needed and are built in Phase 1:

- `type` is a stubgen keyword, so `func type(...)` does not parse (P1-T4).
- `first` and `next` return a variable number of values and need `nret`
  (P1-T5).

## 3. Behavior changes that are accepted

Anything else that changes for a valid program is a bug in the conversion.

- Wrong argument count or type: the error becomes stubgen's
  (`stub.ErrInsufficientArgs`, `stub.ErrTooManyArgs`, `stub.InvalidArg`). The
  text changes. It stays uncatchable (D3).
- Extra arguments that legacy code silently ignored are now rejected (e.g. the
  third argument of `skip_until`, any argument of `narg`).
- Latent bugs named in a task ("Fix:") are fixed, each mentioned in its commit
  message.

Errors that an implementation itself returns (`errAvgUsage`, "step argument
cannot be zero", ...) keep their text and their recoverability.

## 4. Conversion guide (juniors read this section in full)

### 4.1 Recipe, per function

1. Read the legacy implementation. List every call form it accepts: argument
   counts, types, where `nil` is accepted, how many values it returns.
2. Make the function's tests adequate (D5) **before** converting: look for
   its existing tests (under `lib/` and in `tests/`), and add what is missing.
   Tests go in the target package as `<fn>_test.go`, in package `<pkg>_test`,
   and run bag3l snippets through `internal/btesting` (`RunSubO`, `RunSubErr`;
   see `lib/global/*_test.go`). They run against whatever implementation is
   registered, so they must pass against the legacy one first; only the cases
   for a "Fix:" item or a newly rejected argument form are added with the
   conversion itself. If a legacy test exists under `lib/`, move it (`git mv`)
   and extend it instead of writing a new one. One case per item of D5, plus
   the cases the task lists; no more. If a test shows a legacy bug that no
   "Fix:" names, do not fix it: keep the behavior, and report it.
3. Add the declaration(s) to the package's `.stubgen` file, keeping `func`
   declarations in alphabetical order.
4. Move the implementation to `lib/<pkg>/<fn>.go` (`git mv` when the file
   holds only that function) and rewrite it as `<fn>0`, `<fn>1`, ... Delete
   the argument parsing that the generated wrapper now does.
5. Regenerate from the package directory: `go generate ./lib/<pkg>/`. It runs
   the generator of your own checkout. Never run the `stubgen` binary on
   `PATH`, and never edit a `*.stubgen.go` file by hand.
6. Remove the function's line from the legacy table in `lib/lib.go`.
7. `gofmt -w` the files you touched, then `go build ./... && go vet ./lib/...
   && go test ./lib/... ./tests/...`.
8. Commit: **one commit per converted function** (declaration, generated file,
   implementation, test, `lib/lib.go` line), using the `git-commit` skill.

At the end of the task run `make test` once (both passes) and report the
result. Test output is noisy by design; judge by `FAIL` / `ok` lines. Also
report, per function, whether it had no test, an inadequate one or an
adequate one before, and what you added.

### 4.2 Choosing the signature

Section 5 gives the target signature of every function. Check it against the
legacy code; if they disagree, the legacy behavior wins, and you say so in
your report.

- `Any` **rejects** `nil` (the generated case is `case vm.Value:`). Use `Any?`
  wherever legacy code accepted `nil`.
- Legacy `getIterArg` / `vm.MakeIterator` accept `nil` as an empty iterator,
  and `getReaderArg` / `vm.MakeReader` accept `nil` as an empty reader.
  Declare those parameters `Iter?` / `Reader?`. The implementation then
  receives a **nil** `vm.Iterator` / `vm.Reader` for `nil`, so its first line
  is `iter = stub.IterOrEmpty(m, iter)` (or `stub.ReaderOrEmpty`), added by
  P1-T3.
- `Iter` also accepts an `Iterable` (a list) and makes a new iterator from it.
  A function that needs an existing iterator (`next`, `close_iter`) declares
  `type Iterator "github.com/dcaiafa/bag3l/internal/vm".Iterator` and uses
  `Iterator`.
- `Float` does not accept an Int. Where legacy code took both, write two
  overloads.
- A type from another package:
  `type Duration "github.com/dcaiafa/bag3l/lib/time".Duration`.
- A result that can be `nil` is declared `Any`.
- Two overloads on `Iter` and `Reader` at the same position are fine: the
  generated switch tests `Iter` first, as the legacy `vm.IsIterable` check
  did. At most one overload may accept `nil` at a position.
- A variadic parameter cannot share its position with another overload. That,
  and Int|Float variadics, is what makes a function "too polymorphic" (D1).
- Overloads must differ in their parameters. Two overloads with the same
  parameters (or that both accept a call once defaults are applied) are
  accepted silently and only the first one declared is ever called.
- Declare a shorter overload before a longer one that shares its prefix
  (`range(end)`, then `range(start, end)`, then `range(start, end, step)`).
  The other order panics the generator ("remaining parameters must have
  defaults").
- When the generator fails after the file parsed (an error of the check pass,
  or a panic while emitting) it leaves an empty `<pkg>.stubgen.go`, which
  breaks the build of the package: restore it with
  `git checkout -- <pkg>.stubgen.go`, fix the declaration, and regenerate. A
  syntax error leaves the file as it was.
- Do not name a function `p0`, `p1`, ...: it collides with the import aliases
  of the generated file.

### 4.3 Loose signatures (D1)

When typed overloads cannot reproduce every legacy call form, declare
`func name(args ...Any) Any` (or the closest typed prefix, e.g.
`sort(v Any?, args ...Any) List`) and keep the dispatch in `name0`. Put this
above `name0`:

```go
// REVISIT: stubgen cannot express <what>; arguments are dispatched by hand.
```

Inside such a function, replace the legacy helpers of `lib/util.go` with
`stub.ErrInsufficientArgs`, `stub.ErrTooManyArgs` and
`stub.InvalidArg(args, idx)`. `lib/global/probe.go` is the precedent. Only the
functions section 5 marks "loose" may be loose.

### 4.4 Shared code

- Do not import `lib` (the root package) from a subpackage: it is an import
  cycle. Code shared by several builtins lives in `lib/core` (P1-T6 moves
  `PathExpr`, `ListFromIter`, `EvalCmpOp`, `ReadString` there).
- A helper used by one builtin moves with it and becomes unexported if
  nothing else uses it.
- A legacy test that compares against an unexported sentinel error (e.g.
  `errAvgUsage`) cannot do so from package `<pkg>_test`: export the sentinel
  (`ErrAvgUsage`).
- Follow the `go-language` skill: no `if x := f(); ...` form (rewrite it when
  you move code), snake_case file names.

### 4.5 When stubgen cannot express a function: stop, do not improvise

If a function cannot be converted with stubgen as it is and section 5 does not
mark it loose:

- Do **not** modify anything under `internal/stub/`. Do not make it loose on
  your own.
- Leave that function untouched (legacy implementation, still in its table).
- Finish and commit the other functions of your task.
- End your report with a line `STUBGEN-BLOCKED: <function>: <what is missing>`
  and the syntax you would propose.

### 4.6 Out of scope for every task

Refactoring implementations beyond removing argument parsing, changing
packages converted before this plan, renaming bag3l-visible functions, and
`go generate ./...` at the repository root (regenerate only the package you
changed). Correction found by P4-T2: `go generate` does not run the `lox`
parser generators, as this bullet first said; they are run by hand with
`lox .`.

## 5. Target signatures

"loose" means D1 applies. "Fix:" names a latent bug to fix.

### `lib/intrinsic` (registered in `$global` with a `$` prefix)

| bag3l name | Declaration | Notes |
|---|---|---|
| `$close_iter` | `close_iter(iter Iterator, throw_on_error Bool)` | Must not accept an Iterable. |
| `$concat` | `concat(args ...Any) Str` | |
| `$format` | `format(v Any?, f Str) Str` | |
| `$home` | `home() Str` | |

### `lib/global`

| Function | Declaration | Notes |
|---|---|---|
| `avg` | `avg(args ...Any) Any` | loose (accumulator, numbers, iterator forms) |
| `count` | `count(args ...Any) Any` | loose |
| `first` | `first(iter Iter?) ...Any` | Variadic return (P1-T5). Empty iterator: `nret` nils. |
| `flatten` | `flatten(iter Iter?) Iter` | |
| `group` | `` group(accum List?, v Any? = `nil`) List `` | If a nilable parameter with a default does not generate, use two overloads. |
| `has` | `has(c Any?, v Any?) Bool` | |
| `hist` | `hist(args ...Any) Any` | loose (`hist(nil)` is the iterator form, `hist(nil, v)` the accumulator form) |
| `in` | `in(v Any?, rest ...Any) Bool` | Keep the legacy minimum of 2 arguments, checked in `in0`. |
| `iterate` | `iterate(iter Iter?) Iter` | |
| `len` | `len(v Any?) Int` | |
| `map` | `map(iter Iter?, fn Callable) Iter` | |
| `map_reduce` | `map_reduce(iter Iter?, map_expr Any, specs List) Map` | |
| `max`, `min`, `sum` | `max(args ...Any) Any` | loose |
| `mod` | `mod(a Any?, b Any?) Any` | |
| `narg` | `narg() Int` | Risk: `GetCallerNArg` must still read the caller's frame. `tests/std_test.go` covers it. |
| `next` | `next(iter Iterator) ...Any` | Variadic return. A list must be rejected, not turned into a new iterator. `nret == 0` is handled as today. |
| `prompt` | `prompt(message Str) Any`, `prompt(opts Map) Any` | Keep `core.Value2Structer` for the options. Fix: "select" with no selection returns one `nil`, not two. |
| `range` | `range(end Int) Iter`, `range(start Int, end Int) Iter`, `range(start Int, end Int, step Int) Iter` | Three overloads, not a default: an explicit step of 0 is an error. |
| `read` | `` read(r Reader?, n Int = `-1`) Str `` | Uses `core.ReadString`. |
| `reduce` | `reduce(iter Iter?, fn Callable) Any` | |
| `regex` | `regex(s Str) Regex` | |
| `sha1` | `sha1(r Reader?) Str` | |
| `shuffle` | `shuffle(v Any?) List` | |
| `skip` | `skip(iter Iter?, n Int) Iter`, `skip(r Reader, n Int) Reader` | `nil` takes the iterator form, as today. |
| `skip_until`, `skip_while` | `skip_until(iter Iter?, fn Callable) Iter` | |
| `sleep` | `sleep(d Duration)`, `sleep(secs Int)` | `Duration` is `lib/time`'s. |
| `sort` | `sort(v Any?, args ...Any) List` | loose (callable or path-expression strings) |
| `stream` | `stream(iter Iter?) Reader` | |
| `take` | `take(iter Iter?, n Int) Iter`, `take(r Reader, n Int) Reader` | |
| `take_until` | `take_until(iter Iter?, fn Callable) Iter` | |
| `take_while` | `` take_while(iter Iter?, fn Callable, inclusive Bool = `false`) Iter `` | |
| `type` | `type(v Any?) Str` | Needs P1-T4. |
| `unique` | `` unique(iter Iter?, key Any? = `nil`) List `` | Same fallback as `group`. |

### `lib/buf` (`type Buffer *Buffer`)

| Function | Declaration | Notes |
|---|---|---|
| `new` | `` new(init Str = `""`) Buffer `` | |
| `read` | `` read(r Reader?, n Int = `-1`) Str `` | Same as global `read`; uses `core.ReadString`. |
| `read_byte` | `read_byte(b Buffer) Any` | `nil` at EOF. Fix: a non-EOF error is returned, not swallowed. |
| `read_rune` | `read_rune(b Buffer) (Any, Any)` | Fix: returns two `nil`s at EOF (today one), and non-EOF errors. |
| `read_from` | `read_from(b Buffer, r Reader?)` | Fix: legacy demands exactly 1 argument and then reads the second, so it always fails. |
| `len`, `cap` | `len(b Buffer) Int` | |
| `unread_byte` | `unread_byte(b Buffer)` | |

### `lib/co` and `lib/math`

| Function | Declaration | Notes |
|---|---|---|
| `co.start` | `start(fn Any?)` | Use `Callable` only if `StartCoroutine` rejects everything else anyway. |
| `co.run_with_timeout` | `run_with_timeout(fn Any?, timeout Duration)` | Same remark. |
| `math.trunc` | `trunc(v Float) Float`, `trunc(v Int) Float` | Go package `math`; import the standard one as `gomath`. |

## 6. How the tech lead runs a phase

### 6.1 Before the first task

`git status` clean, `make test` green, and `go generate ./lib/...` leaves no
diff. If not, stop and report.

### 6.2 Waves and parallelism

Each phase lists its waves. Tasks of one wave are independent and run in
parallel (at most 4 juniors). Finish, merge and get green a whole wave before
starting the next.

Give each junior: its worktree path, this file's path, its task ID, an
instruction to read sections 2 to 5 and its task definition, and the risks
the task names. Do not paste from this file.

At review, check each converted function's tests against D5, not only that
the tests pass.

### 6.3 Merging (expect conflicts in three files)

Tasks of the same wave all edit `lib/lib.go`, and those in `lib/global` also
edit `global.stubgen` and `global.stubgen.go`. For each merge:

1. `lib/lib.go`: keep both sides (every removed line stays removed, every
   added registration stays).
2. `*.stubgen`: keep the declarations of both sides, in alphabetical order.
3. `*.stubgen.go`: never merge by hand. Take either side, run
   `go generate ./lib/<pkg>/`, and add the result.
4. Even without a conflict, run `go generate ./lib/...` after every merge and
   commit any diff: a clean textual merge of a generated file can be stale.
5. `go build ./... && go vet ./... && make test`.

The export-surface test of P1-T1 must pass unchanged after every merge of
Phases 2 to 4. If its golden file needs an update, a builtin was dropped or
renamed: fix the merge, do not update the golden.

A golden file elsewhere (debugger transcripts, disassembly) may change only
because an argument error's text changed. Read the diff before running the
test with `-update`.

### 6.4 When a junior reports `STUBGEN-BLOCKED`

1. Do not start new juniors. Let the ones running finish.
2. Review and merge everything that finished, including the blocked junior's
   other functions, until the integration branch is green and no worktree is
   outstanding. A stubgen change alters generated code in every package, so no
   worktree may be based on the old generator.
3. Decide. If section 4.3 fits, add the function to section 5 as loose and
   record why. Otherwise specify a stubgen change, as small as the function
   needs, and have one junior implement it, alone: grammar in
   `internal/stub/parser2/parser.lox` (regenerate with `lox .` in that
   directory), actions in `parser.go`, AST in `internal/stub/ast`, emission in
   `internal/stub/analysis`, a case in `internal/stub/stubtest` (P1-T4), and
   both READMEs under `internal/stub`.
4. After merging it: `go generate ./lib/... ./internal/stub/...` must leave
   existing generated files unchanged, unless the change intends otherwise,
   and `make test` must be green.
5. Record the change in section 9, then spawn a follow-up task for the blocked
   function(s) and resume the remaining waves.

If the stubgen change would be a redesign (new dispatch model, new type
system feature beyond one function's need), stop and ask the user.

### 6.5 End of a phase

Tick the tasks in this file, fill the phase's handoff notes (names later
phases need, deviations from section 5, anything blocked), commit, and stop
with the final report. Never push.

## 7. Phases and tasks

### Phase 1: foundations

Nothing is converted here. P1-T3, P1-T4 and P1-T5 are what every later task
builds on: after merging them, have a fresh agent review the changes under
`internal/stub` before Phase 2 (see "Independent review of foundations" in
your instructions).

Wave A (parallel): P1-T1, P1-T2, P1-T3, P1-T4. Wave B (parallel): P1-T5, P1-T6.

- [x] **P1-T1 Export-surface test.** Add `lib/exports_test.go` (package
  `lib_test`): call `lib.RegisterAll` with a recording registry and compare
  the sorted lines `<package> <name> <func|value>` with the golden file
  `lib/testdata/exports.golden`, rewritten with `-update` like the other
  goldens of the repository. Commit the golden generated from today's code.

- [x] **P1-T2 Test harness.** Add `is_iter_closed(iter)` to the `harness`
  package that `internal/btesting` registers (copy it from
  `lib/util_test.go`), with one test in `internal/btesting`. The legacy tests
  that will move to `lib/global` use it.

- [x] **P1-T3 Non-recoverable stub errors and nil helpers.** In
  `internal/stub/stub.go`:
  - Wrap the sentinels `ErrInsufficientArgs`, `ErrTooManyArgs` and
    `ErrInvalidArg` with `vm.MakeNonRecoverableError`. `InvalidArg` and
    `InvalidArgErr` wrap `ErrInvalidArg` with `%w`, so they follow.
    `errors.Is` against the sentinels keeps working.
  - Add `IterOrEmpty(m *vm.VM, it vm.Iterator) vm.Iterator` and
    `ReaderOrEmpty(m *vm.VM, r vm.Reader) vm.Reader`: return the argument, or
    what `vm.MakeIterator(m, nil)` / `vm.MakeReader(m, nil)` return when it is
    nil.
  - Tests: in `tests/try_catch_test.go`, a `try` around `str.to_upper(1)` and
    one around `str.to_upper()` do not catch (`btesting.RunErr` with the
    sentinel). Unit tests for the two helpers.
  - Update the "TODO (audit pending)" note under "Try / catch / throw" in
    `docs/vm.md`: argument errors of generated stubs are now non-recoverable;
    the rest of the audit is still pending.
  - Risk: an existing test that catches an argument error. Report it; do not
    weaken D3.

- [x] **P1-T4 Keywords as function names, and a generator test package.**
  - In `internal/stub/parser2/parser.lox`, let the name of a `func_decl` be an
    `ID` or any keyword token (`const`, `func`, `import`, `nil`, `package`,
    `struct`, `type`). Regenerate with `lox .` in that directory and adapt
    `parser.go`. The generated Go names (`_type`, `type0`) are valid as they
    are.
  - Add package `internal/stub/stubtest`: a real stubgen package
    (`stubtest.stubgen`, its `//go:generate` directive, the committed
    `stubtest.stubgen.go`, trivial implementations) and a test that calls the
    wrappers through `Exports` with hand-built `[]vm.Value` arguments. First
    cases: `func type(v Any?) Str` called with a value and with `nil`; too few
    and too many arguments return the stub sentinels.
  - Delete the stale `internal/stub/stubgen/test/test.stubgen`.
  - Document the rule in both READMEs under `internal/stub`.
  - Check: `go generate ./lib/...` leaves no diff.

- [x] **P1-T5 Variadic return.** Depends on P1-T4.
  - Syntax: `func next(iter Iterator) ...Any`. Only `...Any` is allowed, and
    it cannot be combined with other return types. Overloads of one function
    may differ in return shape.
  - The implementation gets `nret` right after the VM and returns the slice
    that the wrapper passes through unchanged:
    `func next0(m *vm.VM, nret int, iter vm.Iterator) ([]vm.Value, error)`.
    It must return at least `nret` values (the VM rejects fewer).
  - Touches `parser.lox` / `parser.go` (`func_rets`), `ast.FuncDecl`,
    `analysis.Signature` and `emitFunc`.
  - Add cases to `internal/stub/stubtest`: a function that returns `nret`
    values, one overloaded with a fixed-return signature.
  - Document it in both READMEs. Check: `go generate ./lib/...` leaves no
    diff.

- [x] **P1-T6 Shared helpers to `lib/core`, and tidy `global.stubgen`.** No
  bag3l-visible change.
  - Move `lib/path_expr.go` to `lib/core/path_expr.go` (`PathExpr`,
    `ParsePathExpr`).
  - Move to `lib/core`, exported: `ListFromIter` (`lib/util.go`) and
    `evalCmpOp` (`lib/sort.go`) as `EvalCmpOp`.
  - Extract the body of `read` (`lib/read.go`), after argument parsing, into
    `core.ReadString(r vm.Reader, count int64) (string, error)` (`count < 0`
    reads to EOF and closes the reader, as today).
  - Update the legacy callers under `lib/` to use `core.`.
  - Sort the `func` declarations of `lib/global/global.stubgen`
    alphabetically, keeping `struct PrintTableOptions` next to `print_table`.
    The generated file must not change.

- [x] **P1-T7 Follow-up of the independent review of `internal/stub`.**
  Added by the tech lead after the review of P1-T3 to P1-T5, which found no
  bug in the generator but these gaps:
  - No test runs the generator: `stubtest` only calls the committed
    `stubtest.stubgen.go`. Add a test that runs parse, Check and Emit in
    process on `stubtest.stubgen` and compares the result with the committed
    file, so a generator regression or a stale generated file fails.
  - `stubtest` has no variadic-return function that returns a number of
    values different from `nret`, so "returned unchanged" is not tested. Add
    one (it always returns three values).
  - READMEs: `func`, `nil` and `import` are accepted as function names but a
    bag3l program cannot call them (`pkg.func()` does not parse); overloads
    must differ in their parameters, not only in return shape, and a shorter
    overload must be declared before a longer one that shares its prefix; the
    three argument errors are non-recoverable; `stub.IterOrEmpty` /
    `stub.ReaderOrEmpty` for `Iter?` / `Reader?` parameters.

Handoff notes (Phase 1):

- **State at the end of Phase 1.** All seven tasks are merged on branch
  `stubgen`; `make test` is green on both passes, and
  `go generate ./lib/... ./internal/stub/...` and `lox .` in
  `internal/stub/parser2` leave no diff. Nothing is converted yet: the four
  legacy tables are as they were, and `lib/testdata/exports.golden` is the
  one generated by P1-T1.
- **Independent review.** A fresh agent reviewed everything that changed
  under `internal/stub` (P1-T3, P1-T4, P1-T5) and found no generator bug; it
  generated and compiled all the declarations of section 5. P1-T7 closed the
  gaps it found. The traps it found that predate this plan are in section
  4.2 (last four bullets) and in both READMEs; the generator was not changed
  for them. P1-T1, P1-T2 and P1-T6 were reviewed by the tech lead only.
- **P1-T7.** `TestStubtestGeneratedFileIsUpToDate`
  (`internal/stub/stubgen/main_test.go`) runs the generator on
  `stubtest.stubgen` and compares with the committed `stubtest.stubgen.go`:
  after any change to the generator or to `stubtest.stubgen`, run
  `go generate ./internal/stub/stubtest/`. `stubtest` now declares `repeat`,
  `shape` (two overloads), `three`, `type` and `upper`.

- **P1-T1.** `TestExportsGolden` in `lib/exports_test.go` compares with
  `lib/testdata/exports.golden` (183 lines: 176 funcs, 7 values, 22
  packages; `$global` 55, `buf` 8, `co` 2, `math` 1). On failure it prints
  `- ` lines (in the golden only: dropped or renamed) and `+ ` lines (exported
  only). Rewrite with `go test ./lib -run TestExportsGolden -update`, which
  Phases 2 to 4 must never need.
- **P1-T2.** `harness.is_iter_closed(it)` is available to every `btesting`
  snippet, no import needed. Its argument must be an iterator value: a list
  or a missing argument panics the test binary. `btesting.RunO` / `RunSubO`
  trim only the whole output, while the legacy `RunO` of `lib` also trims
  every line: a moved test whose expected output is indented needs
  `lib/global`'s `runSubO` helper or a dedent.
- **P1-T3.** `stub.ErrInsufficientArgs`, `stub.ErrTooManyArgs` and
  `stub.ErrInvalidArg` are `vm.MakeNonRecoverableError(errors.New(...))` with
  their old texts; `errors.Is` against them works, also for what
  `stub.InvalidArg` / `stub.InvalidArgErr` build. No existing test caught an
  argument error. `stub.IterOrEmpty(m, it)` and `stub.ReaderOrEmpty(m, r)`
  exist. The legacy `lib/close_iter.go` and `lib/next.go` already return
  `stub.InvalidArg`, so they are uncatchable today. The `tests` package does
  not use `btesting`: it has its own `RunSubO` / `RunSubErr`
  (`tests/util_test.go`), with the same semantics.
- **Flaky tests, not caused by this plan.**
  `TestConsoleWritesEachStopOnceInARealProgram` (`internal/debugger/tui`)
  fails about once in 400 runs on the base commit 86acab4 ("expected: 5,
  actual: 4"). `TestDebugEvalStress` (`tests`) failed once for two juniors
  while the machine was loaded. Re-run before blaming a merge.
- **P1-T4.** Grammar rule `func_name` (`ID` or any of the seven keywords) in
  `parser2/parser.lox`; only function names may be keywords. For
  `func type(v Any?) Str` the wrapper is `_type` and the implementation is
  `type0`. `internal/stub/stubtest` is the generator's test package: declare
  a function in `stubtest.stubgen`, implement it trivially in `stubtest.go`,
  regenerate with `go generate ./internal/stub/stubtest/`, and call it in
  `stubtest_test.go` through the helper
  `call(t, name, nret, args []vm.Value)`. `parser.gen.go` is never merged by
  hand: take either side and run `lox .` in `internal/stub/parser2`.

- **P1-T5.** `func name(...) ...Any` is the third production of `func_rets`.
  `(Int, ...Any)` is a syntax error; `...Str` and `...Any?` are rejected by
  the Check pass ("a variadic return must be ...Any"). The implementation is
  `func name0(m *vm.VM, nret int, <params>) ([]vm.Value, error)`: the
  wrapper passes its own `nret` and returns the slice unchanged (no padding,
  truncation or length check). The VM rejects fewer than `nret` values and
  drops the extra ones. `nret` is 0 when the call's result is discarded
  (`next(it)` as a statement), so `next0` keeps the legacy
  `if nret == 0 { nret = 1 }` and `first0` returns `make([]vm.Value, nret)`
  for an empty iterator. Overloads of one function may mix a fixed and a
  variadic return (`shape` in `stubtest`). Not yet tested: that
  `next(iter Iterator)` with the declared `Iterator` type rejects a list
  (P3-T1 tests it).
- **P1-T6.** In `lib/core`:
  `ParsePathExpr(v vm.Value) (*PathExpr, string, error)` and
  `(*PathExpr).Eval(m, v) (vm.Value, error)` (`path_expr.go`);
  `ListFromIter(m *vm.VM, v vm.Value) (*vm.List, error)`, which returns a
  list argument itself, not a copy; `EvalCmpOp(op vm.Op, a, b vm.Value)
  (bool, error)`; `ReadString(r vm.Reader, count int64) (string, error)`.
  `ReadString` closes the reader only when `count < 0`. With `count > 0` and
  a reader already at EOF it returns `io.EOF` as an error (legacy behavior,
  kept: `read(buf.new(""), 3)` fails). One change: legacy `read` took only
  `-1` as "to EOF" and crashed with a Go panic on any other negative count;
  every negative count now reads to EOF. The generator sorts functions,
  structs and `Exports` by name, so the order of declarations in a
  `.stubgen` file never changes the generated file.
- **Legacy bugs found, not fixed (no "Fix:" names them).** For P3-T3:
  `sort(list, fn)` panics with a Go "interface conversion" when `fn` does
  not return a Bool (`res[0].(vm.Bool)` in `sorter.Less`), e.g.
  `sort([{a: 2}, {a: 1}], .a)`. Existing tests barely cover `sort`,
  `shuffle`, `unique`, `max` and `min`; D5 applies to them in Phase 3.

### Phase 2: new packages and the simple global functions

Wave A (parallel): P2-T1, P2-T2, P2-T3, P2-T4. Wave B (parallel): P2-T5, P2-T6.

- [x] **P2-T1 `lib/intrinsic`.** New stubgen package with `close_iter`,
  `concat`, `format`, `home` (section 5). In `lib/lib.go`, `RegisterAll`
  builds `$global` from `global.Exports`, the legacy `GlobalPackage` while it
  still has entries, each `intrinsic.Exports` entry with `"$"` prepended to
  its name, and `{N: "$exec", F: exec.Exec}`; then sorts by name as today.
  Delete `lib/close_iter.go`, `lib/concat.go`, `lib/format.go` and
  `internalHomeDir`. Tests: these are reached only through language
  constructs (`for`, format expressions and f-strings in `tests/`; exec
  literals and `~` in `lib/exec_test.go`). Check that those tests are adequate
  (D5) and add the missing cases to the same files; also add a `close_iter`
  argument check through `Exports`.
  Risk: `$close_iter` must keep rejecting a non-iterator, and must keep
  swallowing the close error when `throw_on_error` is false.

- [x] **P2-T2 `lib/buf`.** New stubgen package from `lib/buf.go` (section 5,
  including the three "Fix:" items). `Buffer` and `newBuffer` move with it.
  Register it in `RegisterAll` in place of `BufPackage`. Move
  `lib/buf_test.go` to `lib/buf/buf_test.go` and add one case per function.

- [x] **P2-T3 `lib/co` and `lib/math`.** Two new stubgen packages from
  `lib/co_start.go`, `lib/co_run_with_timeout.go` and `lib/math.go`,
  registered in place of `CoPackage` and `MathPackage`. Tests: `math.trunc`
  with a Float and an Int; `co.start` running a function; `co.run_with_timeout`
  completing in time. Follow the `go-language` rule on `synctest` for anything
  that waits (precedent: `tests/*_synctest_test.go`); if the VM cannot run in
  a bubble for this case, test argument validation only and say so.

- [x] **P2-T4 Global scalars.** `has`, `in`, `len`, `mod`, `narg`, `regex`,
  `sha1`, `type`. `tests/std_test.go` already covers `len` and `narg`; leave
  those tests where they are, and add what D5 still asks for in `lib/global`.

- [x] **P2-T5 Global sources and readers.** `range`, `iterate`, `read`,
  `stream`, `sleep`, `group`. `iterReader` moves with `stream`.
  Risks: `range` with an explicit step of 0 must still fail while an omitted
  step is automatic; `sleep` imports `lib/time` (check there is no import
  cycle); the `synctest` rule applies to the `sleep` test, with the same
  fallback as P2-T3.

- [x] **P2-T6 The skip / take family.** `skip`, `skip_until`, `skip_while`,
  `take`, `take_until`, `take_while`. `LimitedReader` moves with `take`. Move
  the four legacy tests (`lib/skip_until_test.go`, `skip_while_test.go`,
  `take_until_test.go`, `take_while_test.go`); they use
  `harness.is_iter_closed` (P1-T2).
  Risk: the `Iter` / `Reader` overloads. Test `skip` and `take` with a list,
  an iterator, a reader and `nil`.

Handoff notes (Phase 2):

- **State at the end of Phase 2.** All six tasks are merged on branch
  `stubgen`; `make test` is green on both passes,
  `go generate ./lib/... ./internal/stub/...` leaves no diff, and
  `lib/testdata/exports.golden` is unchanged since P1-T1. `BufPackage`,
  `CoPackage` and `MathPackage` are gone. `GlobalPackage` holds the 16
  functions of Phase 3: `avg`, `count`, `first`, `flatten`, `hist`, `map`,
  `map_reduce`, `max`, `min`, `next`, `prompt`, `reduce`, `shuffle`, `sort`,
  `sum`, `unique`. No section 5 declaration needed a fallback and nothing was
  `STUBGEN-BLOCKED`; section 9 stays empty.
- **Review.** Phase 2 changed nothing under `internal/stub` and added no
  component that later tasks build on, so there was no independent review:
  the tech lead read every implementation against the legacy code, and
  checked the tests against D5 by their case names (the test bodies of
  `lib/buf` only).
- **Native frame names are asserted by tests (for P3-T1).** A converted
  function's native frame is named after the generated wrapper:
  `lib.sleep` became `global._sleep`, `lib.start` became `co._start`. Tests
  under `tests/` and `internal/debugger` assert these names and were updated
  with `sleep` and `co.start`. Converting `next` changes `[lib.next]` to
  `[global._next]` in 8 assertions of `tests/debugger_inspect_test.go` and
  `tests/debugger_inspect_synctest_test.go`: update them in the same commit.
- **For P4-T1.** `newIterReader` in `lib/global/stream.go` is unused (it was
  before the move too): delete it.
- **P2-T5.** `range` (three overloads), `iterate`, `read`, `stream`, `sleep`
  (two overloads) and `group` are in `lib/global`, declared as in section 5.
  `global.stubgen` now declares
  `type Duration "github.com/dcaiafa/bag3l/lib/time".Duration`, and
  `lib/global` imports `lib/time` without a cycle.
  `` group(accum List?, v Any? = `nil`) `` generates as written, so `unique`
  (P3-T3) can use the same form. `group` left `lib/stat.go`; `iterReader`
  moved to `lib/global/stream.go`. `lib/global/sleep_test.go` runs the VM in
  `synctest.Test`. Legacy bugs kept, no "Fix:" names them: `range(5, 1, 1)`
  returns an empty iterator, not an error (its "step must be negative" check
  is dead code); `range(-2)` yields `0 -1`.
- **P2-T1.** `lib/intrinsic` is a stubgen package with `close_iter`,
  `concat`, `format` and `home`, declared as in section 5. `RegisterAll`
  appends each `intrinsic.Exports` entry with `"$"` prepended, and
  `{N: "$exec", F: exec.Exec}`, to the `$global` list before sorting it; the
  five `$` lines and `internalHomeDir` are gone from `lib/lib.go`. The
  declaration `type Iterator "github.com/dcaiafa/bag3l/internal/vm".Iterator`
  generates `case vm.Iterator:`, which rejects a list and `nil`
  (`TestCloseIterArguments`): P3-T1 copies it for `next`.
  `lib/intrinsic/util_test.go` has a helper that calls a wrapper through
  `Exports` with hand-built arguments.
- **P2-T3.** `lib/co` (`co.Exports`) and `lib/math` (imported as `libmath`
  in `lib/lib.go`) are stubgen packages; `CoPackage` and `MathPackage` are
  gone. Deviation from section 5, as its remark allows: `start(fn Callable)`,
  because `VM.StartCoroutine` accepts only `*Closure` and `*Fn`. So
  `co.start(nil)` and `co.start(1)` now fail with `stub.ErrInvalidArg`,
  uncatchable (the legacy error was a plain one that `try` caught), and no
  longer take a coroutine id (`docs/vm.md` updated); a native callable
  (`co.start(print)`) still fails inside `StartCoroutine` with its old text.
  `run_with_timeout(fn Any?, timeout Duration)` is as in section 5: `m.Call`
  also runs iterators, which are not `Callable`. The VM runs inside a
  `synctest` bubble: `lib/co/*_test.go` are the precedent for P2-T5's `sleep`
  test. `type Duration "github.com/dcaiafa/bag3l/lib/time".Duration`
  generates and compiles (see `lib/co/co.stubgen`). Legacy quirk, kept:
  `run_with_timeout` cancels only natives that block on the VM's context
  (`sleep`, I/O), not CPU-bound code.
- **P2-T4.** `has`, `in`, `len`, `mod`, `narg`, `regex`, `sha1` and `type`
  are in `lib/global`, declared as in section 5, each with
  `lib/global/<fn>.go` and `<fn>_test.go`. The exported `lib.Len` is gone;
  nothing used it. `narg0` still reads the caller's frame through the
  generated wrapper. `Reader?` accepts a string (`sha1("abc")`), as
  `vm.MakeReader` did. Legacy behavior kept, no "Fix:" names it: `regex`
  reports "invalid usage. Expected regex(string)" for a pattern that does not
  compile; `mod(1, 0)` fails with a catchable "divide by zero", unlike `/`;
  `type` names differ in case (`Int`, `Bool`, `Func`, `Regex` but `float`,
  `str`, `list`, `map`).
- **P2-T6.** `skip`, `skip_until`, `skip_while`, `take`, `take_until` and
  `take_while` are in `lib/global`, declared as in section 5. The
  `Iter?` / `Reader` overload pair works as the legacy dispatch did: `nil`
  and a list take the iterator form, a reader and a string the reader form
  (`TestSkip`, `TestTake`). `LimitedReader` became the unexported
  `limitedReader` in `lib/global/take.go`; nothing else used it. Newly
  rejected: the third argument that `skip_until`, `skip_while` and
  `take_until` ignored. Legacy quirk, kept: `take(it, -1)` takes everything
  while `take(reader, -1)` takes nothing; `skip(x, -1)` skips nothing.
- **Flaky test, again.** `TestConsoleWritesEachStopOnceInARealProgram`
  failed in 2 of the 8 `make test` runs of this phase's tech lead, and
  passes 200 times in a row when its package runs alone: it fails when the
  whole suite loads the machine. Re-run `make test`.
- **P2-T2.** `lib/buf` is a stubgen package (`buf.Exports`), declared as in
  section 5; `BufPackage` is gone. `buf.Buffer` and the unexported
  `newBuffer` live in `lib/buf/buf.go`; nothing else used them. The three
  "Fix:" items are done. The non-EOF error paths of `read_byte` and
  `read_rune` are not tested: `bytes.Buffer` only fails with `io.EOF`. Kept
  as it was: `buf.read_from` does not close the reader.

### Phase 3: iterators with variadic returns, aggregators, prompt

Wave A (parallel): P3-T1, P3-T2, P3-T3, P3-T4.

- [x] **P3-T1 Iterator consumers.** `first`, `next`, `flatten`, `map`,
  `reduce`. Move `lib/flatten_test.go`.
  Risks: `next` on a list must fail; `a, b, ok = next(it)` and a bare
  `next(it)` both work; `first` of an empty iterator yields `nil` for every
  requested value; `first` of a multi-value iterator (e.g. after `enumerate`)
  returns all of them.

- [x] **P3-T2 Statistics.** `avg`, `count`, `max`, `min`, `sum`, `hist`, all
  loose. The accumulator types (`avgAccum`, `countAccum`, `histogramAccum`)
  move with them. Move `lib/stat_test.go` and export the sentinel it checks.
  Add one case per call form of the other five functions (direct arguments,
  iterator, accumulator through `reduce` / `map_reduce` where that form
  exists).

- [x] **P3-T3 Path-expression users.** `map_reduce`, `unique`, `sort`,
  `shuffle`, on `core.PathExpr`. Move `lib/map_reduce_test.go`. Tests for
  `sort`: no key, a callable, one and two path expressions with the `,d`
  qualifier. `shuffle`: only that the result has the same elements.

- [x] **P3-T4 `prompt`.** `lib/prompt.go` to `lib/global/prompt.go`, including
  the `init` that sets the survey templates. It needs a terminal, so tests
  cover argument validation only (`prompt()` and `prompt(1)` fail with the
  stub sentinels).

Handoff notes (Phase 3):

- **State at the end of Phase 3.** All four tasks are merged on branch
  `stubgen`; `make test` is green on both passes,
  `go generate ./lib/... ./internal/stub/...` leaves no diff, and
  `lib/testdata/exports.golden` is unchanged since P1-T1. Every builtin is
  now generated: `GlobalPackage` is an empty `export.Exports{}` that
  `RegisterAll` still concatenates (P4-T1 deletes both). Directly under
  `lib/` remain `lib.go`, `exports_test.go`, `close_test.go`, `exec_test.go`,
  `util.go`, `util_test.go` and the empty `lib_test.go`, `next_test.go` and
  `user_home_dir.go`; nothing outside the tests uses `util.go` any more. No
  section 5 declaration needed a fallback and nothing was `STUBGEN-BLOCKED`;
  section 9 stays empty. Seven functions carry a `// REVISIT:` for section 8:
  `avg`, `count`, `hist`, `max`, `min`, `sum`, `sort`.
- **Review.** Phase 3 changed nothing under `internal/stub` and added no
  component that later tasks build on, so there was no independent review:
  the tech lead compared every implementation with the legacy code (a diff
  of each moved body), and checked the tests against D5 by reading those of
  `first`, `next`, `hist` and `prompt` and by the case names of the others.
- **P3-T2.** `avg`, `count`, `hist`, `max`, `min` and `sum` are in
  `lib/global`, one file each, all loose (`(args ...Any) Any`) with the
  legacy dispatch unchanged; `lib/stat.go` and `lib/hist.go` are gone.
  `global.ErrAvgUsage` is exported for `avg_test.go`; the other usage
  sentinels stay unexported and their tests check the text through `try`.
  Only `hist` used the helpers of `lib/util.go`: its argument errors are now
  the stub's (a non-iterable `hist(1)` was catchable, and is not any more).
  Legacy behavior kept, no "Fix:" names it: `sum()` reports the usage text
  of `min` and `count()` that of `sum`; `hist` cannot be driven by `reduce`,
  whose last call `hist(accum)` is the iterator form
  (`reduce([1, 1, 2], hist)` fails, pinned by `TestHist/err_reduce`; only
  `map_reduce` drives it); a `nil` value in the input of `reduce` or
  `map_reduce` is read by `avg`, `count` and `hist` as the final call, so
  the accumulation ends early (`reduce([1, nil, 3], count)` is 1); when the
  first argument is iterable, `avg`, `count`, `max`, `min` and `sum` take the
  iterator form and ignore the other arguments (`sum([1, 2, 3], 10)` is 6).
- **Flaky tests.** One junior saw `TestRestartAfterTheProgramExited`
  (`internal/debugger/tui`) fail once in the `bag3ldebug` pass; it passes
  200 times in a row alone. The tech lead's four `make test` runs of this
  phase were all green.
- **P3-T3.** `map_reduce`, `shuffle`, `sort` and `unique` are in
  `lib/global`, declared as in section 5; `lib/sort.go` is gone (`sortExpr`
  and `sorter` are in `lib/global/sort.go`, which imports the standard
  package as `gosort`). `sort0` is loose and keeps the legacy dispatch, with
  its `// REVISIT:` (a variadic parameter cannot share its position with the
  callable overload). Changes: `unique(x, nil)` now equals `unique(x)` (the
  legacy code failed with the path-expression error), which is what the
  declaration of section 5 gives; `shuffle` rejects the extra arguments it
  ignored. Legacy behavior kept, no "Fix:" names it: `sort` silently ignores
  a second argument that is neither a callable nor a string (`sort(l, 5)`,
  `sort(l, nil)`), is not stable, and still panics when its callable returns
  a non-Bool (not tested); `unique` returns its values in random order and
  leaves its iterator open when it fails early (`unique(it, 5)`); the
  prefixes "error evaluting pick expression:" and "final reduce failed:" of
  `map_reduce` never reach the user when the callee throws.
- **P3-T1.** `first`, `flatten`, `map`, `next` and `reduce` are in
  `lib/global`, declared as in section 5 (`lib/imap.go` became
  `lib/global/map.go`). `global.stubgen` now declares
  `type Iterator "github.com/dcaiafa/bag3l/internal/vm".Iterator`, and
  `next([1, 2])` fails with `stub.ErrInvalidArg` (`TestNext`). The 8 frame
  assertions under `tests/` now say `[global._next]`, and `docs/debugger.md`
  names `global.(*mapIter).Next-fm`; no golden file changed.
  `errReduceUsage` is gone: the usage errors of `reduce` are the stub's, so
  `try` no longer catches them (D3). Legacy behavior kept, no "Fix:" names
  it: a bare `next(it)` or `var ok = next(it)` over `enumerate(...)` panics
  with a Go "slice bounds out of range [:-1]" (`enumerate`'s `Next` asks its
  input for `nret-1` values; `enumerate` was converted before this plan);
  `var a, b = first([1])` fails with "expected at least 2 values" while
  `first([])` gives nils; `reduce` and `flatten` ask for one value per step,
  so a multi-value iterator gives only its first value.
- **P3-T4.** `prompt` is in `lib/global/prompt.go`, declared as in section 5
  (`prompt0` for a Str, `prompt1` for a Map, both on `runPrompt`); the "Fix:"
  is done but untested, since it needs a terminal (and with survey v2.3.7 the
  "no selection" branch looks unreachable). `TestPrompt` covers the three stub
  errors and the errors `prompt` returns before it asks anything. Legacy bugs
  kept, no "Fix:" names them: `prompt({validate: nil})` kills the process
  with a Go panic in `core.Value2Structer` (`reflect.Value.Set` on a zero
  Value, `lib/core/value_to_structer.go`); `wrapSurveyValidator` asserts
  `ans.(string)`, which by reading would panic for a `validate` on "select"
  and "multi-select".

### Phase 4: cleanup and documentation

Sequential: P4-T1, then P4-T2.

- [x] **P4-T1 Remove the legacy scaffolding.**
  - `lib/lib.go`: delete `GlobalPackage`, `BufPackage`, `CoPackage`,
    `MathPackage`; only `BuiltinRegistry` and `RegisterAll` remain.
  - Move `lib/exec_test.go` to `lib/exec/` and `lib/close_test.go` to
    `lib/global/`, on `btesting`. The exec tests run
    `go run ./testexec/testexec.go` relative to the test's directory: fix the
    path.
  - Delete `lib/util.go`, `lib/util_test.go` and the empty files
    (`lib/lib_test.go`, `lib/next_test.go`, `lib/user_home_dir.go`). Nothing
    but `lib.go`, `exports_test.go` and `testdata/` may remain directly under
    `lib/`.
  - Delete what became unused in `lib/core`.
  - Check: `grep -rn "nRet int) (\[\]vm.Value, error)" lib` finds only
    iterator `Next` methods, callable values (`WriterBase.Call`) and generated
    files; no export table outside `*.stubgen.go` except the `$exec` alias.

- [x] **P4-T2 Documentation.**
  - `CLAUDE.md`: the "Builtin library" section and the last bullet of
    "Conventions" describe an ongoing migration, `lib/lib.go`'s
    `GlobalPackage` and a `lib/SPEC.md` that does not exist. Rewrite them for
    the end state: every package is stubgen, `lib/intrinsic` holds the
    `$`-prefixed builtins, how to add a builtin, the meaning of `// REVISIT`.
    Add `buf`, `co`, `math` to the package list.
  - `internal/stub/README.md`: it shows `#` comments that the lexer does not
    support and a `nitro` import path; correct both.
  - Fill section 8 of this file with the final `REVISIT` inventory
    (`grep -rn REVISIT lib`).
  - Final check: section 6.1's three commands, and the export-surface golden
    unchanged since P1-T1.

Handoff notes (Phase 4):

- **P4-T1.** Directly under `lib/` only `lib.go`, `exports_test.go` and
  `testdata/` remain. `lib/lib.go` holds `BuiltinRegistry` and `RegisterAll`,
  which builds `$global` from a copy (`slices.Clone`) of `global.Exports`,
  the `intrinsic.Exports` entries with `"$"` prepended and the `$exec` alias.
  The exec tests are in `lib/exec/exec_test.go` (they run
  `go run ../testexec/testexec.go`) and the close test in
  `lib/global/close_test.go`, both on `btesting`, with the same cases as
  before. Deleted from `lib/core`, for lack of any user: `ErrNotEnoughArgs`,
  `ErrTooManyArgs`, `CheckArgCount`, `GetString`, `GetInt`, `GetFloat`,
  `GetReader` and the unexported `typeValue` (dead before this plan). Left
  in place: the field `WriterBase.typ`, never read or written, and
  `fieldMapping.typ`, written but never read. The check of the task's last
  bullet finds 15 iterator `Next` methods and 3 callable values
  (`core.WriterBase.Call`, `file.File.Call`, `io`'s
  `fromCRLFReaderWriter.Call`); generated code spells the parameter `nret`.
- **State at the end of Phase 4: the plan is done.** Both tasks are merged
  on branch `stubgen`. `make test` is green on both passes,
  `go generate ./lib/... ./internal/stub/...` leaves no diff, and
  `lib/testdata/exports.golden` is unchanged since P1-T1. Nothing was
  `STUBGEN-BLOCKED` in any phase; section 9 stays empty.
- **Review.** Phase 4 changed nothing under `internal/stub` but its READMEs,
  and added no component: there was no independent review. The tech lead
  read both diffs in full.
- **P4-T2.** `CLAUDE.md` describes the end state (package list equal to what
  `RegisterAll` registers, `lib/intrinsic`, how to add a builtin,
  `// REVISIT`, `TestExportsGolden`). `internal/stub/README.md`: a `.stubgen`
  file has no comment syntax at all (the lexer skips only whitespace), so the
  `#` comments of the examples are gone; the import path is `bag3l`'s. The
  tech lead also corrected, in both READMEs, the `//go:generate` directive
  (it is `go run ../../internal/stub/stubgen`, never a binary on `PATH`), an
  example default that generated code that does not build
  (`` n Int = `"-1"` ``), and the type table (`Float` and `List` were
  missing). Section 8 is filled.
- **Findings of section 8, not acted on (D1).** Only `count`, `max`, `min`
  and `sum` need a generator change (try `Any` after `Iter`). `avg`, `hist`
  and `sort` can be declared as typed overloads with stubgen as it is, at
  the price of some usage errors becoming the stub's. The junior checked
  both on throwaway code; the tech lead only confirmed that the declarations
  of group B generate and read the generated dispatch of `sort` and `hist`.
  The `// REVISIT:` comments of `avg.go`, `hist.go` and `sort.go` still say
  that stubgen cannot express them, which is true of `args ...Any` only.
- **Directives of `lib/crypto` and `lib/os`.** Both had a `.stubgen` file
  but no `//go:generate` directive, so `go generate ./lib/...` skipped them
  (they predate this plan, section 4.6). Added at the user's request after
  the phase closed; the generated files did not change. Every package under
  `lib/` with a `.stubgen` file now has its directive.

## 8. REVISIT inventory

`grep -rn REVISIT lib` finds seven `// REVISIT:` comments, all in `lib/global`.
None predates this plan (the tree had none at its base commit), so there is no
second table. Each function is declared loosely and keeps its legacy dispatch
in `name0`, which gets `args []vm.Value`. "Forms" is what that dispatch does,
read from the implementation and pinned by the `<fn>_test.go` beside it. The
last column says what the generator (`emitFunc` in
`internal/stub/analysis/analysis.go`) lacks to express the forms as overloads;
the groups A and B are explained under the table.

| Function | File | Declaration | Forms dispatched by hand | What stubgen would need |
|---|---|---|---|---|
| `count` | `lib/global/count.go` | `count(args ...Any) Any` | (1) First argument `nil` or a `*countAccum` (the calls of `reduce` and `map_reduce`): `count(accum)` and `count(accum, nil)` give the Int count, `count(accum, v)` counts `v` and returns the accumulator, three or more arguments fail with `errCountUsage`. (2) First argument iterable: the number of its non-nil values, the other arguments ignored. (3) Otherwise: the number of non-nil arguments. `count()` fails with `sum`'s usage text. | **A**: `` count(accum CountAccum?, v Any? = `nil`) ``, `count(iter Iter, rest ...Any)` and `count(a Any, rest ...Any)`, with `Any` tried after the other types. |
| `max` | `lib/global/max.go` | `max(args ...Any) Any` | (1) First argument non-nil and iterable: the greatest non-nil value of the iterator (`core.EvalCmpOp` with `>`), the other arguments ignored. (2) Otherwise: the greatest non-nil argument, which is also the step that `reduce` calls (`max(nil, v)`, `max(acc, v)`, `max(acc)`). `max()` fails with `errMaxUsage`. | **A**: `max(iter Iter, rest ...Any)` and `max(a Any?, rest ...Any)`, with `Any` tried after `Iter`. |
| `min` | `lib/global/min.go` | `min(args ...Any) Any` | As `max`, with `<`; `min()` fails with `errMinUsage`. | **A**, as `max`. |
| `sum` | `lib/global/sum.go` | `sum(args ...Any) Any` | As `max`, adding with `vm.EvalOp` and `OpAdd`; `sum()` fails with `min`'s usage text. | **A**, as `max`. |
| `avg` | `lib/global/avg.go` | `avg(args ...Any) Any` | (1) First argument `nil` or an `*avgAccum`: `avg(nil)` is `nil`; `avg(accum)` and `avg(accum, nil)` give the mean as a Float (`ErrAvgUsage` if nothing was added); `avg(accum, v)` adds the Int or Float `v` and returns the accumulator; three or more arguments fail with `ErrAvgUsage`. (2) First argument an Int or Float: the mean of all the arguments, each an Int or Float. (3) Otherwise: the mean of the Int and Float values of an iterable (`nil` if empty), the other arguments ignored. `avg()` and a first argument that is not iterable fail with `ErrAvgUsage`. | **B**: nothing. Typed overloads on `AvgAccum?`, `Iter`, `Int` and `Float` give these forms. |
| `hist` | `lib/global/hist.go` | `hist(args ...Any) Any` | (1) One argument, `hist(iter)`: the Map of the counts of the values of an iterable (`nil` is empty and gives `{}`); a value that is not iterable fails with `stub.InvalidArg`. (2) Two arguments, `hist(accum, v)`, with `accum` `nil` or a `*histogramAccum` (else `stub.InvalidArg`): counts `v` and returns the accumulator, and a `nil` `v` ends it with the Map of the counts. No argument and more than two fail with `stub.ErrInsufficientArgs` and `stub.ErrTooManyArgs`. | **B**: nothing. Typed overloads on `Iter` and on a nilable `HistAccum?` that has a one-argument and a two-argument form. |
| `sort` | `lib/global/sort.go` | `sort(v Any?, args ...Any) List` | `v` is a list (sorted in place), an iterable (a new list) or `nil`. (1) No `args`: ascending by `<`. (2) `args[0]` a Callable: it says whether a goes before b, and a further argument is `stub.ErrTooManyArgs`. (3) `args[0]` a Str: each argument is a path expression (a Str with an optional `,a` or `,d` qualifier, or a function) and later ones break ties. (4) Any other `args[0]` (`sort(v, 5)`, `sort(v, nil)`) is ignored. | **B**: nothing. Typed overloads that take the first path expression as a fixed `Str`. |

**A. `Any` tried after the other types (`count`, `max`, `min`, `sum`).** The
forms of each function are overloads whose first parameter is `Iter` in one and
`Any` in the other. The generator sorts the cases of a type switch by type
name, except that `Reader` and `Iter` go last, so `Any` (and `Any?`, which adds
`nil`) comes ahead of `Iter`. `max(iter Iter, rest ...Any)` followed by
`max(a Any?, rest ...Any)` generates, but with `case nil, vm.Value` before
`case vm.Iterable, vm.Iterator`, so the `Iter` overload is never called;
`max(args ...Any)` as the second one panics ("there should be only one
transition for vararg param"). What is missing is a ranking that puts `Any`
after every other type. On a copy of the generator with only that change
(checked for `count` and `max`; `min` and `sum` have `max`'s shape) the
declarations of the table generate and build, the wrappers pick today's forms
for a list, `nil`, an accumulator, numbers and a string, and
`go generate ./lib/... ./internal/stub/...` leaves every committed
`*.stubgen.go` as it is. What the typed forms change is a call that matches no
form: `max()`, `min()`, `sum()` and `count()` fail with
`stub.ErrInsufficientArgs`, and `count(nil, nil, nil)` with
`stub.ErrTooManyArgs`, instead of the usage errors (see the note at the end).

**B. Nothing (`avg`, `hist`, `sort`).** The reasons in the comments hold for
`args ...Any`, but another declaration avoids them: the variadic starts after a
parameter that tells the forms apart, and no overload needs `Any` ahead of
another type. These generate with the generator as it is and, built in a
throwaway package and called through the wrappers with hand-built arguments,
pick today's forms (not applied):

```
type AvgAccum *avgAccum
func avg(accum AvgAccum?) Any
func avg(accum AvgAccum?, v Any?) Any
func avg(iter Iter, rest ...Any) Any
func avg(n Int, rest ...Any) Any
func avg(n Float, rest ...Any) Any

type HistAccum *histogramAccum
func hist(iter Iter) Any
func hist(accum HistAccum?) Any
func hist(accum HistAccum?, v Any?) Any

func sort(v Any?) List
func sort(v Any?, less Callable) List
func sort(v Any?, expr Str, rest ...Any) List
```

What changes with them:

- `avg`: `avg()`, `avg("foo")` and `avg(nil, 1, 2)` fail with the stub's errors
  instead of `ErrAvgUsage` (see the note at the end). The numbers form still
  checks its tail by hand.
- `hist`: `hist(iter Iter?)` next to `hist(accum HistAccum?, v Any?)` panics
  ("more than one overload accepts nil"): the generator allows one nilable type
  per position. So the one-argument `nil` goes to an overload on the accumulator
  type, which must reject a real accumulator by hand, as the iterator form does
  today. `hist(list, 1)` becomes `stub.ErrTooManyArgs` (was `stub.InvalidArg`).
- `sort`: `sort(v, 5)` and `sort(v, nil)`, ignored today, fail with
  `stub.ErrInvalidArg` (an extra argument that was ignored, section 3). `rest`
  is `...Any` because `core.ParsePathExpr` takes functions too. A variadic that
  starts at the position of another overload (`sort(v Any?, exprs ...Str)` next
  to the Callable form) is not supported: the generated branch does not build.

Note on errors. The usage errors of the table (`ErrAvgUsage`, `errCountUsage`,
`errMaxUsage`, ...) are catchable, and the stub's argument errors are not (D3).
Section 3 says both that a wrong argument count or type becomes the stub's
error and that the errors an implementation itself returns, `errAvgUsage`
among them, keep their recoverability. The typed forms above need the first to
win for the calls that match no form: a decision to make when these
functions are revisited. This plan does not make it (D1).

## 9. Stubgen change log

Changes made to stubgen while executing this plan, beyond P1-T3 to P1-T5.

_None yet. For each: the function that needed it, the syntax added, the
commit._
