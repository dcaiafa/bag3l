package ast

type FuncParam struct {
	ID           Token
	Type         *TypeRef
	DefaultValue *ConstValue
	VarArg       bool
}

func (p *FuncParam) RunPass(ctx *Context, pass Pass) {
	ctx.RunPassChild(p, p.Type, pass)
	if p.DefaultValue != nil {
		ctx.RunPassChild(p, p.DefaultValue, pass)
	}
}
