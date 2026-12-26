package render

import (
	"slices"

	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/model"
)

// pageContentsIndent is how many cells the title of a heading of CONTENTS is
// further in for each level below 2 (section 7.6 of specs/doc_cli.md).
const pageContentsIndent = 2

// pageTopic lays out the page of the topic t (section 7.6 of specs/doc_cli.md): its
// title as the declaration, then CONTENTS, then the doc, which has no summary before
// it: the summary is for listings, and the body has its own introduction. SEE ALSO
// starts with the related of the topic, and leaves out its own sections.
func pageTopic(p *pass, t lookup.Thing) []Line {
	title := pageDeclaration([]Span{newSpan(t.Topic().Title, Bold)})
	declaration := pageJoin(title, pageContents(p, t))
	return pageSkeleton(p, t, declaration, pageHeadOf(t), nil)
}

// pageContents returns CONTENTS, the section of the page of a topic that lists its
// headings (section 7.6 of specs/doc_cli.md): a row for each heading in the order of
// the topic, with the key of its section, which --doc-get takes as it is (R6) and is
// a link to it, padded to the longest plus pageKeyGap, and its title, further in by
// pageContentsIndent for each level below 2. A heading whose section the index does
// not have is left out.
func pageContents(p *pass, t lookup.Thing) []Line {
	topic := t.Topic()
	rows := make([]pageRow, 0, len(topic.Headings))
	for _, h := range topic.Headings {
		if h == nil {
			continue
		}
		section, found := p.index.Thing(topic.ID + "#" + h.Anchor)
		if !found {
			continue
		}
		rows = append(rows, pageRow{
			Name:       section.Key(),
			Link:       &Link{ID: section.ID()},
			TextIndent: pageContentsIndent * max(h.Level-2, 0),
			Text:       []*model.Inline{pageText(h.Title)},
		})
	}
	return pageSection("CONTENTS", pageRows(p, rows, pageIndent, pageKeyGap))
}

// pageTopicSection lays out the page of the section t of a topic (section 7.6 of
// specs/doc_cli.md): "Title › Heading" as the declaration, which has the heading
// already, then the body under it at pageIndent, with no CONTENTS and no SEE ALSO. A
// section with nothing under its heading is its declaration alone.
func pageTopicSection(p *pass, t lookup.Thing) []Line {
	name, _ := displayName(t)
	head := pageHead{Doc: pageSectionBlocks(t.Topic(), t.Heading())}
	return pageSkeleton(p, t, pageDeclaration([]Span{newSpan(name, Bold)}), head, nil)
}

// pageSectionBlocks returns the blocks of the topic that are under the heading h: the
// blocks that follow the heading in the sequence of blocks that holds it, up to the
// next heading of that sequence of the same or a higher level (a number that is not
// more), or to its end. The sequence is the doc, or an item of a list of the doc, at
// any depth: a heading in an item is a section all the same (docfile.go lists it in
// headings), and what is under it is in the item, so a heading of the doc or of
// another item does not end it. The heading itself is not among the blocks. They are
// the topic's own blocks, and are not changed. A heading that no block of the doc is,
// which only a model that is not valid has, has none.
func pageSectionBlocks(topic *model.Topic, h *model.Heading) []*model.Block {
	body, _ := pageBlocksUnder(topic.Doc, h.Anchor)
	return body
}

// pageBlocksUnder returns the blocks that follow the heading with the anchor in the
// sequence of blocks that holds it, as pageSectionBlocks says, and whether the heading
// was found: in blocks, or in the items of its lists at any depth. It looks in the
// order of the text, so the first heading with the anchor is the one.
func pageBlocksUnder(blocks []*model.Block, anchor string) ([]*model.Block, bool) {
	for i, b := range blocks {
		if b == nil {
			continue
		}
		if b.T == model.BlockHeading && b.Anchor == anchor {
			body := blocks[i+1:]
			end := slices.IndexFunc(body, func(next *model.Block) bool {
				return next != nil && next.T == model.BlockHeading && next.Level <= b.Level
			})
			if end < 0 {
				return body, true
			}
			return body[:end], true
		}
		if b.T != model.BlockList {
			continue
		}
		for _, item := range b.Items {
			body, found := pageBlocksUnder(item, anchor)
			if found {
				return body, true
			}
		}
	}
	return nil, false
}
