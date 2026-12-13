package render

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/model"
)

// pageReturnsLabel is what the return doc of an overload follows under
// OVERLOADS.
const pageReturnsLabel = "Returns: "

// pageFunc lays out the page of the function t (section 7.1 of specs/doc_cli.md).
// The declaration is a signature for each overload, in source order, and what
// follows is that of every page (pageSkeleton) with these sections between the doc
// and SEE ALSO:
//
//   - PARAMETERS: each parameter once, as pageSplitDocs says;
//   - RETURNS: the return doc, when the overloads that have one agree;
//   - ERRORS: each error type, then when it is raised;
//   - OVERLOADS: each overload that has something of its own to say, as
//     pageOverloads says.
//
// The short reference sections come before the overloads, whose notes can be
// long and have examples.
func pageFunc(p *pass, t lookup.Thing) []Line {
	f := t.Entity()

	var signatures []string
	for _, o := range f.Overloads {
		if o != nil {
			signatures = append(signatures, pageSignature(p, f, o))
		}
	}
	if len(signatures) == 0 {
		signatures = []string{t.ID()} // A function has an overload, so this is a model that is not valid.
	}

	return pageSkeleton(p, t, pageDeclaration(signatures...), pageHeadOf(t), func() [][]Line {
		docs := pageSplitDocs(f.Overloads)

		// The prose is laid out in the order of the page, which is the order of its
		// targets.
		parameters := pageSection("PARAMETERS", pageRows(p, pageParamRows(docs.Params), pageIndent, pageParamGap))
		var returns []Line
		if len(docs.Return) > 0 {
			returns = pageSection("RETURNS", p.Blocks([]*model.Block{pagePara(docs.Return...)}, pageIndent))
		}
		errorRows := make([]pageRow, 0, len(f.Errors))
		for _, e := range f.Errors {
			if e != nil {
				errorRows = append(errorRows, pageRow{Name: e.Type, Text: e.Doc})
			}
		}
		errs := pageSection("ERRORS", pageRows(p, errorRows, pageIndent, pageKeyGap))
		overloads := pageSection("OVERLOADS", pageOverloads(p, f, docs))
		return [][]Line{parameters, returns, errs, overloads}
	})
}

// pageParamDoc is what the doc of a function says of one parameter (step 4 of
// section 7.1 of specs/doc_cli.md): its doc, and the prose of its default.
type pageParamDoc struct {
	Name       string
	Doc        []*model.Inline
	DefaultDoc []*model.Inline
}

// Empty reports whether d says nothing: a parameter that has neither a doc nor a
// default in prose is not listed (step 4 of section 7.1 of specs/doc_cli.md).
func (d pageParamDoc) Empty() bool {
	return len(d.Doc) == 0 && len(d.DefaultDoc) == 0
}

// Key returns what two docs are compared by: their JSON. The Pos of an inline is
// not in it, and differs between two tags that say the same thing.
func (d pageParamDoc) Key() string {
	return pageKey(d.Doc) + "\x00" + pageKey(d.DefaultDoc)
}

// pageOwnDocs is what steps 4 and 5 of section 7.1 of specs/doc_cli.md left to one
// overload: the docs of the parameters that the overloads do not say alike, in the
// order of the parameters of the overload, and its return doc when the overloads
// do not say it alike.
type pageOwnDocs struct {
	Params []pageParamDoc
	Return []*model.Inline
}

// pageDocs says where the docs of the parameters and the returns of the overloads
// of a function are listed (steps 4, 5 and 7 of section 7.1 of specs/doc_cli.md).
type pageDocs struct {
	// Params are the parameters listed under PARAMETERS, each once and in the order
	// in which they first appear: those that have a doc or a default in prose, and
	// that every overload that has them says alike.
	Params []pageParamDoc

	// Return is listed under RETURNS: the return doc that every overload that has
	// one has, when they are the same. None when no overload has one, and when they
	// differ.
	Return []*model.Inline

	// Own has an element for each overload, in order: what is left to it under
	// OVERLOADS.
	Own []pageOwnDocs
}

// pageSplitDocs decides where the docs of overloads go. Two docs are the same when
// they encode to the same JSON, and an overload that has no such parameter, or no
// return doc, does not count:
//
//   - A parameter that has a doc or a default in prose is listed once, in Params,
//     when it is the same in every overload that has the parameter. Otherwise it
//     is left to the overloads: each has its own, in Own, and none is listed
//     under PARAMETERS. A parameter that has neither anywhere is not listed.
//   - A return doc is listed once, in Return, when every overload that has one has
//     the same. Otherwise each overload has its own, in Own.
//
// The docs that the result holds are the model's, and are not changed.
func pageSplitDocs(overloads []*model.Overload) pageDocs {
	docs := pageDocs{Own: make([]pageOwnDocs, len(overloads))}

	// What each parameter says in the first overload that has it, and whether the
	// others say the same.
	type seen struct {
		first pageParamDoc
		key   string // first.Key().
		same  bool
	}
	byName := make(map[string]*seen)
	var names []string
	for _, o := range overloads {
		if o == nil {
			continue
		}
		for _, param := range o.Params {
			if param == nil {
				continue
			}
			d := pageParamDoc{Name: param.Name, Doc: param.Doc, DefaultDoc: param.DefaultDoc}
			s, ok := byName[d.Name]
			if !ok {
				byName[d.Name] = &seen{first: d, key: d.Key(), same: true}
				names = append(names, d.Name)
				continue
			}
			s.same = s.same && s.key == d.Key()
		}
	}
	for _, name := range names {
		s := byName[name]
		if s.same && !s.first.Empty() {
			docs.Params = append(docs.Params, s.first)
		}
	}
	for i, o := range overloads {
		if o == nil {
			continue
		}
		for _, param := range o.Params {
			if param == nil || byName[param.Name].same {
				continue
			}
			d := pageParamDoc{Name: param.Name, Doc: param.Doc, DefaultDoc: param.DefaultDoc}
			if !d.Empty() {
				docs.Own[i].Params = append(docs.Own[i].Params, d)
			}
		}
	}

	var first []*model.Inline
	var firstKey string
	same := true
	for _, o := range overloads {
		if o == nil || len(o.Return) == 0 {
			continue
		}
		if first == nil {
			first, firstKey = o.Return, pageKey(o.Return)
			continue
		}
		same = same && firstKey == pageKey(o.Return)
	}
	if same {
		docs.Return = first
		return docs
	}
	for i, o := range overloads {
		if o != nil {
			docs.Own[i].Return = o.Return
		}
	}
	return docs
}

// pageKey returns the JSON of inlines, which is what two docs are the same by
// (pageSplitDocs, step 4 of section 7.1 of specs/doc_cli.md): "" for no inline.
// Inlines that cannot be encoded, which only a model that is not valid has, are
// the same as no other, so that nothing that they say is lost.
func pageKey(inlines []*model.Inline) string {
	if len(inlines) == 0 {
		return ""
	}
	b, err := json.Marshal(inlines)
	if err != nil {
		return fmt.Sprintf("!%p", inlines)
	}
	return string(b)
}

// pageParamRows returns the rows of the docs of parameters, as PARAMETERS has them
// (step 4 of section 7.1 of specs/doc_cli.md): the text of a row is the doc, then
// "Default: " and the prose of the default in the same paragraph.
func pageParamRows(docs []pageParamDoc) []pageRow {
	rows := make([]pageRow, 0, len(docs))
	for _, d := range docs {
		text := slices.Clone(d.Doc) // The model's doc is not appended to.
		if len(d.DefaultDoc) > 0 {
			text = append(text, pageText(" Default: "))
			text = append(text, d.DefaultDoc...)
		}
		rows = append(rows, pageRow{Name: d.Name, Text: text})
	}
	return rows
}

// pageOverloads returns the lines of the content of OVERLOADS, with no label
// (step 7 of section 7.1 of specs/doc_cli.md): each overload that has a note, or
// a parameter or return doc that PARAMETERS and RETURNS left to it, in source
// order. An overload that has none is not repeated there.
//
// An entry is the signature at pageIndent (plain: it is listed, not the
// declaration of the page), then, at pageOverloadIndent and a blank line apart,
// its note, its own parameter docs laid out as PARAMETERS has them, and its own
// return doc after "Returns: ", in the same paragraph. The prose is laid out in
// the order of the page: the notes are the last to give their targets.
func pageOverloads(p *pass, f *model.Entity, docs pageDocs) []Line {
	var entries [][]Line
	for i, o := range f.Overloads {
		if o == nil {
			continue
		}
		own := docs.Own[i]
		note := p.Blocks(o.Note, pageOverloadIndent)
		params := pageRows(p, pageParamRows(own.Params), pageOverloadIndent, pageParamGap)
		var returns []Line
		if len(own.Return) > 0 {
			text := slices.Concat([]*model.Inline{pageText(pageReturnsLabel)}, own.Return)
			returns = p.Blocks([]*model.Block{pagePara(text...)}, pageOverloadIndent)
		}

		content := pageJoin(note, params, returns)
		if len(content) == 0 {
			continue
		}
		signature := newLine(false, newSpan(spaces(pageIndent)+pageSignature(p, f, o), 0))
		entries = append(entries, pageJoin([]Line{signature}, content))
	}
	return pageJoin(entries...)
}
