# Tasks: the `match` statement

The design is `specs/match.md`; "design 4.3" below is its section 4.3. Its
section 2 lists the decisions that are settled: do not reopen them.

This plan is for a `go-tech-lead` agent, which gives each task to a
`go-dev-junior`.

## 1. State

Done, on the branch `match`: the design, and the renames of its section 7
(`str.match_first`, `path/filepath.matches`).

The approach of T1 to T3 has run in a throwaway prototype, which is not in the
repository. It showed that:

- the grammar of design 3 generates without conflicts, with the action methods
  that T3 lists;
- the code of design 6.3 gives the results of the table in T4, with the stack
  assertions of `-tags bag3ldebug` on;
- the errors have the texts and positions that T2 to T4 quote;
- a debugger steps from clause to clause as design 6.4 says;
- the existing tests that a new opcode, a new operator or the reserved word
  break are the ones that T1 and T2 name. All the packages were run, without the
  tag `bag3ldebug`.

So a result that differs from this plan is more likely a mistake in the code than
in the design. Look there first.

## 2. How to run this

Three waves, with a review after the second:

| Wave | Tasks | Starts when |
| --- | --- | --- |
| 1 | T1, T2, in parallel | now |
| 2 | T3 | T1 and T2 are merged |
| review | see below | T3 is merged |
| 3 | T4, T5, T6, in parallel | the review is settled |

- **Before starting**, this file and the changes to `specs/match.md` must be
  committed: the working tree has to be clean.
- **Files.** The tasks of a wave share no file, with one exception: T4 may fix
  bugs in the files of T3 (see T4).

  | Task | Files |
  | --- | --- |
  | T1 | `internal/vm/*`, `tests/disasm_test.go`, `specs/vm.md` |
  | T2 | `internal/parser/*`, `internal/debugger/values_names.go`, `internal/debugger/variables_test.go`, `lib/str/str.stubgen`, new `tests/match_test.go` |
  | T3 | `internal/parser/*`, `internal/ast/*`, `tests/disasm_test.go`, `tests/testdata/*`, `tests/match_test.go` |
  | T4 | `tests/match_test.go` |
  | T5 | `tests/position_table_test.go`, `tests/function_debug_info_test.go`, `tests/debugger_break_test.go`, `tests/eval_compile_test.go`, new `tests/debugger/testdata/match/` |
  | T6 | `docs/topics/*`, `specs/match.md` |

- **Review after T3.** T3 is what the rest builds on. Have a fresh agent review
  `internal/ast/match_stmt.go` and `internal/ast/pattern.go` against design 4,
  5 and 6.2 to 6.3 before wave 3, looking at: the depth of the operand stack at
  every jump to a failure label; the scope and the order of the names in a
  pattern; which slots a nested pattern can overwrite.
- **Tests.** A junior runs the packages that its task names, with and without
  `-tags bag3ldebug`. After each merge the tech lead runs all of them, as `make
  test` does: `go test ./...` and `go test -tags bag3ldebug ./...`. The two are
  independent and can run at the same time, when no junior is running. Every
  merge leaves both green.
- Test output is noisy by design: judge a run by its `FAIL` and `ok` lines, not
  by the errors that it prints.
- Commits use the `git-commit` skill. Nothing is pushed.

Rules for every junior (put them in each prompt):

- Invoke the `go-language` skill first. Two of its rules matter here: never `if
  x := f(); cond {`, and a lowercase method or field is used only by its own
  type, so what one type calls on another is capitalized.
- Follow the "Comments" rules of the repository: complete sentences that say
  why, no enumeration of steps, no mention of this plan or of task numbers in
  code that stays.
- `parser.gen.go`, `lexer.gen.go` and `base.gen.go` come from running `lox .`
  inside `internal/parser`. The tool is installed, and reproduces the committed
  files exactly when the grammar does not change. Never edit them.
- Stop and report instead of improvising when a text or a result that this plan
  gives cannot be had.

## 3. Tasks

### Wave 1

- [x] **T1 VM: the operations that patterns need.** Design 6.3, "The new
  operations of the VM".

  - `internal/vm/instr.go`: `OpMatchList`, `OpMatchMap` and `OpMatchKey`, in this
    order, right after `OpBeginTryOf` and before `OpBreak`, which stays last.
    Give them a doc comment, as `OpBeginTryOf` has.
  - `internal/vm/vm.go`: the operator `OpMatch`, the last of the enum `Op`, after
    `OpNE`; and the three opcodes in the interpreter loop, after `OpEvalBinOp`:
    - `OpMatchList`: replaces the top of the stack with a `Bool`, whether it is
      a `*List` with exactly `op1` elements, or at least `op1` if `op2` is not 0.
      Any other value, nil included, gives false and never an error.
    - `OpMatchMap`: the same for a `*Map` and `Len()`.
    - `OpMatchKey`: the key is on top and the `*Map` below it. Replaces the map
      with a `Bool`, whether the map has the key, and the key with the value,
      which is nil when there is none (`(*Map).Get`). The stack does not change
      its height. The compiler emits it only after an `OpMatchMap` that gave
      true, so the type assertion to `*Map` needs no check.

    The first two share a helper for the comparison of the length.
  - `internal/vm/value.go`: `EvalOp` evaluates `OpMatch`. The left operand is the
    value and the right one the pattern. When the pattern is a `*Regex` and the
    value a `String`, the result is `MatchString` as a `Bool`. In every other
    case it is the result of `EvalOp(OpEq, value, pattern)`. Decide this before
    anything else in `EvalOp`, so that no `Operable` ever sees `OpMatch`.
  - `internal/vm/stack_depth.go`: the three opcodes go in the first case of the
    switch, that of the instructions that do not change the depth.
  - `internal/vm/disasm.go`: the entries `MatchList`, `MatchMap` (a new shape,
    `shapeMatch`, whose operands print as `2`, or `2, open` when `op2` is not 0)
    and `MatchKey` (`shapeNone`) in `opInfos`; `Match` in `binOpNames`.
  - `specs/vm.md`, "Instruction format": a row for each opcode after
    `OpBeginTryOf`, and `OpMatch` in the paragraph about the `Op` of an
    `OpEvalBinOp`, with what it does.

  Existing tests that change:

  - `internal/vm/disasm_test.go`, `TestDisassembleRules`: the case `ins(vm.OpEvalBinOp,
    12, 0)`, an operator that does not exist, is now `OpMatch`. Use
    `uint32(vm.OpMatch)+1` in its place, with the operand text that goes with
    it, and add the case of `OpMatch` (`"Match"`).
  - `tests/disasm_test.go`, `TestDisassembleGoldenCoversTheInstructionSet`: the
    loop over the operators ends at `vm.OpMatch` instead of `vm.OpNE`. Nothing
    emits the new operations yet, so add the three opcodes to `notEmittedOpCodes`
    and `OpMatch` to `notEmittedOperators`, with the reason "the compiler does not
    have the match statement yet". T3 takes them out.

  New tests:

  - In `TestDisassembleRules`: `MatchList` and `MatchMap`, closed and open, and
    `MatchKey`.
  - A table test of `vm.EvalOp(vm.OpMatch, value, pattern)` in
    `internal/vm/match_test.go`, for these pairs of value and pattern:

    | Value | Pattern | Result |
    | --- | --- | --- |
    | `1` | `1.0` | true |
    | `1` | `"1"` | false |
    | nil | nil | true |
    | nil | `1` | false |
    | `1` | nil | false |
    | `"v12"` | the regex `^v\d+$` | true |
    | `"x v12"` | the regex `^v\d+$` | false |
    | `"x v12"` | the regex `v\d+` | true |
    | `12` | the regex `\d+` | false |
    | nil | a regex | false |
    | a regex | the same regex | true |
    | a regex | another one, of the same text | false |
    | a list | the same list | true |
    | a list | another list with equal elements | false |
    | a list | `1` | false |

  The three opcodes run for the first time in T3: do not build a harness to
  run bytecode by hand.

  Test: `go test ./internal/vm ./tests`.

- [x] **T2 Reserve the word `match`.** Design 7 and 6.4 (the last two items).

  - `internal/parser/lexer.lox`: `MATCH = 'match'`, in the alphabetical list of
    keywords. `internal/parser/parser.lox`: `MATCH` in `id_or_keyword`, and
    nothing else. Run `lox .`.
  - `internal/parser/class.go`: `MATCH` in the case of `ClassKeyword`.
  - `internal/debugger/values_names.go`: `"match"` in `keywords`.
  - `lib/str/str.stubgen`: an example of `str.replace` has a function `func
    double(match)`, which uses `match` in its body. Call the parameter `text`.
    Run `go generate ./lib/str/`; the generated file should not change.
  - Look for other programs that use the word as a name, in the documentation,
    the tests and `bench`: `go test ./...` finds those that are compiled.

  Do not touch the lexer wrapper (`lexer.go`): `match` is not a token that takes
  an automatic semicolon.

  Tests:

  - `internal/parser/class_test.go`: `MATCH` is a keyword.
  - New `tests/match_test.go`, `TestMatchIsReserved`:
    - `print({match: 1}["match"])` prints `1`.
    - These do not compile, with an error that has the text given. `compile` of
      `tests/util_test.go` returns it; use `require.ErrorContains`.

      | Program | Error |
      | --- | --- |
      | `var match = 1` | `main.b3:1:5: unexpected MATCH` |
      | `var m = {}; print(m.match)` | `main.b3:1:21: unexpected MATCH` |
      | `func f(match) { }` | `main.b3:1:8: unexpected MATCH` |

    - `when` is not reserved: `var when = 2; print(when)` prints `2`.
  - `internal/debugger/variables_test.go`: next to the assertion for
    `cfg["a b"]`, the evaluate name of an entry with the key `match` is
    `cfg["match"]`.

  Test: `go test ./internal/parser ./internal/debugger ./internal/doc ./lib/str
  ./tests`.

### Wave 2

- [x] **T3 The statement: parser, AST and code.** Design 3, 4, 5 and 6.1 to 6.3:
  give the junior these sections whole.

  **Parser.** Add `match_stmt` to `stmt`, after `if_stmt`, and the rules of design
  3 as they are written there. The actions go in `internal/parser/parser.go`,
  after those of `if_stmt`:

  | Method | Terms | Result |
  | --- | --- | --- |
  | `on_match_stmt` | `Token, ast.Expr, Token, []*ast.MatchClause, Token` | `ast.AST` |
  | `on_match_clauses` | `[]*ast.MatchClause, Token` | `[]*ast.MatchClause` |
  | `on_match_clause` | `[]ast.Pattern, ast.Expr, Token, *ast.StmtBlock, Token` | `*ast.MatchClause` |
  | `on_match_guard` | `Token, ast.Expr` | `ast.Expr` |
  | `on_pattern__var` | `Token, Token` | `ast.Pattern` |
  | `on_pattern` | `ast.Pattern` | `ast.Pattern` |
  | `on_value_pattern__expr` | `ast.Expr` (a name, a string or a regex) | `ast.Pattern` |
  | `on_value_pattern__number` | `Token` (the minus), `Token` | `ast.Pattern` |
  | `on_value_pattern__literal` | `Token` (a character, `true`, `false`, `nil`) | `ast.Pattern` |
  | `on_value_pattern__parenthesis` | `Token, ast.Expr, Token` | `ast.Pattern` |
  | `on_pattern_name__id` | `Token` | `ast.Expr`, a `*SimpleRef` |
  | `on_pattern_name__member` | `ast.Expr, Token, Token` | `ast.Expr`, a `*MemberAccess` |
  | `on_list_pattern` | `Token, []*ast.ListPatternElem, Token` | `ast.Pattern` |
  | `on_list_pattern_elems` | `[]*ast.ListPatternElem, Token` | `[]*ast.ListPatternElem` |
  | `on_list_pattern_elem__pattern` | `ast.Pattern` | `*ast.ListPatternElem` |
  | `on_list_pattern_elem__var_rest` | `Token, Token, Token` | `*ast.ListPatternElem` |
  | `on_list_pattern_elem__rest` | `Token` | `*ast.ListPatternElem` |
  | `on_map_pattern` | `Token, []*ast.MapPatternElem, Token` | `ast.Pattern` |
  | `on_map_pattern_elems` | `[]*ast.MapPatternElem, Token` | `[]*ast.MapPatternElem` |
  | `on_map_pattern_elem__name` | `string, Token, ast.Pattern` | `*ast.MapPatternElem` |
  | `on_map_pattern_elem__expr` | `Token, ast.Expr, Token, Token, ast.Pattern` | `*ast.MapPatternElem` |
  | `on_map_pattern_elem__var` | `Token, Token` | `*ast.MapPatternElem` |
  | `on_map_pattern_elem__rest` | `Token` | `*ast.MapPatternElem` |

  - `on_match_guard` reports an identifier other than `when` at its position:
    `expected "when" or "{" after the pattern, found "where"`. Model:
    `on_catch_clause__typed`.
  - `on_value_pattern__expr` gives a `WildcardPattern` for a `*SimpleRef` named
    `_`. So `_` is the wildcard, while `(_)` and `_.x` fail as `_` does in any
    expression.
  - `var _` and `var _...` give a `WildcardPattern` too. One helper makes the
    pattern of a name for the three productions with `var`.
  - `var name` in a map is the element with the key `name` and the binding `name`.
  - `_onBounds` sets the position of a node that an action returns. A node that is
    made inside another one, such as the `LiteralExpr` and the `UnaryExpr` of `-1`,
    or the `BindPattern` of `var rest...`, needs its own `SetPos`. The position of a
    `BindPattern` is that of the name when a helper makes it inside an element,
    and that of the `var` when the action returns it.
  - An optional token that is absent has the type `EOF`.

  **AST.** `internal/ast/match_stmt.go` has `MatchStmt` and `MatchClause`, and
  `internal/ast/pattern.go` the interface `Pattern` of design 6.2 and:

  ```go
  type WildcardPattern struct{ PosImpl }

  type BindPattern struct {
  	PosImpl
  	Var Ident // never `_`: that is a WildcardPattern

  	sym symbol.Symbol
  }

  type ValuePattern struct {
  	PosImpl
  	Expr Expr
  }

  type ListPattern struct {
  	PosImpl
  	Elems []*ListPatternElem
  }

  // ListPatternElem is one element of a list pattern. A rest has the pattern for
  // the list of the elements that it stands for: a BindPattern, or a
  // WildcardPattern when they are ignored.
  type ListPatternElem struct {
  	PosImpl
  	Pattern Pattern
  	Rest    bool
  }

  type MapPattern struct {
  	PosImpl
  	Elems []*MapPatternElem
  }

  // MapPatternElem is one element of a map pattern: a key, which is Name if Key is
  // nil, and the pattern of its value; or, if Rest is true, a `...`, which has
  // neither.
  type MapPatternElem struct {
  	PosImpl
  	Name  string
  	Key   Expr
  	Value Pattern
  	Rest  bool
  }
  ```

  The elements have a `RunPass`, so they are AST nodes and get a position.

  **Passes other than `Emit`.** They run over the subject, then over each clause:
  its patterns, its guard and its block, in this order.

  - `MatchClause` implements `Scope`. It makes a `scope.Block` scope at the start
    of `Check`, as `catchBlock` does. The block is a `StmtBlock` with a scope of
    its own inside it.
  - `BindPattern`, in `Check`, makes a local (`ctx.CurrentFunc().NewLocal()`, with
    the name and the position of `Var`) and puts it in
    `ctx.GetScope(scope.Block)`, which is the scope of the clause: no pattern has
    one. An expression to its left has been checked by then and does not see
    the variable, and one to its right does.
  - `MatchStmt`, in `Check`, allocates its hidden locals: one for the subject and
    as many more as the largest `NumSlots()` of its patterns. They are named
    `$match` and are in no scope. Add the name to the list in the comment of
    `declareLocal` (`internal/ast/var_base.go`).

  Errors, all in `Check`:

  | Error | Position |
  | --- | --- |
  | `a clause that matches everything must be the last clause of its match` | the clause |
  | `a clause with several patterns cannot declare variables` | the first binding; once for the clause |
  | ``a list pattern can have only one `...` `` | the second one |
  | ``a map pattern can have only one `...` `` | the second one |
  | `duplicate key "a" in a map pattern` | the second element |

  A clause matches everything when it has no guard and `MatchesAll()` is true for
  one of its patterns. `MatchesAll` is true for `WildcardPattern` and
  `BindPattern` only.

  **Emit.** `MatchStmt.RunPass` emits the statement, and calls `EmitMatch` for the
  patterns: neither a pattern nor a clause has its `RunPass` called with `Emit`.
  Expressions and blocks do. Keep the stack of the context right, with
  `ctx.Push` and `ctx.Pop` or `ctx.RunPassChild`: the code of an expression looks up
  its ancestors in it.

  The code is that of design 6.3. In addition:

  - The statement marks its position (`MarkStmt`) before the subject, and each
    clause marks its own before its patterns.
  - A clause is a block of the debug tables: `BeginBlock` before its mark, and
    `EndBlock` after its body and before the jump to the end.
  - Whatever loads a value for a pattern skips a `WildcardPattern`: the clause, the
    list and the map. Its `EmitMatch` pops the value, and is there to complete the
    interface.
  - `BindPattern`: `emitVariableInit`, `emitSymbolStore`, `declareLocal`, in this
    order, as in `catchBlock`.
  - `ValuePattern`: the operator is `OpEq` when `literalOf(p.Expr)` is not nil, and
    `OpMatch` otherwise.
  - An integer is emitted by running a `LiteralExpr` with a `*big.Int`, which deals
    with negative numbers.
  - A list pattern uses `slots[0]` and gives `slots[1:]` to its elements. The
    element at `i`, after a rest, has the index `i - len(Elems)`. `NumSlots` is 1
    plus the largest of its elements.
  - `var rest...`, with `i` elements before it and `j` after it: `NewArray;
    LoadLocal v; <i>; <-j>; Slice; ArrayExpandElemNoPop`, then the binding. For `j`
    = 0 the upper bound is `OpNewInt` with `0xFFFFFFFF`, as in `SliceExpr`.
  - A map pattern uses `slots[0]` for the map and `slots[1]` for the value of a key,
    and gives `slots[1:]` to the pattern of that value. This is safe because the
    value is loaded on the stack before the pattern can use the slot.
    `NumSlots` is 1 plus the largest of its elements, where an element that is not
    a rest nor has a wildcard counts for at least 1.

  **Tests.** T4 has the rules in detail. Here:

  - `tests/match_test.go`: the first two programs of design 1, made complete, with
    each clause reached; the third one with a list of lines in place of `f`; and
    each error of the table above, with its position.
  - `tests/testdata/disasm/main.b3`: a function `matches(v)` at the end, after
    `typed_tries`, that nothing calls, with a closed and an open list pattern, a
    collected rest, a map pattern, a regex, a name, and a guard. Take the new
    operations out of `notEmittedOpCodes` and `notEmittedOperators` in
    `tests/disasm_test.go`. Rewrite the golden (`go test ./tests -run
    TestDisassembleGolden -update`): its diff only adds the new function.

  Test: `go test ./internal/... ./tests/...`, and `./tests/...` with `-tags
  bag3ldebug`, which checks the depth of the stack at each instruction.

### Wave 3

- [x] **T4 Tests of the rules of the language.** Design 4, 5 and 8.

  In `tests/match_test.go`, written with the helpers of `tests/util_test.go`. If a
  result is wrong, fix the code of T3 if the fix is small, and say so in the
  report; otherwise stop and report.

  One table test of single patterns, each run as `match VALUE { PATTERN { print("yes")
  }; _ { print("no") } }`:

  | Value | Yes | No |
  | --- | --- | --- |
  | `nil` | `nil` | `false`, `0`, `""`, `[]`, `{}`, `[...]`, `{...}`, `` r`a` `` |
  | `false` | `false` | `nil`, `true`, `0` |
  | `1` | `1`, `1.0`, `(2 - 1)` | `-1`, `"1"`, `true`, `[1]`, `` r`1` `` |
  | `-1.5` | `-1.5` | `1.5` |
  | `97` | `'a'` | `"a"` |
  | `"v12"` | `"v12"`, `` r`^v\d+$` ``, `` r`1` ``, `f"v{12}"` | `` r`^\d` ``, `["v12"]` |
  | `[]` | `[]`, `[...]` | `{}`, `[_]`, `[_, ...]`, `nil` |
  | `[1, 2]` | `[1, 2]`, `[_, 2]`, `[1, ...]`, `[..., 2]`, `[1, ..., 2]`, `[1, 2, ...]` | `[1]`, `[2, 1]`, `[1, 2, _]`, `[1, ..., _, 2]` |
  | `{}` | `{}`, `{...}` | `[]`, `{a: _}`, `{a: _, ...}` |
  | `{a: nil}` | `{a: nil}`, `{a: _}`, `{["a"]: nil}` | `{}`, `{a: 1}`, `{b: nil}`, `{a: _, b: _}` |
  | `{a: 1, b: 2}` | `{b: 2, a: 1}`, `{a: 1, ...}`, `{..., b: _}` | `{a: 1}`, `{a: 2, ...}`, `{c: _, ...}` |
  | `{[1]: 2}` | `{[1]: 2}`, `{[1]: 2.0}` | `{[1.0]: 2}` |
  | `[{a: [1, 2]}, 3]` | `[{a: [_, 2]}, 3]`, `[{a: [1, ...], ...}, _]` | `[{a: [2, _]}, 3]` |
  | `print` | `print`, `_` | `nil`, `1`, `[...]`, `{...}` |

  And a subtest for each of these:

  - **Names.** `var p = [1, 2]`: the pattern `p` matches `p`, and not `[1, 2]`. A
    regex in a variable matches a string and itself. A dotted name
    (`c.mode`) matches, and is a fault if `c` has no `mode`.
  - **Bindings.** `[var x, x]` matches `[4, 4]` and not `[4, 5]`; with an outer `var x
    = 1`, `[x, var x]` matches `[1, 2]` and binds 2. `{var name, match: var m}` binds
    both. The block can declare the name again. `var _` in two places is no error.
    `[var x, var x]` is the error `there is already something named "x" in the
    current scope`.
  - **Rest.** `[1, var mid..., 9]` on `[1, 9]` and on `[1, 2, 3, 9]`: `[]` and `[2 3]`;
    `[var all...]`, `[var init..., var last]`. The list is a copy: after
    `list.append(rest, 99)` and `rest[0] = 50` the subject is as it was.
  - **Closures.** In `for i in range(4) { match i { 1 { continue }; 3 { break }; var k
    { list.append(fs, &-> k) } } }` the functions of `fs` give 0 and 2.
  - **Evaluation.** The subject runs once, also with several clauses. An
    expression in a pattern, and a guard, run only when they are reached (make
    them print).
  - **Guards.** False goes on to the next clause; true in the sense of `if` (`0` is
    true, `nil` is not); with several patterns it runs once, and when it is false
    the other patterns are not tried.
  - **No clause matches**, and `match f() { }`, which calls `f`.
  - **Control flow.** `break` and `continue` from a clause in a `while` and in a
    `for`, also with a `try` between the loop and the `match`, and with the
    `match` around the `try`; an error raised afterwards must not reach that
    `try` (model: `TestBreakContinueLeaveTheTry`). `return`, `throw`, `defer`, and
    `yield` of a variable of a pattern, in a generator.
  - **Nesting.** A `match` in the block of another; one in a lambda in a guard; and
    patterns of three levels whose siblings also have nested patterns, such as
    `[[1, [var a]], [2, [var b]], {k: [var c]}]`.
  - **Syntax.** A subject that is a list or a map literal; patterns over several
    lines, with and without commas at the ends of the lines; a pattern list that
    breaks after a comma; clauses on one line separated by `;`.
  - **Compile errors** that T3 does not have:

    | Program | Error |
    | --- | --- |
    | `match 1 { x { } }` | `main.b3:1:11: Symbol "x" not found.` |
    | `match 1 { (_) { } }` | `main.b3:1:12: _ cannot be used as a value` |
    | `match 1 { _.x { } }` | `main.b3:1:11: _ cannot be used as a value` |
    | `match 1 { 1 { break } }` | `main.b3:1:15: 'break' can only be used from inside a 'while' or 'for' loop` |
    | `` match 1 { r`(` { } } `` | `main.b3:1:11: Invalid regular expression` |
    | `match 1 { 1 if true { } }` | `main.b3:1:13: unexpected IF` |
    | `match 1 { a + 1 { } }` | `main.b3:1:13: unexpected ADD` |
    | `match 1 { {name} { } }` | `main.b3:1:16: unexpected CCURLY` |
    | `func main() { }`, then `match 1 { }` on the next line | `main.b3:2:1: Statement outside of a function is not allowed` |

    `match 1 { -9223372036854775808 { }; _ { print("ok") } }` compiles, and prints
    `ok`.

  Test: `go test ./tests`, with and without `-tags bag3ldebug`.

- [x] **T5 Tests of the tools.** Design 6.4.

  - `tests/position_table_test.go`, `TestStmtStartsByKind`: a `match` whose clauses
    are on lines of their own. The statement starts are the `match`, the first
    pattern of each clause, and the statements of the blocks. A clause `_` with no
    guard has none of its own.
  - `tests/function_debug_info_test.go`:
    - a program with nested patterns, a guard, bindings that a closure captures and
      a `match` in a loop, added to those of
      `TestFnDebugInfoInvariantsOnReferencePrograms`;
    - the hidden locals have no name, as in `TestFnDebugInfoTemporariesHaveNoName`;
    - a variable of a clause is in scope in its guard and its block, and not in the
      next clause.
  - `tests/debugger_break_test.go`: a program with a `match` in
    `breakEveryInstructionPrograms`. It has a pattern of each kind, one clause that
    fails in the middle of a nested pattern, and a guard that is false. The
    disassembler's tests take it from there as well.
  - `tests/eval_compile_test.go`: `match 1 { }` is rejected like the `while` and `if`
    cases next to it.
  - A transcript, `tests/debugger/testdata/match/` (`tests/debugger/README.md` says
    how): a function with a clause that has a guard, one with several patterns, one
    with a map pattern and a `_`, called with a value for each. The script steps
    from clause to clause (`nexts`), shows the locals in a block, and breaks on the
    line of a clause and in a guard. Read the golden: the steps have to be those
    of design 6.4.

  A wrong result is a bug of T3: report it with the smallest program that shows it,
  and do not change `internal/`.

  Test: `go test ./tests/...`, with and without `-tags bag3ldebug`.

- [x] **T6 User documentation.** Design 1 to 5, 7 and 10. Read
  `docs/topics/errors.md` first, for the form and the tone, and `specs/docs.md`
  sections 4 and 5 for the rules.

  - New `docs/topics/match.md`: `id: match`, `title: The match statement`,
    `section: language`, `order: 20`, `keywords: [match, when, switch, case, pattern,
    pattern matching, destructuring]`, and related pages. It is for a user: no
    decisions, no implementation. It covers a first example; values, with `==`,
    names, parentheses and regexes; `_` and `var`; lists; maps, with the need for
    `...` to allow other keys said early and with an example of a pattern that does
    not match without it; several patterns; guards, with `type`; `break` and
    `continue`; and what happens when nothing matches. Each part has an example
    with its output.
  - `docs/topics/overview.md`: under "Control flow", a short example and a link to
    the topic; a row for `match` in the syntax summary; two rows in "Differences from
    other languages" (`break` in a `match` leaves the loop around it; a bare name in
    a pattern is compared, and `var` binds); `match` in `related`. Its `keywords` do
    not change: a keyword belongs to one topic.
  - The names that `type` gives are not regular: `"Int"`, `"float"`, `"str"`,
    `"list"`, `"map"`, `"Bool"`. Run every example.
  - `specs/match.md`: the status becomes "implemented", and section 9 says that its
    items are done.

  Test: `go test ./internal/doc/... ./cmd/bag3l`, and `go run ./internal/doc/docgen
  -lint -o FILE`, with a file outside the repository: no new warning (there is one
  today, in `lib/encoding/json/json.stubgen`).

## 4. When to stop

Besides the general rules of the tech lead, stop and ask the user when:

- `lox .` reports a conflict for the grammar of design 3;
- a rule of design 4 or 5 cannot be had with the code of design 6.3;
- a program that compiled before, and does not use the word `match`, no longer
  does.

## 5. At the end

- Both passes of the tests are green, and `git grep -nE 'str\.match\b|filepath\.match\b'
  -- docs lib` finds nothing.
- Run the three programs of design 1 with `go run ./cmd/bag3l`.
- `make bench` on the branch and on `origin/main`. The interpreter's switch grew,
  and nothing else changed for programs without a `match`: report a slowdown above
  the 3% that code layout alone gives (see "Tests" in `CLAUDE.md`), and do not try
  to fix it.
- Do not push, and do not open a pull request: the user does it.

## 6. Notes from the tasks

The tech lead writes here what a later task has to know.

- **T1, T2** are merged. `tests/match_test.go` exists, with
  `TestMatchIsReserved`.
- **T3, the golden.** Its diff cannot only add the new function: a function takes
  two literals (its name and itself) before any code is emitted. So the literal
  indexes from there on grow by 2, in the operands of `LoadLiteral` and in the
  headers of `$init` and `$main`. Nothing else may change.
- **T3, the guard.** `_onBounds` sets the position of any node that an action
  returns to its first token. If `on_match_guard` returned the condition itself,
  an error about it would be reported at the `when`. So it returns a small struct
  of the parser, which is not a node, that holds the condition.
- **T3** is merged, and its review is settled: it found no wrong code. After the
  error of design 4.6 the rest of the clause is not checked, so that a name in
  each of the patterns is reported once. `specs/vm.md` ("Position table" and
  "Function debug table") has the statement starts and the hidden locals.
- **T4, the table.** The pattern `_` cannot be in it: another clause follows it in
  the program of the table, which is an error (D10). Test it by itself. The other
  patterns of the table, and the compile errors, have been run and give what the
  plan says. `tests/match_test.go` has a table of errors, in
  `TestMatchCompileErrors`.
- **T5, the guard.** A guard is not a statement start, so a breakpoint cannot stop
  in one. It can stop in a function that the guard calls, and `up` then shows the
  variables of the clause. A breakpoint on the line of a `_ {` goes to the first
  statement of its block.
- **T4, T5, T6** are merged, and no result differed from the design.
- **Design 1, the first program.** Its parameter had no default. So with no
  arguments it was nil, which the pattern `[]` does not match, and the program
  printed nothing. The design and its test now have the default `[]`.
- **Open: design 5, "Changes during the match".** It says that an element that is
  no longer there is a fault. A key that an expression of the pattern deletes from
  the map does not match instead, which is what design 4.5 and 6.3 say, and a list
  cannot lose elements today. The sentence is as it was, for its author to correct
  or to decide otherwise. Nothing else depends on it.
