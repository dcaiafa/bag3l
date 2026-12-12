package parser

import (
	"errors"
	"fmt"
	gotoken "go/token"

	"github.com/dcaiafa/loxlex/simplelexer"
)

type lexer struct {
	lexer *simplelexer.Lexer

	// sm is the state machine of lexer, which knows the literal that is open.
	sm *_LexerStateMachine

	// openers are the positions of the format strings and the exec literals
	// that are open, innermost last. The text of each is lexed in several tokens,
	// so the lexer cannot tell where one started once it is at its end.
	openers []gotoken.Pos

	// eofChecked is set once the end of the input was checked for an open
	// literal, so that the EOF that follows the error is returned as it is.
	eofChecked bool

	stashed  Token
	eolToken bool

	// pseudoVars is the set of `$name` pseudo-variables the text may use, and nil
	// when it may use none, which is the case of every ordinary program. A non-nil
	// set, even an empty one, says the text is a debugger expression. See
	// dollarID.
	pseudoVars map[string]bool

	// discardLine is set right after a `$name` was turned into an error. The
	// lexer's own recovery from an error drops the rest of the line, and this
	// does the same for the tokens that follow `$name` on its line.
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
	sm := new(_LexerStateMachine)
	return &lexer{
		lexer: simplelexer.New(simplelexer.Config{
			StateMachine: sm,
			File:         file,
			Input:        input,
		}),
		sm:         sm,
		pseudoVars: pseudoVars,
	}
}

// Indexes into _lexerModes. The generator numbers the modes by name, not in the
// order lexer.lox declares them; the tests of the unterminated literals fail if
// that changes.
const (
	modeExec = iota + 1
	modeExecDQuote
	modeExecSQuote
	modeFStr
	modeQStr
	modeRawString
)

// openLiteral returns the lexical error for the literal that is still open in
// the state machine, or an error token of type EOF if none is. The underlying
// lexer does not look: at the end of the input it drops the fragment it was
// reading and the modes that are open. eof is the EOF token it returned, whose
// position is that of the fragment, which is where the literal starts if it is a
// quoted one.
func (l *lexer) openLiteral(eof Token) Token {
	// After a lexical error the state machine is reset, and what is left in the
	// stack is stale.
	if l.sm.mode == nil {
		return eof
	}

	// The state machine is in the default mode inside the '{' of a format string
	// or an exec literal, so the literal is the innermost mode of the stack that
	// is not the default.
	kind := modeKind(l.sm.mode)
	for i := len(l.sm.modeStack) - 1; kind < 0 && i >= 0; i-- {
		kind = modeKind(l.sm.modeStack[i])
	}

	pos := eof.Pos
	if (kind == modeExec || kind == modeFStr) && len(l.openers) > 0 {
		pos = l.openers[len(l.openers)-1]
	}

	var msg string
	switch kind {
	case modeExec:
		msg = "unterminated exec literal"
	case modeFStr:
		msg = "unterminated format string literal"
	case modeQStr, modeExecDQuote, modeExecSQuote:
		msg = "unterminated string literal"
	case modeRawString:
		msg = "unterminated raw string literal"
	default:
		return eof
	}

	return Token{Type: ERROR, Pos: pos, Err: errors.New(msg)}
}

// modeKind returns which of the modes in _lexerModes mode is, or -1 for the
// default mode.
func modeKind(mode []uint32) int {
	for i := modeExec; i <= modeRawString; i++ {
		if &mode[0] == &_lexerModes[i][0] {
			return i
		}
	}
	return -1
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

// trackOpeners maintains openers with the token t, which the underlying lexer
// returned.
func (l *lexer) trackOpeners(t Token) {
	switch t.Type {
	case FSTR_OPEN, EXEC_OPEN:
		l.openers = append(l.openers, t.Pos)
	case FSTR_CLOSE, EXEC_CLOSE:
		if len(l.openers) > 0 {
			l.openers = l.openers[:len(l.openers)-1]
		}
	}
}

func (l *lexer) ReadToken() (Token, int) {
	var t Token

	for {
		if l.stashed.Type != 0 {
			t = l.stashed
			l.stashed.Type = 0
		} else {
			t, _ = l.lexer.ReadToken()
			if t.Type == EOF && !l.eofChecked {
				l.eofChecked = true
				t = l.openLiteral(t)
			}
			l.trackOpeners(t)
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
			QUESTION_MARK:
			l.eolToken = true

		default:
			l.eolToken = false
		}

		if t.Type != NEWLINE {
			break
		}
	}

	return t, t.Type
}
