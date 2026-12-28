package parser

const (
	EOF                 int = 0
	ERROR               int = 1
	INFO                int = 2
	PARAM               int = 3
	FLAG                int = 4
	AND                 int = 5
	BREAK               int = 6
	CATCH               int = 7
	CONTINUE            int = 8
	DEFER               int = 9
	ELSE                int = 10
	FALSE               int = 11
	FOR                 int = 12
	FUNC                int = 13
	IF                  int = 14
	IMPORT              int = 15
	IS                  int = 16
	MATCH               int = 17
	NIL                 int = 18
	NOT                 int = 19
	OR                  int = 20
	RETURN              int = 21
	THROW               int = 22
	TRUE                int = 23
	TRY                 int = 24
	VAR                 int = 25
	WHILE               int = 26
	YIELD               int = 27
	ASSIGN              int = 28
	ASSIGN_ADD          int = 29
	ASSIGN_SUB          int = 30
	ASSIGN_MUL          int = 31
	ASSIGN_DIV          int = 32
	EQ                  int = 33
	NE                  int = 34
	LT                  int = 35
	LE                  int = 36
	GT                  int = 37
	GE                  int = 38
	ADD                 int = 39
	SUB                 int = 40
	MUL                 int = 41
	DIV                 int = 42
	INC                 int = 43
	DEC                 int = 44
	QUESTION_MARK       int = 45
	DQUESTION_MARK      int = 46
	SEMICOLON           int = 47
	COMMA               int = 48
	COLON               int = 49
	PERIOD              int = 50
	OPAREN              int = 51
	CPAREN              int = 52
	OBRACKET            int = 53
	CBRACKET            int = 54
	OCURLY              int = 55
	CCURLY              int = 56
	ARROW               int = 57
	LAMBDA              int = 58
	PIPE                int = 59
	EXPAND              int = 60
	NUMBER              int = 61
	ID                  int = 62
	REGEX               int = 63
	NEWLINE             int = 64
	CHAR                int = 65
	SHEBANG             int = 66
	FORMAT              int = 67
	STRING              int = 68
	RAW_STRING          int = 69
	FSTR_OPEN           int = 70
	FBSTR_LITERAL       int = 71
	FBSTR_ESC_LITERAL   int = 72
	FSTR_CLOSE          int = 73
	EXEC_OPEN           int = 74
	EXEC_WS             int = 75
	EXEC_HOME           int = 76
	EXEC_LITERAL        int = 77
	EXEC_CLOSE          int = 78
	EXEC_DQUOTE_LITERAL int = 79
	EXEC_SQUOTE_LITERAL int = 80
)

func _TokenToString(t int) string {
	switch t {
	case EOF:
		return "EOF"
	case ERROR:
		return "ERROR"
	case INFO:
		return "INFO"
	case PARAM:
		return "PARAM"
	case FLAG:
		return "FLAG"
	case AND:
		return "AND"
	case BREAK:
		return "BREAK"
	case CATCH:
		return "CATCH"
	case CONTINUE:
		return "CONTINUE"
	case DEFER:
		return "DEFER"
	case ELSE:
		return "ELSE"
	case FALSE:
		return "FALSE"
	case FOR:
		return "FOR"
	case FUNC:
		return "FUNC"
	case IF:
		return "IF"
	case IMPORT:
		return "IMPORT"
	case IS:
		return "IS"
	case MATCH:
		return "MATCH"
	case NIL:
		return "NIL"
	case NOT:
		return "NOT"
	case OR:
		return "OR"
	case RETURN:
		return "RETURN"
	case THROW:
		return "THROW"
	case TRUE:
		return "TRUE"
	case TRY:
		return "TRY"
	case VAR:
		return "VAR"
	case WHILE:
		return "WHILE"
	case YIELD:
		return "YIELD"
	case ASSIGN:
		return "ASSIGN"
	case ASSIGN_ADD:
		return "ASSIGN_ADD"
	case ASSIGN_SUB:
		return "ASSIGN_SUB"
	case ASSIGN_MUL:
		return "ASSIGN_MUL"
	case ASSIGN_DIV:
		return "ASSIGN_DIV"
	case EQ:
		return "EQ"
	case NE:
		return "NE"
	case LT:
		return "LT"
	case LE:
		return "LE"
	case GT:
		return "GT"
	case GE:
		return "GE"
	case ADD:
		return "ADD"
	case SUB:
		return "SUB"
	case MUL:
		return "MUL"
	case DIV:
		return "DIV"
	case INC:
		return "INC"
	case DEC:
		return "DEC"
	case QUESTION_MARK:
		return "QUESTION_MARK"
	case DQUESTION_MARK:
		return "DQUESTION_MARK"
	case SEMICOLON:
		return "SEMICOLON"
	case COMMA:
		return "COMMA"
	case COLON:
		return "COLON"
	case PERIOD:
		return "PERIOD"
	case OPAREN:
		return "OPAREN"
	case CPAREN:
		return "CPAREN"
	case OBRACKET:
		return "OBRACKET"
	case CBRACKET:
		return "CBRACKET"
	case OCURLY:
		return "OCURLY"
	case CCURLY:
		return "CCURLY"
	case ARROW:
		return "ARROW"
	case LAMBDA:
		return "LAMBDA"
	case PIPE:
		return "PIPE"
	case EXPAND:
		return "EXPAND"
	case NUMBER:
		return "NUMBER"
	case ID:
		return "ID"
	case REGEX:
		return "REGEX"
	case NEWLINE:
		return "NEWLINE"
	case CHAR:
		return "CHAR"
	case SHEBANG:
		return "SHEBANG"
	case FORMAT:
		return "FORMAT"
	case STRING:
		return "STRING"
	case RAW_STRING:
		return "RAW_STRING"
	case FSTR_OPEN:
		return "FSTR_OPEN"
	case FBSTR_LITERAL:
		return "FBSTR_LITERAL"
	case FBSTR_ESC_LITERAL:
		return "FBSTR_ESC_LITERAL"
	case FSTR_CLOSE:
		return "FSTR_CLOSE"
	case EXEC_OPEN:
		return "EXEC_OPEN"
	case EXEC_WS:
		return "EXEC_WS"
	case EXEC_HOME:
		return "EXEC_HOME"
	case EXEC_LITERAL:
		return "EXEC_LITERAL"
	case EXEC_CLOSE:
		return "EXEC_CLOSE"
	case EXEC_DQUOTE_LITERAL:
		return "EXEC_DQUOTE_LITERAL"
	case EXEC_SQUOTE_LITERAL:
		return "EXEC_SQUOTE_LITERAL"
	default:
		return "???"
	}
}

type _Stack[T any] []T

func (s *_Stack[T]) Push(x T) {
	*s = append(*s, x)
}

func (s *_Stack[T]) Pop(n int) {
	*s = (*s)[:len(*s)-n]
}

func (s _Stack[T]) Peek(n int) T {
	return s[len(s)-n-1]
}

func (s _Stack[T]) PeekSlice(n int) []T {
	return s[len(s)-n:]
}
