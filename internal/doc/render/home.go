package render

import (
	"cmp"
	"slices"
	"strings"

	"github.com/dcaiafa/bag3l/internal/doc/lookup"
)

const (
	// homeTitle is the declaration of the home page.
	homeTitle = "Bag3l documentation"

	// homeOtherSection is the section of the home page of the topics whose Section
	// is not one that the model names, so that no topic is left out.
	homeOtherSection = "other"
)

// homeTopicSections are the sections that the home page groups the topics in, in
// its order.
var homeTopicSections = []string{"language", "library", "programs", "tools", homeOtherSection}

// Home returns the home page, which lists what there is to read (section 4.3 of
// specs/docs-tui.md). No command prints it. It has the layout of the pages of
// Page: the title, bold, and then, one blank line apart, a section for each of
// these that has something to list, with its label in upper case:
//
//   - the topics, under their Section: LANGUAGE, LIBRARY, PROGRAMS and TOOLS,
//     and OTHER for a topic of any other, each by Order and then by title;
//   - TYPES, the builtin value types, by key with case ignored;
//   - PACKAGES, the packages by key, but for global, which is first and is named
//     builtins.
//
// A row is the shortest key of a thing, which is a link to it with no style of
// its own, and then the title of a topic, or the summary of the others, which a
// thing may not have.
//
// Like Page, it does not change the model, and is safe for concurrent use.
func (r *Renderer) Home() []Line {
	p := r.newPass()

	var types, packages []lookup.Thing
	topics := make(map[string][]lookup.Thing) // By section of the home page.
	for _, t := range p.index.Things() {
		switch t.Kind() {
		case lookup.KindTopic:
			section := t.Topic().Section
			if !slices.Contains(homeTopicSections, section) {
				section = homeOtherSection
			}
			topics[section] = append(topics[section], t)
		case lookup.KindBuiltinType:
			types = append(types, t)
		case lookup.KindPackage:
			packages = append(packages, t)
		}
	}

	parts := [][]Line{pageDeclaration([]Span{newSpan(homeTitle, Bold)})}
	for _, section := range homeTopicSections {
		slices.SortFunc(topics[section], homeCompareTopics)
		parts = append(parts, homeSection(p, strings.ToUpper(section), topics[section]))
	}
	slices.SortFunc(types, homeCompareTypes)
	slices.SortFunc(packages, homeComparePackages)
	parts = append(parts, homeSection(p, "TYPES", types), homeSection(p, "PACKAGES", packages))
	return pageJoin(parts...)
}

// homeSection returns the section of the home page with the label, which has a
// row for each of things, in their order. With no thing there is no section.
func homeSection(p *pass, label string, things []lookup.Thing) []Line {
	rows := make([]pageRow, 0, len(things))
	for _, t := range things {
		name := t.Key()
		if t.Kind() == lookup.KindPackage && t.ID() == pageGlobalID {
			name = pageBuiltinsName
		}
		rows = append(rows, pageRow{Name: name, Link: &Link{ID: t.ID()}, Text: pageSummary(t)})
	}
	return pageSection(label, pageRows(p, rows, pageIndent, pageKeyGap))
}

// homeCompareTopics orders topics by Order, then by title, and then by id, so
// that the order never depends on that of the model.
func homeCompareTopics(a, b lookup.Thing) int {
	return cmp.Or(
		cmp.Compare(a.Topic().Order, b.Topic().Order),
		strings.Compare(a.Topic().Title, b.Topic().Title),
		strings.Compare(a.ID(), b.ID()),
	)
}

// homeCompareTypes orders builtin value types by key with case ignored, and the
// keys that differ in case only, as they are.
func homeCompareTypes(a, b lookup.Thing) int {
	return cmp.Or(
		strings.Compare(strings.ToLower(a.Key()), strings.ToLower(b.Key())),
		strings.Compare(a.Key(), b.Key()),
	)
}

// homeComparePackages orders packages by key, byte by byte, but for global, the
// builtins, which is before the others.
func homeComparePackages(a, b lookup.Thing) int {
	aGlobal := a.ID() == pageGlobalID
	bGlobal := b.ID() == pageGlobalID
	switch {
	case aGlobal && !bGlobal:
		return -1
	case bGlobal && !aGlobal:
		return 1
	}
	return strings.Compare(a.Key(), b.Key())
}
