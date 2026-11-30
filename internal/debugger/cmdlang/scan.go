package cmdlang

import (
	"fmt"
	"strconv"
	"strings"
)

// This file holds the small lexical scanner the rest of the package is built
// on. Commands are never tokenized into a tree: the scanner only has to know
// where an expression ends, so it can tell which `;` and `#` are the
// debugger's and which belong to an expression. It understands the literal
// forms of the Bag3l lexer (internal/parser/lexer.lox) and nothing else:
//
//	"text"      string; backslash escapes the next byte
//	`text`      raw string; also the body of the regex literal r`re`
//	f"a{expr}"  format string; {expr} nests to any depth
//	e`a {expr}` exec literal; "…" and '…' parts, {expr} interpolation
//	'c'         char literal
//
// plus the three bracket pairs () [] {}. The package does not import the
// parser: it would pull the whole compiler into the debugger client.
//
// Commands are single-line, so no literal may span a line. This is narrower
// than the Bag3l lexer, which lets raw strings and exec literals contain
// newlines; an expression that needs one can use the "\n" escape instead.

// isSpace reports whether b separates words. Only ASCII blanks count: the
// Unicode-aware helpers of package strings would disagree with the word
// splitting below about, say, a no-break space.
func isSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\r'
}

func isIdentStart(b byte) bool {
	return b == '_' || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func isIdentChar(b byte) bool {
	return isIdentStart(b) || (b >= '0' && b <= '9')
}

func isDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

// trimSpace trims ASCII blanks from both ends of s.
func trimSpace(s string) string {
	start := 0
	for start < len(s) && isSpace(s[start]) {
		start++
	}
	end := len(s)
	for end > start && isSpace(s[end-1]) {
		end--
	}
	return s[start:end]
}

// skipSpace returns the index of the first non-blank byte of s at or after i.
func skipSpace(s string, i int) int {
	for i < len(s) && isSpace(s[i]) {
		i++
	}
	return i
}

// cutWord splits s, which has no leading blanks, into its first word and the
// text after it with the blanks in between removed.
func cutWord(s string) (word, rest string) {
	end := 0
	for end < len(s) && !isSpace(s[end]) {
		end++
	}
	return s[:end], s[skipSpace(s, end):]
}

// isAllDigits reports whether s is one or more decimal digits.
func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isDigit(s[i]) {
			return false
		}
	}
	return true
}

// parseNumber parses a decimal number written with digits only: no sign, no
// blanks, no separators. what names the quantity in the error message.
func parseNumber(word string, min int, what string) (int, error) {
	if !isAllDigits(word) {
		return 0, fmt.Errorf("invalid %s %q", what, word)
	}
	n, err := strconv.Atoi(word)
	if err != nil {
		return 0, fmt.Errorf("%s %q is too large", what, word)
	}
	if n < min {
		return 0, fmt.Errorf("%s must be at least %d", what, min)
	}
	return n, nil
}

// lexError is a lexical problem found by scanExpr.
type lexError struct {
	Msg    string
	Offset int // byte offset in the scanned text where the problem starts
}

type ctxKind byte

const (
	ctxParen   ctxKind = iota // after "(": ")" closes it
	ctxBracket                // after "[": "]" closes it
	ctxBrace                  // after "{": "}" closes it
	ctxInterp                 // "{" inside f"…" or e`…`: "}" returns to the literal
	ctxFStr                   // inside f"…"
	ctxExec                   // inside e`…`
)

type ctxEntry struct {
	Kind   ctxKind
	Offset int
}

func (k ctxKind) closes(c byte) bool {
	switch k {
	case ctxParen:
		return c == ')'
	case ctxBracket:
		return c == ']'
	case ctxBrace, ctxInterp:
		return c == '}'
	default:
		return false
	}
}

// scanExpr walks s from start as Bag3l expression text. It calls visit, if
// not nil, for every byte that is not inside a string literal, with the
// number of open brackets and interpolations at that byte; a depth of 0 is
// "top level". If visit returns true the walk stops before that byte. The
// first lexical problem is reported (an unterminated literal, a bracket that
// is never closed or a closer with nothing to close) and the walk goes on
// regardless, treating the offending byte as ordinary text, so that the
// returned end is always usable.
//
// It returns the index where the walk stopped: len(s) if visit never asked
// to stop. Nesting is tracked with an explicit stack rather than recursion,
// so hostile input cannot exhaust the goroutine stack.
func scanExpr(s string, start int, visit func(i int, c byte, depth int) bool) (end int, lerr *lexError) {
	var stack []ctxEntry
	fail := func(msg string, offset int) {
		if lerr == nil {
			lerr = &lexError{Msg: msg, Offset: offset}
		}
	}

	i := start
	n := len(s)
loop:
	for i < n {
		c := s[i]

		if len(stack) > 0 {
			switch stack[len(stack)-1].Kind {
			case ctxFStr:
				switch c {
				case '\\':
					i += 2
				case '"':
					stack = stack[:len(stack)-1]
					i++
				case '{':
					stack = append(stack, ctxEntry{Kind: ctxInterp, Offset: i})
					i++
				default:
					i++
				}
				continue

			case ctxExec:
				// Outside quotes, an exec literal has no escapes: a backslash
				// is an ordinary character of a word.
				switch c {
				case '`':
					stack = stack[:len(stack)-1]
					i++
				case '"', '\'':
					j, ok := skipQuoted(s, i, c)
					if !ok {
						fail("unterminated string literal", i)
					}
					i = j
				case '{':
					stack = append(stack, ctxEntry{Kind: ctxInterp, Offset: i})
					i++
				default:
					i++
				}
				continue
			}
		}

		if visit != nil && visit(i, c, len(stack)) {
			break loop
		}

		switch c {
		case '"':
			j, ok := skipQuoted(s, i, c)
			if !ok {
				fail("unterminated string literal", i)
			}
			i = j
		case '`':
			j := strings.IndexByte(s[i+1:], '`')
			if j < 0 {
				fail("unterminated string literal", i)
				i = n
			} else {
				i += j + 2
			}
		case '\'':
			i = skipCharLiteral(s, i)
		case 'f':
			if i+1 < n && s[i+1] == '"' && !followsIdent(s, i) {
				stack = append(stack, ctxEntry{Kind: ctxFStr, Offset: i})
				i += 2
			} else {
				i++
			}
		case 'e':
			if i+1 < n && s[i+1] == '`' && !followsIdent(s, i) {
				stack = append(stack, ctxEntry{Kind: ctxExec, Offset: i})
				i += 2
			} else {
				i++
			}
		case '(':
			stack = append(stack, ctxEntry{Kind: ctxParen, Offset: i})
			i++
		case '[':
			stack = append(stack, ctxEntry{Kind: ctxBracket, Offset: i})
			i++
		case '{':
			stack = append(stack, ctxEntry{Kind: ctxBrace, Offset: i})
			i++
		case ')', ']', '}':
			if len(stack) > 0 && stack[len(stack)-1].Kind.closes(c) {
				stack = stack[:len(stack)-1]
			} else {
				fail(fmt.Sprintf("unexpected %q", string(c)), i)
			}
			i++
		default:
			i++
		}
	}

	if len(stack) > 0 {
		top := stack[len(stack)-1]
		switch top.Kind {
		case ctxFStr, ctxExec:
			fail("unterminated string literal", top.Offset)
		case ctxParen:
			fail(`unclosed "("`, top.Offset)
		case ctxBracket:
			fail(`unclosed "["`, top.Offset)
		default:
			fail(`unclosed "{"`, top.Offset)
		}
	}

	if i > n {
		i = n
	}
	return i, lerr
}

// skipQuoted returns the index after the string literal that starts at s[i]
// (a quote byte q) and whether it was terminated. A backslash escapes the
// byte after it. An unterminated literal extends to the end of s.
func skipQuoted(s string, i int, q byte) (int, bool) {
	j := i + 1
	for j < len(s) {
		switch s[j] {
		case '\\':
			j += 2
		case q:
			return j + 1, true
		default:
			j++
		}
	}
	return len(s), false
}

// skipCharLiteral returns the index after the char literal that starts at
// s[i], or i+1 if no char literal starts there. The accepted shapes are the
// ones of the lexer's CHAR token. A quote that does not start one is left as
// ordinary text; reporting it is the job of the debuggee's compiler.
func skipCharLiteral(s string, i int) int {
	n := len(s)
	j := i + 1
	if j >= n {
		return j
	}
	if s[j] == '\\' {
		if j+2 < n && strings.IndexByte("nrt'\\", s[j+1]) >= 0 && s[j+2] == '\'' {
			return j + 3
		}
		return i + 1
	}
	k := j
	for k < n && s[k] != '\'' && s[k] != '\r' && s[k] != '\n' && s[k] != '\\' {
		k++
	}
	if k > j && k < n && s[k] == '\'' {
		return k + 1
	}
	return i + 1
}

// followsIdent reports whether the byte at s[i] continues an identifier that
// started earlier, which decides whether the f of f" or the e of e` opens a
// literal (it only does at the start of a token).
func followsIdent(s string, i int) bool {
	return i > 0 && (isIdentChar(s[i-1]) || s[i-1] == '$')
}
