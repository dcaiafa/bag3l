package lookup

import (
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/dcaiafa/bag3l/internal/doc/model"
)

// splitWords returns the words of s, in lower case: s is cut at every character
// that is not a letter or a digit, so "utf-8" is "utf" and "8", and "read_all" is
// "read" and "all" (section 8.1 of specs/doc_cli.md). A term, a key and a text
// are all cut this one way.
func splitWords(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// wordLists returns the words of each of texts, as a thing's keywords give them.
func wordLists(texts []string) [][]string {
	lists := make([][]string, len(texts))
	for i, text := range texts {
		lists[i] = splitWords(text)
	}
	return lists
}

// startsWord reports whether w is the start of one of words: a prefix match, as
// keys, keywords and titles match (section 8.2 of specs/doc_cli.md).
func startsWord(words []string, w string) bool {
	return slices.ContainsFunc(words, func(word string) bool {
		return strings.HasPrefix(word, w)
	})
}

// startsWordOf is startsWord for the words of every one of lists.
func startsWordOf(lists [][]string, w string) bool {
	return slices.ContainsFunc(lists, func(words []string) bool {
		return startsWord(words, w)
	})
}

// hasWords reports whether one of lists is the words, all of them and in order:
// the whole term against one keyword or one title, as tiers 0 and 2 compare.
func hasWords(lists [][]string, words []string) bool {
	return slices.ContainsFunc(lists, func(list []string) bool {
		return slices.Equal(list, words)
	})
}

// wordCounts counts the times that each word occurs in a text. The words are
// those of splitWords. The zero value counts nothing and cannot be added to.
type wordCounts map[string]int

// newWordCounts returns the counts of the words of text.
func newWordCounts(text string) wordCounts {
	c := wordCounts{}
	c.AddText(text)
	return c
}

// AddText counts the words of text.
func (c wordCounts) AddText(text string) {
	for _, w := range splitWords(text) {
		c[w]++
	}
}

// AddInlines counts the words of the text of inlines (model.PlainText).
func (c wordCounts) AddInlines(inlines []*model.Inline) {
	c.AddText(model.PlainText(inlines))
}

// AddBlocks counts the words of the text of blocks: their prose, and their lists
// and tables as plain text. A code block is not part of the text, since an
// example would make a word such as "print" match nearly every thing (section 8.1
// of specs/doc_cli.md).
func (c wordCounts) AddBlocks(blocks []*model.Block) {
	for _, b := range blocks {
		if b == nil {
			continue // Only JSON that docgen did not write has one.
		}
		switch b.T {
		case model.BlockPara, model.BlockHeading:
			c.AddInlines(b.C)
		case model.BlockList:
			for _, item := range b.Items {
				c.AddBlocks(item)
			}
		case model.BlockTable:
			for _, cell := range b.Head {
				c.AddInlines(cell)
			}
			for _, row := range b.Rows {
				for _, cell := range row {
					c.AddInlines(cell)
				}
			}
		}
	}
}

// Occurrences returns how many times the words occur, all of them added.
func (c wordCounts) Occurrences(words []string) int {
	n := 0
	for _, w := range words {
		n += c[w]
	}
	return n
}

// thingText is what the search reads of one thing: the words of each field of
// section 8.1 of specs/doc_cli.md, in lower case. A field that the thing does not
// have is empty.
type thingText struct {
	// Key and Name are the words of the key and of the name of the thing.
	Key  []string
	Name []string
	// Keywords and Titles are the words of each keyword, and of each title: the
	// title of a topic and the headings of a doc.
	Keywords [][]string
	Titles   [][]string
	// Summary and Body count the words of the summary and of the body.
	Summary wordCounts
	Body    wordCounts
}

// WordTier returns the first tier at which the word w of a term matches the thing,
// when the term is not compared as a whole: 3 when it starts a word of the key, 4
// when it starts a word of a keyword or of a title, 5 when it is a word of the
// summary and TierText when it is a word of the body (section 8.2 of
// specs/doc_cli.md). It returns false when w matches nowhere. The tiers from 3 are
// cumulative, so a word counts at every tier after its first, and a term matches
// at the last of the first tiers of its words.
func (t *thingText) WordTier(w string) (int, bool) {
	switch {
	case startsWord(t.Key, w):
		return tierKeyWords, true
	case startsWordOf(t.Keywords, w) || startsWordOf(t.Titles, w):
		return tierLabelWords, true
	case t.Summary[w] > 0:
		return tierSummary, true
	case t.Body[w] > 0:
		return TierText, true
	}
	return 0, false
}

// newThingText returns the text of the thing t.
func newThingText(t Thing) thingText {
	switch t.Kind() {
	case KindPackage:
		return newPackageText(t.Package())
	case KindTopic:
		return newTopicText(t.Topic())
	case KindSection:
		return newSectionText(t.Heading())
	}
	return newEntityText(t.Entity())
}

// newPackageText returns the text of the package p. Its name is the last element
// of its id, and its body the text of its doc.
func newPackageText(p *model.Package) thingText {
	body := wordCounts{}
	body.AddBlocks(p.Doc)
	return thingText{
		Key:      splitWords(p.ID),
		Name:     splitWords(p.ID[strings.LastIndex(p.ID, "/")+1:]),
		Keywords: wordLists(p.Keywords),
		Titles:   headingTitles(p.Doc),
		Summary:  newWordCounts(p.Summary),
		Body:     body,
	}
}

// newEntityText returns the text of the entity e. Its body is the text of its doc,
// of the notes of its overloads, and of the docs of its parameters, returns and
// errors; the prose of a default is one of those, since the page of a function
// prints it with the doc of its parameter.
func newEntityText(e *model.Entity) thingText {
	body := wordCounts{}
	body.AddBlocks(e.Doc)
	for _, o := range e.Overloads {
		body.AddBlocks(o.Note)
		body.AddInlines(o.Return)
		for _, p := range o.Params {
			body.AddInlines(p.Doc)
			body.AddInlines(p.DefaultDoc)
		}
	}
	for _, errDoc := range e.Errors {
		body.AddInlines(errDoc.Doc)
	}
	return thingText{
		Key:      splitWords(e.ID),
		Name:     splitWords(e.Name),
		Keywords: wordLists(e.Keywords),
		Titles:   headingTitles(e.Doc),
		Summary:  newWordCounts(e.Summary),
		Body:     body,
	}
}

// newTopicText returns the text of the topic t. Its key is its id, which is
// "topic:" and its name, and its name is the id without "topic:". Its titles are
// its title and the titles of its headings, and its body is the text of its whole
// doc: the text under a heading counts for the topic, and not for the section.
func newTopicText(t *model.Topic) thingText {
	titles := [][]string{splitWords(t.Title)}
	for _, h := range t.Headings {
		titles = append(titles, splitWords(h.Title))
	}
	body := wordCounts{}
	body.AddBlocks(t.Doc)
	return thingText{
		Key:      splitWords(t.ID),
		Name:     splitWords(strings.TrimPrefix(t.ID, topicPrefix)),
		Keywords: wordLists(t.Keywords),
		Titles:   titles,
		Summary:  newWordCounts(t.Summary),
		Body:     body,
	}
}

// newSectionText returns the text of the section that the heading h starts: its
// anchor, which is its key and its name, and its heading, which is its title. It
// has no summary and no body, since the text under it counts for its topic.
func newSectionText(h *model.Heading) thingText {
	anchor := splitWords(h.Anchor)
	return thingText{
		Key:    anchor,
		Name:   anchor,
		Titles: [][]string{splitWords(h.Title)},
	}
}

// headingTitles returns the words of the title of each heading of blocks.
func headingTitles(blocks []*model.Block) [][]string {
	var titles [][]string
	for _, b := range blocks {
		if b != nil && b.T == model.BlockHeading {
			titles = append(titles, splitWords(model.PlainText(b.C)))
		}
	}
	return titles
}

// searchTexts is the text of every thing of an Index, in the order of its things,
// and the words of all their keys. The first search makes it and New does not,
// since a front end that only resolves keys, as --doc-get does, needs none of it
// (section 8.5 of specs/doc_cli.md). The zero value is ready to use, and its
// methods are safe for concurrent use. They take the things of the Index that
// holds s, the same at every call: the first call of either makes the text, the
// calls that run at the same time wait for that one, and the later ones return
// what it made.
type searchTexts struct {
	once     sync.Once
	texts    []thingText
	keyWords map[string]struct{}
}

// Get returns the text of each of things, in order.
func (s *searchTexts) Get(things []Thing) []thingText {
	s.once.Do(func() { s.fill(things) })
	return s.texts
}

// KeyWords returns the words of the keys of things, of all of them together:
// the words that a term can hold and be typed right (section 8.4 of
// specs/doc_cli.md).
func (s *searchTexts) KeyWords(things []Thing) map[string]struct{} {
	s.once.Do(func() { s.fill(things) })
	return s.keyWords
}

// fill makes the text of things. Only the sync.Once of s calls it.
func (s *searchTexts) fill(things []Thing) {
	s.texts = make([]thingText, len(things))
	s.keyWords = make(map[string]struct{})
	for i, t := range things {
		s.texts[i] = newThingText(t)
		for _, w := range s.texts[i].Key {
			s.keyWords[w] = struct{}{}
		}
	}
}
