package main

import (
	"errors"
	"fmt"
	"math/rand"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/pprof"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/dcaiafa/bag3l/internal/compiler"
	"github.com/dcaiafa/bag3l/internal/fs"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib"
	libio "github.com/dcaiafa/bag3l/lib/io"
	libruntime "github.com/dcaiafa/bag3l/lib/runtime"
	"github.com/fatih/color"
)

func printSysUsage(flags *Flags) {
	bold := color.New(color.Bold)
	p := func(s string, arg ...interface{}) {
		fmt.Fprintf(os.Stderr, s+"\n", arg...)
	}

	bold.Fprintln(os.Stderr, "USAGE")
	p("  bag3l program.b3 <prog-flags>")
	p("  bag3l -c <command>")
	p("  bag3l --debug [debugger-flags] program.b3 <prog-flags>")
	p("  bag3l --debug [debugger-flags] -c <command>")
	p("  bag3l --debug-attach=ADDR [debugger-flags]")
	p("  bag3l --docs [KEY]")
	p("  bag3l --doc-get KEY")
	p("  bag3l --doc-search TERM")
	p("")

	bold.Fprintln(os.Stderr, "FLAGS")
	flags.PrintFlags(os.Stderr)

	os.Exit(1)
}

func printProgUsage(name string, flags *Flags) {
	bold := color.New(color.Bold)

	usage := name
	if flags.HasFlags() {
		usage += " [flags]"
	}
	if flags.HasArgs() {
		for _, arg := range flags.GetArgs() {
			usage += " " + arg.FullName()
		}
	}

	bold.Fprintln(os.Stderr, "USAGE")
	fmt.Fprintf(os.Stderr, "  %v\n", usage)

	if flags.HasArgs() {
		fmt.Fprintln(os.Stderr, "")
		bold.Fprintln(os.Stderr, "ARGS")
		flags.PrintArgs(os.Stderr)
	}

	if flags.HasFlags() {
		fmt.Fprintln(os.Stderr, "")
		bold.Fprintln(os.Stderr, "FLAGS")
		flags.PrintFlags(os.Stderr)
	}
	os.Exit(1)
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "Error: %v\n", err)
	os.Exit(2)
}

func main() {
	var err error

	var wg sync.WaitGroup
	defer wg.Wait()

	rand.Seed(time.Now().Unix())

	sysFlags := NewFlags()

	flagC := sysFlags.AddFlag(&Flag{Name: "c", Desc: "Specify command to execute", Value: new(string)})
	flagP := sysFlags.AddFlag(&Flag{Name: "p", Desc: "Create CPU profile", Value: new(string)})
	dbgFlags := addDebugFlags(sysFlags)
	debuggerFlags := addDebuggerFlags(sysFlags)
	docFlags := addDocFlags(sysFlags)

	args := os.Args[1:]
	if len(args) == 0 {
		printSysUsage(sysFlags)
	}

	args, err = sysFlags.Parse(args)

	if sysFlags.Help {
		printSysUsage(sysFlags)
	}

	if err != nil {
		fatal(err)
	}

	if docFlags.Requested() {
		err = docFlags.Validate(sysFlags, args)
		if err != nil {
			fatal(err)
		}
		if docFlags.Browse() {
			os.Exit(runDocs(docFlags.ViewerConfig(args)))
		}
		os.Exit(runDoc(docFlags.Config()))
	}

	err = debuggerFlags.Validate(dbgFlags, flagP)
	if err != nil {
		fatal(err)
	}
	switch {
	case debuggerFlags.Launch():
		os.Exit(runDebugCommand(debuggerFlags, *flagC.Value.(*string), args))
	case debuggerFlags.Attach():
		if flagC.Set {
			fatal(errors.New("-c cannot be used with --debug-attach"))
		}
		os.Exit(runAttach(debuggerFlags, args))
	}

	err = dbgFlags.Validate()
	if err != nil {
		fatal(err)
	}

	if *flagC.Value.(*string) == "" && len(args) == 0 {
		printSysUsage(sysFlags)
	}

	compiler := compiler.New()
	lib.RegisterAll(compiler)
	if dbgFlags.Enabled() {
		compiler.SetRetainSources(true)
	}

	var progName string
	var scriptPath string
	var scriptDir string
	var compiled *vm.Program

	if *flagC.Value.(*string) != "" {
		scriptDir, err = os.Getwd()
		if err != nil {
			fatal(err)
		}
		scriptPath = "<inline>"
		memFS := fs.NewMem()
		memFS.Put(scriptPath, []byte(*flagC.Value.(*string)))
		compiler.SetFS(memFS)
	} else {
		scriptDir, err = filepath.Abs(filepath.Dir(args[0]))
		if err != nil {
			fatal(err)
		}

		scriptPath = args[0]
		args = args[1:]
	}

	compiled, err = compiler.Compile(scriptPath)
	if err != nil {
		fatal(err)
	}

	progFlags := NewFlags()
	err = progFlags.AddFlagsFromMetadata(compiled.Metadata())
	if err != nil {
		fatal(err)
	}

	progCmdArgs := args
	args, err = progFlags.Parse(args)

	if progFlags.Help {
		printProgUsage(progName, progFlags)
	}

	if err != nil {
		fatal(err)
	}

	if len(args) != 0 {
		fatal(fmt.Errorf("unknown argument %v", args[0]))
	}

	cpuProfile := *flagP.Value.(*string)
	if cpuProfile != "" {
		f, err := os.Create(cpuProfile)
		if err != nil {
			fatal(err)
		}
		pprof.StartCPUProfile(f)
		defer pprof.StopCPUProfile()
	}

	m := vm.NewVM(compiled)
	libio.SetStdout(m, os.Stdout)
	libruntime.SetScriptDir(m, scriptDir)

	signalCh := make(chan os.Signal, 1)
	stopCh := make(chan struct{})
	defer close(stopCh)

	signal.Notify(signalCh, os.Interrupt, syscall.SIGTERM)

	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-signalCh:
				m.SignalError(errors.New("SIGINT"))
			case <-stopCh:
				return
			}
		}
	}()

	nitroParams := progFlags.GetNitroValues()
	for paramName, paramValue := range nitroParams {
		err = m.SetParam(paramName, paramValue)
		if err != nil {
			fatal(err)
		}
	}

	var programArgs []vm.Value
	if len(args) != 0 {
		programArgs = make([]vm.Value, len(args))
		for i, arg := range args {
			programArgs[i] = vm.NewString(arg)
		}
	}

	if dbgFlags.Enabled() {
		err = runDebugged(debugConfig{
			Flags:   dbgFlags,
			VM:      m,
			Program: compiled,
			Path:    scriptPath,
			Args:    progCmdArgs,
			RunArgs: programArgs,
		})
	} else {
		err = m.Run(programArgs)
	}
	if err != nil {
		// Error was already logged by error handler.
		os.Exit(1)
	}
}
