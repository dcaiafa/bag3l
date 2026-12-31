---
id: overview
title: Language overview
section: language
order: 10
summary: What Bag3l is for, and a tour of the whole language with an example of each part.
keywords: [language, tour, tutorial, introduction, syntax, script form, package form, main, ternary, lambda, f-string, "!param", "!flag", and, break, continue, defer, else, "false", for, func, if, import, is, "nil", not, or, return, "true", var, while, yield]
related: [errors, match, Type, Any, Str, List, Map, Callable, Iter, Reader, exec, str, list, maps, file]
---

Bag3l is a scripting language for the space between the shell and Python. It
runs commands as easily as a shell does, and it has what a shell lacks: numbers,
lists, maps, functions, iterators and errors that can be caught.

This page is a tour for a reader who knows another language. Each section shows
a part of the language and links to the pages with the details. The last two
sections are for quick reference: a [summary of the
syntax][topic:overview#syntax-summary], and [what differs from other
languages][topic:overview#differences-from-other-languages].

## A first script

This script counts the commits of each author of a git repository, and shows
the authors with the most:

```b3
#!/usr/bin/env bag3l
!param top = 5 {type: "int", desc: "how many authors to show"}

import "str"

var commits = {}
for author in str.lines(e`git log --format=%an`) {
  commits[author] = (commits[author]? or 0) + 1
}

var ranking = commits |
  map(&name, n -> {name: name, commits: n}) |
  sort(".commits,d") |
  take(top)

for r in ranking {
  print(f"{r.commits %5d}  {r.name}")
}
```

It has most of what makes the language: a parameter of the command line, a
command whose output is read line by line, a map, a pipeline and a formatted
string. Saved as `authors.b3`, it runs with `bag3l`, and `-c` runs a program
that is given as text:

```sh
bag3l authors.b3
bag3l authors.b3 10
bag3l -c 'print(1 + 2)'
```

A script runs from top to bottom. A statement ends at the end of its line, and
`;` separates statements on one line. A line that ends with an operator, a comma
or an open bracket continues on the next one. A comment starts with `//` or `#`
and goes to the end of the line.

## Values and variables

`var` declares a variable, and `=` changes one that exists. A variable can hold
a value of any type, and is `nil` until it gets one. Using a name that is not
declared is an error, reported before the program runs.

```b3
var name = "Ada"
var x, y = 1, 2
var later

x, y = y, x
later = [name, 36]
print(x, y, later)

if true {
  var name = "Grace"
  print(name)
}
print(name)
```
```output
2 1 [Ada 36]
Grace
Ada
```

A variable belongs to the block that declares it, and an inner block can
declare the same name again, as the `if` above does. The name `_` takes a value
that is not needed.

| Type | Literals |
| --- | --- |
| [Nil] | `nil` |
| [Bool] | `true`, `false` |
| [Int] | `42`, `'a'` (the number of a character) |
| [Float] | `3.14` |
| [Str] | `"text"`, `f"{x}"`, `` `raw` `` |
| [List] | `[1, 2]` |
| [Map] | `{name: "Ada"}` |
| [Regex] | `` r`[a-z]+` `` |
| [Func] | `func(x) { ... }`, `&x -> x + 1` |

## Strings

A string in double quotes takes the usual escapes, such as `\n` and `\"`. A raw
string, between backticks, takes none and can span several lines. An f-string
puts the value of each `{expression}` in the text, and a format after the
expression, as in `{price %.2f}`, says how to write it. A format also works
outside of an f-string: `n %03d` is a string.

```b3
var item = "tea"
var price = 3.5

print(f"{item} costs {price %.2f}")
print(7 %03d)
print(`no \n escape`)
print("total: " + Str(12))
print(item[0:2], len(item))
```
```output
tea costs 3.50
007
no \n escape
total: 12
te 3
```

`+` joins strings only: a number has to be converted with `Str(v)`, or written
in an f-string. Strings do not change, and their lengths and indexes count bytes
(see [Str]). The functions that search, split and change text are in the package
[str].

## Lists and maps

A list holds values in order. A map holds values by key, and remembers the order
in which the keys were added.

```b3
import "list"

var nums = [10, 20, 30]
list.append(nums, 40)
print(nums[0], nums[-1], nums[1:3])
print([0, nums..., 50])

var user = {name: "Ada", langs: ["en", "fr"]}
user.age = 36
user["age"] += 1
print(user.name, user.age, user.langs[1])
print(user.email?, user.address.city?)
print(has(user, "email"), len(user))
```
```output
10 40 [20 30]
[0 10 20 30 40 50]
Ada 37 fr
<nil> <nil>
false 3
```

Reading a key that is missing, or an index out of range, ends the program. A `?`
at the end of the read gives `nil` instead, and covers the whole chain before
it: `user.address.city?` is `nil` when there is no `address` either. In a map
literal, `[key]: value` uses the value of an expression as the key.

A variable refers to a list or a map, so assigning one to another variable does
not copy it, and `==` tells whether two are the very same one. [deep_equal]
compares their contents. See [List] and [Map].

## Types

Every value has a type, and a type is a value too: `type_of(v)` returns the type
of `v`, and `Int`, `Str`, `List` and the other names in the table above are the
types. `v is T` tests a value against a type, and `v is not T` is its negation.
Calling a type converts a value to it, or makes a new value: `Int("42")`,
`List(range(3))`. A `match` chooses by type, and a `catch` takes errors by
type.

```b3
var n = Int("42")

print(n + 1, type_of(n))
print(n is Int, n is not Str, type_of(n) == Float)
print(List(range(3)))
```
```output
43 Int
true true false
[0 1 2]
```

[Type] has all the types, and what each test tells. A program can create
[types of its own][topic:overview#types-of-your-own].

## Operators

From the ones that bind most tightly to the ones that bind least:

| Operators | Meaning |
| --- | --- |
| `not` `-` `+` | before an operand |
| `*` `/` | multiply, divide |
| `+` `-` | add (or join strings), subtract |
| `\|` | pass a value to a function (see [pipelines][topic:overview#iterators-and-pipelines]) |
| `==` `!=` `<` `<=` `>` `>=` `is` `is not` | compare, test the type |
| `and` | both |
| `or` | either |
| `c ?? a : b` | `a` when `c` is true, `b` otherwise |

```b3
var n = 7

print(n / 2, n / 2.0, mod(n, 2))
print(n > 5 and n < 10)
print(n > 5 ?? "big" : "small")
print(nil or "default")
print(not (n == 7))
```
```output
3 3.5 1
true
big
default
false
```

Dividing two integers gives an integer, and [mod] gives the remainder. `and` and
`or` give one of their operands, so `v or d` is a default for a `v` that is
`nil`. Since `not` binds tightly, `not a == b` means `(not a) == b`: write
`not (a == b)` or `a != b`.

## Control flow

The conditions of `if` and `while` take no parentheses, and the braces are
required. Only `false` and `nil` count as false: `0`, `""` and `[]` are true
(see [Bool]).

```b3
var n = 3
while n > 0 {
  n--
}

if n < 0 {
  print("negative")
} else if n == 0 {
  print("zero")
} else {
  print("positive")
}

for x in [1, 2, 3, 4] {
  if x == 2 {
    continue
  }
  if x == 4 {
    break
  }
  print(x)
}

for i, word in enumerate(["a", "b"]) {
  print(i, word)
}

for key, value in {x: 1, y: 2} {
  print(key, value)
}
```
```output
zero
1
3
0 a
1 b
x 1
y 2
```

`else` has to be on the line of the `}` before it. A `for` loop goes over a
list, a map or an iterator; there is no `for` with a counter, and [range] gives
the numbers for one: `for i in range(10)`. A list gives its values without their
indexes, which [enumerate] adds.

`match` compares a value with patterns, and runs the block of the first clause
that matches. A pattern can be a value, or the shape of a list or a map, with
`var` to name its parts, and `_` matches anything:

```b3
var commands = [["add", "tea"], {type: "key", key: "q"}, 7]

for command in commands {
  match command {
    ["add", var item] { print("add", item) }
    {type: "key", var key} { print("key", key) }
    _ { print("unknown:", command) }
  }
}
```
```output
add tea
key q
unknown: 7
```

[The match statement][topic:match] has all the patterns.

## Functions

`func` declares a function, and `return` gives its results, which can be more
than one. A function is a value like any other. It can be written in place, as
`func(x) { ... }` or, when it is a single expression, as the lambda `&x -> ...`,
and it keeps the variables around it that it uses.

```b3
func divide(a, b) {
  return a / b, mod(a, b)
}

var quotient, rest = divide(17, 5)
print(quotient, rest)

func counter() {
  var n = 0
  return func() {
    n++
    return n
  }
}

var tick = counter()
tick()
print(tick())

var double = &x -> x * 2
print(double(21))
```
```output
3 2
2
42
```

A function that the program declares does not check the number of its arguments:
the missing ones are `nil`, and the extra ones are dropped. A builtin does
check. `f(items...)` passes the elements of a list as arguments. See [Callable].

In a script, a function has to be declared before the code that names it. A
program with a `main` function has no such rule: see [scripts and
packages][topic:overview#scripts-and-packages].

`defer` puts off a call until the function that it is in ends, in whatever way
that happens. The calls run in reverse order:

```b3
func work() {
  defer print("last")
  defer print("first")
  print("working")
}

work()
```
```output
working
first
last
```

## Iterators and pipelines

An iterator gives values one at a time, as they are asked for. The operator `|`
passes the value on its left to the function on its right, as the first
argument: `a | f` is `f(a)`, and `a | f(b)` is `f(a, b)`. Together they make
pipelines, in which nothing runs until the last step asks for a value.

```b3
var squares = range(1, 100) |
  filter(&n -> mod(n, 2) == 0) |
  map(&n -> n * n) |
  take(3)
print(List(squares))

print([3, 1, 2] | sort)
print({name: "Ada"} | .name)
```
```output
[4 16 36]
[1 2 3]
Ada
```

`List(it)` collects an iterator into a [List]; to print the iterator itself does
not show its values. An iterator can be used only once.

A function that has a `yield` is a generator: calling it gives an iterator, and
its body runs as the values are asked for.

```b3
func countdown(n) {
  while n > 0 {
    yield n
    n--
  }
}

for n in countdown(3) {
  print(n)
}
print(countdown(4) | sum)
```
```output
3
2
1
10
```

[map], [filter], [sort], [take], [first], [sum], [count] and [reduce] are some
of the builtins that work on iterators. See [Iter].

## Running commands

An exec literal, a command between `` e` `` and `` ` ``, makes a process, which
is a [Reader] of what the command writes to its standard output. [read] reads
all of it, and [str.lines] reads it line by line while the command runs.

```b3
import "str"

var name = "my notes.txt"
var opts = ["-n", "wrote"]

print(read(e`echo {opts...} {name}`))

for line in str.lines(e`printf "b\na\n"` | e`sort`) {
  print("line:", line)
}
```
```output
wrote my notes.txt
line: a
line: b
```

`{expression}` is always one argument, even when its text has spaces, so nothing
needs to be quoted. `{list...}` is one argument for each element. `|` makes the
value on its left the standard input of the command on its right: another
process, a string or a file.

No shell is involved, so an exec literal has no globs, no variables and no
redirections, and a `|` inside one is an argument like any other. To have them,
run a shell: `` e`sh -c "ls *.txt | wc -l"` ``.

A command starts when its output is first read, so one that is never read never
runs. To let the output through to the standard output of the program, pass it
to [io.out]:

```b3
import "io"

e`echo building` | io.out()
```
```output
building
```

A command that exits with a status other than zero raises an [error.Exec] when
it is read; [exec.read_all] returns the status instead. The package [exec] also
sets the directory and the environment of a command.

## Errors

`throw` raises an error, and `try` and `catch` handle it. A clause
`catch e is T` takes only the errors of type `T`, and `catch e` takes any:

```b3
import "error"
import "file"

func load(name) {
  try {
    return file.read_all(name)
  } catch e is error.NotFound {
    return "defaults"
  }
}

print(load("no-such-file.conf"))

try {
  throw "out of tea"
} catch e {
  print("caught:", e.message)
}
```
```output
defaults
caught: out of tea
```

A mistake of the program itself, such as dividing by zero, reading a missing key
or giving a builtin the wrong type of argument, is not an error but a **fault**.
No `catch` stops a fault: it ends the program. [Errors, try and
catch][topic:errors] has the whole story.

## Scripts and packages

The file that `bag3l` runs can be written in two forms. All the examples so far
are in **script form**: the statements are at the top level, and they run from
top to bottom. A file that declares a function named `main` at its top level is
in **package form**: the top level only declares things, and the program starts
at `main`.

```b3
var greeting = "hello"

func main() {
  greet("Ada")
}

func greet(name) {
  print(f"{greeting}, {name}")
}
```
```output
hello, Ada
```

| | Script form | Package form |
| --- | --- | --- |
| Has a top-level `func main` | no | yes, in the file that runs |
| Top level | any statement | only `var` and `func`, after the parameters and the imports |
| What runs | the statements, in order | the values of the `var`s, in order, and then `main` |
| Order of the functions | each before the code that names it | any |

In package form `greet` can come after `main`, and two functions can call each
other. In script form they cannot, since each would have to come first. The
program calls `main` by itself: a `main()` at the end of the file is a statement
at the top level, which is not allowed. Functions that are declared inside
another function follow the rule of script form in both.

Start with a script. Give it a `main` when the order of its functions gets in
the way, or when it grows.

`import` makes a package available, under the last part of its name or under a
name that the program chooses. The imports come before any other code. Besides
the packages of the library, a program can import its own. A package is a
directory of `.b3` files, all in package form and without a `main`, and `//`
stands for the directory of the program. With the file `util/text.b3`:

```text
func shout(s) {
  return s + "!"
}
```

the program in the directory above it can say:

```text
import "//util"
import fp "path/filepath"

print(util.shout("hello"))
print(fp.base("/tmp/notes.txt"))
```

It prints `hello!` and `notes.txt`. The files of a package see each other's
functions and variables without an import. A program that imports the package
can use its functions, and read its variables, as in `util.limit`. It gets the
value that the variable has at that moment, and cannot assign to it: only the
package can.

The file that runs can use the packages of the library without importing them,
which is handy with `-c`. The files of a package that it imports cannot, so
import what a file uses.

## Types of your own

`Type` creates a type from its name and a map of functions, the [traits][Type],
which say what its values can do, such as how they are written, added or
ordered. There are no other declarations. Calling the type makes a value, which
holds what the function `new` returned, and [unwrap] gives that back.

```b3
var Money = Type("Money", {
  new: func(cents) { return cents },
  str: func(m) { return f"${unwrap(m) / 100.0 %.2f}" },
  add: func(a, b) { return Money(unwrap(a) + unwrap(b)) },
  cmp: func(a, b) { return unwrap(a) - unwrap(b) },
})

func main() {
  var prices = [Money(1000), Money(199), Money(250)]

  print(Money(250) + Money(199))
  print(sum(prices))
  print(sort(prices))
  print(type_of(prices[0]), prices[0] is Money)
}
```
```output
$4.49
$14.49
[$1.99 $2.50 $10.00]
Money true
```

A type has no methods: functions take its values, as in `dot(v, w)` or
`v | dot(w)`. A package exports a type by declaring a variable that holds it.
With the file `geom/vec.b3`:

```text
var Vec = Type("geom.Vec", {
  new: func(x, y) { return {x: x, y: y} },
  str: func(v) { return f"({unwrap(v).x}, {unwrap(v).y})" },
  add: func(a, b) {
    return Vec(unwrap(a).x + unwrap(b).x, unwrap(a).y + unwrap(b).y)
  },
})

func dot(a, b) {
  return unwrap(a).x * unwrap(b).x + unwrap(a).y * unwrap(b).y
}
```

the program in the directory above it can say:

```text
import "//geom"

var v = geom.Vec(3, 4)

print(v + geom.Vec(1, 1), type_of(v), v is geom.Vec)
print(v | geom.dot(v))
```

It prints `(4, 5) geom.Vec true` and `25`. [Type] has all that a type can do,
and what its values cannot.

## Program parameters

`!param` declares an argument of the command line, and `!flag` an option. They
come first in the file, and the program uses them as variables:

```b3
!param dir = "." {desc: "where to look"}
!param patterns {type: "[]str", desc: "what to look for"}
!flag max = 10 {type: "int", desc: "how many results to show"}
!flag verbose {type: "bool"}

print(dir, patterns, max, verbose)
```

```sh
bag3l search.b3 src todo fixme --max 3 --verbose
bag3l search.b3 --help
```

The first command prints `src [todo fixme] 3 true`, and the second one describes
the parameters. The types are `str`, which is the default, `int`, `float`,
`bool` and `[]str`, a list that takes the arguments that remain. A parameter
that is not given has its default value, or `nil` if it has none, and
`required: true` makes it an error to leave it out.

## Syntax summary

| Syntax | Meaning |
| --- | --- |
| `var a, b = 1, 2` | declare variables |
| `a, b = b, a` | assign |
| `n += 1`, `n++` | update; also `-=`, `*=`, `/=`, `--` |
| `if c { } else if d { } else { }` | condition |
| `match v { 1, 2 { }; [var x, ...] { }; _ { } }` | run the first clause that matches |
| `match v { Int { }; var s is Str { } }` | choose by type, and name the value |
| `while c { }` | loop |
| `for x in v { }`, `for k, v in m { }` | loop over a list, a map or an iterator |
| `break`, `continue` | leave a loop, go on to its next value |
| `func f(a, b) { return a, b }` | declare a function |
| `func(a) { }`, `&a, b -> a + b`, `&-> 1` | function values |
| `f(list...)`, `[list..., 1]` | spread a list |
| `yield v` | give a value from a generator |
| `defer f()` | call when the function ends |
| `throw e` | raise an error |
| `try { } catch e is T { } catch e { }` | handle errors |
| `c ?? a : b` | ternary |
| `v is T`, `v is not T` | test the type of a value |
| `Int(v)`, `Str(v)`, `List(it)` | convert to a type |
| `Type("Vec", {add: f})` | create a type |
| `v \| f(x)`, `v \| .name` | pipeline |
| `v[i]`, `v[-1]`, `v[a:b]` | index, slice |
| `m.key`, `m["key"]`, `m.key?` | read a key; `?` gives `nil` when it is missing |
| `{a: 1, ["b c"]: 2}`, `{[k]: v}` | map; a key that is not a name goes in brackets |
| `f"{x} {y %.2f}"`, `y %.2f` | f-string, format |
| `` e`cmd {arg} {args...}` `` | command |
| `` r`regex` ``, `` `raw` `` | regular expression, raw string |
| `import "str"`, `import s "str"` | import a package |
| `!param x = 1 {type: "int"}`, `!flag x` | parameter of the program |
| `// comment`, `# comment` | comment |

## Differences from other languages

| Do not expect | In Bag3l |
| --- | --- |
| `0`, `""` and `[]` to be false | only `false` and `nil` are |
| `a ?? b` to be a default for `nil` | `??` is the ternary, `c ?? a : b`; the default is `a or b` |
| `%` to be the remainder | it is a format; use [mod] |
| `'text'` to be a string | single quotes are for one character, an [Int] |
| `&&`, `\|\|` and `!` | `and`, `or` and `not` |
| `not a == b` to negate the comparison | it is `(not a) == b` |
| `"n = " + 1` to work | convert with [Str], as in `Str(1)`, or use an f-string |
| `int(v)` or `parseInt(v)` to convert | call the type, which is capitalized: `Int(v)`, `Float(v)`, `Str(v)` |
| `type(v)` to give a name, as in `"int"` | `type_of(v)` gives a type: `type_of(v) == Int`, or `v is Int` |
| `v is nil` to test for nil | `is` takes a type: `v == nil`, or `v is Nil` |
| `not v is T` to negate the test | `v is not T` |
| `[1] == [1]` to be true | it compares identity; use [deep_equal] |
| `m.missing` to give `nil` | it is a fault; `m.missing?` gives `nil` |
| `m.keys()` or `s.upper()` | values have no methods; use the packages, as in `str.to_upper(s)` |
| `for i, x in list` | use `enumerate(list)` |
| `x in list` as an expression | use [has] |
| `break` to leave a `match` | it leaves the loop around the `match` |
| a name in a pattern to take the value | it is compared; `var name` takes it |
| `else` or `catch` on a line of its own | it goes on the line of the `}` before it |
| a line that starts with `\|` | end the line before it with the `\|` |
| `/* ... */` comments | only `//` and `#` |
| `main()` at the end of the file | `main` is called for you |
| a script to call a function declared below | declare it first, or write a `main` |
| `{"key": 1}` | `{key: 1}`, or `{["key"]: 1}` |
| `catch` to stop every failure | a fault cannot be caught |
| a shell in `` e`...` `` | globs, variables and `\|` need `sh -c` |
