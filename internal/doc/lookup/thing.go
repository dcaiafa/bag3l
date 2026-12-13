package lookup

import "github.com/dcaiafa/bag3l/internal/doc/model"

// Kind says what a Thing is: a package, an entity of one of the kinds of the
// model (model.KindFunc, ...; KindBuiltinType is a builtin value type such as
// Str), a topic, or a section of a topic.
type Kind int

// The kinds of a Thing. The zero Kind is none of them: it is that of the zero
// Thing, which an Index returns only with false.
const (
	KindPackage Kind = iota + 1
	KindFunc
	KindConst
	KindType
	KindBuiltinType
	KindStruct
	KindField
	KindTopic
	KindSection
)

// Thing is what a key names (section 5 of specs/doc_cli.md): a package, an
// entity, a topic, or a section of a topic, which is one of its headings. An
// Index makes them, once, with everything that a front end asks of one: Key and
// the accessors only read a field, so a front end can call them for every link
// that it prints.
//
// A Thing is a small value that holds pointers into the model of its Index, and
// two Things of one Index are equal (==) when they are the same thing. The model
// must not change while a Thing is in use. The zero Thing is not a thing: its
// Kind is zero and its accessors return zero values.
type Thing struct {
	kind    Kind
	id      string
	key     string
	pkg     *model.Package
	entity  *model.Entity
	topic   *model.Topic
	heading *model.Heading
}

// newPackage returns the Thing of the package p. Its key is not set.
func newPackage(p *model.Package) Thing {
	return Thing{kind: KindPackage, id: p.ID, pkg: p}
}

// newEntity returns the Thing of the entity e, and false when the Kind of e is
// not one that the model defines (model.KindFunc, ...), so that there is no kind
// of Thing for it. Its key is not set.
func newEntity(e *model.Entity) (Thing, bool) {
	kind, ok := entityKind(e.Kind)
	if !ok {
		return Thing{}, false
	}
	return Thing{kind: kind, id: e.ID, entity: e}, true
}

// entityKind returns the Kind of the Things of the entities whose model.Entity
// Kind is kind, and false when there is none.
func entityKind(kind string) (Kind, bool) {
	switch kind {
	case model.KindFunc:
		return KindFunc, true
	case model.KindConst:
		return KindConst, true
	case model.KindType:
		return KindType, true
	case model.KindBuiltinType:
		return KindBuiltinType, true
	case model.KindStruct:
		return KindStruct, true
	case model.KindField:
		return KindField, true
	}
	return 0, false
}

// newTopic returns the Thing of the topic t. Its key is not set.
func newTopic(t *model.Topic) Thing {
	return Thing{kind: KindTopic, id: t.ID, topic: t}
}

// newSection returns the Thing of the section of the topic t that the heading h
// starts. Its id is that of the topic, then "#" and the anchor of h, as a link
// to a section writes it (section 7.1 of specs/docs.md). Its key is not set.
func newSection(t *model.Topic, h *model.Heading) Thing {
	return Thing{kind: KindSection, id: t.ID + "#" + h.Anchor, topic: t, heading: h}
}

// withKey returns t with the shortest key key. An Index sets the key of every
// thing once, when it is made, and never after.
func (t Thing) withKey(key string) Thing {
	t.key = key
	return t
}

// Kind returns what t is. It is zero for the zero Thing.
func (t Thing) Kind() Kind {
	return t.kind
}

// ID returns the canonical id of t (section 7.1 of specs/docs.md): "str",
// "global.print", "topic:errors" and "topic:errors#faults" are the ids of a
// package, an entity, a topic and a section. It is what the model holds in a
// ref, a see or a taken_by, and what Index.Thing takes.
func (t Thing) ID() string {
	return t.id
}

// Key returns the shortest key of t (section 5 and D6 of specs/doc_cli.md): the
// first of its id without "global." or "topic:", and its id, that Index.Resolve
// takes back to t. Every key that a front end prints is this one, so that it can
// be given to --doc-get as it is (R6).
func (t Thing) Key() string {
	return t.key
}

// Package returns the package that t is, and nil when it is not one.
func (t Thing) Package() *model.Package {
	return t.pkg
}

// Entity returns the entity that t is, and nil when it is not one.
func (t Thing) Entity() *model.Entity {
	return t.entity
}

// Topic returns the topic that t is, or the topic that it is a section of. It is
// nil for any other thing.
func (t Thing) Topic() *model.Topic {
	return t.topic
}

// Heading returns the heading that starts t, and nil when t is not a section.
func (t Thing) Heading() *model.Heading {
	return t.heading
}
