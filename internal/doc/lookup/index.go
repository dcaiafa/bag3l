// Package lookup answers what a front end asks of the documentation, a
// model.Docs (section 9 of specs/doc_cli.md): it resolves a key to the thing it
// names (section 5), finds a thing by its canonical id, lists every thing, and
// knows the shortest key of each (D6). It imports the model and the standard
// library only, so that the binary can carry it without the code that builds the
// model (R3).
package lookup

import (
	"slices"
	"strings"

	"github.com/dcaiafa/bag3l/internal/doc/model"
)

// The parts of an id that a key can leave out, and the key that is the package
// of the builtins (section 5 of specs/doc_cli.md, section 7.1 of specs/docs.md).
const (
	globalID     = "global"
	globalPrefix = globalID + "."
	topicPrefix  = "topic:"
	builtinsKey  = "builtins"
)

// Index answers what a front end asks of one model.Docs. It does not change the
// model, and is safe for concurrent use once made: the things, their kinds and
// their keys are computed by New, and the only thing that a call adds is the
// text of the search, which the first Search or Suggest makes under a sync.Once.
// An Index is used through its pointer, and is not copied.
type Index struct {
	// things is every thing, in the order of the model.
	things []Thing
	// byID is the position in things of the thing that has an id: the first one
	// when there are two, which a valid model does not have (an id is of one
	// thing, section 7.1 of specs/docs.md).
	byID map[string]int
	// text is what the search reads of each thing. New does not make it: the first
	// search does, under a sync.Once (section 8.5 of specs/doc_cli.md). Its zero
	// value is the one that New leaves.
	text searchTexts
}

// New returns the Index of d. It computes the things and the shortest key of
// each, which is all that Resolve, Thing and Things answer with; the text that
// Search and Suggest read is left to the first of them (section 8.5 of
// specs/doc_cli.md). An entity whose Kind is not one that the model defines is
// left out, since there is no kind of Thing for it.
func New(d *model.Docs) *Index {
	n := len(d.Packages) + len(d.Entities) + len(d.Topics)
	for _, topic := range d.Topics {
		n += len(topic.Headings)
	}
	x := &Index{things: make([]Thing, 0, n), byID: make(map[string]int, n)}

	for _, p := range d.Packages {
		x.add(newPackage(p))
	}
	for _, e := range d.Entities {
		t, ok := newEntity(e)
		if ok {
			x.add(t)
		}
	}
	for _, topic := range d.Topics {
		x.add(newTopic(topic))
		for _, h := range topic.Headings {
			x.add(newSection(topic, h))
		}
	}

	// A key is found with Resolve, so that waits until every thing is there.
	for i, t := range x.things {
		x.things[i] = t.withKey(x.shortestKey(t))
	}
	return x
}

// add appends t to the things of x, and makes it what its id finds, unless
// another thing has the id.
func (x *Index) add(t Thing) {
	_, taken := x.byID[t.ID()]
	if !taken {
		x.byID[t.ID()] = len(x.things)
	}
	x.things = append(x.things, t)
}

// Resolve returns the thing that key names (section 5 of specs/doc_cli.md), the
// way that a doc link names it (D4, section 7.1 of specs/docs.md). These steps
// are tried in order, and the first that finds a thing decides:
//
//  1. The key as it is: the id of a package, an entity or a topic ("str", "Str",
//     "str.to_upper", "topic:errors").
//  2. The key as a member of global: "print" is "global.print".
//  3. The key as a topic: "errors" is "topic:errors".
//  4. "builtins" is the package global.
//
// A topic, and only a topic, takes an anchor: "errors#faults" or
// "topic:errors#faults", which has to be the anchor of one of its headings, and
// names that section. The key is cut at its first "#", the name before it goes
// through the steps, and an anchor that the thing it finds cannot take, because
// it is not a topic or has no such heading, is a key that finds nothing.
//
// When the steps do not find the key as written, they are tried again with case
// ignored, the anchor included, and the thing that they find all together is
// taken when there is exactly one: "time.time" is "time.Time", and "Print" is
// "print". When there are two ("STR" is "str" and "Str") the key resolves to
// nothing.
func (x *Index) Resolve(key string) (Thing, bool) {
	t, ok := x.resolveExact(key)
	if ok {
		return t, true
	}
	return x.resolveFold(key)
}

// resolveExact is Resolve without the fallback on case: the steps of section 5
// for key as it is written.
func (x *Index) resolveExact(key string) (Thing, bool) {
	name, anchor, hasAnchor := strings.Cut(key, "#")
	t, ok := x.named(name)
	if !ok || !hasAnchor {
		return t, ok
	}
	// Only a topic takes an anchor, and only a section has a "#" in its id: that of
	// its topic, "#" and its anchor. Any other thing that the name finds has no
	// such id, so it takes no anchor.
	return x.Thing(t.ID() + "#" + anchor)
}

// named returns what the first of the four steps of section 5 that finds a thing
// finds for name, a key without its anchor. As name has no "#" and the id of a
// section has one, it is never a section.
func (x *Index) named(name string) (Thing, bool) {
	for _, id := range stepIDs(name) {
		t, ok := x.Thing(id)
		if ok {
			return t, true
		}
	}
	if name == builtinsKey {
		t, ok := x.Thing(globalID)
		if ok && t.Kind() == KindPackage {
			return t, true
		}
	}
	return Thing{}, false
}

// stepIDs returns the ids that steps 1 to 3 of section 5 look for, in order, when
// the key has the name. Step 4 is not an id: builtinsKey is its own key.
func stepIDs(name string) [3]string {
	return [3]string{name, globalPrefix + name, topicPrefix + name}
}

// resolveFold is the fallback of Resolve (section 5 of specs/doc_cli.md): the
// four steps with case ignored, the anchor included. It returns the thing that
// they find all together, and false when they find none or more than one.
//
// The name decides, as it does for a key as written: the steps find a thing by
// the name alone, and only then is the anchor looked for among the headings of
// that thing, with case ignored too. An anchor does not make a name find what it
// would not find without one: "Errors#faults" is nothing when "errors" is the id
// of a package and of a topic, as "Errors" is.
func (x *Index) resolveFold(key string) (Thing, bool) {
	name, anchor, hasAnchor := strings.Cut(key, "#")
	t, ok := x.foldNamed(name)
	if !ok || !hasAnchor {
		return t, ok
	}
	return x.foldSection(t, anchor)
}

// foldNamed is named with case ignored: it returns the thing that the four steps
// find together for name, and false when they find none or more than one.
func (x *Index) foldNamed(name string) (Thing, bool) {
	ids := stepIDs(name)
	builtins := strings.EqualFold(name, builtinsKey)

	var found []Thing
	for _, t := range x.things {
		matches := slices.ContainsFunc(ids[:], func(id string) bool { return strings.EqualFold(t.ID(), id) })
		isGlobal := t.Kind() == KindPackage && t.ID() == globalID
		if matches || (builtins && isGlobal) {
			found = append(found, t)
		}
	}
	return exactlyOne(found)
}

// foldSection returns the section of the thing t that has the anchor, with case
// ignored. It returns false when t is not a topic, and when t has no heading with
// that anchor or has two.
func (x *Index) foldSection(t Thing, anchor string) (Thing, bool) {
	topic := t.Topic()
	if topic == nil {
		return Thing{}, false
	}
	var found []Thing
	for _, h := range topic.Headings {
		if !strings.EqualFold(h.Anchor, anchor) {
			continue
		}
		section, ok := x.Thing(t.ID() + "#" + h.Anchor)
		if ok {
			found = append(found, section)
		}
	}
	return exactlyOne(found)
}

// exactlyOne returns the thing of things when there is exactly one.
func exactlyOne(things []Thing) (Thing, bool) {
	if len(things) != 1 {
		return Thing{}, false
	}
	return things[0], true
}

// Thing returns what has the canonical id (section 7.1 of specs/docs.md), as a
// ref, a see or a taken_by of the model holds it: "global.print",
// "topic:errors#faults". An id is not a key: "print" is not the id of anything.
//
// The type of a signature can be the id of no thing: a builtin value type is an
// entity only when it has a page in docs/types, which the build does not
// require. A front end prints such an id as it is.
func (x *Index) Thing(id string) (Thing, bool) {
	i, ok := x.byID[id]
	if !ok {
		return Thing{}, false
	}
	return x.things[i], true
}

// Things returns every thing, in the order of the model: the packages, the
// entities, then each topic followed by its sections. The slice is the caller's.
func (x *Index) Things() []Thing {
	return slices.Clone(x.things)
}

// shortestKey returns the shortest key of t (D6 of specs/doc_cli.md): the first
// of its id without "global." or "topic:", and its id, that Resolve takes back to
// t. The id does, unless another thing has it too, which a valid model never
// has: the id is what is returned then all the same.
func (x *Index) shortestKey(t Thing) string {
	for _, key := range [2]string{bareID(t.ID()), t.ID()} {
		back, ok := x.Resolve(key)
		if ok && sameThing(back, t) {
			return key
		}
	}
	return t.ID()
}

// bareID returns id without the part that a key can leave out: "global." of a
// member of global, "topic:" of a topic or of a section.
func bareID(id string) string {
	switch {
	case strings.HasPrefix(id, globalPrefix):
		return id[len(globalPrefix):]
	case strings.HasPrefix(id, topicPrefix):
		return id[len(topicPrefix):]
	}
	return id
}

// sameThing reports whether a and b are one thing of the model. It does not
// compare their keys, which are not set yet while New looks for them.
func sameThing(a, b Thing) bool {
	return a.Package() == b.Package() && a.Entity() == b.Entity() &&
		a.Topic() == b.Topic() && a.Heading() == b.Heading()
}
