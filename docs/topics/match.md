---
id: match
title: The match statement
section: language
order: 20
summary: How a program compares a value with patterns, and takes lists and maps apart with them.
keywords: [match, when, switch, case, pattern, pattern matching, destructuring]
related: [overview, Type, Regex, List, Map, type_of, str.match_first]
---

`match` compares a value with a series of patterns, and runs the block of the
first one that matches. A pattern can be a value, such as `"quit"`, or the shape
of a list or a map, with names for the parts that the program wants. It does the
work of a `switch` of other languages, and of a chain of `if` statements that
test types, lengths and keys.

## A first example

To act on the words of a command, list the forms that it can take, each with the
block that handles it:

```b3
func run(args) {
  match args {
    [] {
      print("usage: todo add TEXT | list")
    }
    ["add", var text] {
      print("adding", text)
    }
    ["list"], ["ls"] {
      print("listing")
    }
    [var command, ...] {
      print(f"unknown command: {command}")
    }
  }
}

run([])
run(["add", "buy tea"])
run(["ls"])
run(["remove", "1"])
```
```output
usage: todo add TEXT | list
adding buy tea
listing
unknown command: remove
```

The value after `match` is computed once. The clauses are tried from top to
bottom, and only the first one that matches runs: there is no fallthrough, and
no `break` to write after a clause.

## Writing the clauses

A clause is one or more patterns, an optional condition that starts with `when`,
and a block. The `{` of the block, and `when`, go on the line where the patterns
end. A list of patterns can go on after a comma, a list or a map pattern can
take several lines, and clauses that share a line are separated by `;`.

```b3
func describe(v) {
  match v {
    0 { print("none") }; 1 { print("one") }
    2, 3,
    4 { print("a few") }
    {
      type: "click"
      pos: [var x, var y]
    } {
      print("click at", x, y)
    }
    _ { print("something else") }
  }
}

describe(1)
describe(4)
describe({type: "click", pos: [10, 4]})
```
```output
one
a few
click at 10 4
```

## Values

To choose by value, write the value. A pattern can be a literal, such as `1`,
`"yes"`, `true` or `nil`, or a name, such as `limit` or `time.SECOND`, which
stands for the value that it has. Any other expression goes in parentheses, as
in `(limit * 2)`, `(modes[0])` or `(f(x))`.

```b3
var limit = 10

func check(v) {
  match v {
    1 { print("one") }
    "yes" { print("agreed") }
    nil { print("nothing") }
    limit { print("at the limit") }
    (limit * 2) { print("at twice the limit") }
    _ { print("something else") }
  }
}

check(1)
check(1.0)
check("1")
check(nil)
check(10)
check(20)
```
```output
one
one
something else
nothing
at the limit
at twice the limit
```

Values are compared with `==`, so the pattern `1` matches `1.0`, and does not
match the string `"1"`. A regex and a type match more than what is equal to
them, as the next two sections say. With a value of a type that a program
created, the `eq` of the type is asked only for two values of the type: a value
of another type does not match it, and nothing is called.

As with `==`, a list or a map that is held in a variable matches only that very
list or map. A pattern that is written with brackets or braces looks inside
instead:

```b3
var origin = [0, 0]

func check(point) {
  match point {
    origin { print("the very same list") }
    [0, 0] { print("another list of two zeros") }
  }
}

check(origin)
check([0, 0])
```
```output
the very same list
another list of two zeros
```

## Regular expressions

To test what a string looks like, use a [Regex] as the pattern. It matches a
string in which it is found anywhere, unless `^` and `$` anchor it to the start
and to the end. A regex in a variable works like one that is written in the
pattern.

```b3
var version = r`^v\d+$`

func kind(word) {
  match word {
    version { print("a version") }
    r`^\s*#` { print("a comment") }
    r`\d` { print("has a digit") }
    _ { print("something else") }
  }
}

kind("v12")
kind("  # to do")
kind("chapter 3, v2")
kind("tea")
kind(12)
```
```output
a version
a comment
has a digit
something else
something else
```

## Types

A pattern whose value is a type matches the values that `is` says are of that
type (see [Type]), and also the type itself. So `Int` matches `1`, and `Int`
too. Error types and capabilities are types, and so are those of packages, such
as `time.Time`, and those that a program creates. A type that is held in a
variable works as one that is written in the pattern does, and when the value is
itself a type, the pattern `Type` matches it, whatever type it is.

```b3
import "error"

func describe(v) {
  match v {
    Int, Float { print("a number") }
    {name: Str, tags: [Str, ...], ...} { print("tagged", v.name) }
    error.NotFound { print("not found") }
    error.IO { print("some other I/O error") }
    Iterable { print("something to go over") }
    _ { print("something else") }
  }
}

describe(2.5)
describe({name: "tea", tags: ["hot"]})
describe(error.NotFound())
describe(error.IO("disk full"))
describe([1])
describe("a")
```
```output
a number
tagged tea
not found
some other I/O error
something to go over
something else
```

The first clause that matches runs, so a type has to come before the types that
include it: `error.NotFound` before `error.IO`, its parent, and `Iter` before
`Iterable`. In the other order, the wider type would take the error of type
`error.NotFound`, or the iterator, and the narrower clause would not run.

To choose by the exact type, without the types that descend from it and without
capabilities, match the type of the value. Here `error.IO` does not match the
type of an `error.NotFound`:

```b3
import "error"

func exact(v) {
  match type_of(v) {
    Int { print("Int") }
    error.IO { print("error.IO") }
    _ { print("another type") }
  }
}

exact(1)
exact(error.IO())
exact(error.NotFound())
```
```output
Int
error.IO
another type
```

### Testing and naming

`var n is T` matches a value `v` when `v is T`, and gives it the name `n`.
Unlike the pattern `T`, it does not match the type `T` itself. In a map pattern,
`{var name is Str}` is short for `{name: var name is Str}`. A `when` can follow,
and `var _ is T` tests without naming.

```b3
func describe(v) {
  match v {
    var n is Int when n > 0 { print("a positive integer:", n) }
    {var name is Str, ...} { print("named", name) }
    [var first is Str, ...] { print("starts with the text", first) }
    _ { print("something else") }
  }
}

describe(3)
describe(-3)
describe({name: "Ada", age: 36})
describe({name: 36})
describe(["add", 2])
```
```output
a positive integer: 3
something else
named Ada
something else
starts with the text add
```

After `var n is` comes a name, such as `Int`, a dotted name, such as
`time.Time`, or an expression in parentheses, as in `var n is (types[0])`. In
the pattern `T`, too, a type that is not a name goes in parentheses, as any
expression does. A `T` that is not a type is a fault, and `var n is nil` is a
syntax error: the pattern for `nil` is `nil`. A pattern of this form does not
match every value, so its clause need not be the last one, and a rest such as
`var others...` takes no type.

## Variables and the wildcard

To accept any value and use it, write `var` and a name. The variable gets the
value, and belongs to the clause: it can be used in the rest of the pattern, in
the `when` condition and in the block. To accept any value and ignore it, write
`_`, which as the last clause is the default.

A name without `var` does not declare a variable: the value is compared with
what the name holds.

```b3
var expected = 5

func check(n) {
  match n {
    expected { print("as expected") }
    var other { print("expected", expected, "but got", other) }
  }
}

check(5)
check(7)
```
```output
as expected
expected 5 but got 7
```

So writing `x { ... }` where `var x { ... }` is meant compares with `x` when
there is a variable `x`. When there is none, it is an error, reported before the
program runs.

A clause that matches everything, which is one with `_` or `var name` and no
`when`, has to be the last one. Anywhere else it is an error, reported before
the program runs, since the clauses after it could never run.

## Lists

To take a list apart, write a list of patterns between brackets. It matches a
list of the same length whose elements match them, one for one: `[]` matches
only the empty list, and `[var a, var b]` only a list of two elements. A value
that is not a list does not match, and is not a mistake.

```b3
func describe(v) {
  match v {
    [] { print("empty") }
    [var only] { print("only", only) }
    [var x, x] { print("twice", x) }
    ["add", var n] when n > 0 { print("add", n) }
    [_, _] { print("some other pair") }
    _ { print("something else") }
  }
}

describe([])
describe([7])
describe([4, 4])
describe(["add", 2])
describe([1, 2])
describe("abc")
```
```output
empty
only 7
twice 4
add 2
some other pair
something else
```

In `[var x, x]`, the second `x` is compared with the value that the first one
took, so the pattern matches a list of two equal values.

A `...` stands for any number of elements, none included, and `var name...`
collects them in a list. A list pattern can have one `...` or one `var name...`,
at the start, in the middle or at the end.

| Pattern | Matches |
| --- | --- |
| `["add", ...]` | a list that starts with `"add"` |
| `[..., var last]` | a list that is not empty |
| `[var first, var rest...]` | a list that is not empty; `rest` has the other elements |
| `[1, ..., 9]` | a list of two elements or more that starts with 1 and ends with 9 |

```b3
import "list"

var steps = ["wake", "wash", "eat", "leave"]

match steps {
  [var first, var rest..., var last] {
    print(first, "then", last)
    list.append(rest, "read")
    print(rest)
  }
}
print(steps)
```
```output
wake then leave
[wash eat read]
[wake wash eat leave]
```

The list that `var rest...` gives is a new one, so changing it leaves the
original as it was.

`[]` does not match `nil`. A `[]str` parameter of the command line that is not
given is `nil`, so to match it with `[]`, give it an empty list as its default:
`!param args = [] {type: "[]str"}`.

An iterator does not match a list pattern. Collect it first with [List],
as in `match List(it) { ... }`.

## Maps

To take a map apart, write its keys, each with a pattern for its value. The
pattern describes the whole map: a map that has another key does not match,
unless the pattern has a `...` to allow other keys. Data from outside, such as
decoded JSON, often has more keys than the program looks at, so a pattern for it
usually needs the `...` too.

```b3
import "encoding/json"

var reply = json.decode(`{"status": "ok", "id": 7, "took_ms": 12}`)

match reply {
  {status: "ok", id: var id} { print("exactly two keys:", id) }
  {status: "ok", id: var id, ...} { print("accepted:", id) }
}
```
```output
accepted: 7
```

The first pattern does not match, because the reply also has `took_ms`.

`var name` alone is short for `name: var name`, and patterns can be put inside
each other. A key that is not a name goes in brackets, as in a map literal.
`{}` matches only the empty map, and `{...}` any map.

```b3
func handle(event) {
  match event {
    {type: "key", var key} { print("key", key) }
    {type: "click", pos: [var x, var y]} { print("click at", x, y) }
    {["content-type"]: var kind, ...} { print("content of type", kind) }
    {} { print("an empty map") }
    {...} { print("some other map") }
  }
}

handle({type: "key", key: "q"})
handle({type: "click", pos: [3, 4]})
handle({["content-type"]: "text/plain", size: 12})
handle({})
handle({type: "resize"})
```
```output
key q
click at 3 4
content of type text/plain
an empty map
some other map
```

A key has to be there for the pattern to match. `{email: nil, ...}` matches a
map whose `email` is nil, and not a map without an `email`, and
`{email: _, ...}` tests only that the key exists:

```b3
func contact(user) {
  match user {
    {email: nil, ...} { print("an empty address") }
    {email: var email, ...} { print("write to", email) }
    _ { print("no email key") }
  }
}

contact({email: "ada@example.com"})
contact({email: nil})
contact({name: "Ada"})
```
```output
write to ada@example.com
an empty address
no email key
```

Only a map matches a map pattern. Errors, times and files have fields but are not
maps: match them by their type, as in `error.IO`, or match one of their fields.
A list or a map pattern does not look inside a value of a type that a program
created either, whatever the type can do: take it by its type, and test its
fields in a condition, as in `var v is Vec when v.x > 0`.

`match` is a reserved word, so a key with that name is read as `m["match"]`, and
not as `m.match`. It can still be written `{match: 1}`.

## Several patterns

To run one block for several cases, separate the patterns with commas. The
clause runs when any of them matches.

```b3
func read(input) {
  match input {
    "q", "quit", ["quit"] { print("bye") }
    1, 2, 3 { print("a small number") }
    _ { print("what?") }
  }
}

read("q")
read(["quit"])
read(2)
read("help")
```
```output
bye
bye
a small number
what?
```

A clause with several patterns cannot declare variables, since the block could
not tell which of them have a value: a `var` in one is an error, reported before
the program runs. Give each such pattern a clause of its own.

## Conditions with when

To ask for more than a pattern can say, add `when` and a condition. The block
runs if a pattern matches and the condition is true, where only `false` and
`nil` count as false, as in `if`. When the condition is false, the next clause
is tried.

```b3
var header_height = 10

func click(pos) {
  match pos {
    [var x, var y] when y < header_height { print("header, at", x) }
    [var x, var y] { print("body, at", x, y - header_height) }
  }
}

click([5, 3])
click([5, 30])
```
```output
header, at 5
body, at 5 20
```

`when` is not a reserved word, and a program can use it as a name.

## break, continue and return

A `match` is not a loop. A `break` or a `continue` in a clause acts on the loop
around the `match`, so a clause can end that loop, or go on to its next value:

```b3
var lines = ["# fruit", "apple", "", "pear", "__END__", "plum"]

for line in lines {
  match line {
    "", r`^\s*#` { continue }
    "__END__" { break }
    _ { print(line) }
  }
}
```
```output
apple
pear
```

A `match` has no value, so it cannot be assigned to a variable. To get a value
out of it, put it in a function and `return` from each clause, as `kind` does
above.

## When nothing matches

When no clause matches, nothing runs and the program goes on after the `match`,
as with an `if` that has no `else`. It is not an error. Where a value that no
clause expects is a mistake, say so with a last clause that throws (see
[errors]):

```b3
func greet(lang) {
  match lang {
    "en" { print("hello") }
    "fr" { print("bonjour") }
  }
}

func strict_greet(lang) {
  match lang {
    "en" { print("hello") }
    "fr" { print("bonjour") }
    _ { throw f"unknown language: {lang}" }
  }
}

greet("de")
print("still running")

try {
  strict_greet("de")
} catch e {
  print(e.message)
}
```
```output
still running
unknown language: de
```
