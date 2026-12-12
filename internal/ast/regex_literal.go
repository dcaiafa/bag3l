package ast

import (
	"regexp"

	"github.com/dcaiafa/bag3l/internal/vm"
)

type RegexLiteral struct {
	PosImpl

	RegexDef string

	// regex is set by the Check pass, so that an invalid regular expression stops
	// the compilation before Emit. Code that is emitted for a failed literal would
	// be missing its operand.
	regex *regexp.Regexp
}

func (l *RegexLiteral) isExpr() {}

func (l *RegexLiteral) RunPass(ctx *Context, pass Pass) {
	switch pass {
	case Check:
		regexDef := l.RegexDef[2 : len(l.RegexDef)-1]
		r, err := regexp.Compile(regexDef)
		if err != nil {
			ctx.Failf(l.Pos(), "Invalid regular expression: %v", err)
			return
		}
		l.regex = r

	case Emit:
		idxLiteral := ctx.Emitter().AddLiteral(vm.NewRegex(l.regex))
		ctx.Emitter().Emit(l.Pos(), vm.OpLoadLiteral, uint32(idxLiteral), 0)
	}
}
