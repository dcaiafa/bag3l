package render

import (
	"slices"
	"strings"

	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/model"
)

// pageSeeAlso returns SEE ALSO, the section that ends a page (step 8 of section 7.1
// of specs/doc_cli.md, and 6.4): the ids of see first (the see of the entity), then
// the targets of the links of the prose that the pass has laid out, in the order of
// the page, each once. The thing t itself is never listed, and neither is an id that
// the index does not have, which has no key to give. The page of a topic does not list
// its own sections either: CONTENTS has their keys (section 7.6).
//
// A row is the shortest key of the thing, then its summary when it is an entity or
// a package, its title when it is a topic, and Title › Heading when it is a section,
// wrapped under itself. The keys are padded to the longest plus pageKeyGap. Each is
// a link to its thing, and its style is plain all the same, because what --doc-get
// prints must not change.
//
// It has to be the last prose that the page lays out, since it reads the targets
// that the pass has met.
func pageSeeAlso(p *pass, t lookup.Thing, see []string) []Line {
	listed := map[string]bool{t.ID(): true}
	var rows []pageRow
	for _, id := range slices.Concat(see, p.Targets()) {
		if listed[id] || pageIsOwnSection(t, id) {
			continue
		}
		listed[id] = true
		target, found := p.index.Thing(id)
		if !found {
			continue
		}
		rows = append(rows, pageRow{Name: target.Key(), Link: &Link{ID: target.ID()}, Text: pageSummary(target)})
	}
	return pageSection("SEE ALSO", pageRows(p, rows, pageIndent, pageKeyGap))
}

// pageIsOwnSection reports whether the id is that of a section of the topic t: a
// topic and its sections have ids that start alike, "topic:errors" and
// "topic:errors#faults". It is false when t is not a topic.
func pageIsOwnSection(t lookup.Thing, id string) bool {
	return t.Kind() == lookup.KindTopic && strings.HasPrefix(id, t.ID()+"#")
}

// pageSummary returns what a list shows after the key of t: the summary of an
// entity or a package, the title of a topic, and Title › Heading for a section. It
// is no inline when there is none: a thing that is not documented has an empty
// summary wherever it is listed (section 7 of specs/doc_cli.md).
func pageSummary(t lookup.Thing) []*model.Inline {
	var text string
	switch t.Kind() {
	case lookup.KindPackage:
		text = t.Package().Summary
	case lookup.KindTopic, lookup.KindSection:
		text, _ = displayName(t)
	default:
		text = t.Entity().Summary
	}
	if text == "" {
		return nil
	}
	return []*model.Inline{pageText(text)}
}
