package doc

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/dcaiafa/bag3l/internal/doc/model"
)

// This file resolves what the prose of the model points to (section 7.1 of
// specs/docs.md): the links, @see, related and @error.

// buildErrorPackage is the package whose constants are the error types that
// @error can name. The type of those constants is buildErrorType or
// buildTypeType.
const (
	buildErrorPackage = "error"
	buildErrorType    = "error.ErrorType"
)

// buildIndex finds what a link points to: a package, an entity or a topic.
type buildIndex struct {
	packages map[string]*model.Package
	entities map[string]*model.Entity
	topics   map[string]*model.Topic
}

func newBuildIndex(d *model.Docs) *buildIndex {
	x := &buildIndex{
		packages: make(map[string]*model.Package, len(d.Packages)),
		entities: make(map[string]*model.Entity, len(d.Entities)),
		topics:   make(map[string]*model.Topic, len(d.Topics)),
	}
	for _, p := range d.Packages {
		x.packages[p.ID] = p
	}
	for _, e := range d.Entities {
		x.entities[e.ID] = e
	}
	for _, t := range d.Topics {
		x.topics[t.ID] = t
	}
	return x
}

// Entity returns the entity that has the id, or nil.
func (x *buildIndex) Entity(id string) *model.Entity {
	return x.entities[id]
}

// Resolve returns the canonical id of what target, as a link or a list of ids
// write it, points to. The ids are tried in this order:
//
//   - the id of a package, an entity or a topic, as it is;
//   - a member of global, without "global.";
//   - a topic, without "topic:".
//
// A topic can be followed by #anchor, which has to be the anchor of one of its
// headings: the canonical id is then topic:name#anchor. When target does not
// resolve, the error says why.
func (x *buildIndex) Resolve(target string) (string, error) {
	name, anchor, hasAnchor := strings.Cut(target, "#")
	id, found := x.lookup(name)
	if !found {
		return "", errors.New("no package, entity or topic has that id")
	}
	if !hasAnchor {
		return id, nil
	}
	topic := x.topics[id]
	if topic == nil {
		return "", fmt.Errorf("only a topic has headings to link to, and %s is not a topic", id)
	}
	if !slices.ContainsFunc(topic.Headings, func(h *model.Heading) bool { return h.Anchor == anchor }) {
		return "", fmt.Errorf("the topic %s has no heading with the anchor %q", id, anchor)
	}
	return id + "#" + anchor, nil
}

// lookup returns the id that name is for, without an anchor.
func (x *buildIndex) lookup(name string) (string, bool) {
	switch {
	case x.has(name):
		return name, true
	case x.has(buildGlobal + "." + name):
		return buildGlobal + "." + name, true
	case x.has("topic:" + name):
		return "topic:" + name, true
	}
	return "", false
}

// has reports whether a package, an entity or a topic has the id.
func (x *buildIndex) has(id string) bool {
	_, isPackage := x.packages[id]
	_, isEntity := x.entities[id]
	_, isTopic := x.topics[id]
	return isPackage || isEntity || isTopic
}

// resolveLinks resolves every link of the prose of d, every @see, every
// related and every @error type, and reports what does not resolve: at the
// link, and at the entity, package or topic for the others.
func (r *buildRun) resolveLinks(d *model.Docs, index *buildIndex) {
	for _, p := range buildAllProse(d) {
		buildEachInlineOfBlocks(p.Blocks, func(in *model.Inline) { r.resolveInline(index, in) })
		buildEachInline(p.Inlines, func(in *model.Inline) { r.resolveInline(index, in) })
	}
	for _, p := range d.Packages {
		r.resolveIDs(index, p.See, p.Source, "@see")
	}
	for _, e := range d.Entities {
		what := "@see"
		if e.Kind == model.KindBuiltinType {
			what = "related" // A page of a builtin type says it in its front matter.
		}
		r.resolveIDs(index, e.See, e.Source, what)
		for _, x := range e.Errors {
			r.resolveErrorType(index, x)
		}
	}
	for _, t := range d.Topics {
		r.resolveIDs(index, t.Related, t.Source, "related")
	}
}

// resolveInline resolves in if it is a link.
func (r *buildRun) resolveInline(index *buildIndex, in *model.Inline) {
	if in.T != model.InlineRef {
		return
	}
	id, err := index.Resolve(in.ID)
	if err != nil {
		r.errorf(in.Pos, "the link [%s] does not resolve: %v", in.ID, err)
		return
	}
	in.ID = id
}

// resolveIDs resolves ids, the value of a tag or of a key of a front matter,
// which is at pos, in place. what is its name.
func (r *buildRun) resolveIDs(index *buildIndex, ids []string, pos model.Source, what string) {
	for i, target := range ids {
		id, err := index.Resolve(target)
		if err != nil {
			r.errorf(pos, "%s %s does not resolve: %v", what, target, err)
			continue
		}
		ids[i] = id
	}
}

// resolveErrorType resolves the type of an @error, which has to be a constant of
// the error package whose type is that of an error type.
func (r *buildRun) resolveErrorType(index *buildIndex, x *model.ErrorDoc) {
	id, err := index.Resolve(x.Type)
	if err != nil {
		r.errorf(x.Pos, "@error %s does not resolve: %v", x.Type, err)
		return
	}
	c := index.Entity(id)
	if c == nil || c.Kind != model.KindConst || c.Package != buildErrorPackage || c.Type == nil ||
		(c.Type.Type != buildTypeType && c.Type.Type != buildErrorType) {
		r.errorf(x.Pos, "@error %s is not an error type: it must be a constant of the %s package whose type is %s or %s",
			x.Type, buildErrorPackage, buildTypeType, buildErrorType)
		return
	}
	x.Type = id
}

// buildProse is a piece of the prose of the model: blocks (the doc of a
// package, an entity or a topic, or the note of an overload) or inlines (the
// text of a tag), and the id of what it belongs to.
type buildProse struct {
	Where   string
	Blocks  []*model.Block
	Inlines []*model.Inline
}

// buildAllProse returns every piece of prose of d, in the order of the model:
// the packages, then the entities (the overloads of one follow its doc, and a
// parameter's default follows its doc), then the topics.
func buildAllProse(d *model.Docs) []buildProse {
	var all []buildProse
	blocks := func(where string, bs []*model.Block) {
		all = append(all, buildProse{Where: where, Blocks: bs})
	}
	inlines := func(where string, is []*model.Inline) {
		all = append(all, buildProse{Where: where, Inlines: is})
	}
	for _, p := range d.Packages {
		blocks(p.ID, p.Doc)
		inlines(p.ID, p.Deprecated)
	}
	for _, e := range d.Entities {
		blocks(e.ID, e.Doc)
		inlines(e.ID, e.Deprecated)
		for _, o := range e.Overloads {
			blocks(e.ID, o.Note)
			inlines(e.ID, o.Return)
			for _, p := range o.Params {
				inlines(e.ID, p.Doc)
				inlines(e.ID, p.DefaultDoc)
			}
		}
		for _, x := range e.Errors {
			inlines(e.ID, x.Doc)
		}
	}
	for _, t := range d.Topics {
		blocks(t.ID, t.Doc)
	}
	return all
}

// buildEachBlock calls fn with every block of blocks and, after each, with the
// blocks that it holds (the items of a list), in the order of the text.
func buildEachBlock(blocks []*model.Block, fn func(*model.Block)) {
	for _, b := range blocks {
		fn(b)
		for _, item := range b.Items {
			buildEachBlock(item, fn)
		}
	}
}

// buildEachInline calls fn with every inline of inlines and, after each, with the
// inlines that it holds (the text of a link, of an emphasis).
func buildEachInline(inlines []*model.Inline, fn func(*model.Inline)) {
	for _, in := range inlines {
		fn(in)
		buildEachInline(in.C, fn)
	}
}

// buildEachInlineOfBlocks calls fn with every inline of the text of blocks and
// of the blocks that they hold: the paragraphs, the headings and the cells of
// the tables.
func buildEachInlineOfBlocks(blocks []*model.Block, fn func(*model.Inline)) {
	buildEachBlock(blocks, func(b *model.Block) {
		buildEachInline(b.C, fn)
		for _, cell := range b.Head {
			buildEachInline(cell, fn)
		}
		for _, row := range b.Rows {
			for _, cell := range row {
				buildEachInline(cell, fn)
			}
		}
	})
}
