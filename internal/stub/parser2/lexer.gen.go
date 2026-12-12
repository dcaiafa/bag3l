package parser

var _lexerMode0 = []uint32{
	54, 150, 164, 170, 181, 193, 210, 216, 221, 244, 251, 274, 297, 302,
	325, 348, 371, 376, 399, 422, 445, 468, 473, 496, 519, 542, 565, 570,
	590, 613, 636, 659, 679, 702, 710, 733, 756, 779, 802, 807, 830, 835,
	840, 845, 850, 867, 884, 907, 924, 941, 964, 981, 1004, 1021, 95, 0,
	31, 9, 10, 1, 13, 13, 1, 32, 32, 1, 34, 34, 9, 40,
	40, 26, 41, 41, 21, 42, 42, 40, 44, 44, 16, 46, 46, 33,
	47, 47, 2, 61, 61, 43, 63, 63, 12, 65, 90, 5, 95, 95,
	5, 96, 96, 4, 97, 98, 5, 99, 99, 35, 100, 101, 5, 102,
	102, 28, 103, 104, 5, 105, 105, 22, 106, 109, 5, 110, 110, 14,
	111, 111, 5, 112, 112, 27, 113, 114, 5, 115, 115, 29, 116, 116,
	24, 117, 122, 5, 123, 123, 42, 125, 125, 41, 13, 0, 3, 9,
	10, 1, 13, 13, 1, 32, 32, 1, 4, 0, 5, 0, 1, 47,
	47, 3, 10, 0, 2, 0, 9, 3, 11, 1114111, 3, 3, 22, 11,
	0, 3, 0, 95, 4, 96, 96, 7, 97, 1114111, 4, 16, 0, 4,
	48, 57, 5, 65, 90, 5, 95, 95, 5, 97, 122, 5, 3, 20,
	5, 0, 1, 46, 46, 38, 4, 0, 0, 3, 19, 22, 0, 6,
	48, 57, 5, 65, 90, 5, 95, 95, 5, 97, 115, 5, 116, 116,
	44, 117, 122, 5, 3, 20, 6, 0, 0, 1, 1, 5, 0, 22,
	0, 6, 48, 57, 5, 65, 90, 5, 95, 95, 5, 97, 113, 5,
	114, 114, 8, 115, 122, 5, 3, 20, 22, 0, 6, 48, 57, 5,
	65, 90, 5, 95, 95, 5, 97, 107, 5, 108, 108, 45, 109, 122,
	5, 3, 20, 4, 0, 0, 3, 17, 22, 0, 6, 48, 57, 5,
	65, 90, 5, 95, 95, 5, 97, 110, 5, 111, 111, 10, 112, 122,
	5, 3, 20, 22, 0, 6, 48, 57, 5, 65, 90, 5, 95, 95,
	5, 97, 104, 5, 105, 105, 11, 106, 122, 5, 3, 20, 22, 0,
	6, 48, 57, 5, 65, 90, 5, 95, 95, 5, 97, 100, 5, 101,
	101, 48, 102, 122, 5, 3, 20, 4, 0, 0, 3, 16, 22, 0,
	6, 48, 57, 5, 65, 90, 5, 95, 95, 5, 97, 111, 5, 112,
	112, 13, 113, 122, 5, 3, 20, 22, 0, 6, 48, 57, 5, 65,
	90, 5, 95, 95, 5, 97, 116, 5, 117, 117, 19, 118, 122, 5,
	3, 20, 22, 0, 6, 48, 57, 5, 65, 90, 5, 95, 95, 5,
	97, 98, 5, 99, 99, 46, 100, 122, 5, 3, 20, 22, 0, 6,
	48, 57, 5, 65, 90, 5, 95, 95, 5, 97, 98, 5, 99, 99,
	52, 100, 122, 5, 3, 20, 4, 0, 0, 3, 15, 22, 0, 6,
	48, 57, 5, 65, 90, 5, 95, 95, 5, 97, 108, 5, 109, 109,
	17, 110, 122, 5, 3, 20, 22, 0, 6, 48, 57, 5, 65, 90,
	5, 95, 95, 5, 97, 113, 5, 114, 114, 18, 115, 122, 5, 3,
	20, 22, 0, 6, 48, 57, 5, 65, 90, 5, 95, 95, 5, 97,
	120, 5, 121, 121, 25, 122, 122, 5, 3, 20, 22, 0, 6, 48,
	57, 5, 65, 90, 5, 95, 95, 5, 97, 111, 5, 112, 112, 15,
	113, 122, 5, 3, 20, 4, 0, 0, 3, 14, 19, 0, 5, 48,
	57, 5, 65, 90, 5, 95, 95, 5, 97, 97, 34, 98, 122, 5,
	3, 20, 22, 0, 6, 48, 57, 5, 65, 90, 5, 95, 95, 5,
	97, 116, 5, 117, 117, 37, 118, 122, 5, 3, 20, 22, 0, 6,
	48, 57, 5, 65, 90, 5, 95, 95, 5, 97, 115, 5, 116, 116,
	23, 117, 122, 5, 3, 20, 22, 0, 6, 48, 57, 5, 65, 90,
	5, 95, 95, 5, 97, 106, 5, 107, 107, 31, 108, 122, 5, 3,
	20, 19, 0, 5, 48, 57, 5, 65, 90, 5, 95, 95, 5, 97,
	97, 32, 98, 122, 5, 3, 20, 22, 0, 6, 48, 57, 5, 65,
	90, 5, 95, 95, 5, 97, 102, 5, 103, 103, 51, 104, 122, 5,
	3, 20, 7, 0, 1, 46, 46, 6, 3, 13, 22, 0, 6, 48,
	57, 5, 65, 90, 5, 95, 95, 5, 97, 98, 5, 99, 99, 30,
	100, 122, 5, 3, 20, 22, 0, 6, 48, 57, 5, 65, 90, 5,
	95, 95, 5, 97, 110, 5, 111, 111, 36, 112, 122, 5, 3, 20,
	22, 0, 6, 48, 57, 5, 65, 90, 5, 95, 95, 5, 97, 109,
	5, 110, 110, 39, 111, 122, 5, 3, 20, 22, 0, 6, 48, 57,
	5, 65, 90, 5, 95, 95, 5, 97, 109, 5, 110, 110, 20, 111,
	122, 5, 3, 20, 4, 0, 0, 3, 21, 22, 0, 6, 48, 57,
	5, 65, 90, 5, 95, 95, 5, 97, 114, 5, 115, 115, 49, 116,
	122, 5, 3, 20, 4, 0, 0, 3, 12, 4, 0, 0, 3, 11,
	4, 0, 0, 3, 10, 4, 0, 0, 3, 9, 16, 0, 4, 48,
	57, 5, 65, 90, 5, 95, 95, 5, 97, 122, 5, 3, 8, 16,
	0, 4, 48, 57, 5, 65, 90, 5, 95, 95, 5, 97, 122, 5,
	3, 7, 22, 0, 6, 48, 57, 5, 65, 90, 5, 95, 95, 5,
	97, 115, 5, 116, 116, 47, 117, 122, 5, 3, 20, 16, 0, 4,
	48, 57, 5, 65, 90, 5, 95, 95, 5, 97, 122, 5, 3, 6,
	16, 0, 4, 48, 57, 5, 65, 90, 5, 95, 95, 5, 97, 122,
	5, 3, 5, 22, 0, 6, 48, 57, 5, 65, 90, 5, 95, 95,
	5, 97, 115, 5, 116, 116, 53, 117, 122, 5, 3, 20, 16, 0,
	4, 48, 57, 5, 65, 90, 5, 95, 95, 5, 97, 122, 5, 3,
	4, 22, 0, 6, 48, 57, 5, 65, 90, 5, 95, 95, 5, 97,
	100, 5, 101, 101, 50, 102, 122, 5, 3, 20, 16, 0, 4, 48,
	57, 5, 65, 90, 5, 95, 95, 5, 97, 122, 5, 3, 3, 16,
	0, 4, 48, 57, 5, 65, 90, 5, 95, 95, 5, 97, 122, 5,
	3, 2,
}

var _lexerMode1 = []uint32{
	5, 29, 36, 54, 54, 23, 0, 7, 0, 9, 4, 11, 12, 4,
	14, 33, 4, 34, 34, 1, 35, 91, 4, 92, 92, 2, 93, 1114111,
	4, 6, 0, 0, 2, 0, 3, 18, 17, 0, 5, 34, 34, 3,
	92, 92, 3, 110, 110, 3, 114, 114, 3, 116, 116, 3, 4, 0,
	0, 5, 0,
}

var _lexerModes = [][]uint32{

	_lexerMode0,

	_lexerMode1,
}

// Flag for the mode table that indicates that the state is non-greedy
// accepting. At this state, the state machine is expected to accept the current
// string without attempting to consume additional input.
const _stateNonGreedyAccepting = 1

const (
	_lexerConsume  = 0
	_lexerAccept   = 1
	_lexerDiscard  = 2
	_lexerTryAgain = 3
	_lexerEOF      = 4
	_lexerError    = -1
)

type _LexerStateMachine struct {
	token     int
	state     int
	mode      []uint32
	modeStack _Stack[[]uint32]

	// accum is set while fragments have been matched but not yet accepted or
	// discarded. Reaching the end of the input then means that the token they
	// started is incomplete.
	accum bool
}

func (l *_LexerStateMachine) PushRune(r rune) int {
	if l.mode == nil {
		l.mode = _lexerMode0
	}

	mode := l.mode

	// Find the table row corresponding to state.
	i := int(mode[int(l.state)])
	count := int(mode[i])
	i++
	end := i + count

	// The format of each row is as follows:
	//
	//   stateFlags uint32
	//   gotoCount uint32
	//   [gotoCount]struct{
	//     rangeBegin uint32
	//     rangeEnd   uint32
	//     gotoState  uint32
	//   }
	//   [actionCount]struct {
	//     actionType  uint32
	//     actionParam uint32
	//   }
	//
	// Where 'actionCount' is determined by the amount of uint32 left in the row.

	flags := mode[i]
	gotoN := int(mode[i+1])
	i += 2

	if flags&_stateNonGreedyAccepting == 0 {
		// Use binary-search to find the next state.
		b := 0
		e := gotoN
		for b < e {
			j := b + (e-b)/2
			k := i + j*3
			switch {
			case r >= rune(mode[k]) && r <= rune(mode[k+1]):
				l.state = int(mode[k+2])
				return _lexerConsume
			case r < rune(mode[k]):
				e = j
			case r > rune(mode[k+1]):
				b = j + 1
			default:
				panic("not reached")
			}
		}
	}

	// Move 'i' to the beginning of the actions section.
	i += gotoN * 3

	for ; i < end; i += 2 {
		switch mode[i] {
		case 1: // PushMode
			modeIndex := int(mode[i+1])
			l.modeStack.Push(mode)
			l.mode = _lexerModes[modeIndex]
		case 2: // PopMode
			if len(l.modeStack) == 0 {
				return _lexerError
			}
			l.mode = l.modeStack.Peek(0)
			l.modeStack.Pop(1)
		case 3: // Accept
			l.token = int(mode[i+1])
			l.state = 0
			l.accum = false
			return _lexerAccept
		case 4: // Discard
			l.state = 0
			l.accum = false
			return _lexerDiscard
		case 5: // Accum
			l.state = 0
			l.accum = true
			return _lexerTryAgain
		}
	}

	if l.state == 0 && !l.accum && r == -1 {
		return _lexerEOF
	}

	return _lexerError
}

func (l *_LexerStateMachine) Reset() {
	l.mode = nil
	l.state = 0
	l.accum = false
}

func (l *_LexerStateMachine) Token() int {
	return l.token
}
