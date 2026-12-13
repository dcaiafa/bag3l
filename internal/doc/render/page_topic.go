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
	declaration := pageJoin(pageDeclaration(t.Topic().Title), pageContents(p, t))
	return pageSkeleton(p, t, declaration, pageHeadOf(t), nil)
}

// pageContents returns CONTENTS, the section of the page of a topic that lists its
// headings (section 7.6 of specs/doc_cli.md): a row for each heading in the order of
// the topic, with the key of its section, which --doc-get takes as it is (R6), padded
// to the longest plus pageKeyGap, and its title, further in by pageContentsIndent for
// each level below 2. A heading whose section the index does not have is left out.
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
	return pageSkeleton(p, t, pageDeclaration(name), head, nil)
}

// pageSectionBlocks returns the blocks of the doc of the topic that are under the
// heading h: from the block after the heading to the next heading of the same or a
// higher level (a number that is not more), or to the end of the doc. The heading
// itself is not among them. They are the topic's own blocks, and are not changed. A
// heading that the doc has no block for, which only a model that is not valid has,
// has none.
func pageSectionBlocks(topic *model.Topic, h *model.Heading) []*model.Block {
	start := slices.IndexFunc(topic.Doc, func(b *model.Block) bool {
		return b != nil && b.T == model.BlockHeading && b.Anchor == h.Anchor
	})
	if start < 0 {
		return nil
	}
	level := topic.Doc[start].Level
	body := topic.Doc[start+1:]
	end := slices.IndexFunc(body, func(b *model.Block) bool {
		return b != nil && b.T == model.BlockHeading && b.Level <= level
	})
	if end < 0 {
		return body
	}
	return body[:end]
}
