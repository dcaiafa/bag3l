package ast

import "github.com/dcaiafa/bag3l/internal/token"

// Ident is an identifier of the source, or a name that the compiler
// synthesizes. A synthesized name has no position.
type Ident struct {
	Name string
	Pos  token.Pos
}
