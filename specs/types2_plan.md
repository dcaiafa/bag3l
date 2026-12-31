# Tasks: traits, and the types of a program

## Goal

What can be done with a value becomes a property of its type: a type has a table of
optional functions, its traits, and the runtime calls them. Then a program creates
types of its own with the same mechanism, `Type("Vec", {add: ..., str: ...})`.

The design is `specs/types.md`; "design 11.4" below is its section 11.4. Its section 2
lists the decisions that are settled (D1 to D21): do not reopen them. Step 1 of design
14.2, the variables of a package, is done (commit `d92fc21`). This plan is steps 2 to 4.

Out of scope: everything in design 12.6, and a `type` statement.

This plan is for a `go-tech-lead` agent, which gives each task to a `go-dev-junior`.

## Context

The code as it is at `d92fc21`:

- `internal/vm/value.go`: the interface `Value` (`String`, `Type`, `Traits`), the bitset
  `Traits` with the only flag `TraitEq`, the Go interfaces `Operable`,
  `FallbackEvaluator`, `Callable` and `Indexable`, and the function `EvalOp`.
  `Iterable` is in `iterator.go` and `Readable` in `reader.go`.
- `internal/vm/type.go`: `Type`. A capability (`CallableType`, ...) has a
  `test func(Value) bool` that asserts a Go interface.
- `internal/vm/vm.go`: `call`, `callExtFn`, `iterNext`, and the opcodes `OpEvalBinOp`,
  `OpUnaryMinus`, `OpLoadIndex`, `OpStoreIndex`, `OpSlice` and `OpMakeIter`.
- `internal/vm/object.go` has `Map` and `mapFormatter`, which writes the text of lists
  and maps.
- `internal/stub/analysis/analysis.go` generates the argument checks of the builtins: a
  type switch in which `Callable`, `Writer`, `Iter` and `Reader` are Go interfaces.
- The types of the library that need traits: `file.File`, `buf.Buffer`,
  `exec.Process`, `time.Time`, `time.Duration`. `time.Location` and `accum.Accum` have
  none.

None of this has been prototyped. What was checked is the reading of the code, that
running code of a program in the middle of an instruction has a precedent
(`OpArrayExpandElemNoPop` already resumes generators), and that the speed gate below
runs on this machine.

## Design: what `specs/types.md` leaves open

These complete design 11 to 13. Give a junior the ones that its task names, whole.

### P1. The table

```go
// internal/vm/traits.go: the struct of design 13.1, and
func (t *Type) SetTraits(tr Traits) // panics when it is called twice
func (t *Type) Traits() Traits      // a copy, for other packages; vm reads t.traits
func IsCallable(v Value) bool       // Call != nil
func IsIterable(v Value) bool       // Iterate != nil
func IsReadable(v Value) bool       // Reader != nil
func IsWritable(v Value) bool       // Writer != nil
func IsIndexable(v Value) bool      // Index != nil
```

- `Type` holds the struct by value, in a field `traits`, and a `bool` that says whether
  it was set.
- **All five functions are false for nil.** Today `IsIterable(nil)` and
  `IsReadable(nil)` are true, and nothing calls them.
- The function of a builtin type must work with a nil `*VM`, unless it calls code of the
  program: tests and the debugger pass nil.
- `Str` is nil for a type whose text is `String()`. Only `List` and `Map`, whose text
  has that of their elements, and the types of a program with a `str` set it.
- `(*Type).CanBeCalled` stays. It says whether a call of a type can succeed, which the
  debugger uses for breakpoints, and it is no longer what `is Callable` tests.

### P2. Operators

`EvalOp` becomes a method of `*VM`, and does this, in this order:

1. `OpMatch`, `OpIs` and what is above them, as today.
2. The fast path: a Go type switch for two `Int`, two `Float`, two `Str` or two `Bool`.
   It calls the same function as the table (`evalInts`, `evalFloats`, `evalStrs`,
   `evalBools`). An `ErrOperationNotSupported` from it is not returned: it goes on.
3. A unary minus: the `Op` of the type of the operand, with a nil right.
4. `OpNE` becomes `OpEq`, and the result is negated. No `Op` ever sees `OpNE`.
5. If neither operand is nil: the `Op` of the type of the left one, and then, if that
   refuses the operands and the types are not the same, that of the right one. Both get
   `(left, right)` as they are written.
6. `OpEq` is `left == right`, the identity of Go. Any other operator is the fault.

**An `Op` refuses when its error is `ErrOperationNotSupported` itself, compared with
`==`, and never with `errors.Is`.** The `add` of a program can fail with a fault that
wraps it, from an operator of its own body, and that must leave as it is.

The faults are plain errors that wrap the sentinel, because tests look for it with
`errors.Is`:

```go
fmt.Errorf("%w between %v and %v", ErrOperationNotSupported, TypeName(l), TypeName(r))
fmt.Errorf("%w for %v", ErrOperationNotSupported, TypeName(v)) // unary minus
```

The errors "invalid operation between time.Time and ...", "Bool does not support this
operation" and the "argument does not support operation" of `mod` go away: the operand
is refused, and `EvalOp` writes the fault.

`Int` and `Float` share one function, `evalNumbers`: two `Int` give `evalInts`, an `Int`
and a `Float` give `evalFloats`, in either order, and anything else is refused, also for
`==`. A `Duration` takes, on either side, what `EvalOp` and `FallbackEvalOp` take today,
and a zero `Int` for `==` too, which is new on both sides (P10).

### P3. Text

`(m *VM) ToText(v Value) (string, error)`: `<nil>` for nil, `Str` of the type if it is
set, and `v.String()` otherwise. `mapFormatter` gets the function that writes an element
(`ToText`, or `ToString` for `String()`) and keeps the first error. `String()` never
runs code of the program.

### P4. Index, assignment and slice

```go
func (m *VM) Index(v, key Value, optional bool) (Value, error)
func (m *VM) SetIndex(v, key, value Value) error
func (m *VM) Slice(v, begin, end Value) (Value, error)
```

- `Index` has the texts of today: `cannot index nil value` (nil if `optional`),
  `type T is not indexable`, `cannot index value with key %q`. For `optional`, if the
  type has `Has`, it is called first, and false gives nil.
- `SetIndex` of a type that has `Index` and no `SetIndex` is the fault `T is read-only`,
  with the type of the value. So `"abc"[0] = 1` is `Str is read-only`, where today it is
  `cannot modify Str`, and `Int.x = 1` is `Type is read-only`, where today it is `Int is
  read-only`. With neither, it is `type T is not indexable`.
- `Slice` keeps `cannot slice "T"`. An omitted end is nil, which `List` and `Str` take
  as their length. An omitted begin is 0, and a begin of nil is still a fault.

### P5. Writers

- `vm.CallWriter(m, w, args)` replaces `core.CallWriter`, and `vm.CloseReader` has the
  body of `core.CloseReader`, which calls it.
- `CallWriter` makes the reader with `MakeReader`. A value that is not readable is
  `ErrWriterCallUsage`. An error of `MakeReader` for a value that is readable is
  returned as it is: a program's `reader` raised it.
- The call of every value of type `Writer`, and of `io.ReadWriter`, closes the reader
  that it is given. Today those that `io.from_crlf` makes do not. A `file.File` still
  does not, since it has a function of its own.

### P6. The callee of a native frame is a `vm.Value`

A value of a program's type can be called, and it implements no interface for that. So
`frame.extFn`, `FrameCrumb.extFn`, `BlockedIn`, `Native` and the parameter of
`Debugger.OnNativeCall` are `vm.Value`, and so is every native parameter that is
declared `Callable`. A nil value there means what a nil `Callable` meant.

### P7. An error of a trait function is never swallowed

Some natives turn any error of `MakeIterator` or `Index` into another result. That was
right when only the type of the value could make them fail. They now ask first
(`IsIterable`, `IsReadable`), and return an error of the function unchanged:
`flatten` (a leaf), `discard`, `has` and `CallWriter`. `core.PathExpr` is the one that
needs a rule: see T12.

### P8. Code of the program can run in the middle of a native

A function that goes over a `Map` with `ForEach` and can call a trait function must go
over a copy of its entries: deleting the entry that `ForEach` is at breaks its walk.
That is `ToText`, `deep_equal` and `json.encode`. Lists are read by index, with `Len()`
asked again for each element. All the arguments of a `print` are made into text before
anything is written.

### P9. `discard`

`discard(v)` takes an `Iterable` first and then what is readable (design 12.4). So
`discard("abc")` is accepted, where it is a fault today.

### P10. The visible changes, in one list

Those of design 14.1, and `discard("abc")` (P9), `io.from_crlf(w)(r)` closes `r` (P5),
`l[1:nil]` is `l[1:]` (P4), and the texts of P2 and P4. Anything else that a test shows
is a mistake.

One addition, which the user approved after T3: for the zero duration `d`, `d == 0` is true
too. Design 14.1 takes for granted that it is true today, and it is false: for `==`,
`Duration.EvalOp` compares `d == operand`, the identity of Go, and not the two lengths. So
`d == 0` and `0 == d` go from false to true, `!=` follows, and the zero duration matches the
pattern `0`. A comparison with any other `Int` stays false.

## How to run this

| Wave | Tasks | What it does |
| --- | --- | --- |
| 1 | T1, T2, T3, in parallel | The bitset goes; the tests stop calling iterators; the operators are written down as they are |
| 2 | T4, T5, in parallel | The tables of the types of `vm`, which nothing reads yet; the callee is a `Value` |
| 3 | T6 | The tables of the types of the library, and `io.ReadWriter` |
| 4 | T7 | The VM reads the tables |
| gate A | the tech lead | Review, and speed |
| 5 | T8, T9, in parallel | stubgen and the natives read the tables |
| 6 | T10 | The old interfaces go |
| gate B | the tech lead | Speed |
| 7 | T11 | `Type(name, traits)` and `unwrap` |
| 8 | T12, T13, T14, in parallel | The builtins with those types, the debugger, the documentation |

**The order is additive first.** Until T10 the old interfaces are still there and still
implemented. A junior who finds one that "should be gone" before T10 leaves it.

**Before starting**, this file must be committed: the working tree has to be clean.

**Branches.** The integration branch is `types2`. The user wants the upstream of every
branch to be `origin/main`: run `git branch --set-upstream-to=origin/main
task/<slug>` after creating one. `git branch -d` then compares with the upstream and
refuses, so delete a merged branch with `-D`, after `git branch --merged` has listed it.
Remove worktrees with `git worktree remove`, and never with `rm`.

**Tests.** A junior runs the packages that its task names, with and without `-tags
bag3ldebug`. After each merge the tech lead runs `go vet ./...` and what `make test`
runs: `go test ./...` and `go test -tags bag3ldebug ./...`, at the same time, when no
junior is running. Judge a run by its `FAIL` and `ok` lines: passing tests print errors.
Golden files are rewritten with `-update`. Read the diff before committing.

**The examples of the documentation are tests** (`go test ./internal/doc`). The task
that changes what an example prints changes the example. The text around it is T14's.

**Rules for every junior**, to put in each prompt:

- Invoke the `go-language` skill first. Two of its rules matter here: never
  `if x := f(); cond {`, and a lowercase method or field is used only by its own type.
- Comments are complete sentences that say why. They do not enumerate steps, and do not
  mention this plan, its tasks or its P numbers. Doc comments say what a thing does, and
  not who calls it.
- Never edit `*.stubgen.go` or `*.gen.go`: `go generate ./lib/<pkg>/` makes the first. A
  generator that fails leaves its output empty: restore it with `git checkout`.
- Commit with the `git-commit` skill, adding the files that the task creates. Push
  nothing. Delete files with `git rm` and a literal path.
- On macOS, `git grep -E` has no `\b`: use `git grep -P`. Quote globs, for zsh.
- Stop and report, instead of improvising, when a text or a result of the task cannot be
  had, or a file outside its list has to change. An example of the documentation whose
  output the task changes is the exception: change it, and say so in the report.

### Gate A, after T7

Have a fresh agent review the merged code against design 11 and 13 and P1 to P8. It
gets the code and those sections, and not what the juniors reported. It looks for:

- `errors.Is(err, ErrOperationNotSupported)` anywhere in `EvalOp` (P2);
- an `Op` that answers false to `==` for an operand that it does not take;
- a slice of `m.co.stack` that is written after a call that can run code of the program
  (`Reserve` replaces the stack);
- an error of `MakeIterator`, `MakeReader` or `Index` that is dropped (P7);
- a type of `vm` or `lib` whose values had a Go interface and whose table lacks the
  function, or the reverse.

### The speed gate, in A and B

The base is `d92fc21`, in a detached worktree outside the repository. With nothing else
running, build five layouts of the base and five of the branch:

```sh
go build -ldflags=-randlayout=1 -o <dir>/base-1 ./cmd/bag3l    # and 2, 3, 4, 5
BAG3L=<dir>/base-1 RUNS=5 ./bench/run.sh                       # from the main checkout
```

Alternate base and branch. For each program compare the medians, over the five layouts,
of the `min` column. `ops` is the program of T3, and takes the path of the table.

A program that is more than 3% slower is fixed before the next wave: profile it with
`bag3l -p cpu.prof`, and look first at an allocation, a call that no longer inlines, or
a copy of the `Traits` struct on a hot path. After two attempts that do not fix it, stop
and report the numbers. Write the table of results in "Notes from the tasks".

## Tasks

### Wave 1

#### T1. Remove the bitset `Traits`

- **Status:** `[x] done`: `aa059de`, merged in `a558d6e`
- **Depends on:** none
- **Files:** `internal/vm/{bool,closure,float,fn,int,iterator,list,native_fn,object,reader,regex,runtime_error,string,type,value,type_test}.go`;
  `lib/accum/accum.go`, `lib/core/core.go`, `lib/core/read_string_test.go`,
  `lib/encoding/json/json_test.go`, `lib/exec/exec.go`, `lib/file/file.go`,
  `lib/global/stream.go`, `lib/global/take.go`, `lib/io/crlf.go`, `lib/io/io.go`,
  `lib/time/time.go`; `internal/stub/stubtest/stubtest.go`;
  `internal/debugger/{data_bp_loc,engine_exit_test,values_test,variables_test}.go`;
  the comment on `stderrWriter` in `internal/debugger/dapserver/code_output.go`
- **Design refs:** none

**Context.** Every value of the VM has a method `Traits()` that returns a bitset with one
flag, `TraitEq`. It says that the value is an `Operable`, which a type assertion says
too. A later task gives the name `Traits` to another type, so the bitset goes first.

**Implement.**

1. In `value.go`, remove the type `Traits`, `TraitNone` and `TraitEq`, and `Traits()`
   from the interface `Value`.
2. In `EvalOp`, replace `operand1.Traits()&TraitEq != 0` with an assertion to
   `Operable`, made before the `if`. `operand1` can be nil, and the assertion is then
   false.
3. In `sameOther` (`data_bp_loc.go`), the assertion to `vm.Operable` is the whole test.
4. Remove every method `Traits()`: `git grep -n 'Traits()'` finds them. Remove the
   mentions of the bitset in comments ("no traits" in the comments of `Type`, `Accum`
   and `Token` included).

**Constraints.** No behavior changes. Do not touch `specs/` or `docs/`.

**Done when.** `git grep -nP 'TraitEq|TraitNone|Traits\(\)' -- '*.go'` finds nothing, and
`go vet ./...` and all the tests pass, with and without `-tags bag3ldebug`.

#### T2. The tests take values from an iterator with `next`

- **Status:** `[x] done`: `32c1b20`, merged in `25cc89a`
- **Depends on:** none
- **Files:** `tests/iter_test.go`, `tests/debugger_inspect_test.go`,
  `tests/debugger_native_call_test.go`, `internal/debugger/gen_test.go`, and any other
  `*_test.go` that step 1 finds, except `internal/debugger/{engine_exit,values,variables}_test.go`
- **Design refs:** Design 11.3, the paragraph on `it()`

**Context.** Calling an iterator, `it()`, gives its next value today, and false at the
end. It will be a fault. `next(it)` gives the values and then a Bool that says whether
there was one: `var v, ok = next(it)`. Called for one value, as in `print(next(it))`, it
gives only that Bool. In Bag3l, `it()` in a test is often a call of a generator
function, `func it() { yield 1 }`, which makes the iterator and stays as it is.

**Implement.**

1. Find the tests. In `VM.call` (`internal/vm/vm.go`), replace the bodies of `case
   *NativeIterator` and `case *ILIterator` with `return fmt.Errorf("cannot call %q",
   TypeName(callable))`, run `go test ./...`, note what fails, and restore the file with
   `git checkout internal/vm/vm.go`. That edit is not committed.
2. Rewrite each of them with `next`, keeping what it tests.
   - `TestIterDirectCall`: the same generators through `next`, printing the values and
     the Bool, with two calls after the end. Rename it `TestIterNext`.
   - The cases in which a generator advances itself still give `ErrIteratorRunning`.
   - In the debugger tests, a generator that `next` resumes has the frame of the native
     `next` below it, which one that was called did not have. Where a test is about
     having no native frame there, remove it, with its comment.
   - `"native iterator called as a value"` in `debugger_native_call_test.go` is about
     the call itself: remove the case, and its mentions in the comments.
3. Repeat step 1, to see that nothing fails, and restore the file again.

**Constraints.** No Go code outside the tests changes.

**Done when.** With the edit of step 1 all the tests pass, and without it too. `git diff`
has only `*_test.go` files.

#### T3. Write down what the operators do, and time them

- **Status:** `[x] done`: `d75aed5`, merged in `3e11807`
- **Depends on:** none
- **Files:** create `tests/operators_test.go`, `bench/ops.b3`
- **Design refs:** Design 11.4

**Context.** The evaluation of operators is about to be rewritten. This test records
what each operator does today for every pair of builtin types, so that a change shows.

**Implement.**

1. `TestOperatorsBetweenTypes` in package `tests`. The operands, by name: `nil`,
   `true`, `2`, `0`, `1.5`, `"a"`, `[1]`, `{k: 1}`, a regex, a function, `Int`,
   `range(2)`, `time.SECOND`, `0 * time.SECOND`, `time.from_unix(0)` in UTC (see
   `lib/time/time.stubgen` for its arguments), `buf.Buffer()`. The operators: `+ - * /
   < <= > >= == !=` and `mod(a, b)`; and `-a` for each operand.
2. The table lists the combinations that give a value, with its text. Every other one
   must be a fault: the test runs all of them, and requires that those that are not in
   the table fail. For `==` and `!=`, which never fail, the table lists only the pairs of
   two different operands that are equal (`==` is true), and the test requires false for
   the others. An operand compared with itself is held in one variable.
3. A fault ends the program, so each combination that fails needs a program of its own.
   Those that give a value can share one program, which prints a line for each. Use the
   helper `run` of `tests/util_test.go`, and parallel subtests.
4. Two pairs are known to be wrong and will change: `0 == d` and `d == 0` are both false
   for the zero duration `d`, and both will be true. The table lists the pairs that are
   equal, so neither is in it: a comment where they will go says so.
5. Check only that a fault is one (`vm.IsFault`), and not its text.
6. `bench/ops.b3`: a loop that adds, subtracts and compares `time.Duration` values,
   about 2 seconds long on this machine, with a comment like those of the other programs
   of `bench/`. As a start, one million iterations of `total = total + step` and one
   comparison take 0.16 s.

**Constraints.** No code outside these two files changes.

**Done when.** `go test ./tests -run TestOperatorsBetweenTypes` passes, with and
without `-tags bag3ldebug`, and `RUNS=2 ./bench/run.sh` lists `ops`.

### Wave 2

#### T4. `vm.Traits`, and the tables of the types of `vm`

- **Status:** `[x] done`: `98670a1`, merged in `13312d7`
- **Depends on:** T1
- **Files:** create `internal/vm/traits.go`, `internal/vm/traits_builtin.go`,
  `internal/vm/traits_test.go`; modify `internal/vm/{type,int,float,bool,string,list,iterator,reader,writer,runtime_error}.go`,
  `internal/ast/slice_expr.go`, `lib/core/core.go`, `tests/array_test.go`,
  `tests/string_test.go`, `tests/testdata/disasm.golden`
- **Design refs:** Design 11.2, 13.1; P1, P2 (the last two paragraphs), P4 (nil as the
  end of a slice), P5

**Context.** This task gives every type of `internal/vm` its table. Nothing reads the
tables yet, but for the tests, so no behavior changes except that of a slice whose end
is nil.

**Implement.**

1. `traits.go`: the struct `Traits` of design 13.1 with its comment, and the functions
   of P1. Remove the `IsIterable` of `iterator.go` and the `IsReadable` of `reader.go`,
   which nothing calls.
2. `evalInts`, `evalFloats`, `evalStrs` and `evalBools`, each `func(op Op, l, r T)
   (Value, error)`, from the bodies of the methods `EvalOp`, which now call them.
   `evalInts` handles `OpNE` too, and so do the other three. An operator that a type
   does not have is `ErrOperationNotSupported`, for `Bool` as well.
3. `traits_builtin.go`: one `init` that calls `SetTraits` for each type:

   | Type | Functions |
   | --- | --- |
   | `IntType`, `FloatType` | `Op`: `evalNumbers` (P2) |
   | `BoolType` | `Op`: two `Bool`, `==` only |
   | `StrType` | `Op`: two `Str`; `Index`, `Slice`, `Len`, `Reader` |
   | `ListType` | `Str`, `Index`, `SetIndex`, `Slice`, `Len`, `Iterate` |
   | `MapType` | `Str`, `Index`, `SetIndex`, `Len`, `Has`, `Iterate` |
   | `FuncType` | `Call`: `m.Call(v, args, nRet)` |
   | `TypeType` | `Index`, and `Call`: `(*Type).Call` |
   | `IterType` | `Iterate`: the value itself; `Close`: `IterClose` |
   | `ReaderType` | `Reader`: the value itself, `IsReader`; `Close` |
   | `WriterType` | `Writer`: the value itself; `Call`: `CallWriter`; `Close` |
   | `RootErrorType`, `faultType` | `Index` |

   The functions call the methods that the Go types have (`Index`, `Slice`, `Len`,
   `MakeIterator`, `MakeReader`, ...). `Str` of `List` and `Map` is `String()` for now.
   `Close` of `ReaderType` and `WriterType` closes a value that is an `io.Closer`,
   ignoring `os.ErrClosed`, and does nothing for another.
   `NilType`, `RegexType`, `IterableType`, `CallableType` and `refType` have no table.
4. `NewErrorType` gives the new type the table of the errors. It gets it from a
   function, `errorTraits() Traits`, and not from a package variable: `RootErrorType` is
   a package variable that the methods of an error refer to, and a variable could be an
   initialization cycle.
5. `writer.go`: `CallWriter` and `ErrWriterCallUsage` (P5), and `MakeWriter(m *VM, v
   Value) (Writer, error)`, whose fault is `type "T" is not writable` with a new
   sentinel `ErrIsNotWritable`, like `MakeReader`'s. `reader.go`: `CloseReader`. In
   `core.go`, `CallWriter` and `CloseReader` call them, and `ErrWriterCallUsage` is the
   same variable.
6. `List.Slice` and `String.Slice` take a nil end as the length. `SliceExpr` emits
   `OpNil` for an omitted end. The golden of the disassembly changes in those
   instructions only.

**Constraints.** Do not touch `internal/vm/{vm,debug,inspect}.go`, which T5 changes at
the same time. `EvalOp`, `Type.Is`, `MakeIterator` and `MakeReader` do not read the
tables yet.

**Done when.** `traits_test.go` checks: that `SetTraits` panics the second time; that
the five functions are false for nil; the functions that each type of the table above
has, and that it has no others; `Op` of `Int` and `Float` for each pair of them, and
that every `Op` refuses, for `==` too, an operand of another type; that an error type
made with `NewErrorType` has `Index`. Tests in `tests/` check `l[1:nil]`, `s[1:nil]`,
and a begin of nil, which is a fault. All the tests pass, with and without `-tags
bag3ldebug`.

#### T5. The callee of a native frame is a `vm.Value`

- **Status:** `[x] done`: `49edc7b`, merged in `7abd51e`
- **Depends on:** T1, T2
- **Files:** `internal/vm/{vm,debug,inspect}.go`;
  `internal/debugger/{engine_hooks,frames_names,index,index_func,native_bp}.go` and the
  tests of that package that use them; `tests/debugger_*_test.go`
- **Design refs:** P6

**Context.** The frame of a native call keeps what was called, `extFn`, as a
`vm.Callable`, a Go interface, and the debugger reads it. Soon a value that does not
implement it can be called.

**Implement.** Change the type `Callable` to `Value` in: `frame.extFn`,
`FrameCrumb.extFn`, the parameter of `callNativeCallHook`, `Debugger.OnNativeCall`, and
the fields `BlockedIn` and `Native` in `inspect.go`; in the debugger, `NativeName`,
`indexSymbol.Native`, `FuncRef.Native`, `nativeSites`, `hashable`, `NativeCallee`,
`NativeLookup` and both `onNativeCall`. Adapt the implementations of `OnNativeCall` in
the tests. The parameter of `callExtFn` stays a `Callable` for now, as does the `case
vm.Callable` of `newIndexSymbol`. Adjust the comments that say "a Callable".

**Constraints.** No behavior changes. No other file of `internal/vm`: T4 changes them at
the same time.

**Done when.** The tests of `internal/vm`, `internal/debugger/...` and `tests/...` pass,
with and without `-tags bag3ldebug`, and `go vet ./...` is clean.

### Wave 3

#### T6. The tables of the types of the library, and `io.ReadWriter`

- **Status:** `[x] done`: `c13d58a`, merged in `4d825d8`
- **Depends on:** T4
- **Files:** `lib/file/file.go`, `lib/buf/buf.go`, `lib/exec/exec.go`,
  `lib/time/time.go`, `lib/io/{crlf,crlf_test}.go`, `lib/io/io.stubgen` and its
  generated file, create `lib/traits_test.go`; `tests/types_test.go`
- **Design refs:** Design 11.2, 11.3 (`io.from_crlf`); P1, P2 (`Duration`), P5

**Context.** `vm.Type` has a table of functions, `vm.Traits`, that `SetTraits` sets from
an `init`. The types of `vm` have theirs (`internal/vm/traits_builtin.go`). This task
adds those of the library. Nothing reads them yet, but for the tests.

**Implement.**

1. In an `init` of each package:

   | Type | Functions |
   | --- | --- |
   | `file.File` | `Call`: the method of today, which does not close the reader; `Reader`, `IsReader`, `Writer`, `Close` |
   | `buf.Buffer` | `Call`: `vm.CallWriter` on the inner `*bytes.Buffer`; `Len`, `Reader`, `IsReader`, `Writer` |
   | `exec.Process` | `Reader`, `IsReader`, `Close` |
   | `time.Time` | `Op` |
   | `time.Duration` | `Op` |

   `Close` ignores `os.ErrClosed`, as `close0` of `lib/global/close.go` does. A
   `buf.Buffer` has no `Close`: `close(b)` is a fault, as today.
2. `Op` of `Time` and of `Duration` get `(left, right)`, of which either can be the one
   of the type. An operand that they do not take is `vm.ErrOperationNotSupported`, for
   `==` too. `Duration` takes `n * d`, and a zero `Int` on either side for the operators
   that take it today and for `==`, which does not (P10). `mod(0, d)` is refused, as
   today. The methods `EvalOp` and `FallbackEvalOp` keep their results, `d == 0` being
   false among them, and share code with the functions where that is simple.
3. `io.ReadWriter`: rename `fromCRLFReaderWriter` to `ReadWriter`, declare `type
   ReadWriter *ReadWriter` in `io.stubgen`, and run `go generate ./lib/io/`. Its `Type()`
   is `ReadWriterType`. Its table: `Call` with `vm.CallWriter`, `Reader`, `IsReader`,
   `Writer`, `Close`. It has no constructor. Its doc comment has a summary, says that
   `io.from_crlf` makes it of a value that can be read and written, and has an example.
   The comments of the two overloads of `from_crlf` that say what a reader and writer
   gives name it.
4. `tests/types_test.go`: `io.ReadWriter` joins the list of types, and the row "from_crlf
   of a reader and writer" has it as its type, with `io.ReadWriter`, `Reader`, `Writer`
   and `Callable`. `TestFromCRLFDirections` changes in the same way.
5. `lib/traits_test.go`, package `lib_test`: for each type of the table above, and
   `accum.Accum` and `time.Location`, the functions that it has, and that it has no
   others.

**Constraints.** Do not remove the methods that implement the old interfaces.

**Done when.** `go test ./lib/... ./tests ./internal/doc` passes, with and without
`-tags bag3ldebug`. Tests of `Op` in `lib/time` cover each operator with the duration on
the left and on the right, a zero on each side, and an operand of another type.

### Wave 4

#### T7. The VM reads the tables

- **Status:** `[x] done`: `ae58d76`, merged in `8c9a284`
- **Depends on:** T3, T5, T6
- **Files:** `internal/vm/{value,type,vm,iterator,reader,object,traits_builtin}.go` and
  the tests of the package; `lib/core/eval_cmp_op.go`,
  `lib/global/{deep_equal,sort,stat,sum,mod}.go` and their tests;
  `tests/{types,iter,operators,match}_test.go`; `docs/types/Callable.md` (its examples)
- **Design refs:** Design 11 whole, 13.1, 13.2; P1 to P4, P6

**Context.** Every builtin type has its table (`Type.traits`). The interpreter still
asserts Go interfaces (`Operable`, `Indexable`, `Callable`, `Iterable`, `Readable`). This
task makes it use the tables. The interfaces and their methods stay: a later task
removes them, so Go code that is not in the list above still compiles.

**Implement.**

1. `EvalOp` becomes the method of P2, and `evalMatch` a method that calls it. The
   package function goes. Its callers pass their VM: `core.EvalCmpOp(m, op, a, b)`,
   and `deep_equal`, `sort`, `stat` and `sum`. `mod0` is `m.EvalOp(vm.OpMod, a, b)`, and
   its two tests of the text expect `operation not supported between Nil and Int` and
   `... between List and Int`. `deep_equal` still drops the errors of `==`, which T9
   changes. Tests that have no VM can use a nil one: `var m *vm.VM`.
2. `ToText` (P3), with the formatter of lists and maps. `Str` of `ListType` and
   `MapType` uses it. Over a map, the formatter that runs code of the program goes over
   a copy of the entries (P8).
3. `Index`, `SetIndex` and `Slice` (P4), each with a fast path for `*List` and `*Map`
   first. `OpLoadIndex`, `OpStoreIndex` and `OpSlice` call them.
4. `call`: the cases `*Closure`, `*Fn` and `*NativeFn`, then nil, then the `Call` of the
   type, through `callExtFn`, and `cannot call "T"` when there is none. The cases of
   `*ILIterator` and `*NativeIterator` go. `callExtFn` takes the callee as a `Value`,
   and calls the function of a `*NativeFn` directly, without the table. `iterNext`
   does not change.
5. `MakeIterator`, `MakeReader` and `OpMakeIter` use `Iterate` and `Reader`, with their
   texts of today, and return the error of the function unchanged. Nil gives an empty
   iterator and an empty reader. `CloseValue(v)`: `Close`, or the fault `T is not
   closeable`.
6. A capability tests a type: `test func(*Type) bool`, which looks at the traits
   (design 11.3). `Iter` has no test beyond the identity of the type. `CanBeCalled` does
   not change, but for its comment.

**Constraints.** In `OpEvalBinOp`, `OpUnaryMinus`, `OpLoadIndex` and `OpStoreIndex`, `sp`
is not moved until the function has returned, so that the operands stay on the stack.
Write results through `m.co.stack` after the call, and never through a slice that was
taken before it.

**Done when.**

- `tests/operators_test.go` passes with two rows added, at the comment that says where:
  `0 == d` and `d == 0` are true for the zero duration (P10). A new case in
  `tests/match_test.go` matches it with the pattern `0`.
- `tests/types_test.go` passes with one change: a type that cannot be called is
  `Callable`. A new test takes the values of its rows that have the same type, and
  checks that they have the same capabilities.
- New tests: `it()` is the fault `cannot call "Iter"`, for a generator and for `range`;
  the fast path of `EvalOp` gives what the table gives, for each operator and each of the
  four types; `"abc"[0] = 1` is `Str is read-only`, and `error.IO().message = 1` is
  `error.IO is read-only`; `-"a"` and `-nil` are the faults of P2.
- All the tests pass, with and without `-tags bag3ldebug`. No other expected output
  changed, but for the texts of P2 and P4. Report each one that did.

Then the tech lead runs **gate A**.

### Wave 5

#### T8. stubgen asks the type of the value

- **Status:** `[x] done`: `c77fe71`, merged in `88fc2f7`
- **Depends on:** T7
- **Files:** `internal/stub/**`; every `*.stubgen.go` of `lib/`;
  `lib/accum/{accum,pick}.go` and its tests, `lib/co/start.go`, `lib/maps/maps.go`,
  `lib/str/str.go`, `lib/global/{do,filter,map,mapreduce,reduce,skip_until,skip_while,take_until,take_while}.go`
- **Design refs:** Design 13.4, and the last item of 12.4; P1, P6

**Context.** For each builtin, stubgen generates a wrapper that picks the overload with a
type switch over the arguments. `Callable`, `Writer`, `Iter` and `Reader` are cases on Go
interfaces, which a value of a program's type never satisfies. They become questions to
the type of the value: `vm.IsCallable`, `vm.IsWritable`, `vm.IsIterable`,
`vm.IsReadable`. The generator is `emitFunc` in `internal/stub/analysis/analysis.go`.

**Implement.**

1. The *wide* types are `Callable`, `Writer`, `Iter` and `Reader`. The order of the
   overloads of an argument is: the other types, by name; `Callable`; `Writer`; `Iter`;
   `Reader`; `Any` (`typeRank`).
2. An argument with no wide type generates what it does today. One with a wide type
   generates this, where the first switch has the types that are not wide, and is left
   out when there are none:

   ```go
   switch _a0 := args[0].(type) {
   case *Token:
       // as today
   default:
       switch {
       case _p2.IsIterable(_a0):          // Iter
       case _a0 == nil || _p2.IsReadable(_a0): // Reader?
       case _a0 != nil:                   // Any. For Any? it is: default:
       default:
           return nil, _p1.InvalidArg(args, 0)
       }
   }
   ```

   Without the first switch, `_a0 := args[0]` comes before the second. No `default` with
   `InvalidArg` follows an `Any?`.
3. A `Callable` parameter, and a `Callable` result, is a `vm.Value` in Go. Change the
   signatures and the fields of the natives in the list above, `accum.Start` and
   `newReducer` included. A parameter with the default `nil` (`maps.make`) is a nil
   `vm.Value`. In `mapreduce.go`, the reducers are tested with `vm.IsCallable`, and a map
   of reducers is still tested after a callable.
4. A wide argument is converted after the overload is chosen, from left to right, with
   `vm.MakeIterator`, `vm.MakeReader` and `vm.MakeWriter`, whose error the wrapper
   returns as it is. For a nilable one, nil stays a nil Go value.
5. The conversions apply to a variadic parameter of a wide type too, with the same
   test for each element. A struct field of a wide type is not supported today, and
   becomes an error of the generator that says so.
6. `stub.MustMakeIter` and `stub.MustMakeReader` go. `IterOrEmpty` and `ReaderOrEmpty`
   stay, and do what they did.
7. `str.join` writes its elements with `m.ToText`.
8. `Iterator`, which `global.stubgen` and `intrinsic.stubgen` declare for the Go type,
   is an ordinary type and does not change: nothing but an iterator is one.
9. Run `go generate ./...`. Update `internal/stub/README.md` and
   `internal/stub/stubgen/README.md`: the table of the types, how each arrives, the order
   of the overloads, and the example of the generated code.

**Constraints.** The other files of `lib/global` belong to T9, which runs at the same
time.

**Done when.** `go generate ./...` changes nothing the second time. `stubtest` gets
declarations with each wide type, a nilable one, a variadic one, and one function
overloaded on `Token`, `Callable`, `Writer`, `Iter`, `Reader` and `Any?`; its tests call
them with values of types that have several traits, and check which overload runs, and
that an error of `Iterate` and of `Reader` is returned unchanged. All the tests pass,
with and without `-tags bag3ldebug`.

#### T9. The natives go through the tables

- **Status:** `[x] done`: `279722b`, merged in `fef9143`
- **Depends on:** T7
- **Files:** `lib/global/{print,print_table,stream,convert,deep_equal,has,len,close,discard,flatten,sort}.go`
  and their tests; `lib/core/path_expr.go`; `lib/intrinsic/{concat,format}.go`;
  `lib/encoding/json/json.go` and its tests
- **Design refs:** Design 13.1 (its last paragraph), 12.4 (`str`); P3, P7, P8, P9

**Context.** These natives look at a value with a type assertion, or write it with
`String()`. They now use the functions of the VM: `ToText`, `Index`, `CloseValue`,
`MakeIterator`, `MakeReader`, and the traits of the type, `vm.TypeOf(v).Traits()`.

**Implement.**

1. Text: `print`, `print_iter`, `log` and `probe` (all through `valuesToInterface`,
   which now returns an error and keeps its cases for `Int`, `Float` and `Str`),
   `print_table`, `Str(v)`, `stream`, `$concat`, `$format`, and `json.encode` for a value
   that it does not know. `iterReader` and the JSON encoder need the VM. An error is
   returned as it is, and nothing is written by a `print` that fails.
2. `len`, `has` and `close` use `Len`, `Has` and `CloseValue`. The texts stay: `argument T
   does not have length`, `arg #1 T is not closeable`. `has` without the trait goes over
   the values as today; a value that is not iterable is the `InvalidArgErr` of today, and
   an error of `Iterate` is returned as it is.
3. `discard` (P9), and `flatten` (P7): an element that is nil still adds nothing, one
   that is not iterable is a leaf, and an error of `Iterate` leaves, after the iterator
   is closed as for the other errors there.
4. `deep_equal` returns the errors of `==`. `mapEqual` goes over a copy of the entries
   (P8), and so does the encoder of `json`.
5. `sort`: `less` is a `vm.Value`, tested with `vm.IsCallable`.
6. `PathExpr`: `fn` is a `vm.Value`, tested with `vm.IsCallable`, and before a string, as
   today. An index is `m.Index(v, key, true)` for a value that `vm.IsIndexable`, and nil
   for another. An error of it still gives nil here: T12 has the rule for the types of a
   program.

**Constraints.** The generated files, `mapreduce.go` and `lib/str` belong to T8, which
runs at the same time.

**Done when.** Go tests with a type made for them (`vm.NewType` and `SetTraits`) check,
for each function above, that it uses the trait, and that an error of it is returned
unchanged: `errors.Is` finds a sentinel. A test prints a list whose element's `Str`
deletes an entry of the map that is being written. `discard("abc")` works, and
`discard(123)` is a fault. All the tests pass, with and without `-tags bag3ldebug`.

### Wave 6

#### T10. Remove the old interfaces

- **Status:** `[x] done`: `220faa7`, merged in `5ac11c6`
- **Depends on:** T8, T9
- **Files:** `internal/vm/**`, `lib/**`, `internal/debugger/**`, `internal/btesting/testing.go`,
  `tests/**`
- **Design refs:** Design 13.1

**Context.** Nothing in the interpreter, in the generated code or in the natives uses
these any more. What is left is their declarations, their methods, and a few users.

**Implement.**

1. Remove `Operable`, `FallbackEvaluator`, `Callable`, `Indexable`, `Iterable` and
   `Readable`, and the assertions `var _ vm.Callable = ...`.
2. Remove the methods that existed only for them: `EvalOp` and `FallbackEvalOp`; `Call` of
   the writers of `lib/core`, `lib/io` and `internal/debugger/dapserver/code_output.go`;
   `SetIndex` of `String`, `Type`, `RuntimeError` and `File`; `MakeReader` of
   `emptyReaderImpl`; `core.CallWriter`. `List` and `Map` keep their methods, which Go
   code calls, and so do `Closure.Call`, `NativeFn.Call`, `Type.Call` and the methods
   `Index`. A method that only the table uses moves into its function.
3. In the debugger: `newIndexSymbol` tests `vm.IsCallable`, after its case for
   `*vm.Type`. `sameOther` calls the `Op` of the type of `a` with a nil VM and `OpEq`,
   and compares by identity when there is none or it refuses. `setListChild` and
   `setMapChild` do not change; an element of a string is refused with `Str is
   read-only`, and its test expects that text.
4. The values that the tests define register a table, where they had one of these
   methods. A test that calls a removed method calls the function of the VM instead
   (`m.SetIndex`, `m.EvalOp`, with a nil `*VM`), and expects the text of P4. The harnesses of `internal/btesting` and `tests/util_test.go` pass a
   `vm.Value` to `m.Call`.

**Constraints.** No behavior changes, but for that text.

**Done when.** `git grep -nP
'\b(Operable|FallbackEvaluator|FallbackEvalOp|Indexable|Readable)\b|vm\.Callable\b|vm\.Iterable\b|MustMake'
-- '*.go'` finds nothing but `vm.IsIndexable` and the like. `go vet ./...` and all the
tests pass, with and without `-tags bag3ldebug`.

Then the tech lead runs the speed gate (**gate B**).

### Wave 7

#### T11. The types of a program

- **Status:** `[x] done`: `565b591`, merged in `36a3c95`
- **Depends on:** T10
- **Files:** create `internal/vm/program_type.go`, `lib/global/unwrap.go`,
  `lib/global/unwrap_test.go`, `tests/program_types_test.go`; modify
  `lib/global/{type.go,type_test.go,global.stubgen,global.stubgen.go}`,
  `docs/types/Type.md` (only what the tests of `internal/doc` need)
- **Design refs:** Design 12.1 to 12.4, 13.3, D14 to D19; P2, P3

**Context.** A type has a table of Go functions, `vm.Traits`. A program now makes a type
from a map of its own functions, and the table of that type has Go functions that call
them. Nothing else in the VM knows that the type is different.

**Implement.**

1. `program_type.go`:

   ```go
   // Object is a value of a type that a program created.
   type Object struct { typ *Type; payload Value }

   func (o *Object) Type() *Type
   func (o *Object) String() string  // <geom.Vec>
   func (o *Object) Payload() Value

   func NewProgramType(name string, traits *Map) (*Type, error)
   ```

2. `NewProgramType` reads the map once. A nil map is a type with no traits. The faults:

   | Mistake | Text |
   | --- | --- |
   | an empty name | `Type: the name cannot be empty` |
   | a key that is not a `Str` | `Type: the name of a trait must be a Str, not Int` |
   | a key that is not in design 12.3, `writer` included | `Type: there is no trait "ad"` |
   | a value that is not a `Callable` | `Type: the trait "add" must be a Callable, not Int` |

3. Only the functions of the map are set in the table. Each calls that of the program
   with `m.Call` and the arguments of design 12.3, and returns its error unchanged. A
   result of another type is a plain error, `geom.Vec: "len" must return an Int, not
   Str`; for the names with a choice, `an Iter, a List or a Map` and `a Reader or a Str`.
   A negative `len` is `geom.Vec: "len" must not be negative, and it is -1`.
   `iterate` goes through `MakeIterator`, `reader` through `MakeReader`. `Index` always
   says that the key was found. `IsReader` is false.
4. `Op` is set when the map has any of the operators:
   - for `OpEq` and the comparisons, an operand of another type, or no `eq` or `cmp`, is
     `ErrOperationNotSupported`. For `OpEq`, a value and itself are equal, and `eq` is
     not called. `cmp` is called once, and its sign gives the result;
   - for the arithmetic operators, no function is `ErrOperationNotSupported`, and
     otherwise it is called with `(left, right)`;
   - `neg` is called with the value.
5. A call of the type, set with `SetConstructor`: `new(args...)`, for one result, which is
   the payload. Without `new` it takes exactly one argument, the payload: `geom.Vec takes
   one argument, its payload, and got 2`.
6. `global.stubgen`: ``func Type(name Str, traits Map? = `nil`) Type`` next to the other
   constructors, implemented as `Type0`, and `func unwrap(v Any) Any`, whose fault is
   `unwrap: Int was not created by a program`. Give `unwrap` a doc comment with a
   summary, the fault, and an example with a type that has `index`. Run `go generate
   ./lib/global/`.

**Constraints.** No change to the interpreter: if one seems to be needed, stop and
report. The text of the pages is T14's.

**Done when.** `tests/program_types_test.go` runs `geom.Vec` and `Stack` of design 12.1,
complete, with `runFiles`, and requires the output of the comments there. For each
function of design 12.3 it checks: the arguments that it gets; the type without it,
which is a fault, or the default for `str`, `eq` and `new`; a result of the wrong type;
an error that it throws, which a `try` around the operation catches with its type and
its data; a `sleep` in it, while another coroutine runs; and, for `str`, `eq`, `index`
and `add`, recursion without end, which is `vm.ErrStackOverflow`. It also checks:

- `2 * v` and `v * 2`; `v + w` for two types that both have `add`; an `add` that fails
  because of an operator in its own body, whose fault is that one and whose other
  operand is not asked;
- `v == 1`, `1 == v`, `v == nil`, and `v` in a `match` with patterns of other types,
  which call nothing;
- `v[k]?` with and without `has`; `f(v...)` in a call, which takes only a `List`, and
  `[v...]`;
- that changing the map of traits later changes nothing, that two types with one name
  are two types, and that a value is a key of a map by identity;
- the four faults of step 2.

All the tests pass, with and without `-tags bag3ldebug`.

The tech lead then has a fresh agent review this task against design 12, as in gate A.

### Wave 8

#### T12. The builtins with the types of a program

- **Status:** `[x] done`: `4083848`, merged in `b9ab1d8`
- **Depends on:** T11
- **Files:** `lib/core/path_expr.go`, create `lib/core/path_expr_test.go`,
  `tests/program_types_builtins_test.go`; the native whose bug a test finds
- **Design refs:** Design 12.4, D18, D19; P7, P8

**Implement.**

1. `PathExpr`: a missing member of a list or a map gives nil, and so does an error of the
   `Index` of a builtin type, as today. For a `*vm.Object`, `has` says that a key is
   missing, which gives nil, and an error of `index` is returned: it can be anything that
   the program raised.
2. The tests, in Bag3l, with types that have what each needs:
   - `take`, `skip` and `max` of a value with `iterate` and `reader`, which take it as an
     `Iter`; `map(xs, v)`, `sort(xs, v)` and `mapreduce` with a value that has `call`;
     `from_crlf` and `read` of one that has `reader`; a pipe into one that has `call`;
   - `print`, `Str`, an f-string with and without a format, `str.join`, `stream`,
     `print_table`, `json.encode`, and a value inside a list and a map, for `str`;
   - `deep_equal` for `eq` in lists and maps, with the error of an `eq` that throws;
     `sort`, `min` and `max` for `cmp`; `sum` for `add`; `flatten` and `discard` for
     `iterate`, with the error of one that throws;
   - `in`, `has` over a list, `unique`, `hist`, and the condition of an `if`, which call
     nothing of the type;
   - an iterator that `iterate` gave is closed by a `for` with a `break`, and `v` is not;
   - `print(a, b)` when the `str` of `b` throws: nothing is written;
   - a `cmp` that sleeps in the middle of a `sort`, and a `str` that changes the list and
     the map that are being printed: no panic.

**Constraints.** A bug that a test finds in one native is fixed here. One that needs a
change to `internal/vm` is reported.

**Done when.** The tests above pass, with and without `-tags bag3ldebug`.

#### T13. The debugger

- **Status:** `[x] done`: `c3c71d2`, merged in `2955dae`
- **Depends on:** T11
- **Files:** `internal/debugger/{values,values_children,data_bp_loc,handles}.go`, the
  tests of the package, and a new case in `tests/debugger/testdata/program_type/`;
  `specs/debugger.md`
- **Design refs:** Design 13.6, D20

**Context.** The debugger shows a value with a Go type switch: `containerKind`,
`childCounts` and `summary` in `values.go`, `valueChildren` in `values_children.go`. The
kinds of handles are `hk...` in `handles.go`. It must never run code of the program to
show or to compare a value.

**Implement.**

1. A `*vm.Object` is shown as `<geom.Vec>`, with its type, and one named child, `payload`,
   read-only, whose own children can be opened. The new kind is `hkObject`. The child
   has no evaluation name.
2. `sameValue` compares two `*vm.Object` by identity, before `sameOther`.
3. `specs/debugger.md`: how such a value is shown, and the two places that name `TraitEq`
   (around lines 1008 and 1040), which are now the builtin types that have `==`.

**Done when.** Tests check that showing a value, opening it, completing a name after it,
and a watchpoint on a variable that holds it call none of its functions: each function of
the type of the test counts its calls. The expressions `Str(v)` and `a + b` call them.
Stepping into `a + b` stops in the function `add`, and stepping over it does not. The
transcript shows a value and its payload. The tests of `internal/debugger/...` and
`tests/debugger` pass.

#### T14. The documentation

- **Status:** `[x] done`: `1d09cf1`, merged in `7cf2b32`
- **Depends on:** T11
- **Files:** `docs/**`, `lib/**/*.stubgen` (comments only) and their generated files,
  `specs/{types,vm,match,accum,errors}.md`, `CLAUDE.md`
- **Design refs:** Design whole, P10

**Implement.**

1. `docs/types/Type.md`: a section on creating a type, with the table of the functions of
   design 12.3, `unwrap`, a type that names itself, and the example of `Vec`.
   `Callable.md`: every type is a `Callable`, a value of a program's type can be one, and
   the paragraph that says that `it()` works goes. `Iter.md`, `Iterable.md`, `Reader.md`
   and `Writer.md`: which types of a program are each, and `io.ReadWriter`.
   `docs/topics/overview.md`: a short section, and a package that exports a type.
2. The comments of `close`, `len`, `has`, `iterate`, `sort`, `min`, `max`, `deep_equal`,
   `discard`, `Str` and `print` in `global.stubgen`, and of `json.encode`: which trait
   they use. One sentence each.
3. `specs/types.md`: sections 11 to 13 describe what the code does. Remove "designed, not
   implemented" and section 14.2, move what 14.1 lists into the sections that it names
   (3.1, 4.1, 6, 7.1, 7.2, D10), and add P2 to P9 where they belong. Of a duration, say
   what it is in the end: a zero `Int` is equal to the zero duration, on either side. The
   tables of tests of 10 and 14.3 become one, with the files that exist.
4. `specs/vm.md`: the file map, "Values", the instructions that changed, "Calling
   convention", `OpMakeIter`, `OnNativeCall`, and the quirk about `Bool.EvalOp`, which is
   gone. `specs/match.md`: the note on `eq` at D8. `specs/accum.md`: `vm.Callable` is
   `vm.Value`. `specs/errors.md`, section 6.8: `vm.EvalOp` is a method of the VM, and an
   error that a trait function of a program raises leaves unchanged.
5. `CLAUDE.md`: under "Conventions", that a value that can do something has a function in
   the table of its type, and that a native never asserts a Go interface for it; `ops` in
   the list of `bench/`.

**Constraints.** The comments of a spec change its generated file only if the generator
says so. Do not mention this plan anywhere.

**Done when.** `go test ./internal/doc/...` passes, `go run ./internal/doc/docgen -lint
-o <scratch file>` reports nothing new, and `git grep -nP
'TraitEq|Operable|FallbackEval|vm\.Callable' -- docs specs CLAUDE.md` finds nothing but the
two plans, `specs/match_plan.md` and this file, and the lines of `specs/debugger.md` that
T13 changes at the same time.

## When to stop

Besides the general rules of the tech lead, stop and ask the user when:

- a visible change that P10 does not list cannot be avoided;
- a speed gate fails after two attempts;
- a trait function needs a change to `computeMaxStack`, or fails an assertion of `-tags
  bag3ldebug` that is not a plain mistake: design 13.2 says that neither is needed;
- Go reports an initialization cycle that an `init` does not solve;
- the program of design 12.1 cannot give its output with functions only.

## At the end

- Both passes of the tests are green, `go vet ./...` is clean, and `go generate ./...`
  changes nothing.
- The programs of design 12.1 run with `go run ./cmd/bag3l`, from files.
- `make build`, then `./bag3l --doc-get` for `Type`, `unwrap`, `Callable` and
  `io.ReadWriter`: read the pages.
- The speed gate once more. The numbers go in the report.
- Report each expected output of an existing test that changed, and why.
- Do not push, and do not open a pull request: the user does it.

## Notes from the tasks

The tech lead writes here what a later task has to know.

- **The review of gate A** found three things. `VM.Call` left `sp` raised when the function that it
  called failed, so an operator or an index whose function handled the error went on with the
  wrong slots; and natives that call each other, with no function of Bag3l between them, went on
  until the stack of Go was full. Both were there before, and are fixed in `51857f0`, merged in
  `4b060c3`. The third, `deep_equal` and `sort`, is in T9.
- **The review of T11** found the operations themselves right, and five problems:
  1. a watchpoint did not see a change between two values of a type that has `eq`: `sameOther`
     ran its `Op` with a nil VM, and the panic of that counted as "the same". Fixed in T13;
  2. some builtins left open the reader that a `reader` made for them, against design 12.4: always
     `read(v, n)`, `buf.read(v, n)`, `sha1`, `base64.encode`, `base64.decode` and the call of a file,
     and when the copy failed `CallWriter`, `io.out`, `io.err` and `skip`. Fixed in T12, with
     `vm.CloseMadeReader` and `(*VM).GetArg`, in `internal/vm/{reader,writer,vm}.go`. A reader that
     was made stays open only when a later argument of the same call is a fault;
  3. completing `v.cfg.n` in the debugger evaluated `v.cfg`, which ran the `index` of the type.
     Fixed in T13, in `eval_complete.go`;
  4. `flatten` called itself for each value that gives nothing, and some millions of them in a row
     ended the process. It did so before. Fixed in T12;
  5. `for` calls `iterate` and `next` by their plain names, so a package that declares a function
     with one of these names changes its own loops. It did so before. Fixed after the plan: a `for`
     calls `$iterate` and `$next`.

  T12 also makes a `sort` by several paths see a tie between two keys whose type has `cmp` and no
  `eq`. No builtin makes a list shorter, so the fault of `sort` for that cannot come from a program.
- **The speed gate, against `d92fc21`.** Medians over five layouts of the minimum of five runs,
  in seconds.

  | Program | Base | Gate A | Difference | Base | Gate B | Difference | Base | At the end | Difference |
  | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
  | `fib` | 0.593 | 0.553 | -6.7% | 0.590 | 0.550 | -6.8% | 0.588 | 0.551 | -6.3% |
  | `gen` | 0.519 | 0.493 | -5.0% | 0.518 | 0.490 | -5.4% | 0.515 | 0.488 | -5.2% |
  | `loops` | 1.072 | 0.983 | -8.3% | 1.066 | 0.981 | -8.0% | 1.065 | 0.977 | -8.3% |
  | `natcall` | 0.729 | 0.668 | -8.4% | 0.726 | 0.682 | -6.1% | 0.719 | 0.672 | -6.5% |
  | `ops` | 1.776 | 1.812 | +2.0% | 1.776 | 1.809 | +1.9% | 1.770 | 1.815 | +2.5% |

- **The fast path of files.** The table of `Writer` gives `CallWriter` the value itself, and the
  standard output of the CLI is a `core.WriterBase` around the file, which would hide the file
  from a copy. So in T6 `(*IOFile).WriteTo`, in `lib/core/io_errors.go`, looks inside a
  `WriterBase`. The function `io.out(f)` gains the fast path too, which it did not have.
- **Done besides the text of the tasks.** T4 also changed `internal/ast/pattern.go`: a rest
  pattern with no upper bound pushes nil too, as `SliceExpr` does.
  T9 also changed `log`, `probe` and `csv.encode`, which write the text of any value. T10 also
  removed `Fn.Call`, which nothing called, and gave the `stderrWriter` of the debugger the type
  `Writer`: it had that of the writer that it wraps, whose table expects a value of its own.
  T13 also changed `eval_complete.go`, `data_bp_target.go` and `variables.go`, and the README of
  `tests/debugger` says that what a program writes while an expression is evaluated has no order
  (`1173c78`). T14 also changed the comments of `accum`, `buf`, `base64` and `time`, and
  `specs/docs.md` (`65af841`).
