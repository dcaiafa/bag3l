# Types

This document specifies types as values: what `type(v)` returns, the operator
`is` that tests a value against a type, how `match` and `catch` use it, and the
types that convert or construct when they are called. The error types of
`specs/errors.md` are ordinary types.

Status: implemented.

## 1. The user's view

```
import "error"
import "file"
import "time"

print(type(time.now()) == time.Time)   // true
print(type(5), type("a"), type([]))    // Int Str List

func describe(v) {
  if v is Int or v is Float {
    return "a number"
  }
  if v is not Str {
    return f"something else: {type(v)}"
  }
  return "text"
}

match event {
  {type: "key", var key is Str, ...} { press(key) }   // tests and binds
  {type: "click", pos: [Int, Int], ...} { click(event.pos) }   // tests only
  error.IO { print("cannot read events:", event.message) }
}

try {
  var text = file.read_all("config.json")
} catch e is error.NotFound {
  print(type(e) == error.NotFound)     // true
  print(e is error.IO)                 // true: NotFound descends from IO
}

var n = Int("42")
var names = users | map(&u -> u.name) | List()
```

- A **type** is a value. `type(v)` returns the type of `v`, and two types are
  equal only if they are the same type.
- `v is T` tests whether `v` is a `T`: its type is `T` or descends from it, or
  `T` is a capability (`Iter`, `Iterable`, `Reader`, `Writer`, `Callable`) that
  `v` has.
- The types of the language are global names: `Int`, `Str`, `List`, ... The
  types of a package are its members: `time.Time`, `file.File`.
- An error type is a type like any other. The type of an error is the error type
  that made it.
- Calling a type converts to it or constructs a value of it, when it can:
  `Int("42")`, `List(range(3))`, `buf.Buffer()`, `error.IO("disk full")`.

## 2. Decisions

| # | Decision |
| --- | --- |
| D1 | `type(v)` returns a type, never a string. Types compare by identity. |
| D2 | `type(e)` of an error is its own error type: `type(e) == error.NotFound`. The field `e.type` is removed. |
| D3 | `is` is an operator, and a reserved word. `v is not T` is its negation. `error.is` is removed. |
| D4 | `Iter`, `Iterable`, `Reader`, `Writer` and `Callable` are types that test a capability. A value has the capability itself: a `List` is not an `Iter`, and a `Str` is not a `Reader`, although parameters of those types accept them. A `List` is an `Iterable`: a value that an iterator can be made from. |
| D5 | In a pattern, a type matches the values that are of that type, besides the type itself, as a regex matches strings. `var n is T` tests and binds. |
| D6 | A typed catch clause is `catch e is T`. `catch e of T` is a syntax error. |
| D7 | Types are callable where a conversion or a construction makes sense, and calling them is the only way to do it: `int.into`, `str.into`, `bool.into`, `list.into`, `regex`, `buf.new` and `accum.new` are removed. |
| D8 | `type(nil)` is `Nil`, so that `type` always returns a type. |
| D9 | Types have single inheritance, and only error types use it. There is no common root type. |
| D10 | A program creates error types only (`error.new`). Records and classes are out of scope. |

## 3. Types

### 3.1 The types of the language

These are builtins of `$global`, so they need no import. As with any builtin, a
program can declare a variable of the same name, which hides it, and cannot
assign to it.

| Type | `type(v)` returns it for |
| --- | --- |
| `Nil` | `nil` |
| `Bool`, `Int`, `Float`, `Str` | the values of these types |
| `List`, `Map` | lists and maps |
| `Regex` | regular expressions |
| `Func` | functions, closures, lambdas and builtins |
| `Type` | types, `Type` itself and the error types included |
| `Iter` | every iterator: generators and those of builtins |
| `Reader` | a reader with no type of its own: `io.in()`, `stream(...)`, `take(r, n)`, `io.to_crlf(r)`, `io.from_crlf(r)`, the last also when `r` is a writer too, such as a buffer or a file |
| `Writer` | a writer with no type of its own: `io.out()`, `io.err()`, `io.from_crlf(w)` |
| `Iterable`, `Callable` | nothing: they are only for tests |

`Any`, which signatures use, is not a type value.

### 3.2 The types of packages

`accum.Accum`, `buf.Buffer`, `exec.Process`, `file.File`, `time.Time`,
`time.Duration`, `time.Location`, and the error types `error.Error`,
`error.IO`, `error.NotFound`, `error.Parse`, `error.Exec` and `error.Timeout`.

The type of an error type is `Type`, in signatures too.

### 3.3 Text, equality and fields

- The text of a type is the name that a program uses for it: `Int`,
  `time.Time`, `error.NotFound`. That is what `print`, `Str(T)` and f-strings
  give. A type that `error.new("failed to parse")` made has no name, and its
  text is `error.new("failed to parse")`.
- `==` compares identity, and so do the keys of a map: `{[Int]: "a number"}`
  works as a table by type. Types have no order.
- `T.parent` is the parent type, or nil. Only error types have one, and
  `error.Error` does not.
- `T.description` is the description of an error type. On any other type it is a
  fault, as is any other field.

The fields are read-only.

### 3.4 Errors

The rules of errors are in `specs/errors.md`. For types:

- An error has two fields, `message` and `data`. Its type is `type(e)`.
- `v is T` tests an error against an error type.
- `error.new(description, parent?)` creates a type, and returns a `Type`. A
  `parent` that is not an error type is a fault.
- A fault has no error type, and a program never holds one. The debugger does
  (`$error`): there `type($error)` is an internal type whose text is `fault`,
  and `$error is error.Error` is false.

## 4. The operator `is`

```
binary_expr = ...
            | binary_expr 'is' primary_expr
            | binary_expr 'is' 'not' primary_expr
```

`v is T` is true when one of these holds:

1. `type(v)` is `T`, or descends from `T`.
2. `T` is a capability (section 4.1) and `v` has it.

`v is not T` is the negation. The result is a `Bool`.

- `T` is evaluated after `v`, and must be a type. Anything else is a fault,
  whatever `v` is: `the right side of "is" must be a type, not Str`. So
  `v is nil` is a fault, and not a test that is quietly false: write `v == nil`
  or `v is Nil`.
- It has the precedence of the comparisons, and associates to the left:
  `a + b is Int and ok` is `((a + b) is Int) and ok`.
- The right side is a primary expression: a name, a member, an index, a call, or
  any expression in parentheses.
- `not` binds tighter than every binary operator, so `not v is T` would be
  `(not v) is T`, which is never what was meant. It is a compile error that says
  to write `v is not T`.
- `is` does not end a statement, so a line can break after it.

`type(v) == T` remains the exact test, and differs from `is` for descendants
and capabilities.

### 4.1 Capabilities

| | Values that have it |
| --- | --- |
| `Iter` | iterators |
| `Iterable` | lists, maps and iterators |
| `Reader` | readers: `file.File`, `exec.Process`, `buf.Buffer`, and those whose type is `Reader` |
| `Writer` | writers: `file.File`, `buf.Buffer`, those whose type is `Writer`, and `io.from_crlf` of a value that is a reader and a writer |
| `Callable` | functions, the types that can be called (section 6), and the writers that can: `file.File`, `buf.Buffer`, `io.out()`, `io.err()`, `io.from_crlf(w)` |

A capability describes the kind of value and not its state: a file that was
opened only for reading is a `Writer`, and a closed iterator is an `Iter`.

A parameter of type `Iter` takes more than iterators: it converts a `List` or a
`Map`, and a `Reader` parameter converts a `Str`. `is` answers about the value
itself (D4). It is the useful question for a function that takes text or a
stream, and it agrees with `type`: `type(range(3)) == Iter`.

`Iterable` is the question about iteration: `v is Iterable` tells that `for` and
an `Iter` parameter take `v`, and that `iterate(v)` gives an iterator. Every
`Iter` is an `Iterable`. The difference matters to a function that goes over its
argument twice: a `List` gives a new iterator each time, and an `Iter` only
itself.

`nil is Iterable` is false, although `for` takes nil as an empty sequence: nil has
no capability, and is only a `Nil`. An `Iter` parameter rejects it too, unless it
is an `Iter?`. A `Str` and a `Reader` are not iterables.

### 4.2 The reserved word

`is` joins `id_or_keyword`, so `{is: 1}` stays valid as a map literal. As with
`match`, `m.is` is a syntax error, and `m["is"]` works. It is reserved because
`var n is T` would otherwise conflict with the guard of a clause (`var n when
c`), where the grammar takes any identifier.

## 5. `match` and `catch`

### 5.1 Types as patterns

A value pattern whose value is a type `T` matches `v` when `v == T` or `v is T`:

```
match v {
  Int, Float { ... }
  error.NotFound { ... }          // before its parent, error.IO
  error.IO { ... }
  {name: Str, tags: [Str, ...], ...} { ... }
  Reader { ... }
}

match type(v) {                   // the exact type
  Int, Float { ... }
}
```

It is the rule of regexes (D6 of `specs/match.md`) for types. It adds to `==`
and takes nothing from it, which is why both forms above work. It follows from
the value and not from the syntax, so a type in a variable works as well. When
the subject is itself a type, the pattern `Type` matches it, whatever type it
is.

### 5.2 `var n is T`

```
pattern          = ...
                 | 'var' ID 'is' type_name
map_pattern_elem = ...
                 | 'var' ID 'is' type_name
type_name        = pattern_name | '(' expr ')'
```

It matches when `v is T`, and binds `v` to `n`. In a map pattern, `{var name is
Str}` is short for `{name: var name is Str}`. A guard may follow: `var n is Int
when n > 0`.

- `T` is evaluated each time the pattern is tried. When it is not a type, that
  is a fault, as for the operator. D8 of `specs/match.md` holds, since the
  fault does not depend on the value that is matched. `var n is nil` is a syntax
  error, since `nil` is not a name: the pattern is `nil`.
- It does not match everything, so it need not be in the last clause.
- `var _ is T` is accepted. It tests as `is` does, so unlike the pattern `T` it
  does not match the type `T` itself.
- A rest (`var others...`) takes no type.

### 5.3 `catch e is T`

```
catch_clause = 'catch' ID? '{' stmts '}'
             | 'catch' ID 'is' expr '{' stmts '}'
```

Only the word changes. `T` must be an error type, and is evaluated when the
`try` is entered, as before. Otherwise it is a fault: `catch: Int is not an error
type` for another type, and `catch: a value of type Str is not an error type` for
a value that is not a type. The parser recognizes `catch e of T` to report
`write "is" instead of "of"`, and `catch e is not T`, where `not T` would be the
expression, to report `"is not" is not valid in a catch clause`.

## 6. Calling a type

| Call | Gives |
| --- | --- |
| `Bool(v)` | false for `nil` and `false`, true for anything else |
| `Int(v)` | `v` when it is an `Int`; a `Float` without its fraction, which is a fault when an `Int` cannot hold it; a `Str` as `int.parse(v)` reads it |
| `Float(v)` | `v` when it is a `Float`; an `Int` as a `Float`; a `Str` as `float.parse(v)` reads it |
| `Str(v)` | the text that `print` writes for `v` |
| `List(iter)` | a new list of the values of `iter`; only the first value of each entry |
| `Map(iter)` | a new map of the entries of `iter`, each a key and a value; the last one wins for a repeated key |
| `Regex(s)` | the regex of the pattern `s` |
| `buf.Buffer(s = "")` | a new buffer that holds `s` |
| `accum.Accum()` | a new accumulator |
| `T(detail?, data?)` | an error, for an error type `T` |

- `Bool` and `Str` take `nil` (`Str(nil)` is `<nil>`, as `print` writes it). For
  the others `nil` is a fault, as is any value that the table does not name, such
  as `Int(true)`.
- `Int` and `Float` raise `error.Parse` for a string that is not a number. An
  invalid pattern is a fault in `Regex`.
- `Map(iter)` is the inverse of iterating a map: `Map(filter(m, f))`. An
  iterator that gives one value per entry, such as that of a list, is a fault.
  `maps.make` stays: it makes a set of the values, or calls a function that
  gives the pairs.
- `List(l)` and `Map(m)` copy, since they collect what they iterate. The copy is
  shallow.
- Calling any other type is a fault: `type time.Time cannot be called`.

A type is a `Callable`, so it goes where a function does: `map(words, Int)`,
`lines | List()`.

Some builtins make values beside the types, because they are not conversions or
they take options: `int.parse`, `float.parse`, `time.parse`, `maps.make`,
`maps.clone`, `iterate`, `stream` and `error.new`.

## 7. Implementation

### 7.1 `vm.Type`

The type is in `internal/vm/type.go`.

```go
// Type is the type of a value, and a value itself. Types are compared by
// pointer.
type Type struct {
	name   string            // "Int", "time.Time"; "" for a type of error.new
	parent *Type             // error types only
	isErr  bool              // RootErrorType or a descendant
	desc   string            // error types only
	test   func(Value) bool  // capabilities only
	ctor   NativeFunc        // nil: there is no constructor
}

func NewType(name string) *Type
func NewErrorType(name, desc string, parent *Type) *Type // nil parent: RootErrorType
func (t *Type) SetConstructor(fn NativeFunc)             // once, from an init

func (t *Type) IsA(other *Type) bool // t is other or descends from it
func (t *Type) Is(v Value) bool      // v is t (section 4)
func (t *Type) CanBeCalled() bool    // an error type, or with a constructor
func (t *Type) IsErrorType() bool
func (t *Type) Parent() *Type
func (t *Type) Desc() string

func TypeOf(v Value) *Type // NilType for nil
```

`NativeFunc` is the signature that `NewNativeFn` takes.

Every value in Go returns its type:

```go
type Value interface {
	String() string
	Type() *Type
	Traits() Traits
}
```

- `Type()` returns a package variable (`vm.IntType`, `time.TimeType`), so it
  does not allocate. `(*RuntimeError).Type()` returns its error type, or the
  internal `faultType`. `ErrType()` still returns nil for a fault, and
  `Recoverable()` does not change.
- `TypeName(v)` is `TypeOf(v).String()`, so messages say `Str`, `Float`,
  `time.Duration`.
- `SetConstructor` is separate from `NewType` because a constructor refers to
  functions that refer to the type: in one initializer, Go could report an
  initialization cycle. It panics when it is called twice.
- `Call` of an error type makes an error (section 3.2 of `specs/errors.md`).
  Otherwise it calls `ctor`, or fails when there is none.
- `*Type` implements the Go interface `Callable` whether or not it has a
  constructor. The test of the capability `Callable` looks at the constructor, so
  `time.Time is Callable` is false.
- A frame of a stack trace that is the call of a type has the text of the type
  (`<builtin>  Int`), not the type of the callable, which would be `Type` for
  all of them.
- `ValueRef` never reaches a program. Its `Type()` is an internal type, and the
  debugger writes `&Int` from the type of the content.

### 7.2 Values that claim too much

The tests of the capabilities are assertions of the Go interfaces (that of
`Iterable` takes a `vm.Iterable` or a `vm.Iterator`, since an iterator does not
implement the former), so a Go type implements only what the value can do:

- `io.in()` and `io.out()` each hold a `core.IOFile`, which has both `Read` and
  `Write`, and expose only their direction. Both keep the fast path of a copy
  between files (`fileStream`).
- `io.from_crlf` returns one of three Go types: a reader, a writer and, of a
  value that is both, such as a buffer or a file, one that is both, since the
  result can be read and can be called to write. The type of the last is
  `Reader`.
- `limitedReader`, of `take(r, n)`, has the type `Reader`, and not that of the
  reader that it wraps.

The first two also keep builtins from taking the standard input as a `Writer`:
it is an invalid argument, and not an error when it is written to.

### 7.3 Instructions

- `OpIs` is an operator of `OpEvalBinOp`. `EvalOp` handles it before anything
  else, as it does `OpMatch`, so no `Operable` sees it. `v is not T` is `OpIs`
  followed by `OpNot`.
- `evalMatch` has the rule of section 5.1: when the pattern is a `*Type`, the
  result is `pattern == value || pattern.Is(value)`.
- `var n is T` compiles to the test with `OpIs` and then the binding.
- `OpBeginTryIs`, the instruction of a typed clause, takes a `*Type` with
  `isErr`.

### 7.4 stubgen

- `Type` is a builtin stub type, `*vm.Type`. `func type(v Any?) Type`.
- **Types are exported.** A `type` declaration whose Go type belongs to the
  package (`type Time Time`) also exports the type under its name. The generated
  file declares `var TimeType = vm.NewType("time.Time")`, and the package writes
  the method: `func (t Time) Type() *vm.Type { return TimeType }`. A
  declaration that only refers to a Go type of another package (`type Duration
  ".../lib/time".Duration` in `co`) exports nothing.
- **Constructors.** A `func` with the name of a type that the spec exports is its
  constructor, and is not exported by itself. It is overloaded as any function,
  is implemented as `Buffer0`, and must return the type:

  ```
  type Buffer *Buffer
  func Buffer(init Str = `""`) Buffer
  ```

- The types of the language belong to `vm`, so `global.stubgen` exports them as
  constants, whose constructors follow the same rule:

  ```
  const Int Type = `#vm.IntType`
  func Int(v Any) Int
  ```

  The generated `init` calls `SetConstructor`. A Go program that uses `vm`
  without `lib/global` has the types, and cannot call them.

### 7.5 Documentation

- The key of the page of a type is the name of the type.
- The page of a type shows the signatures of its constructor. The `func` in the
  spec has no entity of its own: `buf.Buffer` is one key. A doc comment on it is
  a note of that signature, as on a later overload of a function (section 4.2 of
  `specs/docs.md`), and can also have `@error`. Constructors are not listed among
  the functions that take a type.
- `docs/types/` documents the types of the language, so their constants in
  `global.stubgen` take no doc comment. `Any.md` is there too, and says that
  `Any` is not a value. A test checks that the pages, without that one, and the
  exported types are the same set.
- `TestEveryBuiltinHasAnExample` also requires an example for each exported type.

### 7.6 Debugger

- `is` works in expressions, which use the same parser.
- Variables show the text of the type: `Str`, `time.Time`, `error.NotFound`. An
  error therefore has no child for its type, and an expression asks for it with
  `type($error)`.
- The output of `--json` and DAP gives the same texts.

## 8. Breaking changes

| Before | After |
| --- | --- |
| `type(v) == "list"` | `v is List` |
| `match type(v) { "Int", "float" { } }` | `match v { Int, Float { } }` |
| `e.type` | `type(e)` |
| `error.is(e, T)` | `e is T` |
| `catch e of T` | `catch e is T` |
| `int.into(v)`, `str.into(v)`, `list.into(v)`, `bool.into(v)` | `Int(v)`, `Str(v)`, `List(v)`, `Bool(v)` |
| `regex(s)` | `Regex(s)` |
| `buf.new(s)`, `accum.new()` | `buf.Buffer(s)`, `accum.Accum()` |
| a variable or a function named `is`, `m.is` | another name, `m["is"]` |

All but the first two fail loudly, most of them before the program runs. **A
comparison of `type(v)` with a string does not**: it is false, since `==` between
values of different types is false and never a fault. So the compiler reports the
direct forms, `type(x) == "..."` and `!=` with a string literal on either side,
and `match type(x)` with a string literal as a pattern of a clause, when `type`
is the builtin. A name that was stored in a variable first is not found.

The errors for `error.is`, `catch e of T` and `e.type` say what to write instead.

## 9. Left out

- **Types that a program defines**, such as records with fields and methods
  (D10). `T.parent`, `is` and callable types leave room for them.
- **A union of types**, as in `v is (Int, Float)`, and a `Number` type. `or`,
  and several patterns in a clause, do it.
- **Annotations** on variables, parameters and results.
- **Parsing a duration or a time by calling the type.** `time.Duration("1h")`
  can be added later without breaking anything.
- **The `type` attribute of `!param` and `!flag`** (`"int"`, `"[]str"`), which
  has names and syntax of its own.

## 10. Implementation and tests

`specs/types_plan.md` has the tasks that implemented it.

The tests, besides those of each function:

| Test | What it covers |
| --- | --- |
| `tests/types_test.go` | `type(v)` and `v is T` for a value of every type against every type, as one table, which is what catches a value that claims too much, with the patterns of section 5 against each value; the builtins that section 8 removes |
| `tests/is_test.go` | `is`: a fault for what is not a type, with every kind of left side, precedence, the order of evaluation, the reserved word |
| `tests/match_test.go` | types as patterns and `var n is T`, and the errors about `type(x) == "..."` |
| `tests/try_catch_test.go` | `catch e is T`, and the report of `of` |
| `lib/global/convert_test.go`, `lib/buf`, `lib/accum` | the calls of section 6 |
| `lib/global/type_test.go` | `type(v) == T`, and types as the keys of a map |
| `internal/vm/type_test.go` | `vm.Type` |
