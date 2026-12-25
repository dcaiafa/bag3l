package render

import (
	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/model"
)

// pass is the state of one call of Blocks or Inlines: what the Renderer was made
// with, and the targets of the links that the call has met so far. A Renderer
// makes one for each call, so that a call does not change the Renderer.
type pass struct {
	index   *lookup.Index
	width   int
	targets []string
	seen    map[string]struct{}
}

// newPass returns the pass of a call of r.
func (r *Renderer) newPass() *pass {
	return &pass{index: r.index, width: r.width, seen: make(map[string]struct{})}
}

// Targets returns the ids of the targets of the links of the text that the pass
// has rendered, as Renderer.Blocks and Renderer.Inlines return them.
func (p *pass) Targets() []string {
	return p.targets
}

// addTarget adds the id of the target of a link to the targets, unless it is
// there.
func (p *pass) addTarget(id string) {
	_, seen := p.seen[id]
	if seen {
		return
	}
	p.seen[id] = struct{}{}
	p.targets = append(p.targets, id)
}

// addLinkTargets adds the target of every link of inlines that the index finds,
// in the order of the text, whatever the link shows: it is for a text that does
// not show a link as its key, as a label in upper case does not.
func (p *pass) addLinkTargets(inlines []*model.Inline) {
	for _, in := range inlines {
		if in == nil {
			continue
		}
		if in.T == model.InlineRef {
			target, found := p.index.Thing(in.ID)
			if found {
				p.addTarget(target.ID())
			}
		}
		p.addLinkTargets(in.C)
	}
}

// linkTo returns a new link to the thing that the index has for id, and nil when
// it has none.
func (p *pass) linkTo(id string) *Link {
	target, found := p.index.Thing(id)
	if !found {
		return nil
	}
	return &Link{ID: target.ID()}
}

// Inlines is Blocks for the inlines of a parameter, a return or an error: one
// paragraph, for a caller that prints a label before it, such as the name of a
// parameter or the type of an error. It returns the lines of the paragraph and
// the targets of its links, as Blocks does (section 6.4 of specs/doc_cli.md).
//
// Columns are counted from column 0 of the output, so the indent of the label is
// part of first:
//
//   - first is how many cells the label takes on the first line, its indent and
//     the spaces after it included. The first line returned is what follows the
//     label: it holds the text only, with no indent of its own, so the caller puts
//     its own spans in front of it (prefixLine) and the text starts at column
//     first. It has room for the width of the Renderer less first cells.
//   - indent is the column that every later line starts at: such a line starts
//     with indent spaces that have no style (the text of its first span begins
//     with them), then the text, and has room for the width less indent cells. A
//     caller that hangs the text under itself, as the parameters of a page are,
//     passes the same number as first and as indent.
//
// A line always takes at least one word, so a word that is wider than the room is
// alone on its line, whole, and the line is not Prose (see Line). The first line
// is no exception, so it is never empty. There is no line when the inlines have
// no text. A link that has no text of its own shows the name of its target, and
// its target is one that a page lists under SEE ALSO unless that name is its key
// (section 6.4).
func (r *Renderer) Inlines(inlines []*model.Inline, first, indent int) ([]Line, []string) {
	p := r.newPass()
	lines := p.Inlines(inlines, max(first, 0), max(indent, 0))
	return lines, p.Targets()
}

// Inlines lays the inlines out as Renderer.Inlines says.
func (p *pass) Inlines(inlines []*model.Inline, first, indent int) []Line {
	words := splitWords(p.flatten(inlines, 0, nil, nil))
	return wrap(words, first, indent, p.width)
}

// flatten appends to out the pieces of text that inlines are, each in its style
// (section 6.4 of specs/doc_cli.md), in the order of the text, and adds the targets
// of the links to the pass in the same order. style and link are what the inlines
// around them give them: the styles of nested inlines combine, so an em in a
// strong is Bold|Italic, and every piece is of link, but for those of a link among
// the inlines, which are of their own. An inline of a type that the model does not
// have is left out.
func (p *pass) flatten(inlines []*model.Inline, style Style, link *Link, out []Span) []Span {
	for _, in := range inlines {
		if in == nil {
			continue
		}
		switch in.T {
		case model.InlineText:
			out = append(out, newLinkSpan(in.S, style, link))
		case model.InlineCode:
			out = append(out, newLinkSpan(in.S, style|Code, link))
		case model.InlineEm:
			out = p.flatten(in.C, style|Italic, link, out)
		case model.InlineStrong:
			out = p.flatten(in.C, style|Bold, link, out)
		case model.InlineRef:
			out = p.ref(in, style|Underline, out)
		case model.InlineURL:
			out = p.url(in, style|Underline, out)
		}
	}
	return out
}

// ref appends the pieces of a link to a thing of the model. With a text of its
// own the link shows it, and with none it shows the display name of its target.
// Either way, its target is added to the pass, unless the link is shown as the
// key of its target (section 6.4 of specs/doc_cli.md: a title is not a key, and
// neither is the text that a link gives itself). A target that the index does not
// know is not a thing that a page can list, so the link shows its id as it is.
//
// The pieces are of one new Link to the target, and of none when the index does
// not know it: there is nothing to follow.
func (p *pass) ref(in *model.Inline, style Style, out []Span) []Span {
	target, found := p.index.Thing(in.ID)
	link := p.linkTo(in.ID)
	if len(in.C) > 0 {
		if found {
			p.addTarget(target.ID())
		}
		return p.flatten(in.C, style, link, out)
	}
	if !found {
		return append(out, newLinkSpan(in.ID, style, link))
	}
	name, isKey := displayName(target)
	if !isKey {
		p.addTarget(target.ID())
	}
	return append(out, newLinkSpan(name, style, link))
}

// displayName returns what a link with no text shows of its target (section 6.4
// of specs/doc_cli.md), and whether that is the key of the target: the shortest
// key of an entity or a package, the title of a topic, and Title › Heading for a
// section.
func displayName(t lookup.Thing) (name string, isKey bool) {
	switch t.Kind() {
	case lookup.KindTopic:
		return t.Topic().Title, false
	case lookup.KindSection:
		return t.Topic().Title + " › " + t.Heading().Title, false
	}
	return t.Key(), true
}

// url appends the pieces of a link to the web: its text, then " (href)" when the
// text is not the address itself (section 6.4 of specs/doc_cli.md). A link with no
// text shows its address, once. The pieces, " (href)" among them, are of one new
// Link to the address.
func (p *pass) url(in *model.Inline, style Style, out []Span) []Span {
	link := &Link{URL: in.Href}
	if len(in.C) == 0 {
		return append(out, newLinkSpan(in.Href, style, link))
	}
	out = p.flatten(in.C, style, link, out)
	if model.PlainText(in.C) != in.Href {
		out = append(out, newLinkSpan(" ("+in.Href+")", style, link))
	}
	return out
}
