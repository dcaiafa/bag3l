package viewer

import (
	"regexp"
	"slices"
	"sort"
	"strings"
)

// queryWordPattern matches a word: a run of letters and digits, which is how the
// search of the documentation cuts a term and a text (splitWords of
// internal/doc/lookup). A word that it found in a page has to be one here too.
var queryWordPattern = regexp.MustCompile(`[\p{L}\p{Nd}]+`)

// query is what a search in the page looks for: a text as it is (section 7.3 of
// specs/docs-tui.md), or any of the words of a term (section 7.4). The zero
// query is no search.
type query struct {
	text  string         // As it was given.
	re    *regexp.Regexp // For a text; nil when it cannot be looked for.
	words []string       // For a term: its words, in lower case.
}

// textQuery returns the search for text as it is, not as a regular expression,
// with case ignored unless it has a capital. An empty text is no search. A text
// that is not valid UTF-8 matches nothing.
func textQuery(text string) query {
	if text == "" {
		return query{}
	}
	expr := regexp.QuoteMeta(text)
	if text == strings.ToLower(text) {
		expr = "(?i)" + expr
	}
	re, err := regexp.Compile(expr)
	if err != nil {
		return query{text: text}
	}
	return query{text: text, re: re}
}

// wordsQuery returns the search for any of the words of term, as whole words and
// with case ignored. A term with no word is no search.
func wordsQuery(term string) query {
	words := queryWordPattern.FindAllString(strings.ToLower(term), -1)
	if len(words) == 0 {
		return query{}
	}
	return query{text: term, words: words}
}

// IsZero reports whether q is no search.
func (q query) IsZero() bool {
	return q.text == ""
}

// Text returns the text or the term of the search as it was given, and "" when
// there is no search.
func (q query) Text() string {
	return q.text
}

// Indexes returns the first byte of each match of q in text and the byte after
// its last, in order. The matches do not overlap.
func (q query) Indexes(text string) [][]int {
	if q.re != nil {
		return q.re.FindAllStringIndex(text, -1)
	}
	if len(q.words) == 0 {
		return nil
	}
	var out [][]int
	for _, at := range queryWordPattern.FindAllStringIndex(text, -1) {
		// Each word is lowered on its own, since lowering the whole text can change
		// the number of its bytes, and with that where the matches are.
		if slices.Contains(q.words, strings.ToLower(text[at[0]:at[1]])) {
			out = append(out, at)
		}
	}
	return out
}

// found is the matches of a query in a page, in the order that the page is read.
// A match starts at the first cell that it has, and what has no cell, such as
// the space that stands for a wrap, is no match. They are cells of one layout: a
// page laid out again has its own.
type found struct {
	matches [][]cellRange       // The cells of each match, a range for each of its lines.
	byLine  map[int][]cellRange // The cells of all the matches on each line.
}

// newFound returns the matches of q in p.
func newFound(p *page, q query) *found {
	f := &found{byLine: make(map[int][]cellRange)}
	for _, at := range q.Indexes(p.Text()) {
		// A cursor cannot be on a cell that is past the end of its line, which is
		// where Pos puts the joint of a wrap, so that Step would not get past a match
		// that started there.
		cells := p.Cells(at[0], at[1])
		if len(cells) == 0 {
			continue
		}
		f.matches = append(f.matches, cells)
		for _, r := range cells {
			f.byLine[r.Line] = append(f.byLine[r.Line], r)
		}
	}
	return f
}

// Len returns the number of matches.
func (f *found) Len() int {
	return len(f.matches)
}

// Start returns the first cell of the match i.
func (f *found) Start(i int) cellPos {
	first := f.matches[i][0]
	return cellPos{Line: first.Line, Col: first.From}
}

// At returns the match that has the cell pos, and -1 when there is none.
func (f *found) At(pos cellPos) int {
	// Only the last match that starts at or before pos can reach it.
	i := f.startingAfter(pos) - 1
	if i < 0 {
		return -1
	}
	for _, r := range f.matches[i] {
		if r.Line == pos.Line && r.From <= pos.Col && pos.Col < r.To {
			return i
		}
	}
	return -1
}

// From returns the first match that starts at or after pos or, when there is
// none, the first of the page. It returns -1 when there is no match.
func (f *found) From(pos cellPos) int {
	if f.Len() == 0 {
		return -1
	}
	return f.startingAtOrAfter(pos) % f.Len()
}

// Step returns the first match that starts after pos when dir is 1, and the last
// that starts before it when dir is -1. When there is none it returns the first
// or the last of the page, with wrapped true. It returns -1 when there is no
// match.
func (f *found) Step(pos cellPos, dir int) (i int, wrapped bool) {
	if f.Len() == 0 {
		return -1, false
	}
	if dir > 0 {
		i = f.startingAfter(pos)
		if i == f.Len() {
			return 0, true
		}
		return i, false
	}
	i = f.startingAtOrAfter(pos) - 1
	if i < 0 {
		return f.Len() - 1, true
	}
	return i, false
}

// Cells returns the cells of the matches on the line, in order. The slice is
// f's own, and the caller must not change it.
func (f *found) Cells(line int) []cellRange {
	return f.byLine[line]
}

// startingAtOrAfter returns the first match that starts at or after pos, and Len
// when there is none.
func (f *found) startingAtOrAfter(pos cellPos) int {
	return sort.Search(f.Len(), func(i int) bool { return !f.Start(i).Before(pos) })
}

// startingAfter returns the first match that starts after pos, and Len when
// there is none.
func (f *found) startingAfter(pos cellPos) int {
	return sort.Search(f.Len(), func(i int) bool { return pos.Before(f.Start(i)) })
}
