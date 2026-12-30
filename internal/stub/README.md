# stubgen

stubgen generates Go boilerplate code for writing bag3l builtin packages. It handles argument parsing, type checking, function overload resolution, and creates the export table.

## Usage

Add a go:generate directive to your package:

```go
//go:generate go run ../../internal/stub/stubgen mypackage.stubgen
```

Then run `go generate` to create `mypackage.stubgen.go`.

If the generator fails after the file parsed (a declaration that the check pass
rejects, or a panic while emitting), it leaves `mypackage.stubgen.go` empty,
which breaks the build of the package: restore it with
`git checkout -- mypackage.stubgen.go`, fix the declaration, and run
`go generate` again. A syntax error leaves the file as it was.

## Language Reference

A `.stubgen` file may have `//` comments, which run to the end of the line. The
generator ignores them. A `#` outside a string is a lexical error
(`unexpected character`), and a `//` inside a string is part of the string.

A run of comment lines that ends on the line just before a `package`, `const`,
`type`, `struct` or `func` declaration, or a struct field (no blank line
between), is its doc comment, which the documentation tool reads. Any other
comment is a plain comment, and so is one that follows code on its line
(`func f() // note`). `specs/docs.md` section 4 has the rules.

### Package Declaration

Every stubgen file must start with a package declaration:

```
package "packagename"
```

### Imports

Import Go packages for use in constant expressions:

```
import gotime "time"
import libtime "github.com/dcaiafa/bag3l/lib/time"
```

The alias is used with the `#` prefix in constant expressions.

### Type Declarations

Map a bag3l type name to a Go type:

```
type File *File
type Time Time
type Duration Duration
```

Here `File` is a pointer to the package's own `File` struct, while `Time` and
`Duration` are its own `Time` and `Duration` structs, not pointers.

For external types, use the full package path:

```
type Time "github.com/dcaiafa/bag3l/lib/time".Time
```

The other declarations can name a type that is declared after them.

#### Exported Types

A `type` whose Go type is the package's own, one with no package path, is also
exported: a program has the type as a value under its name. The generated file
declares it, with the text `<package>.<Name>`, where the package is the last
element of its path, and the package gives its values that type:

```
type Buffer *Buffer
```

```go
// Generated: var BufferType = vm.NewType("buf.Buffer")

func (b *Buffer) Type() *vm.Type { return BufferType }
```

A type of another package, such as `type Duration ".../lib/time".Duration`, and
a `struct` export nothing. A spec cannot declare a `type` and a `const` with the
same name.

#### Constructors

A `func` with the name of an exported type is its constructor: a call of the
type calls it, and it is not exported by itself. It is overloaded and
implemented as any function (`Buffer0`, `Buffer1`, ...), and every overload
must return the type, and nothing else:

```
type Buffer *Buffer
func Buffer(init Str = `""`) Buffer
```

The types of the language belong to `vm`, and a spec exports one as a constant
of type `Type`. A `func` with the name of such a constant is the constructor of
its type, by the same rules:

```
import vm "github.com/dcaiafa/bag3l/internal/vm"

const Int Type = `#vm.IntType`
func Int(v Any) Int
```

The generated `init` gives each type its constructor, with `SetConstructor`.

A `func` with the name of a type that the spec only refers to, or of a `struct`,
is an ordinary function.

### Struct Declarations

Declare structs that convert from bag3l Maps:

```
struct OpenOptions {
  read Bool
  write Bool
  append Bool
  create Bool
}
```

This generates a Go struct with a `FromMap` method that parses a `*vm.Map` into the struct. Field names in bag3l use snake_case, and the generated Go struct capitalizes only the first letter: `page_size` is the field `Page_size`. A field cannot be of a [wide type](#wide-types).

### Constant Declarations

Export constant values:

```
const HOUR Duration = `NewDuration(#gotime.Hour)`
const MINUTE Duration = `NewDuration(#gotime.Minute)`
```

The value is a raw string containing a Go expression. Use `#alias` to reference imported packages.
A constant of type `Type` is a type, which can have a [constructor](#constructors).

### Function Declarations

Declare exported functions:

```
func create(name Str) File
func now() Time
func parse(v Str, layout Str = `"2006-01-02T15:04:05Z07:00"`) Time
```

#### Names

A function name is an identifier or any keyword of the stubgen language
(`const`, `func`, `import`, `nil`, `package`, `struct`, `type`):

```
func type(v Any?) Type
```

The generated Go names stay valid identifiers: the wrapper is `_type` and the
implementation is `type0`. Only function names may be keywords; parameters,
struct fields, types, constants and import aliases must be identifiers.

Stubgen accepts all seven, but a bag3l program can call only `type`, `const`,
`package` and `struct` through `pkg.name()`. `func`, `nil` and `import` are
keywords of bag3l too and do not parse there (`pkg.func()` is a syntax error),
so a program cannot call a function with one of those names.

Do not name a function `p0`, `p1`, ...: its wrapper `_p0` collides with the
import aliases of the generated file.

#### Parameters

- **Required**: `name Type`
- **Optional with default**: `name Type = \`default_expr\``
- **Variadic**: `name ...Type` (accepts zero or more arguments)
- **Nullable**: `name Type?` (the `?` also accepts nil; the implementation
  receives the Go zero value, e.g. a nil interface or pointer. Not allowed on
  `Str`, `Int`, `Float`, `Bool` or varargs, and at most one overload may accept
  nil at the same argument position)

For `Iter?`, `Reader?`, `Writer?` and `Callable?` the implementation receives a
nil `vm.Iterator`, `vm.Reader`, `vm.Writer` or `vm.Value` when the program passes
`nil`. A builtin that treats `nil` as an empty iterator or reader, as
`vm.MakeIterator(m, nil)` and `vm.MakeReader(m, nil)` do, starts with
`iter = stub.IterOrEmpty(m, iter)` or `r = stub.ReaderOrEmpty(m, r)`.

#### Return Types

- **Single return**: `func foo() Type`
- **Multiple returns**: `func foo() (Type1, Type2)`
- **No return**: `func foo()`
- **Variadic return**: `func foo() ...Any` (the function decides how many
  values it returns; see "Variadic Return" below)

A variadic return is for a function whose number of results depends on the
call. Only `...Any` is allowed (not `...Any?`, not another type), and it cannot
be combined with other return types: `func f() (Int, ...Any)` is a syntax
error.

### Function Overloading

Multiple functions with the same name but different signatures create overloads:

```
func stat(f File) Map
func stat(name Str) Map

func replace(s Str, old Str, rep Str, n Int = "-1") Str
func replace(s Str, old Regex, rep Str) Str
func replace(s Str, old Regex, rep Callable) Str
```

The generated code dispatches to the correct implementation based on argument types at runtime. At one argument position it tries the types in this order, whatever the order of the declarations: the types that are neither wide nor `Any`, by name; then `Callable`, `Writer`, `Iter` and `Reader`; then `Any` or `Any?`. A value of several [wide types](#wide-types) goes to the first of them that has an overload, and an overload on `Any` never shadows one on another type.

The overloads of one function may differ in return shape, e.g. a fixed return
and a variadic one:

```
func shape(n Int) Int
func shape(s Str) ...Any
```

Two rules for overloads:

- They must differ in their parameters, not only in return shape. Two overloads
  with the same parameters (or that both accept a call once defaults are
  applied) are accepted silently, and only the first one declared is ever
  called.
- Declare a shorter overload before a longer one that shares its prefix:
  `range(end)`, then `range(start, end)`, then `range(start, end, step)`. The
  other order panics the generator ("remaining parameters must have defaults").

### Built-in Types

| stubgen Type | Go Type |
|--------------|---------|
| `Str` | `string` (converted from `vm.String`) |
| `Int` | `int64` (converted from `vm.Int`) |
| `Float` | `float64` (converted from `vm.Float`) |
| `Bool` | `bool` (converted from `vm.Bool`) |
| `Any` | `vm.Value` |
| `List` | `*vm.List` |
| `Map` | `*vm.Map` |
| `Iter` | `vm.Iterator` (made with `vm.MakeIterator`) |
| `Reader` | `vm.Reader` (made with `vm.MakeReader`) |
| `Writer` | `vm.Writer` (made with `vm.MakeWriter`) |
| `Callable` | `vm.Value` (the value itself) |
| `Regex` | `vm.Regex` |
| `Type` | `*vm.Type` |

Custom types declared with `type` are used directly.

#### Wide types

`Callable`, `Writer`, `Iter` and `Reader` are wide types: values of any Go type
can have them, so the wrapper does not look at the Go type of an argument but asks
its type, with `vm.IsCallable`, `vm.IsWritable`, `vm.IsIterable` or
`vm.IsReadable`.

The arguments are converted after the overload has been chosen, from left to
right. A conversion can fail, and the wrapper returns its error as it is. The
elements of a variadic parameter of a wide type are tested and converted one by
one. A default of a wide type is converted as an argument is.

## Implementation Convention

For each function declared in the stubgen file, implement Go functions with a numeric suffix:

**stubgen:**
```
func stat(f File) Map
func stat(name Str) Map
```

**Go implementation:**
```go
func stat0(vm *vm.VM, f *File) (*vm.Map, error) {
    // Implementation for stat(File)
}

func stat1(vm *vm.VM, name string) (*vm.Map, error) {
    // Implementation for stat(Str)
}
```

Rules:
1. The first parameter is always `*vm.VM`
2. Overloads are numbered starting from 0
3. Return an error as the last return value
4. The VM types are converted to Go types (e.g., `Str` becomes `string`)
5. A function with a variadic return also takes `nret int` right after the VM,
   and returns a `[]vm.Value` (see "Variadic Return")

### Variadic Return

For a function declared with a variadic return, such as
`func repeat(v Str) ...Any`, the implementation is
`func name0(m *vm.VM, nret int, <params...>) ([]vm.Value, error)`. `nret` is
the number of values that the call site needs (`a, b = f()` is 2; a call whose
results are discarded is 0):

```go
func repeat0(m *vm.VM, nret int, v string) ([]vm.Value, error) {
    res := make([]vm.Value, nret)
    for i := range res {
        res[i] = vm.NewString(v)
    }
    return res, nil
}
```

The generated wrapper passes `nret` and returns the slice unchanged. The slice
must hold at least `nret` values: the VM rejects fewer with a fault (see
"Errors"), and drops the ones beyond `nret`.

Each overload has its own return shape. For
`func shape(n Int) Int` and `func shape(s Str) ...Any`:

```go
func shape0(m *vm.VM, n int64) (int64, error)
func shape1(m *vm.VM, nret int, s string) ([]vm.Value, error)
```

The package `internal/stub/stubtest` declares `repeat` and `shape` and tests
them.

### Errors

A plain error that an implementation function returns is a fault: a `try` / `catch` in
a bag3l program does not catch it. A function makes an error catchable by returning it
with a type: `vm.NewError(t, detail, data)`, `vm.WrapError(t, err, data)` (an error of
type `t` around the Go error `err`, with the text of `err` as its message), or a helper
of `lib/core/errors.go` that classifies a Go error (`core.IOError`, `core.ParseError`,
`core.ContextError`). Do that only for a failure that the program could not have ruled
out beforehand, such as a missing file or malformed input; a mistake of the caller (an
argument of the wrong type or value, an object in the wrong state) stays a plain error.
An error that bag3l code raised (a callback, an iterator, a reader backed by `stream()`)
is returned as it is, or wrapped with `%w`, and reaches the program unchanged.
`specs/errors.md` has the rule and the library types (`error.IO`, `error.NotFound`,
`error.Parse`, `error.Exec`, `error.Timeout`) in section 6.7, and which builtin raises
which type in section 6.8.

## Generated Code

stubgen produces:

1. **Wrapper functions** (`_funcname`) that:
   - Validate argument count
   - Type-switch on arguments for overload resolution, and ask the type of a
     value for the [wide types](#wide-types)
   - Apply default values for optional parameters
   - Convert between VM types and Go types
   - Call the user-implemented function

   A call with the wrong number or types of arguments gets
   `stub.ErrInsufficientArgs`, `stub.ErrTooManyArgs` or an error that wraps
   `stub.ErrInvalidArg` (`stub.InvalidArg`). All three are plain errors, so
   faults: a `try` / `catch` in a bag3l program does not catch them.
   `errors.Is` against the three still works.

2. **Struct types** with `FromMap` methods for struct declarations

3. **Type variables** (`var <Name>Type = vm.NewType(...)`) for the exported
   types, and an `init` that sets the constructors

4. **Exports variable** containing all exported functions, constants and types:
   ```go
   var Exports = export.Exports{
       {N: "create", T: export.Func, F: _create},
       {N: "File", T: export.Value, V: FileType},
       {N: "HOUR", T: export.Value, V: NewDuration(time.Hour)},
   }
   ```

## Example

**time.stubgen:**
```
package "time"

import gotime "time"

type Time Time
type Duration Duration

const HOUR Duration = `NewDuration(#gotime.Hour)`
const SECOND Duration = `NewDuration(#gotime.Second)`

func now() Time
func parse(v Str, layout Str = `"2006-01-02T15:04:05Z07:00"`) Time
func format(t Time, layout Str = `"2006-01-02T15:04:05Z07:00"`) Str
```

**time.go:**
```go
package time

import (
    "time"

    "github.com/dcaiafa/bag3l/internal/vm"
    "github.com/dcaiafa/bag3l/lib/core"
)

//go:generate go run ../../internal/stub/stubgen time.stubgen

type Time struct {
    time time.Time
}

func NewTime(t time.Time) Time {
    return Time{time: t}
}

func now0(m *vm.VM) (Time, error) {
    return NewTime(time.Now()), nil
}

func parse0(m *vm.VM, v string, layout string) (Time, error) {
    t, err := time.Parse(layout, v)
    if err != nil {
        // Malformed input is an error.Parse that a program can catch.
        return Time{}, core.ParseError(err)
    }
    return NewTime(t), nil
}

func format0(m *vm.VM, t Time, layout string) (string, error) {
    return t.time.Format(layout), nil
}
```
