package render

import (
	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/model"
)

// pageConst lays out the page of the constant t (section 7.5 of specs/doc_cli.md):
// "const KEY Type", the type as section 6.5 says, and then what every page has
// (pageSkeleton). The value is not printed: docgen does not know it.
func pageConst(p *pass, t lookup.Thing) []Line {
	name := []Span{newSpan("const "+t.Key(), Bold)}
	declaration := pageDeclaration(append(name, pageTypeSuffix(p, t.Entity(), Bold)...))
	return pageSkeleton(p, t, declaration, pageHeadOf(t), nil)
}

// pageTypeSuffix returns the type of a constant or of a field as its declaration
// has it, in spans of style: a space and the type, by the rule of a signature, the
// link included (pageType, section 6.5 of specs/doc_cli.md). There is no span for
// an entity that has no type.
func pageTypeSuffix(p *pass, e *model.Entity, style Style) []Span {
	if e.Type == nil {
		return nil
	}
	return append([]Span{newSpan(" ", style)}, pageType(p, e.Package, e.Type, style)...)
}
