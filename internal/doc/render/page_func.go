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
//   - RETURNS: the return doc that the overloads share, as pageSplitDocs says;
//   - ERRORS: each error type, a link when it is a thing, then when it is raised;
//   - OVERLOADS: each overload that has something of its own to say, as
//     pageOverloads says.
//
// The short reference sections come before the overloads, whose notes can be
// long and have examples.
func pageFunc(p *pass, t lookup.Thing) []Line {
	f := t.Entity()

	signatures := pageSignatures(p, f)
	if len(signatures) == 0 {
		// A function has an overload, so this is a model that is not valid.
		signatures = [][]Span{{newSpan(t.ID(), Bold)}}
	}

	return pageSkeleton(p, t, pageDeclaration(signatures...), pageHeadOf(t), func() [][]Line {
		return pageCallSections(p, f)
	})
}

// pageSignatures returns the signature of each overload of f, in order, as the
// declaration of a page has it. f is a function, or a type, whose overloads are
// those of its constructor.
func pageSignatures(p *pass, f *model.Entity) [][]Span {
	var signatures [][]Span
	for _, o := range f.Overloads {
		if o != nil {
			signatures = append(signatures, pageSignature(p, f, o, Bold))
		}
	}
	return signatures
}

// pageCallSections returns what the page of f says about calling it, the
// sections PARAMETERS, RETURNS, ERRORS and OVERLOADS in that order. A section
// that has nothing in it is nil, so a thing with no overload and no error has
// none. It lays out their prose, so it has to be called in the order of the
// page.
func pageCallSections(p *pass, f *model.Entity) [][]Line {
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
			errorRows = append(errorRows, pageRow{Name: e.Type, Link: p.linkTo(e.Type), Text: e.Doc})
		}
	}
	errs := pageSection("ERRORS", pageRows(p, errorRows, pageIndent, pageKeyGap))
	overloads := pageSection("OVERLOADS", pageOverloads(p, f, docs))
	return [][]Line{parameters, returns, errs, overloads}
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
// overload: the docs of its parameters that are not the ones that PARAMETERS
// lists, in the order of the parameters of the overload, and its return doc when
// it is not the one that RETURNS lists.
type pageOwnDocs struct {
	Params []pageParamDoc
	Return []*model.Inline
}

// pageDocs says where the docs of the parameters and the returns of the overloads
// of a function are listed (steps 4, 5 and 7 of section 7.1 of specs/doc_cli.md).
type pageDocs struct {
	// Params are the parameters listed under PARAMETERS, each once and in the order
	// in which they first appear: those whose shared doc (pageSplitDocs) has a doc
	// or a default in prose.
	Params []pageParamDoc

	// Return is listed under RETURNS: the shared return doc of the overloads. None
	// when they have no shared one, and when the shared one is no doc.
	Return []*model.Inline

	// Own has an element for each overload, in order: what is left to it under
	// OVERLOADS.
	Own []pageOwnDocs
}

// pageSplitDocs decides where the docs of overloads go. The model does not say
// which doc is the function's and which one a note gave in its place, so the
// shared doc of a parameter is the one that more overloads give than give any
// other, among the overloads that have the parameter; of a return, among all the
// overloads. Two docs are the same when they encode to the same JSON, and no doc
// is a doc like another, so that what one note alone says is not shared. When no
// doc is given by more overloads than every other, none is shared.
//
//   - A parameter is listed once, in Params, with its shared doc, when that one
//     has a doc or a default in prose. An overload that says something else of
//     the parameter has its own, in Own; an overload that says the shared doc is
//     not repeated.
//   - A return doc is listed once, in Return, when it is the shared one. An
//     overload that has another has its own, in Own.
//
// The docs that the result holds are the model's, and are not changed.
func pageSplitDocs(overloads []*model.Overload) pageDocs {
	docs := pageDocs{Own: make([]pageOwnDocs, len(overloads))}

	// What each parameter says in each overload that has it, in the order of the
	// overloads.
	said := make(map[string][]pageParamDoc)
	var names []string
	for _, o := range overloads {
		if o == nil {
			continue
		}
		for _, param := range o.Params {
			if param == nil {
				continue
			}
			_, ok := said[param.Name]
			if !ok {
				names = append(names, param.Name)
			}
			said[param.Name] = append(said[param.Name], pageParamDocOf(param))
		}
	}

	// The key of the shared doc of each parameter that has one.
	shared := make(map[string]string, len(names))
	for _, name := range names {
		keys := make([]string, 0, len(said[name]))
		for _, d := range said[name] {
			keys = append(keys, d.Key())
		}
		i, ok := pageMostSaid(keys)
		if !ok {
			continue
		}
		shared[name] = keys[i]
		if !said[name][i].Empty() {
			docs.Params = append(docs.Params, said[name][i])
		}
	}
	for i, o := range overloads {
		if o == nil {
			continue
		}
		for _, param := range o.Params {
			if param == nil {
				continue
			}
			d := pageParamDocOf(param)
			key, ok := shared[d.Name]
			if d.Empty() || (ok && key == d.Key()) {
				continue
			}
			docs.Own[i].Params = append(docs.Own[i].Params, d)
		}
	}

	var returns []*model.Overload // The overloads, without the nil ones.
	var keys []string
	for _, o := range overloads {
		if o != nil {
			returns = append(returns, o)
			keys = append(keys, pageKey(o.Return))
		}
	}
	common, ok := pageMostSaid(keys)
	if ok {
		docs.Return = returns[common].Return
	}
	for i, o := range overloads {
		if o == nil || (ok && pageKey(o.Return) == keys[common]) {
			continue
		}
		docs.Own[i].Return = o.Return
	}
	return docs
}

// pageParamDocOf returns what the model says of a parameter of an overload.
func pageParamDocOf(param *model.Param) pageParamDoc {
	return pageParamDoc{Name: param.Name, Doc: param.Doc, DefaultDoc: param.DefaultDoc}
}

// pageMostSaid returns the index of the first of keys that is equal to more of
// them than any other key is, and false when there is none: when the keys that
// are the most tie, or there is no key.
func pageMostSaid(keys []string) (int, bool) {
	count := make(map[string]int, len(keys))
	for _, k := range keys {
		count[k]++
	}
	best := -1
	tie := false
	for i, k := range keys {
		switch {
		case best < 0 || count[k] > count[keys[best]]:
			best, tie = i, false
		case k != keys[best] && count[k] == count[keys[best]]:
			tie = true
		}
	}
	if best < 0 || tie {
		return 0, false
	}
	return best, true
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
// An entry is the signature at pageIndent (in no style: it is listed, not the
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
		spans := []Span{newSpan(spaces(pageIndent), 0)}
		signature := newLine(false, append(spans, pageSignature(p, f, o, 0)...)...)
		entries = append(entries, pageJoin([]Line{signature}, content))
	}
	return pageJoin(entries...)
}
