package parser

import (
	"errors"
	"fmt"
	gotoken "go/token"

	"github.com/dcaiafa/loxlex/simplelexer"
)

type lexer struct {
	lexer *simplelexer.Lexer

	stashed  Token
	eolToken bool

	// last has the last three tokens that ReadToken returned, the newest last. See
	// isErrorIs.
	last [3]Token

	// pseudoVars is the set of `$name` pseudo-variables the text may use, and nil
	// when it may use none, which is the case of every ordinary program. A non-nil
	// set, even an empty one, says the text is a debugger expression. See
	// dollarID.
	pseudoVars map[string]bool

	// discardLine is set right after a token (a `$name`, or the `is` of
	// `error.is`) was turned into an error. The lexer's own recovery from an error
	// drops the rest of the line, and this does the same for the tokens that
	// follow that one on its line.
	discardLine bool
}

// newLexer returns the lexer of input. pseudoVars is nil for an ordinary program,
// and for a debugger expression the set of the `$name` pseudo-variables it may use.
func newLexer(
	file *gotoken.File,
	filename string,
	input []byte,
	pseudoVars map[string]bool,
) *lexer {
	return &lexer{
		lexer: simplelexer.New(simplelexer.Config{
			StateMachine: new(_LexerStateMachine),
			File:         file,
			Input:        input,
		}),
		pseudoVars: pseudoVars,
	}
}

// errDollar is the lexical error of a `$` in a program. It has the text of the
// error the lexer gives for a character that starts no token.
var errDollar = errors.New("unexpected character '$'")

// isDollarID reports whether t is an identifier that starts with `$`, which only
// the grammar of the lexer allows: see dollarID.
func isDollarID(t Token) bool {
	return t.Type == ID && len(t.Str) > 0 && t.Str[0] == '$'
}

// dollarID decides what t, an identifier that starts with `$`, stands for.
//
// `$` is not valid in the identifiers of a program: there, `$name` is the
// lexical error it would be if the grammar had no token for it. In a debugger
// expression, `$name` remains an identifier if it is one of the pseudo-variables
// the expression may use, so that `$ret` is an ordinary reference to the parser,
// and any other is an error that names it. The names the compiler uses
// internally (`$exec`, `$iter`, `$global`) are not in the set, so an expression
// cannot reach them.
func (l *lexer) dollarID(t Token) Token {
	if l.pseudoVars[string(t.Str)] {
		return t
	}

	err := errDollar
	if l.pseudoVars != nil {
		err = fmt.Errorf("unknown debugger variable %s", t.Str)
	}

	l.discardLine = true
	return Token{
		Type: ERROR,
		Pos:  t.Pos,
		Err:  err,
	}
}

// errErrorIs is the error of `error.is`, which would otherwise be that of a keyword
// after a period, with nothing about what to write.
var errErrorIs = errors.New(`write "e is T" instead of "error.is(e, T)"`)

// isErrorIs reports whether t, the token that follows those of l.last, completes
// `error.is`. The keyword `is` is not valid after a period, so no program that
// parses has it. The `error` of `x.error.is` is a field, and not the package.
func (l *lexer) isErrorIs(t Token) bool {
	return t.Type == IS &&
		l.last[2].Type == PERIOD &&
		l.last[1].Type == ID && string(l.last[1].Str) == "error" &&
		l.last[0].Type != PERIOD
}

func (l *lexer) ReadToken() (Token, int) {
	var t Token

	for {
		if l.stashed.Type != 0 {
			t = l.stashed
			l.stashed.Type = 0
		} else {
			t, _ = l.lexer.ReadToken()
		}

		if l.discardLine {
			switch t.Type {
			case NEWLINE:
				l.discardLine = false
				continue
			case EOF:
				l.discardLine = false
			case ERROR:
				// The lexer has already skipped to the next line.
				l.discardLine = false
				continue
			default:
				continue
			}
		}

		if isDollarID(t) {
			t = l.dollarID(t)
		}

		if l.isErrorIs(t) {
			l.discardLine = true
			t = Token{
				Type: ERROR,
				Pos:  t.Pos,
				Err:  errErrorIs,
			}
		}

		switch t.Type {
		case NEWLINE, EOF:
			if l.eolToken {
				l.eolToken = false
				l.stashed = t
				t = Token{
					Type: SEMICOLON,
					Pos:  l.stashed.Pos,
				}
			}

		case CPAREN,
			CBRACKET,
			CCURLY,
			EXPAND,
			FSTR_CLOSE,
			EXEC_CLOSE,
			NUMBER,
			STRING,
			RAW_STRING,
			ID,
			TRUE,
			FALSE,
			BREAK,
			CONTINUE,
			RETURN,
			REGEX,
			CHAR,
			INC,
			DEC,
			NIL,
			FORMAT,
			QUESTION_MARK:
			l.eolToken = true

		default:
			l.eolToken = false
		}

		if t.Type != NEWLINE {
			break
		}
	}

	l.last = [3]Token{l.last[1], l.last[2], t}
	return t, t.Type
}
