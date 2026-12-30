# Tasks: types as values

The design is `specs/types.md`; "design 4.1" below is its section 4.1. Its
section 2 lists the decisions that are settled: do not reopen them.

This plan is for a `go-tech-lead` agent, which gives each task to a
`go-dev-junior`.

## 1. State

Done, on the branch `types`: the design, and the tasks that are ticked in
section 3. Section 6 has what they left for the next ones.

The approach of T1, T3, T4 and T5 has run in a throwaway prototype, which is not
in the repository. It showed that:

- `Value.Type()` can return a `*vm.Type` in every value, with the types as
  package variables, and the whole tree builds;
- the generated constructors cause no initialization cycle in Go when an `init`
  sets them (design 7.1);
- the grammar of design 4 and 5 generates without conflicts, also while `catch e
  of T` is still accepted next to `catch e is T`, which this plan relies on;
- the operator, the patterns and the calls give the results of design 4 to 6,
  with the stack assertions of `-tags bag3ldebug` on;
- the existing tests that break are those that T1 and T3 name, besides the ones
  of `internal/doc`, which T2 prevents.

The prototype did not cover the documentation tools (T2), the narrowed standard
streams of T1, the compile errors of T5, and the removals of T8.

So a result that differs from this plan is more likely a mistake in the code than
in the design, except in those four. Look there first.

## 2. How to run this

Four waves, with a review after the second:

| Wave | Tasks | Starts when |
| --- | --- | --- |
| 1 | T1, T2, in parallel | now |
| 2 | T3, T4, in parallel | T1 and T2 are merged |
| review | see below | T3 and T4 are merged |
| 3 | T5, T6, T7, in parallel | the review is settled |
| 4 | T8, T9, in parallel | T5, T6 and T7 are merged |

**The order is additive first.** Waves 1 and 2 add the new forms and keep almost
all of the old ones working: `int.into`, `catch e of T`, `e.type` and the others
of design 8. Wave 3 moves the programs of the repository to the new forms. Wave 4
removes the old ones. So every merge leaves the tests green. A junior who finds
an old form that "should be gone" before T8 leaves it. The two exceptions are
`error.is`, which T4 removes because `is` becomes a reserved word, and the strings
of `type(v)`, which T3 replaces.

- **Before starting**, this file and `specs/types.md` must be committed: the
  working tree has to be clean.
- **Files.** The tasks of a wave share no file:

  | Task | Files |
  | --- | --- |
  | T1 | `internal/vm/*`, `internal/debugger/**`, `internal/stub/stubtest/*`, every Go file of `lib/` that implements `vm.Value`, the output blocks of `lib/**/*.stubgen` and `docs/types/*`, tests and golden files of `tests/` and `lib/` that show a type name |
  | T2 | `internal/doc/**` |
  | T3 | `internal/stub/**`, `lib/*` except `lib/error`, `docs/types/*`, `docs/topics/match.md`, `docs/topics/overview.md`, `internal/doc/repo_test.go`, `tests/package_debug_info_test.go` |
  | T4 | `internal/parser/*`, `internal/ast/*`, `internal/vm/*`, `internal/debugger/values_names.go`, `internal/debugger/variables_test.go`, `lib/error/*`, `docs/topics/errors.md`, `tests/disasm_test.go`, `tests/testdata/disasm/*`, `tests/try_catch_test.go`, new `tests/is_test.go` |
  | T5 | `internal/parser/*`, `internal/ast/*`, `internal/vm/*`, `tests/match_test.go`, `tests/testdata/disasm/*`, new `tests/types_test.go` |
  | T6 | `lib/**`, but for generated files |
  | T7 | `docs/**`, `bench/*`, `cmd/**`, `tests/**` and `internal/**` but for the files of T5 |
  | T8 | `internal/**`, `lib/**`, `tests/**`, except `internal/doc/repo_test.go` |
  | T9 | `docs/**`, `specs/**`, `CLAUDE.md`, `internal/doc/repo_test.go` |

  If a task needs a file of another task of its wave, the junior reports it and
  the tech lead makes that change after the merge.
- **Review after wave 2.** T1, T3 and T4 are what the rest builds on. Have a fresh
  agent review them against design 3, 4, 6 and 7.1 to 7.4, looking at: a value
  whose `Type()` allocates a type on each call; a nil `*Type` inside a `Value`
  interface (`T.parent` of `error.Error` and of `Int`); a value that has a
  capability which it should not (design 7.2); a fault that got a type, or an
  error that lost its own; a constructor that is set from anything but an `init`.
- **Tests.** A junior runs the packages that its task names, with and without
  `-tags bag3ldebug`. After each merge the tech lead runs all of them, as `make
  test` does: `go test ./...` and `go test -tags bag3ldebug ./...`. The two are
  independent: run them at the same time, in one tool call, when no junior is
  running. Every merge leaves both green, and `go vet ./...` clean.
- Test output is noisy by design: judge a run by its `FAIL` and `ok` lines, not
  by the errors that it prints.
- Golden files are rewritten with `-update` (`CLAUDE.md` has the commands). Read
  the diff before committing: it may only have the changes that the task names.
- Commits use the `git-commit` skill. Nothing is pushed.

Rules for every junior (put them in each prompt):

- Invoke the `go-language` skill first. Two of its rules matter here: never `if
  x := f(); cond {`, and a lowercase method or field is used only by its own
  type, so what one type calls on another is capitalized.
- Follow the "Comments" rules of the repository: complete sentences that say
  why, no enumeration of steps, no mention of this plan or of task numbers in
  code that stays.
- Never edit `*.gen.go` or `*.stubgen.go`. `lox .` inside `internal/parser` makes
  the first, and `go generate ./lib/<pkg>/` the second. A generator that fails
  leaves its output empty: restore it with `git checkout`, and fix the input.
- On macOS, `git grep -E` has no `\b`: use `git grep -P`.
- Stop and report instead of improvising when a text or a result that this plan
  gives cannot be had.

## 3. Tasks

### Wave 1

- [x] **T1 VM: `vm.Type`, and `Value.Type()` returns it.** Design 3.3, 4.1, 7.1
  and 7.2: give the junior these sections whole. It is one task because the
  interface changes for every value at once.

  **`internal/vm/type.go`** replaces `error_type.go`, with the type of design 7.1.

  - The variables: `NilType`, `BoolType`, `IntType`, `FloatType`, `StrType`,
    `ListType`, `MapType`, `RegexType`, `FuncType`, `TypeType`, the capabilities
    `IterType`, `IterableType`, `ReaderType`, `WriterType` and `CallableType`,
    `RootErrorType` (named `error.Error`), and the internal `faultType` (`fault`)
    and `refType`.
  - `NewErrorType(name, desc, parent)` has a new first parameter. `error.new` and
    the tests pass `""`. `lib/core/errors.go` passes `error.IO`, `error.NotFound`,
    `error.Parse`, `error.Exec` and `error.Timeout`.
  - `String()` is the name, and `error.new("<description>")`, with `%q`, for an
    error type that has none.
  - `Index`: `parent` for every type, and `description` for an error type. A nil
    parent is an untyped nil. Any other field is a fault that has the text of the
    type: `Int does not have field "x"`.
  - `Call`: today's code for an error type, otherwise the constructor, or the fault
    `type time.Time cannot be called`.
  - `Is` is design 4: the test of a capability, or `TypeOf(v).IsA(t)`.
  - The test of `Iterable` is true for an `Iterable` and for an `Iterator` of Go, and
    false for nil. `IsIterable` (`iterator.go`) is not that test: it is true for nil.
  - The test of `Callable` treats a `*Type` apart: it is callable when it is an
    error type or has a constructor.
  - Accessors for the other packages: `Desc()`, `Parent()`, `IsErrorType()`.

  **The interface.** `Type() *Type` in every value of `internal/vm`, `lib`,
  `internal/stub/stubtest` and the tests (`git grep -lP 'Type\(\) +string'`).

  - Each package declares its types by hand, next to the value, until T3
    generates them: `var TimeType = vm.NewType("time.Time")`. The names are those
    that T3 will generate: `<Name>Type` in Go, `<package>.<Name>` as the text. They
    are `file.File`, `accum.Accum`, `buf.Buffer` (which has no `Type()` of its own
    today, it inherits that of `core.WriterBase`), `exec.Process`, `time.Time`,
    `time.Duration` and `time.Location`.
  - All iterators are `IterType`. The readers and writers with no type of their own
    are `ReaderType` and `WriterType`, `limitedReader` of `lib/global/take.go`
    included.
  - `(*RuntimeError).Type()` is its error type, or `faultType`. `ErrType()` stays,
    and is nil for a fault. **Keep the field `e.type`**: T8 removes it.
  - `TypeName(v)` is `TypeOf(v).String()`, so nil is `Nil`.
  - In `vm.go`, the frame of a callable that is not a `NativeFn` is named with the
    text of a type when it is one, and with `TypeName` otherwise.
  - `OpBeginTryOf` tests `IsErrorType()`. Its fault has the texts of design 5.3.
  - `disasm.go` uses the text of the type (`<List>`).

  **Values that claim too much** (design 7.2):

  - `lib/core/io_errors.go`: two types that hold an `*IOFile` in a field and expose
    one direction. The reader has `Read`, `WriteTo` and `Close`, and the writer
    `Write`, `WriteString`, `ReadFrom` and `Close`. Both have the unexported
    `ioFile()`, so they stay `fileStream`s and a copy between files keeps its fast
    path. `stdinWrapper` and `stdoutWrapper` (`lib/io/io.go`) embed them. The tests
    of `lib/io/io_test.go` reach the `IOFile` of the defaults: give the two types
    an accessor. Check with the compiler, and with a search for assertions to
    an interface, that nothing used another method of the `*os.File` through
    the standard streams.
  - `lib/io/crlf.go`: `fromCRLFReaderWriter` splits into a reader and a writer. Only
    the writer has `Call`. Both close what they wrap, as today.

  **Not in this task**: the builtin `type` goes on returning a string, now
  `vm.TypeName(v)` with the new names, and stubgen does not change. In
  `lib/error/error.stubgen` only the Go type changes: `type ErrorType
  *"github.com/dcaiafa/bag3l/internal/vm".Type`.

  **What changes for a program**: the names. `print(type(1.5))` prints `Float`
  where it printed `float`. Update the output blocks of the examples in
  `lib/**/*.stubgen` and `docs/`, the table in the doc comment of `type`, and the
  programs that compare with an old name (`git grep -nP 'type\([^)]*\)'`):
  `lib/global/global.stubgen` and `docs/topics/match.md` have some. Leave the
  `@typename` tags. Messages of `lib` that spell a type by hand in lower case
  (`invalid operation between time and`) say the name of the type.

  **The debugger** shows the names too. `internal/debugger/values.go`: `TypeName`
  writes a box as `&` and the type of its content; it has to go on surviving a
  value whose `Type` panics. The child `type` of an error stays until T8.

  Existing tests that change, all for the names alone:

  - `internal/vm`: `TestDisassembleRules`; `runtime_error_test.go` for the
    signature of `NewErrorType`.
  - `tests`: `TestInspectGeneratorStates`, `TestThrowOfAnotherValueIsAFault`,
    `TestErrorWithAListThatContainsItself`, `TestTypedCatchTypeExpressions`; the
    transcripts `e3_coroutines`, `e3_values`, `errorbp`, `errorbp_json`,
    `eval_json`, `eval_print`, `eval_set`.
  - `internal/debugger`: `TestTypeNames`, the `TestVariables...`, `TestSummary...`,
    `TestScopes...` and `TestCompleteMembers` families, `TestEvaluateGivesAVariable`,
    `TestErrorStopLocalsAndDollarError`, `TestSetChildOfEveryAssignableKind`,
    `TestGeneratorNativeIteratorTypeAndClosedState`; and tests of `cmds`,
    `dapserver` and `linemode`.
  - `lib`: `encoding/json` (`TestJsonEncodeKeyNotStr`), `error` (`TestNew`), `math`
    (`TestTrunc`), `global` (`TestAvg`, `TestEnv`, `TestMapReduce`, `TestPrintTable`,
    `TestSort`, `TestStatIterClosesIteratorOnFailure`, `TestType`).

  Any other test that fails is a mistake, not a test to update.

  New tests:

  - `internal/vm/type_test.go`: `IsA`, `Is` and `String`; the fields; the call of a
    type with no constructor, with one, and of an error type; `SetConstructor`
    twice panics; `TypeOf(nil)`; a fault has the type `fault` and is no
    `RootErrorType`.
  - `lib/io`: `DefaultStdin` is a `Reader` and not a `Writer`, `DefaultOut` the
    reverse; the same for the two of `from_crlf`. A copy from a file to the
    standard output still takes the fast path (model: `lib/core/io_errors_test.go`).
  - A test in `lib` that `take(file, n)` is a `Reader`.

  Test: everything, `go test ./...` and with `-tags bag3ldebug`.

- [x] **T2 Documentation tools: constructors and the pages of types.** Design
  7.5. All in `internal/doc`. It must work with the specs as they are now and as
  T3 makes them, so each rule below adds to what is accepted. Read
  `specs/docs.md` sections 4 and 7, and `specs/doc_cli.md` section 7, first.

  - `Type` is a builtin type of signatures (`buildBuiltinTypes`). `Nil`, `Func`,
    `Iterable` and `Type` can have a page (`buildPageTypes`), besides `nil`. Of these
    four, only `Type` is in signatures.
  - `@error X` accepts a constant of the package `error` whose type is `Type`, as
    well as `error.ErrorType` (`internal/doc/build_resolve.go`).
  - **Constructors.** A `func` of a spec that has the name of a `type` that the spec
    owns makes no entity. Its overloads, and its `@error`, go to the entity of the
    type. Every doc comment on it is a note of its overload, with the tags of a
    note and `@error`. Today this is the error `buf.Buffer is also the id of the
    type`.
  - **The types of the language.** In `global`, a `const` whose type is `Type` and
    whose name has a page in `docs/types` makes no entity: the page is its
    documentation. A `func` of that name gives its overloads to the page. A
    doc comment on the `const` is an error, `the type Int is documented in
    docs/types/Int.md`, and so is such a `const` with no page.
  - `taken_by` does not list constructors.
  - **Rendering.** The page of a type or of a builtin type that has overloads shows
    their signatures after its declaration, as the page of a function does, with
    `PARAMETERS`, `RETURNS`, `ERRORS` and `OVERLOADS` when they have content, before
    `TAKEN BY`. Share the code of `pageFunc`. The JSON of a type then has
    `overloads` and `errors`, which the model already defines. The links of these
    sections work in the viewer.
  - Search finds a type by the names of its parameters exactly when it finds a
    function by them.
  - Leave `@typename` and the line `type(v) is "..."`: T8 removes them.

  Tests: extend the fixture `testdata/build/ok` with a constructor with two
  overloads and a note, and with a `global` that has a `Type` constant with a page
  and a constructor; a case for each error above; a page of each kind in the
  golden files of `render`. The golden files of the pages that exist do not
  change.

  Test: `go test ./internal/doc/... ./cmd/bag3l`.

### Wave 2

- [x] **T3 stubgen exports types, and the library declares them.** Design 3.1,
  3.2, 6, 7.4 and 7.5: give the junior these sections whole.

  **stubgen** (`internal/stub`):

  - `Type` is a builtin stub type, `*vm.Type` (`analysis.go`).
  - For each `type` whose Go type has no package, and which is not a `struct`: `var
    <Name>Type = vm.NewType("<package>.<Name>")` and an entry of `Exports`. The
    package in the text is the last element of the path. They come in the order of
    their names, so that the output does not change from run to run.
  - A `func` with the name of an exported type, or of a `const` of type `Type`, is a
    constructor. It has a wrapper, no entry in `Exports`, and a line in the
    generated `init`: `BufferType.SetConstructor(_Buffer)`. There is no `init`
    without a constructor.
  - Errors of the check pass: a constructor whose overloads do not all return the
    type alone; a `const` and a `type` of the same name.
  - `stubtest`: `Token` gets a constructor with two overloads. Test the export, a
    call through the type, its argument errors, and `type` returning a type
    (`TestKeywordFuncName` changes).
  - `internal/stub/README.md` and `internal/stub/stubgen/README.md`.

  **Library**. Delete the variables that T1 wrote by hand, and regenerate every
  package.

  - `global.stubgen`: a `const` for each type of design 3.1, and the constructors
    `Bool`, `Int`, `Float`, `Str`, `List`, `Map` and `Regex`. They are implemented in
    a new `lib/global/convert.go`:

    ```
    func Bool(v Any?) Bool
    func Int(v Any) Int
    func Float(v Any) Float
    func Str(v Any?) Str
    func List(iter Iter) List
    func Map(iter Iter) Map
    func Regex(s Str) Regex
    ```

    `Int` and `Str` move the code of `int.into` and `str.into`; `Float` is new, and
    reads a string as `float.parse` does. `List` and `Map` close their iterator
    with `core.CloseIter`, also when they fail. `Map` tests `IterNRet()` before it
    reads anything: below 2 it is the fault `Map: the iterator gives one value for
    each entry, and a key and a value are needed`.
  - `func type(v Any?) Type`. Rewrite its doc comment: the table goes, and `type(v)
    == List` is its example.
  - The constructors `buf.Buffer(init Str = "")` and `accum.Accum()`.
  - The old functions (`int.into`, `regex`, `buf.new`, ...) stay, and call the new
    code where that avoids a copy.

  **Documentation**, as far as the checks need it:

  - `docs/types/Func.md`, `docs/types/Iterable.md` and `docs/types/Type.md`: short
    pages, in the form of the others. `Iterable.md` says which values are iterables,
    links to `Iter`, and says that nil is not one. `Type.md` has `type`,
    `==`, the fields, and calling a type. T9 adds `is`.
  - `git mv docs/types/nil.md docs/types/Nil.md`, `name: Nil`, and the links to
    `[nil]` (`docs/topics/overview.md`, `docs/types/Any.md`). The file system of
    macOS ignores case: check with `git ls-files docs/types` that the index has
    the new name only. `bag3l --doc-get nil` must go on finding something.
  - `docs/topics/match.md`: the guards compare with types (`type(n) == Int`), and
    `match type(v) { Int, Float { ... } }` has them as patterns, which work since
    a type equals itself.
  - `internal/doc/repo_test.go`: the pages of `docs/types`, without `Any`, are
    exactly the constants of type `Type` of `global`.

  `TestPkgDebugInfoBuiltinPackage` (`tests/package_debug_info_test.go`) assumes
  that every export is a `*vm.NativeFn`. It must not depend on which exports there
  are ("Tests" in `CLAUDE.md`).

  Tests, in `lib/global/convert_test.go`, `lib/buf` and `lib/accum`: each row and
  each note of design 6, with the faults and the errors that can be caught; that
  `List(l)` and `Map(m)` copy; that the iterator is closed on success and on
  failure; `map(words, Int)` and `| List()`; the frame of a failed `Int("x")` in the
  stack trace is `<builtin>  Int`. In `lib/global/type_test.go`: `type(v) == T` for
  each type of design 3.1 and 3.2, and types as the keys of a map.

  Test: `go test ./internal/stub/... ./internal/doc/... ./lib/... ./tests/...
  ./cmd/bag3l`.

- [x] **T4 The operator `is`, and `catch e is T`.** Design 4 and 5.3.

  **VM.** The operator `OpIs`, the last of the enum `Op`, after `OpMatch`. `EvalOp`
  handles it before anything else: the right operand has to be a `*Type`,
  otherwise it is the fault `the right side of "is" must be a type, not Str`. `Is`
  in `binOpNames`. Rename `OpBeginTryOf` to `OpBeginTryIs`, and `BeginTryOf` in the
  disassembly, everywhere but in `specs/`.

  **Lexer and parser.**

  - `IS = 'is'` in `lexer.lox`, `IS` in `id_or_keyword`, `IS` in the case of
    `ClassKeyword` (`class.go`), and `"is"` in `keywords`
    (`internal/debugger/values_names.go`). Do not touch `lexer.go`: `is` does not
    take an automatic semicolon.
  - In `binary_expr`, after `!=`:

    ```
                | binary_expr 'is' primary_expr       @left(7)
                | binary_expr 'is' 'not' primary_expr @left(7)
    ```

    The first is matched by the action that exists, `on_binary_expr__binary`, which
    gets a case for `IS`: a second action of the same shape is an error of `lox`.
    The second has an action of its own, which returns a `UnaryExpr` with
    `UnaryOpNot` around the `BinaryExpr`. The inner node needs its own `SetPos`.
  - `not v is T` is the error `write "v is not T" instead of "not v is T"`, at the
    `not`. The left side of the `is` is a `UnaryExpr` with `UnaryOpNot`.
  - In `catch_clause`, `'catch' ID 'is' expr` next to `'catch' ID ID expr`, which
    goes on taking `of` until T8. When the word is neither, the error says
    `expected "is" after the catch variable, found "x"`.

  **AST.** `BinOpIs`. The comments of `internal/ast` and `internal/vm` that say
  `catch e of T` say `is`.

  **`lib/error`.** `error.is` no longer parses, so it goes: the function, its doc,
  and the mentions in the other docs of the package and in `docs/topics/errors.md`
  (`related`, the link and the example). `is_test.go` moves to the operator.
  `ErrorType` stays in the spec until T8.

  Existing tests that change: the golden of the disassembler, for the renamed
  opcode; `TestDisassembleGoldenCoversTheInstructionSet` and
  `TestDisassembleRules`, for the last operator. Add an `is` and an `is not` to
  `tests/testdata/disasm/main.b3`, at the end of the file.

  New `tests/is_test.go`. The names of the types come with T3, so use error types
  and `error.new` here; T5 has the table of all types.

  - An error against its type, its parents, a sibling and `error.Error`; a string,
    a number and nil against an error type; `is not` for each.
  - Something that is not a type on the right, for a left side of each kind, nil
    included: the fault, and no `catch` catches it.
  - Precedence: `a + b is T`, `x is T == true`, `x is T and y is not T`, `x is T ?? a :
    b`, `f"{x is T}"`, in a guard, in a lambda, on the right of a pipe in
    parentheses. A right side that is a member, an index, a call and a
    parenthesis. A line that breaks after `is`.
  - The evaluation order: left, then right, once each.
  - `is` is reserved: `print({is: 1}["is"])` prints `1`; `var is = 1`, `m.is` and
    `func f(is) { }` are syntax errors with the text `unexpected IS`.
  - `catch e is T` in each place where `tests/try_catch_test.go` tests `of`, by
    moving that file to `is` and keeping one test of `of`.
  - The evaluate name of an entry with the key `is` is `cfg["is"]`
    (`internal/debugger/variables_test.go`), and `$error is error.IO` works in an
    expression of the debugger.

  Test: `go test ./internal/... ./lib/error ./tests/...`, with and without `-tags
  bag3ldebug`.

### Wave 3

- [x] **T5 `match` with types.** Design 5.1, 5.2 and the last paragraph of 8.

  **Types as patterns.** `evalMatch` (`internal/vm/value.go`): when the pattern is a
  `*Type`, the result is `value == pattern || pattern.Is(value)`. It comes before
  the rule of regexes.

  **`var n is T`.** The productions of design 5.2: `type_name`, and an alternative
  of `pattern` and one of `map_pattern_elem`.

  - `internal/ast/pattern.go` gets `TypedPattern`, with the pattern of the name (a
    `BindPattern`, or a `WildcardPattern` for `var _ is T`) and the expression.
    `MatchesAll` is false, `FirstBinding` is that of the name, and `NumSlots` is 1.
  - It runs the expression before the name in every pass, so that the
    expression does not see the variable: `var x is x` looks for an outer `x`.
  - Its code: `StoreLocal v; LoadLocal v; <T>; EvalBinOp Is; JumpIfFalse fail;
    LoadLocal v; <the name>`, where `v` is `slots[0]`.
  - In a map, `var name is T` is the element with the key `name` and this pattern.
  - `_onBounds` sets the position of what an action returns. A `TypedPattern` that is
    made inside an element of a map needs its own `SetPos`, that of the name.

  **Compile errors for the old strings.** The builtin is the one when
  `ctx.FindSymbol("type")` gives the symbol of the global import, and not one that
  the program declares: compare the `sym` of the `SimpleRef`. The errors are those
  of `Check`, at the string literal:

  | Program | Error |
  | --- | --- |
  | `type(x) == "list"`, `"list" != type(x)` | `type returns a type, not a string: compare with List, or write "x is List"` |
  | `match type(x) { "Int", "float" { } }` | the same, for each literal that is a pattern of a clause |

  The text names the type for the old and the new names of the language (`"list"`
  and `"List"`), and for any other string ends after `not a string`.

  Tests, in `tests/match_test.go`:

  - In the table of single patterns: each type of design 3.1 against the values of
    the table, `error.IO` against an error of `error.NotFound`, `(T)`, a type in a
    variable, `{a: Int}`, `[Int, Str, ...]`, and `Type` against `Int`.
  - `match type(v)`: `Int` matches `type(1)` and not `type(1.0)`.
  - Order: `error.NotFound` before and after `error.IO`, and `Iter` before and after
    `Iterable`.
  - `var n is T`: at the top, in a list, in a map in both forms, under two levels,
    with a guard, captured by a closure in a loop, `var _ is T` twice, in two
    patterns of a clause (the error about variables), as the last clause and before
    others. When `T` is not a type it is a fault, for a value of any kind. `var n is
    nil` is a syntax error. The stack checks of `-tags bag3ldebug` matter most here:
    a pattern that fails in the middle of a nested one.
  - Each compile error above, and that a program with its own `type` has none.

  New `tests/types_test.go`: the table of design 10, a value of every type against
  every type of design 3.1 and 3.2, written out as the set of types that each value
  `is`. Include a generator, a native iterator, `io.in()`, `io.out()`, `stream(...)`,
  `take(file, 1)`, both kinds of `io.from_crlf`, a type that can be called and one
  that cannot, an error, an error type, and nil. Each row also has `type(v)`.

  Add a type pattern and `var n is T` to `matches` in
  `tests/testdata/disasm/main.b3`, move its `catch ... of` to `is`, and rewrite the
  golden.

  Test: `go test ./internal/... ./tests/...`, with and without `-tags bag3ldebug`.

- [x] **T6 Move `lib/` to the new forms.** Design 8, the table. Nothing changes
  its behavior.

  In the programs of the tests, in the examples and the prose of the specs, and in
  the comments of the Go code of `lib/`:

  | Old | New |
  | --- | --- |
  | `catch e of T` | `catch e is T` |
  | `e.type == T` | `type(e) == T` |
  | `int.into(v)`, `str.into(v)`, `bool.into(v)`, `list.into(v)`, `\| list.into()` | `Int(v)`, `Str(v)`, `Bool(v)`, `List(v)`, `\| List()` |
  | `regex(s)`, `buf.new(s)`, `accum.new()` | `Regex(s)`, `buf.Buffer(s)`, `accum.Accum()` |

  - Remove the imports that are no longer used. An unused import is not an error,
    so nothing points at them: check each file that had `import "list"`, `"str"`,
    `"int"` or `"bool"`.
  - Links and `@see` too: `[list.into]` becomes `[List]`.
  - Do not touch the functions themselves, their doc comments, nor the tests that
    test them (`lib/bool/bool_test.go`, and the parts of `into`, `new` and `regex`
    in `lib/int`, `lib/str`, `lib/list`, `lib/buf`, `lib/accum` and
    `lib/global/regex_test.go`): T8 removes them. A case of theirs that T3 did not
    write for the new form moves to `lib/global/convert_test.go`.
  - `go generate` for the packages whose spec changed: comments are not in the
    output, so no generated file may change.

  At the end this finds only what the third point names, and Go code:

  ```
  git grep -nP '\bcatch +\w+ +of\b|\be\.type\b|\b(int|str|list|bool)\.into\b|\bregex\(|\b(buf|accum)\.new\b' -- lib
  ```

  Test: `go test ./lib/... ./internal/doc/...`.

- [x] **T7 Move the rest to the new forms.** The table and the rules of T6, for
  `docs/`, `tests/`, `internal/`, `bench/` and `cmd/`, without the files of T5.
  `$error.type` in the scripts of the debugger's tests becomes `type($error)`.

  - `docs/`: only the forms change here. T9 rewrites the prose. Drop the link of
    a page to a function that goes away.
  - `internal/doc`: the fixtures and golden files of `render` that have `catch e of`.
    The ones that use `error.is` or `accum.new` as names of a made-up model can stay.
  - `tests/debugger/testdata`: `e3_callback`, `e3_defer_try`,
    `e3_fix_finish_chained`, `e3_fix_step_into_lambda` and `e3_values`. Their
    transcripts name the functions that they step through, so `list.into` becomes
    the text of the type there. Read each diff: the steps must be the same.
  - `internal/debugger`: the programs in `step_test.go`, `err_bp_test.go`,
    `dapserver/eval_test.go` and `cmdlang`. A breakpoint on, or a completion of, a
    builtin by name needs a function that stays, such as `list.append`.

  The same `git grep`, over these directories, finds only what a point above
  leaves.

  Test: `go test ./tests/... ./internal/... ./cmd/...`.

### Wave 4

- [x] **T8 Remove the old forms.** Design 3.2, 3.4, 5.3, 7.5, 7.6 and 8.

  - `int.into`, `str.into`, `list.into`, `regex`, `buf.new` and `accum.new`, with
    their tests; the package `lib/bool`, with its line in `lib.RegisterAll`.
  - `catch e of T`: the parser goes on recognizing it to say `write "is" instead of
    "of"`, at the `of`, and any other word keeps the error of T4.
  - The field `type` of an error: `Index`, the child in
    `internal/debugger/values_children.go`, its completion in `eval_complete.go`, and
    the comments that name `$error.type`. A child's evaluate name never needs it.
  - `error.ErrorType`: the declaration goes, and the constants and `error.new` of
    `error.stubgen` have the type `Type`. A parent that is not an error type is the
    fault `error.new: Int is not an error type`. What its doc comment says about
    error types and errors goes to that of the package, unless
    `docs/topics/errors.md` has it.
  - In `internal/doc`: the tag `@typename` (a spec that has it gets the error of an
    unknown tag), the field of the model, and the line of the page; `error.ErrorType`
    in the rule of `@error`; the page `nil`. The tags in the specs of `lib`.
  - Golden files.

  Tests: each row of design 8 has a case, in the test file of its feature, that
  the old form is reported, with its text and its position.

  Test: everything, `go test ./...` and with `-tags bag3ldebug`.

- [x] **T9 User documentation and specs.** Design 1 to 6 and 8. Read
  `docs/topics/errors.md` first, for the form and the tone, and `specs/docs.md`
  sections 4 and 5 for the rules. Write for a user: no decisions, no history, no
  mention of the old forms.

  - `docs/types/Type.md`: `is` and `is not`, the difference from `type(v) == T`, the
    capabilities with the table of design 4.1, types as patterns, and which types
    can be called.
  - The pages of the value types: the section "Conversions" is about calling the
    type. `Iter`, `Iterable`, `Reader`, `Writer` and `Callable` say what `is` means
    for them, and that a parameter takes more than that. `Nil` no longer says that
    conversions reject `nil`.
  - `docs/topics/errors.md`: `catch e is T`, `is`, and an error with two fields.
  - `docs/topics/match.md`: a section on types, with the pattern `T`, `var n is T`,
    and the order of a type and its parent. The guards on types go.
  - `docs/topics/overview.md`: a short section on types; the operator in the syntax
    summary; the conversions in "Differences from other languages"; `is` in its
    `keywords`, as every word of the language has a topic.
  - `internal/doc/repo_test.go`: `TestEveryBuiltinHasAnExample` also covers the types
    that are exported. Add the examples that it asks for in `docs/types`; report
    the ones that it asks for in `lib/`, which are files of T8.
  - Specs: `errors.md` (D3, D5, sections 1 and 3 to 6), `match.md` (sections 3, 4.3,
    4.5, 4.7 and 11), `docs.md` (sections 2, 4.3, 4.4, 5 and 7), `doc_cli.md`,
    `debugger.md`, and `vm.md` ("File map", "Values", "Instruction format", "Try /
    catch / throw"). They describe the code as it is now. The `*_tasks.md` and
    `*_plan.md` files are history: leave them.
  - `CLAUDE.md`: the list of packages, "To add a builtin" (a type, a constructor),
    and the paragraph on catching errors.
  - `specs/types.md`: the status becomes "implemented".

  Since T8 is not merged, check the examples against what it leaves.

  Test: `go test ./internal/doc/... ./cmd/bag3l`, and `go run ./internal/doc/docgen
  -lint -o FILE`, with a file outside the repository: no new warning.

## 4. When to stop

Besides the general rules of the tech lead, stop and ask the user when:

- `lox .` reports a conflict for the grammar of design 4 or 5;
- Go reports an initialization cycle that an `init` does not solve;
- the value of a capability in the table of `tests/types_test.go` cannot be had
  without changing what a builtin accepts, beyond the standard streams of T1;
- a program that uses none of the forms of design 8, and no name `is`, no longer
  works.

## 5. At the end

- Both passes of the tests are green, `go vet ./...` is clean, and `go generate
  ./...` changes nothing.
- Over `docs`, `lib`, `tests`, `internal`, `bench` and `cmd`, the `git grep` of T6
  finds only the tests that an old form is reported, Go code, and made-up models.
- Run the programs of design 1, made complete, with `go run ./cmd/bag3l`.
- `make build`, then `./bag3l --doc-get` for `Int`, `buf.Buffer`, `error.IO`, `Type`,
  `nil` and `is`, and read the pages.
- `make bench` on the branch and on `origin/main`, one after the other and with
  nothing else running. `Type()` returns a pointer instead of a string, and no hot
  path calls it: report a slowdown above the 3% that code layout alone gives (see
  "Tests" in `CLAUDE.md`), and do not try to fix it.
- Do not push, and do not open a pull request: the user does it.

## 6. Notes from the tasks

The tech lead writes here what a later task has to know.

### From T1

- `io.from_crlf` gives one of three Go types, and not of two as design 7.2 says. Of
  a value that is a reader and a writer (a `buf.Buffer`, a `file.File`) the result is
  both, since its documentation promises that it can be read and called to write, and
  programs do it. Its type is `Reader`, and it is a `Writer` and a `Callable` too. The
  table of T5 has a row for each of the three. T9 corrects design 3.1, 4.1 and 7.2.
- `io.out()` is a `Callable`, which the table of design 4.1 does not list: the
  standard output that `bag3l`, the tests and the debugger install is a
  `core.WriterBase`, and `io.out()("x")` works and is documented. `io.err()` is not
  one, and never was. The table of T5 says so, and T9 adds `io.out()` to the design.
- `(*vm.Type).CanBeCalled()` is the test of the capability `Callable` for a type.
  `vm.NativeFunc` is the signature of a constructor.
- The types that T3 replaces with generated ones are `accum.AccumType`,
  `buf.BufferType`, `exec.ProcessType`, `file.FileType`, `time.TimeType`,
  `time.DurationType`, `time.LocationType` and `stubtest.TokenType`.
- `error.new(description, parent)` takes any `*vm.Type` as a parent now, and types
  become names in T3. So the check of T8 that the parent is an error type, `error.new:
  Int is not an error type`, comes forward to T4.
- Two messages still spell a type by hand: `the index of a list is an int`
  (`internal/debugger/data_bp_target.go`), which T7 changes to `an Int`, and `replace
  function must return string` (`lib/str/str.go`), which T6 changes to `Str`.

### From T2

- Every `const X Type` of `global` needs its page: `the type X has no page: write
  docs/types/X.md`. So `Nil.md`, `Func.md`, `Iterable.md` and `Type.md` come with the
  constants, and the links to `[nil]` change in the same commit.
- These constants, and the constructors of the types of the language, are not in
  the model that `doc.Build` returns. The test that compares the pages with the
  constants reads them with `doc.LoadSpec`, whose `Spec.Entities` has them.
- Every doc comment on a constructor is a note of its overload. It takes `@param`,
  `@return`, `@default` and `@error`; any other tag is an error, so the keywords and
  the see-alsos go on the comment of the type, or in its page. Its prose is under
  `OVERLOADS`, with the signature again, also when there is one overload. A note
  that has only tags makes no such section.
- An example in the note of a constructor is one of the type: its `Where` is `Int`
  or `buf.Buffer`. A link is `[Int]` or `[buf.Buffer]`; `[global.Int]` does not
  resolve.
- `bag3l --doc-get builtins` does not list the types of the language, since their
  pages belong to no package. The home page of the viewer does.

### From T3

- `lib/float`, `lib/int`, `lib/list` and `lib/str` import `lib/global` now, whose
  `Float0`, `Int0`, `List0` and `Str0` the old functions and `float.parse` call. So
  `lib/global` cannot import these four.
- `list.into` closes its iterator, as `List` does and as its documentation says.
- `regex` and `Regex` share `compileRegex(name, s)`, for the name in the message. With
  `regex` gone, T8 makes it a part of `Regex0`.
- A spec can name a `type` before its declaration, and not a `struct`. stubgen does not
  check the type name of a constant: `const C Nope` is accepted.
- The page of `accum.Accum` says `type(v) is "accum"`, which is wrong, until T8 removes
  the tag `@typename`.
- `docs/types/Nil.md` has `"nil"` in its keywords, which is how `--doc-get nil` finds it.

### From T4

- `ast.UnaryExpr` has the field `Bare`, which parentheses clear: it tells the `not v is
  T` that is an error from the valid `(not v) is T`.
- `EvalOp` takes any operator after `OpMatch` that is not `OpIs` for `OpMatch`. T5
  makes that branch a switch, with the error of the others for an unknown one.
- The production `'catch' ID ID expr` stays in T8, to report `of`. The test of `of` is
  `catch of of of` in `tests/try_catch_test.go`.
- The right side of `is` is a primary expression, so `x is T * 2` is `(x is T) * 2`. Both
  readings are a fault.
- An error on the right side is named by its type, as every value is in a message:
  `the right side of "is" must be a type, not error.IO`.

### From the review after wave 2

It found no program that worked before and does not now. Fixed: `args()` gave the box
of a parameter that a closure captured, so `args()[0] is Int` was false; `catch e is
not T` compiled and always failed when the `try` was entered; the hint for `not v is
not T` said the opposite of what is meant; the debugger set breakpoints on types that
cannot be called.

- An iterator can be called: `it()` gives its next value, as `specs/vm.md` says. It is
  not a `Callable`, and no `Callable` parameter takes it. T9 corrects the end of
  `docs/types/Callable.md`, which says that such a call is a fault.
- A `Callable` parameter takes every type, since each is a `Callable` of Go, and a call
  of one that cannot be called fails later: `map([1], time.Time)` fails at the first
  value, with `type time.Time cannot be called`.

Left as they were, because they are older than this project or no spec reaches them:

- `next(enumerate(x))`, with one variable or none, ends the process with a Go panic
  (`enumIter.Next` asks for `nret-1` values).
- `Int(v)` of a `Float` that an `Int` cannot hold, or that is not a number, gives what the
  machine gives (`Float.ToInt`), which differs between arm64 and amd64.
- stubgen: a result `T?` whose Go value is nil becomes a typed nil, which is not the nil
  of the language; overloads on `Callable` and on `Type` at one position never reach the
  second; two exports of the same name are accepted, and the last one wins; most errors
  about a declaration have the position `:0:0`; a constructor works only for a type of the
  package or one of the language.

### From T5

- A pattern that is a type and `var n is T` agree with `is` for every value and type of
  `tests/types_test.go`, which has each value of the language and of the packages.
- After `var n is` comes a name, a dotted name or an expression in parentheses: `var n is
  types[0]` is a syntax error, and `var n is (types[0])` is valid.
- `is` has the precedence of `==`, so `a != v is T` is `(a != v) is T`.
- The errors about `type(x) == "..."` reach the expressions of the debugger, which run the
  same passes. A string that is not a literal is not found, as in `type(x) == f"Int"`, nor
  is a regex as a pattern of `match type(x)`, which matches no type.

### From T6 and T7

- What is left of the old forms is the declarations, the implementation and the tests of
  the functions that T8 removes, the test of `catch e of T` in `tests/try_catch_test.go`,
  and the made-up models of `internal/doc/render` and `internal/doc/build_test.go`.
- `lib/io/crlf_test.go` makes its buffer with `libbuf.Buffer0`: the export `Buffer` is a
  type, and has no function.
- `docs/topics/match.md` still says that there is no pattern for a type, which T9 changes.

### From T8 and T9

- `bag3l --doc-get is` finds no page, as for `for` and `try`: it takes keys, and no
  keywords (`specs/doc_cli.md` section 5). It suggests `overview` and `Type`, which are
  also the first results of `--doc-search is`.
- `var _ is T` is not the pattern `T`, as design 5.2 said: the pattern also matches the
  type `T` itself.
- `type Iterator` of `global.stubgen` stays: it is what the parameter of `next` is
  called, and a program cannot name it. The type is `Iter`.
- "Tests" in `CLAUDE.md` says that `TestEveryBuiltinHasAnExample` covers the functions and
  the constants. It covers the types as well.
- Messages about the fields of an error give the name of a Go type, as they did before:
  `RuntimeError does not have field type`.
- Older than this project, and left: `io.err()` cannot be called (`cannot call "Writer"`),
  though its documentation says that it works as `io.out` does, and `it()` on an iterator
  of a builtin that has no more values is the fault `external function was expected to
  return at least 1 values`.
