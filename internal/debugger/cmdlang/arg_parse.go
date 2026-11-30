package cmdlang

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// This file holds the parse functions of the command table. Each gets the
// text after the command word, trimmed, and returns the typed arguments or an
// error whose message the caller prefixes with the command name and follows
// with the usage line. Expressions are never parsed: they are carried as
// text.

// Fixed keyword sets, shared by the parse functions and by completion.
var (
	catchFilters = []string{"runtime", "uncaught", "throw"}
	onOff        = []string{"on", "off"}
	infoKinds    = []string{"functions", "packages", "sources"}
	modeNames    = []string{"il", "source"}
	signalNames  = []string{"SIGINT", "SIGTERM"}
)

func unexpected(rest string) error {
	word, _ := cutWord(rest)
	return fmt.Errorf("unexpected argument %q", word)
}

// matchKeyword resolves word against a fixed set of keywords: it is an exact
// member, or a prefix of exactly one. When it is a prefix of several,
// ambiguous holds them, sorted.
func matchKeyword(word string, set []string) (match string, ambiguous []string) {
	if slices.Contains(set, word) {
		return word, nil
	}
	var candidates []string
	for _, kw := range set {
		if strings.HasPrefix(kw, word) {
			candidates = append(candidates, kw)
		}
	}
	switch len(candidates) {
	case 0:
		return "", nil
	case 1:
		return candidates[0], nil
	default:
		slices.Sort(candidates)
		return "", candidates
	}
}

// keywordError describes a word that matchKeyword could not resolve.
func keywordError(what, word string, ambiguous, set []string) error {
	if len(ambiguous) > 0 {
		return fmt.Errorf("ambiguous %s %q: %s", what, word, strings.Join(ambiguous, ", "))
	}
	sorted := slices.Clone(set)
	slices.Sort(sorted)
	return fmt.Errorf("unknown %s %q: expected %s", what, word, joinWords(sorted, "or"))
}

// parseKeyword reads the one keyword argument of a command.
func parseKeyword(args, what string, set []string) (string, error) {
	if args == "" {
		return "", fmt.Errorf("missing %s: expected %s", what, joinWords(set, "or"))
	}
	word, rest := cutWord(args)
	if rest != "" {
		return "", unexpected(rest)
	}
	match, ambiguous := matchKeyword(word, set)
	if match == "" {
		return "", keywordError(what, word, ambiguous, set)
	}
	return match, nil
}

func parseNoArgs(args string) (Args, error) {
	if args != "" {
		return nil, unexpected(args)
	}
	return NoArgs{}, nil
}

// parseOptNumber reads an argument that is absent or one number.
func parseOptNumber(args string, min int, what string) (n int, present bool, err error) {
	if args == "" {
		return 0, false, nil
	}
	word, rest := cutWord(args)
	if rest != "" {
		return 0, false, unexpected(rest)
	}
	n, err = parseNumber(word, min, what)
	if err != nil {
		return 0, false, err
	}
	return n, true, nil
}

func parseCount(args string) (Args, error) {
	n, present, err := parseOptNumber(args, 1, "count")
	if err != nil {
		return nil, err
	}
	if !present {
		n = 1
	}
	return CountArgs{Count: n}, nil
}

func parseSignal(args string) (Args, error) {
	if args == "" {
		return nil, errors.New("missing signal name")
	}
	word, rest := cutWord(args)
	if rest != "" {
		return nil, unexpected(rest)
	}
	name := strings.TrimPrefix(strings.ToUpper(word), "SIG")
	valid := name != "" && name[0] >= 'A' && name[0] <= 'Z'
	for i := 0; valid && i < len(name); i++ {
		valid = (name[i] >= 'A' && name[i] <= 'Z') || isDigit(name[i])
	}
	if !valid {
		return nil, fmt.Errorf("invalid signal %q: expected a name such as SIGINT or SIGTERM", word)
	}
	return SignalArgs{Signal: "SIG" + name}, nil
}

// parseOptLocation reads an argument that is absent or one location. The
// location is the whole text, so a file name may contain blanks.
func parseOptLocation(args string) (*Location, error) {
	if args == "" {
		return nil, nil
	}
	loc, err := ParseLocation(args)
	if err != nil {
		return nil, err
	}
	return &loc, nil
}

func parseBreak(args string) (Args, error) {
	loc, err := parseOptLocation(args)
	if err != nil {
		return nil, err
	}
	return BreakArgs{Loc: loc}, nil
}

func parseList(args string) (Args, error) {
	loc, err := parseOptLocation(args)
	if err != nil {
		return nil, err
	}
	return ListArgs{Loc: loc}, nil
}

func parseDisassemble(args string) (Args, error) {
	loc, err := parseOptLocation(args)
	if err != nil {
		return nil, err
	}
	return DisassembleArgs{Loc: loc}, nil
}

func parseClear(args string) (Args, error) {
	if args == "" {
		return nil, errors.New("missing location")
	}
	loc, err := ParseLocation(args)
	if err != nil {
		return nil, err
	}
	return ClearArgs{Loc: loc}, nil
}

func parseWatch(args string) (Args, error) {
	if args == "" {
		return nil, errors.New("missing expression")
	}
	return WatchArgs{LValue: args}, nil
}

func parseCatch(args string) (Args, error) {
	var a CatchArgs
	if args == "" {
		return a, nil
	}
	first, rest := cutWord(args)
	second, extra := cutWord(rest)
	if extra != "" {
		return nil, unexpected(extra)
	}

	filter, ambiguous := matchKeyword(first, catchFilters)
	if filter == "" && ambiguous == nil {
		// Not a filter: it must be on or off, and then nothing may follow.
		action, ambiguousAction := matchKeyword(first, onOff)
		if action == "" {
			set := append(slices.Clone(catchFilters), onOff...)
			return nil, keywordError("error filter", first, ambiguousAction, set)
		}
		if second != "" {
			return nil, unexpected(second)
		}
		a.Action = catchAction(action)
		return a, nil
	}
	if filter == "" {
		return nil, keywordError("error filter", first, ambiguous, catchFilters)
	}

	switch filter {
	case "runtime":
		a.Filter = FilterRuntime
	case "uncaught":
		a.Filter = FilterUncaught
	default:
		a.Filter = FilterThrow
	}
	if second != "" {
		action, ambiguousAction := matchKeyword(second, onOff)
		if action == "" {
			return nil, keywordError("state", second, ambiguousAction, onOff)
		}
		a.Action = catchAction(action)
	}
	return a, nil
}

func catchAction(word string) CatchAction {
	if word == "on" {
		return CatchOn
	}
	return CatchOff
}

// parseIDs reads breakpoint ids separated by blanks. A comma is not a
// separator: "1,2" is reported rather than guessed at.
func parseIDs(args string) ([]int, error) {
	var ids []int
	for rest := args; rest != ""; {
		var word string
		word, rest = cutWord(rest)
		id, err := parseNumber(word, 1, "breakpoint id")
		if err != nil {
			if strings.Contains(word, ",") {
				return nil, fmt.Errorf("%w; separate ids with blanks", err)
			}
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func parseDelete(args string) (Args, error) {
	ids, err := parseIDs(args)
	if err != nil {
		return nil, err
	}
	return DeleteArgs{IDs: ids}, nil
}

func parseToggle(args string) (Args, error) {
	ids, err := parseIDs(args)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, errors.New("missing breakpoint id")
	}
	return ToggleArgs{IDs: ids}, nil
}

func parseBacktrace(args string) (Args, error) {
	var a BacktraceArgs
	for rest := args; rest != ""; {
		var word string
		word, rest = cutWord(rest)
		if word == "-a" {
			a.All = true
			continue
		}
		if strings.HasPrefix(word, "-") {
			return nil, fmt.Errorf("unknown flag %q", word)
		}
		if a.Limit != 0 {
			return nil, unexpected(word)
		}
		n, err := parseNumber(word, 1, "frame count")
		if err != nil {
			return nil, err
		}
		a.Limit = n
	}
	return a, nil
}

func parseFrame(args string) (Args, error) {
	n, present, err := parseOptNumber(args, 0, "frame number")
	if err != nil {
		return nil, err
	}
	return FrameArgs{Select: present, Index: n}, nil
}

func parseCoroutine(args string) (Args, error) {
	n, _, err := parseOptNumber(args, 1, "coroutine id")
	if err != nil {
		return nil, err
	}
	return CoroutineArgs{ID: n}, nil
}

func parseUndisplay(args string) (Args, error) {
	n, _, err := parseOptNumber(args, 1, "display number")
	if err != nil {
		return nil, err
	}
	return UndisplayArgs{ID: n}, nil
}

// parsePrint reads print's flags, which must come first, then the
// expression. A word is a flag only if it is exactly -d (followed by its
// value), -x or -r, so "print -1" and "print -xs" are expressions; "--" ends
// the flags for an expression that starts with one of them.
func parsePrint(args string) (Args, error) {
	a := PrintArgs{Depth: -1}
	rest := args
	for {
		word, after := cutWord(rest)
		if word == "--" {
			rest = after
			break
		}
		isFlag := true
		switch word {
		case "-x":
			a.Hex = true
		case "-r":
			a.Raw = true
		case "-d":
			value, afterValue := cutWord(after)
			if value == "" {
				return nil, errors.New("-d needs a depth")
			}
			depth, err := parseNumber(value, 0, "depth")
			if err != nil {
				return nil, err
			}
			a.Depth = depth
			after = afterValue
		default:
			isFlag = false
		}
		if !isFlag {
			break
		}
		rest = after
	}

	if rest == "" {
		if args == "" {
			return nil, errors.New("missing expression")
		}
		return nil, errors.New(`missing expression; to print one that starts with -d, -x or -r, put "--" before it`)
	}
	a.Expr = rest
	return a, nil
}

// parseSet splits "LVALUE = EXPR" at the first "=" that is not part of "==",
// "!=", "<=" or ">=" and is outside brackets and strings.
func parseSet(args string) (Args, error) {
	lvalue, expr, err := splitAssign(args)
	if err != nil {
		return nil, err
	}
	return SetArgs{LValue: lvalue, Expr: expr}, nil
}

// findAssign finds the "=" of an assignment in text: the first one at the top
// level, outside brackets and strings, that is not part of "==", "!=", "<="
// or ">=". It returns -1 if there is none. If the top level has a compound
// assignment operator ("+=", "-=", "*=", "/=", "%=") before any such "=",
// the operator is returned as compound, and the index is -1. A lexical
// problem in text is returned as lerr.
func findAssign(text string) (index int, compound string, lerr *lexError) {
	n := len(text)
	index = -1
	skipTo := 0
	_, lerr = scanExpr(text, 0, func(i int, c byte, depth int) bool {
		if depth != 0 || i < skipTo {
			return false
		}
		followedByEq := i+1 < n && text[i+1] == '='
		switch c {
		case '=':
			if followedByEq {
				skipTo = i + 2 // ==
				return false
			}
			index = i
			return true
		case '!', '<', '>':
			if followedByEq {
				skipTo = i + 2 // !=, <=, >=
			}
		case '+', '-', '*', '/', '%':
			if followedByEq {
				compound = text[i : i+2]
				return true
			}
		}
		return false
	})
	return index, compound, lerr
}

func splitAssign(text string) (lvalue, expr string, err error) {
	assign, compound, lerr := findAssign(text)
	switch {
	case compound != "":
		return "", "", fmt.Errorf("compound assignment %q is not supported; write LVALUE = EXPR", compound)
	case assign < 0 && lerr != nil:
		return "", "", fmt.Errorf("%s at column %d", lerr.Msg, lerr.Offset+1)
	case assign < 0:
		return "", "", errors.New(`expected "LVALUE = EXPR"`)
	}

	lvalue = trimSpace(text[:assign])
	expr = trimSpace(text[assign+1:])
	if lvalue == "" {
		return "", "", errors.New(`missing lvalue before "="`)
	}
	if expr == "" {
		return "", "", errors.New(`missing expression after "="`)
	}
	return lvalue, expr, nil
}

func parseExpr(args string) (Args, error) {
	if args == "" {
		return nil, errors.New("missing expression")
	}
	return ExprArgs{Expr: args}, nil
}

func parseGlobals(args string) (Args, error) {
	if args == "" {
		return GlobalsArgs{}, nil
	}
	word, rest := cutWord(args)
	if rest != "" {
		return nil, unexpected(rest)
	}
	return GlobalsArgs{Package: word}, nil
}

func parseInfo(args string) (Args, error) {
	if args == "" {
		return nil, errors.New("missing subcommand: expected functions, packages or sources")
	}
	word, rest := cutWord(args)
	kind, ambiguous := matchKeyword(word, infoKinds)
	if kind == "" {
		return nil, keywordError("subcommand", word, ambiguous, infoKinds)
	}
	if kind != "functions" && rest != "" {
		return nil, unexpected(rest)
	}
	switch kind {
	case "functions":
		return InfoArgs{Kind: InfoFunctions, Pattern: rest}, nil
	case "packages":
		return InfoArgs{Kind: InfoPackages}, nil
	default:
		return InfoArgs{Kind: InfoSources}, nil
	}
}

func parseMode(args string) (Args, error) {
	name, err := parseKeyword(args, "mode", modeNames)
	if err != nil {
		return nil, err
	}
	if name == "il" {
		return ModeArgs{Mode: ModeIL}, nil
	}
	return ModeArgs{Mode: ModeSource}, nil
}

func parseSource(args string) (Args, error) {
	if args == "" {
		return nil, errors.New("missing file name")
	}
	return SourceArgs{File: args}, nil
}

// parseStdin takes its text as it is: the caller does not trim it.
func parseStdin(args string) (Args, error) {
	return StdinArgs{Text: args}, nil
}

func parseLayout(args string) (Args, error) {
	if args == "" {
		return nil, errors.New("missing layout name")
	}
	word, rest := cutWord(args)
	if rest != "" {
		return nil, unexpected(rest)
	}
	return LayoutArgs{Name: word}, nil
}

func parseFocus(args string) (Args, error) {
	if args == "" {
		return nil, errors.New("missing pane name")
	}
	return FocusArgs{Pane: args}, nil
}

func parseHelp(args string) (Args, error) {
	if args == "" {
		return HelpArgs{}, nil
	}
	word, rest := cutWord(args)
	if rest != "" {
		return nil, unexpected(rest)
	}
	spec, err := defaultRegistry.resolve(word)
	if err != nil {
		return nil, err
	}
	return HelpArgs{Command: spec.Name}, nil
}
