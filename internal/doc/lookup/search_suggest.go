package lookup

import (
	"cmp"
	"slices"
	"unicode/utf8"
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
// How close a thing is: the more words of the term have a word of its name within
// reach, the closer ("to_uper" is closer to "to_upper", which is within reach of
// both its words, than to "to_lower", which is of one); then the fewer the edits
// of those words, added, and a word that the name has as it is costs none. For a
// term of one word, that is the fewest edits between it and a word of the name.
// Among things that are as close, the one with the shortest key (Thing.Key, in
// bytes) comes first, and then the alphabetical order of the keys, as within the
// tiers 0 to 5 of Search.
//
// Like Search, it reads the text of the things, which the first call of either
// makes (section 8.5).
func (x *Index) Suggest(term string) []Thing {
	words := splitWords(term)
	if len(words) == 0 {
		return nil
	}

	texts := x.text.Get(x.things)
	var found []suggestion
	for i, t := range x.things {
		if t.Kind() == KindSection {
			continue
		}
		s, ok := newSuggestion(t, texts[i].Name, words)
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

// suggestion is a thing that a term may be a misspelling of, and how close.
type suggestion struct {
	Thing Thing
	// Words is how many words of the term are within reach of a word of the name of
	// the Thing (editLimit), and Edits the fewest edits to one, for each of them,
	// added.
	Words int
	Edits int
}

// newSuggestion returns the suggestion of the thing t, whose name has the words
// name, for a term that has words, and false when no word of the term is within
// reach of a word of the name.
func newSuggestion(t Thing, name, words []string) (suggestion, bool) {
	s := suggestion{Thing: t}
	for _, w := range words {
		limit := editLimit(w)
		fewest, reached := 0, false
		for _, n := range name {
			edits := editDistance(w, n)
			if edits <= limit && (!reached || edits < fewest) {
				fewest, reached = edits, true
			}
		}
		if reached {
			s.Words++
			s.Edits += fewest
		}
	}
	return s, s.Words > 0
}

// compareSuggestions orders the suggestions of Suggest: the closest first.
func compareSuggestions(a, b suggestion) int {
	return cmp.Or(
		cmp.Compare(b.Words, a.Words),
		cmp.Compare(a.Edits, b.Edits),
		compareKeys(a.Thing, b.Thing),
	)
}

// editLimit returns how many edits a word of a term may be from a word of a name
// to be a misspelling of it: one, or two for a word of five letters or more
// (section 8.4 of specs/doc_cli.md). The length of the word of the term decides,
// since that is the one that was typed, and may have mistakes in proportion to
// its length.
func editLimit(word string) int {
	if utf8.RuneCountInString(word) >= longWord {
		return 2
	}
	return 1
}

// editDistance returns the number of edits that turn a into b, where an edit is a
// letter added, removed or replaced, or two neighbors swapped (section 8.4 of
// specs/doc_cli.md): the optimal string alignment distance, in which no part of a
// word is edited twice. It is the least number of edits, except for a word that
// needs a letter added or removed between two letters that it swaps.
func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	cols := len(rb) + 1
	// d[i*cols+j] is the distance of the first i letters of a from the first j of b.
	d := make([]int, (len(ra)+1)*cols)
	for i := range len(ra) + 1 {
		d[i*cols] = i
	}
	for j := range cols {
		d[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		for j := 1; j <= len(rb); j++ {
			replace := 1
			if ra[i-1] == rb[j-1] {
				replace = 0
			}
			edits := min(
				d[(i-1)*cols+j]+1,         // A letter of a removed.
				d[i*cols+j-1]+1,           // A letter of b added.
				d[(i-1)*cols+j-1]+replace, // A letter replaced, or none.
			)
			if i > 1 && j > 1 && ra[i-1] == rb[j-2] && ra[i-2] == rb[j-1] {
				edits = min(edits, d[(i-2)*cols+j-2]+1) // Two neighbors swapped.
			}
			d[i*cols+j] = edits
		}
	}
	return d[len(ra)*cols+len(rb)]
}
