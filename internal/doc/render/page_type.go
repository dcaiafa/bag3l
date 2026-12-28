package render

import (
	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/model"
)

// pageTypeKind lays out the page of the type or the builtin value type t (section
// 7.3 of specs/doc_cli.md): "type KEY" and the signatures of its constructor,
// then the line type(v) is "..." when it has a typename, which is before
// DEPRECATED: and the summary, and then what every page has (pageSkeleton) with
// these sections between the doc and SEE ALSO: those that the page of a function
// has for its overloads (pageCallSections), and TAKEN BY. A type with no
// constructor has no signature and only the last. The level 2 headings of the
// doc of a builtin value type are labels, as Blocks makes them.
func pageTypeKind(p *pass, t lookup.Thing) []Line {
	e := t.Entity()
	lines := append([][]Span{{newSpan("type "+t.Key(), Bold)}}, pageSignatures(p, e)...)
	declaration := pageJoin(pageDeclaration(lines...), pageTypeName(e))
	return pageSkeleton(p, t, declaration, pageHeadOf(t), func() [][]Line {
		return append(pageCallSections(p, e), pageSection("TAKEN BY", pageTakenBy(p, e)))
	})
}

// pageTypeName returns the line type(v) is "..." of a type (section 7.3 of
// specs/doc_cli.md): its typename at pageIndent, plain and not Prose. A thing that
// has no typename has no line.
func pageTypeName(e *model.Entity) []Line {
	if e.TypeName == "" {
		return nil
	}
	return []Line{newLine(false, newSpan(spaces(pageIndent)+`type(v) is "`+e.TypeName+`"`, 0))}
}

// pageTakenBy returns the lines of the content of TAKEN BY, with no label (section
// 7.3 of specs/doc_cli.md): the functions of the taken_by of e grouped by package,
// one row for each. A row is the package, as the name that completes the key of its
// functions (builtins for global), padded to the longest of them plus pageMemberGap,
// then the names of its functions, unqualified and in the order of taken_by, with ", "
// between them, wrapped under themselves. The packages are in the order in which
// taken_by has them first, which is that of the model. An id that the index does not
// have is left out. The package and each function are links, and ", " is not.
func pageTakenBy(p *pass, e *model.Entity) []Line {
	var packages []string // The ids of the packages, in order.
	names := make(map[string][][]Span)
	for _, id := range e.TakenBy {
		f, found := p.index.Thing(id)
		if !found || f.Entity() == nil {
			continue
		}
		pkg := f.Entity().Package
		_, seen := names[pkg]
		if !seen {
			packages = append(packages, pkg)
		}
		name := newLinkSpan(f.Entity().Name, 0, &Link{ID: f.ID()})
		names[pkg] = append(names[pkg], []Span{name})
	}

	rows := make([]pageRow, 0, len(packages))
	for _, pkg := range packages {
		name := pkg
		if pkg == pageGlobalID {
			name = pageBuiltinsName
		}
		functions := pageJoinSpans(newSpan(", ", 0), names[pkg])
		rows = append(rows, pageRow{Name: name, Link: p.linkTo(pkg), Pieces: functions})
	}
	return pageRows(p, rows, pageIndent, pageMemberGap)
}
