package ast

import (
	"github.com/dcaiafa/bag3l/internal/stub/analysis"
	"github.com/dcaiafa/bag3l/internal/token"
)

// FuncDecl is a `func` declaration. Pos is the position of the keyword.
type FuncDecl struct {
	Doc    *Doc
	Pos    token.Pos
	ID     token.Token
	Params []*FuncParam
	Rets   []*TypeRef
	// VarRet is set for a function declared as returning "...T". Rets then
	// holds the one T, which must be Any.
	VarRet bool
}

func (d *FuncDecl) RunPass(ctx *Context, pass Pass) {
	RunPassChildren(ctx, d, d.Params, pass)
	RunPassChildren(ctx, d, d.Rets, pass)

	if pass == Check {
		sig := new(analysis.Signature)
		for i, paramAST := range d.Params {
			param := analysis.Param{
				Name: paramAST.ID.Str,
				Type: paramAST.Type.Type,
			}
			if paramAST.DefaultValue != nil {
				param.HasDefault = true
				param.DefaultExpr = paramAST.DefaultValue.Expr
			} else if len(sig.Params) > 0 && sig.Params[len(sig.Params)-1].HasDefault {
				ctx.Failf(token.Pos{}, "Only the last parameters are allowed to have default values")
				return
			}
			if paramAST.VarArg {
				if i != len(d.Params)-1 {
					ctx.Failf(token.Pos{}, "Only the last parameter can be vararg")
					return
				}
				param.VarArg = true
			}
			if param.Type.Nilable {
				if param.VarArg {
					ctx.Failf(token.Pos{}, "Vararg parameter %q cannot be nilable", param.Name)
					return
				}
				switch param.Type.Name {
				case "Str", "Int", "Float", "Bool":
					ctx.Failf(token.Pos{}, "Parameter %q of type %v cannot be nilable", param.Name, param.Type.Name)
					return
				}
			}
			sig.Params = append(sig.Params, param)
		}
		if d.VarRet {
			if len(d.Rets) != 1 || d.Rets[0].ID.Str != "Any" || d.Rets[0].Nilable {
				ctx.Failf(d.ID.Pos, "Function %q: a variadic return must be ...Any", d.ID.Str)
				return
			}
			sig.VarRet = true
		} else {
			for _, retAST := range d.Rets {
				sig.Rets = append(sig.Rets, retAST.Type)
			}
		}
		fun := &analysis.Func{
			Name:       d.ID.Str,
			Signatures: []*analysis.Signature{sig},
		}
		err := ctx.Analysis.AddFunc(fun)
		if err != nil {
			ctx.Failf(token.Pos{}, "%v", err)
			return
		}
	}
}
