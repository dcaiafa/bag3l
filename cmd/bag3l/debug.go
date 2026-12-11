package main

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver"
	"github.com/dcaiafa/bag3l/internal/vm"
	libio "github.com/dcaiafa/bag3l/lib/io"
)

// This file is all of the debugger in the bag3l command (specs/debugger.md
// sections 4 and 5). The debug API is off unless --debug-listen is given, and
// this file keeps it so: without the flag main only registers and checks the
// flags (addDebugFlags, debugFlags.Validate), and nothing else here runs. The
// debugger packages are linked into the command, but nothing of them runs
// until they are asked for: their package-level initializers only build tables
// and error values, and the engine, the server, the listener and every
// goroutine of theirs are created in runDebugged, and only there.

// exitGrace is how long the process stays up after the program has ended, for
// a client that is attached to read what the debuggee sent it (exited and
// terminated) and to disconnect. Closing the connection at once could lose
// data that is still in the TCP buffers: the process exits as soon as the
// client has gone, or when the grace is over.
const exitGrace = 2 * time.Second

// debugFlags are the --debug-* system flags.
type debugFlags struct {
	listen    *Flag
	nowait    *Flag
	tokenFile *Flag
}

// addDebugFlags registers the debug flags with the system flags.
func addDebugFlags(sysFlags *Flags) *debugFlags {
	return &debugFlags{
		listen: sysFlags.AddFlag(&Flag{
			Name:  "debug-listen",
			Desc:  "Enable the remote debug API and listen on ADDR: PORT, HOST:PORT or unix:PATH",
			Value: new(string),
		}),
		nowait: sysFlags.AddFlag(&Flag{
			Name:  "debug-nowait",
			Desc:  "With --debug-listen, run at once instead of waiting for a debugger",
			Value: new(bool),
		}),
		tokenFile: sysFlags.AddFlag(&Flag{
			Name:  "debug-token-file",
			Desc:  "With --debug-listen, read the session token from a file instead of generating one",
			Value: new(string),
		}),
	}
}

// Enabled reports whether --debug-listen was given.
func (d *debugFlags) Enabled() bool {
	return d.listen.Set
}

// Addr returns the value of --debug-listen.
func (d *debugFlags) Addr() string {
	return *d.listen.Value.(*string)
}

// NoWait returns the value of --debug-nowait.
func (d *debugFlags) NoWait() bool {
	return *d.nowait.Value.(*bool)
}

// TokenFile returns the value of --debug-token-file.
func (d *debugFlags) TokenFile() string {
	return *d.tokenFile.Value.(*string)
}

// Given returns the first of the flags that was given, as it is written
// (--debug-listen), or "" if none was.
func (d *debugFlags) Given() string {
	for _, f := range []*Flag{d.listen, d.nowait, d.tokenFile} {
		if f.Set {
			return f.FullName()
		}
	}
	return ""
}

// Validate checks the flags: --debug-nowait and --debug-token-file are errors
// without --debug-listen, and the address must be one that the server accepts.
// The token file is checked when the server is created, which is after the
// program has compiled.
func (d *debugFlags) Validate() error {
	if !d.listen.Set {
		switch {
		case d.nowait.Set:
			return errors.New("--debug-nowait requires --debug-listen")
		case d.tokenFile.Set:
			return errors.New("--debug-token-file requires --debug-listen")
		}
		return nil
	}

	_, err := dapserver.ParseAddress(d.Addr())
	if err != nil {
		return fmt.Errorf("--debug-listen: %w", err)
	}
	if d.tokenFile.Set && d.TokenFile() == "" {
		// The server would take an empty path for "generate a token".
		return errors.New("--debug-token-file: empty path")
	}
	return nil
}

// debugConfig is the input of runDebugged. It is not retained.
type debugConfig struct {
	// Flags are the debug flags, checked, with --debug-listen given.
	Flags *debugFlags

	// VM is the machine that runs the program, which it has not run yet, and
	// Program is what it was created for.
	VM      *vm.VM
	Program *vm.Program

	// Path is the program as the command line named it ("<inline>" for -c), and
	// Args its arguments as given. bag3l/status reports them.
	Path string
	Args []string

	// RunArgs are the arguments that VM.Run is called with.
	RunArgs []vm.Value
}

// runDebugged runs the program under the debugger and returns what VM.Run
// returns, the way main would have it. main calls it, instead of VM.Run, only
// when --debug-listen was given.
//
// It creates the engine and the server, which opens the listener, prints the
// startup line and starts accepting clients, and runs the program. Unless
// --debug-nowait was given the program does not execute an instruction until a
// client has attached and sent configurationDone. When the program has ended
// it gives an attached client the time to read the end of the session
// (exitGrace), and closes the server. An error in the setup ends the command
// as fatal does.
func runDebugged(cfg debugConfig) error {
	m := cfg.VM

	sink := dapserver.NewEventSink()
	eng, err := debugger.New(debugger.Config{
		VM:           m,
		Program:      cfg.Program,
		WaitForStart: !cfg.Flags.NoWait(),
		OnEvent:      sink.Handle,
		Logf:         debugLogf,
	})
	if err != nil {
		fatal(err)
	}

	srv, err := dapserver.New(dapserver.Config{
		Engine:    eng,
		Events:    sink,
		Addr:      cfg.Flags.Addr(),
		TokenFile: cfg.Flags.TokenFile(),
		Program:   dapserver.ProgramInfo{Path: cfg.Path, Args: cfg.Args},
		Stderr:    os.Stderr,
		Logf:      debugLogf,
	})
	if err != nil {
		fatal(err)
	}
	defer func() {
		err := srv.Close()
		if err != nil {
			debugLogf("closing the server: %v", err)
		}
	}()

	// abort ends the command on a setup error from here on. Unlike fatal alone
	// it closes the server first, so that a Unix socket does not stay behind.
	abort := func(err error) {
		_ = srv.Close()
		fatal(err)
	}

	// The session of the client that attached last, which the process waits for
	// when the program has ended.
	var lastSession atomic.Pointer[dapserver.Session]
	srv.OnAttach(func(s *dapserver.Session) { lastSession.Store(s) })

	// ----------------------------------------------------------------------
	// Handler groups of internal/debugger/dapserver are registered here (one
	// group per file: dapserver.Register, or srv.Handle), with their lifecycle
	// hooks (srv.OnAttach, srv.OnDetach, srv.OnConnectionLost). It is after the
	// server has been created and before it starts accepting clients. eng, srv
	// and m (the VM) are in scope, and a registration that fails is a setup
	// error: abort(err).
	// ----------------------------------------------------------------------

	err = dapserver.RegisterCode(srv, eng)
	if err != nil {
		abort(err)
	}
	err = dapserver.RegisterExecution(srv, eng)
	if err != nil {
		abort(err)
	}
	forwardOutput(m, srv)

	stopSignals := terminateOnSignal(eng)
	defer stopSignals()

	err = srv.Start() // Prints the startup line.
	if err != nil {
		abort(err)
	}

	runErr := m.Run(cfg.RunArgs)
	waitForClient(eng, &lastSession)
	return runErr
}

// forwardOutput puts the output forwarder of the server (spec 13.1,
// forwardOutput) around what the program writes: the VM's stdout and stderr, and
// the report of the error that ends a coroutine, which the VM prints on the
// standard error and which goes through the stderr writer from here on. Each still
// writes where it did, and the client that asked for the output is sent a copy
// while it is attached (dapserver.OutputForwarder). It is done once, before the VM
// runs.
//
// The termination that the debugger asked for (a client ending the program, or a signal,
// which the command turns into the same) is not reported: the error and its stack tell
// nothing that the one who asked for it does not know, and they would be the last thing
// that a debugger that ended the program of its own debuggee shows. The process still
// ends with the status of an error, which is what the exited event says.
func forwardOutput(m *vm.VM, srv *dapserver.Server) {
	fwd := dapserver.NewOutputForwarder(srv)
	libio.SetStdout(m, fwd.WrapStdout(libio.Stdout(m)))
	libio.SetStderr(m, fwd.WrapStderr(libio.Stderr(m)))
	m.SetErrLogger(func(err error) {
		if errors.Is(err, debugger.ErrTerminated) {
			return
		}
		fmt.Fprintln(libio.Stderr(m), err)
	})
}

// terminateOnSignal makes SIGINT and SIGTERM end the program through the
// engine. The handler that main installs only injects an error into the VM,
// which a program that has not started (it waits for a client at the start
// gate) or that is stopped never sees: Terminate also opens the gate and
// resumes the stop, so that the signal ends the program in every state, as it
// does without the debugger. It returns the function that undoes it.
func terminateOnSignal(eng *debugger.Engine) (stop func()) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)

	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			select {
			case <-signals:
				err := eng.Terminate()
				if err != nil {
					debugLogf("terminating the program: %v", err)
				}
			case <-done:
				return
			}
		}
	})

	return func() {
		signal.Stop(signals)
		close(done)
		wg.Wait()
	}
}

// waitForClient is what the process does between the end of the program and
// the close of the server: it waits until the engine has delivered everything
// it has to say (the last event is terminated), and then until the client that
// is attached, if there is one, has gone. Both waits end at exitGrace, in all.
func waitForClient(eng *debugger.Engine, lastSession *atomic.Pointer[dapserver.Session]) {
	timer := time.NewTimer(exitGrace)
	defer timer.Stop()

	select {
	case <-eng.Done():
	case <-timer.C:
		return
	}

	// A session that has ended costs nothing to wait for. Ended, and not the
	// session's context: a disconnect cancels the context before its response
	// is written.
	sess := lastSession.Load()
	if sess == nil {
		return
	}
	select {
	case <-sess.Ended():
	case <-timer.C:
	}
}

// debugLogf reports an internal error of the debugger on stderr.
func debugLogf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "bag3l: debugger: %s\n", fmt.Sprintf(format, args...))
}
