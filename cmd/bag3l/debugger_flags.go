package main

import (
	"errors"
	"fmt"
)

// This file is the flags of bag3l that make it a debugger (specs/debugger.md section 4):
//
//	bag3l --debug [flags] program.b3 [program-args...]
//	bag3l --debug [flags] -c CODE [program-args...]
//	bag3l --debug-attach=ADDR [flags]
//
// --debug (or -d) launches the program as a debuggee and debugs it (debug_cmd.go), and
// --debug-attach connects to a debuggee that listens (attach.go). They are system flags,
// and so are the flags of the debugger, which are errors without one of them.

// debuggerFlags are the flags that choose a debugger mode, and the ones that only a
// debugger takes.
type debuggerFlags struct {
	debug     *bool // The value of --debug and -d.
	attach    *Flag
	stdin     *Flag
	token     *Flag
	tokenFile *Flag
	line      *lineModeFlags
}

// addDebuggerFlags registers the debugger flags with the system flags.
func addDebuggerFlags(sysFlags *Flags) *debuggerFlags {
	debug := new(bool)
	sysFlags.AddFlag(&Flag{Name: "debug", Desc: "Debug the program: launch it under the debugger", Value: debug})
	sysFlags.AddFlag(&Flag{Name: "d", Desc: "The same as --debug", Value: debug})
	return &debuggerFlags{
		debug: debug,
		attach: sysFlags.AddFlag(&Flag{
			Name:  "debug-attach",
			Desc:  "Attach the debugger to a debuggee that listens on ADDR (bag3l --debug-listen=ADDR)",
			Value: new(string),
		}),
		stdin: sysFlags.AddFlag(&Flag{
			Name:  "stdin",
			Desc:  "With --debug, connect the standard input of the program to a file",
			Value: new(string),
		}),
		token: sysFlags.AddFlag(&Flag{
			Name:  "token",
			Desc:  "With --debug-attach, the session token of the debuggee",
			Value: new(string),
		}),
		tokenFile: sysFlags.AddFlag(&Flag{
			Name:  "token-file",
			Desc:  "With --debug-attach, read the session token from a file",
			Value: new(string),
		}),
		line: addLineModeFlags(sysFlags),
	}
}

// Launch reports whether --debug or -d was given.
func (d *debuggerFlags) Launch() bool {
	return *d.debug
}

// Attach reports whether --debug-attach was given.
func (d *debuggerFlags) Attach() bool {
	return d.attach.Set
}

// AttachAddr returns the value of --debug-attach.
func (d *debuggerFlags) AttachAddr() string {
	return *d.attach.Value.(*string)
}

// Stdin returns the value of --stdin.
func (d *debuggerFlags) Stdin() string {
	return *d.stdin.Value.(*string)
}

// Token returns the --token flag.
func (d *debuggerFlags) Token() *Flag {
	return d.token
}

// TokenFile returns the --token-file flag.
func (d *debuggerFlags) TokenFile() *Flag {
	return d.tokenFile
}

// Line returns the flags of the front end.
func (d *debuggerFlags) Line() *lineModeFlags {
	return d.line
}

// Validate checks the flags against each other and against the other system flags:
// listen is the --debug-* flags of a debuggee, and profile is -p. The modes exclude each
// other, a debugger is not a debuggee and is not profiled, and the flags of a mode are
// errors without it.
func (d *debuggerFlags) Validate(listen *debugFlags, profile *Flag) error {
	launch, attach := d.Launch(), d.Attach()
	switch {
	case launch && attach:
		return errors.New("--debug and --debug-attach cannot be used together")
	case launch || attach:
		mode := "--debug"
		if attach {
			mode = "--debug-attach"
		}
		switch {
		case listen.Given() != "":
			return fmt.Errorf("%s cannot be used with %s", listen.Given(), mode)
		case profile.Set:
			return fmt.Errorf("%s cannot be used with %s", profile.FullName(), mode)
		}
	default:
		given := d.line.Given()
		if given != "" {
			return fmt.Errorf("%s requires --debug or --debug-attach", given)
		}
	}
	if d.stdin.Set && !launch {
		return errors.New("--stdin requires --debug")
	}
	for _, f := range []*Flag{d.token, d.tokenFile} {
		if f.Set && !attach {
			return fmt.Errorf("%s requires --debug-attach", f.FullName())
		}
	}
	if attach && d.AttachAddr() == "" {
		return errors.New("--debug-attach: empty address")
	}
	return nil
}
