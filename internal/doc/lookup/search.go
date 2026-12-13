package lookup

import (
	"cmp"
	"slices"
	"strings"
)

// The tiers of section 8.2 of specs/doc_cli.md, the best first, that a search puts
// a thing at. TierText is the last.
const (
	tierKey        = iota // The term is a key of the thing, or a keyword that a topic claims.
	tierName              // The term is the name of the thing.
	tierLabel             // The term is one of its keywords or titles.
	tierKeyWords          // Each word of the term starts a word of the key.
	tierLabelWords        // Each word starts a word of the key, of a keyword or of a title.
	tierSummary           // Each word is a word of the summary, or as in tierLabelWords.
)

// TierText is the tier of a match that is in the body only (section 8.2 of
// specs/doc_cli.md): each word of the term is a word of the body, or matches as at
// the tiers before it. A front end lists these matches apart, since they are
// often by chance.
const TierText = tierSummary + 1

// Match is a thing that a search found, with the tier it matched at (section 8.2
// of specs/doc_cli.md): 0 is the best, and TierText is a match in the text only.
type Match struct {
	thing Thing
	tier  int
	// hits is how many times the words of the term occur in the body, which orders
	// the matches of TierText. It is zero at the other tiers.
	hits int
}

// Thing returns the thing that matched.
func (m Match) Thing() Thing {
	return m.thing
}

// Tier returns the tier that the thing matched at: 0 is the best, and TierText is
// a match in the text only.
func (m Match) Tier() int {
	return m.tier
}

// Search returns what matches term, the best first (section 8.2 of
// specs/doc_cli.md). The term is cut into words (section 8.1), and a thing matches
// when every word of the term does; a term that has no word matches nothing.
//
// A thing has these fields, from the strongest: its key (its id, or the anchor of
// a section), its name, its keywords and titles, its summary and its body. Section
// 8.1 says what each is of each kind of thing; a section has no summary and no
// body, since the text under it counts for its topic. The tier of a thing is the
// first of these at which it matches:
//
//  0. The term, as written, is a key that resolves to the thing by steps 1 to 4 of
//     section 5 (Resolve, but with no fallback on case), or a keyword of a topic.
//  1. The term is the name of the thing.
//  2. The term is one of its keywords or titles.
//  3. Each word of the term starts a word of the key.
//  4. Each word starts a word of the key, of a keyword or of a title.
//  5. Each word is a word of the summary, or matches as at tier 4.
//  6. Each word is a word of the body, or matches as at tier 5 (TierText).
//
// Tiers 0 to 2 compare the whole term: it is a name, a keyword or a title when its
// words are those of it, all of them and in order (a key of tier 0 is compared as
// it is written; everything else ignores case). The tiers from 3 compare each
// word, and are cumulative: at tier 4 one word may match the key and another a
// keyword. Keys, keywords and titles match by prefix, and the summary and the body
// by whole word, so "len" finds "length" and "in" does not find "into".
//
// The matches are in the order of their tiers. Within a tier the thing with the
// shortest key (Thing.Key, in bytes) comes first, and then the alphabetical order
// of the keys; within TierText the thing in whose body the words of the term occur
// most often comes first, and then the same order.
//
// The text of every thing is made by the first search (section 8.5), under a
// sync.Once, so an Index stays safe for concurrent use.
func (x *Index) Search(term string) []Match {
	q := searchQuery{Words: splitWords(term)}
	if len(q.Words) == 0 {
		return nil
	}
	exact, found := x.resolveExact(term)
	if found {
		q.Key = exact
	}

	texts := x.text.Get(x.things)
	var matches []Match
	for i, t := range x.things {
		m, ok := q.Rank(t, &texts[i])
		if ok {
			matches = append(matches, m)
		}
	}
	slices.SortStableFunc(matches, compareMatches)
	return matches
}

// searchQuery is what a search looks for: the words of a term, and the thing that
// the term names as a key.
type searchQuery struct {
	// Words are the words of the term, in lower case, at least one.
	Words []string
	// Key is the thing that the term, as written, resolves to by steps 1 to 4 of
	// section 5: the zero Thing when it resolves to nothing.
	Key Thing
}

// Rank returns how the thing t, whose text is text, matches q, and false when it
// does not.
func (q *searchQuery) Rank(t Thing, text *thingText) (Match, bool) {
	tier, whole := q.wholeTermTier(t, text)
	if whole {
		return Match{thing: t, tier: tier}, true
	}

	// The tiers from 3 are cumulative: a word matches at the tier of the first
	// field that has it, and the term at the last tier of its words.
	tier = tierKeyWords
	for _, w := range q.Words {
		wordTier, matched := text.WordTier(w)
		if !matched {
			return Match{}, false
		}
		tier = max(tier, wordTier)
	}
	m := Match{thing: t, tier: tier}
	if tier == TierText {
		m.hits = text.Body.Occurrences(q.Words)
	}
	return m, true
}

// wholeTermTier returns the tier of t among 0 to 2, which compare the whole term,
// and false when t is at none of them.
func (q *searchQuery) wholeTermTier(t Thing, text *thingText) (int, bool) {
	switch {
	case t == q.Key || (t.Kind() == KindTopic && hasWords(text.Keywords, q.Words)):
		return tierKey, true
	case slices.Equal(text.Name, q.Words):
		return tierName, true
	case hasWords(text.Keywords, q.Words) || hasWords(text.Titles, q.Words):
		return tierLabel, true
	}
	return 0, false
}

// compareMatches orders the matches of a search (section 8.2 of specs/doc_cli.md):
// by tier; then by the times that the words of the term occur in the body, the
// most first, which only a match of TierText has; then by compareKeys.
func compareMatches(a, b Match) int {
	c := cmp.Compare(a.tier, b.tier)
	if c != 0 {
		return c
	}
	c = cmp.Compare(b.hits, a.hits)
	if c != 0 {
		return c
	}
	return compareKeys(a.thing, b.thing)
}

// compareKeys orders two things as section 8.2 of specs/doc_cli.md orders those of
// one tier: the shorter shortest key first (in bytes), then the alphabetical order
// of the keys.
func compareKeys(a, b Thing) int {
	return cmp.Or(
		cmp.Compare(len(a.Key()), len(b.Key())),
		strings.Compare(a.Key(), b.Key()),
	)
}
