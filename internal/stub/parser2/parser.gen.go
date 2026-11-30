package parser

import (
	_i0 "github.com/dcaiafa/bag3l/internal/stub/ast"
	_i1 "github.com/dcaiafa/bag3l/internal/token"
)

var _rules = []int32{
	0, 1, 1, 2, 3, 4, 4, 4, 4, 4, 5, 6, 7, 8,
	9, 10, 11, 12, 12, 13, 14, 14, 14, 14, 14, 14, 14, 14,
	15, 16, 17, 17, 18, 19, 19, 20, 20, 21, 21, 22, 22, 23,
	23, 24, 24, 25, 25, 26, 26, 27, 27, 28, 28, 29, 29, 30,
	30, 31, 31,
}

var _termCounts = []int32{
	1, 1, 1, 2, 2, 1, 1, 1, 1, 1, 5, 1, 3, 5,
	2, 3, 2, 3, 1, 6, 1, 1, 1, 1, 1, 1, 1, 1,
	4, 2, 3, 1, 2, 1, 1, 1, 0, 2, 1, 1, 0, 2,
	1, 1, 0, 1, 0, 3, 1, 1, 0, 1, 0, 1, 0, 3,
	1, 1, 0,
}

var _actions = []int32{
	84, 89, 92, 97, 110, 113, 116, 119, 136, 139, 142, 145, 158, 171,
	174, 187, 200, 213, 226, 239, 258, 277, 290, 92, 293, 296, 305, 308,
	311, 314, 317, 320, 323, 326, 329, 332, 345, 370, 373, 386, 391, 398,
	405, 418, 92, 290, 423, 428, 431, 436, 449, 462, 465, 470, 473, 478,
	483, 506, 529, 542, 559, 572, 577, 580, 597, 290, 600, 605, 608, 290,
	621, 634, 647, 660, 667, 92, 672, 677, 682, 687, 692, 290, 697, 710,
	4, 1, 1, 4, 2, 2, 0, -2, 4, 19, 19, 18, 20, 12,
	2, 6, 0, -36, 3, 7, 8, 8, 6, 9, 5, 10, 2, 0,
	2147483647, 2, 0, -1, 2, 20, 22, 16, 2, 26, 3, 27, 20, 28,
	8, 29, 7, 30, 4, 31, 6, 32, 5, 33, 2, 20, 23, 2,
	20, 24, 2, 20, 25, 12, 2, -5, 0, -5, 3, -5, 8, -5,
	6, -5, 5, -5, 12, 2, -38, 0, -38, 3, -38, 8, -38, 6,
	-38, 5, -38, 2, 0, -3, 12, 2, 6, 0, -35, 3, 7, 8,
	8, 6, 9, 5, 10, 12, 2, -9, 0, -9, 3, -9, 8, -9,
	6, -9, 5, -9, 12, 2, -6, 0, -6, 3, -6, 8, -6, 6,
	-6, 5, -6, 12, 2, -8, 0, -8, 3, -8, 8, -8, 6, -8,
	5, -8, 12, 2, -7, 0, -7, 3, -7, 8, -7, 6, -7, 5,
	-7, 18, 16, -34, 2, -34, 15, -34, 13, -34, 0, -34, 3, -34,
	8, -34, 6, -34, 5, -34, 18, 16, -33, 2, -33, 15, -33, 13,
	-33, 0, -33, 3, -33, 8, -33, 6, -33, 5, -33, 12, 2, -4,
	0, -4, 3, -4, 8, -4, 6, -4, 5, -4, 2, 20, 36, 2,
	10, 39, 8, 20, -44, 19, -44, 12, 40, 18, -44, 2, 14, -21,
	2, 14, -22, 2, 14, -20, 2, 14, -23, 2, 14, -24, 2, 14,
	-25, 2, 14, -26, 2, 14, -27, 2, 14, 43, 12, 2, -37, 0,
	-37, 3, -37, 8, -37, 6, -37, 5, -37, 24, 11, -58, 16, -58,
	2, -58, 15, -58, 0, -58, 9, -58, 3, -58, 20, -58, 8, -58,
	17, 56, 6, -58, 5, -58, 2, 9, 44, 12, 2, -12, 0, -12,
	3, -12, 8, -12, 6, -12, 5, -12, 4, 11, -40, 20, 45, 6,
	20, -43, 19, -43, 18, -43, 6, 20, 49, 19, 19, 18, 20, 12,
	2, -15, 0, -15, 3, -15, 8, -15, 6, -15, 5, -15, 4, 15,
	-46, 20, 54, 4, 11, -42, 20, -42, 2, 11, 60, 4, 11, -39,
	20, 45, 12, 2, -18, 0, -18, 3, -18, 8, -18, 6, -18, 5,
	-18, 12, 2, -16, 0, -16, 3, -16, 8, -16, 6, -16, 5, -16,
	2, 13, 62, 4, 16, 67, 15, -45, 2, 15, 63, 4, 21, 64,
	20, -52, 4, 16, -48, 15, -48, 22, 11, -57, 16, -57, 2, -57,
	15, -57, 0, -57, 9, -57, 3, -57, 20, -57, 8, -57, 6, -57,
	5, -57, 22, 11, -32, 16, -32, 2, -32, 15, -32, 0, -32, 9,
	-32, 3, -32, 20, -32, 8, -32, 6, -32, 5, -32, 12, 2, -10,
	0, -10, 3, -10, 8, -10, 6, -10, 5, -10, 16, 16, -11, 2,
	-11, 15, -11, 0, -11, 3, -11, 8, -11, 6, -11, 5, -11, 12,
	2, -13, 0, -13, 3, -13, 8, -13, 6, -13, 5, -13, 4, 11,
	-14, 20, -14, 2, 20, 68, 16, 2, -50, 0, -50, 3, -50, 20,
	36, 8, -50, 14, 69, 6, -50, 5, -50, 2, 20, -51, 4, 11,
	-41, 20, -41, 2, 20, 54, 12, 2, -17, 0, -17, 3, -17, 8,
	-17, 6, -17, 5, -17, 12, 2, -49, 0, -49, 3, -49, 8, -49,
	6, -49, 5, -49, 12, 2, -19, 0, -19, 3, -19, 8, -19, 6,
	-19, 5, -19, 12, 2, -31, 0, -31, 3, -31, 8, -31, 6, -31,
	5, -31, 6, 16, -54, 15, -54, 9, 75, 4, 16, -47, 15, -47,
	4, 16, -53, 15, -53, 4, 16, -28, 15, -28, 4, 16, 81, 15,
	82, 4, 16, -56, 15, -56, 4, 16, -29, 15, -29, 12, 2, -30,
	0, -30, 3, -30, 8, -30, 6, -30, 5, -30, 4, 16, -55, 15,
	-55,
}

var _goto = []int32{
	84, 91, 92, 95, 91, 91, 91, 112, 91, 91, 91, 91, 91, 91,
	115, 91, 91, 91, 91, 91, 91, 91, 128, 131, 91, 134, 91, 91,
	91, 91, 91, 91, 91, 91, 91, 91, 139, 91, 91, 142, 91, 149,
	91, 154, 161, 166, 91, 91, 169, 91, 91, 91, 91, 91, 172, 91,
	91, 91, 91, 91, 91, 91, 91, 175, 91, 182, 91, 185, 91, 188,
	91, 91, 91, 193, 91, 198, 91, 91, 91, 91, 91, 203, 91, 91,
	6, 3, 3, 1, 4, 2, 5, 0, 2, 19, 21, 16, 5, 11,
	4, 12, 20, 13, 21, 14, 13, 15, 7, 16, 8, 17, 10, 18,
	2, 14, 34, 12, 5, 11, 4, 35, 13, 15, 7, 16, 8, 17,
	10, 18, 2, 18, 37, 2, 19, 38, 4, 24, 41, 11, 42, 2,
	31, 57, 6, 9, 46, 22, 47, 23, 48, 4, 12, 50, 19, 51,
	6, 26, 52, 25, 53, 15, 55, 4, 6, 58, 19, 59, 2, 18,
	61, 2, 9, 66, 2, 28, 65, 6, 17, 70, 27, 71, 18, 72,
	2, 18, 73, 2, 15, 74, 4, 30, 78, 18, 79, 4, 16, 76,
	29, 77, 4, 6, 80, 19, 59, 2, 18, 83,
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
			_cast[[]*_i0.TypeRef](p._stack.Peek(0).Sym),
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
		return p.on_type_ref(
			_cast[Token](p._stack.Peek(1).Sym),
			_cast[Token](p._stack.Peek(0).Sym),
		)
	case 33:
		return p.on_string(
			_cast[Token](p._stack.Peek(0).Sym),
		)
	case 34:
		return p.on_string(
			_cast[Token](p._stack.Peek(0).Sym),
		)
	case 35: // ZeroOrMore
		return _cast[[]_i0.AST](p._stack.Peek(0).Sym)
	case 36: // ZeroOrMore
		{
			var zero []_i0.AST
			return zero
		}
	case 37: // OneOrMore
		return append(
			_cast[[]_i0.AST](p._stack.Peek(1).Sym),
			_cast[_i0.AST](p._stack.Peek(0).Sym),
		)
	case 38: // OneOrMore
		return []_i0.AST{
			_cast[_i0.AST](p._stack.Peek(0).Sym),
		}
	case 39: // ZeroOrMore
		return _cast[[]*_i0.StructField](p._stack.Peek(0).Sym)
	case 40: // ZeroOrMore
		{
			var zero []*_i0.StructField
			return zero
		}
	case 41: // OneOrMore
		return append(
			_cast[[]*_i0.StructField](p._stack.Peek(1).Sym),
			_cast[*_i0.StructField](p._stack.Peek(0).Sym),
		)
	case 42: // OneOrMore
		return []*_i0.StructField{
			_cast[*_i0.StructField](p._stack.Peek(0).Sym),
		}
	case 43: // ZeroOrOne
		return _cast[Token](p._stack.Peek(0).Sym)
	case 44: // ZeroOrOne
		{
			var zero Token
			return zero
		}
	case 45: // ZeroOrOne
		return _cast[[]*_i0.FuncParam](p._stack.Peek(0).Sym)
	case 46: // ZeroOrOne
		{
			var zero []*_i0.FuncParam
			return zero
		}
	case 47: // List
		return append(
			_cast[[]*_i0.FuncParam](p._stack.Peek(2).Sym),
			_cast[*_i0.FuncParam](p._stack.Peek(0).Sym),
		)
	case 48: // List
		return []*_i0.FuncParam{
			_cast[*_i0.FuncParam](p._stack.Peek(0).Sym),
		}
	case 49: // ZeroOrOne
		return _cast[[]*_i0.TypeRef](p._stack.Peek(0).Sym)
	case 50: // ZeroOrOne
		{
			var zero []*_i0.TypeRef
			return zero
		}
	case 51: // ZeroOrOne
		return _cast[Token](p._stack.Peek(0).Sym)
	case 52: // ZeroOrOne
		{
			var zero Token
			return zero
		}
	case 53: // ZeroOrOne
		return _cast[*_i0.FuncParam](p._stack.Peek(0).Sym)
	case 54: // ZeroOrOne
		{
			var zero *_i0.FuncParam
			return zero
		}
	case 55: // List
		return append(
			_cast[[]*_i0.TypeRef](p._stack.Peek(2).Sym),
			_cast[*_i0.TypeRef](p._stack.Peek(0).Sym),
		)
	case 56: // List
		return []*_i0.TypeRef{
			_cast[*_i0.TypeRef](p._stack.Peek(0).Sym),
		}
	case 57: // ZeroOrOne
		return _cast[Token](p._stack.Peek(0).Sym)
	case 58: // ZeroOrOne
		{
			var zero Token
			return zero
		}
	default:
		panic("unreachable")
	}
}
