package cmdlang

import (
	"errors"
	"fmt"
	"strings"
)

// ErrUnknownCommand is matched by errors.Is for every *UnknownCommandError.
var ErrUnknownCommand = errors.New("unknown command")

// ErrAmbiguousCommand is matched by errors.Is for every
// *AmbiguousCommandError.
var ErrAmbiguousCommand = errors.New("ambiguous command")

// UnknownCommandError reports a command word that is neither a command, a
// listed short form nor a prefix of a command name.
type UnknownCommandError struct {
	// Name is the word as written.
	Name string
}

func (e *UnknownCommandError) Error() string {
	return fmt.Sprintf("unknown command %q (try \"help\")", e.Name)
}

func (e *UnknownCommandError) Unwrap() error {
	return ErrUnknownCommand
}

// AmbiguousCommandError reports a command word that is a prefix of the names
// of several commands and is not itself a command or a listed short form.
type AmbiguousCommandError struct {
	// Name is the word as written.
	Name string

	// Candidates are the canonical names of the commands it is a prefix of,
	// in sorted order.
	Candidates []string
}

func (e *AmbiguousCommandError) Error() string {
	return fmt.Sprintf("ambiguous command %q: %s", e.Name,
		strings.Join(e.Candidates, ", "))
}

func (e *AmbiguousCommandError) Unwrap() error {
	return ErrAmbiguousCommand
}

// SyntaxError reports text that is not a valid command, other than an
// unknown or ambiguous command name: arguments that are missing, malformed or
// superfluous, a bad location, an unterminated string literal.
type SyntaxError struct {
	// Command is the canonical name of the command, empty if the error
	// precedes recognizing one.
	Command string

	// Msg describes the problem. It starts in lower case and has no final
	// period.
	Msg string

	// Usage is the usage line of the command, for display next to Msg. It
	// is empty when the error is not about the arguments of one command.
	Usage string
}

func (e *SyntaxError) Error() string {
	var sb strings.Builder
	if e.Command != "" {
		sb.WriteString(e.Command)
		sb.WriteString(": ")
	}
	sb.WriteString(e.Msg)
	if e.Usage != "" {
		sb.WriteString(" (usage: ")
		sb.WriteString(e.Usage)
		sb.WriteString(")")
	}
	return sb.String()
}

// ParseError is what ParseLine and ParseScript report: a cause, which is a
// *UnknownCommandError, *AmbiguousCommandError or *SyntaxError, and where the
// offending command starts. Error returns the cause's message alone, so a
// caller can format the position its own way: a script reports the file name
// it knows, an interactive prompt reports none.
type ParseError struct {
	// Line is 1-based. ParseLine always reports 1.
	Line int

	// Col is the 1-based byte column in the line of the first byte of the
	// command, which is the "-" of an ignore-failure prefix if there is one.
	Col int

	// Err is the cause.
	Err error
}

func (e *ParseError) Error() string {
	return e.Err.Error()
}

func (e *ParseError) Unwrap() error {
	return e.Err
}
