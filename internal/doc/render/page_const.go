package render

import (
	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/model"
)

// pageConst lays out the page of the constant t (section 7.5 of specs/doc_cli.md):
// "const KEY Type", the type as section 6.5 says, and then what every page has
// (pageSkeleton). The value is not printed: docgen does not know it.
func pageConst(p *pass, t lookup.Thing) []Line {
	declaration := pageDeclaration("const " + t.Key() + pageTypeSuffix(p, t.Entity()))
	return pageSkeleton(p, t, declaration, pageHeadOf(t), nil)
}

// pageTypeSuffix returns the type of a constant or of a field as its declaration
// has it: a space and the type, by the rule of a signature (pageType, section 6.5 of
// specs/doc_cli.md). It is "" for an entity that has no type.
func pageTypeSuffix(p *pass, e *model.Entity) string {
	if e.Type == nil {
		return ""
	}
	return " " + pageType(p, e.Package, e.Type)
}
