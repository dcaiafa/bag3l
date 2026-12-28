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
	declaration := pageDeclaration([]Span{newSpan("struct "+t.Key(), Bold)})
	return pageSkeleton(p, t, declaration, pageHeadOf(t), func() [][]Line {
		fields := pageSection("FIELDS", pageFields(p, t.Entity()))
		return [][]Line{fields, pageSection("USED BY", pageUsedBy(p, t))}
	})
}

// pageFields returns the lines of the content of FIELDS, with no label (section 7.4
// of specs/doc_cli.md): the fields of the struct e in the order of its fields, a
// blank line between two. A field is its name and its type at pageIndent, in no
// style (the type as section 6.5 says): the name is a link to the field, and the
// type to the type. Then at pageFieldIndent comes what the page of the field has
// between its declaration and Field of: DEPRECATED:, the summary and the doc. An
// id that the index does not have is left out.
func pageFields(p *pass, e *model.Entity) []Line {
	var entries [][]Line
	for _, id := range e.Fields {
		field, found := p.index.Thing(id)
		if !found || field.Entity() == nil {
			continue
		}
		name := []Span{
			newSpan(spaces(pageIndent), 0),
			newLinkSpan(field.Entity().Name, 0, &Link{ID: field.ID()}),
		}
		declaration := newLine(false, append(name, pageTypeSuffix(p, field.Entity(), 0)...)...)
		entry := append([]Line{declaration}, pageBody(p, pageHeadOf(field), pageFieldIndent)...)
		entries = append(entries, entry)
	}
	return pageJoin(entries...)
}

// pageUsedBy returns the lines of the content of USED BY, with no label (section 7.4
// of specs/doc_cli.md): the shortest key of each function that has a parameter of the
// type of the struct t, and of each type whose constructor has one, at pageIndent
// and in the order of the model, each a link to its thing. All the overloads of
// each are scanned, so it is listed once, whatever the number of the overloads
// that take the struct, and whichever parameter it is.
func pageUsedBy(p *pass, t lookup.Thing) []Line {
	var lines []Line
	for _, f := range p.index.Things() {
		e := f.Entity()
		if e != nil && pageTakes(e, t.ID()) {
			key := newLinkSpan(f.Key(), 0, &Link{ID: f.ID()})
			lines = append(lines, newLine(false, newSpan(spaces(pageIndent), 0), key))
		}
	}
	return lines
}

// pageTakes reports whether an overload of f, a function or a type with a
// constructor, has a parameter of the type with the id.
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
// where the second KEY is that of the struct, and is a link to it.
func pageField(p *pass, t lookup.Thing) []Line {
	e := t.Entity()
	name := []Span{newSpan(t.Key(), Bold)}
	declaration := pageDeclaration(append(name, pageTypeSuffix(p, e, Bold)...))
	return pageSkeleton(p, t, declaration, pageHeadOf(t), func() [][]Line {
		return [][]Line{pageFieldOwner(p, e)}
	})
}

// pageFieldOwner returns the paragraph "Field of KEY." of the field e, at
// pageIndent. It is laid out from spans, and not from inlines, since a link of
// inlines is underlined and its target is listed under SEE ALSO.
func pageFieldOwner(p *pass, e *model.Entity) []Line {
	key, link := pageOwnerKey(p, e)
	words := splitWords([]Span{newSpan("Field of ", 0), newLinkSpan(key, 0, link), newSpan(".", 0)})
	lines := wrap(words, pageIndent, pageIndent, p.width)
	lines[0] = prefixLine(lines[0], newSpan(spaces(pageIndent), 0))
	return lines
}

// pageOwnerKey returns the shortest key of the struct that the field e belongs to,
// and a link to the struct. The id of a field is that of its struct and its name
// ("str.LinesOptions.max_line_size"), so that is the struct's. When the index does
// not have it, it is that id, as it is, and there is no link.
func pageOwnerKey(p *pass, e *model.Entity) (string, *Link) {
	id := strings.TrimSuffix(e.ID, "."+e.Name)
	owner, found := p.index.Thing(id)
	if !found {
		return id, nil
	}
	return owner.Key(), p.linkTo(id)
}
