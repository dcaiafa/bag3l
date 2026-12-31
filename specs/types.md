# Types

This document specifies types as values: what `type_of(v)` returns, the operator
`is` that tests a value against a type, how `match` and `catch` use it, and the
types that convert or construct when they are called. The error types of
`specs/errors.md` are ordinary types.

It also specifies traits: the operations that a type gives to its values, such as
being called, indexed, iterated or added. A builtin type and a type that a program
creates have them by the same mechanism.

## 1. The user's view

```
import "error"
import "file"
import "time"

print(type_of(time.now()) == time.Time)      // true
print(type_of(5), type_of("a"), type_of([])) // Int Str List

func describe(v) {
  if v is Int or v is Float {
    return "a number"
  }
  if v is not Str {
    return f"something else: {type_of(v)}"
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
  print(type_of(e) == error.NotFound)  // true
  print(e is error.IO)                 // true: NotFound descends from IO
}

var n = Int("42")
var names = users | map(&u -> u.name) | List()
```

- A **type** is a value. `type_of(v)` returns the type of `v`, and two types are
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
| D1 | `type_of(v)` returns a type, never a string. Types compare by identity. |
| D2 | `type_of(e)` of an error is its own error type: `type_of(e) == error.NotFound`. The field `e.type` is removed. |
| D3 | `is` is an operator, and a reserved word. `v is not T` is its negation. `error.is` is removed. |
| D4 | `Iter`, `Iterable`, `Reader`, `Writer` and `Callable` are types that test a capability. A value has the capability itself: a `List` is not an `Iter`, and a `Str` is not a `Reader`, although parameters of those types accept them. A `List` is an `Iterable`: a value that an iterator can be made from. |
| D5 | In a pattern, a type matches the values that are of that type, besides the type itself, as a regex matches strings. `var n is T` tests and binds. |
| D6 | A typed catch clause is `catch e is T`. `catch e of T` is a syntax error. |
| D7 | Types are callable where a conversion or a construction makes sense, and calling them is the only way to do it: `int.into`, `str.into`, `bool.into`, `list.into`, `regex`, `buf.new` and `accum.new` are removed. |
| D8 | `type_of(nil)` is `Nil`, so that `type_of` always returns a type. |
| D9 | Types have single inheritance, and only error types use it. There is no common root type. |
| D10 | A program creates error types with `error.new`. Any other type it creates with `Type(name, traits)` (D13). |

The decisions about traits and the types of a program, which sections 11 to 13
describe:

| # | Decision |
| --- | --- |
| D11 | What can be done with a value is a property of its type. A type has a set of optional functions, its **traits**, which are fixed when it is created. An operation is enabled when the type has the function for it, and the runtime calls that function with the value. |
| D12 | The capabilities of D4 are tests of traits. All the values of a type have the same ones, so every type is a `Callable`, and a value that can do more than its type gets a type of its own (`io.ReadWriter`). |
| D13 | A program creates a type by calling `Type`: `Type("Vec", {add: ..., str: ...})`. There is no new syntax. |
| D14 | A value of such a type holds one value, its **payload**, which only `unwrap(v)` gives. `v.x` works only when the type has `index`. |
| D15 | There are no methods. A package gives functions that take the value, as for every other type: `geom.norm(v)`, `v \| geom.norm()`. |
| D16 | `eq` and `cmp` are only called with two values of the type. `==` between such a value and one of another type is false without calling anything, so a pattern does not fault because of the type of the value that it is given (D8 of `specs/match.md`). |
| D17 | An arithmetic operator asks the type of the left operand, and then that of the right one. The function gets the operands in the order they are written. |
| D18 | Keys of maps, `in`, `has` and `unique` compare a value of a program's type by identity, whatever its `eq` says. |
| D19 | The truth of a value is not a trait: a condition never runs code of a type. |
| D20 | Printing calls the trait `str`. The messages of faults and the debugger do not: they never run code of the program to show a value. |
| D21 | A program can read the variables of a package that it imports, and cannot assign to them. Otherwise a package could not export a type. |

## 3. Types

### 3.1 The types of the language

These are builtins of `$global`, so they need no import. As with any builtin, a
program can declare a variable of the same name, which hides it, and cannot
assign to it.

| Type | `type_of(v)` returns it for |
| --- | --- |
| `Nil` | `nil` |
| `Bool`, `Int`, `Float`, `Str` | the values of these types |
| `List`, `Map` | lists and maps |
| `Regex` | regular expressions |
| `Func` | functions, closures, lambdas and builtins |
| `Type` | types, `Type` itself and the error types included |
| `Iter` | every iterator: generators and those of builtins |
| `Reader` | a reader with no type of its own: `io.in()`, `stream(...)`, `take(r, n)`, `io.to_crlf(r)`, and `io.from_crlf(r)` when `r` is not a writer too (when it is, the type is `io.ReadWriter`) |
| `Writer` | a writer with no type of its own: `io.out()`, `io.err()`, `io.from_crlf(w)` |
| `Iterable`, `Callable` | nothing: they are only for tests |

`Any`, which signatures use, is not a type value. A program creates other types
with `Type(name, traits)` (section 12).

### 3.2 The types of packages

`accum.Accum`, `buf.Buffer`, `exec.Process`, `file.File`, `io.ReadWriter`,
`time.Time`, `time.Duration`, `time.Location`, and the error types `error.Error`,
`error.IO`, `error.NotFound`, `error.Parse`, `error.Exec` and `error.Timeout`.

The type of an error type is `Type`, in signatures too.

### 3.3 Text, equality and fields

- The text of a type is the name that a program uses for it: `Int`,
  `time.Time`, `error.NotFound`. That is what `print`, `Str(T)` and f-strings
  give. The text of a type that a program created is the name that it was given.
  A type that `error.new("failed to parse")` made has no name, and its text is
  `error.new("failed to parse")`.
- `==` compares identity, and so do the keys of a map: `{[Int]: "a number"}`
  works as a table by type. Types have no order.
- `T.parent` is the parent type, or nil. Only error types have one, and
  `error.Error` does not.
- `T.description` is the description of an error type. On any other type it is a
  fault, as is any other field.

The fields are read-only.

### 3.4 Errors

The rules of errors are in `specs/errors.md`. For types:

- An error has two fields, `message` and `data`. Its type is `type_of(e)`.
- `v is T` tests an error against an error type.
- `error.new(description, parent?)` creates a type, and returns a `Type`. A
  `parent` that is not an error type is a fault.
- A fault has no error type, and a program never holds one. The debugger does
  (`$error`): there `type_of($error)` is an internal type whose text is `fault`,
  and `$error is error.Error` is false.

## 4. The operator `is`

```
binary_expr = ...
            | binary_expr 'is' primary_expr
            | binary_expr 'is' 'not' primary_expr
```

`v is T` is true when one of these holds:

1. `type_of(v)` is `T`, or descends from `T`.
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

`type_of(v) == T` remains the exact test, and differs from `is` for descendants
and capabilities.

### 4.1 Capabilities

| | Values that have it |
| --- | --- |
| `Iter` | iterators |
| `Iterable` | lists, maps, iterators, and the values of a program's type that has `iterate` |
| `Reader` | readers: `file.File`, `exec.Process`, `buf.Buffer`, `io.ReadWriter`, and those whose type is `Reader` |
| `Writer` | writers: `file.File`, `buf.Buffer`, `io.ReadWriter`, and those whose type is `Writer` |
| `Callable` | functions, every type, the writers (`file.File`, `buf.Buffer`, `io.ReadWriter`, `io.out()`, `io.err()`, `io.from_crlf(w)`), and the values of a program's type that has `call` |

Section 11.3 says which trait each of them tests. A capability describes the kind of
value and not its state: a file that was opened only for reading is a `Writer`, and a
closed iterator is an `Iter`.

A parameter of type `Iter` takes more than iterators: it converts a `List`, a `Map`
or a value of a program's type that has `iterate`, and a `Reader` parameter converts
a `Str` or a value of a type that has `reader`. `is` answers about the value itself
(D4). It is the useful question for a function that takes text or a stream, and it
agrees with `type_of`: `type_of(range(3)) == Iter`.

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

match type_of(v) {                // the exact type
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
| `Type(name, traits = nil)` | a new type (section 12.2) |
| `T(args...)` | a value of `T`, for a type `T` that `Type` made (section 12.2) |
| `T(detail?, data?)` | an error, for an error type `T` |

- `Bool` and `Str` take `nil` (`Str(nil)` is `<nil>`, as `print` writes it). For
  `Int`, `Float`, `List`, `Map`, `Regex` and `Type`, `nil` is a fault, as is any
  value that the table does not name, such as `Int(true)`.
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
	test   func(*Type) bool  // capabilities only
	ctor   NativeFunc        // nil: there is no constructor

	traits    Traits // the operations of the values (section 13.1)
	hasTraits bool   // SetTraits has been called
}

func NewType(name string) *Type
func NewErrorType(name, desc string, parent *Type) *Type // nil parent: RootErrorType
func (t *Type) SetConstructor(fn NativeFunc)             // once, from an init
func (t *Type) SetTraits(tr Traits)                      // once, from an init
func (t *Type) Traits() Traits                           // a copy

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
- The table of `Type` has `call`, so every type is a `Callable`, also one that
  has no constructor. `CanBeCalled` says whether a call of a type can succeed,
  which the debugger uses for breakpoints. It is not what `is Callable` tests.
- A frame of a stack trace that is the call of a type has the text of the type
  (`<builtin>  Int`), not the type of the callable, which would be `Type` for
  all of them.
- `ValueRef` never reaches a program. Its `Type()` is an internal type, and the
  debugger writes `&Int` from the type of the content.

### 7.2 Values that claim too much

The tests of the capabilities read the table of the type of a value (section
11.3), so all the values of a type have the same ones. The table of a type has
what all its values can do, and no more, and a value that can do more than its
type gets a type of its own:

- `io.in()` and `io.out()` each hold a `core.IOFile`, which has both `Read` and
  `Write`, and expose only their direction. Both keep the fast path of a copy
  between files (`fileStream`). Their types, `Reader` and `Writer`, have no
  operation of the other direction, so a builtin does not take the standard input
  as a `Writer`: it is an invalid argument, and not an error when it is written
  to.
- `io.from_crlf` returns one of three Go types: a reader, a writer and, of a
  value that is both, such as a buffer or a file, one that is both, whose type is
  the exported `io.ReadWriter`, since the result can be read and can be called to
  write.
- `limitedReader`, of `take(r, n)`, has the type `Reader`, and not that of the
  reader that it wraps.

### 7.3 Instructions

- `OpIs` is an operator of `OpEvalBinOp`. `EvalOp` handles it before anything
  else, as it does `OpMatch`, so no `Op` of a type sees it. `v is not T` is
  `OpIs` followed by `OpNot`.
- `evalMatch` has the rule of section 5.1: when the pattern is a `*Type`, the
  result is `pattern == value || pattern.Is(value)`.
- `var n is T` compiles to the test with `OpIs` and then the binding.
- `OpBeginTryIs`, the instruction of a typed clause, takes a `*Type` with
  `isErr`.

### 7.4 stubgen

- `Type` is a builtin stub type, `*vm.Type`. `func type_of(v Any?) Type`.
- **Types are exported.** A `type` declaration whose Go type belongs to the package
  (`type Time Time`) also exports the type under its name. The generated file
  declares `var TimeType = vm.NewType("time.Time")`, and the package writes the
  method, `func (t Time) Type() *vm.Type { return TimeType }`, and gives the type its
  table with `SetTraits`, in an `init`. A declaration that only refers to a Go type
  of another package (`type Duration ".../lib/time".Duration` in `co`) exports
  nothing.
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

- Section 13.4 has the parameters of type `Callable`, `Iter`, `Reader` and
  `Writer`.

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
  `type_of($error)`.
- The output of `--json` and DAP gives the same texts.

## 8. Breaking changes

| Before | After |
| --- | --- |
| `type(v)` | `type_of(v)` |
| `type(v) == "list"` | `v is List` |
| `match type(v) { "Int", "float" { } }` | `match v { Int, Float { } }` |
| `e.type` | `type_of(e)` |
| `error.is(e, T)` | `e is T` |
| `catch e of T` | `catch e is T` |
| `int.into(v)`, `str.into(v)`, `list.into(v)`, `bool.into(v)` | `Int(v)`, `Str(v)`, `List(v)`, `Bool(v)` |
| `regex(s)` | `Regex(s)` |
| `buf.new(s)`, `accum.new()` | `buf.Buffer(s)`, `accum.Accum()` |
| a variable or a function named `is`, `m.is` | another name, `m["is"]` |

All of them fail loudly, most of them before the program runs. **A
comparison of `type_of(v)` with a string does not**: it is false, since `==` between
values of different types is false and never a fault. So the compiler reports the
direct forms, `type_of(x) == "..."` and `!=` with a string literal on either side,
and `match type_of(x)` with a string literal as a pattern of a clause, when `type_of`
is the builtin. A name that was stored in a variable first is not found.

The errors for `error.is`, `catch e of T` and `e.type` say what to write instead.

The traits of section 11 change these:

| Before | After |
| --- | --- |
| `it()` of an iterator takes its next value | a fault, `cannot call "Iter"`: write `next(it)`, which also tells whether there was a value |
| the type of `io.from_crlf` of a reader and writer is `Reader` | `io.ReadWriter` |
| `time.Time is Callable` is false, as for any type with no constructor | true: every type is a `Callable` |
| a call of `Type` is a fault | it creates a type |
| `d == 0` and `0 == d` are false for a duration `d` of zero | true, so it also matches the pattern `0` |
| `close(v)` of a `Writer` with nothing to close is a fault for some | it does nothing |
| `discard("abc")` is a fault | it is accepted |
| `io.from_crlf(w)(r)` leaves `r` open | it closes `r` |
| `l[1:nil]` is a fault | `l[1:]` |
| `"abc"[0] = 1` says `cannot modify Str`, `Int.x = 1` `Int is read-only` | `Str is read-only`, `Type is read-only` |

The texts of the faults of the operators are those of section 11.4. `unwrap` is a
new name of `$global`, which a program can hide.

For Go code outside the repository that implements `vm.Value`, this is a breaking
change: a type registers the table of its operations (section 13.1) instead of
implementing interfaces.

## 9. Left out

- **Methods and declared fields** of the types that a program creates (D14, D15).
  Section 12.6 has what else those types leave out.
- **A union of types**, as in `v is (Int, Float)`, and a `Number` type. `or`,
  and several patterns in a clause, do it.
- **Annotations** on variables, parameters and results.
- **Parsing a duration or a time by calling the type.** `time.Duration("1h")`
  can be added later without breaking anything.
- **The `type` attribute of `!param` and `!flag`** (`"int"`, `"[]str"`), which
  has names and syntax of its own.

## 10. Tests

The tests, besides those of each function:

| Test | What it covers |
| --- | --- |
| `tests/types_test.go` | `type_of(v)` and `v is T` for a value of every type against every type, as one table, which is what catches a value that claims too much, or two values of one type that do not have the same capabilities, with the patterns of section 5 against each value; the builtins that section 8 removes |
| `tests/is_test.go` | `is`: a fault for what is not a type, with every kind of left side, precedence, the order of evaluation, the reserved word |
| `tests/match_test.go` | types as patterns and `var n is T`, and the errors about `type_of(x) == "..."` |
| `tests/try_catch_test.go` | `catch e is T`, and the report of `of` |
| `lib/global/convert_test.go`, `lib/buf`, `lib/accum` | the calls of section 6 |
| `lib/global/type_test.go` | `type_of(v) == T`, and types as the keys of a map |
| `tests/operators_test.go` | section 11.4 for each pair of builtin types, in both orders |
| `tests/iter_test.go`, `tests/debugger_native_call_test.go` | taking the values of an iterator with `next`, and that `it()` is a fault |
| `tests/program_types_test.go`, `tests/program_types_ops_test.go` | each function of section 12.3: called with the right arguments, missing, returning the wrong type, throwing, blocking, and recursing without end; `eq` and `cmp` with another type, with nil and in a pattern; `v[k]?` with and without `has` |
| `tests/program_types_builtins_test.go` | values of the types of a program given to the builtins, with several traits too, and the functions that the builtins call |
| `lib/core/path_expr_test.go` | a path through values of builtin types and of a program's types |
| `tests/package_vars_test.go` | reading a variable of a package, its value after the package changes it, and the compile error for an assignment |
| `lib/global/traits_test.go`, `lib/global/unwrap_test.go` | the builtins that use a trait, their errors, and `unwrap` |
| `internal/vm/type_test.go`, `internal/vm/traits_test.go` | `vm.Type`, `SetTraits`, and the tables of the types of `vm` |
| `internal/debugger/program_types_test.go` | that showing, completing and watching a value of a program's type runs no code of the program |

## 11. Traits

### 11.1 The rule

A type has a set of **traits**: optional functions, one for each operation that a
value can support. They are given when the type is created, and never change. To
apply an operation to `v`, the runtime looks for the function in `type_of(v)`:

- if the type has it, the runtime calls it with `v`, and what it returns is the
  result of the operation;
- if not, the operation is not enabled, which is a fault: `cannot call "Int"`.

So a value cannot do more or less than its type says, and the question `v is
Callable` is answered by the type alone, without running anything.

The function of a builtin type is written in Go, and that of a program's type in
Bag3l (section 12). Nothing else differs between them.

`nil` has no traits. The operations that take it (`for`, `len`, `==`, an `Iter?`
parameter) decide that by themselves.

### 11.2 The traits

| Trait | Enables | Builtin types that have it |
| --- | --- | --- |
| `str` | the text that `print`, `Str(v)`, f-strings and formats write | all; only `List` and `Map` need a function for it, and the text of the others is their `String()` |
| `call` | `v(...)`, a `Callable` parameter | `Func`, `Type`, `Writer`, `io.ReadWriter`, `buf.Buffer`, `file.File` |
| `index` | `v[k]`, `v.name` | `List`, `Map`, `Str`, `Type`, the error types |
| `set_index` | `v[k] = x`, `v.name = x` | `List`, `Map` |
| `slice` | `v[a:b]` | `List`, `Str` |
| `len` | `len(v)` | `List`, `Map`, `Str`, `buf.Buffer` |
| `has` | `has(v, k)`, and `v[k]?` (section 12.4) | `Map` |
| `iterate` | being an `Iterable`: `for`, `[v...]`, `iterate(v)`, an `Iter` parameter | `List`, `Map`, and `Iter`, which gives itself |
| `reader` | a `Reader` parameter | `Str`, `Reader`, `io.ReadWriter`, `buf.Buffer`, `file.File`, `exec.Process` |
| `writer` | a `Writer` parameter | `Writer`, `io.ReadWriter`, `buf.Buffer`, `file.File` |
| `close` | `close(v)` | `Iter`, `Reader`, `Writer`, `io.ReadWriter`, `file.File`, `exec.Process` |
| `eq` | `==`, `!=` | `Bool`, `Int`, `Float`, `Str`, `time.Time`, `time.Duration` |
| `cmp` | `<`, `<=`, `>`, `>=`, and so `sort`, `min`, `max` | `Int`, `Float`, `Str`, `time.Time`, `time.Duration` |
| `add`, `sub`, `mul`, `div`, `mod`, `neg` | `+`, `-`, `*`, `/`, `mod(a, b)`, `-v` | the numbers, `Str` (`add`), `time.Time` and `time.Duration` (some of them) |

- **Without `eq`**, `==` is identity. It is never a fault.
- **`has` without the trait** goes over the values of a type that has `iterate`, as
  for a `List`.
- The **`close`** of `Reader` and of `Writer` does nothing for a value that has
  nothing to close, such as `take("abc", 1)`.

### 11.3 Capabilities

| `v is ...` | is true when |
| --- | --- |
| `Callable` | the type of `v` has `call` |
| `Iterable` | it has `iterate` |
| `Writer` | it has `writer` |
| `Reader` | it has `reader`, and its values are readers themselves |
| `Iter` | it is `Iter` |

The condition on `Reader` keeps D4: a reader can be made from a `Str`, and a `Str`
is not one.

No trait makes a value an `Iter`. `iterate` returns an iterator over the value, so a
type of a program that has it is an `Iterable`: `for x in v` works, and `next(v)` is a
fault, as for a `List`. Write `next(iterate(v))`.

These consequences of D12 are visible:

- `T is Callable` is true for every type `T`, since a type is a value of `Type`. A
  call of a type that cannot be called, such as `time.Time`, is still a fault, and a
  `Callable` parameter takes it.
- An iterator is not a `Callable`, and `it()` is a fault: `next(it)` is the way to
  take a value, and it tells whether there was one.
- `io.from_crlf(x)` of a value that can be read and written, such as a buffer,
  returns an `io.ReadWriter`, an exported type, which is a `Reader`, a `Writer` and a
  `Callable`.

There are no names for the other traits, such as a `Closer` or an `Indexable`.

### 11.4 Operators

`a op b`, where `op` is arithmetic, a comparison, `==` or `!=`, is evaluated as
follows:

1. If neither operand is nil, the type of `a` is asked. If it has a function for the
   operator and takes a `b` of that type, that function gives the result.
2. Otherwise, if the type of `b` is another one, it is asked the same way, and takes
   or refuses an `a` of that type.
3. Otherwise `==` is identity, and any other operator is a fault: `operation not
   supported between Int and Vec`.

So no function is called for a nil operand: `v == nil` is false unless `v` is nil,
and arithmetic with nil is a fault.

The function always gets `(a, b)` as they are written, so for `2 * v` that of
`Vec` is called with `(2, v)`. Only a Go function can refuse an operand, which is
how `2 * v` gets past `Int`. A function of a program is final: once it is called,
its result or its error is that of the operator.

A unary minus asks the type of its operand, with no right operand, and its fault is
`operation not supported for Vec`. `!=` is the negation of `==`, and `a += b` is
`a = a + b`: neither has a function of its own.

For the builtin types:

- `Int` and `Float` share one function. Two `Int`s have the operators of `Int`, an
  `Int` with a `Float`, in either order, those of `Float`, and any other operand is
  refused, for `==` too, so that the type of the other operand is asked. So
  `1 == 1.0` is true.
- A `time.Duration` takes a zero `Int` as the zero duration, on either side, for
  `+`, `-`, `==` and the comparisons. So a zero `Int` is equal to the zero duration,
  on either side, and `d > 0` asks whether `d` is positive. Any other `Int` is equal
  to no duration.

## 12. The types of a program

### 12.1 The user's view

In the package `geom`:

```
var Vec = Type("geom.Vec", {
  new: func(x, y) { return {x: x, y: y} },
  str: func(v) { return f"({v.x}, {v.y})" },
  index: func(v, key) { return unwrap(v)[key] },
  eq: func(a, b) { return a.x == b.x and a.y == b.y },
  add: func(a, b) { return Vec(a.x + b.x, a.y + b.y) },
  neg: func(v) { return Vec(-v.x, -v.y) },
  mul: func(a, b) {
    if a is Vec {
      return Vec(a.x * b, a.y * b)
    }
    return Vec(a * b.x, a * b.y)
  },
})

func dot(a, b) {
  return a.x * b.x + a.y * b.y
}
```

And in a program:

```
import "//geom"

var v = geom.Vec(1, 2)

print(v + geom.Vec(3, 4))             // (4, 6)
print(2 * v, -v)                      // (2, 4) (-1, -2)
print(v == geom.Vec(1, 2))            // true
print(type_of(v), v is geom.Vec)      // geom.Vec true
print(v | geom.dot(v))                // 5
v.x = 5                               // a fault: Vec has no set_index
```

A collection, whose function `iterate` is a generator:

```
var Stack = Type("Stack", {
  new: func() { return [] },
  len: func(s) { return len(unwrap(s)) },
  iterate: func(s) {
    var items = unwrap(s)
    var i = len(items) - 1
    while i >= 0 {
      yield items[i]
      i -= 1
    }
  },
})
```

### 12.2 Creating a type

`Type(name, traits = nil)` returns a new type.

- `name` is the text of the type (section 3.3). It should be what a program writes
  for it, with the package: `"geom.Vec"`. It identifies nothing: two calls give two
  types, whatever their names. An empty name is a fault.
- `traits` is a map from the names of section 12.3 to functions. A key that is not
  one of them is a fault, which catches a misspelled name, and so is a value that is
  not a `Callable`. The map is read once: changing it later changes nothing.
- `Type("Token")` is a type with no operations. Its values are still useful to
  compare by identity.
- `T.parent` is nil: these types do not inherit (D9), and an error type is still
  made with `error.new`.

**Values.** `T(args...)` calls the function `new` with the arguments, and returns a
value of `T` whose payload is what `new` returned. `new` returns the payload and not
a value of `T`. A type with no `new` takes one argument, which is the payload.

`unwrap(v)` is a builtin that returns the payload of `v`. A `v` whose type was not
created by `Type(...)` is a fault. The payload of a value never changes, but it can
be a map or a list, whose content does. Hiding it is a convention, and not a
protection: any code that has the value can call `unwrap`, as only the code of the
type should.

**A type that names itself.** `Vec` appears in its own functions. That works for a
variable of a package or of a program with a `main`, where the order of the
declarations does not matter. In script form, and inside a function, a variable is
not visible in its own initializer, so it is declared first:

```
var Vec
Vec = Type("Vec", {
  add: func(a, b) { return Vec(unwrap(a) + unwrap(b)) },
})
```

### 12.3 The functions

| Name | Called as | Must return |
| --- | --- | --- |
| `new` | `new(args...)` | the payload |
| `str` | `str(v)` | a `Str` |
| `call` | `call(v, args...)` | as many values as the call needs |
| `index` | `index(v, key)` | the value |
| `set_index` | `set_index(v, key, value)` | nothing |
| `slice` | `slice(v, begin, end)`; an omitted `begin` is 0, and an omitted `end` is nil | the value |
| `len` | `len(v)` | an `Int` that is not negative |
| `has` | `has(v, key)` | a `Bool` |
| `iterate` | `iterate(v)` | an `Iter`, a `List` or a `Map` |
| `reader` | `reader(v)` | a `Reader` or a `Str` |
| `close` | `close(v)` | nothing |
| `eq` | `eq(a, b)`, both of the type | a `Bool` |
| `cmp` | `cmp(a, b)`, both of the type | an `Int`: negative, zero or positive, as `a` is before, equal to or after `b` |
| `add`, `sub`, `mul`, `div`, `mod` | `add(a, b)`, at least one of the type | the value |
| `neg` | `neg(v)` | the value |

A result of another type is a fault that names the function: `geom.Vec: "len" must
return an Int, not Str`.

An error that a function raises leaves the operation unchanged, with its type and
its stack (D11 of `specs/errors.md`). So an operator can raise an error that a `try`
catches, if the function of the type throws it.

### 12.4 Notes on some of them

- **`index` and `?`.** `v[k]` gives whatever `index` returns, nil included. To say
  that a key is missing, `index` fails, as `unwrap(v)[key]` does for a map. For
  `v[k]?`, if the type has `has`, the runtime calls it first, and the result is nil
  when it returns false. A type without `has` gets the same call for `v[k]?` as for
  `v[k]`.
- **A path**, such as `".name"` for `sort`, `unique`, `mapreduce` and `accum.pick`
  (`core.PathExpr`), leads nowhere, which gives nil, where a value of a builtin type
  cannot give the key or cannot be indexed. A value of a program's type without
  `index` has no key either. With `index`, the path asks `has` first when the type
  has it, and false means that there is no key. An error of `has` or `index` leaves
  the call, and is never taken for a missing key: they run code of the program,
  which can raise anything.
- **`v.f(x)`** is an index and then a call, as for a map. `v` is not passed (D15).
- **`iterate`** is called each time an iterator is needed, so it should return a new
  one. The iterator is closed as any other. `v` is not.
- **`reader`** makes a reader, as from a `Str`, so `v is Reader` is false. The
  builtin that asked closes that reader, and not `v`.
- **`close`** is only called by `close(v)`. In particular it is not called when the
  program ends, as no code of the program can run then: use `defer close(v)`. A
  second `close(v)` calls it again.
- **`eq`** is not called for a value and itself, which are equal, nor for values of
  two types, which are not. `deep_equal` uses it for the values inside lists and
  maps. An error that it raises leaves `==`, and also the `match` whose pattern
  made the comparison.
- **`cmp`** does not give `==`: a type with an order normally has `eq` too.
- **`str`** is also called for a value inside a list or a map, and by `stream`,
  `str.join`, `print_table` and `json.encode`, which write the text of a value that
  they do not know. Without it the text is the name in angle brackets: `<geom.Vec>`.
- **A pattern of a list or a map** does not look inside a value of the type, whatever
  its traits are. Write `var v is Vec when v.x > 0`.
- **An overloaded builtin** takes a value with several traits as the first of these
  that it has an overload for: its own type, `Callable`, `Writer`, `Iter`, `Reader`,
  `Any`. So `take(v, 3)` gives an iterator when the type has `iterate` and
  `reader`. `discard(v)` takes an `Iterable` first, and then what is readable.

### 12.5 The variables of a package

A package exports a type by declaring a variable that holds it. `pkg.name` gives the
current value of the package-level variable `name` of an imported package. Assigning
to it is a compile error, as for a function. The package itself can still assign to it.

All of them are visible, as all the functions are. The initializers of a package run
before those of the packages that import it.

### 12.6 Left out

- **Methods, and declared fields** (D14, D15). `fields: ["x", "y"]` can be added as a
  key of the map without breaking a program.
- **A `type` statement.** It would be another way to write the call of `Type`, and can
  come later.
- **Inheritance**, and copying the traits of another type. The map of traits is an
  ordinary map, so `maps.union` builds one from another.
- **A function that declines an operand**, so that the type of the right one is asked.
  A `mul` that is given something it cannot multiply fails.
- **`writer`** for the types of a program. A `Writer` is given bytes in pieces, which
  is a poor fit for a function of Bag3l, and a `buf.Buffer` covers most uses.
- **A hash**, for equal values to be the same key of a map (D18). Use a key such as
  `Str(v)`.
- **Truth** (D19), and a trait to encode a value as JSON.

## 13. Implementation of traits

### 13.1 `vm.Traits`

A type has a table of functions, in `internal/vm/traits.go`:

```go
// Traits are the operations of the values of a type. A nil function is an
// operation that they do not have.
type Traits struct {
	Str      func(m *VM, v Value) (string, error)
	Call     func(m *VM, v Value, args []Value, nRet int) ([]Value, error)
	Index    func(m *VM, v, key Value) (Value, bool, error)
	SetIndex func(m *VM, v, key, value Value) error
	Slice    func(m *VM, v, begin, end Value) (Value, error)
	Len      func(m *VM, v Value) (int, error)
	Has      func(m *VM, v, key Value) (bool, error)
	Iterate  func(m *VM, v Value) (Iterator, error)
	Reader   func(m *VM, v Value) (Reader, error)
	Writer   func(m *VM, v Value) (Writer, error)
	Close    func(m *VM, v Value) error

	// Op evaluates an operator, a unary one with a nil right. It returns
	// ErrOperationNotSupported for operands that it does not take.
	Op func(m *VM, op Op, left, right Value) (Value, error)

	// IsReader says that the values are readers themselves (`v is Reader`), and
	// not only values that a reader can be made from.
	IsReader bool
}

func (t *Type) SetTraits(tr Traits) // once, from an init
func (t *Type) Traits() Traits      // a copy, for other packages
```

- `Value` has `String()` and `Type()`. `String()` is the text for Go code: messages
  and the debugger. It takes no VM and runs no code of the program.
- `SetTraits` is separate from `NewType` for the reason that `SetConstructor` is
  (section 7.1). It panics when it is called twice. `NewErrorType` gives every error
  type the same table, and `faultType` has it too, for `$error`.
- The function of a builtin type works with a nil `*VM`, unless it calls code of the
  program: tests and the debugger pass nil.
- `Str` is nil for a type whose text is `String()`. Only `List` and `Map`, whose text
  has that of their elements, and the types of a program with a `str` set it.
- Operators have one function in Go, because the operators of a type share their
  checks. Its cases say which of `eq`, `cmp`, `add`, ... the type has.
- `Op` gets the operands as they are written, so it cannot assume that `left` is of
  its own type. It refuses an operand that it does not take by returning
  `ErrOperationNotSupported` itself, for `==` too: `Int` must not answer false for a
  `Duration`, or the `Duration` is not asked. The VM compares that error with `==`,
  and never with `errors.Is`: an error that only wraps it is the failure of an
  operator that was evaluated, such as one in the body of the `add` of a program,
  and leaves as it is. No `Op` sees `OpNE`, `OpMatch` or `OpIs`.
- **`Iterator`, `Reader` and `Writer` are Go interfaces.** They are what a trait
  returns, and what `io.Copy` and the natives work with, so the fast paths of files
  are not touched. `vm.Closer` is for `RegisterCloser`.

These functions apply the operations to a value:

```go
func (m *VM) EvalOp(op Op, left, right Value) (Value, error)
func (m *VM) ToText(v Value) (string, error) // print, Str, $concat, $format, stream, ...
func (m *VM) Index(v, key Value, optional bool) (Value, error)
func (m *VM) SetIndex(v, key, value Value) error
func (m *VM) Slice(v, begin, end Value) (Value, error)
func (m *VM) CloseValue(v Value) error
func MakeIterator(m *VM, v Value) (Iterator, error) // empty for nil
func MakeReader(m *VM, v Value) (Reader, error)     // empty for nil
func MakeWriter(m *VM, v Value) (Writer, error)
func CallWriter(m *VM, w io.Writer, args []Value) ([]Value, error)
func CloseReader(r io.Reader) error
func IsCallable(v Value) bool // and IsIterable, IsReadable, IsWritable, IsIndexable
```

- The predicates say whether the type of `v` has the function, and all of them are
  false for nil.
- `EvalOp` applies section 11.4. Its faults are plain errors that wrap
  `ErrOperationNotSupported`.
- `ToText` gives `<nil>` for nil, what `Str` of the type gives if it is set, and
  `String()` otherwise. The formatter of lists and maps takes the function that
  writes an element, `ToText` or `ToString` (which is `String()`), and keeps its
  first error.
- `Index` fails with `cannot index nil value`, `type T is not indexable` or `cannot
  index value with key "k"`. With `optional`, as for `v[k]?`, nil and a missing key
  give nil, and `Has`, if the type has it, is asked first. `SetIndex` of a type that
  has `Index` and no `SetIndex` fails with `T is read-only`, and of one with neither
  with `type T is not indexable`. `Slice` fails with `cannot slice "T"`, and a nil
  end is the end of the value, while a nil begin is a fault.
- `CallWriter` is the call of a writer, `out(r)`: it makes a reader of `r`, copies
  it and closes it. A value that is not readable is `ErrWriterCallUsage`, and the
  error of the `reader` function of a readable one is returned as it is. The call of
  every value of type `Writer`, `buf.Buffer` and `io.ReadWriter` is this one. A
  `file.File` has a function of its own, which leaves open a reader that the
  program passes.

A native that has a `Callable` parameter gets a `vm.Value`, and calls it with
`VM.Call`. The callee of a native frame is a `vm.Value` too, since a value of a
program's type can be called and implements no interface for it: `frame.extFn`,
`FrameCrumb.extFn`, `DebugCoroutineInfo.BlockedIn`, `DebugFrameInfo.Native` and the
parameter of `Debugger.OnNativeCall`.

### 13.2 The interpreter

- **Fast paths.** Before looking at the table, `EvalOp` handles two `Int`s, `Float`s,
  `Str`s or `Bool`s, `Index` and `SetIndex` handle `*List` and `*Map`, `Slice`
  handles `*List`, and `call` handles `*Closure`, `*Fn` and `*NativeFn`, each with a
  switch on the Go type. They give the results of the table, and are only there for
  speed.
- `call` has no case for an iterator. `iterNext`, which `next`, `for` and the
  natives use, does not go through `call`.
- `OpLoadIndex`, `OpStoreIndex`, `OpSlice`, `OpMakeIter` and
  `OpArrayExpandElemNoPop` go through the table.
- The compiler pushes nil for an omitted end of a slice, and 0 for an omitted begin.
- A trait function runs on the goroutine of the running coroutine. A native must not
  call one inside `VM.Block`, or from a goroutine of its own.
- An operator can run code of the program, and so block. Another coroutine can run in
  the middle of `a + b`, `print(v)` or `sort(vs)`.
- The operands stay on the stack while the function runs, and `VM.Call` reserves its
  own room, so `computeMaxStack` has nothing to count for it. The recursion of a
  trait function ends in `ErrStackOverflow`, as any other.

### 13.3 The values of a program

```go
// Object is a value of a type that a program created.
type Object struct {
	typ     *Type
	payload Value
}

func NewProgramType(name string, traits *Map) (*Type, error)
```

`NewProgramType` checks the map, and builds a `Traits` whose functions call those of
the program with `VM.Call` and check the results. Only the fields with a function are
set. It sets `Op` when the map has any of the operators, and that function applies
D16 before it calls `eq` or `cmp`. The result of `iterate` or `reader` is tested by
what it is, and not by whether an iterator or a reader can be made from it: a
function that returns its own argument would otherwise recurse in Go, where no check
of the depth stops it. The `String()` of an `Object` is the name of its type in angle
brackets. The rest of the VM does not know that these types are different, except for
`unwrap`.

`global.stubgen` declares `func Type(name Str, traits Map? = nil) Type`, the
constructor of `Type`, and `func unwrap(v Any) Any`.

### 13.4 stubgen

The wrappers that stubgen generates choose an overload for a `Callable`, `Writer`,
`Iter` or `Reader` parameter by asking the type of the value. They first switch on
the Go types of the other parameters, and then, in the default case, ask
`vm.IsCallable`, `vm.IsWritable`, `vm.IsIterable` and `vm.IsReadable`, in the order
of section 12.4.

Making an iterator or a reader can fail, since `iterate` and `reader` can raise. The
arguments are converted once the overload is chosen, from left to right, with
`vm.MakeIterator` and `vm.MakeReader`, whose error the wrapper returns.

### 13.5 The variables of a package

- `CompiledPackage` has the names of its globals, `Globals map[string]int`, next to
  `Symbols`. `Import.GetSymbol` looks there after `Symbols`, and returns a read-only
  symbol, an `ImportedVarSymbol`.
- The instruction `OpLoadPkgGlobal` loads global `op1` of the package `Deps[op2]`.
  `OpLoadGlobal` only reaches the package of the running function.
- The expressions of the debugger, and its completion, have these names too.

### 13.6 Debugger

- A value of a program's type is shown as `<geom.Vec>`, with its type, and one
  read-only child, `payload`. The debugger does not call `str`. The expression `Str(v)`
  does, since evaluating it runs the program's code on request. Completion does not
  index such a value either.
- A watchpoint compares such values by identity. It runs no `Op` that runs code of
  the program.
- Stepping into `a + b` stops in the function of the type, and stepping over it does
  not.

### 13.7 Natives and the functions of a type

A function of a type can be one of a program, so a native that applies an operation
has to know what it can do:

- It can fail, with an error or a fault. An error of a trait function is never
  replaced by another result, such as a missing key or "not iterable". A native that
  would do that for a value that cannot be iterated or read asks first
  (`vm.IsIterable`, `vm.IsReadable`), and returns the error of the function
  unchanged, as `flatten`, `discard`, `has` and `CallWriter` do.
- It can block, and another coroutine can run meanwhile.
- It can call deep enough for the operand stack to be replaced by a larger one, so
  the `args` of the native can be a slice of the old one.
- It can change what the native is reading. `ForEach` of a map cannot go on from an
  entry that was deleted, so `ToText`, `deep_equal` and `json.encode` go over a copy
  of the entries. A list is read by index, and its length asked again for each
  element. All the arguments of a `print` are made into text before anything is
  written.
- The reader that `MakeReader` gives for a value that is not a reader itself has no
  owner but the native that asked for it. That native closes it once it is done
  with it, also when it fails (`vm.CloseMadeReader`).
