package parser

import (
	"fmt"
	gotoken "go/token"

	"github.com/dcaiafa/loxlex/simplelexer"
)

type lexer struct {
	lexer *simplelexer.Lexer

	stashed  Token
	eolToken bool

	// pseudoVars is the set of `$name` pseudo-variables the text may use, and nil
	// when it may use none, which is the case of every ordinary program. A non-nil
	// set, even an empty one, says the text is a debugger expression. See
	// debuggerVariable.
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
	return &lexer{
		lexer: simplelexer.New(simplelexer.Config{
			StateMachine: &stateMachine{debugger: pseudoVars != nil},
			File:         file,
			Input:        input,
		}),
		pseudoVars: pseudoVars,
	}
}

// stateMachine is the state machine Lox generated for the lexer, with one
// difference: unless the text is a debugger expression, `$` is not allowed to start
// a token.
//
// `$name` is the DBGVAR token of the lexer, for the debugger expressions that
// name its pseudo-variables. In a program it must remain what it has always been,
// a lexical error at the `$`, and it must go through the error recovery of the
// lexer the way any other does, which does not read what follows `$` as tokens but
// skips the rest of the line. The state machine refuses the `$` in the place the
// tables had no transition for it before there was a DBGVAR, the start of a token
// in the default mode, and the lexer does the rest as it always did.
type stateMachine struct {
	_LexerStateMachine

	// debugger says the text is a debugger expression, and `$` may start a token.
	debugger bool
}

// PushRune implements simplelexer.StateMachine.
func (m *stateMachine) PushRune(r rune) int {
	if r == '$' && !m.debugger && m.atTokenStart() {
		return _lexerError
	}
	return m._LexerStateMachine.PushRune(r)
}

// atTokenStart reports whether the machine is about to read the first rune of a
// token of the default mode, the only mode that has DBGVAR, which is where it
// stands when it is new, after it has accepted or discarded something and after
// the lexer recovered from an error.
func (m *stateMachine) atTokenStart() bool {
	inDefaultMode := m.mode == nil || &m.mode[0] == &_lexerMode0[0]
	return inDefaultMode && m.state == 0
}

// debuggerVariable decides what the DBGVAR token t, a `$name` in a debugger
// expression, stands for.
//
// It is an identifier named `$name` if name is one of the pseudo-variables the
// expression may use, so that `$ret` is an ordinary reference to the parser. Any
// other `$name` is an error that names it. The names the compiler uses internally
// (`$exec`, `$iter`, `$global`) are not in the set, so an expression cannot reach
// them.
func (l *lexer) debuggerVariable(t Token) Token {
	if l.pseudoVars[string(t.Str)] {
		t.Type = ID
		return t
	}

	l.discardLine = true
	return Token{
		Type: ERROR,
		Pos:  t.Pos,
		Err:  fmt.Errorf("unknown debugger variable %s", t.Str),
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

		// Only a debugger expression has DBGVAR tokens: see stateMachine.
		if t.Type == DBGVAR {
			t = l.debuggerVariable(t)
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
