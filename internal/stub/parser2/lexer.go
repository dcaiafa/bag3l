package parser

import (
	"bytes"
	gotoken "go/token"
	"strings"

	"github.com/dcaiafa/bag3l/internal/token"
	"github.com/dcaiafa/loxlex/simplelexer"
)

// comment is a `//` comment line that the lexer took out of the token stream.
type comment struct {
	// Text is the line without the leading "//" and one following space, and
	// without the "\r" of a CRLF line end.
	Text string

	// Pos is the position of the "//".
	Pos token.Pos

	// Trailing is set when a token precedes the comment on its line, as in
	// `func f() // note`.
	Trailing bool
}

// lexer wraps the lexer of the grammar. The grammar does not mention COMMENT
// tokens: lexer removes them before the parser sees them, and records each one
// for Parse to attach to a declaration (see attachDocs).
type lexer struct {
	lexer *simplelexer.Lexer
	file  *gotoken.File

	comments []comment

	// lastEndLine is the line on which the last token that is not a comment ends,
	// and 0 before the first one. A token ends on the line of its last byte,
	// which is not the line it starts on when it is a backtick string that spans
	// lines.
	lastEndLine int
}

func newLexer(file *gotoken.File, input []byte) *lexer {
	return &lexer{
		lexer: simplelexer.New(simplelexer.Config{
			StateMachine: new(_LexerStateMachine),
			File:         file,
			Input:        input,
		}),
		file: file,
	}
}

// Comments returns the comments that ReadToken has removed so far, in source
// order.
func (l *lexer) Comments() []comment {
	return l.comments
}

// ReadToken returns the next token that is not a comment.
func (l *lexer) ReadToken() (Token, int) {
	for {
		t, typ := l.lexer.ReadToken()
		pos := newPos(l.file, t.Pos)

		if typ != COMMENT {
			l.lastEndLine = pos.Line + bytes.Count(t.Str, []byte{'\n'})
			return t, typ
		}

		// The token runs to the end of the line, so in a file with CRLF line
		// ends it holds the "\r", which is not part of the comment.
		text := strings.TrimSuffix(string(t.Str), "\r")
		text = strings.TrimPrefix(text, "//")
		text = strings.TrimPrefix(text, " ")
		l.comments = append(l.comments, comment{
			Text:     text,
			Pos:      pos,
			Trailing: pos.Line == l.lastEndLine,
		})
	}
}
