package parser

// Class says how a token is highlighted.
type Class int

const (
	ClassNone Class = iota // A name, punctuation, a line break.
	ClassKeyword
	ClassString // A string of any kind, or a part of one: regex, f-string, exec literal.
	ClassNumber
	ClassComment // The shebang line. Comments are not tokens (see Tokens).
)

// ClassOf returns the class of a token, given its type, which is one of the token constants of this
// package (see Span). The tools that highlight source code share it, so that the language has one
// list of its keywords for them (specs/docs-tui.md, sections 7.6 and 8). A type that is not
// highlighted, or that is of no token, is ClassNone.
func ClassOf(typ int) Class {
	switch typ {
	case AND, BREAK, CATCH, CONTINUE, DEFER, ELSE, FALSE,
		FOR, FUNC, IF, IMPORT, IS, MATCH, NIL, NOT, OR, RETURN,
		THROW, TRUE, TRY, VAR, WHILE, YIELD,
		INFO, PARAM, FLAG:
		return ClassKeyword
	case NUMBER:
		return ClassNumber
	case STRING, RAW_STRING, CHAR, REGEX,
		FSTR_OPEN, FBSTR_LITERAL, FBSTR_ESC_LITERAL, FSTR_CLOSE,
		EXEC_OPEN, EXEC_HOME, EXEC_LITERAL, EXEC_CLOSE,
		EXEC_DQUOTE_LITERAL, EXEC_SQUOTE_LITERAL:
		return ClassString
	case SHEBANG:
		return ClassComment
	}
	return ClassNone
}
