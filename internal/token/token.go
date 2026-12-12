package token

import (
	"fmt"
)

type Pos struct {
	Filename string
	Line     int
	Col      int
}

func (p *Pos) String() string {
	return fmt.Sprintf("%v:%v:%v", p.Filename, p.Line, p.Col)
}
