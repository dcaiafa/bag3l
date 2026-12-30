# stubgen

stubgen is a code generator that produces Go boilerplate for bag3l builtin
packages. It reads a `.stubgen` definition file and outputs a `.stubgen.go` file
containing:

- Wrapper functions that validate arguments, resolve overloads via type
  switching, apply defaults, and convert between VM and Go types.
- Struct types with `FromMap` methods for converting VM maps to Go structs.
- The types that the package exports, and an `init` that gives them their
  constructors.
- An `Exports` table that registers all functions, constants and types with the
  runtime.

## Architecture

```
.stubgen file
    |
    v
 Parser  (internal/stub/parser2)
    |
    v
  AST    (internal/stub/ast)
    |
    v  two passes: Check -> Emit
Analysis (internal/stub/analysis)
    |
    v
 gofmt
    |
    v
.stubgen.go file
```

**Parser** reads the `.stubgen` file and builds an AST.

**Check pass** walks the AST and populates an `Analysis` struct: resolves type
references, registers functions (merging overloads), structs, constants, and
imports. It declares the types of the file before anything else, so that a
declaration can name a type that comes after it, and checks the constructors
once it has seen the whole file.

**Emit pass** is a no-op on the AST side; after both passes complete, the
generator calls `Analysis.Emit()` which writes all Go code into a buffer.

**gofmt** formats the output before writing to disk.

Entry point: `internal/stub/stubgen/main.go`. The generator runs two AST passes
via `generator.go`, then emits and formats.

## `.stubgen` syntax

### Comments

A `//` comment runs to the end of the line. The generator ignores comments: they
never change the generated file. A `#` outside a string is a lexical error
(`unexpected character`), and a `//` inside a string is part of the string.

A run of comment lines that ends on the line just before a `package`, `const`,
`type`, `struct` or `func` declaration, or a struct field (no blank line
between), is its doc comment, which the documentation tool reads. Any other
comment is a plain comment, and so is one that follows code on its line
(`func f() // note`). `specs/docs.md` section 4 has the rules.

### Package declaration

Every `.stubgen` file starts with a package declaration. The name is quoted:

```
package "mypackage"
```

### Imports

Import a Go package with an alias. The alias is used in constant expressions
with a `#` prefix:

```
import gotime "time"
```

### Type declarations

Map a stubgen type name to a Go type. The Go type lives in the same package
unless a full import path is given:

```
type File *File
type Time Time
type Duration Duration
type Location *Location
```

The `*` indicates a reference (pointer) type. If the Go type is in another
package:

```
type Foo "github.com/example/pkg".Foo
```

### Exported types

A `type` whose Go type is in the same package is exported under its name, as a
value. The generated file declares it, with the text `<package>.<Name>`, where
the package is the last element of the path in the `package` declaration, and
the values of the Go type return it:

```go
// Generated: var BufferType = vm.NewType("buf.Buffer")

func (b *Buffer) Type() *vm.Type { return BufferType }
```

A type of another package and a `struct` export nothing. A `type` and a `const`
with the same name are an error.

### Constructors

A `func` with the name of an exported type, or of a constant of type `Type`, is
the constructor of that type. It is not an export of its own: the generated
`init` passes its wrapper to `SetConstructor`, so that a call of the type calls
it. It is overloaded and implemented as any function (`Buffer0`, `Buffer1`,
...). Every overload must return the type alone: one value, never nil.

```
type Buffer *Buffer
func Buffer(init Str = `""`) Buffer

const Int Type = `#vm.IntType`
func Int(v Any) Int
```

The second form is for a type that is declared in Go, such as one of the types
of the language, which belong to `vm`. A `func` with the name of a type that the
spec only refers to, or of a `struct`, is an ordinary function.

### Struct declarations

Declare a struct that will be deserialized from a VM `Map`. stubgen generates
the Go struct and a `FromMap(*vm.Map) error` method:

```
struct OpenOptions {
  read Bool
  write Bool
  append Bool
  create Bool
}
```

Field names are snake_case in the definition and only their first letter is
capitalized in generated Go: `page_size` is the field `Page_size`. Declaring a
struct also registers it as a type, so it can be used as a function parameter. A
field cannot be of a [wide type](#wide-types).

### Constant declarations

Export a named constant. The value is a Go expression wrapped in backticks.
Reference imported packages with `#alias.Symbol`:

```
const HOUR Duration = `NewDuration(#gotime.Hour)`
```

### Function declarations

```
func name(param Type) ReturnType
func name(p1 Type, p2 Type) (Ret1, Ret2)
func name()
func name(param Type) ...Any
```

**Names:** a function name is an identifier or any keyword of the stubgen
language (`const`, `func`, `import`, `nil`, `package`, `struct`, `type`). The
grammar rule is `func_name` in `parser2/parser.lox`. Only function names may be
keywords; parameters, struct fields, types, constants and import aliases must
be identifiers. The generated Go names stay valid identifiers: for
`func type(v Any?) Type` the wrapper is `_type` and the implementation to write
is `type0`.

Stubgen accepts all seven, but a bag3l program can call only `type`, `const`,
`package` and `struct` through `pkg.name()`. `func`, `nil` and `import` are
keywords of bag3l too and do not parse there (`pkg.func()` is a syntax error),
so a program cannot call a function with one of those names.

Do not name a function `p0`, `p1`, ...: its wrapper `_p0` collides with the
import aliases of the generated file.

**Parameter features:**

| Feature              | Syntax                             |
|----------------------|------------------------------------|
| Required parameter   | `name Type`                        |
| Optional with default| `name Type = \`goExpr\``           |
| Nullable             | `name Type?`                       |
| Variadic             | `name ...Type` (must be last)      |

Default values are Go expressions in backticks. Common patterns:

```
func parse(v Str, layout Str = `"2006-01-02T15:04:05Z07:00"`) Time
func create_temp(pattern Str = `""`, dir Str = `""`) File
func open(name Str, opt OpenOptions = `nil`) File
func from_unix(sec Int, nano Int = `0`) Time
```

Default parameters must be trailing (all defaults at the end of the parameter
list).

**Overloading:** declare the same function name multiple times with different
parameter types. Each declaration becomes a separate signature and stubgen
builds a DFA-based dispatcher:

```
func replace(s Str, old Str, rep Str, n Int = "-1") Str
func replace(s Str, old Regex, rep Str) Str
func replace(s Str, old Regex, rep Callable) Str

func stat(f File) Map
func stat(name Str) Map
```

At one argument position the wrapper tries the types in this order, whatever the
order of the declarations: the types that are neither wide nor `Any`, by name;
then `Callable`, `Writer`, `Iter` and `Reader`; then `Any` or `Any?`. A value of
several [wide types](#wide-types) goes to the first of them that has an overload.

Overloads must differ in their parameters, not only in return shape. Two
overloads with the same parameters (or that both accept a call once defaults
are applied) are accepted silently, and only the first one declared is ever
called. Declare a shorter overload before a longer one that shares its prefix
(`range(end)`, then `range(start, end)`, then `range(start, end, step)`): the
other order panics the generator ("remaining parameters must have defaults").

**Variadic return:** `...Any` as the return declares a function that returns a
variable number of values, for the builtins whose number of results depends on
the call site:

```
func repeat(v Str) ...Any
```

Only `...Any` is allowed. `...Any?` and any other type after the `...` are
errors reported by the generator, and the `...` cannot be combined with other
return types: `func f() (Int, ...Any)` is a syntax error. The overloads of one
function may differ in return shape:

```
func shape(n Int) Int
func shape(s Str) ...Any
```

See "Variadic return" under "Writing implementation functions".

## Built-in types

These types are pre-registered and available in every `.stubgen` file:

| stubgen type | VM Go type     | Convenience Go type | Ref |
|--------------|----------------|---------------------|-----|
| `Any`        | `vm.Value`     | `vm.Value`          | no  |
| `Bool`       | `vm.Bool`      | `bool`              | no  |
| `Callable`   | `vm.Value`     | `vm.Value`          | no  |
| `Float`      | `vm.Float`     | `float64`           | no  |
| `Int`        | `vm.Int`       | `int64`             | no  |
| `Iter`       | `vm.Iterator`  | `vm.Iterator`       | no  |
| `List`       | `*vm.List`     | `*vm.List`          | yes |
| `Map`        | `*vm.Map`      | `*vm.Map`           | yes |
| `Reader`     | `vm.Reader`    | `vm.Reader`         | no  |
| `Regex`      | `*vm.Regex`    | `*vm.Regex`         | yes |
| `Str`        | `vm.String`    | `string`            | no  |
| `Type`       | `*vm.Type`     | `*vm.Type`          | yes |
| `Writer`     | `vm.Writer`    | `vm.Writer`         | no  |

**Convenience types** are used in your implementation functions. stubgen
generates the conversion code automatically:

- `Str` parameters arrive as `string` (via `.String()`), return values are
  wrapped with `vm.NewString()`.
- `Int` parameters arrive as `int64` (via `.Int64()`), wrapped with
  `vm.NewInt()`.
- `Float` parameters arrive as `float64` (via `.Float64()`), wrapped with
  `vm.NewFloat()`.
- `Bool` parameters arrive as `bool` (via `.Bool()`), wrapped with
  `vm.NewBool()`.
- `Callable` parameters arrive as the `vm.Value` itself, which `m.Call` takes.
- `Iter` parameters arrive as `vm.Iterator` (via `vm.MakeIterator()`).
- `Reader` parameters arrive as `vm.Reader` (via `vm.MakeReader()`).
- `Writer` parameters arrive as `vm.Writer` (via `vm.MakeWriter()`).
- `Callable?`, `Iter?`, `Reader?` and `Writer?` also accept `nil`, and the
  implementation then receives a nil `vm.Value`, `vm.Iterator`, `vm.Reader` or
  `vm.Writer`. A builtin that treats `nil` as an empty
  iterator or reader, as `vm.MakeIterator(m, nil)` and `vm.MakeReader(m, nil)`
  do, starts with `iter = stub.IterOrEmpty(m, iter)` or
  `r = stub.ReaderOrEmpty(m, r)`.
- All other types pass through unchanged.

### Wide types

`Callable`, `Writer`, `Iter` and `Reader` are wide types: values of any Go type
can have them, so the wrapper does not look at the Go type of an argument but asks
its type, with `vm.IsCallable`, `vm.IsWritable`, `vm.IsIterable` or
`vm.IsReadable`.

The arguments are converted after the overload has been chosen, from left to
right. A conversion can fail, and the wrapper returns its error as it is. The
elements of a variadic parameter of a wide type are tested and converted one by
one. A default of a wide type is converted as an argument is.

## Writing implementation functions

For each function declared in the `.stubgen` file, you write Go implementation
functions with a numeric suffix corresponding to the overload index (0-based, in
declaration order).

### Function signature

```go
func name0(vm *vm.VM, <params...>) (<returns...>, error) {
```

- First parameter is always `*vm.VM`.
- Subsequent parameters use convenience types (see table above).
- Last return value is always `error`.
- If the stubgen declaration has no return type, only return `error`.
- A variadic return (`...Any`) changes this: see "Variadic return" below.

### Examples

Given:

```
func batch(iter Iter, n Int) Iter
```

Implement:

```go
func batch0(m *vm.VM, iter vm.Iterator, n int64) (vm.Iterator, error) {
    // ...
}
```

Given overloads:

```
func stat(f File) Map
func stat(name Str) Map
```

Implement:

```go
func stat0(vm *vm.VM, f *File) (*vm.Map, error) {
    // File variant.
}

func stat1(vm *vm.VM, name string) (*vm.Map, error) {
    // String variant.
}
```

Given a struct parameter:

```
func open(name Str, opt OpenOptions = `nil`) File
```

The struct parameter arrives as a pointer (or nil when the default is `nil`):

```go
func open0(vm *vm.VM, name string, opts *OpenOptions) (*File, error) {
    if opts == nil {
        // Use defaults.
    }
    // opts.Read, opts.Write, opts.Append, etc.
}
```

### Functions with no return value

```
func close(v Any)
```

```go
func close0(m *vm.VM, v vm.Value) error {
    // Return only error.
}
```

### Multiple return values

```
func foo(x Int) (Str, Int)
```

```go
func foo0(m *vm.VM, x int64) (string, int64, error) {
    return "hello", 42, nil
}
```

### Variadic return

```
func repeat(v Str) ...Any
```

A function declared with `...Any` does not return values of fixed types. It
takes `nret` right after the VM and returns a `[]vm.Value`:

```go
func name0(m *vm.VM, nret int, <params...>) ([]vm.Value, error)
```

`nret` is the number of values that the call site needs: `a, b = f()` is 2, and
a call whose results are discarded is 0. Example:

```go
func repeat0(m *vm.VM, nret int, v string) ([]vm.Value, error) {
    res := make([]vm.Value, nret)
    for i := range res {
        res[i] = vm.NewString(v)
    }
    return res, nil
}
```

The slice is not converted: the values are `vm.Value`s already, and the wrapper
returns the slice as it is. It must hold at least `nret` values (the VM rejects
fewer with a fault, see "Errors") and may hold more (the VM drops them). Each
overload has its own return shape, so one function can have both kinds:

```
func shape(n Int) Int
func shape(s Str) ...Any
```

```go
func shape0(m *vm.VM, n int64) (int64, error)
func shape1(m *vm.VM, nret int, s string) ([]vm.Value, error)
```

`internal/stub/stubtest` declares `repeat` and `shape` and tests them.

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

## Generated code

For each function, stubgen generates a wrapper `_name` with the VM calling
convention signature:

```go
func _name(vm *VM, args []Value, nret int) ([]Value, error)
```

The wrapper:

1. Checks argument count against the minimum required.
2. Chooses the overload, one argument position after another, using a DFA built
   from all overload signatures: by the Go type of the argument, and for the
   [wide types](#wide-types) by asking its type.
3. Applies default values for missing optional parameters.
4. Converts arguments from VM types to convenience types.
5. Calls the numbered implementation function (e.g., `name0`, `name1`).
6. Converts return values back to VM types.
7. Returns `ErrInsufficientArgs`, `ErrTooManyArgs`, or `InvalidArg` (which wraps
   `ErrInvalidArg`) for mismatches. The three errors are plain errors, so faults:
   a bag3l `try` / `catch` does not catch them. `errors.Is` against the sentinels
   still works.

For a variadic return, step 5 also passes `nret` (`name0(vm, nret, ...)`) and
step 6 does nothing: the slice that the implementation returns is returned
as it is.

At an argument position with a [wide type](#wide-types), the other types are the
cases of a type switch, and the wide types and `Any` are the cases of a second
switch in its `default`. An argument with no wide type has only the type switch,
and one with no other type only the second switch. Given:

```
func count(t Table) Int
func count(i Iter) Int
func count(r Reader?) Int
```

the wrapper chooses the overload like this, where `_p2` is `vm` and `...` stands
for the code that is left out:

```go
switch _a0 := args[0].(type) {
case *Table:
    ...
default:
    switch {
    case _p2.IsIterable(_a0):
        ...
        {
            _ta0, err := _p2.MakeIterator(vm, _a0)
            if err != nil {
                return nil, err
            }
            _r0, err := count1(vm, _ta0)
            ...
        }
    case _a0 == nil || _p2.IsReadable(_a0):
        ...
        {
            var _ta0 _p2.Reader
            if _a0 != nil {
                _ta0, err = _p2.MakeReader(vm, _a0)
                ...
            }
            _r0, err := count2(vm, _ta0)
            ...
        }
    default:
        return nil, _p1.InvalidArg(args, 0)
    }
}
```

The exported types, and the `init` that sets the constructors, come after the
wrappers, in the order of their names:

```go
var BufferType = vm.NewType("buf.Buffer")

func init() {
    BufferType.SetConstructor(_Buffer)
}
```

An `Exports` variable is generated at the end, with the functions first and the
constants and types after them:

```go
var Exports = export.Exports{
    {N: "batch",  T: export.Func,  F: _batch},
    {N: "filter", T: export.Func,  F: _filter},
    {N: "Buffer", T: export.Value, V: BufferType},
    {N: "HOUR",   T: export.Value, V: NewDuration(gotime.Hour)},
}
```

## Workflow: adding a new builtin

1. **Edit the `.stubgen` file.** Add your function, type, struct, or constant
   declaration.

2. **Run code generation.** From the package directory:

   ```
   go generate
   ```

   This invokes the `//go:generate` directive in the
   package's `.go` file, producing the updated `.stubgen.go`.

   If the generator fails after the file parsed (a declaration that the Check
   pass rejects, or a panic while emitting), it leaves the `.stubgen.go` empty,
   which breaks the build of the package: restore it with
   `git checkout -- <file>.stubgen.go`, fix the declaration, and regenerate. A
   syntax error leaves the file as it was.

3. **Implement the function.** Create or edit a `.go` file in the same package.
   Write the `name0` (and `name1`, `name2`, ... for overloads) functions
   following the conventions above.

4. **Build and test.**

### Example: adding `to_title` to the `str` package

**Step 1** -- add to `lib/str/str.stubgen`:

```
func to_title(s Str) Str
```

**Step 2** -- regenerate:

```
cd lib/str && go generate
```

**Step 3** -- implement in `lib/str/str.go`:

```go
func to_title0(m *vm.VM, s string) (string, error) {
    return strings.ToTitle(s), nil
}
```

### Example: adding an overloaded function with struct parameter

**Step 1** -- define struct and functions in your `.stubgen`:

```
struct QueryOptions {
  timeout Int
  retries Int
}

func query(url Str) Str
func query(url Str, opts QueryOptions) Str
```

**Step 2** -- regenerate. stubgen produces the `QueryOptions` struct with
`FromMap`, plus a dispatcher that routes to `query0` or `query1`.

**Step 3** -- implement:

```go
func query0(m *vm.VM, url string) (string, error) {
    return query1(m, url, nil)
}

func query1(m *vm.VM, url string, opts *QueryOptions) (string, error) {
    timeout := 30 // default
    if opts != nil {
        timeout = int(opts.Timeout)
    }
    // ...
}
```

## The `//go:generate` directive

Every package that uses stubgen needs a `//go:generate` directive in one of its
`.go` files (typically the main package file):

```go
//go:generate go run ../../internal/stub/stubgen mypackage.stubgen
```

It runs the generator of the checkout through a path relative to the package
directory (`../../../internal/stub/stubgen` for a package one level deeper,
such as `lib/encoding/csv`), never a `stubgen` binary on `PATH`.

## File organization

A typical stubgen-based package looks like:

```
lib/mypackage/
  mypackage.go          # //go:generate directive, types, main implementations
  mypackage.stubgen      # stubgen declarations
  mypackage.stubgen.go   # generated (do not edit)
  feature_a.go           # additional implementation files
  feature_b.go           # ...
```

The `.stubgen.go` file is auto-generated and should not be edited by hand. All
implementation functions can live in any `.go` file within the package.
