package cmdlang

import (
	"fmt"
	"slices"
	"strings"
)

// ArgKind says what kind of thing an argument is, which is what a completer
// needs to know to offer candidates for it.
type ArgKind int

const (
	// ArgNone is an argument with nothing to complete: a count, a number, a
	// regular expression, free text.
	ArgNone ArgKind = iota

	// ArgKeyword is one of a fixed set of words: info's subcommands, mode's
	// source and il, catch's filters and on and off, signal's names.
	ArgKeyword

	// ArgCommand is a command name, as help's argument.
	ArgCommand

	// ArgFlag is an option such as print's -d.
	ArgFlag

	// ArgLocation is a location, as in break: a function, a file name that
	// takes a ":LINE" after it, a line.
	ArgLocation

	// ArgExpr is a Bag3l expression, an lvalue included. The debuggee
	// completes names, members and package symbols.
	ArgExpr

	// ArgFile is a path in the debugger's own file system, as in source.
	ArgFile

	// ArgBreakpointID is the id of an existing breakpoint or watchpoint.
	ArgBreakpointID

	// ArgCoroutineID is the id of an existing coroutine.
	ArgCoroutineID

	// ArgDisplayID is the number of an existing watch expression.
	ArgDisplayID

	// ArgPackage is a package name, as in globals.
	ArgPackage

	// ArgLayout is a TUI layout name.
	ArgLayout

	// ArgPane is a TUI pane name.
	ArgPane
)

func (k ArgKind) String() string {
	switch k {
	case ArgNone:
		return "none"
	case ArgKeyword:
		return "keyword"
	case ArgCommand:
		return "command"
	case ArgFlag:
		return "flag"
	case ArgLocation:
		return "location"
	case ArgExpr:
		return "expression"
	case ArgFile:
		return "file"
	case ArgBreakpointID:
		return "breakpoint id"
	case ArgCoroutineID:
		return "coroutine id"
	case ArgDisplayID:
		return "display number"
	case ArgPackage:
		return "package"
	case ArgLayout:
		return "layout"
	case ArgPane:
		return "pane"
	default:
		return fmt.Sprintf("ArgKind(%d)", int(k))
	}
}

// ArgRequest asks an ArgCompleter for candidates.
type ArgRequest struct {
	// Command is the canonical name of the command being completed.
	Command string

	// Kind is the kind of the argument under the cursor. It is never ArgNone,
	// ArgKeyword, ArgCommand or ArgFlag: Complete completes those itself.
	Kind ArgKind

	// Text is the argument being completed, up to the cursor. For ArgExpr it
	// is the whole expression typed so far, which the completer needs to
	// complete a member after a "."; for the other kinds it is the one word.
	Text string

	// Prefix is the part of Text the candidates replace: a candidate is a
	// word that starts with Prefix. For ArgExpr it is the identifier that
	// ends Text (it may be empty); for the other kinds it is all of Text.
	Prefix string
}

// ArgCompleter is implemented by the front ends to complete the arguments
// whose values only the session knows: locations, expressions, file names,
// breakpoint ids and so on.
type ArgCompleter interface {
	// CompleteArg returns the candidates for an argument. Each replaces
	// req.Prefix. It may return nil.
	CompleteArg(req ArgRequest) []string
}

// ArgCompleterFunc adapts a function to ArgCompleter.
type ArgCompleterFunc func(req ArgRequest) []string

// CompleteArg calls f.
func (f ArgCompleterFunc) CompleteArg(req ArgRequest) []string {
	return f(req)
}

// Complete computes the completions for the text before the cursor, which is
// a byte offset in line. It returns candidates, sorted and without
// duplicates, each of which replaces line[replaceFrom:replaceTo]. When there
// are no candidates it returns nil and an empty range at the cursor. The
// replaced range covers the whole word the cursor is in, not just the part
// before it.
//
// What is completed depends on the position, which is found the way a
// script is parsed: after a ";", a new command starts, and nothing is
// completed inside a comment.
//
//   - the command word, including after a "-" prefix, and help's argument,
//     are completed from the command names, and from the command of a short
//     form that has been typed in full, so "bt" completes to "backtrace";
//   - the fixed sets of words (info's subcommands, mode's names, catch's
//     filters and on and off, signal's names) and the flags of a command
//     are completed here;
//   - the other arguments are completed by argCompleter, which is told the
//     command and the kind of the argument under the cursor. A nil
//     argCompleter completes none of them.
func Complete(line string, cursor int, argCompleter ArgCompleter) (candidates []string, replaceFrom, replaceTo int) {
	cursor = max(0, min(cursor, len(line)))
	none := func() ([]string, int, int) { return nil, cursor, cursor }
	before := line[:cursor]

	start, inComment := currentCommandStart(before)
	if inComment {
		return none()
	}
	_, word, wordEnd := commandWord(before, start)

	if wordEnd == len(before) {
		// The cursor is in the command word.
		found := commandNames(word)
		if len(found) == 0 {
			return none()
		}
		return found, wordEnd - len(word), extend(line, cursor, isIdentChar)
	}
	if word == "" {
		return none()
	}

	spec, err := defaultRegistry.resolve(word)
	if err != nil {
		return none()
	}
	slot := spec.argSlot(before[wordEnd:])
	from := wordEnd + slot.Start
	text := before[from:]

	var found []string
	switch slot.Kind {
	case ArgNone:
		return none()
	case ArgKeyword, ArgFlag:
		found = withPrefix(slot.Words, text)
	case ArgCommand:
		found = commandNames(text)
	default:
		if argCompleter == nil {
			return none()
		}
		prefix := text
		if slot.Kind == ArgExpr {
			prefix = identSuffix(text)
		}
		found = argCompleter.CompleteArg(ArgRequest{
			Command: spec.Name,
			Kind:    slot.Kind,
			Text:    text,
			Prefix:  prefix,
		})
		from = cursor - len(prefix)
	}

	found = sortedUnique(found)
	if len(found) == 0 {
		return none()
	}
	isWord := func(b byte) bool { return !isSpace(b) && b != ';' && b != '#' }
	if slot.Kind == ArgExpr {
		isWord = isIdentChar
	}
	return found, from, extend(line, cursor, isWord)
}

// currentCommandStart finds where the command the cursor is in starts, in
// the text before the cursor. It reports whether the cursor is in a comment.
// When the text ends right after a ";", the command is empty and starts at
// the end.
func currentCommandStart(before string) (start int, inComment bool) {
	pos := 0
	for {
		for pos < len(before) && (isSpace(before[pos]) || before[pos] == ';') {
			pos++
		}
		if pos >= len(before) {
			return len(before), false
		}
		if before[pos] == '#' {
			return pos, true
		}
		seg := scanCommand(before, pos, true)
		if seg.End >= len(before) {
			return pos, false
		}
		if before[seg.End] == '#' {
			return pos, true
		}
		if seg.End > pos {
			pos = seg.End
		} else {
			pos++
		}
	}
}

// commandNames returns the command names that complete prefix: the names it
// is a prefix of, and the command whose listed short form it is, if it is
// one. The result is sorted.
func commandNames(prefix string) []string {
	names := defaultRegistry.namesWithPrefix(prefix)
	spec, ok := defaultRegistry.lookupShort(prefix)
	if ok && !slices.Contains(names, spec.Name) {
		names = append(names, spec.Name)
		slices.Sort(names)
	}
	return names
}

// withPrefix returns the words that start with prefix.
func withPrefix(words []string, prefix string) []string {
	var found []string
	for _, w := range words {
		if strings.HasPrefix(w, prefix) {
			found = append(found, w)
		}
	}
	return found
}

func sortedUnique(words []string) []string {
	var found []string
	for _, w := range words {
		if w != "" {
			found = append(found, w)
		}
	}
	slices.Sort(found)
	return slices.Compact(found)
}

// extend returns the index after the run of bytes accepted by in, starting
// at i.
func extend(s string, i int, in func(byte) bool) int {
	for i < len(s) && in(s[i]) {
		i++
	}
	return i
}

// identSuffix returns the identifier, with an optional leading "$" for the
// debugger's pseudo-variables, that ends s.
func identSuffix(s string) string {
	i := len(s)
	for i > 0 && isIdentChar(s[i-1]) {
		i--
	}
	if i > 0 && s[i-1] == '$' {
		i--
	}
	return s[i:]
}

// argSlot is the argument under the cursor.
type argSlot struct {
	Kind  ArgKind
	Words []string // the candidates, for ArgKeyword and ArgFlag
	Start int      // offset in the arguments text where the operand starts
}

// argSlot finds the argument that the end of args, the text after the
// command word up to the cursor, is in.
func (s *CommandSpec) argSlot(args string) argSlot {
	pos := 0
	index := 0 // index of the next positional parameter
	flagsOpen := len(s.flags) > 0
	skipValue := false // the next word is the value of a flag
	prev := ""         // the previous word
	for {
		pos = skipSpace(args, pos)
		wordStart := pos
		for pos < len(args) && !isSpace(args[pos]) {
			pos++
		}
		word := args[wordStart:pos]
		atCursor := pos == len(args)

		if skipValue {
			if atCursor {
				return argSlot{Kind: ArgNone, Start: wordStart}
			}
			skipValue = false
			prev = word
			continue
		}

		if flagsOpen {
			if atCursor && strings.HasPrefix(word, "-") {
				return argSlot{Kind: ArgFlag, Words: s.flagWords(), Start: wordStart}
			}
			if !atCursor && word == "--" {
				flagsOpen = false
				prev = word
				continue
			}
			flag := s.flag(word)
			if flag != nil && !atCursor {
				skipValue = flag.Value
				prev = word
				continue
			}
			flagsOpen = s.flagsAnywhere
		}

		param := s.param(index, prev)
		if param == nil {
			return argSlot{Kind: ArgNone, Start: wordStart}
		}
		if param.Rest || atCursor {
			start := wordStart
			if param.Assign {
				assign, _, _ := findAssign(args[wordStart:])
				if assign >= 0 {
					start = skipSpace(args, wordStart+assign+1)
				}
			}
			return argSlot{Kind: param.Kind, Words: param.Keywords, Start: start}
		}
		if !param.Variadic {
			index++
		}
		prev = word
	}
}

// param returns the positional parameter at index, given the word before it,
// or nil if there is none.
func (s *CommandSpec) param(index int, prev string) *paramSpec {
	if index >= len(s.params) {
		return nil
	}
	p := &s.params[index]
	if len(p.After) > 0 {
		match, _ := matchKeyword(prev, p.After)
		if match == "" {
			return nil
		}
	}
	return p
}

func (s *CommandSpec) flag(name string) *flagSpec {
	for i := range s.flags {
		if s.flags[i].Name == name {
			return &s.flags[i]
		}
	}
	return nil
}

// flagWords lists the flags of the command, sorted.
func (s *CommandSpec) flagWords() []string {
	words := make([]string, 0, len(s.flags))
	for _, f := range s.flags {
		words = append(words, f.Name)
	}
	slices.Sort(words)
	return words
}
