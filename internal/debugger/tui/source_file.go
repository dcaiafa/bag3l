package tui

import (
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/dcaiafa/bag3l/internal/parser"
	"github.com/google/go-dap"
)

// sourceFile is a file of the program as the Source pane shows it: its lines, made safe to show
// (spec 16.4), and the tokens that the lexer of the language found in them, which are the colors. The
// text is read once, when the file is loaded, and the code of a line is colored once, when the line
// first comes into view. It is made by newSourceFile, and used on the goroutine of the program alone.
type sourceFile struct {
	theme *Theme
	path  string // As the debuggee records it, which is what the calls about breakpoints take.
	key   string // Which version of which file it is: sourceKey.
	title string // path, safe to show.

	raw    []string      // The lines as the debuggee sent them: its columns count in these.
	lines  []string      // The lines made safe to show: what is drawn, and what the search looks in.
	starts []int         // Where each line starts in the text that was lexed, which is the lines joined by "\n".
	spans  []parser.Span // The tokens of that text, in order. Nil if it does not lex: it is plain text then.
	numW   int           // The digits of the last line number.

	coded []string // The colored code of each line, made when it first came into view; "" until then.
}

// sourceKey says which version of which file a source is: its path and its checksum, so that a file that
// the program was started again with, and that has changed, is not the file that was loaded before.
func sourceKey(src dap.Source) string {
	for _, sum := range src.Checksums {
		if sum.Algorithm == "SHA256" {
			return src.Path + "\x00" + sum.Checksum
		}
	}
	return src.Path
}

// newSourceFile returns the file of the source that has the text, which is the debuggee's: each line is
// made safe to show and the text is lexed, and if that fails (a character that is not of the language, a
// string that does not end) the file has no colors. It does the work of the whole file, so it is made
// off the goroutine of the program.
func newSourceFile(th *Theme, src dap.Source, text string) *sourceFile {
	raw := strings.Split(text, "\n")
	n := len(raw)
	if n > 1 && raw[n-1] == "" {
		raw = raw[:n-1] // The end of the last line is not the start of another.
	}
	f := &sourceFile{
		theme:  th,
		path:   src.Path,
		key:    sourceKey(src),
		title:  SanitizeText(src.Path),
		raw:    raw,
		lines:  make([]string, len(raw)),
		starts: make([]int, len(raw)),
		numW:   len(strconv.Itoa(len(raw))),
		coded:  make([]string, len(raw)),
	}
	var joined strings.Builder
	joined.Grow(len(text) + 1)
	for i, line := range raw {
		f.lines[i] = SanitizeText(line)
		f.starts[i] = joined.Len()
		joined.WriteString(f.lines[i])
		joined.WriteByte('\n')
	}
	spans, err := parser.Tokens([]byte(joined.String()))
	if err == nil {
		f.spans = spans
	}
	return f
}

// Path returns the path of the file as the debuggee records it.
func (f *sourceFile) Path() string { return f.path }

// Key returns which version of which file it is (sourceKey).
func (f *sourceFile) Key() string { return f.key }

// Title returns the path, safe to show.
func (f *sourceFile) Title() string { return f.title }

// Len returns the number of lines.
func (f *sourceFile) Len() int { return len(f.lines) }

// NumWidth returns how many digits the number of the last line has.
func (f *sourceFile) NumWidth() int { return f.numW }

// Text returns the text of line i as it is drawn, without the colors: the line, with the mark of each
// inline breakpoint of it in its place.
func (f *sourceFile) Text(i int, marks []sourceInline) string {
	line := f.lines[i]
	if len(marks) == 0 {
		return line
	}
	var sb strings.Builder
	at := 0
	for _, m := range marks {
		glyph, _ := sourceGlyph(f.theme, m.State)
		off := min(max(m.Off, at), len(line))
		sb.WriteString(line[at:off])
		sb.WriteString(glyph)
		at = off
	}
	sb.WriteString(line[at:])
	return sb.String()
}

// Code returns line i as it is drawn: the paint of each token, and the mark of each inline breakpoint
// of the line in its place. A line that has no mark is made once.
func (f *sourceFile) Code(i int, marks []sourceInline) string {
	if len(marks) > 0 {
		return f.render(i, marks)
	}
	if f.coded[i] == "" {
		f.coded[i] = f.render(i, nil)
	}
	return f.coded[i]
}

// sourceSeg is a part of a line, [Start, End), that is drawn in one paint.
type sourceSeg struct {
	Start, End int
	Paint      Paint
}

// render makes the code of line i. marks are in the order of the line, and each is at a place of it.
func (f *sourceFile) render(i int, marks []sourceInline) string {
	line := f.lines[i]
	var sb strings.Builder
	sb.Grow(len(line) + 16)
	emit := func(a, b int, p Paint) {
		if a < b {
			sb.WriteString(p.Apply(line[a:b]))
		}
	}
	glyph := func(st sourceState) {
		g, p := sourceGlyph(f.theme, st)
		sb.WriteString(p.Apply(g))
	}
	for _, s := range f.segments(i) {
		a := s.Start
		for len(marks) > 0 && marks[0].Off < s.End {
			at := max(marks[0].Off, a)
			emit(a, at, s.Paint)
			glyph(marks[0].State)
			a = at
			marks = marks[1:]
		}
		emit(a, s.End, s.Paint)
	}
	for _, m := range marks {
		glyph(m.State) // At the end of the line.
	}
	return sb.String()
}

// tokens returns the tokens that are in line i: spans[first:last] are those that start in it, and
// those that are on it from before (the middle of a string of several lines), which come first.
func (f *sourceFile) tokens(i int) (first, last int) {
	base, end := f.starts[i], f.starts[i]+len(f.lines[i])
	first = sort.Search(len(f.spans), func(k int) bool { return f.spans[k].End > base })
	last = first
	for last < len(f.spans) && f.spans[last].Start < end {
		last++
	}
	return first, last
}

// segments cuts line i in the parts that have a paint: the tokens, and what is between them, which is
// whitespace, or a comment, since those are what the lexer leaves out.
func (f *sourceFile) segments(i int) []sourceSeg {
	line := f.lines[i]
	if f.spans == nil {
		return []sourceSeg{{Start: 0, End: len(line)}}
	}
	base := f.starts[i]
	first, last := f.tokens(i)
	var segs []sourceSeg
	pos := 0
	for _, s := range f.spans[first:last] {
		a, b := max(s.Start-base, 0), min(s.End-base, len(line))
		segs = f.gap(segs, line, pos, a)
		segs = append(segs, sourceSeg{Start: a, End: b, Paint: f.paintOf(s.Type)})
		pos = b
	}
	return f.gap(segs, line, pos, len(line))
}

// gap adds the part of the line between two tokens, [a, b), to segs: what follows the blanks in it is
// a comment, which goes to the end of the line.
func (f *sourceFile) gap(segs []sourceSeg, line string, a, b int) []sourceSeg {
	if a >= b {
		return segs
	}
	lead := len(line[a:b]) - len(strings.TrimLeft(line[a:b], " "))
	if lead > 0 {
		segs = append(segs, sourceSeg{Start: a, End: a + lead})
	}
	if a+lead < b {
		segs = append(segs, sourceSeg{Start: a + lead, End: b, Paint: f.theme.Comment})
	}
	return segs
}

// paintOf returns the paint of a token of the lexer: keywords, numbers, strings of every kind, and the
// shebang line, which is a comment. The other tokens, names and punctuation, have none.
func (f *sourceFile) paintOf(typ int) Paint {
	switch typ {
	case parser.AND, parser.BREAK, parser.CATCH, parser.CONTINUE, parser.DEFER, parser.ELSE, parser.FALSE,
		parser.FOR, parser.FUNC, parser.IF, parser.IMPORT, parser.NIL, parser.NOT, parser.OR, parser.RETURN,
		parser.THROW, parser.TRUE, parser.TRY, parser.VAR, parser.WHILE, parser.YIELD,
		parser.INFO, parser.PARAM, parser.FLAG:
		return f.theme.Keyword
	case parser.NUMBER:
		return f.theme.Number
	case parser.STRING, parser.RAW_STRING, parser.CHAR, parser.REGEX,
		parser.FSTR_OPEN, parser.FBSTR_LITERAL, parser.FBSTR_ESC_LITERAL, parser.FSTR_CLOSE,
		parser.EXEC_OPEN, parser.EXEC_HOME, parser.EXEC_LITERAL, parser.EXEC_CLOSE,
		parser.EXEC_DQUOTE_LITERAL, parser.EXEC_SQUOTE_LITERAL:
		return f.theme.String
	case parser.SHEBANG:
		return f.theme.Comment
	}
	return Paint{}
}

// Offset returns where the character at a column of line i is in the line as it is drawn, as a byte
// offset into it. The column is the debuggee's: from 1, in UTF-16 units of the line as the file has it,
// in which a tab is one unit and not the four spaces that are shown. A column past the end of the line
// is the end of it.
func (f *sourceFile) Offset(i, col int) int {
	raw := f.raw[i]
	units, at := 0, len(raw)
	for j, r := range raw {
		if units >= col-1 {
			at = j
			break
		}
		units += utf16.RuneLen(r)
	}
	return min(len(SanitizeText(raw[:at])), len(f.lines[i]))
}

// Ident returns a name that line i has, for the print and watch keys: the identifier that is at the
// column (see Offset), or the first one after it, and with no column (0) the first of the line. A name
// that has others before it, joined by dots (str.fields), is taken from the first of them, so that it is
// the expression that was written. Only names of the language, and dots, are returned: it is safe to put
// in a command. It reports false if the line has no such name, or if the file did not lex.
func (f *sourceFile) Ident(i, col int) (string, bool) {
	first, last := f.tokens(i)
	base := f.starts[i]
	at := base + f.Offset(i, col)
	pick := -1
	for k := first; k < last && pick < 0; k++ {
		if f.spans[k].Type == parser.ID && (col <= 0 || f.spans[k].End > at) {
			pick = k
		}
	}
	if pick < 0 {
		return "", false
	}
	from := pick
	for from-2 >= first &&
		f.spans[from-1].Type == parser.PERIOD && f.spans[from-1].End == f.spans[from].Start &&
		f.spans[from-2].Type == parser.ID && f.spans[from-2].End == f.spans[from-1].Start {
		from -= 2
	}
	return f.lines[i][f.spans[from].Start-base : f.spans[pick].End-base], true
}
