# Errors

This document specifies typed errors: error types that a program creates with
the `error` package, and `catch` clauses that select errors by type. It is the
design that `docs/errors_tasks.md` implements. The mechanics it builds on
(`RuntimeError`, the unwinder, `DebugWillCatch`) are described in `docs/vm.md`
under "Try / catch / throw" and "Debugger hooks".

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
} catch e {            // catch-all
  ...
}
```

- An **error type** is a value. `error.new(description, parent?)` creates one.
  Two types are the same type only if they are the same value; the description
  does not identify a type.
- Calling a type creates an **error**: `T()`, `T(detail)` or `T(detail, data)`.
- `throw` takes an error or a string. `throw "nope"` is `throw
  error.Error("nope")`.
- `catch e of T` catches an error whose type is `T` or descends from `T`.
  `catch e` and `catch` catch every error. An error that no clause of a `try`
  catches goes on to the enclosing `try`, unchanged.
- Runtime faults (divide by zero, nil dereference, a builtin called with the
  wrong arguments, ...) are not errors in this sense. No clause catches them,
  `catch e of error.Error` included.

## 2. Decisions (settled, do not reopen)

| # | Decision |
| --- | --- |
| D1 | `throw` accepts an error or a string. A string `s` is thrown as `error.Error(s)`. Any other value is a runtime fault. |
| D2 | The field `e.error` is removed. Tests and documents migrate to `e.message`. |
| D3 | The standard library declares no error types in v1. Every error a builtin returns has the root type. The Go API for a builtin to return a typed error exists (section 6.6) but nothing uses it yet. |
| D4 | An error carries optional `data` (any value). There is no cause chaining. |
| D5 | `of` is not a reserved word. It is recognized by position, as `in` is in `for`. |
| D6 | The types of a `try` are evaluated when the `try` is entered, not when an error arrives (section 4.2). |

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

Any other field, `e.error` included, is a runtime fault, as it is today.

The message is the type's description and the detail joined by `": "`, leaving
out whichever is empty: `failed to parse integer: string is empty`, `failed to
parse integer`, or just the detail for `error.Error("nope")`, whose type has
no description. The description of a parent is not part of it. An error with
neither has the message `<no message>`.

The error a builtin returns (`int.into("x")`), and one injected from outside
(an interrupt), has the root type, no data, and the Go error's text as its
message.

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
- `catch` must be on the line of the `}` it follows, for the first clause as
  today and for every later one, because a newline after `}` ends the
  statement.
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
  `uncaught` filter stays exact.
- A clause whose type is misspelled or nil fails every time the `try` runs,
  not only when an error happens to arrive, and does not replace that error
  with a fault.

The cost is on the path without errors: one evaluation and one instruction per
typed clause each time the `try` is entered. A program that assigns the type
variable inside the `try` block sees the value from before the block.

When a recoverable error reaches a frame, the frame's active `try` statements
are considered innermost first. Within a `try`, clauses are tested in source
order: a catch-all matches, and a typed clause matches when the error's type
is the clause's type or a descendant. The first match is entered with the
error bound to its variable. A `try` with no match is left (it is no longer
active) and the next one out is considered. When none in the frame matches,
the frame is unwound as for an error with no `try`: its defers run and the
error goes to the caller.

A non-recoverable error is never offered to a clause, as today.

## 5. The `error` package

`import "error"` binds it. It is a stubgen package in `lib/error`, registered
by `lib.RegisterAll` as `error`.

| Symbol | |
| --- | --- |
| `error.Error` | the root type |
| `error.new(description, parent?)` | a new type (section 3.1) |
| `error.is(v, T)` | true when `v` is an error whose type is `T` or descends from it; false for any other `v`, without failing. `T` must be a type |

`error.is` is the test a typed clause applies.

## 6. Implementation

### 6.1 `vm.ErrorType`

New file `internal/vm/error_type.go`.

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
wrapped with `MakeNonRecoverableError`: `callExtFn` would otherwise make them
catchable.

`T.parent` of the root must be an untyped nil `Value`, not a nil `*ErrorType`
in an interface.

### 6.2 `vm.RuntimeError`

`*RuntimeError` stays the one representation of an error: the value a type
creates, the value `catch` binds, and the Go `error` that propagates. It gains
three unexported fields and loses `ErrValue`.

```go
type RuntimeError struct {
	Err         error // the Go error of a builtin, a fault or an injected error; nil for an error a type created
	Stack       []FrameInfo
	Recoverable bool

	errType  *ErrorType // set by NewError
	detail   string
	data     Value
	injected bool
}

// NewError returns a recoverable error of type t (nil: RootErrorType), with no stack.
func NewError(t *ErrorType, detail string, data Value) *RuntimeError

// ErrType is the type of the error: the one it was created with, RootErrorType
// for another recoverable error, nil for a non-recoverable one.
func (e *RuntimeError) ErrType() *ErrorType
func (e *RuntimeError) Data() Value
```

`Message()` returns the message of section 3.2 for an error with `errType`
set, and `Err.Error()` otherwise. `Index` serves `message`, `type` (an untyped
nil for a non-recoverable error) and `data`.

A non-recoverable error has no type. A program never holds one, but a debugger
does (`$error`), and `error.is($error, error.Error)` is false there, which
agrees with no clause catching it.

`NewError` leaves `Stack` nil, so `wrapRuntimeError` captures the stack and
calls `OnError` when the error is first thrown, exactly as for the error
`OpThrow` builds today.

### 6.3 `OpThrow`

Pops the value: a `*RuntimeError` is returned as it is, a `String` becomes
`NewError(RootErrorType, s, nil)`, anything else returns a plain `error` (so
it is non-recoverable) with the message of section 3.3.

### 6.4 Active clauses and opcodes

Each clause of an active `try` is one entry of `frame.tryCatches`:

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
| `OpBeginTryOf` (new) | same | pop a value, which must be an `*ErrorType` (else the fault of section 4.2); push `{op1, t, len - i}` |
| `OpEndTry` | `op1` address after the statement | truncate `tryCatches` to the `base` of its top entry; jump |

`i` is the number of entries the same `try` has pushed before this one (0 for
the first instruction), and `len` is `len(frame.tryCatches)` before the push.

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

A `try` with a single catch-all compiles to what it does today. Handlers are
entered as today: `sp = bp + nLocals + 1` with the `*RuntimeError` on top.

`computeMaxStack`: `OpBeginTryOf` pops one and visits its handler at depth 1,
like `OpBeginTry`. `opInfos` gets the new opcode, and the disassembly shows
`op2` for both.

The entries travel with a generator as they do today (`iter.tryCatches`):
`base` is an index into the same slice, so it stays valid.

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

`resume`, for a recoverable error: call it with `n = len(tryCatches)`. On a
match, truncate `tryCatches` to `base` and enter the handler. Otherwise take
the path an error with no `try` takes today. In both cases the entries of the
`try` statements that did not match are gone, as section 4.2 says.

### 6.6 Compiler

- `parser.lox` / `parser.go`: the grammar of section 4.1. The action of the
  typed clause reports an error when the second `ID` is not `of`.
- `ast.TryCatchStmt` holds a list of clauses, each a `catchBlock` with an
  optional type expression. The type expressions are children of the
  statement, run in every pass before the `try` block, in the scope that
  encloses the statement.
- The Check pass reports a catch-all that is not last.
- A catch variable named `_` declares no local; the handler pops the error.
- `NewImplicitTryCatchStmt` (the `for` rewrite) is unchanged: one catch-all
  clause, declared implicit.

### 6.7 Typed errors from Go

A builtin returns a typed error by returning `vm.NewError(t, detail, data)`:
`newRuntimeError` finds the `*RuntimeError` with `errors.As` and uses it as it
is. A package would export its types as stubgen constants. Nothing does in v1
(D3).

## 7. Debugger

- `DebugWillCatch` uses `findCatch` per frame. A match on an implicit entry
  (the `for` rewrite) does not answer: its handler rethrows, so the search
  continues below that entry's `base` in the same frame. A match on any other
  entry answers true. The rest of the walk (native frames, `deferring`) is
  unchanged. The answer stays exact for a stack of Bag3l code, typed clauses
  included.
- An error's summary is its message, which is now always a string. Its
  children are `message`, `type` (when the error has one), `data` (when not
  nil) and `stack`. An error type is a leaf rendered as its `String()`.
- Completion of `$error.` and of a caught error offers `message`, `type` and
  `data`.
- The filters `runtime`, `uncaught` and `throw` keep their meaning.
- An error that is first thrown by a debugger evaluation is raised as a copy,
  with the evaluation's stack on the copy. A program can hold an error that it
  has not thrown (`var e = T("detail")`), and `print thrower()` in the debugger
  must not give that value a stack: the program's own throw of it still gets
  the program's stack and is still reported. Inside the evaluation, a caught
  error is not `==` to the value that was thrown.

## 8. Migration

- `e.error` becomes `e.message`. For `throw "text"` and for a builtin's error
  the value is the same string as before.
- `throw` of a list, map, number or nil no longer works. Throw an error with
  the value as its data: `throw MyError("detail", value)`.
- `throw e.error` (throw the value anew) becomes `throw e` (the same error) or
  `throw e.message` (a new one).

## 9. Known limitations

- **An error thrown twice keeps its first stack.** A program that keeps one
  error value and throws it from two places gets the stack of the first throw
  both times, and the debugger is told only the first time. `throw` cannot
  tell that case from a rethrow in a catch block. The idiom is to create the
  error where it is thrown: `throw T("detail")`.
- **`break`, `continue` and `return` do not pop the `try` they leave.** This
  is the existing quirk recorded in `docs/vm.md`; its stale entries now carry
  a type as well. Not addressed here.
- **Not in v1:** library error types (D3), a cause chain (D4), several types
  in one clause, a typed clause without a variable, and a field for the detail
  alone.
