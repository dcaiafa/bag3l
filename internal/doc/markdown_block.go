package doc

import (
	"fmt"
	"strings"

	"github.com/dcaiafa/bag3l/internal/doc/model"
)

// mdBlockParser parses lines of Markdown into blocks.
//
// The parser is recursive: the content of a list item is the lines of the item
// with the indentation of its content removed, and is parsed as blocks, like
// the whole text. Where the subset says nothing, CommonMark (and GitHub's
// tables) decide, with one simplification: a list is the items of one kind,
// bulleted or numbered, whichever bullet they use (- or *).
//
// The lines of a list item are the lines indented to its content, and the lazy
// ones: a line that is not indented that far, but continues the paragraph that
// the item ends in, since it follows without a blank line and starts no other
// block.
type mdBlockParser struct {
	file       string
	minHeading int
	shape      bool // Only the shape of the blocks is wanted: no inlines, no lazy lines.
	depth      int  // The number of lists that are being parsed, one in the other.
	diags      []Diag

	// code is the first and the last line, as numbered, of the code of each fenced
	// code block that was parsed, in the order of the text (see CodeLines).
	code [][2]int
}

// mdMaxListDepth is how deep lists can be nested in one another. The parser
// recurses once for each level, so there has to be a limit.
const mdMaxListDepth = 100

func newMDBlockParser(file string, minHeading int) *mdBlockParser {
	return &mdBlockParser{file: file, minHeading: minHeading}
}

// newMDShapeParser returns a parser that finds the shape of some lines: their
// blocks, and what each one holds, except the inlines. Whether a list item ends
// in a paragraph that is still open is asked of it.
func newMDShapeParser() *mdBlockParser {
	return &mdBlockParser{shape: true}
}

// Parse returns the blocks of lines. The diagnostics are in Diags.
func (p *mdBlockParser) Parse(lines []mdLine) []*model.Block {
	return p.blocks(lines)
}

// Diags returns the problems that Parse found.
func (p *mdBlockParser) Diags() []Diag {
	return p.diags
}

// CodeLines returns the first and the last line, as numbered, of the code of
// each fenced code block that Parse found, at any depth and in the order of the
// text: the lines between the fences, or up to the last line if the closing
// fence is missing. A block that has no line of code has none.
func (p *mdBlockParser) CodeLines() [][2]int {
	return p.code
}

func (p *mdBlockParser) pos(line int) model.Source {
	return model.Source{File: p.file, Line: line}
}

func (p *mdBlockParser) errorf(line int, format string, args ...any) {
	p.diags = append(p.diags, Diag{Pos: p.pos(line), Severity: Error, Msg: fmt.Sprintf(format, args...)})
}

// inlines parses text, which is on the given line (or starts on it), into
// inlines.
func (p *mdBlockParser) inlines(text string, line int) []*model.Inline {
	if p.shape {
		return nil
	}
	ip := newMDInlineParser(text, p.pos(line))
	inlines := ip.Parse()
	p.diags = append(p.diags, ip.Diags()...)
	return inlines
}

// blocks parses lines, which are the lines of the whole text or of the content
// of a list item.
func (p *mdBlockParser) blocks(lines []mdLine) []*model.Block {
	out := []*model.Block{}
	for i := 0; i < len(lines); {
		if mdBlank(lines[i].Text) {
			i++
			continue
		}
		var b *model.Block
		b, i = p.block(lines, i)
		if b != nil {
			out = p.addBlock(out, b)
		}
	}
	return out
}

// block returns the block that starts at lines[i], which is not blank, and the
// index of the first line after it. An indented code block is reported and
// skipped: there is no block (nil).
func (p *mdBlockParser) block(lines []mdLine, i int) (*model.Block, int) {
	line := lines[i]
	cols, _ := mdIndent(line.Text)
	if cols >= 4 {
		// No paragraph is open here, so this is an indented code block.
		return nil, p.indentedCode(lines, i)
	}
	fence, ok := mdFenceOpen(line.Text)
	if ok {
		return p.fence(lines, i, fence)
	}
	level, title, ok := mdATXHeading(line.Text)
	if ok {
		return p.heading(line, level, title), i + 1
	}
	_, ok = mdListItemStart(line.Text)
	if ok {
		return p.list(lines, i)
	}
	if mdTableAt(lines, i) {
		return p.table(lines, i)
	}
	return p.paragraph(lines, i)
}

// mdKnownLanguage reports whether lang is a language of a fenced code block
// (section 6 of specs/docs.md): b3 is Bag3l, which is checked, output is the
// expected output of the b3 block before it, and sh and text are not checked.
func mdKnownLanguage(lang string) bool {
	switch lang {
	case "b3", "output", "sh", "text":
		return true
	}
	return false
}

// addBlock appends b to out, except for an output block that follows a b3
// block: it becomes the Output of that block. An output block anywhere else is
// an error.
func (p *mdBlockParser) addBlock(out []*model.Block, b *model.Block) []*model.Block {
	if b.T != model.BlockCode || b.Lang != "output" {
		return append(out, b)
	}
	n := len(out)
	if n == 0 || out[n-1].T != model.BlockCode || out[n-1].Lang != "b3" || out[n-1].Output != nil {
		p.errorf(b.Pos.Line, "an output block must follow the b3 block that it is the output of")
		return append(out, b)
	}
	text := b.Text
	out[n-1].Output = &text
	return out
}

// indentedCode reports the indented code block that starts at lines[i] and
// returns the index of the first line after it.
func (p *mdBlockParser) indentedCode(lines []mdLine, i int) int {
	p.errorf(lines[i].Num, "indented code blocks are not allowed: use a fenced code block with a language")
	for {
		next := mdNextNonBlank(lines, i)
		if next >= len(lines) {
			return len(lines)
		}
		cols, _ := mdIndent(lines[next].Text)
		if cols < 4 {
			return i
		}
		i = next + 1
	}
}

// mdNextNonBlank returns the index of the first line at or after i that is not
// blank, or len(lines).
func mdNextNonBlank(lines []mdLine, i int) int {
	for i < len(lines) && mdBlank(lines[i].Text) {
		i++
	}
	return i
}

// mdTableAt reports whether a table starts at lines[i].
func mdTableAt(lines []mdLine, i int) bool {
	return i+1 < len(lines) && mdTableStart(lines[i].Text, lines[i+1].Text)
}

// heading returns the heading that line is, of the given level and text.
func (p *mdBlockParser) heading(line mdLine, level int, title string) *model.Block {
	if level < p.minHeading {
		p.errorf(line.Num, "a level %d heading is not allowed here: the headings start at level %d", level, p.minHeading)
	}
	c := p.inlines(title, line.Num)
	return &model.Block{T: model.BlockHeading, Level: level, Anchor: Anchor(model.PlainText(c)), C: c, Pos: p.pos(line.Num)}
}

// fence returns the fenced code block that starts at lines[i], and the index of
// the first line after it.
func (p *mdBlockParser) fence(lines []mdLine, i int, f mdFence) (*model.Block, int) {
	// The language is the whole info string, so that a word that follows it is
	// reported and not dropped.
	b := &model.Block{T: model.BlockCode, Lang: f.Info, Pos: p.pos(lines[i].Num)}
	switch {
	case b.Lang == "":
		p.errorf(lines[i].Num, "a code block needs a language: write it after the opening fence (b3, output, sh or text)")
	case !mdKnownLanguage(b.Lang):
		// A typo would leave an example unchecked, without anyone noticing.
		p.errorf(lines[i].Num, "the language %q of a code block is not one of b3, output, sh or text", b.Lang)
	}
	var text []string
	j := i + 1
	for ; j < len(lines); j++ {
		if mdFenceClose(lines[j].Text, f) {
			break
		}
		text = append(text, mdDedent(lines[j].Text, f.Indent))
	}
	if j > i+1 {
		p.code = append(p.code, [2]int{lines[i+1].Num, lines[j-1].Num})
	}
	if j == len(lines) {
		p.errorf(lines[i].Num, "unclosed code block: the closing fence is missing")
	} else {
		j++
	}
	b.Text = strings.Join(text, "\n")
	return b, j
}

// list returns the list that starts at lines[i], which is a list item, and the
// index of the first line after it. A list is the items that follow each other
// of one kind, bulleted or numbered, with blank lines allowed between them. A
// numbered list keeps the number it starts at, even if it is 1 or 0: its Start.
// Lists nest up to mdMaxListDepth levels: the items of a list that is deeper
// are not parsed, and that is an error.
func (p *mdBlockParser) list(lines []mdLine, i int) (*model.Block, int) {
	first, _ := mdListItemStart(lines[i].Text)
	b := &model.Block{T: model.BlockList, Ordered: first.Ordered, Items: [][]*model.Block{}, Pos: p.pos(lines[i].Num)}
	if first.Ordered {
		b.Start = first.Number
	}
	p.depth++
	tooDeep := p.depth > mdMaxListDepth
	if tooDeep {
		p.errorf(lines[i].Num, "lists are nested more than %d levels deep", mdMaxListDepth)
	}
	for {
		it, _ := mdListItemStart(lines[i].Text)
		var item []mdLine
		item, i = p.itemLines(lines, i, it)
		if tooDeep {
			// The items are not parsed: the recursion stops here.
			b.Items = append(b.Items, []*model.Block{})
		} else {
			b.Items = append(b.Items, p.blocks(item))
		}

		// The list goes on if the next line that is not blank is an item of its kind.
		next := mdNextNonBlank(lines, i)
		if next >= len(lines) {
			break
		}
		sibling, ok := mdListItemStart(lines[next].Text)
		if !ok || sibling.Ordered != first.Ordered {
			break
		}
		i = next
	}
	p.depth--
	return b, i
}

// itemLines returns the lines of the content of the list item that starts at
// lines[i], and the index of the first line after the item. The marker of the
// item is it. The lines are what follows the marker, then every line that is
// indented to the content (with the blank lines between them), and the lines
// that continue the paragraph the item ends in.
func (p *mdBlockParser) itemLines(lines []mdLine, i int, it mdListItem) ([]mdLine, int) {
	item := []mdLine{{Num: lines[i].Num, Text: it.Content}}
	lazy := false // The last line of item is a lazy one.
	j := i + 1
	for j < len(lines) {
		next := mdNextNonBlank(lines, j)
		if next >= len(lines) {
			break
		}
		cols, _ := mdIndent(lines[next].Text)
		if cols >= it.ContentCol {
			for ; j < next; j++ {
				item = append(item, mdLine{Num: lines[j].Num})
			}
			item = append(item, mdLine{Num: lines[next].Num, Text: mdDedent(lines[next].Text, it.ContentCol)})
			lazy = false
			j = next + 1
			continue
		}
		if next != j || p.shape || !p.continuesParagraph(lines, j, item, lazy) {
			break
		}
		// The line keeps its indentation, which decides what it can start in the item.
		item = append(item, lines[j])
		lazy = true
		j++
	}
	return item, j
}

// continuesParagraph reports whether lines[j] continues the paragraph that the
// list item ends in, though it is not indented to the content of the item (a
// "lazy continuation", as CommonMark and GitHub have it). item is the lines of
// the item so far, and lazy says that the last of them is a lazy line. The
// line follows them without a blank line. It continues the paragraph if it
// starts no block (a fence, a heading, a list item of any number, a table), and
// the paragraph is open.
func (p *mdBlockParser) continuesParagraph(lines []mdLine, j int, item []mdLine, lazy bool) bool {
	text := lines[j].Text
	_, isFence := mdFenceOpen(text)
	_, _, isHeading := mdATXHeading(text)
	_, isItem := mdListItemStart(text)
	if isFence || isHeading || isItem || mdTableAt(lines, j) {
		return false
	}
	return lazy || p.endsInParagraph(item)
}

// endsInParagraph reports whether the lines of the content of a list item end in
// a paragraph that is still open: the last block of the item is a paragraph, or
// a list that ends in one (the innermost paragraph is the one that continues).
func (p *mdBlockParser) endsInParagraph(item []mdLine) bool {
	if mdBlank(item[len(item)-1].Text) {
		return false
	}
	return mdEndsInParagraph(newMDShapeParser().blocks(item))
}

func mdEndsInParagraph(blocks []*model.Block) bool {
	if len(blocks) == 0 {
		return false
	}
	last := blocks[len(blocks)-1]
	switch last.T {
	case model.BlockPara:
		return true
	case model.BlockList:
		return len(last.Items) > 0 && mdEndsInParagraph(last.Items[len(last.Items)-1])
	}
	return false
}

// table returns the table that starts at lines[i], and the index of the first
// line after it. A row that has more cells than the header is an error: a | in
// a cell (a pipeline in code, say) has to be written \|.
func (p *mdBlockParser) table(lines []mdLine, i int) (*model.Block, int) {
	head := mdSplitRow(lines[i].Text)
	b := &model.Block{T: model.BlockTable, Pos: p.pos(lines[i].Num)}
	b.Head = p.row(head, len(head), lines[i].Num)
	j := i + 2
	for j < len(lines) && mdContinuesTable(lines[j].Text) {
		cells := mdSplitRow(lines[j].Text)
		if len(cells) > len(head) {
			p.errorf(lines[j].Num, "this table row has %d cells and the header has %d: write a | that is part of a cell as \\|", len(cells), len(head))
		}
		b.Rows = append(b.Rows, p.row(cells, len(head), lines[j].Num))
		j++
	}
	return b, j
}

// row returns the cells of a row of a table, parsed into inlines. A row has as
// many cells as the header: it is completed with empty cells, or cut.
func (p *mdBlockParser) row(cells []string, n int, line int) [][]*model.Inline {
	row := make([][]*model.Inline, n)
	for c := range row {
		text := ""
		if c < len(cells) {
			text = cells[c]
		}
		row[c] = p.inlines(text, line)
	}
	return row
}

// paragraph returns the paragraph that starts at lines[i], and the index of the
// first line after it. A paragraph ends at a blank line, or at a line that
// starts another block.
func (p *mdBlockParser) paragraph(lines []mdLine, i int) (*model.Block, int) {
	texts := []string{strings.Trim(lines[i].Text, " \t")}
	j := i + 1
	for j < len(lines) {
		text := lines[j].Text
		if mdBlank(text) || mdInterrupts(text) || mdTableAt(lines, j) {
			break
		}
		if mdSetextUnderline(text) {
			p.errorf(lines[j].Num, "setext headings are not allowed: start the line of the heading with #")
			j++
			break
		}
		texts = append(texts, strings.Trim(text, " \t"))
		j++
	}
	c := p.inlines(strings.Join(texts, "\n"), lines[i].Num)
	return &model.Block{T: model.BlockPara, C: c, Pos: p.pos(lines[i].Num)}, j
}
