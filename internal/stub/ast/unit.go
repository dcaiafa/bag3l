package ast

import "github.com/dcaiafa/bag3l/internal/token"

// Unit is a whole `.stubgen` file. Pos is the position of the `package`
// keyword, and Doc is the doc comment of the package declaration.
type Unit struct {
	Doc     *Doc
	Pos     token.Pos
	Package Token
	Decls   ASTs
}

func (u *Unit) RunPass(ctx *Context, pass Pass) {
	if pass == Check {
		ctx.Analysis.SetPackage(u.Package.Str)
		u.declareTypes(ctx)
	}

	ctx.RunPassChild(u, u.Decls, pass)

	if pass == Check {
		u.checkTypes(ctx)
	}
}

// declareTypes declares the types of the `type` declarations before anything
// else is checked, so that a declaration can name a type that comes after it,
// as a constructor can.
func (u *Unit) declareTypes(ctx *Context) {
	for _, decl := range u.Decls {
		typeDecl, ok := decl.(*TypeDecl)
		if ok {
			typeDecl.Declare(ctx)
		}
	}
}

// checkTypes checks what only the whole file tells about the types: that no
// constant has the name of a `type`, and that every overload of a constructor
// returns its type.
func (u *Unit) checkTypes(ctx *Context) {
	typeNames := make(map[string]bool)
	for _, decl := range u.Decls {
		typeDecl, ok := decl.(*TypeDecl)
		if ok {
			typeNames[typeDecl.ID.Str] = true
		}
	}

	for _, decl := range u.Decls {
		switch d := decl.(type) {
		case *ConstDecl:
			if typeNames[d.ID.Str] {
				ctx.Failf(d.ID.Pos, "%q is declared as a type and as a constant", d.ID.Str)
			}

		case *FuncDecl:
			name := d.ID.Str
			if ctx.Analysis.IsConstructor(name) && !returnsOnly(d, name) {
				ctx.Failf(d.ID.Pos,
					"Function %q: a constructor must return %s, and nothing else",
					name, name)
			}
		}
	}
}

// returnsOnly reports whether d returns one value, of the type called name,
// which is never nil.
func returnsOnly(d *FuncDecl, name string) bool {
	return len(d.Rets) == 1 && d.Rets[0].ID.Str == name && !d.Rets[0].Nilable
}
