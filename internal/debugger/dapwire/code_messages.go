package dapwire

import (
	"github.com/google/go-dap"
)

// The custom requests of spec 13.5 besides bag3l/status (messages.go). A position
// in them (a line, a column, the line and column of a source range) is in the
// client's terms, as in the standard requests: counted from the base the client
// declared in initialize, and a column in UTF-16 code units. A source is a
// dap.Source as the standard requests give it. Every list is non-nil in a body
// the debuggee sends, and every id is positive.
const (
	CmdCoroutines = "bag3l/coroutines"
	CmdFunctions  = "bag3l/functions"
	CmdFunctionAt = "bag3l/functionAt"
	CmdPackages   = "bag3l/packages"
)

// The values of CoroutineInfo.State.
const (
	// CoroutineStateRunning: the coroutine that hit the stop.
	CoroutineStateRunning = "running"

	// CoroutineStateReady: the coroutine waits to be dispatched, which the stop
	// forbids.
	CoroutineStateReady = "ready"

	// CoroutineStateBlocked: the coroutine is inside a native function that has not
	// returned (CoroutineInfo.BlockedIn).
	CoroutineStateBlocked = "blocked"
)

// CoroutinesRequest is bag3l/coroutines. It has no arguments, and the program must
// be stopped: while it runs the answer is an error response with the message
// "notStopped".
type CoroutinesRequest struct {
	dap.Request
}

// CoroutinesResponse is the response to bag3l/coroutines.
type CoroutinesResponse struct {
	dap.Response

	Body CoroutinesBody `json:"body"`
}

// CoroutinesBody is the body of CoroutinesResponse.
type CoroutinesBody struct {
	// Coroutines are the live coroutines of the stopped program, by id. One that has
	// exited is not listed: the thread event tells of the exit.
	Coroutines []CoroutineInfo `json:"coroutines"`
}

// CoroutineInfo describes a coroutine (spec 12.1).
type CoroutineInfo struct {
	// ID is the id of the coroutine, which is its DAP thread id.
	ID int `json:"id"`

	// Name is "main" or "co <id>: <entry function>".
	Name string `json:"name"`

	// State is one of the CoroutineState constants.
	State string `json:"state"`

	// BlockedIn is the native function a blocked coroutine is inside.
	BlockedIn string `json:"blockedIn,omitempty"`

	// Entry is the function the coroutine started with.
	Entry string `json:"entry"`

	// Top is the innermost frame that runs Bag3l code, which is where the coroutine
	// is: for a blocked or ready coroutine, the call of the native function. Its id is
	// good for scopes, as the ids of stackTrace are. It is absent for a coroutine
	// that has no such frame.
	Top *dap.StackFrame `json:"top,omitempty"`
}

// FunctionsRequest is bag3l/functions.
type FunctionsRequest struct {
	dap.Request

	Arguments *FunctionsArguments `json:"arguments,omitempty"`
}

// FunctionsArguments are the arguments of bag3l/functions.
type FunctionsArguments struct {
	// Filter lists the functions whose qualified name (the package, a dot and the
	// name: "main.add", "main/greet.hello", "main.$anon") contains it. It is case
	// sensitive. Empty lists every function.
	Filter string `json:"filter,omitempty"`
}

// FunctionsResponse is the response to bag3l/functions.
type FunctionsResponse struct {
	dap.Response

	Body FunctionsBody `json:"body"`
}

// FunctionsBody is the body of FunctionsResponse.
type FunctionsBody struct {
	// Functions are the functions of Bag3l that match, nested ones included, by
	// package and then by the order the compiler made them in. The builtin packages
	// have none.
	Functions []FunctionInfo `json:"functions"`
}

// FunctionInfo describes a function of Bag3l. It is the body of FunctionAtResponse.
type FunctionInfo struct {
	// Name is the name the stack shows for the function ("$anon" for a function
	// literal, "$defer" for the thunk of a defer, "$init" and "$main" for the ones the
	// compiler makes for a package), and Package the name of its package.
	Name    string `json:"name"`
	Package string `json:"package"`

	// Kind is "func", "closure", "iterBody", "deferThunk", "pkgMain" or "unknown".
	Kind string `json:"kind"`

	// Source, Line, Column, EndLine and EndColumn are the source range of the
	// function: from where it is declared to its closing token. They are absent for
	// a function the compiler made and that has none.
	Source    *dap.Source `json:"source,omitempty"`
	Line      int         `json:"line,omitempty"`
	Column    int         `json:"column,omitempty"`
	EndLine   int         `json:"endLine,omitempty"`
	EndColumn int         `json:"endColumn,omitempty"`

	// BaseAddress is the address of the function's first instruction, in the form
	// disassemble takes, and InstructionCount the number of its instructions: they
	// are all the instructions of the function, from the base address on.
	BaseAddress      string `json:"baseAddress"`
	InstructionCount int    `json:"instructionCount"`
}

// FunctionAtRequest is bag3l/functionAt.
type FunctionAtRequest struct {
	dap.Request

	Arguments FunctionAtArguments `json:"arguments"`
}

// FunctionAtArguments are the arguments of bag3l/functionAt: an address, or a
// source position. If both are given, the address is used.
type FunctionAtArguments struct {
	// Address is the address of an instruction of the function.
	Address string `json:"address,omitempty"`

	// Source, Line and Column are a position in a source, which is found by its path
	// or its sourceReference. A Column of 0 is the whole line.
	Source *dap.Source `json:"source,omitempty"`
	Line   int         `json:"line,omitempty"`
	Column int         `json:"column,omitempty"`
}

// FunctionAtResponse is the response to bag3l/functionAt: the innermost function
// that contains the address or the position.
type FunctionAtResponse struct {
	dap.Response

	Body FunctionInfo `json:"body"`
}

// PackagesRequest is bag3l/packages. It has no arguments.
type PackagesRequest struct {
	dap.Request
}

// PackagesResponse is the response to bag3l/packages.
type PackagesResponse struct {
	dap.Response

	Body PackagesBody `json:"body"`
}

// PackagesBody is the body of PackagesResponse.
type PackagesBody struct {
	// Packages are the packages of the program in the order of its package list,
	// which ends with the main package.
	Packages []PackageInfo `json:"packages"`
}

// PackageInfo describes a package.
type PackageInfo struct {
	// Name is the name of the package: the one it is registered under for a builtin
	// package, and the path it was imported by for any other.
	Name string `json:"name"`

	// Index is the position of the package in the program's list, which is the
	// package index of an address.
	Index int `json:"index"`

	// Builtin says that the package is part of the standard library, and has no
	// source.
	Builtin bool `json:"builtin"`

	// Imports are the names the package's code sees other packages by: first those
	// of the whole package, then those of each file, in the order of the files.
	Imports []ImportInfo `json:"imports"`

	// Globals are the named global variables of the package, by index.
	Globals []GlobalInfo `json:"globals"`
}

// ImportInfo is a package that is imported under a name.
type ImportInfo struct {
	// Name is the name the importing code uses.
	Name string `json:"name"`

	// Package is the name of the package imported and PackageIndex its position in
	// the program's list.
	Package      string `json:"package"`
	PackageIndex int    `json:"packageIndex"`

	// Source is the file whose import statement it is. It is absent for an import
	// that every file of the package has (the automatic imports of the main package).
	Source *dap.Source `json:"source,omitempty"`
}

// GlobalInfo is a named global variable of a package.
type GlobalInfo struct {
	Name string `json:"name"`

	// Index is the variable's position among the globals of the package, the
	// operand of the instructions that read and write it.
	Index int `json:"index"`

	// Source, Line and Column are where the variable is declared.
	Source *dap.Source `json:"source,omitempty"`
	Line   int         `json:"line,omitempty"`
	Column int         `json:"column,omitempty"`
}

// registerCode adds the custom requests of this file to the codec.
func registerCode(c *dap.Codec) {
	register(c, CmdCoroutines,
		func() dap.Message { return &CoroutinesRequest{} },
		func() dap.Message { return &CoroutinesResponse{} })
	register(c, CmdFunctions,
		func() dap.Message { return &FunctionsRequest{} },
		func() dap.Message { return &FunctionsResponse{} })
	register(c, CmdFunctionAt,
		func() dap.Message { return &FunctionAtRequest{} },
		func() dap.Message { return &FunctionAtResponse{} })
	register(c, CmdPackages,
		func() dap.Message { return &PackagesRequest{} },
		func() dap.Message { return &PackagesResponse{} })
}
