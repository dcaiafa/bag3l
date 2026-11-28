package dapserver

import (
	"encoding/hex"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// numberLiteral is a number as the lexer of the language has it (NUMBER in
// parser/lexer.lox), with an optional sign, which in a program is an operator.
var numberLiteral = regexp.MustCompile(`^[+-]?(0|[1-9][0-9]*)(\.[0-9]+)?$`)

// parseLiteral returns the value of a literal that a client typed as the new value of
// a variable: nil, true, false, a decimal number (an int, or a float if it has a
// fraction) or a string in double quotes, with the escapes that the language's strings
// have. It is the whole of what setVariable takes until expressions can be evaluated in
// the frame of the variable (spec 10.3), and the error for anything else says so.
//
// The text of a string in a variable's value, as variables shows it (spec 10.2), is
// such a literal, so a client that lets the user edit a value in place gets back what
// it can send.
func parseLiteral(text string) (vm.Value, error) {
	text = strings.TrimSpace(text)
	switch text {
	case "nil":
		return nil, nil
	case "true":
		return vm.NewBool(true), nil
	case "false":
		return vm.NewBool(false), nil
	}

	if numberLiteral.MatchString(text) {
		if !strings.Contains(text, ".") {
			n, err := strconv.ParseInt(text, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("the number %s is out of the range of an int", text)
			}
			return vm.NewInt(n), nil
		}
		f, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return nil, fmt.Errorf("the number %s is out of the range of a float", text)
		}
		return vm.NewFloat(f), nil
	}

	if strings.HasPrefix(text, `"`) {
		s, err := unquoteString(text)
		if err != nil {
			return nil, fmt.Errorf("%s is not a string literal: %w", text, err)
		}
		return vm.NewString(s), nil
	}

	return nil, &RequestError{
		Message:  "unsupported value",
		Format:   fmt.Sprintf("cannot assign %s: only a literal can be assigned for now (nil, true, false, a number or a quoted string)", text),
		ShowUser: true,
	}
}

// unquoteString returns the string that the literal in double quotes, text, stands
// for. Its escapes are \n, \r, \t, \", \\ and \xHH, which is one byte, the escapes of
// the language's strings (parser/lexer.lox, QStr).
func unquoteString(text string) (string, error) {
	if len(text) < 2 || text[len(text)-1] != '"' {
		return "", fmt.Errorf("the closing quote is missing")
	}
	body := text[1 : len(text)-1]

	var b strings.Builder
	for i := 0; i < len(body); i++ {
		c := body[i]
		switch c {
		case '"':
			return "", fmt.Errorf("a quote inside the string must be escaped")
		case '\n', '\r':
			return "", fmt.Errorf("a string cannot span lines")
		case '\\':
			i++
			if i == len(body) {
				return "", fmt.Errorf("the string ends with a backslash")
			}
			switch body[i] {
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			case '"', '\\':
				b.WriteByte(body[i])
			case 'x':
				if i+2 >= len(body) {
					return "", fmt.Errorf(`\x needs two hexadecimal digits`)
				}
				raw, err := hex.DecodeString(body[i+1 : i+3])
				if err != nil {
					return "", fmt.Errorf(`\x needs two hexadecimal digits`)
				}
				b.Write(raw)
				i += 2
			default:
				return "", fmt.Errorf(`invalid escape sequence \%c`, body[i])
			}
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), nil
}
