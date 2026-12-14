package doc

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/dcaiafa/bag3l/internal/doc/model"
)

// This file checks the style of the documentation: the warnings of section 8.2
// of specs/docs.md. A warning is not an error. Most builtins have no doc yet
// (D7 of the design), and the JSON is written all the same. Build runs the
// checks on the model once it has resolved it, and adds what they find to its
// diagnostics.

// lintMaxSummary is the length, in characters, of the longest summary that has
// no warning.
const lintMaxSummary = 100

// lintRun is one run of the checks over a model that Build has resolved.
type lintRun struct {
	docs  *model.Docs
	diags []Diag

	// withExample holds the ids of what has a b3 example. The id of a function
	// is also the one of the examples of the notes of its overloads.
	withExample map[string]bool
}

func newLintRun(d *model.Docs) *lintRun {
	l := &lintRun{docs: d, withExample: make(map[string]bool)}
	for _, ex := range Examples(d) {
		l.withExample[ex.Where] = true
	}
	return l
}

// Run returns the warnings of the model, in the order of the model: the
// packages, then the entities, then the topics.
//
// What is not documented gets one warning, the missing doc. The checks of what
// a doc says are for what is documented: the length of its summary, and for a
// function the parameters that have no @param and the lack of a b3 example.
func (l *lintRun) Run() []Diag {
	for _, p := range l.docs.Packages {
		l.checkPackage(p)
	}
	for _, e := range l.docs.Entities {
		l.checkEntity(e)
	}
	l.checkTopics()
	return l.diags
}

// warnf reports a warning at pos.
func (l *lintRun) warnf(pos model.Source, format string, args ...any) {
	l.diags = append(l.diags, Diag{Pos: pos, Severity: Warning, Msg: fmt.Sprintf(format, args...)})
}

func (l *lintRun) checkPackage(p *model.Package) {
	what := "package " + p.ID
	if !p.Documented {
		l.warnf(p.Source, "%s has no doc comment", what)
		return
	}
	l.checkSummary(p.Source, what, p.Summary)
}

func (l *lintRun) checkEntity(e *model.Entity) {
	what := lintKindName(e.Kind) + " " + e.ID
	if !e.Documented {
		l.warnf(e.Source, "%s has no doc comment", what)
		return
	}
	l.checkSummary(e.Source, what, e.Summary)
	if e.Kind != model.KindFunc {
		return
	}
	l.checkParams(e, what)
	if !l.withExample[e.ID] {
		l.warnf(e.Source, "%s has no b3 example", what)
	}
}

// checkSummary warns of a summary that is longer than lintMaxSummary characters
// (not bytes). what is what the summary is of.
func (l *lintRun) checkSummary(pos model.Source, what, summary string) {
	n := utf8.RuneCountInString(summary)
	if n > lintMaxSummary {
		l.warnf(pos, "the summary of %s is %d characters long: keep it to %d or fewer", what, n, lintMaxSummary)
	}
}

// checkParams warns of a function that has several parameters and no @param for
// some of them. The parameters are counted by name over all the overloads of
// the function, and one has a @param when the doc of any overload has it.
func (l *lintRun) checkParams(e *model.Entity, what string) {
	var names []string // The distinct names, in the order that they are first met.
	documented := make(map[string]bool)
	for _, o := range e.Overloads {
		for _, p := range o.Params {
			if !slices.Contains(names, p.Name) {
				names = append(names, p.Name)
			}
			if len(p.Doc) > 0 {
				documented[p.Name] = true
			}
		}
	}
	if len(names) < 2 {
		return
	}
	var missing []string
	for _, name := range names {
		if !documented[name] {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		l.warnf(e.Source, "%s has several parameters, and no @param for %s", what, strings.Join(missing, ", "))
	}
}

func (l *lintRun) checkTopics() {
	linked := l.linkedTopics()
	for _, t := range l.docs.Topics {
		l.checkSummary(t.Source, t.ID, t.Summary)
		if !linked[t.ID] {
			l.warnf(t.Source, "nothing links to %s: no link, @see or related names it", t.ID)
		}
	}
}

// linkedTopics returns the ids of the topics that something points to: a link
// of the prose, a @see, or a related. A link that a topic has to itself, or to
// one of its own headings, does not count.
func (l *lintRun) linkedTopics() map[string]bool {
	linked := make(map[string]bool)
	point := func(from, target string) {
		id, _, _ := strings.Cut(target, "#")
		if id != from {
			linked[id] = true
		}
	}
	for _, p := range buildAllProse(l.docs) {
		link := func(in *model.Inline) {
			if in.T == model.InlineRef {
				point(p.Where, in.ID)
			}
		}
		buildEachInlineOfBlocks(p.Blocks, link)
		buildEachInline(p.Inlines, link)
	}
	for _, p := range l.docs.Packages {
		for _, id := range p.See {
			point(p.ID, id)
		}
	}
	for _, e := range l.docs.Entities {
		for _, id := range e.See {
			point(e.ID, id)
		}
	}
	for _, t := range l.docs.Topics {
		for _, id := range t.Related {
			point(t.ID, id)
		}
	}
	return linked
}

// lintKindName returns what a message calls an entity of the kind.
func lintKindName(kind string) string {
	switch kind {
	case model.KindFunc:
		return "function"
	case model.KindConst:
		return "constant"
	case model.KindBuiltinType:
		return "builtin type"
	}
	return kind // type, struct and field read as they are.
}
