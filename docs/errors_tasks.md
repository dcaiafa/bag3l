# Tasks: typed errors

The design is `docs/errors.md`; section numbers below refer to it. Its section
2 lists the decisions that are settled.

## How to run this

- One phase, three tasks, **sequential**: T1, then T2, then T3. They all edit
  `internal/vm/vm.go`, `internal/vm/runtime_error.go` and the "Try / catch /
  throw" section of `docs/vm.md`, so none of them runs in parallel.
- Full test command: `make test` (it also runs the `bag3ldebug` pass, which
  checks the stack bound of every instruction).
- T1 and T2 change the core of the VM. After each is merged, have a fresh
  agent review it against the design sections it implements before starting
  the next task.
- Every task leaves `make test` green. T1 is additive for that reason: the
  old behavior (`e.error`, `throw` of any value) stays until T3 removes it.
- Lox documentation: `/home/dcaiafa/src/my/lox/docs/markdown`
  (`parser_reference.md`, `go_reference.md`). Regenerate the parser with
  `lox .` in `internal/parser`.
- Golden files are rewritten with `-update` (see "Debugger" and "Tests" in
  `CLAUDE.md`); read the diff before committing it.

## Tasks

- [x] **T1 Error types, typed errors and the `error` package.** Design
  sections 3, 5, 6.1, 6.2, 6.3, 6.7.
  - `internal/vm/error_type.go`: `ErrorType`, `RootErrorType`,
    `NewErrorType`, as section 6.1 specifies, with its `Value`, `Indexable`
    and `Callable` implementations.
  - `internal/vm/runtime_error.go`: the fields `errType`, `detail`, `data`,
    and `NewError`, `ErrType`, `Data`; `Message` and `Index` as section 6.2
    specifies.
  - `OpThrow`: a `String` becomes `NewError(RootErrorType, s, nil)`.
  - **Interim, removed by T3:** keep `ErrValue`, keep the `error` field of
    `Index` (the `ErrValue` if set, else the message), and keep `OpThrow`
    wrapping a value that is neither an error nor a string in `ErrValue`.
  - `lib/error`: `error.stubgen` (`Error`, `new`, `is`), the implementations,
    registration in `lib.RegisterAll`, `lib/testdata/exports.golden`. Follow
    "To add a builtin" in `CLAUDE.md`.
  - Tests, as snippets in `lib/error` (`internal/btesting`): the message for
    each combination of description and detail; `e.type`, `e.data`,
    `T.parent`, `T.description`; `error.is` across a three-level hierarchy,
    for an unrelated type, and for a value that is not an error; `throw "s"`
    gives an error of type `error.Error` with message `s`; a builtin's error
    (`int.into("x")`) has type `error.Error`; a type called with bad arguments
    is not caught by `try`.
  - Docs: `docs/vm.md` ("Values", "Try / catch / throw": the new value, the
    `RuntimeError` fields, what `OpThrow` does with a string); `CLAUDE.md`
    (the package list under "Builtin library").

- [x] **T2 Typed catch clauses.** Design sections 4, 6.4, 6.5, 6.6, and the
  first bullet of 7.
  - Grammar and parser actions (section 4.1), `ast.TryCatchStmt` with a list
    of clauses, the compile errors (second `ID` is not `of`; catch-all not
    last), `_` as a catch variable.
  - `OpBeginTryOf`, the new meaning of `op2` of `OpBeginTry`, `OpEndTry`
    truncating to `base`. A new opcode touches four places: see "Conventions"
    in `CLAUDE.md`.
  - `findCatch`, used by `resume` and by `DebugWillCatch`.
  - Tests in `tests/try_catch_test.go`: a typed clause catches its type and a
    descendant and not an ancestor or an unrelated type; clause order decides
    between two that match; an error no clause matches reaches an outer `try`
    in the same function and one in a caller, with its defers run; a `try`
    with only typed clauses lets a string throw through; a fault is not
    caught by `of error.Error`; a type expression that is not a type is a
    fault at entry even when the block throws nothing; the two compile errors;
    `catch _ of T`; a typed `try` inside a `for` loop and inside a generator
    that yields from the `try` block.
  - Tests in `tests/debugger_will_catch_test.go`: the answer is true for a
    matching typed clause and false when the only `try` on the stack has
    typed clauses that do not match. The risk is that `DebugWillCatch` and
    `resume` disagree, so check the answer against what the program does, as
    the existing tests there do.
  - Add a typed `try` to `tests/testdata/disasm/main.b3` and update the
    disassembly golden.
  - Docs: `docs/vm.md` ("Try / catch / throw", the instruction set,
    `DebugWillCatch`, and the "`break`, `continue` and `return`" note);
    `docs/debugger.md` section 9.4 (how "will be caught" is decided).

- [ ] **T3 Strict `throw`, remove `e.error`, debugger presentation.** Design
  sections 3.3, 7, 8.
  - Remove `RuntimeError.ErrValue` and the `error` field. `OpThrow` of a value
    that is neither an error nor a string is the fault of section 3.3.
  - Migrate every use as section 8 says: `e.error` in tests, test programs
    and golden files (`grep -rIn '\.error\b'` finds them, about 50 files), and
    the programs that throw something other than a string
    (`tests/debugger/testdata/e3_values/prog.b3` throws a list).
  - Debugger (`internal/debugger`): the summary and children of an error, the
    rendering of an error type, completion of an error's fields, as section 7
    specifies. `errorValue` and the thrown-value cases of `errorMessage` go
    away.
  - Tests: `throw` of a list, a number and nil is a fault that `try` does not
    catch; `e.error` is a fault; the debugger shows `message`, `type`, `data`
    and `stack` for an error with data, and no `data` child for one without.
  - Docs: `docs/vm.md` (every mention of `ErrValue`, `e.error` and `throw
    e.error`); `docs/debugger.md` sections 9.4 and 10.2 (`$error` and how an
    error is rendered); the bullet about runtime errors under "Conventions" in
    `CLAUDE.md` gains one sentence on typed clauses and `docs/errors.md`.

## Handoff notes

### From T1 (merged)

- `internal/vm/error_type.go`: `ErrorType`, `RootErrorType`, `NewErrorType`,
  `Desc`, `Parent`, `IsA` (false for a nil receiver, so
  `err.ErrType().IsA(t)` is safe for a non-recoverable error).
- `internal/vm/runtime_error.go`: `NewError`, `ErrType`, `Data`; `Message`
  and `Index` (`message`, `type`, `data`, and the interim `error`).
- `lib/error` is Go package `error`, imported in `lib/lib.go` as `liberror`.
  Stubgen needed no change: `error.stubgen` declares `type ErrorType
  *vm.ErrorType`, the constant `Error` and `parent ErrorType? = nil`.
- Section 6.7 needed no VM code: `newRuntimeError` already finds a
  `*RuntimeError` with `errors.As` (`lib/error/host_error_test.go`).
- `detail` must be a string: `T(nil, data)` is a fault.
- A new builtin package shifts the package index of `main`, which
  `tests/debugger/testdata/e3_breakpoints/script.cmds` hard-codes in an
  instruction address (now `0x0017...`).

- Reviewed independently after the merge. Fixed from the review: an error
  first thrown during a debugger evaluation is raised as a copy
  (`wrapRuntimeError`; design section 7, last bullet); a frame of a callable
  value that is not a function is named after the value's type
  (`error_type`) instead of `???`.

For T2:

- `docs/vm.md` says "Typed `catch` clauses are not in the VM yet" under "Try
  / catch / throw": remove it.

### From T2 (merged)

- `internal/vm/try_catch.go`: `tryCatch` (with `Base()` and `Catches(err)`),
  `findCatch`, `tryDepth`. `OpBeginTryOf` is the opcode before `OpBreak`.
- `ast.CatchClause{Pos, Var, Type, Stmts}` is the parser's input to
  `ast.NewTryCatchStmt(tryBlock, clauses)`.
- Not in the design: `DebugFrameInfo.TryDepth` counts `try` statements, not
  entries (`tryDepth`); more than 65535 clauses is a compile error (`op2` has
  16 bits); the disassembly shows the operands as `-> 0014, 0`.
- Messages: `expected "of" after the catch variable, found "x"`; `a catch-all
  clause must be the last clause of its try`; `catch: "<type>" is not an
  error type`.
- Reviewed independently after the merge: no bug found; one stale sentence
  in `docs/vm.md` ("Defer") corrected.
- Found and not fixed, not part of this project: `break` inside a loop nested
  in another loop leaves the outer loop too (`internal/ast/break_stmt.go`),
  on `main` as well; `TestConsoleWritesEachStopOnceInARealProgram`
  (`internal/debugger/tui`) can fail under CPU load.

For T3:

- `tests/testdata/disasm/main.b3` (`tries()`) and one row of
  `tests/debugger_will_catch_test.go` still print `e.error`; migrating them
  changes a literal in `tests/testdata/disasm.golden`.
- The interim pieces to remove:

- `RuntimeError.ErrValue`. **Different from the task text:** `OpThrow` of a
  string also sets `ErrValue` (next to `NewError`), because
  `tests/debugger_hooks_test.go` and `tests/debugger_eval_test.go` read
  `rerr.ErrValue` after `throw "boom"` and the debugger's `errorMessage` /
  `errorValue` read it. Delete that line and the `default` case of `OpThrow`,
  and move those readers to `Message()`.
- The `"error"` case of `RuntimeError.Index` and the `ErrValue` case of
  `Message()`.
- `lib/error/error_test.go`, `TestThrowString/error_field`.
- `internal/debugger/values_test.go` builds `RuntimeError{ErrValue: ...}`
  literals.
- Until T3 the debugger shows `<no message>` for an error that a type
  created: `errorMessage` and `errorValue` know only `ErrValue` and `Err`.
