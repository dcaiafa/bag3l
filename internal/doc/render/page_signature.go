package render

import (
	"strings"

	"github.com/dcaiafa/bag3l/internal/doc/model"
)

// pageGlobalID is the id of the package of the builtins: a program names them
// with no package (section 6.5 of specs/doc_cli.md).
const pageGlobalID = "global"

// pageSignature returns the signature of the overload o of the function f, the
// line that a page prints as a declaration and that OVERLOADS lists (section 6.5 of
// specs/doc_cli.md). It is made from the params and the returns of o, not from its
// Signature, which has no defaults, so that the line pastes into a program:
//
//   - The function has the name that a program gives its package, the last
//     element of the id (json.encode for encoding/json.encode), and none when it
//     is a builtin of global (print). The line is a declaration, not a key.
//   - A type is printed by pageType.
//   - "?" follows a nullable type and "..." comes before a variadic one: iter
//     Iter?, args ...Any.
//   - A default that is derived is written after the type, as it is in the model:
//     n Int = -1. A default that the doc says in prose is "= …": convert Bool = …
//   - The returns follow, as the Signature of the model has them: one type as it
//     is, several in brackets (Str, Str, Bool), and a variadic return after "...".
//
// A signature is never wrapped.
func pageSignature(p *pass, f *model.Entity, o *model.Overload) string {
	var b strings.Builder
	prefix := pageProgramName(f.Package)
	if prefix != "" {
		b.WriteString(prefix)
		b.WriteByte('.')
	}
	b.WriteString(f.Name)

	params := make([]string, 0, len(o.Params))
	for _, param := range o.Params {
		if param != nil {
			params = append(params, pageSigParam(p, f.Package, param))
		}
	}
	b.WriteByte('(')
	b.WriteString(strings.Join(params, ", "))
	b.WriteByte(')')

	returns := pageSigReturns(p, f.Package, o.Returns)
	switch {
	case len(returns) == 0:
	case o.VariadicReturn:
		b.WriteString(" ..." + returns[0])
	case len(returns) == 1:
		b.WriteString(" " + returns[0])
	default:
		b.WriteString(" (" + strings.Join(returns, ", ") + ")")
	}
	return b.String()
}

// pageSigParam returns a parameter as a signature has it (section 6.5 of
// specs/doc_cli.md): its name, its type, and its default. own is the id of the
// package of the function.
func pageSigParam(p *pass, own string, param *model.Param) string {
	text := param.Name + " "
	if param.Variadic {
		text += "..."
	}
	text += pageType(p, own, param.Type)
	switch {
	case param.Default != nil:
		text += " = " + *param.Default
	case len(param.DefaultDoc) > 0:
		text += " = …"
	}
	return text
}

// pageSigReturns returns the types of the returns of an overload as a signature
// has them (section 6.5 of specs/doc_cli.md). own is the id of the package of the
// function.
func pageSigReturns(p *pass, own string, returns []*model.TypeRef) []string {
	var out []string
	for _, ref := range returns {
		if ref != nil {
			out = append(out, pageType(p, own, ref))
		}
	}
	return out
}

// pageType returns the type ref as a signature writes it (section 6.5 of
// specs/doc_cli.md), and the same for the type of a constant or of a field. own is
// the id of the package of the thing that has the type:
//
//   - A type of that package is unqualified (File in file.read_all).
//   - Any other is its shortest key: qualified for a type of another package
//     (time.Duration), bare for a builtin value type (Str) and for a type of
//     global (Iterator).
//   - An id that the index does not have is printed as it is: a builtin value type
//     is an entity only when it has a page in docs/types, which the build does not
//     require.
//
// "?" follows the type when it is nullable.
func pageType(p *pass, own string, ref *model.TypeRef) string {
	if ref == nil {
		return ""
	}
	name := ref.Type
	thing, found := p.index.Thing(ref.Type)
	if found {
		name = thing.Key()
		e := thing.Entity()
		if e != nil && own != "" && e.Package == own {
			name = e.Name
		}
	}
	if ref.Nullable {
		name += "?"
	}
	return name
}

// pageProgramName returns the name that a program gives the package with the id
// (section 6.5 of specs/doc_cli.md): its last element, "json" for "encoding/json".
// It is "" for the package of the builtins and for no package.
func pageProgramName(id string) string {
	if id == pageGlobalID {
		return ""
	}
	return id[strings.LastIndex(id, "/")+1:]
}
