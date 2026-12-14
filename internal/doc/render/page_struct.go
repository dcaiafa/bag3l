package render

import (
	"slices"
	"strings"

	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/model"
)

// pageFieldIndent is where the doc of a field starts under FIELDS: 4 columns in
// from its name and type, which are at pageIndent (section 7.4 of specs/doc_cli.md).
const pageFieldIndent = 2 * pageIndent

// pageStruct lays out the page of the struct t (section 7.4 of specs/doc_cli.md):
// "struct KEY", then what every page has (pageSkeleton) with FIELDS and USED BY
// between the doc and SEE ALSO.
//
// The docs of the fields are laid out with the pass of the page, before SEE ALSO,
// so that a link in one of them is a link of the page of the struct: its target is
// under the SEE ALSO of the struct.
func pageStruct(p *pass, t lookup.Thing) []Line {
	return pageSkeleton(p, t, pageDeclaration("struct "+t.Key()), pageHeadOf(t), func() [][]Line {
		fields := pageSection("FIELDS", pageFields(p, t.Entity()))
		return [][]Line{fields, pageSection("USED BY", pageUsedBy(p, t))}
	})
}

// pageFields returns the lines of the content of FIELDS, with no label (section 7.4
// of specs/doc_cli.md): the fields of the struct e in the order of its fields, a
// blank line between two. A field is its name and its type at pageIndent, plain
// (the type as section 6.5 says), then at pageFieldIndent what the page of the
// field has between its declaration and Field of: DEPRECATED:, the summary and the
// doc. An id that the index does not have is left out.
func pageFields(p *pass, e *model.Entity) []Line {
	var entries [][]Line
	for _, id := range e.Fields {
		field, found := p.index.Thing(id)
		if !found || field.Entity() == nil {
			continue
		}
		declaration := newLine(false, newSpan(spaces(pageIndent)+field.Entity().Name+pageTypeSuffix(p, field.Entity()), 0))
		entry := append([]Line{declaration}, pageBody(p, pageHeadOf(field), pageFieldIndent)...)
		entries = append(entries, entry)
	}
	return pageJoin(entries...)
}

// pageUsedBy returns the lines of the content of USED BY, with no label (section 7.4
// of specs/doc_cli.md): the shortest key of each function that has a parameter of the
// type of the struct t, at pageIndent and in the order of the model. The overloads
// of every function are scanned, so a function is listed once, whatever the number
// of the overloads that take the struct, and whichever parameter it is.
func pageUsedBy(p *pass, t lookup.Thing) []Line {
	var lines []Line
	for _, f := range p.index.Things() {
		if f.Kind() == lookup.KindFunc && pageTakes(f.Entity(), t.ID()) {
			lines = append(lines, newLine(false, newSpan(spaces(pageIndent)+f.Key(), 0)))
		}
	}
	return lines
}

// pageTakes reports whether an overload of the function f has a parameter of the
// type with the id.
func pageTakes(f *model.Entity, id string) bool {
	return slices.ContainsFunc(f.Overloads, func(o *model.Overload) bool {
		return o != nil && slices.ContainsFunc(o.Params, func(param *model.Param) bool {
			return param != nil && param.Type != nil && param.Type.Type == id
		})
	})
}

// pageField lays out the page of the field t of a struct (section 7.4 of
// specs/doc_cli.md): its key and its type as the declaration, "KEY Type", then what
// every page has (pageSkeleton), with "Field of KEY." between the doc and SEE ALSO,
// where the second KEY is that of the struct.
func pageField(p *pass, t lookup.Thing) []Line {
	e := t.Entity()
	declaration := pageDeclaration(t.Key() + pageTypeSuffix(p, e))
	return pageSkeleton(p, t, declaration, pageHeadOf(t), func() [][]Line {
		owner := pagePara(pageText("Field of " + pageOwnerKey(p, e) + "."))
		return [][]Line{p.Blocks([]*model.Block{owner}, pageIndent)}
	})
}

// pageOwnerKey returns the shortest key of the struct that the field e belongs to.
// The id of a field is that of its struct and its name ("str.LinesOptions.max_line_size"),
// so that is the struct's. It is that id, as it is, when the index does not have it.
func pageOwnerKey(p *pass, e *model.Entity) string {
	id := strings.TrimSuffix(e.ID, "."+e.Name)
	owner, found := p.index.Thing(id)
	if !found {
		return id
	}
	return owner.Key()
}
