package parser

import (
	_i0 "github.com/dcaiafa/bag3l/internal/stub/ast"
	_i1 "github.com/dcaiafa/bag3l/internal/token"
)

var _rules = []int32{
	0, 1, 1, 2, 3, 4, 4, 4, 4, 4, 5, 6, 7, 8,
	9, 10, 11, 12, 12, 13, 14, 14, 14, 14, 14, 14, 14, 14,
	15, 16, 17, 17, 17, 18, 19, 19, 20, 20, 21, 21, 22, 22,
	23, 23, 24, 24, 25, 25, 26, 26, 27, 27, 28, 28, 29, 29,
	30, 30, 31, 31,
}

var _termCounts = []int32{
	1, 1, 1, 2, 2, 1, 1, 1, 1, 1, 5, 1, 3, 5,
	2, 3, 2, 3, 1, 6, 1, 1, 1, 1, 1, 1, 1, 1,
	4, 2, 3, 1, 2, 2, 1, 1, 1, 0, 2, 1, 1, 0,
	2, 1, 1, 0, 1, 0, 3, 1, 1, 0, 1, 0, 1, 0,
	3, 1, 1, 0,
}

var _actions = []int32{
	86, 91, 94, 99, 112, 115, 118, 121, 138, 141, 144, 147, 160, 173,
	176, 189, 202, 215, 228, 241, 260, 279, 292, 94, 295, 298, 307, 310,
	313, 316, 319, 322, 325, 328, 331, 334, 347, 372, 375, 388, 393, 400,
	407, 420, 94, 292, 425, 430, 433, 438, 451, 464, 467, 472, 475, 480,
	485, 508, 531, 544, 561, 574, 579, 582, 601, 292, 604, 609, 612, 292,
	292, 625, 638, 651, 664, 671, 94, 676, 681, 686, 691, 696, 709, 292,
	714, 727, 4, 1, 1, 4, 2, 2, 0, -2, 4, 19, 19, 18,
	20, 12, 2, 6, 0, -37, 3, 7, 8, 8, 6, 9, 5, 10,
	2, 0, 2147483647, 2, 0, -1, 2, 20, 22, 16, 2, 26, 3, 27,
	20, 28, 8, 29, 7, 30, 4, 31, 6, 32, 5, 33, 2, 20,
	23, 2, 20, 24, 2, 20, 25, 12, 2, -5, 0, -5, 3, -5,
	8, -5, 6, -5, 5, -5, 12, 2, -39, 0, -39, 3, -39, 8,
	-39, 6, -39, 5, -39, 2, 0, -3, 12, 2, 6, 0, -36, 3,
	7, 8, 8, 6, 9, 5, 10, 12, 2, -9, 0, -9, 3, -9,
	8, -9, 6, -9, 5, -9, 12, 2, -6, 0, -6, 3, -6, 8,
	-6, 6, -6, 5, -6, 12, 2, -8, 0, -8, 3, -8, 8, -8,
	6, -8, 5, -8, 12, 2, -7, 0, -7, 3, -7, 8, -7, 6,
	-7, 5, -7, 18, 16, -35, 2, -35, 15, -35, 13, -35, 0, -35,
	3, -35, 8, -35, 6, -35, 5, -35, 18, 16, -34, 2, -34, 15,
	-34, 13, -34, 0, -34, 3, -34, 8, -34, 6, -34, 5, -34, 12,
	2, -4, 0, -4, 3, -4, 8, -4, 6, -4, 5, -4, 2, 20,
	36, 2, 10, 39, 8, 20, -45, 19, -45, 12, 40, 18, -45, 2,
	14, -21, 2, 14, -22, 2, 14, -20, 2, 14, -23, 2, 14, -24,
	2, 14, -25, 2, 14, -26, 2, 14, -27, 2, 14, 43, 12, 2,
	-38, 0, -38, 3, -38, 8, -38, 6, -38, 5, -38, 24, 11, -59,
	16, -59, 2, -59, 15, -59, 0, -59, 9, -59, 3, -59, 20, -59,
	8, -59, 17, 56, 6, -59, 5, -59, 2, 9, 44, 12, 2, -12,
	0, -12, 3, -12, 8, -12, 6, -12, 5, -12, 4, 11, -41, 20,
	45, 6, 20, -44, 19, -44, 18, -44, 6, 20, 49, 19, 19, 18,
	20, 12, 2, -15, 0, -15, 3, -15, 8, -15, 6, -15, 5, -15,
	4, 15, -47, 20, 54, 4, 11, -43, 20, -43, 2, 11, 60, 4,
	11, -40, 20, 45, 12, 2, -18, 0, -18, 3, -18, 8, -18, 6,
	-18, 5, -18, 12, 2, -16, 0, -16, 3, -16, 8, -16, 6, -16,
	5, -16, 2, 13, 62, 4, 16, 67, 15, -46, 2, 15, 63, 4,
	21, 64, 20, -53, 4, 16, -49, 15, -49, 22, 11, -58, 16, -58,
	2, -58, 15, -58, 0, -58, 9, -58, 3, -58, 20, -58, 8, -58,
	6, -58, 5, -58, 22, 11, -33, 16, -33, 2, -33, 15, -33, 0,
	-33, 9, -33, 3, -33, 20, -33, 8, -33, 6, -33, 5, -33, 12,
	2, -10, 0, -10, 3, -10, 8, -10, 6, -10, 5, -10, 16, 16,
	-11, 2, -11, 15, -11, 0, -11, 3, -11, 8, -11, 6, -11, 5,
	-11, 12, 2, -13, 0, -13, 3, -13, 8, -13, 6, -13, 5, -13,
	4, 11, -14, 20, -14, 2, 20, 68, 18, 2, -51, 21, 69, 0,
	-51, 3, -51, 20, 36, 8, -51, 14, 70, 6, -51, 5, -51, 2,
	20, -52, 4, 11, -42, 20, -42, 2, 20, 54, 12, 2, -17, 0,
	-17, 3, -17, 8, -17, 6, -17, 5, -17, 12, 2, -50, 0, -50,
	3, -50, 8, -50, 6, -50, 5, -50, 12, 2, -19, 0, -19, 3,
	-19, 8, -19, 6, -19, 5, -19, 12, 2, -31, 0, -31, 3, -31,
	8, -31, 6, -31, 5, -31, 6, 16, -55, 15, -55, 9, 76, 4,
	16, -48, 15, -48, 4, 16, -54, 15, -54, 4, 16, -28, 15, -28,
	4, 16, 83, 15, 84, 4, 16, -57, 15, -57, 12, 2, -32, 0,
	-32, 3, -32, 8, -32, 6, -32, 5, -32, 4, 16, -29, 15, -29,
	12, 2, -30, 0, -30, 3, -30, 8, -30, 6, -30, 5, -30, 4,
	16, -56, 15, -56,
}

var _goto = []int32{
	86, 93, 94, 97, 93, 93, 93, 114, 93, 93, 93, 93, 93, 93,
	117, 93, 93, 93, 93, 93, 93, 93, 130, 133, 93, 136, 93, 93,
	93, 93, 93, 93, 93, 93, 93, 93, 141, 93, 93, 144, 93, 151,
	93, 156, 163, 168, 93, 93, 171, 93, 93, 93, 93, 93, 174, 93,
	93, 93, 93, 93, 93, 93, 93, 177, 93, 184, 93, 187, 93, 190,
	193, 93, 93, 93, 198, 93, 203, 93, 93, 93, 93, 93, 93, 208,
	93, 93, 6, 3, 3, 1, 4, 2, 5, 0, 2, 19, 21, 16,
	5, 11, 4, 12, 20, 13, 21, 14, 13, 15, 7, 16, 8, 17,
	10, 18, 2, 14, 34, 12, 5, 11, 4, 35, 13, 15, 7, 16,
	8, 17, 10, 18, 2, 18, 37, 2, 19, 38, 4, 24, 41, 11,
	42, 2, 31, 57, 6, 9, 46, 22, 47, 23, 48, 4, 12, 50,
	19, 51, 6, 26, 52, 25, 53, 15, 55, 4, 6, 58, 19, 59,
	2, 18, 61, 2, 9, 66, 2, 28, 65, 6, 17, 71, 27, 72,
	18, 73, 2, 18, 74, 2, 15, 75, 2, 18, 81, 4, 30, 79,
	18, 80, 4, 16, 77, 29, 78, 4, 6, 82, 19, 59, 2, 18,
	85,
}

type _Bounds struct {
	Begin Token
	End   Token
	Empty bool
}

func _cast[T any](v any) T {
	cv, _ := v.(T)
	return cv
}

type Error struct {
	Token    Token
	Expected []int
}

func _Find(table []int32, y, x int32) (int32, bool) {
	i := int(table[int(y)])
	count := int(table[i])
	i++
	end := i + count
	for ; i < end; i += 2 {
		if table[i] == x {
			return table[i+1], true
		}
	}
	return 0, false
}

type _Lexer interface {
	ReadToken() (Token, int)
}

type _item struct {
	State int32
	Sym   any
}

type lox struct {
	_lex   _Lexer
	_stack _Stack[_item]

	_la    int
	_lasym any

	_qla    int
	_qlasym any
}

func (p *parser) parse(lex _Lexer) bool {
	const accept = 2147483647

	p._lex = lex
	p._qla = -1
	p._stack.Push(_item{})

	p._readToken()

	for {
		topState := p._stack.Peek(0).State
		action, ok := _Find(_actions, topState, int32(p._la))
		if !ok {
			if !p._recover() {
				return false
			}
			continue
		}
		if action == accept {
			break
		} else if action >= 0 { // shift
			p._stack.Push(_item{
				State: action,
				Sym:   p._lasym,
			})
			p._readToken()
		} else { // reduce
			prod := -action
			termCount := _termCounts[int(prod)]
			rule := _rules[int(prod)]
			res := p._act(prod)
			p._stack.Pop(int(termCount))
			topState = p._stack.Peek(0).State
			nextState, _ := _Find(_goto, topState, rule)
			p._stack.Push(_item{
				State: nextState,
				Sym:   res,
			})
		}
	}

	return true
}

// recoverLookahead can be called during an error production action (an action
// for a production that has a @error term) to recover the lookahead that was
// possibly lost in the process of reducing the error production.
func (p *parser) recoverLookahead(typ int, tok Token) {
	if p._qla != -1 {
		panic("recovered lookahead already pending")
	}

	p._qla = p._la
	p._qlasym = p._lasym
	p._la = typ
	p._lasym = tok
}

func (p *parser) _readToken() {
	if p._qla != -1 {
		p._la = p._qla
		p._lasym = p._qlasym
		p._qla = -1
		p._qlasym = nil
		return
	}

	p._lasym, p._la = p._lex.ReadToken()
	if p._la == ERROR {
		p._lasym = p._makeError()
	}
}

func (p *parser) _recover() bool {
	errSym, ok := p._lasym.(Error)
	if !ok {
		errSym = p._makeError()
	}

	for p._la == ERROR {
		p._readToken()
	}

	for {
		save := p._stack

		for len(p._stack) >= 1 {
			state := p._stack.Peek(0).State

			for {
				action, ok := _Find(_actions, state, int32(ERROR))
				if !ok {
					break
				}

				if action < 0 {
					prod := -action
					rule := _rules[int(prod)]
					state, _ = _Find(_goto, state, rule)
					continue
				}

				state = action

				_, ok = _Find(_actions, state, int32(p._la))
				if !ok {
					break
				}

				p._qla = p._la
				p._qlasym = p._lasym
				p._la = ERROR
				p._lasym = errSym
				return true
			}

			p._stack.Pop(1)
		}

		if p._la == EOF {
			return false
		}

		p._stack = save
		p._readToken()
	}
}

func (p *parser) _makeError() Error {
	e := Error{
		Token: p._lasym.(Token),
	}

	// Compile list of allowed tokens at this state.
	// See _Find for the format of the _actions table.
	s := p._stack.Peek(0).State
	i := int(_actions[int(s)])
	count := int(_actions[i])
	i++
	end := i + count
	for ; i < end; i += 2 {
		e.Expected = append(e.Expected, int(_actions[i]))
	}

	return e
}

func (p *parser) _act(prod int32) any {
	switch prod {
	case 1:
		return p.on_s(
			_cast[*_i0.Unit](p._stack.Peek(0).Sym),
		)
	case 2:
		return p.on_s__error(
			_cast[Error](p._stack.Peek(0).Sym),
		)
	case 3:
		return p.on_unit(
			_cast[*_i0.Unit](p._stack.Peek(1).Sym),
			_cast[[]_i0.AST](p._stack.Peek(0).Sym),
		)
	case 4:
		return p.on_package(
			_cast[Token](p._stack.Peek(1).Sym),
			_cast[_i1.Token](p._stack.Peek(0).Sym),
		)
	case 5:
		return p.on_decl(
			_cast[_i0.AST](p._stack.Peek(0).Sym),
		)
	case 6:
		return p.on_decl(
			_cast[_i0.AST](p._stack.Peek(0).Sym),
		)
	case 7:
		return p.on_decl(
			_cast[_i0.AST](p._stack.Peek(0).Sym),
		)
	case 8:
		return p.on_decl(
			_cast[_i0.AST](p._stack.Peek(0).Sym),
		)
	case 9:
		return p.on_decl(
			_cast[_i0.AST](p._stack.Peek(0).Sym),
		)
	case 10:
		return p.on_const_decl(
			_cast[Token](p._stack.Peek(4).Sym),
			_cast[Token](p._stack.Peek(3).Sym),
			_cast[*_i0.TypeRef](p._stack.Peek(2).Sym),
			_cast[Token](p._stack.Peek(1).Sym),
			_cast[*_i0.ConstValue](p._stack.Peek(0).Sym),
		)
	case 11:
		return p.on_const_value(
			_cast[_i1.Token](p._stack.Peek(0).Sym),
		)
	case 12:
		return p.on_import_decl(
			_cast[Token](p._stack.Peek(2).Sym),
			_cast[Token](p._stack.Peek(1).Sym),
			_cast[_i1.Token](p._stack.Peek(0).Sym),
		)
	case 13:
		return p.on_struct_decl(
			_cast[Token](p._stack.Peek(4).Sym),
			_cast[Token](p._stack.Peek(3).Sym),
			_cast[Token](p._stack.Peek(2).Sym),
			_cast[[]*_i0.StructField](p._stack.Peek(1).Sym),
			_cast[Token](p._stack.Peek(0).Sym),
		)
	case 14:
		return p.on_struct_field(
			_cast[Token](p._stack.Peek(1).Sym),
			_cast[*_i0.TypeRef](p._stack.Peek(0).Sym),
		)
	case 15:
		return p.on_type_decl(
			_cast[Token](p._stack.Peek(2).Sym),
			_cast[Token](p._stack.Peek(1).Sym),
			_cast[*_i0.GoType](p._stack.Peek(0).Sym),
		)
	case 16:
		return p.on_go_type(
			_cast[Token](p._stack.Peek(1).Sym),
			_cast[*_i0.GoType](p._stack.Peek(0).Sym),
		)
	case 17:
		return p.on_simple_go_type__full(
			_cast[_i1.Token](p._stack.Peek(2).Sym),
			_cast[Token](p._stack.Peek(1).Sym),
			_cast[Token](p._stack.Peek(0).Sym),
		)
	case 18:
		return p.on_simple_go_type(
			_cast[Token](p._stack.Peek(0).Sym),
		)
	case 19:
		return p.on_func_decl(
			_cast[Token](p._stack.Peek(5).Sym),
			_cast[Token](p._stack.Peek(4).Sym),
			_cast[Token](p._stack.Peek(3).Sym),
			_cast[[]*_i0.FuncParam](p._stack.Peek(2).Sym),
			_cast[Token](p._stack.Peek(1).Sym),
			_cast[*funcRets](p._stack.Peek(0).Sym),
		)
	case 20:
		return p.on_func_name(
			_cast[Token](p._stack.Peek(0).Sym),
		)
	case 21:
		return p.on_func_name(
			_cast[Token](p._stack.Peek(0).Sym),
		)
	case 22:
		return p.on_func_name(
			_cast[Token](p._stack.Peek(0).Sym),
		)
	case 23:
		return p.on_func_name(
			_cast[Token](p._stack.Peek(0).Sym),
		)
	case 24:
		return p.on_func_name(
			_cast[Token](p._stack.Peek(0).Sym),
		)
	case 25:
		return p.on_func_name(
			_cast[Token](p._stack.Peek(0).Sym),
		)
	case 26:
		return p.on_func_name(
			_cast[Token](p._stack.Peek(0).Sym),
		)
	case 27:
		return p.on_func_name(
			_cast[Token](p._stack.Peek(0).Sym),
		)
	case 28:
		return p.on_func_param(
			_cast[Token](p._stack.Peek(3).Sym),
			_cast[Token](p._stack.Peek(2).Sym),
			_cast[*_i0.TypeRef](p._stack.Peek(1).Sym),
			_cast[*_i0.FuncParam](p._stack.Peek(0).Sym),
		)
	case 29:
		return p.on_func_param_default(
			_cast[Token](p._stack.Peek(1).Sym),
			_cast[*_i0.ConstValue](p._stack.Peek(0).Sym),
		)
	case 30:
		return p.on_func_rets__multi(
			_cast[Token](p._stack.Peek(2).Sym),
			_cast[[]*_i0.TypeRef](p._stack.Peek(1).Sym),
			_cast[Token](p._stack.Peek(0).Sym),
		)
	case 31:
		return p.on_func_rets__single(
			_cast[*_i0.TypeRef](p._stack.Peek(0).Sym),
		)
	case 32:
		return p.on_func_rets__variadic(
			_cast[Token](p._stack.Peek(1).Sym),
			_cast[*_i0.TypeRef](p._stack.Peek(0).Sym),
		)
	case 33:
		return p.on_type_ref(
			_cast[Token](p._stack.Peek(1).Sym),
			_cast[Token](p._stack.Peek(0).Sym),
		)
	case 34:
		return p.on_string(
			_cast[Token](p._stack.Peek(0).Sym),
		)
	case 35:
		return p.on_string(
			_cast[Token](p._stack.Peek(0).Sym),
		)
	case 36: // ZeroOrMore
		return _cast[[]_i0.AST](p._stack.Peek(0).Sym)
	case 37: // ZeroOrMore
		{
			var zero []_i0.AST
			return zero
		}
	case 38: // OneOrMore
		return append(
			_cast[[]_i0.AST](p._stack.Peek(1).Sym),
			_cast[_i0.AST](p._stack.Peek(0).Sym),
		)
	case 39: // OneOrMore
		return []_i0.AST{
			_cast[_i0.AST](p._stack.Peek(0).Sym),
		}
	case 40: // ZeroOrMore
		return _cast[[]*_i0.StructField](p._stack.Peek(0).Sym)
	case 41: // ZeroOrMore
		{
			var zero []*_i0.StructField
			return zero
		}
	case 42: // OneOrMore
		return append(
			_cast[[]*_i0.StructField](p._stack.Peek(1).Sym),
			_cast[*_i0.StructField](p._stack.Peek(0).Sym),
		)
	case 43: // OneOrMore
		return []*_i0.StructField{
			_cast[*_i0.StructField](p._stack.Peek(0).Sym),
		}
	case 44: // ZeroOrOne
		return _cast[Token](p._stack.Peek(0).Sym)
	case 45: // ZeroOrOne
		{
			var zero Token
			return zero
		}
	case 46: // ZeroOrOne
		return _cast[[]*_i0.FuncParam](p._stack.Peek(0).Sym)
	case 47: // ZeroOrOne
		{
			var zero []*_i0.FuncParam
			return zero
		}
	case 48: // List
		return append(
			_cast[[]*_i0.FuncParam](p._stack.Peek(2).Sym),
			_cast[*_i0.FuncParam](p._stack.Peek(0).Sym),
		)
	case 49: // List
		return []*_i0.FuncParam{
			_cast[*_i0.FuncParam](p._stack.Peek(0).Sym),
		}
	case 50: // ZeroOrOne
		return _cast[*funcRets](p._stack.Peek(0).Sym)
	case 51: // ZeroOrOne
		{
			var zero *funcRets
			return zero
		}
	case 52: // ZeroOrOne
		return _cast[Token](p._stack.Peek(0).Sym)
	case 53: // ZeroOrOne
		{
			var zero Token
			return zero
		}
	case 54: // ZeroOrOne
		return _cast[*_i0.FuncParam](p._stack.Peek(0).Sym)
	case 55: // ZeroOrOne
		{
			var zero *_i0.FuncParam
			return zero
		}
	case 56: // List
		return append(
			_cast[[]*_i0.TypeRef](p._stack.Peek(2).Sym),
			_cast[*_i0.TypeRef](p._stack.Peek(0).Sym),
		)
	case 57: // List
		return []*_i0.TypeRef{
			_cast[*_i0.TypeRef](p._stack.Peek(0).Sym),
		}
	case 58: // ZeroOrOne
		return _cast[Token](p._stack.Peek(0).Sym)
	case 59: // ZeroOrOne
		{
			var zero Token
			return zero
		}
	default:
		panic("unreachable")
	}
}
