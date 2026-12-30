package parser

import (
	"fmt"
	gotoken "go/token"
	"math/big"
	"strconv"
	"strings"

	"github.com/dcaiafa/bag3l/internal/ast"
	"github.com/dcaiafa/bag3l/internal/errlogger"
	"github.com/dcaiafa/bag3l/internal/token"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/loxlex/simplelexer"
)

func ParseUnit(filename string, input []byte, errLogger errlogger.ErrLogger) (*ast.Unit, error) {
	return parseUnit(filename, input, nil, errLogger)
}

// ParseEvalUnit is ParseUnit for the text of a debugger expression, which is
// parsed as a unit like any other text.
//
// It differs in one thing: the text may name the debugger pseudo-variables in
// pseudoVars, such as "$ret", which the parser sees as ordinary identifiers of
// that name. Any other `$name` is a lexical error, "unknown debugger variable
// $name", so the names the compiler uses internally cannot be reached. In
// ParseUnit every `$name` is the lexical error it has always been, "unexpected
// character '$'".
func ParseEvalUnit(
	filename string,
	input []byte,
	pseudoVars []string,
	errLogger errlogger.ErrLogger,
) (*ast.Unit, error) {
	// The set is never nil, even when there are no pseudo-variables, so that the
	// lexer knows the text is a debugger expression.
	vars := make(map[string]bool, len(pseudoVars))
	for _, v := range pseudoVars {
		vars[v] = true
	}
	return parseUnit(filename, input, vars, errLogger)
}

// parseUnit parses input. pseudoVars is nil for an ordinary program, and the set
// of the `$name` identifiers the text may use for a debugger expression.
func parseUnit(
	filename string,
	input []byte,
	pseudoVars map[string]bool,
	errLogger errlogger.ErrLogger,
) (*ast.Unit, error) {
	file := gotoken.NewFileSet().AddFile(filename, -1, len(input))
	parser := &parser{
		file:      file,
		errLogger: errlogger.NewErrLoggerBase(errLogger),
	}

	lexer := newLexer(file, filename, input, pseudoVars)
	ok := parser.parse(lexer)
	if parser.errLogger.Error() != nil {
		return nil, parser.errLogger.Error()
	}
	if !ok {
		return nil, fmt.Errorf("parsing failed")
	}
	return parser.unit, nil
}

type Token = simplelexer.Token

type parser struct {
	lox

	file      *gotoken.File
	errLogger *errlogger.ErrLoggerWrapper
	unit      *ast.Unit
}

func (p *parser) on_start(unit *ast.Unit) any {
	p.unit = unit
	return nil
}

func (p *parser) on_start__error(e Error) any {
	if e.Token.Type == ERROR {
		p.errLogger.Failf(p.tokenPos(e.Token), "%v", e.Token.Err)
		return nil
	} else {
		p.errLogger.Failf(
			p.tokenPos(e.Token), "unexpected %v", _TokenToString(e.Token.Type))
	}
	return nil
}

func (p *parser) on_unit(_ Token, meta []ast.AST, imports []*ast.Import, stmts *ast.StmtBlock) *ast.Unit {
	return &ast.Unit{
		Meta:    meta,
		Imports: imports,
		Block:   stmts.Stmts,
	}
}

func (p *parser) on_meta_directive(directive ast.AST) ast.AST {
	return directive
}

func (p *parser) on_meta_info(info Token, attribs []ast.AST, _ Token) ast.AST {
	p.errLogger.Failf(p.tokenPos(info), "Info metadata not implemented")
	return nil
}

func (p *parser) on_meta_param(_ Token, id Token, value ast.Expr, attribs []ast.AST, _ Token) ast.AST {
	return &ast.MetaParam{
		Name:    string(id.Str),
		IsFlag:  false,
		Default: value,
		Attribs: attribs,
	}
}

func (p *parser) on_meta_flag(_ Token, id Token, value ast.Expr, attribs []ast.AST, _ Token) ast.AST {
	return &ast.MetaParam{
		Name:    string(id.Str),
		IsFlag:  true,
		Default: value,
		Attribs: attribs,
	}
}

func (p *parser) on_meta_value(_ Token, value ast.Expr) ast.Expr {
	return value
}

func (p *parser) on_meta_attribs(_ Token, attribs []ast.AST, _ Token) []ast.AST {
	return attribs
}

func (p *parser) on_meta_attrib_list(attribs []ast.AST, _ Token) []ast.AST {
	return attribs
}

func (p *parser) on_meta_attrib(id string, value vm.Value) ast.AST {
	return &ast.MetaAttrib{
		Name:  id,
		Value: value,
	}
}

func (p *parser) on_meta_attrib_value(_ Token, value vm.Value) vm.Value {
	return value
}

func (p *parser) on_meta_literal(lit Token) vm.Value {
	switch v := p.literal(lit).(type) {
	case nil:
		return nil
	case *big.Int:
		// A meta attribute is never folded, so its range is checked here.
		if !v.IsInt64() {
			p.errLogger.Failf(p.tokenPos(lit), "integer literal %s is out of range", v.String())
			return nil
		}
		return vm.NewInt(v.Int64())
	case float64:
		return vm.NewFloat(v)
	case string:
		return vm.NewString(v)
	case bool:
		return vm.NewBool(v)
	default:
		panic("unreachable")
	}
}

func (p *parser) on_import_stmt(_ Token, alias Token, pkg Token, _ Token) *ast.Import {
	return &ast.Import{
		Alias:   string(alias.Str),
		Package: p.literal(pkg).(string),
	}
}

func (p *parser) on_stmts(stmts ast.ASTs) *ast.StmtBlock {
	return &ast.StmtBlock{
		Stmts: stmts,
	}
}

func (p *parser) on_stmt_list(stmts []ast.AST, _ Token) ast.ASTs {
	return ast.ASTs(stmts)
}

func (p *parser) on_stmt(stmt ast.AST) ast.AST {
	return stmt
}

func (p *parser) on_expr_stmt(expr ast.Expr) ast.AST {
	return &ast.ExprStmt{Expr: expr}
}

func (p *parser) on_lvalue__simple_ref(id Token) ast.LValue {
	return &ast.SimpleRefLValue{
		ID: p.ident(id),
	}
}

func (p *parser) on_lvalue__member_access(target ast.Expr, _ Token, member Token) ast.LValue {
	return &ast.MemberAccessLValue{
		Target: target,
		Member: p.ident(member),
	}
}

func (p *parser) on_lvalue__index(target ast.Expr, _ Token, index ast.Expr, _ Token) ast.LValue {
	return &ast.IndexLValue{
		Target: target,
		Index:  index,
	}
}

func (p *parser) on_assignment_stmt(lvalues []ast.LValue, op Token, rvalues []ast.Expr) ast.AST {
	if op.Type == ASSIGN {
		return &ast.AssignStmt{
			Lvalues: lvalues,
			Rvalues: ast.Exprs(rvalues),
		}
	}

	// Compound-assignment operators (+=, -=, *=, /=) operate on a single
	// target and value; multiple targets are only valid for plain '='.
	if len(lvalues) != 1 || len(rvalues) != 1 {
		p.errLogger.Failf(
			p.tokenPos(op),
			"Compound assignment requires a single target and value")
		return nil
	}

	opAssign := &ast.AssignOpStmt{
		LValue: lvalues[0],
		RValue: rvalues[0],
	}

	switch op.Type {
	case ASSIGN_ADD:
		opAssign.Op = ast.BinOpPlus
	case ASSIGN_SUB:
		opAssign.Op = ast.BinOpMinus
	case ASSIGN_MUL:
		opAssign.Op = ast.BinOpMult
	case ASSIGN_DIV:
		opAssign.Op = ast.BinOpDiv
	default:
		panic("unreachable")
	}

	return opAssign
}

func (p *parser) on_assign_op(op Token) Token {
	return op
}

func (p *parser) on_var_decl_stmt(_ Token, vars []Token, initValues []ast.Expr) ast.AST {
	return &ast.VarDeclStmt{
		Vars:       p.idents(vars),
		InitValues: initValues,
	}
}

func (p *parser) on_var_decl_init(_ Token, initValues []ast.Expr) []ast.Expr {
	return initValues
}

func (p *parser) on_for_stmt(_ Token, vars []Token, _ Token, iterExpr ast.Expr, _ Token, block *ast.StmtBlock, _ Token) ast.AST {
	forVars := make([]*ast.ForVar, len(vars))
	for i, v := range vars {
		name := p.ident(v)
		forVars[i] = &ast.ForVar{
			VarName: name,
		}
		forVars[i].SetPos(name.Pos)
	}
	return &ast.ForStmt{
		ForVars:  forVars,
		IterExpr: iterExpr,
		Block:    block,
	}
}

func (p *parser) on_while_stmt(_ Token, pred ast.Expr, _ Token, block *ast.StmtBlock, _ Token) ast.AST {
	return &ast.WhileStmt{
		Predicate: pred,
		Block:     block,
	}
}

func (p *parser) on_if_stmt(ifkw Token, pred ast.Expr, _ Token, block *ast.StmtBlock, _ Token, elseSections []*ast.IfSection) ast.AST {
	ifStmt := &ast.IfStmt{}

	ifSection := &ast.IfSection{
		Pred:  pred,
		Block: block,
	}
	ifSection.SetPos(p.tokenPos(ifkw))

	for i, elseSection := range elseSections {
		if elseSection.Pred == nil && i != len(elseSections)-1 {
			p.errLogger.Failf(
				elseSections[i+1].Pos(),
				"Unexpected else clause")
		}
	}

	ifStmt.Sections = append([]*ast.IfSection{ifSection}, elseSections...)

	return ifStmt
}

func (p *parser) on_if_else__if(_, _ Token, pred ast.Expr, _ Token, block *ast.StmtBlock, _ Token) *ast.IfSection {
	return &ast.IfSection{
		Pred:  pred,
		Block: block,
	}
}

func (p *parser) on_if_else(_, _ Token, block *ast.StmtBlock, _ Token) *ast.IfSection {
	return &ast.IfSection{
		Block: block,
	}
}

func (p *parser) on_match_stmt(_ Token, subject ast.Expr, _ Token, clauses []*ast.MatchClause, _ Token) ast.AST {
	return &ast.MatchStmt{
		Subject: subject,
		Clauses: clauses,
	}
}

func (p *parser) on_match_clauses(clauses []*ast.MatchClause, _ Token) []*ast.MatchClause {
	return clauses
}

func (p *parser) on_match_clause(patterns []ast.Pattern, guard matchGuard, _ Token, block *ast.StmtBlock, _ Token) *ast.MatchClause {
	return &ast.MatchClause{
		Patterns: patterns,
		Guard:    guard.Cond,
		Block:    block,
	}
}

// matchGuard is the guard of a match clause. It is not a node: _onBounds gives a
// node that an action returns the position of the first token of its production,
// so the condition itself would be reported at the `when`.
type matchGuard struct {
	Cond ast.Expr // nil if the clause has no guard
}

func (p *parser) on_match_guard(when Token, cond ast.Expr) matchGuard {
	// `when` is not a reserved word: the grammar takes an identifier here, and
	// the guard is only valid if it is `when`.
	if string(when.Str) != "when" {
		p.errLogger.Failf(
			p.tokenPos(when),
			"expected \"when\" or \"{\" after the pattern, found %q", string(when.Str))
	}
	return matchGuard{Cond: cond}
}

func (p *parser) on_pattern__var(_, name Token) ast.Pattern {
	return p.namePattern(name)
}

func (p *parser) on_pattern__var_is(_, name, _ Token, typ ast.Expr) ast.Pattern {
	return &ast.TypedPattern{Name: p.namePattern(name), Type: typ}
}

func (p *parser) on_pattern(pattern ast.Pattern) ast.Pattern {
	return pattern
}

func (p *parser) on_value_pattern__expr(e ast.Expr) ast.Pattern {
	// Only the name `_` by itself is the wildcard: in `(_)` and `_.x` it is an
	// expression, where the blank identifier has no value.
	ref, ok := e.(*ast.SimpleRef)
	if ok && ref.ID.Name == "_" {
		return &ast.WildcardPattern{}
	}
	return &ast.ValuePattern{Expr: e}
}

func (p *parser) on_value_pattern__number(minus, num Token) ast.Pattern {
	lit := &ast.LiteralExpr{Val: p.literal(num)}
	lit.SetPos(p.tokenPos(num))

	if minus.Type == EOF {
		return &ast.ValuePattern{Expr: lit}
	}

	neg := &ast.UnaryExpr{Term: lit, Op: ast.UnaryOpMinus}
	neg.SetPos(p.tokenPos(minus))
	return &ast.ValuePattern{Expr: neg}
}

func (p *parser) on_value_pattern__literal(t Token) ast.Pattern {
	lit := &ast.LiteralExpr{Val: p.literal(t)}
	lit.SetPos(p.tokenPos(t))
	return &ast.ValuePattern{Expr: lit}
}

func (p *parser) on_value_pattern__parenthesis(_ Token, e ast.Expr, _ Token) ast.Pattern {
	return &ast.ValuePattern{Expr: e}
}

func (p *parser) on_pattern_name__id(id Token) ast.Expr {
	return &ast.SimpleRef{
		ID: p.ident(id),
	}
}

func (p *parser) on_pattern_name__member(target ast.Expr, _ Token, member Token) ast.Expr {
	return &ast.MemberAccess{
		Target: target,
		Member: p.ident(member),
	}
}

func (p *parser) on_type_name__name(e ast.Expr) ast.Expr {
	return e
}

func (p *parser) on_type_name__parenthesis(_ Token, e ast.Expr, _ Token) ast.Expr {
	return e
}

func (p *parser) on_list_pattern(_ Token, elems []*ast.ListPatternElem, _ Token) ast.Pattern {
	return &ast.ListPattern{Elems: elems}
}

func (p *parser) on_list_pattern_elems(elems []*ast.ListPatternElem, _ Token) []*ast.ListPatternElem {
	return elems
}

func (p *parser) on_list_pattern_elem__pattern(pattern ast.Pattern) *ast.ListPatternElem {
	return &ast.ListPatternElem{Pattern: pattern}
}

func (p *parser) on_list_pattern_elem__var_rest(_, name, _ Token) *ast.ListPatternElem {
	return &ast.ListPatternElem{Pattern: p.namePattern(name), Rest: true}
}

func (p *parser) on_list_pattern_elem__rest(dots Token) *ast.ListPatternElem {
	ignored := &ast.WildcardPattern{}
	ignored.SetPos(p.tokenPos(dots))
	return &ast.ListPatternElem{Pattern: ignored, Rest: true}
}

func (p *parser) on_map_pattern(_ Token, elems []*ast.MapPatternElem, _ Token) ast.Pattern {
	return &ast.MapPattern{Elems: elems}
}

func (p *parser) on_map_pattern_elems(elems []*ast.MapPatternElem, _ Token) []*ast.MapPatternElem {
	return elems
}

func (p *parser) on_map_pattern_elem__name(name string, _ Token, value ast.Pattern) *ast.MapPatternElem {
	return &ast.MapPatternElem{Name: name, Value: value}
}

func (p *parser) on_map_pattern_elem__expr(_ Token, key ast.Expr, _, _ Token, value ast.Pattern) *ast.MapPatternElem {
	return &ast.MapPatternElem{Key: key, Value: value}
}

func (p *parser) on_map_pattern_elem__var(_, name Token) *ast.MapPatternElem {
	return &ast.MapPatternElem{Name: string(name.Str), Value: p.namePattern(name)}
}

func (p *parser) on_map_pattern_elem__var_is(_, name, _ Token, typ ast.Expr) *ast.MapPatternElem {
	// _onBounds only sets the position of the node that an action returns.
	value := &ast.TypedPattern{Name: p.namePattern(name), Type: typ}
	value.SetPos(p.tokenPos(name))

	return &ast.MapPatternElem{Name: string(name.Str), Value: value}
}

func (p *parser) on_map_pattern_elem__rest(_ Token) *ast.MapPatternElem {
	return &ast.MapPatternElem{Rest: true}
}

func (p *parser) on_func_stmt(_ Token, name Token, _ Token, params []*ast.FuncParam, _, _ Token, block *ast.StmtBlock, _ Token) ast.AST {
	f := &ast.FuncStmt{}
	f.Name = string(name.Str)
	f.Params = params
	f.Block = block
	return f
}

func (p *parser) on_param_list(params []Token) []*ast.FuncParam {
	fparams := make([]*ast.FuncParam, len(params))
	for i, param := range params {
		fparams[i] = &ast.FuncParam{
			Name: string(param.Str),
		}
		fparams[i].SetPos(p.tokenPos(param))
	}
	return fparams
}

func (p *parser) on_return_stmt(_ Token, values []ast.Expr) ast.AST {
	return &ast.ReturnStmt{
		Values: values,
	}
}

func (p *parser) on_try_catch_stmt(_, _ Token, tryBlock *ast.StmtBlock, _ Token, clauses []ast.CatchClause) ast.AST {
	return ast.NewTryCatchStmt(tryBlock, clauses)
}

func (p *parser) on_catch_clause__catch_all(catchKw Token, catchVarToken Token, _ Token, block *ast.StmtBlock, _ Token) ast.CatchClause {
	clause := ast.CatchClause{
		Pos:   p.tokenPos(catchKw),
		Stmts: block,
	}
	if catchVarToken.Type != 0 {
		catchVar := p.ident(catchVarToken)
		clause.Var = &catchVar
	}
	return clause
}

func (p *parser) on_catch_clause__typed(catchKw Token, catchVarToken Token, word Token, errType ast.Expr, _ Token, block *ast.StmtBlock, _ Token) ast.CatchClause {
	// The only valid word is `is`. The grammar also takes an identifier in its
	// place, as it does for the `in` of a `for`, so that the error can say what
	// to write. `of` is the word that a program is the most likely to have there,
	// and it is not a reserved word.
	switch {
	case string(word.Str) == "of":
		p.errLogger.Failf(p.tokenPos(word), `write "is" instead of "of"`)
	case word.Type != IS:
		p.errLogger.Failf(
			p.tokenPos(word),
			"expected \"is\" after the catch variable, found %q", string(word.Str))
	case isBareNot(errType):
		p.errLogger.Failf(errType.Pos(), `"is not" is not valid in a catch clause`)
	}
	catchVar := p.ident(catchVarToken)
	return ast.CatchClause{
		Pos:   p.tokenPos(catchKw),
		Var:   &catchVar,
		Type:  errType,
		Stmts: block,
	}
}

func (p *parser) on_throw_stmt(_ Token, expr ast.Expr) ast.AST {
	return &ast.ThrowStmt{
		Expr: expr,
	}
}

func (p *parser) on_defer_stmt(_ Token, expr ast.Expr) ast.AST {
	call, ok := expr.(ast.Call)
	if !ok {
		p.errLogger.Failf(expr.Pos(), "Deferred expression must be a function call")
		return nil
	}
	return ast.NewDeferStmt(call)
}

func (p *parser) on_yield_stmt(_ Token, values []ast.Expr) ast.AST {
	return &ast.YieldStmt{
		Values: values,
	}
}

func (p *parser) on_break_stmt(_ Token) ast.AST {
	return &ast.BreakStmt{}
}

func (p *parser) on_continue_stmt(_ Token) ast.AST {
	return &ast.ContinueStmt{}
}

func (p *parser) on_inc_dec_stmt(lvalue ast.Expr, op Token) ast.AST {
	var opType ast.IncDecOp
	switch op.Type {
	case INC:
		opType = ast.IncDecOpInc
	case DEC:
		opType = ast.IncDecOpDec
	default:
		panic("unreachable")
	}
	return &ast.IncDecStmt{
		LValue: p.lvalue(lvalue),
		Op:     opType,
	}
}

func (p *parser) on_expr(e ast.Expr) ast.Expr {
	return e
}

func (p *parser) on_expr3__ternary(pred ast.Expr, _ Token, thenValue ast.Expr, _ Token, elseValue ast.Expr) ast.Expr {
	return &ast.TernaryExpr{
		Condition: pred,
		Then:      thenValue,
		Else:      elseValue,
	}
}

func (p *parser) on_expr3__binary(e ast.Expr, f Token) ast.Expr {
	if f.Type == FORMAT {
		e = &ast.FormatExpr{
			Target: e,
			Format: string(f.Str),
		}
	}

	return e
}

func (p *parser) on_binary_expr__unary(e ast.Expr) ast.Expr {
	return e
}

func (p *parser) on_binary_expr__binary(l ast.Expr, op Token, r ast.Expr) ast.Expr {
	if op.Type == PIPE {
		return &ast.PipeExpr{
			Left:  l,
			Right: r,
		}
	}

	binExpr := &ast.BinaryExpr{
		Left:  l,
		Right: r,
	}

	switch op.Type {
	case MUL:
		binExpr.Op = ast.BinOpMult
	case DIV:
		binExpr.Op = ast.BinOpDiv
	case ADD:
		binExpr.Op = ast.BinOpPlus
	case SUB:
		binExpr.Op = ast.BinOpMinus
	case LT:
		binExpr.Op = ast.BinOpLT
	case LE:
		binExpr.Op = ast.BinOpLE
	case GT:
		binExpr.Op = ast.BinOpGT
	case GE:
		binExpr.Op = ast.BinOpGE
	case EQ:
		binExpr.Op = ast.BinOpEq
	case NE:
		binExpr.Op = ast.BinOpNE
	case IS:
		p.checkIsValue(l, "is", "is not")
		binExpr.Op = ast.BinOpIs
	case AND:
		return &ast.AndExpr{Left: l, Right: r}
	case OR:
		return &ast.OrExpr{Left: l, Right: r}
	default:
		panic("unreachable")
	}

	return binExpr
}

func (p *parser) on_binary_expr__is_not(l ast.Expr, _, _ Token, r ast.Expr) ast.Expr {
	p.checkIsValue(l, "is not", "is")

	// _onBounds only sets the position of the node that an action returns.
	test := &ast.BinaryExpr{Left: l, Op: ast.BinOpIs, Right: r}
	test.SetPos(l.Pos())

	return &ast.UnaryExpr{Term: test, Op: ast.UnaryOpNot}
}

func (p *parser) on_unary_expr__op(op Token, term ast.Expr) ast.Expr {
	if op.Type == PERIOD {
		return term
	}

	var opType ast.UnaryOp
	switch op.Type {
	case NOT:
		opType = ast.UnaryOpNot
	case ADD:
		opType = ast.UnaryOpPlus
	case SUB:
		opType = ast.UnaryOpMinus
	default:
		panic("unreachable")
	}

	return &ast.UnaryExpr{
		Term: term,
		Op:   opType,
		Bare: true,
	}
}

func (p *parser) on_unary_expr__forward(e ast.Expr) ast.Expr {
	return e
}

func (p *parser) on_primary_expr__simple_ref(id Token) ast.Expr {
	return &ast.SimpleRef{
		ID: p.ident(id),
	}
}

func (p *parser) on_primary_expr__member_access(target ast.Expr, _ Token, member Token, opt Token) ast.Expr {
	e := &ast.MemberAccess{
		Target:   target,
		Member:   p.ident(member),
		Optional: opt.Type != EOF,
	}
	return e
}

func (p *parser) on_primary_expr__index(target ast.Expr, _ Token, index ast.Expr, _ Token, opt Token) ast.Expr {
	e := &ast.IndexExpr{
		Target:   target,
		Index:    index,
		Optional: opt.Type != EOF,
	}
	return e
}

func (p *parser) on_primary_expr__call(target ast.Expr, delim Token, index ast.Expr, _ Token) ast.Expr {
	funcCall, _ := index.(*ast.FuncCallExpr)
	if funcCall == nil {
		funcCall = &ast.FuncCallExpr{}
	}
	funcCall.Target = target
	funcCall.RetN = 1
	return funcCall
}

func (p *parser) on_primary_expr__slice(target ast.Expr, _ Token, begin ast.Expr, _ Token, end ast.Expr, _ Token) ast.Expr {
	return &ast.SliceExpr{
		Target: target,
		Begin:  begin,
		End:    end,
	}
}

func (p *parser) on_primary_expr__forward(e ast.Expr) ast.Expr {
	return e
}

func (p *parser) on_primary_expr__parenthesis(_ Token, e ast.Expr, _ Token) ast.Expr {
	// The parentheses have no node of their own, so what they group records it.
	unary, ok := e.(*ast.UnaryExpr)
	if ok {
		unary.Bare = false
	}
	return e
}

func (p *parser) on_root_expr__member_access_long(target *ast.RootExpr, _ Token, id Token, opt Token) *ast.RootExpr {
	return &ast.RootExpr{
		Type:     ast.RootExprMemberAccess,
		Target:   target,
		Member:   p.ident(id),
		Optional: opt.Type == QUESTION_MARK,
	}
}

func (p *parser) on_root_expr__member_access_short(id, opt Token) *ast.RootExpr {
	return &ast.RootExpr{
		Type:     ast.RootExprMemberAccess,
		Member:   p.ident(id),
		Optional: opt.Type == QUESTION_MARK,
	}
}

func (p *parser) on_root_expr__index_long(target *ast.RootExpr, _ Token, index ast.Expr, _ Token, opt Token) *ast.RootExpr {
	return &ast.RootExpr{
		Type:     ast.RootExprIndex,
		Target:   target,
		Index:    index,
		Optional: opt.Type == QUESTION_MARK,
	}
}

func (p *parser) on_root_expr__index_short(_ Token, index ast.Expr, _ Token, opt Token) *ast.RootExpr {
	return &ast.RootExpr{
		Type:     ast.RootExprIndex,
		Index:    index,
		Optional: opt.Type == QUESTION_MARK,
	}
}

func (p *parser) on_regex(r Token) ast.Expr {
	return &ast.RegexLiteral{
		RegexDef: string(r.Str),
	}
}

func (p *parser) on_simple_literal(lit Token) ast.Expr {
	return &ast.LiteralExpr{
		Val: p.literal(lit),
	}
}

func (p *parser) on_simple_literal__expr(e ast.Expr) ast.Expr {
	return e
}

func (p *parser) on_string_literal__token(str Token) ast.Expr {
	v := string(str.Str)
	v = v[1 : len(v)-1] // remove quotes

	var err error
	switch str.Type {
	case STRING:
		v, err = expandEscapeSequences(v)
		if err != nil {
			p.errLogger.Failf(p.tokenPos(str), "invalid string literal: %w", err)
		}
	case RAW_STRING:
		v = strings.ReplaceAll(v, "\r", "")
	default:
		panic("unreachable")
	}

	return &ast.LiteralExpr{Val: v}
}

func (p *parser) on_string_literal__format(_ Token, parts []ast.Expr, _ Token) ast.Expr {
	return &ast.FormattedStringLiteral{
		Parts: parts,
	}
}

func (p *parser) on_fstr_part__token(t Token) ast.Expr {
	var v string

	switch t.Type {
	case FBSTR_LITERAL:
		v = string(t.Str)
	case FBSTR_ESC_LITERAL:
		var err error
		v, err = expandEscapeSequences(string(t.Str))
		if err != nil {
			p.errLogger.Failf(p.tokenPos(t), "%v", err)
		}
	default:
		panic("unreached")
	}

	return &ast.LiteralExpr{Val: v}
}

func (p *parser) on_fstr_part__expr(_ Token, e ast.Expr, _ Token) ast.Expr {
	return e
}

func (p *parser) on_func_call_arg_list(args []ast.Expr, _ Token, expand Token) *ast.FuncCallExpr {
	return &ast.FuncCallExpr{
		Args:   args,
		Expand: expand.Type != 0,
	}
}

func (p *parser) on_lambda_expr(_, _ Token, params []*ast.FuncParam, _, _ Token, block *ast.StmtBlock, _ Token) ast.Expr {
	lambda := &ast.AnonFuncExpr{}
	lambda.Params = params
	lambda.Block = block
	return lambda
}

func (p *parser) on_short_lambda_expr(_ Token, params []*ast.FuncParam, _ Token, e ast.Expr) ast.Expr {
	ret := &ast.ReturnStmt{
		Values: ast.Exprs{e},
	}
	block := &ast.StmtBlock{
		Stmts: ast.ASTs{ret},
	}

	// The synthesized return statement and its block take the position of the
	// body expression, so that the body of the lambda has a statement start.
	ret.SetPos(e.Pos())
	block.SetPos(e.Pos())

	lambda := &ast.AnonFuncExpr{}
	lambda.Params = params
	lambda.Block = block
	return lambda
}

func (p *parser) on_exec_expr(_ Token, args []ast.Expr, _ Token) ast.Expr {
	return ast.NewExecExpr(args)
}

func (p *parser) on_exec_expr_arg__token(t Token) ast.Expr {
	switch t.Type {
	case EXEC_LITERAL,
		EXEC_DQUOTE_LITERAL,
		EXEC_SQUOTE_LITERAL:
		return &ast.LiteralExpr{
			Val: p.literal(t),
		}
	case EXEC_WS:
		return &ast.ExecWS{}
	case EXEC_HOME:
		return &ast.ExecHome{}
	default:
		panic("unreachable")
	}
}

func (p *parser) on_exec_expr_arg__expr(_ Token, e ast.Expr, expand Token, _ Token) ast.Expr {
	if expand.Type != 0 {
		e = &ast.ExecExpand{Expr: e}
	}
	return e
}

func (p *parser) on_object_literal(_ Token, fields []*ast.ObjectField, _ Token) ast.Expr {
	return &ast.ObjectLiteral{
		FieldBlock: &ast.ObjectFieldBlock{
			Fields: fields,
		},
	}
}

func (p *parser) on_object_fields(fields []*ast.ObjectField, _ Token) []*ast.ObjectField {
	return fields
}

func (p *parser) on_object_field__id_name(name string, _ Token, value ast.Expr) *ast.ObjectField {
	return &ast.ObjectField{
		NameID: name,
		Val:    value,
	}
}

func (p *parser) on_object_field__expr_name(_ Token, name ast.Expr, _, _ Token, value ast.Expr) *ast.ObjectField {
	return &ast.ObjectField{
		NameExpr: name,
		Val:      value,
	}
}

func (p *parser) on_array_literal(_ Token, elems []*ast.ArrayElement, _ Token) ast.Expr {
	return &ast.ArrayLiteral{
		Block: &ast.ArrayElementBlock{
			Elements: elems,
		},
	}
}

func (p *parser) on_array_elems(elems []*ast.ArrayElement, _ Token) []*ast.ArrayElement {
	return elems
}

func (p *parser) on_array_elem(elem ast.Expr, expand Token) *ast.ArrayElement {
	return &ast.ArrayElement{
		Val:    elem,
		Expand: expand.Type != 0,
	}
}

func (p *parser) on_comma_semicolon(t Token) Token {
	return t
}

func (p *parser) on_id_or_keyword(t Token) string {
	return string(t.Str)
}

func (p *parser) _onBounds(v any, begin, end Token) {
	ast, ok := v.(ast.AST)
	if !ok || ast == nil {
		return
	}
	ast.SetPos(p.tokenPos(begin))

	// A function also records where it ends, at its last token: the `}` of a
	// `func` or a lambda.
	endPosSetter, ok := v.(interface{ SetEndPos(token.Pos) })
	if ok {
		endPosSetter.SetEndPos(p.tokenPos(end))
	}
}

func (p *parser) tokenPos(t Token) token.Pos {
	position := p.file.Position(t.Pos)
	return token.Pos{
		Filename: position.Filename,
		Line:     position.Line,
		Col:      position.Column,
	}
}

func (p *parser) ident(t Token) ast.Ident {
	return ast.Ident{Name: string(t.Str), Pos: p.tokenPos(t)}
}

// literal returns the Go value of a literal token: nil, bool, *big.Int,
// float64 or string. A token that is not a literal of one of those kinds
// (EXEC_LITERAL) yields its text.
func (p *parser) literal(t Token) any {
	switch t.Type {
	case NIL:
		return nil

	case STRING,
		EXEC_DQUOTE_LITERAL,
		EXEC_SQUOTE_LITERAL:
		s := string(t.Str)
		s = s[1 : len(s)-1] // remove quotes
		s, err := expandEscapeSequences(s)
		if err != nil {
			p.errLogger.Failf(p.tokenPos(t), "Invalid string literal: %v", err)
		}
		return s

	case CHAR:
		s := string(t.Str)
		s = s[1 : len(s)-1] // remove quotes
		r, err := expandCharEscapeSequences(s)
		if err != nil {
			p.errLogger.Failf(p.tokenPos(t), "Invalid character literal: %v", err)
		}
		return big.NewInt(int64(r))

	case NUMBER:
		s := string(t.Str)
		if strings.IndexByte(s, '.') == -1 {
			i, ok := new(big.Int).SetString(s, 10)
			if !ok {
				// The lexer only produces decimal digits for an integer.
				panic("unreachable")
			}
			return i
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			p.errLogger.Failf(p.tokenPos(t), "float literal %s is out of range", s)
			return float64(0)
		}
		return f

	case TRUE:
		return true

	case FALSE:
		return false

	default:
		return string(t.Str)
	}
}

// checkIsValue reports `not v is T`, where v is the value that op, `is` or `is
// not`, tests. It reads as the negation of the test, which is the operator
// negated, but `not` binds tighter than `is`.
func (p *parser) checkIsValue(value ast.Expr, op, negated string) {
	if isBareNot(value) {
		p.errLogger.Failf(
			value.Pos(), `write "v %s T" instead of "not v %s T"`, negated, op)
	}
}

// isBareNot reports whether expr is `not x`, with no parentheses around it.
func isBareNot(expr ast.Expr) bool {
	unary, ok := expr.(*ast.UnaryExpr)
	return ok && unary.Op == ast.UnaryOpNot && unary.Bare
}

// namePattern returns the pattern of `var name`, which is the wildcard if the
// name is the blank identifier. It has the position of the name.
func (p *parser) namePattern(name Token) ast.Pattern {
	var pattern ast.Pattern = &ast.WildcardPattern{}
	if string(name.Str) != "_" {
		pattern = &ast.BindPattern{Var: p.ident(name)}
	}
	pattern.SetPos(p.tokenPos(name))
	return pattern
}

func (p *parser) idents(ts []Token) []ast.Ident {
	idents := make([]ast.Ident, len(ts))
	for i, t := range ts {
		idents[i] = p.ident(t)
	}
	return idents
}

// lvalue converts an already-parsed expression into the corresponding lvalue
// node. It is used by statements whose grammar accepts a full expression that
// must be assignable, such as `expr '++'`.
func (p *parser) lvalue(expr ast.Expr) ast.LValue {
	var lv ast.LValue
	switch e := expr.(type) {
	case *ast.SimpleRef:
		lv = &ast.SimpleRefLValue{ID: e.ID}
	case *ast.MemberAccess:
		lv = &ast.MemberAccessLValue{Target: e.Target, Member: e.Member}
	case *ast.IndexExpr:
		lv = &ast.IndexLValue{Target: e.Target, Index: e.Index}
	default:
		p.errLogger.Failf(expr.Pos(), "Expression is not lvalue")
		return nil
	}
	lv.SetPos(expr.Pos())
	return lv
}
