# The `match` statement

This document specifies `match`: a statement that compares a value with a list
of patterns and runs the block of the first one that matches. A pattern can test
a value, look inside a list or a map, and give names to the parts that it finds.

The model is [GDScript's `match`][gdscript], whose patterns read like the
values that they match. Section 10 lists where this design differs from it.

Status: implemented.

[gdscript]: https://docs.godotengine.org/en/stable/tutorials/scripting/gdscript/gdscript_basics.html#match

## 1. The user's view

```
!param args = [] {type: "[]str"}

match args {
  [] {
    print("usage: todo add TEXT | done N... | list")
  }
  ["add", var text] {
    add(text)
  }
  ["done", var first, var others...] {
    finish([first, others...])
  }
  ["list"], ["ls"] {
    show()
  }
  [var command, ...] {
    print(f"unknown command: {command}")
  }
}
```

```
match event {
  {type: "key", key: "q", ...} {
    return
  }
  {type: "key", var key, ...} {
    insert(key)
  }
  {type: "click", pos: [var x, var y], ...} when y < header_height {
    click_header(x)
  }
  {type: "click", pos: [var x, var y], ...} {
    click(x, y - header_height)
  }
  _ {
    print("ignored:", event)
  }
}
```

```
for line in str.lines(f) {
  match line {
    "", r`^\s*#` { continue }          // blank, or a comment
    "__END__"    { break }             // leaves the for
    _            { process(line) }
  }
}
```

- The clauses are tried from top to bottom, and only the first that matches
  runs. There is no fallthrough and no `break` to write.
- When no clause matches, nothing runs, as with an `if` without an `else`.
- `_` matches anything. As the last clause it is the "default".
- A **literal** or a **name** is compared with the value. `var name` matches
  anything and declares `name` for the clause.
- A **type** also matches the values that are of it, and `var name is T` tests
  the type and declares `name` (`specs/types.md`).
- `[...]` and `{...}` match a list and a map, with a pattern for each part. They
  describe the whole value, unless they have a `...`, which says that there may
  be more.
- `when` adds a condition to a clause.

## 2. Decisions

| # | Decision |
| --- | --- |
| D1 | `match` is a statement. It has no value. |
| D2 | `match` is a reserved word. The builtins with that name are renamed: `str.match` to `str.match_first`, and `path/filepath.match` to `path/filepath.matches` (section 7). |
| D3 | `when` is not a reserved word. It is recognized by position, as `in` is in `for`. |
| D4 | A bare name in a pattern is a value to compare with. Only `var` declares a variable. |
| D5 | Values are compared with `==`, so `1` matches `1.0`. There is no second notion of equality. |
| D6 | A regex matches a string that it finds a match in, besides the regex itself, and a type the values that are of it, besides the type itself. |
| D7 | List and map patterns are exact. `...` opens them. |
| D8 | A pattern never faults because of the value that it is given: a value of another type does not match. |
| D9 | When no clause matches, execution goes on after the `match`. It is not a fault. |
| D10 | A clause that matches everything must be the last. Any other place is a compile error, as it is for a catch-all `catch`. |
| D11 | `break` and `continue` in a clause act on the loop around the `match`. |

## 3. Syntax

```
match_stmt    = 'match' expr '{' match_clauses? '}'
match_clauses = @list(match_clause, ';') ';'?
match_clause  = @list(pattern, ',') match_guard? '{' stmts '}'
match_guard   = ID expr                               // the ID must be `when`

pattern = 'var' ID
        | 'var' ID 'is' type_name
        | value_pattern
        | list_pattern
        | map_pattern

value_pattern = pattern_name | '-'? NUMBER | CHAR | string_literal | regex
              | 'true' | 'false' | 'nil'
              | '(' expr ')'
pattern_name  = ID                                    // `_` is the wildcard
              | pattern_name '.' ID
type_name     = pattern_name | '(' expr ')'

list_pattern       = '[' list_pattern_elems? ']'
list_pattern_elems = @list(list_pattern_elem, comma_semicolon) comma_semicolon?
list_pattern_elem  = pattern | 'var' ID '...' | '...'

map_pattern       = '{' map_pattern_elems? '}'
map_pattern_elems = @list(map_pattern_elem, comma_semicolon) comma_semicolon?
map_pattern_elem  = id_or_keyword ':' pattern
                  | '[' expr ']' ':' pattern
                  | 'var' ID
                  | 'var' ID 'is' type_name
                  | '...'
```

`MATCH` joins `id_or_keyword`, so `{match: 1}` stays valid as a map literal.

`lox` generates the parser from this grammar without conflicts. In particular
the `{` after the subject, after a pattern and after a guard is never taken for
a map literal, and `match [a, b] {` and `match {k: v} {` parse as expected.

Consequences of the automatic semicolon, which are those of the other
statements:

- The `{` of a clause goes on the line where its patterns end, and so does
  `when`.
- A list of patterns can break after a comma.
- Clauses on one line are separated by `;`: `match n { 0 { a() }; _ { b() } }`.
- List and map patterns can span lines, with or without commas at the ends of
  the lines, as literals do.

## 4. Patterns

### 4.1 Wildcard: `_`

Matches any value, `nil` included, and declares nothing. It is the blank
identifier that `var _` and `for _, v in m` already have.

### 4.2 Binding: `var name`

Matches any value and declares `name` with it. The variable belongs to the
clause: it is visible in its guard and its block, and also in the rest of the
pattern, because scoping goes from left to right as it does in a block. So
`[var x, x]` matches a list of two equal values, and in `[x, var x]` the first
`x` is a variable of an outer scope.

A block can declare the name again, as the block of a `catch` can. Each time a
clause is tried it has new variables, so a closure that captures one keeps its
value when the `match` is in a loop.

`var _` is the same as `_`. Declaring a name twice in one pattern is the usual
compile error for a name that is already in the scope.

`var name is T` matches when `v is T` (`specs/types.md` section 4), and declares
`name` with `v`. It tests only what `is` does: unlike the value pattern `T`, it
does not match the type `T` itself. `T` is a name or an expression in
parentheses, evaluated each time the pattern is tried, before `name` is
declared, so it cannot see the variable. A `T` that is not a type is a fault, as
for the operator, whatever the value is, and `var name is nil` is a syntax
error. It does not match everything (D10), and `var _ is T` declares nothing.

### 4.3 Values

A value pattern is an expression. A value `v` matches the value `p` of the
pattern when either:

- `v == p`; or
- `p` is a type and `v is p` (`specs/types.md` section 4); or
- `p` is a [Regex], `v` is a [Str], and `p` matches somewhere in `v`, as in
  `str.match_first`. `^` and `$` anchor it.

| Pattern | Example |
| --- | --- |
| literal | `1`, `-1.5`, `'a'`, `"text"`, `f"{prefix}.txt"`, `true`, `nil` |
| regex | `` r`^v\d+$` `` |
| name | `limit`, `time.SECOND`, `config.mode` |
| type | `Int`, `error.IO`, `time.Time`, `Iterable` |
| any other expression, in parentheses | `(limit * 2)`, `(modes[0])`, `(f(x))` |

`==` is false, never a fault, for values of different types (D8), and it gives
patterns the meaning that it has everywhere else. A type of a program can have an
`eq`, which `==` calls only with two values of that type (D16 of
`specs/types.md`), so a pattern runs no code and does not fault because the value
is of another type. For two values of the type, what `eq` raises leaves the
`match`.

- `1` matches `1.0`, since `1 == 1.0`. GDScript is stricter here. A second
  equality for patterns only would be harder to remember than useful.
- A list or a map in a variable matches by identity: with `var p = [1, 2]`, the
  pattern `p` matches that very list, while the pattern `[1, 2]` matches any
  list of 1 and 2.

The rules of types and of regexes add to `==` and take nothing from it: a type
still matches itself, and a `Regex` is never equal to a `Str`, so without its
rule such a pattern could not match a string at all. They follow from the value
and not from the syntax, so a type or a regex in a variable works like one that
is written in the pattern. So `match v { Int { } }` takes the values of the type,
and `match type_of(v) { Int { } }` asks for the exact type: `error.IO` there does
not match the type of a `NotFound` error. The clauses are tried in order, so a
type has to come before its parent, and before a capability that it has.

When `type_of` is the builtin, a string literal as a pattern of `match type_of(x)` is
a compile error (`specs/types.md` section 8): it could never match.

The expression is evaluated each time the pattern is tried, and only then. It
can fail as anywhere else: the pattern `config.mode` is a fault when `config`
has no `mode`.

Parentheses are required around expressions that are not a literal or a name
because `[` and `{` start patterns, and because they show at a glance that a
clause runs code. They have no other meaning.

The mistake to expect is to write `x { ... }` for `var x { ... }`. When no `x`
exists it is reported before the program runs (`Symbol "x" not found.`), and
when one exists the clause compares with it, as D4 says.

### 4.4 Lists: `[p1, p2, ...]`

Matches a `List` whose elements match the patterns, one for one. The length is
tested first, so `[var a, var b]` matches lists of exactly two elements and `[]`
only the empty list.

One element of the pattern can be a **rest**, which stands for any number of
elements, none included:

| Pattern | Matches |
| --- | --- |
| `["add", ...]` | a list that starts with `"add"` |
| `[..., var last]` | a list that is not empty |
| `[var first, var rest...]` | the same; `rest` is a list of the others |
| `[1, ..., 9]` | a list of at least two elements that starts with 1 and ends with 9 |

`...` ignores the elements and `var name...` collects them in a new list,
which shares nothing with the one that was matched. The `...` goes after the
name, as in `[rest..., 1]`. A pattern with two rests is a compile error.

Only a `List` matches. An iterator does not, because looking at its values
would consume them: match the result of `List(it)`.

### 4.5 Maps: `{key: p, ...}`

Matches a `Map` that has each key, with a value that matches the key's pattern,
and no other keys. A `...`, at any place but by convention at the end, allows
other keys. `{}` matches only the empty map, and `{...}` any map.

| Element | Meaning |
| --- | --- |
| `name: p` | the key `"name"` has a value that matches `p` |
| `[expr]: p` | the same for the key that is the value of `expr` |
| `var name` | short for `name: var name` |
| `var name is T` | short for `name: var name is T` |
| `...` | there may be other keys |

- The keys are written as in a map literal.
- A key has to be there: `{email: nil, ...}` matches `{email: nil}` and not
  `{}`. `{email: _, ...}` tests only that the key exists.
- Keys are looked up as in `m[k]`, so the key `[1]` does not find `1.0`. Values
  are compared as in section 4.3.
- The order of the keys does not matter. The patterns are tried in the order
  in which they are written.
- The same name twice as a key, or two `...`, is a compile error. Keys in
  brackets are not checked: each counts as one key.

Exactness (D7) is what makes `{}`, `[]` and `{name: var n}` mean what they look
like, and one rule serves lists and maps. The price is a `...` in most patterns
for records that come from outside, such as decoded JSON.

Only a `Map` matches. Errors, times, files and other values with fields do
not: match their type, as in `error.IO`, or one of their fields.

### 4.6 Several patterns

`p1, p2 { ... }` matches when one of the patterns does. They are tried from
left to right, and the ones after the first match are not tried.

The patterns of such a clause cannot declare variables, because the block could
not know which ones have a value. This is a compile error:

```
a clause with several patterns cannot declare variables
```

A comma separates whole patterns only. There are no alternatives inside a list
or a map pattern.

### 4.7 Guards: `when`

`patterns when condition { ... }` runs the block when a pattern matches and the
condition is true, in the sense that `if` gives to true. The condition can be
any expression and sees the variables of the pattern. It is evaluated only
after a pattern matched, once for the clause. When it is false, the `match` goes
on to the next clause, not to the next pattern of the same clause.

Guards also stand for what the patterns lack, such as ranges:

```
match value {
  var n is Int when n > 0 { ... }
  {var id, ...} when id >= 100 and id < 200 { ... }
}
```

## 5. Semantics

1. The subject, the expression after `match`, is evaluated once.
2. The clauses are tried in order (section 4). A pattern is tried from left to
   right, and is abandoned at the first part that does not match.
3. The block of the first clause that matches runs in a scope of its own, inside
   the scope of the clause's variables. Execution then goes on after the `match`.

Further rules:

- **Control flow.** A `match` is not a loop: `break` and `continue` in a clause
  act on the enclosing loop, and are the usual error if there is none. This
  differs from the `switch` of C and Go, and is what makes the third example of
  section 1 work. `return`, `throw`, `yield` and `defer` do what they do in an
  `if`.
- **Unreachable clauses.** A clause matches everything when it has no guard and
  one of its patterns is `_` or `var name`. If it is not the last one, it is a
  compile error (D10):

  ```
  a clause that matches everything must be the last clause of its match
  ```

  Nothing else is checked: a repeated literal, or a clause that an earlier one
  covers, is accepted.
- **Changes during the match.** Patterns read the subject as they go. If an
  expression in a pattern, or another coroutine that it lets run, changes the
  list or the map that is being matched, a later part of the pattern sees the
  change: a key that is no longer in the map does not match.
- **Script and package form.** `match` is a statement like `if`: it is allowed at
  the top level of a script, and not of a file in package form.
- **An empty `match x {}`** is valid, and evaluates `x`.

## 6. Implementation

### 6.1 Parser

`lexer.lox` gets `MATCH = 'match'`, `parser.lox` the grammar of section 3, and
`parser.go` the actions. As `on_catch_clause__typed` does for its word, the
action of `match_guard` checks the identifier: `expected "when" or "{" after the
pattern, found "..."`. The action of `pattern_name` turns `_` alone into the
wildcard. In `_.x` it leaves a `SimpleRef` to `_`, which already fails with `_
cannot be used as a value`.

A block ends in `}`, so no token changes in the lexer's list of what takes an
automatic semicolon.

### 6.2 AST

`internal/ast/match_stmt.go` has the statement and `internal/ast/pattern.go` the
patterns:

```go
type MatchStmt struct {
	PosImpl
	Subject Expr
	Clauses []*MatchClause
}

type MatchClause struct { // implements Scope
	PosImpl
	Patterns []Pattern
	Guard    Expr // nil if there is none
	Block    *StmtBlock
}

// Pattern is a WildcardPattern, BindPattern, TypedPattern, ValuePattern,
// ListPattern or MapPattern.
type Pattern interface {
	AST

	// MatchesAll reports whether the pattern matches every value.
	MatchesAll() bool

	// FirstBinding returns the first BindPattern in the pattern, itself
	// included, or nil if it declares no variable.
	FirstBinding() *BindPattern

	// NumSlots returns how many hidden locals EmitMatch needs.
	NumSlots() int

	// EmitMatch emits the test of the value on top of the operand stack. The
	// code goes on with the next instruction when the value matches, and jumps
	// to fail when it does not. The value is popped in both cases. slots are
	// the hidden locals that the code can use, at least NumSlots of them.
	EmitMatch(ctx *Context, slots []int, fail *vm.Label)
}
```

`MatchClause` opens the scope of the variables. In `Check` its patterns run in
source order, and a `BindPattern` puts its symbol in the scope when it is
reached, which gives the left-to-right scoping of section 4.2. The guard and the
block follow. The checks of D10, of sections 4.4 to 4.6 and of the names of the
keys are in `Check` too.

`MatchStmt` emits code itself and is not rewritten into `if` statements: a
rewrite would have to name builtins such as `len` and `has`, which a program can
shadow.

`MatchStmt` is not a `BreakContinueEmitter`, so `exitToLoop` walks past it to the
loop, which is D11.

### 6.3 Code

The subject goes to a hidden local. So do the value of each part that is itself a
list or a map pattern, and the value of a map key; one local per level of nesting
is enough, because the parts of a level are matched one after another. A pattern
takes its value from the top of the stack and leaves nothing there, so every jump
to a failure label finds the same depth.

```
    <subject>; StoreLocal $m0
    // for each clause
    LoadLocal $m0; <pattern 1, or go to p2>
    Jump block                                // only if there are more patterns
p2: LoadLocal $m0; <pattern 2, or go to next>
block:
    <guard>; JumpIfFalse next                 // only if there is a guard
    <block>
    Jump end                                  // not in the last clause
next:
    ...
end:
```

A guard applies to all the patterns of the clause, so its label is `block`.

In the code of a pattern, the value is on top of the stack, `v` is the local of
its own level and `w` the one of the next level:

| Pattern | Code |
| --- | --- |
| `_` | none: whatever loads the value for a pattern leaves the load out |
| `var x` | the store of a new variable, as in `catchBlock` |
| `var x is T` | `StoreLocal v; LoadLocal v; <T>; EvalBinOp Is; JumpIfFalse fail; LoadLocal v; <var x>`; for `var _ is T` only `<T>; EvalBinOp Is; JumpIfFalse fail` |
| value | `<expr>; EvalBinOp Match; JumpIfFalse fail` |
| list | `StoreLocal v; LoadLocal v; MatchList n, open; JumpIfFalse fail`, then for each element `LoadLocal v; <index>; LoadIndex; <pattern>` |
| map | `StoreLocal v; LoadLocal v; MatchMap n, open; JumpIfFalse fail`, then for each key `LoadLocal v; <key>; MatchKey; StoreLocal w; JumpIfFalse fail; LoadLocal w; <pattern>` |

- A literal that is not a regex emits `EvalBinOp Eq` instead of `Match`. The two
  are equivalent for it, and the first is the cheaper one.
- A key whose pattern is `_` emits `Pop 1` in place of `StoreLocal w`, and
  nothing after its `JumpIfFalse`.
- The elements after a rest have negative indexes, which `LoadIndex` accepts.
  `OpNewInt` does not hold a negative number, so these are literals.
- `var rest...` is emitted as the literal `[v[i:-j]...]` would be, with `i`
  elements before it and `j` after (no upper bound when `j` is 0). The spread is
  there for the copy: a slice of a list shares its storage, so an append to it
  can overwrite elements of the original.

The new operations of the VM:

| | Operands | Effect |
| --- | --- | --- |
| `OpMatchList` | `op1` = n, `op2` = open (0 or 1) | Pops a value, pushes whether it is a `*List` with exactly n elements, or at least n if open |
| `OpMatchMap` | the same | The same for a `*Map` and its number of keys |
| `OpMatchKey` | | Pops a `*Map` and a key; pushes a `Bool`, whether the key is there, and on top of it the value, or nil |
| `OpMatch` (an `Op` of `OpEvalBinOp`) | | Section 4.3: `==`, a type on the right that the left is of, or a regex on the right that matches a string on the left |

`OpMatchKey` pushes two values because a missing key and a key with nil have to
be told apart, which an optional `OpLoadIndex` cannot do. The value is on top so
that the code can take it off, into a local or with an `OpPop`, before
`JumpIfFalse fail` reads the `Bool`.

The new opcodes go right before `OpBreak`, so that no other opcode's number
changes but that of `OpBreak`, which must be last. Each needs its rule in
`computeMaxStack` and its entry in `opInfos`, and `OpMatch` a name in
`binOpNames`.

Matching is linear in the number of clauses. There is no jump table: programs
have few clauses, and one could be added later without changing the meaning.

### 6.4 Debugger

- The `match` line and the first line of each clause are statement starts
  (`MarkStmt`), as the conditions of an `else if` chain are. A step goes from
  clause to clause until one matches, and a breakpoint on a clause stops each
  time that the clause is tried. A clause `_` has no code of its own: its first
  stop is the first statement of its block.
- The variables of a clause are declared with `declareLocal`, so they show in the
  guard and the block. The hidden locals have names with `$`, which
  `declareLocal` leaves out.
- `match` joins `keywords` in `internal/debugger/values_names.go`: the evaluate
  name of the key `match` becomes `parent["match"]`.
- A `match` cannot be evaluated in the debugger, like any other statement.

`MATCH` also joins `parser.ClassOf`, from which the debugger and the
documentation viewer take their highlighting.

## 7. Programs written before

`match` can no longer be the name of a variable, a function or a parameter, nor
follow a dot:

| Before | After |
| --- | --- |
| `str.match(s, re)` | `str.match_first(s, re)` |
| `filepath.match(pattern, path)` | `filepath.matches(pattern, path)` |
| `m.match` | `m["match"]` |
| `{match: 1}` | unchanged |

`match_first` pairs with `str.match_all`, which keeps its name, and says which
match it gives. `matches` reads as the question that it answers, since it
returns a `Bool`.

There are no aliases, because the parser rejects the old names: every old call
fails to compile, with `unexpected MATCH` at the word. None changes its meaning
silently.

## 8. Tests

`tests/match_test.go`, with a case for each rule of sections 4 and 5. The ones
that are easy to forget:

- Every kind of pattern against a value of every type, `nil` included: no fault
  (D8).
- `1` against `1.0`; a list in a variable by identity; a regex literal and a
  regex in a variable, against a string, a number and the regex itself.
- A key that is missing and one whose value is nil, against `nil`, `_` and
  `var x`.
- A rest first, in the middle and last, that takes no element; appending to the
  collected list leaves the subject as it was.
- `[var x, x]`; a name that shadows an outer one; closures that capture a
  variable of a clause in a loop.
- A subject with a side effect runs once. Expressions of patterns and guards
  run only when they are reached.
- A guard that is false on a clause with several patterns.
- `break` and `continue` from a clause, also with a `try` between the loop and
  the `match`; `yield` in a clause; a `match` in the guard's lambda.
- Each compile error, with its position.
- `match` as a map key, and a subject that is a list or a map literal.

`make test` runs them again with the assertions of the stack depth
(`bag3ldebug`). A `match` is added to the programs of `tests/testdata/disasm`,
to the statements that `tests/eval_compile_test.go` rejects, and to the
transcripts of `tests/debugger` (stepping through clauses, variables in a
guard).

## 9. Work items

In order; each leaves the tests passing. `specs/match_plan.md` divides them into
tasks. All of them are done.

1. **Renames.** `str.match` and `path/filepath.match` in the specs, the Go code,
   the tests, `docs/types/Regex.md` and the `@see` lines of
   `lib/global/global.stubgen`.
2. **VM.** The three opcodes and `OpMatch`, with the disassembler, the stack
   effects and `specs/vm.md` ("Instruction format").
3. **Parser and compiler.** Sections 6.1 to 6.3, and `tests/match_test.go`.
4. **Tools.** Section 6.4 and the highlighting.
5. **User documentation.** A topic `docs/topics/match.md` with the patterns, which
   claims the keyword; in
   `docs/topics/overview.md` a paragraph under "Control flow", the row of the
   syntax summary, and two rows under "Differences from other
   languages": `break` in a `match` leaves the loop, and a bare name in a
   pattern is compared, not bound.

## 10. Differences from GDScript

| GDScript | Bag3l | Why |
| --- | --- | --- |
| `1` does not match `1.0` | it does | D5: `==` decides |
| `..` opens a pattern, at the end only | `...`, at any place | `...` is the spread of Bag3l, and `[..., var last]` is useful |
| no way to collect the rest | `var rest...` in a list | the same syntax as in a literal |
| `{"name"}` tests that a key exists | `{name: _}` | `{name}` looks as if it declared `name` |
| `{"name": var name}` | also `{var name}` | records are the common case |
| | a regex matches strings | D6: a scripting language is mostly about text |

## 11. Left out

Each of these can be added later without changing what is specified here.

- **`match` as an expression**, as in Rust. Blocks have no value in Bag3l, so it
  would need a second form of clause (`p -> expr`). `return` in a clause covers
  most uses.
- **The groups of a regex.** A clause that needs them calls `str.match_first`
  in its block. A pattern after the regex for the list that `match_first` gives,
  as in `` r`^(\w+)=(.*)$` [_, var k, var v] ``, would fit.
- **Alternatives inside a pattern**, as in `["ls" or "list", var dir]`.
- **A name for a value that is also matched further**, as `@` gives in Rust.
- **The rest of a map**, `{var name, var others...}`.
- **Ranges.** Bag3l has no syntax for them.
- **A warning or a fault when nothing matches.** A clause `_ { throw ... }`
  says it.
