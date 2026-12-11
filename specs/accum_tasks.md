# Tasks: accumulators

The design is `specs/accum.md`; section numbers below refer to it. Its section 2
lists the decisions that are settled.

## How to run this

- One phase, four tasks, three waves:
  1. **T1 and T2 in parallel.** They share no file: T1 stays in
     `internal/stub`, T2 adds `lib/accum` and touches `lib/lib.go`,
     `lib/testdata/exports.golden` and `CLAUDE.md`.
  2. **T3**, after both are merged.
  3. **T4**, after T3.
- Full test command: `make test` (it runs the suite a second time with
  `-tags bag3ldebug`). Every task leaves it green.
- Test output is noisy by design (see "Tests" in `CLAUDE.md`): judge a run by
  its `FAIL` / `ok` lines.
- T2 is what T3 and T4 build on. After it is merged, have a fresh agent review
  `lib/accum` against sections 3 and 6.1 before starting T3.
- Between T3 and T4 the language has neither `map_reduce` nor `mapreduce`. That
  is intended: T3 cannot keep `map_reduce` working, because it calls reducers
  with the protocol that T3 removes, and nothing outside `lib/global` uses it.
- Generated files: after editing a `*.stubgen`, run `go generate ./lib/<pkg>/`
  and commit the `*.stubgen.go`; never edit it. `global.stubgen.go` and
  `lib/testdata/exports.golden` are regenerated after a merge, not merged by
  hand (`go test ./lib -run TestExportsGolden -update`; read the diff).
- **A declaration that does not generate: stop, do not improvise.** Section 6.2
  lists the declarations as expected, not as run through the generator. If one
  of them panics the generator or dispatches to the wrong overload, the junior
  reports it and the tech lead decides. Falling back to `args ...Any` with hand
  dispatch is not an option a junior takes alone.
- New builtins follow "To add a builtin to `lib/<pkg>`" in `CLAUDE.md`, and
  `internal/stub/README.md` is the reference for the stubgen language.
- Tests are bag3l snippets run by `internal/btesting` (`RunSubO`, `RunSubErr`).
  Each task lists its tests; that list is the scope.

## Tasks

- [x] **T1 stubgen: try `Any` after every other type.** Design section 6.2
  (last paragraph); background in `specs/stubgen_plan.md` section 8, "A".
  - In `internal/stub/analysis/analysis.go`, the transitions of a type switch
    are sorted by name with the wide types (`Reader`, `Iter`) last. Rank `Any`
    after those, so that an overload on `Any` or `Any?` no longer shadows the
    overloads on other types at the same position.
  - In `internal/stub/stubtest`, declare one function with the shape that `max`
    will have, and implement it so that each overload says which one it is:

    ```
    type Token *Token
    func rank(t Token) Str
    func rank(iter Iter) Str
    func rank(v Any?, rest ...Any) Str
    ```
  - Tests in `internal/stub/stubtest`: which overload runs for a `Token`, a
    list, an iterator, `nil`, an Int, and an Int followed by more arguments;
    a list followed by another argument and a `Token` followed by another
    argument are `stub.ErrTooManyArgs`. The last two are what section 4 of the
    design relies on ("an iterator or an accumulator followed by more
    arguments is an argument error"): if the generator does anything else,
    report what it does instead of working around it.
  - `go generate ./lib/... ./internal/stub/...` must leave every other
    committed `*.stubgen.go` unchanged.
  - Docs: `internal/stub/README.md` ("Function Overloading"): one sentence on
    the order in which the types of a position are tried.

- [x] **T2 The `accum` package.** Design sections 3 and 6.1, and the
  `accum.stubgen` block of 6.2.
  - `lib/accum`: the `Accum` type with `New`, `Setup`, `Add`, `Result` and
    `Start` as section 6.1 specifies. It is a `vm.Value` with no traits, type
    name `accum`. Export two sentinel errors, one for "not set up" (`Add`,
    `Result`, and `Start` when the reducer returns without setting up) and one
    for "already set up" (`Setup`), so that tests and callers can match them.
    They are ordinary errors: a `try` catches them. (It did when this task
    ran. Since `specs/errors.md`, D8, a plain error of a builtin is a fault,
    and a `try` does not catch these.)
  - `accum.stubgen` with `new`, `setup`, `add`, `result`, `pick` and the two
    overloads of `fold`, the `go:generate` directive that the other packages
    have, and the implementations.
  - `accum.pick` parses its expression with `core.ParsePathExpr` when it is
    called, so a bad expression fails there and not at the first value. It and
    `accum.fold` return a `vm.Callable` built with `vm.NewNativeFn`; called
    with anything but one accumulator, that callable fails with the stub's
    argument errors.
  - Register the package in `lib.RegisterAll` and update
    `lib/testdata/exports.golden`.
  - `reduce` still has the old protocol in this task, so the tests drive
    accumulators by hand with `accum.new`, `accum.add` and `accum.result`.
  - Tests in `lib/accum`:
    - The `product` reducer of section 1, driven by hand.
    - `result`, more `add`s, `result` again (D4).
    - `add` and `result` on a blank accumulator; a second `setup`; each caught
      by a `try`.
    - An error thrown by `on_add` and one thrown by `on_result` reach the
      caller of `add` and `result`.
    - `add(acc, nil)` calls `on_add` with `nil`.
    - `pick`: a path function (`.x`), a path string (`".a.b"`), a value the
      expression maps to `nil` is added as `nil`, an expression that is neither
      a function nor a string.
    - `fold`: with `init`; without (the first value seeds it, and `fn` is first
      called for the second); nothing added, with and without `init`; a `nil`
      value reaches `fn`; `fn` is called once per value and never a last time.
  - Docs: `CLAUDE.md`, the package list under "Builtin library".

- [x] **T3 The stat functions and `reduce`.** Depends on T1 and T2. Design
  sections 4, 5 (`reduce` only), 6.2, 6.3, and D5, D6, D9, D10.
  - `lib/global`: `avg`, `count`, `collect`, `hist`, `max`, `min` and `sum` with
    the declarations of section 6.2. Each function has one implementation of
    its arithmetic, as the setup of its accumulator; the iterator and values
    forms create an accumulator, add to it and return its result. Remove
    `avgAccum`, `countAccum`, `histogramAccum`, the usage errors
    (`ErrAvgUsage`, `errCountUsage`, `errMaxUsage`, `errMinUsage`,
    `errSumUsage`) and the `// REVISIT:` comments of these functions.
  - Errors. A call that matches no form gets the stub's argument errors from
    the generated code. `avg` checks the tail of its values form by hand and
    returns `stub.InvalidArg(args, i)` for a value that is not an Int or a
    Float (`nil` is skipped, not an error). A value of the wrong type that
    comes from an iterator or is added to an accumulator is an ordinary error
    with a message that names the function and the type it got; a `try`
    catches it. (It did when this task ran. Since `specs/errors.md`, D8, it is
    a fault.)
  - `reduce` with `accum.Start`, `Add` and `Result`. It still closes its
    iterator, as it does today.
  - Remove `map_reduce`: `map_reduce.go`, `map_reduce_test.go`, its
    declaration, its line in `exports.golden`, and the `map_reduce` cases in
    the tests of the stat functions. T4 adds `mapreduce`.
  - Tests, rewriting the test file of each function in `lib/global`:
    - Each form of each function, with the reducer form run through `reduce`.
    - `nil` skipped in each form, and the result with nothing added (D5), for
      an empty list and for `nil` as the only argument.
    - `max`, `min` and `sum` keep an Int an Int, and `max` and `min` take
      strings.
    - The rows of section 7 that concern these functions:
      `reduce([1, nil, 3], count)`, `reduce([1, 1, 2], hist)`,
      `hist([1, nil])`, `count(1, 2, 3)`, `sum([1, 2, 3], 10)`, `avg(1, "a")`,
      `avg("foo")`, `max()`.
    - `avg` of a list with a string in it, and `reduce(["a"], avg)`: caught by
      a `try`.
    - `reduce`: a reducer written in bag3l, `accum.fold`, `nil` as the
      iterator, a function that does not set up its accumulator, a second
      argument that is not callable, and the iterator is closed when the
      reducer fails.
  - The tests of `lib/exec` use `... | reduce(sum)` and `... | count()`. Both
    are still valid; they must pass unchanged.

- [x] **T4 `mapreduce`, and the documentation.** Depends on T3. Design
  sections 1, 5, 7, 8, and D7, D8.
  - `lib/global/mapreduce.go` with the two declarations of section 6.2. `key`
    and `value` are parsed with `core.ParsePathExpr`. `reducers` is checked
    before the first value is read: it is a callable or a map whose values are
    all callable. One accumulator per group and reducer, created with
    `accum.Start` when the group's key is first seen. The iterator is closed on
    every path.
  - Its own errors (a bad `key` or `value`, `reducers` of the wrong type, an
    entry that is not callable) are ordinary errors with a message that says
    which argument or entry is wrong, as the errors of `map_reduce` were.
  - Update `lib/testdata/exports.golden`.
  - Tests in `lib/global/mapreduce_test.go`:
    - The three `mapreduce` examples of section 1.
    - The `basic` case of the old `map_reduce_test.go` (in the history of the
      branch), written with `accum.pick`: it has rows without a group, which
      form the `nil` group, and rows without the picked field.
    - A function as the key, an iterator that is not a list, path strings for
      `key` and `value`.
    - With a value expression, `count` counts the rows where it is not `nil`.
    - Groups come in the order their keys first appear, and the names of a
      group's result in the order of `reducers`.
    - `nil` and an empty list give `{}`.
    - A list as the key makes one group per row (D8).
    - Each error above, a reducer that does not set up its accumulator, and an
      error thrown by a reducer's `on_add`.
  - Docs:
    - `specs/accum.md`: remove the status line and the "Expected, not yet run
      through the generator" sentence, and correct whatever the handoff notes
      below say turned out different.
    - `specs/stubgen_plan.md` section 8: `avg`, `count`, `hist`, `max`, `min`
      and `sum` leave the REVISIT inventory (`sort` stays), and "A" is done.
    - `CLAUDE.md`: the example of a loose declaration under "Builtin library"
      is `func avg(args ...Any) Any`, which no longer exists; use `sort`'s.
      `grep -rn "map_reduce\|avg(args" CLAUDE.md internal/stub` finds any
      other mention.

## Handoff notes

After each task: the names later tasks need, and anything that turned out
different from the design.

### T1 (merged as 90d2b34)

- The cases of a generated type switch come in this order: the types that match
  one Go type by name, then `Iter` and `Reader`, then `Any` and `Any?`
  (`typeRank` in `internal/stub/analysis/analysis.go`).
- The first point that the design had not run through the generator holds.
  `stubtest.rank` has the shape of `max` (`Token`, `Iter`, `Any?, rest ...Any`):
  a `Token` or a list followed by another argument is `stub.ErrTooManyArgs`,
  and `nil`, an Int and an Int with more arguments reach the `Any?` overload
  (`TestAnyIsTriedLast`).
- Beyond the task: the generator's check that a variadic is the only overload
  at its position looked at the first case only, and with `Any` last it stopped
  firing (`f(iter Iter, rest ...Any)` next to `f(args ...Any)` generated a
  wrong wrapper instead of panicking). It now looks at every case, so that
  declaration panics again ("there should be only one transition for vararg
  param"), as section 8 of `specs/stubgen_plan.md` says.
- For T4: `internal/stub/README.md` ("Function Overloading") already has the
  sentence on the order of the types.

### T2 (merged as 59130a9; review fixes in 2cb92f3)

- Go API of `lib/accum`, with the signatures of section 6.1: `accum.New`,
  `(*Accum).Setup`, `(*Accum).Add`, `(*Accum).Result`, `accum.Start`, and the
  sentinels `accum.ErrNotSetUp` and `accum.ErrAlreadySetUp`.
- `Start` calls the reducer with `nret` 0 and ignores what it returns, so a
  reducer written in bag3l need not `return`. It returns the reducer's error
  unchanged. When the reducer returns without setting up, its error wraps
  `ErrNotSetUp`: "reducer returned without setting up its accumulator:
  accumulator is not set up".
- `Setup` panics when it is given a nil function (a bug of the Go caller).
- The declarations of the `accum.stubgen` block generate and dispatch as
  written.
- `accum.pick` reports a bad expression when it is called, as "accum.pick:
  invalid expression: ...". The reducers that `pick` and `fold` return check
  their arguments by hand (`newReducer`) and give the stub's argument errors.
- A program needs no `import "accum"`: the tests name `accum.new` without it,
  as they do `error.new`.
- Registering the package shifted the package indices that two debugger
  goldens print (`internal/debugger/linemode/testdata/transcript.golden` and
  `tests/debugger/testdata/e3_breakpoints`). T3 and T4 register no package.
- Different from the design, both now recorded in `specs/accum.md`:
  - The function `.x` fails on a row that has no `x`, with a runtime error
    that a `try` does not catch; `.x?` and the string `".x"` give `nil`.
    Section 3.2 said that `accum.pick(.x, count)` counts the rows that have an
    `x`. For T4: a test whose rows lack a field uses `.x?` or a path string,
    as the old `basic` case of `map_reduce_test.go` does.
  - `accum.fold(fn, init)` starts every accumulator from the same `init`
    value, so a list or map `init` that `fn` changes in place is shared by
    the groups of a `mapreduce` (section 8).
- Independent review of `lib/accum` against sections 3 and 6.1, by a fresh
  agent: no deviation from the design. Fixed after it: the nil check of
  `Setup` and two missing tests (the failure of `Start`; the reducers of
  `fold` and `pick` return their accumulator). Left as they are:
  - The reducer of `pick` runs the inner reducer before it finds that its own
    accumulator is already set up.
  - `fold` reads the accumulated value before it calls `fn` and writes it
    after, so a value that `fn` adds to its own accumulator meanwhile is lost.
    The design does not define that case.
  - Stack traces name the reducers of `fold` and `pick` alike
    (`accum.newReducer.func1`).
- `TestConsoleWritesEachStopOnceInARealProgram` (`internal/debugger/tui`) fails
  now and then under CPU load, also on the commit before this work. Run it
  again before looking for a cause.

### T3 (merged as 04357a8)

- The declarations of section 6.2 for the stat functions and `reduce`
  generate and dispatch as written, so the second point that the design had
  not run through the generator holds for them. The two of `mapreduce` are
  T4's; a throwaway run of the generator on them gave the dispatch one
  expects (3 arguments, 4 arguments, `stub.ErrInsufficientArgs` below 3 and
  `stub.ErrTooManyArgs` above 4).
- `lib/global/stat.go` has what the stat functions share. For T4: `addAll(m,
  acc, iter)` adds every value of an iterator to an accumulator and does not
  close it, and `reduce0` in `reduce.go` is the model of a function that
  drives accumulators (`defer m.IterClose(iter)` before `accum.Start`).
- `runSubArgErr` in `lib/global/stat_test.go` runs a call inside a `try` and
  checks that the program still fails with the given stub error.
- The error of `avg` for a value of the wrong type that comes from an iterator
  or is added to an accumulator is "avg: expected Int or Float, got str".
- A map whose keys are not strings is written and printed with the keys in
  brackets: `{[1]: 2, [2]: 1}`.
- Settled by the task and now recorded in `specs/accum.md` (sections 4, 5
  and 7): the results of `hist` and `collect` are new values each time, and
  `hist` keeps the order in which the values first appeared; `reduce` calls
  the reducer also for an empty iterator and closes its iterator on every
  path, and the iterator forms of the stat functions still do not close
  theirs; the two kinds of error of `avg`.
- Reviewed by the tech lead only (diff read line by line, the rows of section
  7 run through the CLI); no independent review.

### T4 (merged as e4e8981)

- `lib/global/mapreduce.go`: `mapreduce0` and `mapreduce1` call `mapReduce`.
  Its two declarations generate and dispatch as written, so every declaration
  of section 6.2 does.
- The errors of `mapreduce` itself, all ordinary and raised before the first
  value is read: "mapreduce: invalid key: ...", "mapreduce: invalid value:
  ...", "mapreduce: reducers must be a function or a map of functions, got
  <type>" and "mapreduce: reducers entry <name> is not a function, got
  <type>". A `nil` for `key`, `value` or `reducers` is the stub's argument
  error.
- A reducer is called when a key first appears: `mapreduce([], key,
  func(acc) { })` is `{}`, where `reduce` with that function fails.
- Docs: `specs/accum.md` has no status line, and records what the tasks
  settled (sections 3.2, 4, 5, 6.3, 7 and 8). In section 8 of
  `specs/stubgen_plan.md` only `sort` is left, "A" is done, and the "Note on
  errors" gave way to a paragraph that points at D10. `CLAUDE.md` uses `sort`
  as its example of a loose declaration.
- Left as they are in `specs/stubgen_plan.md`, which the task limits to section
  8: section 5 still lists a target signature of `map_reduce`, and the notes
  of phases 3 and 4 in section 7 still speak of seven REVISIT functions. They
  are the record of that plan.
- Reviewed by the tech lead only (diff read line by line, the examples of
  section 1 and the error cases run through the CLI); no independent review.

## Left open

Nothing of the four tasks is left undone. For whoever picks this up next:

- `accum.fold` was removed after the four tasks (D6 of the design), so what
  the tasks and notes above say about it is history.
- The three points that the review of `lib/accum` left as they are (see the
  notes of T2).
- `CLAUDE.md` lists the `accum` package but does not point at
  `specs/accum.md`.
- `TestConsoleWritesEachStopOnceInARealProgram` is flaky under CPU load (see
  the notes of T2). It is not related to this work.
