# Errors

This document specifies errors: error types that a program creates with the
`error` package, `catch` clauses that select errors by type, and how native
code (builtins, the VM, the host) decides which of its errors a program can
catch. The mechanics it builds on (`RuntimeError`, the unwinder,
`DebugWillCatch`) are described in `docs/vm.md` under "Try / catch / throw" and
"Debugger hooks".

## 1. The user's view

```
import "error"

var ParserError    = error.new("failed to parse")
var IntParserError = error.new("failed to parse integer", ParserError)

func parse_int(s) {
  if s == "" {
    throw IntParserError("string is empty", {input: s})
  }
  ...
}

try {
  parse_int("")
} catch e of IntParserError {
  print(e.message)     // failed to parse integer: string is empty
  print(e.data.input)
} catch e of ParserError {
  ...
} catch e {            // catch-all: the same as `catch e of error.Error`
  ...
}

try {
  var text = file.read_all("config.json")
} catch e of error.NotFound {
  ...                  // e.message: open config.json: no such file or directory
}
```

- An **error type** is a value. `error.new(description, parent?)` creates one.
  Two types are the same type only if they are the same value; the description
  does not identify a type. Every type descends from the root type,
  `error.Error`.
- Calling a type creates an **error**: `T()`, `T(detail)` or `T(detail, data)`.
- `throw` takes an error or a string. `throw "nope"` is `throw
  error.Error("nope")`.
- `catch e of T` catches an error whose type is `T` or descends from `T`.
  `catch e` and `catch` catch every error, and so does `catch e of
  error.Error`. An error that no clause of a `try` catches goes on to the
  enclosing `try`, unchanged.
- A builtin fails in one of two ways. A failure the program cannot rule out
  beforehand (a missing file, a failed command, malformed input, a timeout) is
  an error of one of the library types of section 5. A builtin used wrongly
  (an argument of the wrong type or value, an object in the wrong state)
  fails with a **runtime fault**.
- Runtime faults (divide by zero, nil dereference, a builtin used wrongly,
  stack overflow, Ctrl-C, ...) are not errors in this sense. No clause catches
  them, `catch e of error.Error` included. They end the program; the defers of
  every frame they leave still run, and the iterator of every `for` loop they
  leave is closed.

## 2. Decisions

| # | Decision |
| --- | --- |
| D1 | `throw` accepts an error or a string. A string `s` is thrown as `error.Error(s)`. Any other value is a runtime fault. |
| D2 | An error has no `error` field. Its message is `e.message`. |
| D3 | The standard library declares a small set of error types, all in the `error` package: `IO` (with the child `NotFound`), `Parse`, `Exec` and `Timeout` (section 5). Packages declare no types of their own. |
| D4 | An error carries optional `data` (any value). There is no cause chaining. |
| D5 | `of` is not a reserved word. It is recognized by position, as `in` is in `for`. |
| D6 | The types of a `try` are evaluated when the `try` is entered, not when an error arrives (section 4.2). |
| D7 | An error is catchable if and only if it has a type. There is no other recoverability flag, and no way to make an untyped error catchable (section 6.2). |
| D8 | In native code, catchable is explicit. A builtin's error is catchable only when the builtin builds it with a type (`vm.NewError`, `vm.WrapError`, or a helper of `lib/core`). A plain Go error is a fault. `vm.MakeNonRecoverableError` is removed. |
| D9 | The message of a library error that wraps a Go error is the Go error's text, unchanged. The type's description shows only in `T.description` (section 3.2). |
| D10 | An interrupt (Ctrl-C, SIGTERM) is a fault: no clause catches it, and defers run (section 6.9). |
| D11 | An error raised by Bag3l code passes through native code unchanged: same value, same type, same stack, unless the native replaces it on purpose with `vm.WrapError` (section 6.2). A native that also fails while closing (an iterator, a reader) reports the close error only when nothing else failed, or when it is a fault and the other error is not (D12, section 6.10). |
| D12 | A fault is never lost to an error that a clause can catch. When cleanup code (a defer, the close of an iterator or of a reader) raises a fault while an error with a type is leaving, the fault goes on. A fault also runs the cleanup of the `for` loops it leaves: their iterators are closed, and still no clause of the program sees the fault (sections 4.2 and 6.5). |

## 3. Error types and errors

### 3.1 Types

`error.new(description, parent?)` returns a new type. `description` is a
string. `parent` is a type; when it is omitted or nil the parent is the root
type, `error.Error`. The parent is fixed at creation, so the types form a tree
rooted at `error.Error`.

A type `T` has two read-only fields:

| Field | Value |
| --- | --- |
| `T.description` | the description, a string (`""` for `error.Error`) |
| `T.parent` | the parent type; nil for `error.Error` |

Types compare by identity: `e.type == ParserError`.

The library types (section 5) are ordinary types: a program may throw them
(`throw error.IO("disk full")`) and derive from them
(`error.new("config missing", error.NotFound)`).

### 3.2 Errors

`T(detail?, data?)` returns an error of type `T`. `detail` is a string and
`data` is any value; both are optional. A call with other arguments is a
runtime fault.

An error `e` has three read-only fields:

| Field | Value |
| --- | --- |
| `e.message` | the message, a string (below) |
| `e.type` | the type of the error |
| `e.data` | the data it was created with, or nil |

Any other field is a runtime fault.

The message of an error created by calling a type is the type's description
and the detail joined by `": "`, leaving out whichever is empty: `failed to
parse integer: string is empty`, `failed to parse integer`, or just the detail
for `error.Error("nope")`, whose type has no description. The description of a
parent is not part of it. An error with neither has the message `<no
message>`.

The message of an error that a builtin creates around a Go error (D9) is the Go
error's text: `open config.json: no such file or directory`, not `not found:
open config.json: ...`. The messages of builtins are the same as before typed
errors.

### 3.3 `throw`

`throw x`:

- `x` is an error: it is thrown as it is.
- `x` is a string: `error.Error(x)` is thrown.
- anything else, nil included: runtime fault `cannot throw "<type>": throw
  takes an error or a string`.

An error gets its stack trace the first time it is thrown, and keeps it.
Throwing it again, as `catch e { throw e }` does, propagates the same error
with the same stack, and a debugger is not told again (see section 7).

## 4. `try` / `catch`

### 4.1 Syntax

```
try_catch_stmt = 'try' '{' stmts '}' catch_clause+
catch_clause   = 'catch' ID? '{' stmts '}'            // catch-all
               | 'catch' ID ID expr '{' stmts '}'     // typed; the second ID must be `of`
```

- A typed clause needs a variable. `_` is accepted in both forms and declares
  nothing: `catch _ of ParserError { ... }`.
- A catch-all clause must be the last clause of its `try`; otherwise it is a
  compile error. A `try` needs at least one clause and may have only typed
  ones.
- `catch` must be on the line of the `}` it follows, for the first clause and
  for every later one, because a newline after `}` ends the statement.
- The catch variable is scoped to its clause's block.

### 4.2 Semantics

When execution reaches a `try`, the type expressions of its typed clauses are
evaluated, in source order, before the `try` block is entered. Each must be an
error type; anything else is a runtime fault (`catch: "<type>" is not an error
type`). An error raised while they are evaluated is not caught by this `try`.

Evaluating at entry (D6) has three consequences that evaluating at catch time
would not:

- The unwinder decides whether a `try` catches an error by comparing types,
  without running Bag3l code. A `try` that does not match is skipped, not
  entered and left by a rethrow.
- `DebugWillCatch` uses the same test on the same data, so the debugger's
  `uncaught` filter is exact.
- A clause whose type is misspelled or nil fails every time the `try` runs,
  not only when an error happens to arrive, and does not replace that error
  with a fault.

The cost is on the path without errors: one evaluation and one instruction per
typed clause each time the `try` is entered. A program that assigns the type
variable inside the `try` block sees the value from before the block.

When an error reaches a frame, the frame's active `try` statements are
considered innermost first. Within a `try`, clauses are tested in source
order: a catch-all matches, and a typed clause matches when the error's type
is the clause's type or a descendant. The first match is entered with the
error bound to its variable. A `try` with no match is left (it is no longer
active) and the next one out is considered. When none in the frame matches,
the frame is unwound as for an error with no `try`: its defers run and the
error goes to the caller.

A fault is never offered to a clause of the program. The clause that the
`for` statement adds around its loop, to close its iterator (section 6.6), is
not one: a fault enters it as an error does, the iterator is closed, and the
same fault goes on (D12).

## 5. The `error` package

`import "error"` binds it. It is a stubgen package in `lib/error`, registered
by `lib.RegisterAll` as `error`.

| Symbol | |
| --- | --- |
| `error.Error` | the root type |
| `error.new(description, parent?)` | a new type (section 3.1) |
| `error.is(v, T)` | true when `v` is an error whose type is `T` or descends from it; false for any other `v`, without failing. `T` must be a type |
| `error.IO` | a failure of the file system, the operating system or a stream |
| `error.NotFound` | child of `IO`: a file or directory that does not exist |
| `error.Parse` | input that a builtin could not parse |
| `error.Exec` | an external command that could not start, exited with a non-zero status, or was killed |
| `error.Timeout` | a deadline passed (`co.run_with_timeout`) |

`error.is` is the test a typed clause applies.

The library types:

```
error.Error
├── error.IO           "I/O error"
│   └── error.NotFound "not found"
├── error.Parse        "parse error"
├── error.Exec         "command failed"
└── error.Timeout      "timeout"
```

Their errors carry no data, except `error.Exec` for a command that exited:
`e.data` is the exit status, an Int. Section 6.8 says which builtin raises
which type.

## 6. Implementation

### 6.1 `vm.ErrorType`

The type is in `internal/vm/error_type.go`.

```go
type ErrorType struct {
	desc   string
	parent *ErrorType // nil only for RootErrorType
}

// RootErrorType is error.Error.
var RootErrorType = &ErrorType{}

func NewErrorType(desc string, parent *ErrorType) *ErrorType // nil parent: RootErrorType
func (t *ErrorType) Desc() string
func (t *ErrorType) Parent() *ErrorType
func (t *ErrorType) IsA(other *ErrorType) bool // t is other or descends from it
```

It is a `Value` (`Type()` is `"error_type"`, `String()` is
`error_type("<description>")`, no traits), `Indexable` (`description`,
`parent`; `SetIndex` fails) and `Callable`. `Call` checks the arguments of
section 3.2 and returns `NewError(t, detail, data)`. Its argument errors are
plain errors, so they are faults.

`T.parent` of the root must be an untyped nil `Value`, not a nil `*ErrorType`
in an interface.

### 6.2 `vm.RuntimeError`

`*RuntimeError` is the one representation of an error and of a fault: the
value a type creates, the value `catch` binds, and the Go `error` that
propagates. It is catchable exactly when it has a type (D7).

```go
type RuntimeError struct {
	// Err is the Go error: of a fault, or the one a typed error wraps
	// (WrapError). It is nil for an error that NewError created.
	Err   error
	Stack []FrameInfo

	errType  *ErrorType // nil: a fault
	detail   string
	data     Value
	injected bool
}

// NewError returns an error of type t (nil: RootErrorType), with no stack.
func NewError(t *ErrorType, detail string, data Value) *RuntimeError

// WrapError returns a new error of type t (nil: RootErrorType) around the Go
// error err, with no stack. Its message is err.Error() (D9), and Unwrap returns
// err, so errors.Is and errors.As see through it from Go. It always creates a
// new error, also when err is or wraps a *RuntimeError: see below.
func WrapError(t *ErrorType, err error, data Value) *RuntimeError

// Recoverable reports whether a try can catch the error: whether it has a type.
func (e *RuntimeError) Recoverable() bool

// ErrType is the type of the error, nil for a fault.
func (e *RuntimeError) ErrType() *ErrorType
func (e *RuntimeError) Data() Value
```

The field `Recoverable` and the type `NonRecoverableError` are removed, and so
is `MakeNonRecoverableError`.

`Message()` returns the text of `Err` when `Err` is set, the message of
section 3.2 when only `errType` is set, and `<no message>` otherwise. The text
of `Err` is `Err.Error()` without the stack of a `*RuntimeError` that `Err` is
or wraps: the `Error()` of a `*RuntimeError` ends with its stack, and a message
never has one. `Index` serves `message`, `type` (an untyped nil for a fault)
and `data`.

A program never holds a fault, but a debugger does (`$error`), and
`error.is($error, error.Error)` is false there, which agrees with no clause
catching it.

`newRuntimeError(err)` loses its `recoverable` parameter: it returns the
`*RuntimeError` that `err` is or wraps (`errors.As`), and otherwise a new
fault around `err`. `wrapRuntimeError(vm, &err)` loses it too. Every site that
wraps an error, `callExtFn` and `iterNext` included, therefore makes a plain
Go error a fault: this is D8, and it replaces the five call sites that passed
`true` or `false`.

`NewError` and `WrapError` leave `Stack` nil, so `wrapRuntimeError` captures
the stack and calls `OnError` when the error is first raised, as it does for a
fault.

**`WrapError` overrides.** Wrapping an error that is or wraps a
`*RuntimeError` (one thrown by a callback, or a fault) replaces it: the
program sees a new error of type `t`, with the inner error's message, the
stack of the native that wrapped it, and the debugger told again. A wrapped
fault becomes catchable. The inner error stays reachable from Go through
`Unwrap`. This is how a native reclassifies an error on purpose; a native that
means to pass a Bag3l error through returns it as it is, and the helpers of
`lib/core` (section 6.7) leave such an error unchanged.

### 6.3 `OpThrow`

Pops the value: a `*RuntimeError` is returned as it is, a `String` becomes
`NewError(RootErrorType, s, nil)`, anything else returns a plain `error` (so
it is a fault) with the message of section 3.3.

### 6.4 Active clauses and opcodes

Each clause of an active `try` is one entry of `frame.tryCatches`
(`internal/vm/try_catch.go`):

```go
type tryCatch struct {
	CatchAddr int
	typ       *ErrorType // nil: catch-all
	base      int        // len(frame.tryCatches) before this try pushed its first entry
}
```

The entries of one `try` are contiguous and share `base`. They are pushed in
reverse clause order, so the first clause is on top.

| Opcode | Operands | Effect |
| --- | --- | --- |
| `OpBeginTry` | `op1` handler address, `op2` = `i` | push `{op1, nil, len - i}` |
| `OpBeginTryOf` | same | pop a value, which must be an `*ErrorType` (else the fault of section 4.2); push `{op1, t, len - i}` |
| `OpEndTry` | `op1` address after the statement | drop the stale entries on top (below), truncate `tryCatches` to the `base` of the entry that is then on top, which is its own; jump |

`i` is the number of entries the same `try` has pushed before this one (0 for
the first instruction), and `len` is `len(frame.tryCatches)` before the push.
`op2` has 16 bits, so a `try` with more than 65535 clauses is a compile error.

Code for `try { B } catch a of T1 { H1 } catch b of T2 { H2 } catch { H3 }`:

```
    <T1>                  ; the types, in source order, before any entry is active
    <T2>
    BeginTry    L3, 0     ; last clause first
    BeginTryOf  L2, 1     ; pops T2
    BeginTryOf  L1, 2     ; pops T1
    <B>
    EndTry      end
L1: <store a> <H1> Jump end
L2: <store b> <H2> Jump end
L3: <pop>     <H3>
end:
```

A `try` with a single catch-all is one `BeginTry` with `op2` = 0. A handler is
entered with `sp = bp + nLocals + 1` and the `*RuntimeError` on top.

A `break` or a `continue` leaves a `try` without running its `OpEndTry`, so
the entries of that `try` stay (section 9). When the `try` is inside another,
they are on top of the entries at the outer `OpEndTry`. That instruction drops
them first: the handlers of a statement are emitted after its `OpEndTry`, and
those of the statements inside it before, so an entry on top whose handler
address is lower than the address of the instruction is stale. Without this
the outer statement would remove the stale entries and leave its own behind,
which for the `try` of a `for` loop is an implicit entry that a later fault
would enter (section 6.5).

`computeMaxStack`: `OpBeginTryOf` pops one and visits its handler at depth 1,
like `OpBeginTry`. The disassembly shows both operands of the two
instructions: `-> 0014, 0`.

The entries travel with a generator (`iter.tryCatches`): `base` is an index
into the same slice, so it stays valid.

`DebugFrameInfo.TryDepth` counts `try` statements, not entries: a `try` with
several clauses counts once.

### 6.5 The unwinder

One function finds the clause that catches an error in a frame, without
changing the frame, and both `resume` and `DebugWillCatch` use it:

```go
// findCatch returns the entry of f.tryCatches[:n] that catches err, and the
// base of its try. ok is false when none does.
func findCatch(f *frame, n int, err *RuntimeError) (tc tryCatch, base int, ok bool)
```

It walks the `try` statements from the top (`top := f.tryCatches[n-1]`, group
`f.tryCatches[top.base:n]`), tests the group's entries from the top down
(source order) with `tc.typ == nil || err.ErrType().IsA(tc.typ)`, and moves to
`n = top.base` when none matches.

`resume`, for an error with a type: call it with `n = len(tryCatches)`. On a
match, truncate `tryCatches` to `base` and enter the handler. Otherwise take
the path of an error with no `try`: the frame's defers run and the error goes
to the caller. In both cases the entries of the `try` statements that did not
match are gone, as section 4.2 says.

For a fault only the implicit entries count: those of the `for` rewrite,
which `Fn.isImplicitCatch` tells from a `try` of the program.

```go
// findImplicitCatch returns the innermost entry of f.tryCatches[:n] that the
// compiler added (the for rewrite), and the base of its try. ok is false
// when there is none.
func findImplicitCatch(f *frame, n int) (tc tryCatch, base int, ok bool)
```

`resume` enters that entry as it enters a clause that matched: the `try`
statements of the program above it are left, the handler closes the iterator
and rethrows the same `*RuntimeError`, and `resume` looks for the next
implicit entry. With none left, the frame's defers run and the fault goes to
the caller. So a fault closes the iterator of every `for` loop that it leaves
in a frame, innermost first, before the defers of that frame run. An implicit
entry is never stale: a loop is left through its `OpEndTry`, which removes
its entry whatever a `break` or a `continue` in its body left on top (section
6.4), or through its handler.

**Two errors.** Cleanup code can fail while an error is leaving: a defer of
the frame that is being unwound, the close of an iterator or of a reader
(section 6.10). One error goes on: the one that was leaving, unless the error
of the cleanup is a fault and the one leaving is not (D12). A fault ends the
program, so it is never lost to an error that a caller could catch. That
includes an interrupt that is delivered while the cleanup runs.

```go
// IsFault reports whether err is a fault: an error that no try can catch. A
// nil err is not one. Any other is, unless it is or wraps a *RuntimeError
// that has a type.
func IsFault(err error) bool

// CleanupError returns the error that goes on when cleanup code fails with
// cleanupErr while err is leaving: err, unless cleanupErr is a fault and err
// is not. With a nil err it is cleanupErr.
func CleanupError(err, cleanupErr error) error
```

`resume` applies it to a defer that fails while an error unwinds its frame.
When the error that was unwinding goes on, the error of the defer is folded
into text (`defer threw error: ... while handling error: %w`) and lost at the
next frame (section 9). When the fault of the defer goes on, it is the error
of the frame as it is. `iterNext` applies the rule to the close of a native
iterator whose `next` failed.

### 6.6 Compiler

- `parser.lox` / `parser.go`: the grammar of section 4.1. The action of the
  typed clause reports an error when the second `ID` is not `of`.
- `ast.TryCatchStmt` holds a list of clauses, each a `catchBlock` with an
  optional type expression. The type expressions are children of the
  statement, run in every pass before the `try` block, in the scope that
  encloses the statement.
- The Check pass reports a catch-all that is not last.
- A catch variable named `_` declares no local; the handler pops the error.
- `NewImplicitTryCatchStmt` (the `for` rewrite) makes a `try` with one
  catch-all clause, declared implicit. Its handler calls `$close_iter($iter,
  $e)` and rethrows `$e`; at the end of the loop the rewrite calls
  `$close_iter($iter, nil)` (section 6.10).

### 6.7 Errors from Go

Go code (a builtin of `lib/`, a host's builtin registered with
`RegisterBuiltins`, a native iterator, the VM itself) returns one of three
things:

| It returns | The program sees |
| --- | --- |
| a `*RuntimeError` with a type (`vm.NewError`, `vm.WrapError`, a helper of `lib/core`), or an error that wraps one with `%w` | that error, catchable by its type. Built with `vm.WrapError`, it replaces any `*RuntimeError` inside it (section 6.2) |
| an error raised by Bag3l code that the native called (a callback, `m.Call`, `m.IterNext`, a reader backed by `stream()`), returned as it is or wrapped with `%w` | that error, unchanged (D11): catchable if it was, a fault if it was |
| any other error | a fault |

The errors of the VM's own API are plain, so they are faults wherever they
surface: `ErrCannotCallNil`, `cannot call %q` and `ErrIteratorClosed` from
`m.Call` and `m.IterNext`, and the errors of `vm.EvalOp` (an operator error is
a fault whether `1 + "a"` raises it or `sum([1, "a"])` does). So are the
argument errors of the generated stubs (`stub.ErrInsufficientArgs`,
`stub.ErrTooManyArgs`, `stub.ErrInvalidArg`), `ErrStackOverflow`,
`ErrIteratorRunning` and the debugger's `ErrTerminated`, which become plain
errors.

A native must not rewrap an error from Bag3l code in a way that hides it:
`fmt.Errorf("...: %v", err)` turns a catchable error into a fault. `%w` is
fine; the outer text is dropped, because the program sees the inner error.

The library types live in `lib/core/errors.go`, with the helpers that
classify a Go error. `lib/error` exports the types as stubgen constants
(``const IO ErrorType = `#core.IOErrorType` ``), as it does `error.Error`.

```go
var (
	IOErrorType       = vm.NewErrorType("I/O error", nil)
	NotFoundErrorType = vm.NewErrorType("not found", IOErrorType)
	ParseErrorType    = vm.NewErrorType("parse error", nil)
	ExecErrorType     = vm.NewErrorType("command failed", nil)
	TimeoutErrorType  = vm.NewErrorType("timeout", nil)
)

// IOError returns err as an error.IO, or an error.NotFound when
// errors.Is(err, fs.ErrNotExist). It returns err unchanged when it is nil or
// io.EOF, and when it is or wraps a *RuntimeError (an error from Bag3l code,
// or one already classified).
func IOError(err error) error

// ParseError returns err as an error.Parse, with the same exceptions.
func ParseError(err error) error

// ContextError returns the error of a cancelled context: an error.Timeout for
// context.DeadlineExceeded, and err unchanged (a fault) otherwise. Like the
// other two it returns err unchanged when it is or wraps a *RuntimeError.
func ContextError(err error) error
```

`io.EOF` is never wrapped: the readers and writers of Go compare it with `==`.

### 6.8 Which builtin errors are catchable

The rule: an error is catchable when the program could not have ruled it out
beforehand. A failure of the environment (file system, operating system,
streams, external commands, the clock) or of data that comes from outside is
catchable. A mistake of the caller is a fault: an argument of the wrong type or
value, an object in the wrong state (`accum.add` before `accum.setup`), a
callback that returns the wrong shape, an operator applied to the wrong
values, a value that cannot be encoded.

Patterns and names written in the program are the caller's: an invalid
`regex` pattern, an invalid `filepath.match` glob, an unknown time zone
(`time.in`, `time.load_location`), `filepath.rel` of unrelated paths and a
`filepath.mkdir_temp` or `file.create_temp` pattern with a separator are
faults.

| Type | Raised by |
| --- | --- |
| `error.NotFound` | any `error.IO` below whose Go error is `fs.ErrNotExist` |
| `error.IO` | `file.create`, `open`, `create_temp`, `stat`, `seek` (the seek itself), `read_all`, `write_to`, `remove`; `filepath.abs`, `eval_symlinks`, `is_dir`, `exists`, `rename`, `ls`, `remove`, `remove_all`, `mkdir`, `mkdir_all`, `mkdir_temp`; `os.home_dir`, `get_workdir`, `set_workdir`, `$home`; `prompt` when the terminal fails (no terminal, end of input); a failed read or write of a stream (below) |
| `error.Parse` | `int.parse`, `float.parse`, `int.into` of a string, `json.decode`, `base64.decode` (corrupt input, from a string or a reader), `csv.decode` (malformed input, a record without a requested column), `time.parse`, `str.lines` (a line longer than `max_line_size`) |
| `error.Exec` | a `Process` (`exec.exec`, `$exec`) that cannot start, exits with a non-zero status while it is read, or is killed by a signal it did not send itself; `exec.read_all` for a start failure or a kill (a non-zero exit is its result, not an error, as before) |
| `error.Timeout` | `sleep` and a read of a `Process` when the deadline of `co.run_with_timeout` passes |

Every other error of a builtin is a fault. That includes what the program
gives a builtin of the table besides its input: the base of `int.parse`, the
mode of `base64.decode`, the options of `csv.decode` (a negative column is
one, unlike a record that is too short for a column), the options of
`file.open`.

**Streams.** An I/O error is classified where it happens, by the value that
reads or writes, not by the builtin that consumes the stream: the stream
values themselves return the Go errors of their `Read` and `Write` through
`core.IOError`. That covers a `File`, the standard input, output and error of
`lib/io` (so `print`, `log`, `io.out` and `io.err` raise `error.IO`), a writer
that a host installs with `SetStdout` or `SetStderr` (`core.IOWriter`), and
the pipes of a `Process`. A consumer (`read`, `lines`, `json.decode`,
`csv.decode`, `sha1`, `io.out`, `discard`, `buf.read_from`, `file.write_to`,
...) returns the reader's error unchanged, so an error from a `stream()` of
Bag3l code keeps its own type, or stays a fault. `Buffer` and the string
readers do not fail.

The values backed by a file (`File`, the standard streams) embed a
`core.IOFile`, which embeds the `*os.File`. `io.WriteString` and `io.Copy`
prefer the `WriteString`, `ReadFrom` and `WriteTo` of an `*os.File` to its
`Write` and `Read`, so `IOFile` defines all five. `ReadFrom` and `WriteTo`
hand the copy to the `*os.File`, and so to the kernel, only when the other end
embeds an `IOFile` too: both ends are files, and every error is an I/O error.
Otherwise they copy through `Read` and `Write`: each end classifies its own
errors, and the error of the other end is returned unchanged. A
`core.NativeWriter` is not enough to take the first path: the writer that the
debugger forwards standard error through hands its file to a command, but
its own `Write` does more than write to that file.

`GetNativeReader` and `GetNativeWriter` still return the raw `*os.File`. They
exist for `exec`, which hands the file to the command; no consumer reads or
writes through them, so wrapping what they return would classify nothing.

**Exec.** `e.data` of an `error.Exec` for a non-zero exit is the exit status.
The message is unchanged: `exit status 3`, followed by the tail of the
command's standard error when it was not redirected.

**Cancellation.** `sleep` and `Process` pass `ctx.Err()` through
`core.ContextError`. `context.Canceled` stays a fault: it comes from an
injected error, which replaces it before any `try` sees it (section 6.9).
Only these two block cancellably; every other builtin ignores the deadline
(section 9).

### 6.9 Injected errors

`VM.SignalError(err)` follows D8: an `err` that is or wraps a `*RuntimeError`
is delivered as it is, and any other `err` is delivered as a fault, marked
injected. `cmd/bag3l` injects `errors.New("SIGINT")` for SIGINT and SIGTERM, so
an interrupt is a fault (D10): no clause catches it, every frame's defers run,
and the program ends with it. The debugger's `ErrTerminated` is a plain error
too.

Only the fault that `SignalError` creates is marked injected. The VM takes
over a `*RuntimeError` that it is given: it sets its stack when a coroutine
raises it, so a host injects a new error each time and does not read the value
afterwards.

Ctrl-C at a `prompt` (survey's `terminal.InterruptErr`, which arrives while
the terminal is in raw mode and SIGINT is not raised) is a fault as well.

### 6.10 Errors through native code

D11 rules out three behaviors of the current natives:

- **`exec` overwrites the first error.** When a `Process` fails (its stdin
  reader fails, the deadline passes, the writer of its standard error fails)
  it kills the command, and `Wait`'s `signal: killed` replaced the failure.
  The `Process` keeps its first error: a later error replaces only `nil` and
  `io.EOF`, and the status of a kill that the `Process` sent itself never
  replaces anything. An error from a Bag3l stdin reader reaches the program
  unchanged, and a deadline reaches it as `error.Timeout`. The error of
  closing the stdin reader follows the rule of two errors instead (section
  6.5): a fault of that close replaces a recorded error that has a type.
  `Process.Close` returns that error, so that a consumer that stops reading
  early (a `break`, an error in the loop that reads the `Process`, `close(p)`)
  gets it and applies the rule itself; the status of the command is still
  dropped then (section 9).
- **`prompt` swallows its validator's errors.** An error with a type that the
  validator throws becomes the validation message, and the prompt asks again,
  as now. A fault, or an injected error, ends the prompt and propagates
  unchanged.
- **Close errors are dropped.** A generator that throws from a `defer` when it
  is closed, or a `stream()` whose iterator does, raises an error at close.
  Every native that closes an iterator or a reader returns that error when
  nothing else failed. When another error is already leaving, that one wins
  and the close error is dropped, as Go does with deferred closes, unless the
  close error is a fault and the one leaving is not: `vm.CleanupError` is the
  rule (section 6.5). This concerns the `Close` methods of the iterators of
  `batch`, `filter`, `flatten`, `map`, `probe_iter` and `take`; the closes in
  `filter` and `next`; every `defer m.IterClose(...)` (`first`, `print_iter`,
  `print_table`, `reduce`, the iterator forms of `avg`/`count`/`hist`/`max`/
  `min`/`sum`/`collect`, `has`, `mapreduce`, `str.join`, `core.ListFromIter`);
  and `core.CloseReader`. A helper in `lib/core` does it:

  ```go
  // CloseIter closes iter and stores in *err the error that goes on:
  // vm.CleanupError(*err, the error of the close).
  func CloseIter(m *vm.VM, iter vm.Iterator, err *error)
  ```

  The closes that a native makes on an error path follow the same rule: the
  one in `filter` after its callback failed, those in the `Next` of `map`,
  `probe_iter`, `flatten` and `take`, and the closes of a reader after a
  failed read (`file.read_all`, `file.write_to`, `json.decode`,
  `buf.read_from`, `core.ReadString`).

  `$close_iter(iter, leaving)` takes the error that is leaving the loop, nil
  when the loop ended or broke. With nil it returns the error of the close.
  Otherwise it returns the error of the close only when that one goes on (a
  fault, while `leaving` has a type), and nil when `leaving` does.

  `core.CloseReader` returns nil for `os.ErrClosed`, as the builtin `close`
  does: the program, or another native, may have closed the file that a
  native closes when it is done with it, and a second close is not a failure.

## 7. Debugger

- `DebugWillCatch` uses `findCatch` per frame. A match on an implicit entry
  (the `for` rewrite) does not answer: its handler rethrows, so the search
  continues below that entry's `base` in the same frame. A match on any other
  entry answers true. The rest of the walk (native frames, `deferring`) is
  described in `docs/vm.md`. The answer is exact for a stack of Bag3l code,
  typed clauses included. A fault enters the implicit entries (section 6.5),
  but `DebugWillCatch` is false for a fault before it looks at any entry, and
  the debugger is not told again when the handler rethrows it.
- `ErrorInfo.Recoverable` is `RuntimeError.Recoverable()`. The `runtime`
  filter therefore stops on every fault of the program: a builtin used
  wrongly and every plain error of a native, as well as the VM's own. An
  interrupt is a fault too, but the engine does not stop at the fault that
  `SignalError` makes of a plain error (`Injected()`), whatever the filters
  are (`docs/debugger.md` section 9.4). An error with a type that a host
  injects is judged by the filters like any other.
- An error's summary is its message. Its children are `message`, `type` (when
  the error has one), `data` (when not nil) and `stack`. An error type is a
  leaf rendered as its `String()`.
- Completion of `$error.` and of a caught error offers `message`, `type` and
  `data`.
- The error filters (`runtime`, `uncaught`, `throw`) are described in
  `docs/debugger.md` section 9.4. `uncaught` takes typed clauses into account
  through `DebugWillCatch`.
- An error that is first thrown by a debugger evaluation is raised as a copy,
  with the evaluation's stack on the copy. A program can hold an error that it
  has not thrown (`var e = T("detail")`), and `print thrower()` in the debugger
  must not give that value a stack: the program's own throw of it still gets
  the program's stack and is still reported. Inside the evaluation, a caught
  error is not `==` to the value that was thrown.

## 8. Programs and hosts written before

### 8.1 Before typed errors

Before typed errors, `throw` accepted any value and an error had one field,
`error`, which held the thrown value. Such a program changes as follows:

- `e.error` becomes `e.message`. For `throw "text"` and for a builtin's error
  the value is the same string as before.
- `throw` of a list, map, number or nil is a fault. Throw an error with the
  value as its data: `throw MyError("detail", value)`.
- `throw e.error` (throw the value anew) becomes `throw e` (the same error) or
  `throw e.message` (a new one).

### 8.2 Before explicit native errors

Before D8, every plain error a builtin returned was catchable, with the root
type. Now only the errors of section 6.8 are. A `catch` that caught any of
these no longer does, and the program ends with the fault:

- an argument or value error that the builtin checked itself: `len`, `range`,
  `close`, `discard`, `iterate`, an element of `avg`, the qualifiers and path
  expressions of `sort`, `unique` and `mapreduce`, `accum.pick`, the options
  of `csv`, `base64`, `print_table` and `prompt`, `seek`'s whence,
  `buf.unread_byte`, the writer-call usage of files and buffers;
- the state errors of `accum` (`ErrNotSetUp`, `ErrAlreadySetUp`) and `exec`
  (`ErrEmptyCommand`, `ErrProcessAlreadyStarted`,
  `ErrCombinedOutputConflict`);
- a callback or reducer that returns the wrong shape (`maps`, `str.replace`,
  `sort`);
- an operator error raised inside `sum`, `min`, `max` or `sort`;
- `json.encode` of a value that contains itself, or of NaN or an infinity;
- an invalid `regex` pattern, `filepath.match` glob or time zone, and
  `filepath.rel`;
- calling nil, or an iterator that is closed, through a builtin;
- an interrupt (Ctrl-C).

A host's builtin that returns a plain error raises a fault. To raise a
catchable error it returns `vm.NewError(t, detail, data)` or
`vm.WrapError(t, err, data)`, with `vm.RootErrorType`, a library type or a
type of its own, exported as a value. `vm.MakeNonRecoverableError` is gone: a
plain error is already a fault.

## 9. Known limitations

- **An error thrown twice keeps its first stack.** A program that keeps one
  error value and throws it from two places gets the stack of the first throw
  both times, and the debugger is told only the first time. `throw` cannot
  tell that case from a rethrow in a catch block. The idiom is to create the
  error where it is thrown: `throw T("detail")`.
- **`break`, `continue` and `return` do not pop the `try` they leave.** This
  is the quirk recorded in `docs/vm.md`. A stale entry carries its type and
  its `base`, and until it is dropped it can catch an error with a type that
  is raised in its frame. It is dropped at the `OpEndTry` of the `try` that
  encloses it, the one of an enclosing `for` loop included (section 6.4), or
  with its frame. A fault never enters one: the entries of the program are
  not offered a fault, and an implicit entry is never stale.
- **An error with a type raised by cleanup code during unwinding is lost.**
  When a defer fails while another error unwinds its frame, the error that
  was unwinding goes on, unless the defer's is a fault and that one is not
  (section 6.5). `resume` combines the two as `defer threw error: ... while
  handling error: %w`, and the caller's frame drops the rest: the text of the
  defer's error survives only when the frame is the last of its coroutine.
  The same holds for the error of a close that section 6.10 drops. A fault of
  the cleanup is lost in the same way when the error that is leaving is a
  fault too: the program ends with the first one.
- **A defer that fails leaves the rest of its frame's defers uncalled.**
  `runDefers` stops at the first defer that fails, so the defers that were
  declared before it do not run, whichever error goes on. This holds for an
  interrupt that is delivered while a defer runs. The defers of the frames
  further out still run. It is older than typed errors.
- **`return` in a `for` body, and closing a generator that is suspended in a
  `for` loop, do not close the loop's iterator.** `return` leaves the loop
  without running its cleanup (the quirk above), and closing a generator runs
  its defers but not the cleanup of the loops it is suspended in. So an error
  or a fault that closes a generator does not close the iterators that the
  generator itself was reading. Both are older than typed errors.
- **An error with a type that a host injects is delivered wherever the
  coroutine is.** `SignalError` with an error that has a type can deliver it
  between the instructions that push the clauses of one `try`: only the
  clauses pushed so far are tested, so a catch-all can catch an error that a
  typed clause before it should have. It also replaces the error that a
  frame is returning when it is delivered, and the one that the handler of a
  `for` loop is about to rethrow, a fault included, against D12. Only a host
  that injects errors with a type can see either: `cmd/bag3l` and the
  debugger inject plain errors, which are faults.
- **An interrupt that arrives as the handler of a `for` loop starts leaves
  that loop's iterator open.** The entry of the loop is removed when its
  handler is entered, and the handler closes the iterator a few instructions
  later. An error that is injected in between goes to the next entry, so
  that one iterator is not closed. The same holds for a second interrupt
  while a first one unwinds.
- **The close of a file is not classified.** A `close` that fails for
  another reason than "already closed" is a plain error, so a fault: from the
  builtin `close`, and from a native that closes the file it read. Under D12
  it outranks an `error.IO` of the read that failed before it. Section 6.8
  lists the reads and writes of a stream, not its close.
- **A `Process` keeps its first error also against a fault of its stdin
  reader's `Read`.** `Process.setError` is "first error wins" (section 6.10),
  so a fault that the stdin reader raises after the `Process` recorded an
  error with a type is dropped. Only the close of the stdin reader follows
  D12.
- **Most builtins ignore cancellation.** Only `sleep` and `Process` reads end
  when the deadline of `co.run_with_timeout` passes. CPU-bound code and every
  other blocking call (file I/O, standard input, `prompt`, file-system calls)
  run to completion, and an injected error is delivered after they return. A
  coroutine started inside `co.run_with_timeout` that blocks after it returns
  fails with `context.Canceled`, a fault.
- **An error in a coroutine started with `co.start` is only logged.** It does
  not reach the code that started it.
- **Closing a `Process` early drops its status.** `close(p)`, or a consumer
  that stops reading, kills the command; `Process.Close` returns only the
  error of closing its stdin reader, if there is one.
- **Not supported:** library types beyond section 5, a cause chain (D4),
  several types in one clause, a typed clause without a variable, and a field
  for the detail alone.

## 10. Work items

In order. Items 1 to 3 change which errors are catchable in opposite
directions (1 makes every native error a fault, 3 makes the errors of section
6.8 catchable again), so they land together.

1. **VM.** `RuntimeError` of section 6.2 (`WrapError`, `Recoverable()`, no
   field), `newRuntimeError` and `wrapRuntimeError` without `recoverable`,
   `SignalError` (6.9). Remove `NonRecoverableError` and
   `MakeNonRecoverableError`; their call sites (`internal/stub`, `ErrStackOverflow`,
   `ErrIteratorRunning`, `error_type.go`, `debug_eval.go`, `ErrTerminated`,
   `mod`, `str.repeat`, `int.into`) return plain errors. Update
   `DebugWillCatch`, the debugger's `ErrorInfo` and the DAP server for the
   method.
2. **Library types.** `lib/core/errors.go` (6.7), the constants of
   `lib/error`, `lib/testdata/exports.golden`.
3. **Classification** (6.8): the readers and writers of files, standard I/O
   and processes; the file-system builtins; the parsers; `exec` (types, data,
   first error wins); `sleep`; `prompt`.
4. **Close errors** (6.10): `core.CloseIter` and its call sites,
   `core.CloseReader`.
5. **Tests.** Per catchable error of 6.8: a case that catches it with `catch e
   of <type>` and checks that the message is unchanged. Per former catchable
   error of 8.2: a case that `catch e` does not catch. The interrupt test
   (defers run, no clause catches), the host test (a plain error is a fault,
   `WrapError` is caught and `errors.Is` sees through it), the `exec` and
   `prompt` hazards, and a generator that throws from a `defer` under each
   native of 6.10.
6. **Docs.** `docs/vm.md` ("Try / catch / throw": the pending audit is done),
   `docs/debugger.md` (the `runtime` filter), `CLAUDE.md` (the conventions
   paragraph on runtime errors), `internal/stub/README.md` and
   `internal/stub/stubgen/README.md` (how a builtin raises a catchable error).
