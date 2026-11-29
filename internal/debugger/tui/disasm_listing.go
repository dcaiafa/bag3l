package tui

import (
	"fmt"
	"path"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
)

// This file is what the Disassembly pane shows of a function: the answer of the disassemble command
// (cmds.Disassembly) made into the rows of a listing, with the text of the debuggee made safe. A listing
// is made in the request that asks for it, on a goroutine of its own, and it is not changed after that, so
// that the pane keeps it as it is while the program runs.

// disasmGutter is the width of the gutter, which does not scroll sideways: the mark of the row between a
// space on each side, as the mock-ups of spec 16.1 have it (see DisassemblyPane.gutter for a row that has two).
const disasmGutter = 3

// The columns of an instruction, as the mock-up of spec 16.1 has them: the ip in at least four hex digits,
// two spaces, the mnemonic in 13 cells, a space, the operands in 8 cells, and the symbols after "; ". A
// listing whose mnemonics or operands are wider widens its column, up to the cap, so that the rest of
// the rows stays aligned.
const (
	disasmIPDigits      = 4
	disasmMnemonicWidth = 13
	disasmOperandsWidth = 8
	disasmColumnCap     = 24
)

// disasmRowKind says what a row of a listing is.
type disasmRowKind int

const (
	// disasmSource is the place of a statement and its line of source, before the first instruction
	// of the statement.
	disasmSource disasmRowKind = iota

	// disasmInstr is an instruction.
	disasmInstr

	// disasmMore says that the function has more instructions than the listing has.
	disasmMore
)

// disasmRow is a row of a listing. All its text is safe to show.
type disasmRow struct {
	Kind disasmRowKind

	// Text is the plain text of the row after the gutter, which the search looks in: what the row draws.
	Text string

	// An instruction: its ip in hex, the mnemonic and the operands padded to the columns of the listing,
	// and the symbols that the debuggee gave for the operands.
	IP, Mnemonic, Operands, Comment string

	// An instruction: where it is, as a number and as the debuggee writes it (spec 13.3), which is what a
	// breakpoint at it is set with. Address is empty if the debuggee gave none that makes sense.
	Addr    uint64
	Address string
}

// disasmListing is the instructions of one function, with the source lines that they come from. It
// keeps the row of each address, so it is made by newDisasmListing.
type disasmListing struct {
	name   string         // The qualified name of the function: "main.count".
	short  string         // What the title says: the name, without the package if it is main.
	asked  string         // What was asked for to make it: a name, or "*" and an address.
	rows   []disasmRow    // In order.
	byAddr map[uint64]int // The row of each instruction, by its address.
}

// newDisasmListing makes the listing of the answer of disassemble. A source row goes before the first
// instruction of each statement, except that the statements that follow one another on a line share the
// row of the first. texts has the lines of the files that the instructions come from, by the path that
// the compiler recorded, as far as they could be read: a source row that has no line of text says only
// where it is. asked is the location that the answer is for.
func newDisasmListing(d cmds.Disassembly, texts map[string][]string, asked string) *disasmListing {
	n := len(d.Instructions)
	l := &disasmListing{
		name:   SanitizeText(d.Function),
		asked:  asked,
		byAddr: make(map[uint64]int, n),
	}
	l.short = strings.TrimPrefix(l.name, "main.")

	type parts struct{ mnemonic, operands, comment string }
	split := make([]parts, n)
	mw, ow := disasmMnemonicWidth, disasmOperandsWidth
	for i, in := range d.Instructions {
		m, o, c := disasmSplit(in.Text)
		split[i] = parts{m, o, c}
		mw = max(mw, min(ansi.StringWidth(m), disasmColumnCap))
		ow = max(ow, min(ansi.StringWidth(o), disasmColumnCap))
	}
	digits := max(disasmIPDigits, len(strconv.FormatInt(int64(max(n-1, 0)), 16)))

	l.rows = make([]disasmRow, 0, n+n/4+1)
	var file string // The place that the last source row says.
	var line int
	for i, in := range d.Instructions {
		if in.File != "" && in.Line > 0 && in.Column > 0 && (in.File != file || in.Line != line) {
			l.rows = append(l.rows, disasmSourceRow(in, texts))
			file, line = in.File, in.Line
		}
		p := split[i]
		r := disasmRow{
			Kind:     disasmInstr,
			IP:       fmt.Sprintf("%0*x", digits, i),
			Mnemonic: disasmPad(p.mnemonic, mw),
			Operands: disasmPad(p.operands, ow),
			Comment:  p.comment,
		}
		r.Text = r.IP + "  " + r.Mnemonic + " " + r.Operands
		if r.Comment != "" {
			r.Text += " ; " + r.Comment
		}
		addr, ok := disasmParseAddr(in.Address)
		if ok {
			r.Addr, r.Address = addr, disasmFormatAddr(addr)
			l.byAddr[addr] = len(l.rows)
		}
		l.rows = append(l.rows, r)
	}
	if d.Total > n {
		l.rows = append(l.rows, disasmRow{Kind: disasmMore, Text: fmt.Sprintf("… %d more instructions", d.Total-n)})
	}
	return l
}

// disasmSourceRow makes the row that goes before an instruction that starts a statement: the file and the
// line, and the text of the line if texts has it.
func disasmSourceRow(in cmds.Instruction, texts map[string][]string) disasmRow {
	text := SanitizeText(path.Base(strings.ReplaceAll(in.File, `\`, "/"))) + ":" + strconv.Itoa(in.Line)
	lines := texts[in.File]
	if in.Line <= len(lines) {
		src := SanitizeText(strings.TrimSpace(lines[in.Line-1]))
		if src != "" {
			text += "  " + src
		}
	}
	return disasmRow{Kind: disasmSource, Text: text}
}

// disasmSplit splits the text of an instruction, which the debuggee writes as "Mnemonic OPERANDS ; symbol",
// into its three parts, made safe. The operands never have " ; " in them, so the first one ends them; the
// symbol, which may be a string, can.
func disasmSplit(text string) (mnemonic, operands, comment string) {
	head, comment, _ := strings.Cut(SanitizeText(text), " ; ")
	mnemonic, operands, _ = strings.Cut(head, " ")
	return mnemonic, operands, comment
}

// disasmPad returns s padded with spaces on the right to w cells. It does not cut.
func disasmPad(s string, w int) string {
	n := ansi.StringWidth(s)
	if n >= w {
		return s
	}
	return s + strings.Repeat(" ", w-n)
}

// disasmParseAddr parses an address as the protocol writes it (spec 13.3): "0x" and hex digits.
func disasmParseAddr(s string) (uint64, bool) {
	digits, ok := strings.CutPrefix(strings.ToLower(strings.TrimSpace(s)), "0x")
	if !ok || digits == "" {
		return 0, false
	}
	addr, err := strconv.ParseUint(digits, 16, 64)
	return addr, err == nil
}

// disasmFormatAddr writes an address as the protocol does: "0x" and 16 lowercase hex digits.
func disasmFormatAddr(addr uint64) string {
	return fmt.Sprintf("0x%016x", addr)
}

// Short returns the name of the function for a title.
func (l *disasmListing) Short() string { return l.short }

// Len returns the number of rows.
func (l *disasmListing) Len() int { return len(l.rows) }

// Row returns row i, which the caller does not change.
func (l *disasmListing) Row(i int) *disasmRow { return &l.rows[i] }

// RowOf returns the row of the instruction that has the address.
func (l *disasmListing) RowOf(addr uint64) (int, bool) {
	row, ok := l.byAddr[addr]
	return row, ok
}

// Holds reports whether the listing is what the target asks for: the answer to the same question, or the
// function that has the address.
func (l *disasmListing) Holds(t disasmTarget) bool {
	if l.asked == t.Loc {
		return true
	}
	addr, ok := disasmLocAddr(t.Loc)
	if !ok {
		return false
	}
	_, ok = l.byAddr[addr]
	return ok
}

// InstructionAt returns the instruction that row is, or that starts the statement that row says the
// place of: a breakpoint set at a source row goes where the statement begins. It reports false for
// the rows that have no instruction under them, and for an instruction that has no address.
func (l *disasmListing) InstructionAt(row int) (*disasmRow, bool) {
	for i := max(row, 0); i < len(l.rows); i++ {
		r := &l.rows[i]
		if r.Kind == disasmSource {
			continue
		}
		if r.Kind == disasmInstr && r.Address != "" {
			return r, true
		}
		return nil, false
	}
	return nil, false
}
