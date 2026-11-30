package cmdlang

import (
	"errors"
	"fmt"
	"strings"
)

// Command is one parsed command.
type Command struct {
	// Name is the canonical name of the command, such as "continue": the
	// Name of its CommandSpec. Abbreviations are already expanded.
	Name string

	// IgnoreFailure is set when the command was written with a leading "-":
	// in a script, its failure does not abort the script.
	IgnoreFailure bool

	// Args holds the arguments. It is never nil, and its dynamic type is
	// determined by Name: see Args.
	Args Args

	// Raw is the text of the command as written, from its first byte (the
	// "-" of an ignore-failure prefix, if any) to its last, without the
	// comment or the ";" that ended it. Blanks that end it are dropped,
	// except for stdin, whose text is verbatim.
	Raw string
}

// ParseLine parses one command. The line is one command, so ";" does not
// separate commands here: use ParseScript for that. A "#" outside a string
// literal starts a comment to the end of the line, and a line that is empty
// or holds only a comment yields (nil, nil). One trailing newline is
// ignored; any other newline is an error.
//
// The error is a *ParseError, whose cause is an *UnknownCommandError, an
// *AmbiguousCommandError or a *SyntaxError. The position it carries is in
// the line.
func ParseLine(line string) (*Command, error) {
	line = strings.TrimSuffix(line, "\n")
	line = strings.TrimSuffix(line, "\r")
	if strings.IndexByte(line, '\n') >= 0 {
		return nil, &ParseError{
			Line: 1,
			Col:  1,
			Err:  &SyntaxError{Msg: "a command cannot contain a newline"},
		}
	}

	start := skipSpace(line, 0)
	if start >= len(line) || line[start] == '#' {
		return nil, nil
	}
	seg := scanCommand(line, start, false)
	cmd, err := parseSegment(seg)
	if err != nil {
		return nil, &ParseError{Line: 1, Col: seg.Start + 1, Err: err}
	}
	return cmd, nil
}

// ScriptCommand is one command of a script, or the error that stopped it from
// parsing. Exactly one of Command and Err is nil.
type ScriptCommand struct {
	// Line and Col are the 1-based position of the first byte of the command
	// in the script. Col counts bytes.
	Line, Col int

	// Raw is the text of the command, as Command.Raw.
	Raw string

	// IgnoreFailure is set when the command starts with "-". It is set even
	// when the command did not parse, so that a script runner can decide
	// whether the error aborts the script.
	IgnoreFailure bool

	// Command is the parsed command, nil if Err is not nil.
	Command *Command

	// Err is a *ParseError, nil if the command parsed.
	Err error
}

// ParseScript splits text into commands and parses each one. Commands are
// separated by newlines and by ";". A "#" outside a string literal starts a
// comment that runs to the end of the line. A leading "-" on a command sets
// its IgnoreFailure.
//
// The result lists the commands in order, with the commands that failed to
// parse among them, so that a runner can execute the ones before an error
// and honor "-" on the error itself. Blank lines, comments and empty
// commands produce nothing. "\r\n" is a newline.
//
// Which ";" and "#" belong to the debugger is decided per command. For a
// command that takes an expression (print, set, whatis, display, watch) those
// inside a string literal or a pair of brackets do not count: see the
// package documentation for the literals it knows. For stdin, the rest of
// the line is its text and nothing in it is special. For every other command
// the first one counts.
func ParseScript(text string) []ScriptCommand {
	var cmds []ScriptCommand
	lineNo := 0
	for len(text) > 0 {
		lineNo++
		var line string
		nl := strings.IndexByte(text, '\n')
		if nl < 0 {
			line, text = text, ""
		} else {
			line, text = text[:nl], text[nl+1:]
		}
		line = strings.TrimSuffix(line, "\r")
		cmds = parseScriptLine(cmds, line, lineNo)
	}
	return cmds
}

// parseScriptLine appends the commands of one line of a script to cmds.
func parseScriptLine(cmds []ScriptCommand, line string, lineNo int) []ScriptCommand {
	pos := 0
	for {
		for pos < len(line) && (isSpace(line[pos]) || line[pos] == ';') {
			pos++
		}
		if pos >= len(line) || line[pos] == '#' {
			return cmds
		}

		seg := scanCommand(line, pos, true)
		ignore, _, _ := commandWord(seg.Text, 0)
		sc := ScriptCommand{
			Line:          lineNo,
			Col:           seg.Start + 1,
			Raw:           seg.Text,
			IgnoreFailure: ignore,
		}
		cmd, err := parseSegment(seg)
		if err != nil {
			sc.Err = &ParseError{Line: lineNo, Col: sc.Col, Err: err}
		} else {
			sc.Command = cmd
		}
		cmds = append(cmds, sc)

		if seg.End > pos {
			pos = seg.End
		} else {
			pos++
		}
	}
}

// segment is the text of one command found in a line.
type segment struct {
	Start  int       // offset in the line of the first byte of the command
	End    int       // offset in the line where scanning stopped
	Text   string    // line[Start:End], without trailing blanks unless verbatim
	LexErr *lexError // a lexical problem in the command; offsets are in the line
}

// commandWord reads the front of a command that starts at start in s: an
// optional "-" with the blanks after it, then the command word, which is an
// identifier. wordEnd is the index after the word, or after the prefix if
// the word is empty.
func commandWord(s string, start int) (ignore bool, word string, wordEnd int) {
	i := start
	if i < len(s) && s[i] == '-' {
		ignore = true
		i = skipSpace(s, i+1)
	}
	j := i
	if j < len(s) && isIdentStart(s[j]) {
		for j < len(s) && isIdentChar(s[j]) {
			j++
		}
	}
	return ignore, s[i:j], j
}

// scanCommand finds the end of the command that starts at start, the first
// non-blank byte of a command in line. A command ends at a "#" that is not
// in an expression's string literal, at the end of the line and, if
// stopAtSemi, at a ";" that is not part of an expression.
func scanCommand(line string, start int, stopAtSemi bool) segment {
	_, word, wordEnd := commandWord(line, start)
	spec, _ := defaultRegistry.resolve(word)
	mode := lexPlain
	if spec != nil {
		mode = spec.lexing()
	}

	end := len(line)
	var lerr *lexError
	switch mode {
	case lexVerbatim:
		// The command is the rest of the line: end stays at the end of line.
	case lexExpr:
		end, lerr = scanExpr(line, wordEnd, func(i int, c byte, depth int) bool {
			return c == '#' || (c == ';' && stopAtSemi && depth == 0)
		})
	default:
		end = start
		for end < len(line) && line[end] != '#' && !(stopAtSemi && line[end] == ';') {
			end++
		}
	}

	text := line[start:end]
	if mode != lexVerbatim {
		text = trimSpace(text)
	}
	return segment{Start: start, End: end, Text: text, LexErr: lerr}
}

// parseSegment parses the text of one command.
func parseSegment(seg segment) (*Command, error) {
	ignore, word, wordEnd := commandWord(seg.Text, 0)
	if word == "" {
		after := trimSpace(seg.Text[wordEnd:])
		if after == "" {
			return nil, &SyntaxError{Msg: `missing command after "-"`}
		}
		bad, _ := cutWord(after)
		return nil, &UnknownCommandError{Name: bad}
	}

	spec, err := defaultRegistry.resolve(word)
	if err != nil {
		return nil, err
	}
	if seg.LexErr != nil {
		return nil, &SyntaxError{
			Command: spec.Name,
			Msg:     fmt.Sprintf("%s at column %d", seg.LexErr.Msg, seg.LexErr.Offset+1),
		}
	}

	var argsText string
	if spec.lexing() == lexVerbatim {
		// One blank separates the command from its text; the rest is the text.
		argsText = seg.Text[wordEnd:]
		if len(argsText) > 0 && isSpace(argsText[0]) {
			argsText = argsText[1:]
		}
	} else {
		argsText = trimSpace(seg.Text[wordEnd:])
	}

	args, err := spec.parseArgs(argsText)
	if err != nil {
		var unknown *UnknownCommandError
		var ambiguous *AmbiguousCommandError
		if errors.As(err, &unknown) || errors.As(err, &ambiguous) {
			return nil, err
		}
		return nil, &SyntaxError{Command: spec.Name, Msg: err.Error(), Usage: spec.Usage}
	}
	return &Command{
		Name:          spec.Name,
		IgnoreFailure: ignore,
		Args:          args,
		Raw:           seg.Text,
	}, nil
}
