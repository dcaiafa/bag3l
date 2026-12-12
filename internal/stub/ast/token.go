package ast

import "github.com/dcaiafa/bag3l/internal/token"

// Token is a token of the stubgen source, reduced to the fields that stubgen
// reads: its text, with the quotes and the escape sequences of a string
// already resolved, and its position.
type Token struct {
	Pos token.Pos
	Str string
}
