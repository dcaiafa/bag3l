# Plan: remove `token.Token`, fold unary operators on literals

This is both the design and the tasks file for a `go-tech-lead` agent. Read
sections 1 to 5 before starting any task.

It replaces PR #154 (branch `origin/fix/issue-92`), which fixed issue #92 with
a `negated` flag on `LiteralExpr`, a fold of the minus in the parser, and a
special case for meta literals. That PR is not merged and is not built on: only
its tests are reused (T4).

## 1. Goal and end state

Issue #92: the NUMBER case of `tokenToNitro` (`internal/parser/parser.go`)
ignores the errors of `strconv.ParseInt` and `strconv.ParseFloat`, so a literal
out of range is clamped silently. `print(9223372036854775808)` prints
`9223372036854775807`, and `-9223372036854775808` gives
`-9223372036854775807`.

When the plan is done:

- `token.Token`, `token.Type` (and its constants), `token.StringToken` and
  `token.BoolToken` are gone. `internal/token` holds only `token.Pos`, which
  stays where it is (the errlogger, the emitter, the symbols and the debug info
  use it).
- An identifier in the AST is an `ast.Ident` (D2).
- `ast.LiteralExpr.Val` is an `any` holding a Go value (D3).
- The stubgen language (`internal/stub`) has its own small token type instead of
  `token.Token` (D6).
- `ast.UnaryExpr` folds a `-` or a `+` applied to a literal during the Rewrite
  pass, replaces its term with the folded literal and sets its operator to the
  new `UnaryOpNop` (D4).
- An integer literal is a compile error when its value, after folding, is out
  of the range of an `Int` (D5). So `-9223372036854775808` is the minimum
  `Int`, as in Go, while `9223372036854775808` alone is an error. A float
  literal that overflows is a compile error.
- The debugger's expressions get the same rules: they go through the same
  parser and the same passes.

## 2. Decisions already made (do not reopen)

| # | Decision |
|---|----------|
| D1 | Two kinds of change, kept apart: T1 to T3 are a refactor with **no change of behavior** (every existing test and golden passes unchanged), T4 is the fix of #92. The one exception: from T3, an integer literal out of the range of an `Int` is no longer clamped, and its value is undefined until T4 rejects it (section 3.3). |
| D2 | `ast.Ident` is a plain value type, not a node: `type Ident struct { Name string; Pos token.Pos }` in a new file `internal/ast/ident.go`. It has no `RunPass`. Fields that were `token.Token` become `Ident`, `[]token.Token` becomes `[]Ident`, and `*token.Token` (the optional catch variable) becomes `*Ident`. The names the compiler synthesizes (`$iter`, `$ok`, `$concat`, `$close_iter`, `next`, `$`, ...) are `Ident{Name: "$iter"}`, with no position, as they have none today. |
| D3 | `LiteralExpr.Val` is `any`, and holds one of: `nil`, `bool`, `*big.Int` (`math/big`), `float64`, `string`. Every integer literal is a `*big.Int`, character literals and synthesized literals included (`Val: big.NewInt(1)`); **never** an `int` or an `int64`. It is a pointer because a `big.Int` must not be copied by value (a copy shares its storage). A `*big.Int` stored in a `Val` is never modified: a fold makes a new one. Emit panics on any other type. The doc comment of `Val` lists the set. `vm.Value` was considered and rejected: it cannot hold a value out of the range of an `Int`, which a literal may be until it is folded. |
| D4 | Folding happens in the **Rewrite** pass, after the children of the `UnaryExpr` have run it (`UnaryExpr.RunPass` already runs its child first for every pass). It does **not** happen in Check: Check runs the children first too, so `LiteralExpr`'s range check (D5) would reject `9223372036854775808` before the minus above it could fold it. Rewrite finishes on the whole tree before Check starts, so Check sees only folded literals. Both programs and debugger expressions run `[Rewrite, CreateGlobals, Check, Emit]` (`internal/compiler/package.go`, `internal/compiler/eval.go`). |
| D5 | The parser reads every integer literal with `(*big.Int).SetString(s, 10)` and never reports a range error. A fold negates with `new(big.Int).Neg(x)`, at any depth. The range is checked in one place, `LiteralExpr`'s Check: a `*big.Int` for which `IsInt64()` is false is an error. So `-9223372036854775808` is valid, and `9223372036854775808`, `+9223372036854775808`, `1 - 9223372036854775808`, `-(-9223372036854775808)`, `-9223372036854775809` and `99999999999999999999` are errors, with no special case for any of them. A meta attribute is never folded, so `on_meta_literal` checks `IsInt64()` itself. |
| D6 | The stubgen language keeps the shape it has: `internal/stub/ast` gets `type Token struct { Pos token.Pos; Str string }` (the only fields stubgen reads: it never sets a type other than `String`), and every `token.Token` in `internal/stub` becomes `ast.Token`. Field accesses (`.Str`, `.Pos`) do not change. |
| D7 | What folds: `-` on a `*big.Int` or a `float64` literal folds to its negation. `-` on a `string`, `bool` or `nil` literal is a compile error (it is a fault at run time today). `+` on any literal folds to its term unchanged: at run time `+x` does nothing for any value, so `+"a"` stays valid. `not` is never folded. |
| D8 | At run time, `-x` for an `x` that holds the minimum `Int` still wraps silently, while the fold of `-(-9223372036854775808)` is an error. Go does the same; it is out of scope. |

## 3. Design

### 3.1 `ast.Ident` (T1)

`internal/ast/ident.go`:

```go
// Ident is an identifier of the source, or a name that the compiler
// synthesizes. A synthesized name has no position.
type Ident struct {
	Name string
	Pos  token.Pos
}
```

The fields that change, all in `internal/ast`:

| File | Field or parameter |
|------|--------------------|
| `simple_ref.go` | `SimpleRef.ID` |
| `simple_ref_lvalue.go` | `SimpleRefLValue.ID` |
| `member_access.go` | `MemberAccess.Member` |
| `member_access_lvalue.go` | `MemberAccessLValue.Member` |
| `root_expr.go` | `RootExpr.Member` |
| `var_decl_stmt.go` | `VarDeclStmt.Vars` (`[]Ident`) |
| `for_stmt.go` | `ForVar.VarName`, and the local `forVars` |
| `try_catch_stmt.go` | `CatchClause.Var`, the `catchVar` parameter and field (`*Ident`) |
| `lvalue.go` | `$target`, `$index`, the `ref` closure, the `Vars` slices |

The synthesized `SimpleRef`s in `exec_expr.go`, `exec_home.go`,
`format_expr.go`, `formatted_string_literal.go`, `package.go`, `root_expr.go`
and `for_stmt.go` become `&SimpleRef{ID: Ident{Name: "..."}}`. Every
`.ID.Str`, `.Member.Str`, `v.Str` (a variable) becomes `.Name`.

In `internal/parser/parser.go`, a new helper replaces `tokenToNitro` for
identifiers:

```go
func (p *parser) ident(t Token) ast.Ident {
	return ast.Ident{Name: string(t.Str), Pos: p.tokenPos(t)}
}
```

and `tokens` becomes `idents(ts []Token) []ast.Ident`. The actions that build
identifiers: `on_lvalue__simple_ref`, `on_lvalue__member_access`,
`on_var_decl_stmt`, `on_for_stmt`, both `on_catch_clause__*`,
`on_primary_expr__simple_ref`, `on_primary_expr__member_access`, both
`on_root_expr__member_access_*`. No action changes its signature, so the
generated parser does not change and `lox .` is not needed (lox type-checks
the actions against the grammar; if it ever complains, regenerate in
`internal/parser`).

`internal/parser/eval_parse_test.go` reads `lvalue.ID.Str` and similar: update
to `.Name`.

### 3.2 Stubgen's token (T2)

Per D6. Files: `internal/stub/ast/*.go` (`unit.go`, `go_type.go`,
`func_decl.go`, `func_param.go`, `type_decl.go`, `type_ref.go`,
`const_decl.go`, a new `token.go` for the type),
`internal/stub/parser2/parser.go` (`tokenToNitro`, `on_string`, `on_package`,
`on_const_value`, `on_import_decl`, `on_simple_go_type__full`), and
`internal/stub/parser2/parser.gen.go`, which imports `internal/token` today
because `on_string` returns a `token.Token`: regenerate it with `lox .` inside
`internal/stub/parser2` (never edit it by hand). `internal/stub` keeps using
`token.Pos`.

Check: `go generate ./lib/...` produces no diff in any `*.stubgen.go`.

### 3.3 `LiteralExpr.Val any` and the end of `token.Token` (T3)

`internal/ast/literal_expr.go`: `Val any`, with the doc comment of D3. Emit
switches on the Go type (`nil`, `bool`, `*big.Int`, `float64`, `string`) and
panics on anything else. For a `*big.Int` it takes `v := x.Int64()` and emits
the same instructions as today (`OpNewInt` for `0 <= v <= math.MaxUint16`, the
literal table otherwise).

Until T4, a literal out of the range of an `Int` is no longer clamped: `Int64()`
of such a value is undefined. That is the only change of behavior in T1 to T3;
no test depends on it, and T4 makes it a compile error.

Other users of `Val`:

- `formatted_string_literal.go`: `isStringLiteral` checks `Val.(string)`, and
  the merge concatenates the two strings.
- `inc_dec_stmt.go`: `Val: big.NewInt(1)`.
- `format_expr.go`, `for_stmt.go`: the synthesized literals (`Val: nil`, a
  string).
- `internal/parser/eval_parse_test.go`: `lit.Val` is the string `"$ret"`.

In `internal/parser/parser.go`, `tokenToNitro` is replaced by
`literal(t Token) any`, which keeps the conversions it has today, case for
case: `NIL`, `STRING` / `EXEC_DQUOTE_LITERAL` / `EXEC_SQUOTE_LITERAL` (strip
the quotes, expand the escapes, same error message), `CHAR`
(`big.NewInt(int64(r))`), `NUMBER` (an integer with `SetString(s, 10)`, whose
failure is unreachable because the lexer gives only digits: panic; a float with
`strconv.ParseFloat`, still ignoring its error: that is T4), `TRUE`, `FALSE`, and
the raw text as a `string` for anything else (`EXEC_LITERAL`). Its callers:
`on_simple_literal`, `on_exec_expr_arg__token`, `on_meta_literal` (which turns
the Go value into a `vm.Value` with a type switch, a `*big.Int` with
`vm.NewInt(x.Int64())`), and `on_import_stmt` (the
package path, `literal(pkg).(string)`). `on_string_literal__token` and
`on_fstr_part__token` build `&ast.LiteralExpr{Val: v}` directly.

Then delete `token.Token`, `token.Type` and its constants, `StringToken` and
`BoolToken` from `internal/token/token.go`. `grep -rn 'token\.Token\b' --include='*.go' .`
finds nothing.

### 3.4 Folding and range checks (T4)

**`internal/ast/unary_expr.go`.** Add `UnaryOpNop`, which emits nothing.
`UnaryOpPlus` keeps emitting nothing too. In `RunPass`, after the child has run
the pass, on `Rewrite`:

```go
case Rewrite:
	e.fold(ctx)
```

with:

- `literalOf(e Expr) *LiteralExpr` (unexported, package level): returns `e` if
  it is a `*LiteralExpr`, looks through any number of `*UnaryExpr` whose `Op`
  is `UnaryOpNop`, and returns nil otherwise. This is what makes `-(-5)` fold
  to `5`: the inner node is left as `UnaryExpr{Nop, 5→-5}`, and the outer one
  sees through it.
- `fold`: if `literalOf(e.Term)` is nil, or `e.Op` is not `UnaryOpMinus` or
  `UnaryOpPlus`, do nothing. Otherwise:
  - `UnaryOpPlus`: `e.Term = lit` (the literal itself, keeping its position),
    `e.Op = UnaryOpNop`.
  - `UnaryOpMinus`: compute the negation per D5/D7 (`*big.Int`:
    `new(big.Int).Neg(x)`, never `x.Neg(x)`; `float64`: `-v`). No range check
    here: that is Check's. For a `string`, `bool` or `nil` literal report
    `cannot negate a Str`, `cannot negate a Bool` or `cannot negate nil` at
    `e.Pos()` and leave the node as is. On success,
    `e.Term = WithPos(e, &LiteralExpr{Val: neg})` (a **new** literal, at the
    position of the operator) and `e.Op = UnaryOpNop`.
  - Fold is idempotent: a node already at `UnaryOpNop` does nothing, so a
    subtree that runs Rewrite twice is safe.

**`internal/ast/literal_expr.go`.** A Check case: a `*big.Int` for which
`IsInt64()` is false reports `integer literal <x.String()> is out of range` at
`e.Pos()`. The message shows the value after folding, sign included. Emit does
not change: Check has failed by the time an out-of-range value could reach it.

**`internal/parser/parser.go`, NUMBER.** An integer needs nothing more (D5).
A float: on an error of `strconv.ParseFloat`, report `float literal <s> is out
of range` at the token (the lexer has no exponent, so only a very long literal
overflows), and return `float64(0)` so the passes go on.

**`on_meta_literal`.** A meta attribute has no minus (`meta_literal` is a bare
NUMBER) and is never folded, so it checks the range itself: a `*big.Int` for
which `IsInt64()` is false reports `integer literal <s> is out of range` at the
token.

**Error positions** (they matter for the tests):

| Program | Error |
|---------|-------|
| `print(9223372036854775808)` | `1:7: integer literal 9223372036854775808 is out of range` (Check, at the literal) |
| `print(99999999999999999999)` | `1:7: integer literal 99999999999999999999 is out of range` (Check) |
| `print(-9223372036854775809)` | `1:7: integer literal -9223372036854775809 is out of range` (Check, the folded literal at the minus) |
| `print(+9223372036854775808)` | `1:8: integer literal 9223372036854775808 is out of range` (the plus keeps the literal and its position) |
| `print(1 - 9223372036854775808)` | `1:11: integer literal 9223372036854775808 is out of range` |
| `print(-(-9223372036854775808))` | `1:7: integer literal 9223372036854775808 is out of range` (the outer fold makes a new literal at the outer minus) |
| `print(-"a")` | `1:7: cannot negate a Str` |

**Docs.** `docs/types/Int.md`, section "Literals", says that a minus in front
of a literal is the unary operator. Add: a literal must be in the range of an
`Int`, or it is a compile error, and `-9223372036854775808` (the minimum `Int`)
is valid although `9223372036854775808` alone is not. Keep the existing
examples; `go test ./internal/doc` runs them.

## 4. Risks to check, and when to stop

- **Every subtree must run Rewrite.** D4 assumes that the Rewrite pass reaches
  every `UnaryExpr`. Some nodes move their children during Rewrite: a global
  `VarDeclStmt` moves its init values into the package's `$init`
  (`AddInitStmt`), `MetaParam` moves its default there, `AssignOpStmt` runs
  only its rewritten tree. `Package.RunPass` runs `$init` after the units, so
  the moved trees should get the pass. If some subtree does not, a valid
  `-9223372036854775808` there becomes a false compile error. T4's tests cover
  the positions listed under T4 for that reason. If one fails because Rewrite
  does not reach it, **stop and report** which node and why, rather than
  adding a fold to Check or another pass.
- **Goldens should not change.** `tests/testdata/disasm.golden` has one
  `UnaryMinus`, applied to an argument, not a literal. T1 to T3 change no
  golden at all. If T4 changes a golden (a disassembly, a debugger transcript),
  every hunk must be a `-N` that now loads one constant instead of `N` and
  `UnaryMinus`; anything else is a reason to stop and look.
- **Integer literals that are not `*big.Int`.** A `Val: 1` or `Val: int64(1)`
  panics at Emit. `grep -rn 'LiteralExpr{' internal` after T3 and check every
  one.
- **Aliasing.** Folding must not modify a `*big.Int` in place: two literals
  may come to share one through a rewrite that copies a node.

## 5. How to run this

- Four tasks, three waves:
  1. **T1 and T2 in parallel.** T1 is `internal/ast` and `internal/parser`, T2
     is `internal/stub`: no file in common.
  2. **T3**, after both are merged: it deletes `token.Token`, which needs every
     user gone.
  3. **T4**, after T3.
- Full test command: `make test` (it runs the suite again with
  `-tags bag3ldebug`). Every task leaves it green. Test output is noisy by
  design: judge a run by its `FAIL` / `ok` lines.
- T1 to T3 add no tests: the existing suite is their test, and they must not
  change any expected output or golden (D1).
- Run `gofmt -w` on every Go file a task changed.
- Commit messages: T1 to T3 `refactor(ast): ...` / `refactor(stub): ...`; T4
  `fix(compiler): ...` with `Fixes #92` in its body.

## Tasks

- [x] **T1 `ast.Ident` for identifiers.** Section 3.1.
  - Files: new `internal/ast/ident.go`; the `internal/ast` files of the table
    in 3.1 and the files with synthesized `SimpleRef`s; `internal/parser/parser.go`
    (`ident`, `idents`, the actions listed in 3.1);
    `internal/parser/eval_parse_test.go`.
  - `tokenToNitro` stays for literals (T3 replaces it); only the identifier
    callers move to `ident`. `LiteralExpr` is not touched.
  - Done when: no field or parameter in `internal/ast` that names a variable,
    member or reference is a `token.Token`
    (`grep -rn 'token\.Token' internal/ast` shows only `literal_expr.go` and
    the synthesized `LiteralExpr`s), and `make test` passes with no change to
    any test or golden.

- [x] **T2 Stubgen's own token.** Section 3.2, D6.
  - Files: `internal/stub/ast/*.go` (new `token.go`),
    `internal/stub/parser2/parser.go`, `internal/stub/parser2/parser.gen.go`
    (regenerated with `lox .` in `internal/stub/parser2`), any test of
    `internal/stub` that names `token.Token`.
  - Done when: `grep -rn 'token\.Token\|token\.String\b\|StringToken' internal/stub`
    finds nothing outside generated text that lox wrote; `go generate ./lib/...`
    leaves every `*.stubgen.go` unchanged; `make test` passes.

- [ ] **T3 `LiteralExpr.Val any`; delete `token.Token`.** Section 3.3, D3.
  Depends on T1 and T2.
  - Files: `internal/ast/literal_expr.go`, `formatted_string_literal.go`,
    `inc_dec_stmt.go`, `format_expr.go`, `for_stmt.go` (and any other
    `LiteralExpr{` that `grep` finds); `internal/parser/parser.go` (`literal`,
    its callers, the two string actions); `internal/parser/eval_parse_test.go`;
    `internal/token/token.go`.
  - Behavior does not change for any literal in the range of an `Int`: a float
    still ignores its parse errors, and an integer out of range is no longer
    clamped but not yet an error (section 3.3).
  - Done when: `internal/token/token.go` holds only `Pos` and its `String`
    method; `grep -rn 'token\.Token\b\|token\.Type\b\|StringToken\|BoolToken' --include='*.go' .`
    finds nothing; every synthesized literal uses a type of D3; `make test`
    passes with no change to any test or golden.

- [ ] **T4 Fold unary operators; range of integer literals (#92).** Section
  3.4, D4, D5, D7. Depends on T3.
  - Files: `internal/ast/unary_expr.go`, `internal/ast/literal_expr.go`,
    `internal/parser/parser.go` (NUMBER, `on_meta_literal`),
    `docs/types/Int.md`, new `tests/int_literal_range_test.go`,
    `tests/eval_test.go`.
  - Tests. Start from PR #154's: `git show origin/fix/issue-92:tests/int_literal_range_test.go`
    and `TestEvalIntLiteralRange` in `git show origin/fix/issue-92:tests/eval_test.go`.
    Keep their cases and adjust the expectations to the table of 3.4 if they
    differ. Add:
    - `-9223372036854775808` valid in each of these positions: a global
      `var`, a local `var` in a function, a `!param` default
      (`!param n = -9223372036854775808;`), a compound assignment
      (`x += -9223372036854775808`), a `for` iterable expression, a lambda
      body, a `return`, an argument of a call (section 4, first risk).
    - folds: `-(-5)` is `5`, `-(-(-5))` is `-5`, `-(-2.5)` is `2.5`,
      `+(-5)` is `-5`, `-(+5)` is `-5`, `-'a'` is `-97`, `+"a"` is `a`.
    - errors: `-"a"`, `-true`, `-nil` (messages of 3.4), and
      `-(-9223372036854775808)`.
    - an expression that is not a literal still negates at run time:
      `var x = 5; print(-x)` is `-5`.
  - Done when: the tests above pass; `make test` passes; any golden that
    changed was rewritten with `-update` and every hunk matches section 4;
    `go test ./internal/doc` passes.
