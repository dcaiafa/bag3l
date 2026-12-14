package lookup

import (
	"cmp"
	"slices"
)

// maxSuggestions is how many things Suggest returns at most.
const maxSuggestions = 3

// longWord is the number of letters from which a word of a term may be two edits
// from the word that it misspells, and not one.
const longWord = 5

// Suggest returns the things that term may be a misspelling of, at most three,
// the closest first (section 8.4 of specs/doc_cli.md). A thing is one when a word
// of its name is one edit from a word of the term, or two edits when that word of
// the term has five letters or more. An edit is a letter added, removed or
// replaced, or two neighbors swapped. A section is never suggested, and a term
// that has no word has no suggestion.
//
// A word of the term that is a word of some key was typed right: it is not looked
// for, so that "error.NotFuond" suggests nothing that is close to "error", and a
// term whose words are all typed right has no suggestion. It still counts for the
// things whose key has it.
//
// How close a thing is: the more misspelled words of the term are close to a word
// of its name, the closer; then the more of the words typed right its key has
// ("error.NotFuond" is closer to "error.NotFound" than to a NotFound of another
// package); then the fewer the edits of the misspelled words, added. Among things
// that are as close, the one with the shortest key (Thing.Key, in bytes) comes
// first, and then the alphabetical order of the keys, as within the tiers 0 to 5
// of Search.
//
// Like Search, it reads the text of the things, which the first call of either
// makes (section 8.5).
func (x *Index) Suggest(term string) []Thing {
	texts := x.text.Get(x.things)
	known := x.text.KeyWords(x.things)

	var typed []string        // The words of the term that some key has.
	var misspelled []termWord // The others.
	for _, w := range splitWords(term) {
		_, isKnown := known[w]
		if isKnown {
			typed = append(typed, w)
			continue
		}
		misspelled = append(misspelled, newTermWord(w))
	}
	if len(misspelled) == 0 {
		return nil
	}

	var found []suggestion
	for i, t := range x.things {
		if t.Kind() == KindSection {
			continue
		}
		s, ok := newSuggestion(t, &texts[i], misspelled, typed)
		if ok {
			found = append(found, s)
		}
	}
	slices.SortStableFunc(found, compareSuggestions)

	var things []Thing
	for _, s := range found[:min(len(found), maxSuggestions)] {
		things = append(things, s.Thing)
	}
	return things
}

// termWord is a word of a term that may be misspelled: its letters, and how many
// edits it may be from the word that it stands for.
type termWord struct {
	Letters []rune
	Limit   int
}

// newTermWord returns the termWord of word: it may be one edit from the word that
// it misspells, or two when it has five letters or more (section 8.4 of
// specs/doc_cli.md). The length of the word of the term decides, since that is
// the one that was typed, and may have mistakes in proportion to its length.
func newTermWord(word string) termWord {
	w := termWord{Letters: []rune(word), Limit: 1}
	if len(w.Letters) >= longWord {
		w.Limit = 2
	}
	return w
}

// suggestion is a thing that a term may be a misspelling of, and how close.
type suggestion struct {
	Thing Thing
	// Close is how many misspelled words of the term are within their limit of
	// edits of a word of the name of the Thing: at least one. Edits is the fewest
	// edits to one, for each of them, added.
	Close int
	Edits int
	// Typed is how many of the words of the term that were typed right the key of
	// the Thing has.
	Typed int
}

// newSuggestion returns the suggestion of the thing t, whose text is text, for a
// term that has the words misspelled and the words typed, which were typed right.
// It returns false when no misspelled word is close to a word of the name of t.
func newSuggestion(t Thing, text *thingText, misspelled []termWord, typed []string) (suggestion, bool) {
	s := suggestion{Thing: t}
	for _, w := range misspelled {
		fewest, reached := 0, false
		for _, name := range text.Name {
			edits, within := editsWithin(w.Letters, []rune(name), w.Limit)
			if within && (!reached || edits < fewest) {
				fewest, reached = edits, true
			}
		}
		if reached {
			s.Close++
			s.Edits += fewest
		}
	}
	if s.Close == 0 {
		return suggestion{}, false
	}
	for _, w := range typed {
		if slices.Contains(text.Key, w) {
			s.Typed++
		}
	}
	return s, true
}

// compareSuggestions orders the suggestions of Suggest: the closest first.
func compareSuggestions(a, b suggestion) int {
	return cmp.Or(
		cmp.Compare(b.Close, a.Close),
		cmp.Compare(b.Typed, a.Typed),
		cmp.Compare(a.Edits, b.Edits),
		compareKeys(a.Thing, b.Thing),
	)
}

// editsWithin returns the number of edits that turn a into b, and whether it is
// limit at most. Two words whose lengths differ by more than limit are not
// compared at all: each letter of the difference is an edit.
func editsWithin(a, b []rune, limit int) (int, bool) {
	if len(a)-len(b) > limit || len(b)-len(a) > limit {
		return 0, false
	}
	edits := editDistance(a, b)
	return edits, edits <= limit
}

// editDistance returns the number of edits that turn a into b, where an edit is a
// letter added, removed or replaced, or two neighbors swapped (section 8.4 of
// specs/doc_cli.md): the optimal string alignment distance, in which no part of a
// word is edited twice. It is the least number of edits, except for a word that
// needs a letter added or removed between two letters that it swaps.
func editDistance(a, b []rune) int {
	cols := len(b) + 1
	// d[i*cols+j] is the distance of the first i letters of a from the first j of b.
	d := make([]int, (len(a)+1)*cols)
	for i := range len(a) + 1 {
		d[i*cols] = i
	}
	for j := range cols {
		d[j] = j
	}
	for i := 1; i <= len(a); i++ {
		for j := 1; j <= len(b); j++ {
			replace := 1
			if a[i-1] == b[j-1] {
				replace = 0
			}
			edits := min(
				d[(i-1)*cols+j]+1,         // A letter of a removed.
				d[i*cols+j-1]+1,           // A letter of b added.
				d[(i-1)*cols+j-1]+replace, // A letter replaced, or none.
			)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				edits = min(edits, d[(i-2)*cols+j-2]+1) // Two neighbors swapped.
			}
			d[i*cols+j] = edits
		}
	}
	return d[len(a)*cols+len(b)]
}
