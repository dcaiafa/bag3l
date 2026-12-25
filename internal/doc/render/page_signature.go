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
// specs/doc_cli.md), in spans of style, in which each type that is a thing is a
// link (pageType). It is made from the params and the returns of o, not from its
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
func pageSignature(p *pass, f *model.Entity, o *model.Overload, style Style) []Span {
	name := f.Name
	prefix := pageProgramName(f.Package)
	if prefix != "" {
		name = prefix + "." + name
	}

	params := make([][]Span, 0, len(o.Params))
	for _, param := range o.Params {
		if param != nil {
			params = append(params, pageSigParam(p, f.Package, param, style))
		}
	}
	comma := newSpan(", ", style)
	spans := []Span{newSpan(name+"(", style)}
	spans = append(spans, pageJoinSpans(comma, params)...)
	spans = append(spans, newSpan(")", style))

	returns := pageSigReturns(p, f.Package, o.Returns, style)
	switch {
	case len(returns) == 0:
	case o.VariadicReturn:
		spans = append(spans, newSpan(" ...", style))
		spans = append(spans, returns[0]...)
	case len(returns) == 1:
		spans = append(spans, newSpan(" ", style))
		spans = append(spans, returns[0]...)
	default:
		spans = append(spans, newSpan(" (", style))
		spans = append(spans, pageJoinSpans(comma, returns)...)
		spans = append(spans, newSpan(")", style))
	}
	return spans
}

// pageSigParam returns a parameter as a signature has it (section 6.5 of
// specs/doc_cli.md), in spans of style: its name, its type, which is a link as
// pageType says, and its default. own is the id of the package of the function.
func pageSigParam(p *pass, own string, param *model.Param, style Style) []Span {
	name := param.Name + " "
	if param.Variadic {
		name += "..."
	}
	spans := []Span{newSpan(name, style)}
	spans = append(spans, pageType(p, own, param.Type, style)...)
	switch {
	case param.Default != nil:
		spans = append(spans, newSpan(" = "+*param.Default, style))
	case len(param.DefaultDoc) > 0:
		spans = append(spans, newSpan(" = …", style))
	}
	return spans
}

// pageSigReturns returns the types of the returns of an overload as a signature
// has them (section 6.5 of specs/doc_cli.md), the spans of each in style, as
// pageType makes them. own is the id of the package of the function.
func pageSigReturns(p *pass, own string, returns []*model.TypeRef, style Style) [][]Span {
	var out [][]Span
	for _, ref := range returns {
		if ref != nil {
			out = append(out, pageType(p, own, ref, style))
		}
	}
	return out
}

// pageType returns the type ref as a signature writes it (section 6.5 of
// specs/doc_cli.md), and the same for the type of a constant or of a field, in
// spans of style. own is the id of the package of the thing that has the type:
//
//   - A type of that package is unqualified (File in file.read_all).
//   - Any other is its shortest key: qualified for a type of another package
//     (time.Duration), bare for a builtin value type (Str) and for a type of
//     global (Iterator).
//   - An id that the index does not have is printed as it is: a builtin value type
//     is an entity only when it has a page in docs/types, which the build does not
//     require.
//
// The name is a link to the type when the index has it. "?" follows the name when
// the type is nullable, and is not of the link.
func pageType(p *pass, own string, ref *model.TypeRef, style Style) []Span {
	if ref == nil {
		return nil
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
	spans := []Span{newLinkSpan(name, style, p.linkTo(ref.Type))}
	if ref.Nullable {
		spans = append(spans, newSpan("?", style))
	}
	return spans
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
