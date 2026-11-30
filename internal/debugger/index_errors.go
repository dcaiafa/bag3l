package debugger

import (
	"errors"
	"fmt"
	"strings"
)

// The sentinel errors of the program index. Every error that a ProgramIndex
// method returns matches one of them with errors.Is. The ones that say more than
// the sentinel does are also one of the error types below, which errors.As
// finds.
var (
	// ErrFileNotFound means that the file is not part of the program. A
	// breakpoint in such a file is reported as unverified: all packages are
	// compiled before the program runs, so the file will not appear later.
	ErrFileNotFound = errors.New("file is not part of the program")

	// ErrAmbiguousFile means that the name matches more than one file of the
	// program by suffix, and none exactly.
	ErrAmbiguousFile = errors.New("ambiguous file name")

	// ErrInvalidPosition means that a line is below 1 or a column is negative.
	ErrInvalidPosition = errors.New("invalid source position")

	// ErrNoStatement means that no statement starts at or after the position, in
	// the file, so a breakpoint cannot be bound to it.
	ErrNoStatement = errors.New("no statement at or after the position")

	// ErrFuncNotFound means that no function goes by the name, or contains the
	// position or the address.
	ErrFuncNotFound = errors.New("function not found")

	// ErrAmbiguousFunc means that the name goes with more than one function.
	ErrAmbiguousFunc = errors.New("ambiguous function name")

	// ErrNotInProgram means that a *vm.Fn is nil or is not one of the functions of
	// the program.
	ErrNotInProgram = errors.New("function is not part of the program")

	// ErrInvalidAddress means that an address or an ip does not refer to an
	// instruction of the program.
	ErrInvalidAddress = errors.New("invalid instruction address")

	// ErrNoEntry means that a function has no instruction to bind a function
	// breakpoint to: nothing follows its prologue.
	ErrNoEntry = errors.New("function has no instruction after its prologue")
)

// FileNotFoundError is the error of ResolveFile and of the methods that take a
// file name when no file of the program has that name. It matches
// ErrFileNotFound.
type FileNotFoundError struct {
	// Name is the file name as it was asked for.
	Name string
}

func (e *FileNotFoundError) Error() string {
	return fmt.Sprintf("file %q is not part of the program", e.Name)
}

func (e *FileNotFoundError) Unwrap() error {
	return ErrFileNotFound
}

// AmbiguousFileError is the error of ResolveFile and of the methods that take a
// file name when the name is the suffix of the paths of several files. It
// matches ErrAmbiguousFile.
type AmbiguousFileError struct {
	// Name is the file name as it was asked for.
	Name string

	// Candidates are the recorded paths it matches, in sorted order.
	Candidates []string
}

func (e *AmbiguousFileError) Error() string {
	return fmt.Sprintf("file name %q is ambiguous: it matches %s",
		e.Name, strings.Join(e.Candidates, ", "))
}

func (e *AmbiguousFileError) Unwrap() error {
	return ErrAmbiguousFile
}

// NoStatementError is the error of ResolveLine when no statement starts at or
// after the position in the file. It matches ErrNoStatement.
type NoStatementError struct {
	// File is the recorded path of the file, and Line and Col the position that
	// was asked for.
	File      string
	Line, Col int
}

func (e *NoStatementError) Error() string {
	if e.Col > 0 {
		return fmt.Sprintf("no statement at or after %s:%d:%d", e.File, e.Line, e.Col)
	}
	return fmt.Sprintf("no statement at or after %s:%d", e.File, e.Line)
}

func (e *NoStatementError) Unwrap() error {
	return ErrNoStatement
}

// FuncNotFoundError is the error of LookupFunc and FuncAtPos when nothing
// matches. It matches ErrFuncNotFound.
type FuncNotFoundError struct {
	// Name is the function name that was asked for, or the position, as
	// "file:line:col", for FuncAtPos.
	Name string

	// Reason says why nothing matched. It starts in lower case and has no final
	// period.
	Reason string
}

func (e *FuncNotFoundError) Error() string {
	if e.Reason == "" {
		return fmt.Sprintf("function %q not found", e.Name)
	}
	return fmt.Sprintf("function %q not found: %s", e.Name, e.Reason)
}

func (e *FuncNotFoundError) Unwrap() error {
	return ErrFuncNotFound
}

// AmbiguousFuncError is the error of LookupFunc when a name goes with several
// functions: a package name that is the suffix of the names of several packages,
// or several functions of the main package that were declared under one name. It
// matches ErrAmbiguousFunc.
type AmbiguousFuncError struct {
	// Name is the function name as it was asked for.
	Name string

	// Candidates are the functions it goes with, ordered by package and then by
	// literal index.
	Candidates []FuncRef
}

func (e *AmbiguousFuncError) Error() string {
	names := make([]string, len(e.Candidates))
	for i, c := range e.Candidates {
		names[i] = c.String()
	}
	return fmt.Sprintf("function name %q is ambiguous: it goes with %s",
		e.Name, strings.Join(names, ", "))
}

func (e *AmbiguousFuncError) Unwrap() error {
	return ErrAmbiguousFunc
}
