package config

import (
	"fmt"
	"strings"
)

// Pos says where a value is in the file, for the message about it: the file, the line, and the
// path of keys that leads to the value ("keys[2].action", "colors.match.fg"). The values that
// Parse makes carry the Pos of where they were read, so that whoever finds something wrong
// with one later (a key map that has a conflict, a layout that does not exist) can say where.
type Pos struct {
	// File is the name of the file, as it was given to Load or Parse.
	File string

	// Line is the line of the value, counting from 1. It is 0 if the value is not at a line.
	Line int

	// Path is the keys that lead to the value: "keys[2].action" is the action of the third
	// entry of the keys section, and "startup[0]" the first startup command. It is empty
	// for the file as a whole.
	Path string
}

// Errorf returns an *Error that is at the position.
func (p Pos) Errorf(format string, args ...any) error {
	return &Error{File: p.File, Line: p.Line, Path: p.Path, Msg: fmt.Sprintf(format, args...)}
}

// Error is a mistake in the configuration file, at a place in it. Its text is
// "FILE:LINE: PATH: what is wrong", with the parts that are not known left out.
type Error struct {
	File string
	Line int
	Path string

	// Msg says what is wrong. It starts in lower case and has no final period.
	Msg string
}

func (e *Error) Error() string {
	var sb strings.Builder
	if e.File != "" {
		sb.WriteString(e.File)
		if e.Line > 0 {
			fmt.Fprintf(&sb, ":%d", e.Line)
		}
		sb.WriteString(": ")
	}
	if e.Path != "" {
		sb.WriteString(e.Path)
		sb.WriteString(": ")
	}
	sb.WriteString(e.Msg)
	return sb.String()
}
