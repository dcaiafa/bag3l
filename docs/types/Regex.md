---
name: Regex
summary: Represents a compiled regular expression that matches text.
keywords: [regexp, regular expression, pattern, match, compile]
related: [str.match_first, str.match_all, str.replace, str.split]
---

A `Regex` is a regular expression: a pattern that describes the text to look
for. A program writes one as a literal, or builds it from a string with
`Regex(s)`, and gives it to the functions of [str] that search, replace and
split text.

## Literals

A regex literal is `r` followed by the pattern between backticks. The pattern
is raw: a backslash is just a backslash, so ``r`\d+` `` holds the three
characters `\d+` and needs no doubling, unlike the string `"\\d+"`. The only
character that a literal cannot hold is a backtick. A literal can span several
lines.

```b3
import "str"

var date = r`^(\d+)-(\d+)-(\d+)$`

print(str.match_first("2024-05-06", date))
print(str.match_first("May 6", date))
print(str.split("a, b,c", r`,\s*`))
print(str.replace("Ada Lovelace", r`(\w+) (\w+)`, "$2, $1"))
```
```output
[2024-05-06 2024 05 06]
<nil>
[a b c]
Lovelace, Ada
```

## Building a regex from a string

When a pattern is only known while the program runs, `Regex(s)` compiles a
string. A string that is not a valid pattern is a fault. Printing a regex shows
its pattern.

```b3
import "str"

var word = "cat"
var re = Regex("^" + word + "\\d*$")

print(re)
print(str.match_first("cat42", re))
print(str.match_first("dog", re))
```
```output
^cat\d*$
[cat42]
<nil>
```

## Syntax

Patterns use the syntax of Go's [regexp package](https://pkg.go.dev/regexp/syntax),
which is the RE2 syntax. It has classes (`\d`, `\w`, `[a-z]`, `\p{L}`), groups,
alternation (`a|b`), repetition (`*`, `+`, `?`, `{2,5}`) and the anchors `^`
and `$`. It has no backreferences (`\1`) and no lookahead or lookbehind
(`(?=...)`, `(?<=...)`): a pattern that uses them is not valid. Options are
set inside the pattern, as in `(?i)` for matching without regard to case.

A pattern is not anchored: it matches wherever it fits in the text, and `^` and
`$` pin it to the start and to the end.

```b3
import "str"

print(str.match_first("HELLO", r`hello`))
print(str.match_first("HELLO", r`(?i)hello`))
print(str.match_first("say hello", r`^hello`))
print(str.match_first("ab1", r`\d`))
```
```output
<nil>
[HELLO]
<nil>
[1]
```

## Using a regex

These functions of [str] take a `Regex` where they would take a string:

- [str.match_first] gives the first match as a list of strings: the whole
  match, then the text of each group. [str.match_all] gives a list of those
  lists, one per match. Both give nil when nothing matches.
- [str.replace] replaces each match, with a string that can refer to the groups
  as `$1`, `$2`, or with the result of a function.
- [str.split] splits a string at each match.

## Comparison

A regex is a value that can be stored, passed around and compared with `==`,
but two regexes are equal only when they are the very same value: two that
were compiled from the same pattern are not. A regex has no length, no
elements and no fields, and cannot be added to a string.

```b3
var a = Regex("a+")

print(a == Regex("a+"))
print(a == a)
```
```output
false
true
```
