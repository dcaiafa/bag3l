package parser

import (
	"fmt"
	gotoken "go/token"

	"github.com/dcaiafa/loxlex/simplelexer"
)

// Span is a token of a text that Tokens lexed: its type, one of the token constants of this package
// (FUNC, ID, STRING, ...), and where it is, as byte offsets into the text: text[Start:End] is the
// token as it is written.
type Span struct {
	Type       int
	Start, End int
}

// Tokens lexes text as a program is lexed (so a `$` is a lexical error, as it is in ParseUnit) and
// returns its tokens in order. It is for the tools that show source code, such as the source view of
// the debugger, which colors the tokens and has no use for a tree.
//
// Whitespace and comments are not tokens: they are the text that no span covers. A line break is a
// token (NEWLINE), and is not made a semicolon, which only the parser needs. A lexical error ends the
// lexing: Tokens returns the spans before it, and the error, which says where it is.
func Tokens(text []byte) ([]Span, error) {
	file := gotoken.NewFileSet().AddFile("", -1, len(text))
	lexer := simplelexer.New(simplelexer.Config{StateMachine: new(_LexerStateMachine), File: file, Input: text})
	var spans []Span
	for {
		t, _ := lexer.ReadToken()
		switch t.Type {
		case EOF:
			return spans, nil
		case ERROR:
			return spans, fmt.Errorf("offset %d: %w", file.Offset(t.Pos), t.Err)
		case ID:
			if isDollarID(t) {
				return spans, fmt.Errorf("offset %d: %w", file.Offset(t.Pos), errDollar)
			}
		}
		start := file.Offset(t.Pos)
		spans = append(spans, Span{Type: t.Type, Start: start, End: start + len(t.Str)})
	}
}
