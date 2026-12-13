package doc

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dcaiafa/bag3l/internal/doc/model"
)

// mdNode is an element of the text that mdInlineParser is parsing: an inline
// that is finished, or a run of * or _ whose meaning (emphasis, or just the
// characters) is decided once the whole text is known.
type mdNode struct {
	In       *model.Inline // The inline; nil for a run of delimiters.
	Delim    byte          // '*' or '_': the character of a run.
	N        int           // How many characters of the run are not used yet.
	Orig     int           // The length of the run.
	CanOpen  bool
	CanClose bool
	Off      int // The offset in the source.
}

// mdInlineParser parses a text into inlines. The text is a paragraph, a heading,
// or a cell of a table: its lines are separated by "\n", and none of them starts
// or ends with white space.
//
// Everything outside of code spans is parsed as CommonMark does, except that a
// [ that closes is always a link (to an id, or to an http(s) URL), that what
// the subset does not allow is an error (raw HTML, images and footnotes), and
// that an underscore in a bare URL is text.
type mdInlineParser struct {
	src   string
	file  string
	line  int      // The line of the start of src.
	nl    []int    // The offsets of the line breaks of src.
	urls  [][2]int // The spans of the bare URLs of src.
	diags []Diag
}

func newMDInlineParser(src string, at model.Source) *mdInlineParser {
	p := &mdInlineParser{src: src, file: at.File, line: at.Line, urls: mdBareURLs(src)}
	for i := 0; i < len(src); i++ {
		if src[i] == '\n' {
			p.nl = append(p.nl, i)
		}
	}
	return p
}

// Parse returns the inlines of the text. The diagnostics are in Diags.
func (p *mdInlineParser) Parse() []*model.Inline {
	return p.parse(0, len(p.src))
}

// Diags returns the problems that Parse found.
func (p *mdInlineParser) Diags() []Diag {
	return p.diags
}

// mdBareURLs returns the spans of the bare URLs of src, in order: each is from
// http:// or https:// to the next white space.
func mdBareURLs(src string) [][2]int {
	var urls [][2]int
	for i := 0; i < len(src); {
		k := strings.Index(src[i:], "http")
		if k < 0 {
			break
		}
		i += k
		if !strings.HasPrefix(src[i:], "http://") && !strings.HasPrefix(src[i:], "https://") {
			i++
			continue
		}
		end := i
		for end < len(src) && strings.IndexByte(" \t\n\r", src[end]) < 0 {
			end++
		}
		urls = append(urls, [2]int{i, end})
		i = end
	}
	return urls
}

// inBareURL reports whether the offset off of the text is in a bare URL.
func (p *mdInlineParser) inBareURL(off int) bool {
	k := sort.Search(len(p.urls), func(k int) bool { return p.urls[k][1] > off })
	return k < len(p.urls) && p.urls[k][0] <= off
}

// pos returns the position of the offset off of the text.
func (p *mdInlineParser) pos(off int) model.Source {
	return model.Source{File: p.file, Line: p.line + sort.SearchInts(p.nl, off)}
}

func (p *mdInlineParser) errorf(off int, format string, args ...any) {
	p.diags = append(p.diags, Diag{Pos: p.pos(off), Severity: Error, Msg: fmt.Sprintf(format, args...)})
}

// parse returns the inlines of src[start:end].
func (p *mdInlineParser) parse(start, end int) []*model.Inline {
	var nodes []*mdNode
	var text strings.Builder
	textOff := start
	addText := func(off int, s string) {
		if text.Len() == 0 {
			textOff = off
		}
		text.WriteString(s)
	}
	flush := func() {
		if text.Len() > 0 {
			nodes = append(nodes, &mdNode{In: &model.Inline{T: model.InlineText, S: text.String(), Pos: p.pos(textOff)}})
			text.Reset()
		}
	}
	addNode := func(n *mdNode) {
		flush()
		nodes = append(nodes, n)
	}

	for i := start; i < end; {
		c := p.src[i]
		switch {
		case c == '\\' && i+1 < end && mdIsPunct(p.src[i+1]):
			addText(i, p.src[i+1:i+2])
			i += 2

		case c == '\n':
			addText(i, " ")
			i++

		case c == '`':
			j := i
			for j < end && p.src[j] == '`' {
				j++
			}
			k := p.codeSpanEnd(j, j-i, end)
			if k < 0 {
				// A run of backticks that nothing closes is text.
				addText(i, p.src[i:j])
				i = j
				continue
			}
			addNode(&mdNode{In: &model.Inline{T: model.InlineCode, S: mdCodeSpanText(p.src[j:k]), Pos: p.pos(i)}})
			i = k + (j - i)

		case c == '_' && p.inBareURL(i):
			// An underscore of a bare URL is text (pkg/__init__.py). A * is not
			// special there, so that **https://x.y** is strong.
			addText(i, "_")
			i++

		case c == '*' || c == '_':
			j := i
			for j < end && p.src[j] == c {
				j++
			}
			open, closes := p.flanking(c, i, j)
			addNode(&mdNode{Delim: c, N: j - i, Orig: j - i, CanOpen: open, CanClose: closes, Off: i})
			i = j

		case c == '[' && i+1 < end && p.src[i+1] == '^':
			p.errorf(i, "footnotes are not allowed")
			next := p.skipBracketed(i, end)
			addText(i, p.rawText(i, next))
			i = next

		case c == '[':
			closing := p.matchBracket(i, end)
			if closing < 0 {
				// A bracket that nothing closes is text.
				addText(i, "[")
				i++
				continue
			}
			var link *model.Inline
			link, i = p.link(i, closing, end)
			addNode(&mdNode{In: link})

		case c == '!' && i+1 < end && p.src[i+1] == '[':
			p.errorf(i, "images are not allowed")
			next := p.skipBracketed(i+1, end)
			addText(i, p.rawText(i, next))
			i = next

		case c == '<' && i+1 < end && mdStartsTag(p.src[i+1]):
			p.errorf(i, `raw HTML is not allowed: write \< for a literal <, or put it in backticks`)
			addText(i, "<")
			i++

		default:
			j := i + 1
			for j < end && !mdSpecial(p.src[j]) {
				j++
			}
			addText(i, p.src[i:j])
			i = j
		}
	}
	flush()
	return p.emphasis(nodes)
}

// mdSpecial reports whether c may start something other than text.
func mdSpecial(c byte) bool {
	return strings.IndexByte("\\\n`*_[!<", c) >= 0
}

// mdIsPunct reports whether c is an ASCII punctuation character, which a
// backslash can escape.
func mdIsPunct(c byte) bool {
	return strings.IndexByte("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", c) >= 0
}

// mdStartsTag reports whether c, after a <, makes it the start of an HTML tag,
// a closing tag, a comment, a declaration, a processing instruction, or an
// autolink.
func mdStartsTag(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '/' || c == '!' || c == '?'
}

// mdCodeSpanText returns the text of a code span, from what is between the
// backticks: the line endings are spaces, and a space at each end is dropped.
func mdCodeSpanText(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) >= 2 && s[0] == ' ' && s[len(s)-1] == ' ' && strings.Trim(s, " ") != "" {
		s = s[1 : len(s)-1]
	}
	return s
}

// codeSpanEnd returns the offset of the run of n backticks, in src[from:end],
// that closes a code span, or -1.
func (p *mdInlineParser) codeSpanEnd(from, n, end int) int {
	for i := from; i < end; {
		if p.src[i] != '`' {
			i++
			continue
		}
		j := i
		for j < end && p.src[j] == '`' {
			j++
		}
		if j-i == n {
			return i
		}
		i = j
	}
	return -1
}

// matchBracket returns the offset of the ] that matches the [ at open, or -1.
// Brackets nest; a backslash escapes one, and a code span hides them.
func (p *mdInlineParser) matchBracket(open, end int) int {
	depth := 0
	for i := open; i < end; i++ {
		switch p.src[i] {
		case '\\':
			i++
		case '`':
			j := i
			for j < end && p.src[j] == '`' {
				j++
			}
			k := p.codeSpanEnd(j, j-i, end)
			if k < 0 {
				i = j - 1
			} else {
				i = k + (j - i) - 1
			}
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// matchParen returns the offset of the ) that matches the ( at open, or -1.
// Parentheses nest, and a backslash escapes one.
func (p *mdInlineParser) matchParen(open, end int) int {
	depth := 0
	for i := open; i < end; i++ {
		switch p.src[i] {
		case '\\':
			i++
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// skipBracketed returns the offset after the construct that starts with the [ at
// open and has been reported (an image, a footnote): the brackets, and the (...)
// or [...] that follows them. The construct is then kept as text.
func (p *mdInlineParser) skipBracketed(open, end int) int {
	closing := p.matchBracket(open, end)
	if closing < 0 {
		return open + 1
	}
	next := closing + 1
	if next < end {
		rest := -1
		switch p.src[next] {
		case '(':
			rest = p.matchParen(next, end)
		case '[':
			rest = p.matchBracket(next, end)
		}
		if rest >= 0 {
			return rest + 1
		}
	}
	return next
}

// link parses the construct whose first bracket is src[open], and whose second
// bracket is src[closing]: [id], [text][id] or [text](https://...). It returns
// the inline, and the offset where the construct ends. A target that is not
// valid is an error, and the construct is returned as text.
func (p *mdInlineParser) link(open, closing, end int) (*model.Inline, int) {
	pos := p.pos(open)
	next := closing + 1
	if next < end && p.src[next] == '(' {
		rp := p.matchParen(next, end)
		if rp >= 0 {
			target := strings.Trim(p.src[next+1:rp], " \t\n")
			if !mdIsURL(target) {
				p.errorf(open, "the link target %q must be an http(s) URL (a relative link is not allowed: write [id] to link to an entity or a topic)", target)
				return p.literal(open, rp+1), rp + 1
			}
			if strings.TrimSpace(p.src[open+1:closing]) == "" {
				p.errorf(open, "a link to a URL needs text: write [text](%s)", target)
				return p.literal(open, rp+1), rp + 1
			}
			return &model.Inline{T: model.InlineURL, Href: target, C: p.parse(open+1, closing), Pos: pos}, rp + 1
		}
	}
	if next < end && p.src[next] == '[' {
		rb := p.matchBracket(next, end)
		if rb >= 0 {
			id := p.src[next+1 : rb]
			if !mdIsID(id) {
				p.notAnID(next, id)
				return p.literal(open, rb+1), rb + 1
			}
			return &model.Inline{T: model.InlineRef, ID: id, C: p.parse(open+1, closing), Pos: pos}, rb + 1
		}
	}
	id := p.src[open+1 : closing]
	if !mdIsID(id) {
		p.notAnID(open, id)
		return p.literal(open, closing+1), closing + 1
	}
	return &model.Inline{T: model.InlineRef, ID: id, Pos: pos}, closing + 1
}

func (p *mdInlineParser) notAnID(off int, target string) {
	p.errorf(off, "[%s] is a link, but its target does not look like an id (str.to_upper, topic:errors#faults): escape the bracket as \\[ to write it as text", strings.ReplaceAll(target, "\n", " "))
}

// literal returns the text inline of src[from:to].
func (p *mdInlineParser) literal(from, to int) *model.Inline {
	return &model.Inline{T: model.InlineText, S: p.rawText(from, to), Pos: p.pos(from)}
}

// rawText returns src[from:to] as text: the line breaks are spaces.
func (p *mdInlineParser) rawText(from, to int) string {
	return strings.ReplaceAll(p.src[from:to], "\n", " ")
}

// mdIsID reports whether s looks like the id of an entity or of a topic:
// [A-Za-z0-9_][A-Za-z0-9_./:#-]*. What follows the first # can also be what an
// anchor is made of, a Unicode letter or digit (topic:errors#über-uns).
func mdIsID(s string) bool {
	if s == "" {
		return false
	}
	anchor := false
	for i, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_':
		case i > 0 && r < utf8.RuneSelf && strings.IndexByte("./:#-", byte(r)) >= 0:
		case anchor && (unicode.IsLetter(r) || unicode.IsDigit(r)):
		default:
			return false
		}
		if r == '#' {
			anchor = true
		}
	}
	return true
}

// mdIsURL reports whether s is an http(s) URL, as a link target.
func mdIsURL(s string) bool {
	return (strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")) &&
		!strings.ContainsAny(s, " \t\n")
}

// mdIsPunctRune reports whether r is punctuation, for the purpose of deciding
// what a run of delimiters can do.
func mdIsPunctRune(r rune) bool {
	return unicode.IsPunct(r) || unicode.IsSymbol(r)
}

// flanking returns whether the run of delimiter c at src[i:j] can open emphasis,
// and whether it can close it. The start and the end of the text are white
// space.
func (p *mdInlineParser) flanking(c byte, i, j int) (canOpen, canClose bool) {
	before, after := ' ', ' '
	if i > 0 {
		before, _ = utf8.DecodeLastRuneInString(p.src[:i])
	}
	if j < len(p.src) {
		after, _ = utf8.DecodeRuneInString(p.src[j:])
	}
	beforeSpace, afterSpace := unicode.IsSpace(before), unicode.IsSpace(after)
	beforePunct, afterPunct := mdIsPunctRune(before), mdIsPunctRune(after)
	left := !afterSpace && (!afterPunct || beforeSpace || beforePunct)
	right := !beforeSpace && (!beforePunct || afterSpace || afterPunct)
	if c == '*' {
		return left, right
	}
	// An underscore inside a word (max_line_size) neither opens nor closes.
	return left && (!right || beforePunct), right && (!left || afterPunct)
}

// emphasis turns the runs of delimiters of nodes that match into em and strong,
// as CommonMark does, and returns the inlines. A run that matches nothing is
// text.
func (p *mdInlineParser) emphasis(nodes []*mdNode) []*model.Inline {
	for c := 0; c < len(nodes); {
		closer := nodes[c]
		if closer.In != nil || !closer.CanClose || closer.N == 0 {
			c++
			continue
		}
		o := -1
		for j := c - 1; j >= 0 && o < 0; j-- {
			opener := nodes[j]
			if opener.In != nil || opener.Delim != closer.Delim || !opener.CanOpen || opener.N == 0 {
				continue
			}
			// A run that can both open and close, and whose length and the other's
			// add up to a multiple of 3, does not match (*foo**bar**baz*).
			if (closer.CanOpen || opener.CanClose) && closer.Orig%3 != 0 && (opener.Orig+closer.Orig)%3 == 0 {
				continue
			}
			o = j
		}
		if o < 0 {
			c++
			continue
		}
		opener := nodes[o]
		used, kind := 1, model.InlineEm
		if opener.N >= 2 && closer.N >= 2 {
			used, kind = 2, model.InlineStrong
		}
		opener.N -= used
		closer.N -= used
		wrapped := &mdNode{In: &model.Inline{T: kind, C: p.flatten(nodes[o+1 : c]), Pos: p.pos(opener.Off)}}
		nodes = append(nodes[:o+1], append([]*mdNode{wrapped}, nodes[c:]...)...)
		c = o + 2
	}
	return p.flatten(nodes)
}

// flatten returns the inlines of nodes, with the runs of delimiters that are
// left as text, and the text next to each other as one inline.
func (p *mdInlineParser) flatten(nodes []*mdNode) []*model.Inline {
	out := make([]*model.Inline, 0, len(nodes))
	addText := func(s string, pos model.Source) {
		if s == "" {
			return
		}
		last := len(out) - 1
		if last >= 0 && out[last].T == model.InlineText {
			out[last].S += s
			return
		}
		out = append(out, &model.Inline{T: model.InlineText, S: s, Pos: pos})
	}
	for _, n := range nodes {
		switch {
		case n.In == nil:
			addText(strings.Repeat(string(rune(n.Delim)), n.N), p.pos(n.Off))
		case n.In.T == model.InlineText:
			addText(n.In.S, n.In.Pos)
		default:
			out = append(out, n.In)
		}
	}
	return out
}
