# Accumulators

This document specifies accumulators: the `accum` package, the reducer protocol
that `reduce` and `mapreduce` drive, and the forms of the stat functions (`avg`,
`count`, `group`, `hist`, `max`, `min`, `sum`) that follow from it. It replaces
the protocol in which a reducer is called as `f(accum, v)` for each value and
`f(accum)` at the end, with `nil` standing for both "no accumulator yet" and "no
more values".

## 1. The user's view

```
var data = [
  { group: "X", value: 10 }
  { group: "Y", value: 20 }
  { group: "X", value: 30 }
]

mapreduce(data, .group, .value, min)
// { X: 10, Y: 20 }

mapreduce(data, .group, .value, { min: min, max: max, cnt: count })
// { X: { min: 10, max: 30, cnt: 2 }, Y: { min: 20, max: 20, cnt: 1 } }

// Without a value expression a reducer sees the whole row, and accum.pick
// gives each reducer its own value.
mapreduce(rows, .group, {
  cnt:  count
  minx: accum.pick(.x, min)
  maxy: accum.pick(.y, max)
})

reduce([1, 2, 3, 4.5], avg)                            // 2.625
reduce([1, 2, 3], accum.fold(&a, v -> a + v))          // 6

// A reducer written in bag3l.
func product(acc) {
  var p = 1
  return accum.setup(acc, func(v) { p = p * v }, & -> p)
}
reduce([2, 3, 4], product)                             // 24
```

- An **accumulator** is a value of type `Accum`. Values are added to it one at a
  time, and it gives a result on request.
- A **reducer** is any callable that takes a blank accumulator, sets it up and
  returns it. `reduce` and `mapreduce` call a reducer once for each accumulator
  they need, never once per value.
- The stat functions are reducers when their argument is an accumulator, and
  plain functions otherwise: `avg(1, 2, 3)`, `avg(list)`.
- A program only needs the `accum` package to write a reducer (`accum.setup`),
  to adapt one (`accum.pick`, `accum.fold`), or to drive one by hand
  (`accum.new`, `accum.add`, `accum.result`).

## 2. Decisions

| # | Decision |
| --- | --- |
| D1 | A reducer is called once, with a blank accumulator, and configures it. There is no per-value call of the reducer and no final call. |
| D2 | `accum.add` and `accum.result` on an accumulator that was not set up are errors. A second `accum.setup` is an error. |
| D3 | `accum.setup` returns the accumulator it was given. |
| D4 | `accum.result` does not end the accumulation: more values can be added and the result asked again. |
| D5 | The builtin accumulators skip `nil`, as the iterator forms of the stat functions do. With nothing added, the result is `nil` for `avg`, `max`, `min` and `sum`, `0` for `count`, `{}` for `hist` and `[]` for `group`. |
| D6 | `reduce` takes a reducer only. A plain fold function goes through `accum.fold`. |
| D7 | `map_reduce` is renamed `mapreduce`, with no alias. Its value expression is optional; a reducer that needs its own value uses `accum.pick`. |
| D8 | Group keys are compared as map keys are: a value stored by reference (a list, a map) is compared by reference, so a composite key is not supported. |
| D9 | `count(any...)` is removed. `count` takes an iterator or an accumulator. |
| D10 | A call of a stat function that matches no form fails with the stub's argument errors, which are not catchable. The usage errors (`ErrAvgUsage`, `errCountUsage`, `errMaxUsage`, `errMinUsage`, `errSumUsage`) are removed. |

## 3. The `accum` package

```
import "accum"

accum.new()                           -> Accum
accum.setup(acc, on_add, on_result)   -> Accum
accum.add(acc, v)
accum.result(acc)                     -> Any
accum.pick(expr, reducer)             -> reducer
accum.fold(fn)                        -> reducer
accum.fold(fn, init)                  -> reducer
```

### 3.1 Lifecycle

`accum.new()` returns a blank accumulator. `accum.setup(acc, on_add, on_result)`
gives it its two functions and returns `acc`:

- `on_add(v)` is called by `accum.add(acc, v)`. What it returns is ignored.
- `on_result()` is called by `accum.result(acc)`, which returns its value.

The state of an accumulator lives where its functions keep it, usually in the
variables that the two closures share (see `product` in section 1).

`accum.add` passes every value to `on_add`, `nil` included. Skipping `nil` is a
rule of the builtin accumulators (D5), not of the package.

Errors (D2): `add` or `result` on a blank accumulator, and `setup` on an
accumulator that is already set up. They are ordinary errors that a builtin
returns, so a `try` catches them. An error that `on_add` or `on_result` returns
passes through `add` and `result` unchanged.

### 3.2 `accum.pick`

`accum.pick(expr, reducer)` returns a reducer whose accumulator adds
`expr(v)` instead of `v`. `expr` is a path expression as `mapreduce` takes them:
a function (`.x` is one) or a string such as `".a.b"`. A value that `expr` maps
to `nil` is passed on as `nil`, which the builtin accumulators skip, so
`accum.pick(.x?, count)` counts the rows that have an `x`. The function `.x`
fails on a row that has no `x`, as it does anywhere else; `.x?` and the string
`".x"` give `nil` for that row.

### 3.3 `accum.fold`

`accum.fold(fn)` and `accum.fold(fn, init)` turn a fold function into a reducer.
For each value the accumulated value becomes `fn(acc, v)`; the result is the
accumulated value. There is no final call of `fn`.

- With `init`, the accumulated value starts as `init`.
- Without it, the first value added becomes the accumulated value and `fn` is
  first called for the second one. With nothing added the result is `nil`.

`nil` values are passed to `fn` like any other.

## 4. The stat functions

| Function | Forms | Result with nothing added |
| --- | --- | --- |
| `avg` | `avg(n, ...)`, `avg(iter)`, `avg(accum)` | `nil` |
| `max`, `min`, `sum` | `f(v, ...)`, `f(iter)`, `f(accum)` | `nil` |
| `count` | `count(iter)`, `count(accum)` | `0` |
| `hist` | `hist(iter)`, `hist(accum)` | `{}` |
| `group` | `group(accum)` | `[]` |

- The accumulator form sets up the accumulator and returns it. It is the only
  form that `reduce` and `mapreduce` use.
- The iterator form gives the result of adding every value of the iterator.
  `nil` as the only argument is an empty iterator, as in the rest of the
  library.
- The values form gives the result of adding every argument.
- Every form skips `nil` (D5).
- `avg` takes Ints and Floats and gives a Float. Any other value, in any form,
  is an error: an argument error in the values form, and an ordinary error,
  which a `try` catches, when the value comes from an iterator or is added to
  an accumulator.
- `max` and `min` compare with the `>` and `<` operators and `sum` adds with
  `+`, as they did before, so they take every type those operators take and an
  Int stays an Int.
- `count` counts the non-nil values. `hist` gives a map from each distinct
  non-nil value to the number of times it was added. `group` gives the list of
  the non-nil values, in order.
- The map of `hist` has its keys in the order the values first appeared. The
  results of `hist` and `group` are new values each time they are asked for
  (D4): a value added later does not change a result given before.
- An iterator or an accumulator followed by more arguments is an argument
  error (`sum([1, 2, 3], 10)` gave 6 before, ignoring the 10).

## 5. `reduce` and `mapreduce`

```
reduce(iter, reducer)                  -> Any
mapreduce(iter, key, reducers)         -> Map
mapreduce(iter, key, value, reducers)  -> Map
```

`reduce` creates an accumulator, calls `reducer` on it, adds every value of
`iter` and returns the result. `reduce(iter, avg)` is `avg(iter)`; `reduce` is
what runs a reducer that has no iterator form of its own. It calls `reducer`
also when `iter` is empty.

`reduce` and `mapreduce` close `iter` on every path, also when a reducer fails.
The iterator form of a stat function does not close its iterator, as before.

`mapreduce` groups the values of `iter` by `key(v)`:

- `key` and `value` are path expressions: a function or a string.
- `reducers` is one reducer or a map from a name to a reducer.
- For each new key, `mapreduce` creates one accumulator per reducer and calls
  the reducer on it. Each value `v` is then added to the accumulators of its
  group, as `value(v)` when there is a value expression and as `v` otherwise.
- The result maps each key to the result of its group: the reducer's result
  when `reducers` is one reducer, and a map from each name to its reducer's
  result (in the order of `reducers`) when it is a map. Groups are in the order
  their keys first appear.
- A key of `nil` is a group like any other, as it was before.
- `nil` is an empty iterator, and an empty iterator gives `{}`.
- `reducers` is checked before the first value is read: an entry that is not
  callable is an error. A reducer that returns without setting up its
  accumulator is an error when it is called.
- A reducer is called when a key first appears, so an empty iterator calls
  none.
- The errors of `mapreduce` itself (a `key` or a `value` that is not a path
  expression, `reducers` that is neither a reducer nor a map, an entry that is
  not callable) are ordinary errors, raised before the first value is read. A
  `nil` for `key`, `value` or `reducers` is an argument error. An error of a
  reducer or of its accumulator reaches the caller unchanged.

## 6. Implementation

### 6.1 `lib/accum`

A new bag3l package, declared in `accum.stubgen` and registered by
`lib.RegisterAll`. The Go type keeps Go callbacks, so a builtin reducer costs no
VM call per value:

```go
// Accum is the accumulator that a reducer sets up and that reduce and
// mapreduce drive.
type Accum struct {
	add    func(m *vm.VM, v vm.Value) error
	result func(m *vm.VM) (vm.Value, error)
}

func New() *Accum

// Setup gives a its functions. It fails if a is already set up.
func (a *Accum) Setup(
	add func(m *vm.VM, v vm.Value) error,
	result func(m *vm.VM) (vm.Value, error),
) error

func (a *Accum) Add(m *vm.VM, v vm.Value) error
func (a *Accum) Result(m *vm.VM) (vm.Value, error)

// Start returns a new accumulator set up by reducer. It fails if reducer
// returns without setting it up.
func Start(m *vm.VM, reducer vm.Callable) (*Accum, error)
```

`accum.setup` wraps its two callables in Go functions that call them with
`m.Call`. `accum.pick` and `accum.fold` return a `vm.Callable` implemented in
Go. `Accum` is a `vm.Value` with no traits: it is neither iterable nor callable,
which is what lets the overloads of section 6.2 tell it apart from an iterator.

`reduce` and `mapreduce` use `Start`, `Add` and `Result`, and always the
accumulator they created, whatever the reducer returns.

### 6.2 Declarations

```
// accum.stubgen
type Accum *Accum

func new() Accum
func setup(acc Accum, on_add Callable, on_result Callable) Accum
func add(acc Accum, v Any?)
func result(acc Accum) Any
func pick(expr Any, reducer Callable) Callable
func fold(fn Callable) Callable
func fold(fn Callable, init Any?) Callable

// global.stubgen
type Accum *"github.com/dcaiafa/bag3l/lib/accum".Accum

func avg(acc Accum) Accum
func avg(iter Iter?) Any
func avg(n Int, rest ...Any) Any
func avg(n Float, rest ...Any) Any

func count(acc Accum) Accum
func count(iter Iter?) Int

func group(acc Accum) Accum

func hist(acc Accum) Accum
func hist(iter Iter?) Map

func max(acc Accum) Accum          // min and sum are the same
func max(iter Iter) Any
func max(v Any?, rest ...Any) Any

func reduce(iter Iter?, reducer Callable) Any
func mapreduce(iter Iter?, key Any, reducers Any) Map
func mapreduce(iter Iter?, key Any, value Any, reducers Any) Map
```

`avg` checks its `rest` by hand, because stubgen has no type for "Int or
Float". `max`, `min` and `sum` need the generator change that section 8 of
`docs/stubgen_plan.md` describes under "A": `Any` must be tried after every
other type, or the `Any?` overload shadows the `Iter` and `Accum` ones. With
it, none of these functions needs `args ...Any` or a `// REVISIT:` comment.

### 6.3 What else changes

- `lib/global`: `avg.go`, `count.go`, `group.go`, `hist.go`, `max.go`,
  `min.go`, `sum.go`, `reduce.go`; `map_reduce.go` becomes `mapreduce.go`, and
  `stat.go` holds what the stat functions share. The types `avgAccum`,
  `countAccum` and `histogramAccum` go away. Each iterator and values form can
  run on the function's own accumulator, so each function has one
  implementation of its arithmetic.
- Tests, as CLAUDE.md asks for a builtin: a case per overload and per error, in
  `lib/accum` and in the `lib/global` files above.
- `lib/testdata/exports.golden`: the `accum` exports, `mapreduce` in place of
  `map_reduce`.
- `CLAUDE.md` (the package list) and section 8 of `docs/stubgen_plan.md`
  (the entries of `avg`, `count`, `hist`, `max`, `min` and `sum`).
- The debugger goldens that print the builtin packages or the index of a
  package, which a new package shifts:
  `internal/debugger/linemode/testdata/transcript.golden` and
  `tests/debugger/testdata/e3_breakpoints`.

## 7. Programs written before accumulators

| Before | After |
| --- | --- |
| `reduce(xs, func(a, v) {...})` | `reduce(xs, accum.fold(func(a, v) {...}))`. The function is no longer called a last time with one argument. |
| `map_reduce(xs, key, [{ reduce: f, pick: e }, ...])` | `mapreduce(xs, key, { name: accum.pick(e, f), ... })`. The result of a group is a map by name, not a list by position. |
| A reducer written as `func(accum, v)` | A function that takes an accumulator and calls `accum.setup`. |
| `count(a, b, c)` | Removed. `count([a, b, c])`. |
| `sum([1, 2, 3], 10)` (extra arguments ignored) | Argument error. |
| `reduce([1, nil, 3], count)` is 1 (the `nil` ended the accumulation) | 2. |
| `reduce([1, 1, 2], hist)` fails | `{ [1]: 2, [2]: 1 }`. |
| `hist([1, nil])` counts the `nil` | `nil` is skipped. |
| `avg(1, "a")`, `avg("foo")`, `max()` fail with a catchable usage error | Argument error, not catchable. |

## 8. Known limitations

- A composite group key (`&r -> [r.a, r.b]`) makes one group per row (D8). Build
  a string key instead.
- `count` cannot count `nil` values: with a value expression it counts the rows
  for which the expression is not `nil`. Leave the value expression out to count
  rows.
- `avg(nil, 1)` is an argument error although `avg(1, nil)` is 1: a first
  argument of `nil` selects the iterator form.
- `accum.fold(fn, init)` starts every accumulator it sets up from the same
  `init` value. With an `init` that is a list or a map and a `fn` that changes
  it in place (`accum.fold(&a, v -> list.append(a, v), [])`), the groups of a
  `mapreduce` share that one list. Have `fn` return a new value, or use
  `group`.
- A reducer cannot be told apart from any other callable before it is called, so
  passing a fold function to `reduce` fails only at the first call, with the
  error of `Start` or of the function itself.
