package parser

import (
	"fmt"
	gotoken "go/token"
	"regexp"

	"github.com/dcaiafa/bag3l/internal/errlogger"
	"github.com/dcaiafa/bag3l/internal/stub/ast"
	"github.com/dcaiafa/bag3l/internal/token"
	"github.com/dcaiafa/loxlex/simplelexer"
)

// Parse parses a `.stubgen` file. A `//` comment is not part of the grammar: the
// parser never sees it, and the doc comments are attached to the declarations
// that they document afterwards (see attachDocs).
func Parse(
	filename string,
	input []byte,
	errLogger errlogger.ErrLogger,
) (*ast.Unit, error) {
	file := gotoken.NewFileSet().AddFile(filename, -1, len(input))
	parser := &parser{
		file:      file,
		errLogger: errlogger.NewErrLoggerBase(errLogger),
	}

	lexer := newLexer(file, input)

	ok := parser.parse(lexer)
	if parser.errLogger.Error() != nil {
		return nil, parser.errLogger.Error()
	}
	if !ok {
		return nil, fmt.Errorf("parsing failed")
	}

	attachDocs(parser.unit, lexer.Comments())
	return parser.unit, nil
}

type Token = simplelexer.Token

type parser struct {
	lox

	file      *gotoken.File
	errLogger *errlogger.ErrLoggerWrapper
	unit      *ast.Unit
}

func (p *parser) on_s(u *ast.Unit) *ast.Unit {
	p.unit = u
	return u
}

func (p *parser) on_s__error(err Error) *ast.Unit {
	if err.Token.Type == ERROR {
		p.errLogger.Failf(p.tokenPos(err.Token), "%v", err.Token.Err)
	} else {
		p.errLogger.Failf(
			p.tokenPos(err.Token), "Unexpected %v", _TokenToString(err.Token.Type))
	}
	return &ast.Unit{}
}

func (p *parser) on_unit(u *ast.Unit, decls []ast.AST) *ast.Unit {
	u.Decls = decls
	return u
}

func (p *parser) on_package(kw Token, n token.Token) *ast.Unit {
	return &ast.Unit{
		Pos:     p.tokenPos(kw),
		Package: n,
	}
}

func (p *parser) on_decl(decl ast.AST) ast.AST {
	return decl
}

func (p *parser) on_const_decl(kw Token, id Token, t *ast.TypeRef, _ Token, v *ast.ConstValue) *ast.ConstDecl {
	return &ast.ConstDecl{
		Pos:     p.tokenPos(kw),
		ID:      p.tokenToNitro(id),
		TypeRef: t,
		Value:   v,
	}
}

func (p *parser) on_const_value(v token.Token) *ast.ConstValue {
	return &ast.ConstValue{Expr: v.Str}
}

func (p *parser) on_import_decl(kw Token, a Token, i token.Token) *ast.ImportDecl {
	return &ast.ImportDecl{
		Pos:    p.tokenPos(kw),
		Alias:  p.tokenToNitro(a).Str,
		Import: i.Str,
	}
}

func (p *parser) on_struct_decl(kw, n, _ Token, fields []*ast.StructField, _ Token) *ast.StructDecl {
	return &ast.StructDecl{
		Pos:    p.tokenPos(kw),
		Name:   p.tokenToNitro(n).Str,
		Fields: fields,
	}
}

func (p *parser) on_struct_field(n Token, t *ast.TypeRef) *ast.StructField {
	return &ast.StructField{
		Pos:  p.tokenPos(n),
		Name: p.tokenToNitro(n).Str,
		Type: t,
	}
}

func (p *parser) on_type_decl(kw Token, n Token, gt *ast.GoType) *ast.TypeDecl {
	return &ast.TypeDecl{
		Pos:    p.tokenPos(kw),
		ID:     p.tokenToNitro(n),
		GoType: gt,
	}
}

func (p *parser) on_go_type(ref Token, gt *ast.GoType) *ast.GoType {
	gt.Ref = ref.Type == STAR
	return gt
}

func (p *parser) on_simple_go_type__full(pkg token.Token, _ Token, id Token) *ast.GoType {
	return &ast.GoType{
		Package: pkg,
		ID:      p.tokenToNitro(id),
	}
}

func (p *parser) on_simple_go_type(id Token) *ast.GoType {
	return &ast.GoType{
		ID: p.tokenToNitro(id),
	}
}

// funcRets is what the func_rets rule produces: the types that a function
// returns, and whether it returns any number of values ("...Any").
type funcRets struct {
	Types    []*ast.TypeRef
	Variadic bool
}

func (p *parser) on_func_decl(kw, n, _ Token, ps []*ast.FuncParam, _ Token, rets *funcRets) *ast.FuncDecl {
	d := &ast.FuncDecl{
		Pos:    p.tokenPos(kw),
		ID:     p.tokenToNitro(n),
		Params: ps,
	}
	if rets != nil {
		d.Rets = rets.Types
		d.VarRet = rets.Variadic
	}
	return d
}

func (p *parser) on_func_name(n Token) Token {
	return n
}

func (p *parser) on_func_param(n Token, vararg Token, t *ast.TypeRef, def *ast.FuncParam) *ast.FuncParam {
	fp := def
	if fp == nil {
		fp = &ast.FuncParam{}
	}

	fp.ID = p.tokenToNitro(n)
	fp.Type = t
	fp.VarArg = vararg.Type == ELLIPSIS

	return fp
}

func (p *parser) on_func_param_default(_ Token, v *ast.ConstValue) *ast.FuncParam {
	return &ast.FuncParam{
		DefaultValue: v,
	}
}

func (p *parser) on_func_rets__multi(_ Token, rets []*ast.TypeRef, _ Token) *funcRets {
	return &funcRets{Types: rets}
}

func (p *parser) on_func_rets__single(ret *ast.TypeRef) *funcRets {
	return &funcRets{Types: []*ast.TypeRef{ret}}
}

func (p *parser) on_func_rets__variadic(_ Token, ret *ast.TypeRef) *funcRets {
	return &funcRets{Types: []*ast.TypeRef{ret}, Variadic: true}
}

func (p *parser) on_type_ref(n Token, nilable Token) *ast.TypeRef {
	return &ast.TypeRef{
		ID:      p.tokenToNitro(n),
		Nilable: nilable.Type == QMARK,
	}
}

func (p *parser) tokenToNitro(at Token) token.Token {
	var err error

	t := token.Token{}
	switch at.Type {
	case STRING:
		s := string(at.Str)
		s = s[1 : len(s)-1] // remove quotes
		t.Type = token.String
		t.Str = s
		t.Str, err = expandEscapeSequences(s)
		if err != nil {
			p.errLogger.Failf(p.tokenPos(at), "Invalid string literal: %v", err)
		}

	case RSTRING:
		s := string(at.Str)
		s = s[1 : len(s)-1] // remove quotes
		t.Type = token.String
		t.Str = s

	default:
		t.Type = token.String
		t.Str = string(at.Str)
	}

	t.Pos = p.tokenPos(at)
	return t
}

func (p *parser) on_string(n Token) token.Token {
	return p.tokenToNitro(n)
}

var escapeSeqRegex = regexp.MustCompile(
	`\\x[A-Fa-f0-9]{2}|\\u[A-Fa-f0-9]{2}|\\U[A-Fa-f0-9]{4}|\\.`)

func expandEscapeSequences(s string) (string, error) {
	var err error
	s = escapeSeqRegex.ReplaceAllStringFunc(s, func(s string) string {
		switch s[1] {
		case 'n':
			return "\n"
		case 'r':
			return "\r"
		case 't':
			return "\t"
		case '"':
			return "\""
		case '\'':
			return "'"
		case '\\':
			return "\\"
		default:
			if err == nil {
				err = fmt.Errorf("invalid escape sequence %s", s)
			}
			return ""
		}
	})

	if err != nil {
		return "", err
	}

	return s, nil
}

func (p *parser) tokenPos(t Token) token.Pos {
	return newPos(p.file, t.Pos)
}

// newPos returns the position of pos in file.
func newPos(file *gotoken.File, pos gotoken.Pos) token.Pos {
	position := file.Position(pos)
	return token.Pos{
		Filename: position.Filename,
		Line:     position.Line,
		Col:      position.Column,
	}
}
