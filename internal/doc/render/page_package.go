package render

import (
	"slices"
	"strings"

	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/model"
)

// pageBuiltinsName is what a page calls the package global, whose members a program
// uses with no package: "builtins", in the declaration of its page and among the
// packages of TAKEN BY (sections 7.2 and 7.3 of specs/doc_cli.md).
const pageBuiltinsName = "builtins"

// pagePackage lays out the page of the package t (section 7.2 of specs/doc_cli.md).
// The declaration is the import that a program writes, import "str", and for global
// builtins (no import needed). What follows is that of every page (pageSkeleton) with
// the members between the doc and SEE ALSO: CONSTANTS, TYPES (the types and the
// structs) and FUNCTIONS, each by name. The names are unqualified, in one column
// across the three sections, padded to the longest of all plus pageMemberGap, and
// the summary of each member is wrapped under itself and never cut. A function with
// several overloads is one row. The name of a member is a link to it. The TYPES of
// global have the builtin value types too, which belong to no package.
func pagePackage(p *pass, t lookup.Thing) []Line {
	pkg := t.Package()
	declaration := `import "` + pkg.ID + `"`
	if pkg.ID == pageGlobalID {
		declaration = pageBuiltinsName + " (no import needed)"
	}
	return pageSkeleton(p, t, pageDeclaration([]Span{newSpan(declaration, Bold)}), pageHeadOf(t), func() [][]Line {
		consts, types, funcs := pageMemberRows(p, pkg)
		names := pageNamesWidth(consts, types, funcs)
		return [][]Line{
			pageSection("CONSTANTS", pageRowsAligned(p, consts, pageIndent, pageMemberGap, names)),
			pageSection("TYPES", pageRowsAligned(p, types, pageIndent, pageMemberGap, names)),
			pageSection("FUNCTIONS", pageRowsAligned(p, funcs, pageIndent, pageMemberGap, names)),
		}
	})
}

// pageMemberRows returns the rows of the members of the package pkg, by kind
// (section 7.2 of specs/doc_cli.md): the constants, the types and structs, and the
// functions, each by name. A row is the name of the member, unqualified, which is
// a link to it, and its summary. An id of the members that the index does not have
// is left out, and so is a member of another kind, which a package does not have: a
// field is listed by its struct. A builtin value type is a member of no package, and
// is among the types of global: a program names both without an import.
func pageMemberRows(p *pass, pkg *model.Package) (consts, types, funcs []pageRow) {
	for _, id := range pkg.Members {
		member, found := p.index.Thing(id)
		if !found || member.Entity() == nil {
			continue
		}
		row := pageRow{Name: member.Entity().Name, Link: &Link{ID: member.ID()}, Text: pageSummary(member)}
		switch member.Kind() {
		case lookup.KindConst:
			consts = append(consts, row)
		case lookup.KindType, lookup.KindStruct:
			types = append(types, row)
		case lookup.KindFunc:
			funcs = append(funcs, row)
		}
	}
	if pkg.ID == pageGlobalID {
		for _, t := range p.index.Things() {
			if t.Kind() == lookup.KindBuiltinType {
				types = append(types, pageRow{Name: t.Key(), Link: &Link{ID: t.ID()}, Text: pageSummary(t)})
			}
		}
	}
	slices.SortStableFunc(consts, pageByName)
	slices.SortStableFunc(types, pageByName)
	slices.SortStableFunc(funcs, pageByName)
	return consts, types, funcs
}

// pageByName orders rows by their names, byte by byte, as the ids of the model are.
func pageByName(a, b pageRow) int {
	return strings.Compare(a.Name, b.Name)
}
