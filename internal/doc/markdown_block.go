package doc

import (
	"fmt"
	"strings"
)

// mdBlockParser parses lines of Markdown into blocks.
//
// The parser is recursive: the content of a list item is the lines of the item
// with the indentation of its content removed, and is parsed as blocks, like
// the whole text. Where the subset says nothing, CommonMark (and GitHub's
// tables) decide, with two simplifications. A line that is not indented to the
// content of a list item ends the item, even if it could continue the item's
// paragraph (there is no "lazy continuation"). And a list is the items of one
// kind, bulleted or numbered, whichever bullet they use (- or *).
type mdBlockParser struct {
	file       string
	minHeading int
	diags      []Diag
}

func newMDBlockParser(file string, minHeading int) *mdBlockParser {
	return &mdBlockParser{file: file, minHeading: minHeading}
}

// Parse returns the blocks of lines. The diagnostics are in Diags.
func (p *mdBlockParser) Parse(lines []mdLine) []*Block {
	return p.blocks(lines)
}

// Diags returns the problems that Parse found.
func (p *mdBlockParser) Diags() []Diag {
	return p.diags
}

func (p *mdBlockParser) pos(line int) Source {
	return Source{File: p.file, Line: line}
}

func (p *mdBlockParser) errorf(line int, format string, args ...any) {
	p.diags = append(p.diags, Diag{Pos: p.pos(line), Severity: Error, Msg: fmt.Sprintf(format, args...)})
}

// inlines parses text, which is on the given line (or starts on it), into
// inlines.
func (p *mdBlockParser) inlines(text string, line int) []*Inline {
	ip := newMDInlineParser(text, p.pos(line))
	inlines := ip.Parse()
	p.diags = append(p.diags, ip.Diags()...)
	return inlines
}

// blocks parses lines, which are the lines of the whole text or of the content
// of a list item.
func (p *mdBlockParser) blocks(lines []mdLine) []*Block {
	out := []*Block{}
	for i := 0; i < len(lines); {
		if mdBlank(lines[i].Text) {
			i++
			continue
		}
		var b *Block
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
func (p *mdBlockParser) block(lines []mdLine, i int) (*Block, int) {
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

// addBlock appends b to out, except for an output block that follows a b3
// block: it becomes the Output of that block. An output block anywhere else is
// an error.
func (p *mdBlockParser) addBlock(out []*Block, b *Block) []*Block {
	if b.T != blockCode || b.Lang != "output" {
		return append(out, b)
	}
	n := len(out)
	if n == 0 || out[n-1].T != blockCode || out[n-1].Lang != "b3" || out[n-1].Output != nil {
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
func (p *mdBlockParser) heading(line mdLine, level int, title string) *Block {
	if level < p.minHeading {
		p.errorf(line.Num, "a level %d heading is not allowed here: the headings start at level %d", level, p.minHeading)
	}
	c := p.inlines(title, line.Num)
	return &Block{T: blockHeading, Level: level, Anchor: Anchor(PlainText(c)), C: c, Pos: p.pos(line.Num)}
}

// fence returns the fenced code block that starts at lines[i], and the index of
// the first line after it.
func (p *mdBlockParser) fence(lines []mdLine, i int, f mdFence) (*Block, int) {
	b := &Block{T: blockCode, Pos: p.pos(lines[i].Num)}
	words := strings.Fields(f.Info)
	if len(words) == 0 {
		p.errorf(lines[i].Num, "a code block needs a language: write it after the opening fence (b3, output, sh or text)")
	} else {
		b.Lang = words[0]
	}
	var text []string
	j := i + 1
	for ; j < len(lines); j++ {
		if mdFenceClose(lines[j].Text, f) {
			break
		}
		text = append(text, mdDedent(lines[j].Text, f.Indent))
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
// of one kind, bulleted or numbered, with blank lines allowed between them.
func (p *mdBlockParser) list(lines []mdLine, i int) (*Block, int) {
	first, _ := mdListItemStart(lines[i].Text)
	b := &Block{T: blockList, Ordered: first.Ordered, Items: [][]*Block{}, Pos: p.pos(lines[i].Num)}
	for {
		it, _ := mdListItemStart(lines[i].Text)
		// The lines of the item: what follows the marker, then every line that is
		// indented to the content (and the blank lines between those).
		item := []mdLine{{Num: lines[i].Num, Text: it.Content}}
		j := i + 1
		for j < len(lines) {
			next := mdNextNonBlank(lines, j)
			if next >= len(lines) {
				break
			}
			cols, _ := mdIndent(lines[next].Text)
			if cols < it.ContentCol {
				break
			}
			for ; j < next; j++ {
				item = append(item, mdLine{Num: lines[j].Num})
			}
			item = append(item, mdLine{Num: lines[next].Num, Text: mdDedent(lines[next].Text, it.ContentCol)})
			j = next + 1
		}
		b.Items = append(b.Items, p.blocks(item))

		// The list goes on if the next line that is not blank is an item of its kind.
		i = j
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
	return b, i
}

// table returns the table that starts at lines[i], and the index of the first
// line after it. A table ends at a blank line, or at a line that starts another
// block.
func (p *mdBlockParser) table(lines []mdLine, i int) (*Block, int) {
	head := mdSplitRow(lines[i].Text)
	b := &Block{T: blockTable, Pos: p.pos(lines[i].Num)}
	b.Head = p.row(head, len(head), lines[i].Num)
	j := i + 2
	for j < len(lines) && !mdBlank(lines[j].Text) && !mdInterrupts(lines[j].Text) {
		b.Rows = append(b.Rows, p.row(mdSplitRow(lines[j].Text), len(head), lines[j].Num))
		j++
	}
	return b, j
}

// row returns the cells of a row of a table, parsed into inlines. A row has as
// many cells as the header: it is completed with empty cells, or cut.
func (p *mdBlockParser) row(cells []string, n int, line int) [][]*Inline {
	row := make([][]*Inline, n)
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
func (p *mdBlockParser) paragraph(lines []mdLine, i int) (*Block, int) {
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
	return &Block{T: blockPara, C: c, Pos: p.pos(lines[i].Num)}, j
}
