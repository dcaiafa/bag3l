package ast

type GoType struct {
	Ref     bool
	Package Token
	ID      Token
}

func (t *GoType) RunPass(ctx *Context, pass Pass) {}
