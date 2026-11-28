package dapserver_test

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// These tests run the code and source requests over the real engine, on a program
// whose sources are retained, as a debuggee's are.

// codeProgram has a global, a function, and a main whose line 10 has two
// statements: the second starts after characters that are more than one byte (é is
// two, the emoji four) and more than one UTF-16 unit (the emoji is two), so that
// the column it is at is three numbers: 20 in bytes, 17 in UTF-16 units from 1, and
// 16 from 0. main ends by blocking, which is where a test stops it.
const codeProgram = `import "dbg"

var counter = 1

func add(a, b) {
	return a + b
}

func main() {
	var s = "é😀"; print(s)
	print(add(counter, 2))
	dbg.block()
}
`

// startCode runs the program in files (dbgtest.MainFile is its main file) under an
// engine, with the sources retained, behind a server that has the code handlers. The
// program waits at the start gate.
func startCode(t *testing.T, files map[string]string, opts ...dbgtest.Option) *engineHarness {
	t.Helper()
	sink := dapserver.NewEventSink()
	handler, waitFirst := sinkHandler(sink)
	opts = append([]dbgtest.Option{dbgtest.WithEventHandler(handler), dbgtest.RetainSources(), dbgtest.WaitForStart()}, opts...)
	s := dbgtest.NewFiles(t, files, opts...)
	waitFirst()
	eh := &engineHarness{harness: startServer(t, withEngine(s.Engine()), withSink(sink)), s: s}
	require.NoError(t, dapserver.RegisterCode(eh.srv, s.Engine()))
	return eh
}

// attachCode starts codeProgram and attaches a client to it.
func attachCode(t *testing.T, args dapwire.AttachArguments) (*engineHarness, *daptest.Client) {
	t.Helper()
	eh := startCode(t, map[string]string{dbgtest.MainFile: codeProgram})
	args.Token = testToken
	c := eh.dial()
	c.Connect(args)
	return eh, c
}

func codeHeader(command string) dap.Request { return dapwire.RequestHeader(command) }

// codeFunction returns the function that bag3l/functions lists under the qualified name.
func codeFunction(t *testing.T, c *daptest.Client, qualified string) dapwire.FunctionInfo {
	t.Helper()
	resp := daptest.CallAs[*dapwire.FunctionsResponse](c, &dapwire.FunctionsRequest{
		Request:   codeHeader(dapwire.CmdFunctions),
		Arguments: &dapwire.FunctionsArguments{Filter: qualified},
	})
	for _, f := range resp.Body.Functions {
		if f.Package+"."+f.Name == qualified {
			return f
		}
	}
	t.Fatalf("no function %s in %+v", qualified, resp.Body.Functions)
	return dapwire.FunctionInfo{}
}

// The locations of a range are the statement starts in it, in the client's
// columns: UTF-16 units, from the base the client declared. A file that is not part
// of the program has none.
func TestCodeBreakpointLocations(t *testing.T) {
	eh, c := attachCode(t, dapwire.AttachArguments{})
	locations := func(c *daptest.Client, path string, args dap.BreakpointLocationsArguments) []dap.BreakpointLocation {
		args.Source = dap.Source{Path: path}
		resp := daptest.CallAs[*dap.BreakpointLocationsResponse](c, &dap.BreakpointLocationsRequest{
			Request:   codeHeader("breakpointLocations"),
			Arguments: &args,
		})
		return resp.Body.Breakpoints
	}
	main := dbgtest.MainFile

	require.Equal(t, []dap.BreakpointLocation{{Line: 10, Column: 2}, {Line: 10, Column: 17}},
		locations(c, main, dap.BreakpointLocationsArguments{Line: 10}), "a line")
	require.Equal(t,
		[]dap.BreakpointLocation{{Line: 6, Column: 2}, {Line: 10, Column: 2}, {Line: 10, Column: 17}, {Line: 11, Column: 2}},
		locations(c, main, dap.BreakpointLocationsArguments{Line: 6, EndLine: 11}), "lines")
	require.Equal(t, []dap.BreakpointLocation{{Line: 10, Column: 17}, {Line: 11, Column: 2}},
		locations(c, main, dap.BreakpointLocationsArguments{Line: 10, Column: 3, EndLine: 11}), "from a column")
	require.Equal(t, []dap.BreakpointLocation{{Line: 10, Column: 2}},
		locations(c, main, dap.BreakpointLocationsArguments{Line: 10, EndColumn: 17}), "up to a column that is not in it")
	require.Equal(t, []dap.BreakpointLocation{}, locations(c, main, dap.BreakpointLocationsArguments{Line: 9}), "no statement")
	require.Equal(t, []dap.BreakpointLocation{}, locations(c, "nowhere.b3", dap.BreakpointLocationsArguments{Line: 10}), "no such file")

	// A client that counts from 0 is told the same places, as it counts them.
	require.IsType(t, &dap.DisconnectResponse{}, c.Disconnect(false))
	zero := eh.dial()
	require.NoError(t, zero.SendRaw([]byte(requestFrame(100, "initialize",
		`{"adapterID":"bag3l","linesStartAt1":false,"columnsStartAt1":false}`))))
	require.IsType(t, &dap.InitializeResponse{}, zero.NextResponse())
	zero.Attach(dapwire.AttachArguments{Token: testToken})
	require.Equal(t, []dap.BreakpointLocation{{Line: 9, Column: 1}, {Line: 9, Column: 16}},
		locations(zero, main, dap.BreakpointLocationsArguments{Line: 9}))
}

// disassemble gives exactly the instructions asked for. Outside the function there
// are fillers, with the addresses that flat arithmetic gives them, and inside it the
// instructions are symbolized, with a source location where the position table has
// an entry. A breakpoint on an instruction does not show: it is shown as the original.
func TestCodeDisassembleAroundAFunction(t *testing.T) {
	eh, c := attachCode(t, dapwire.AttachArguments{})
	add := codeFunction(t, c, "main.add")
	base, err := vm.ParseAddr(add.BaseAddress)
	require.NoError(t, err)
	n := add.InstructionCount
	require.Greater(t, n, 2)

	disassemble := func(offset, count int) []dap.DisassembledInstruction {
		resp := daptest.CallAs[*dap.DisassembleResponse](c, &dap.DisassembleRequest{
			Request: codeHeader("disassemble"),
			Arguments: dap.DisassembleArguments{
				MemoryReference: add.BaseAddress, InstructionOffset: offset, InstructionCount: count, ResolveSymbols: true,
			},
		})
		require.Len(t, resp.Body.Instructions, count)
		return resp.Body.Instructions
	}

	// Three before the first instruction, the function, and two after the last.
	insts := disassemble(-3, 3+n+2)
	var stmt *dap.DisassembledInstruction // The one that starts the statement of the function.
	for i, in := range insts {
		require.Equal(t, vm.FormatAddr(base-3+uint64(i)), in.Address, "flat address arithmetic")
		if i < 3 || i >= 3+n {
			require.Equal(t, "invalid", in.Instruction, "instruction %d is outside the function", i)
			require.Nil(t, in.Location)
			continue
		}
		require.NotEqual(t, "invalid", in.Instruction)
		if in.Column != 0 {
			stmt = &insts[i]
		}
	}
	require.Equal(t, "main.add", insts[3].Symbol, "the function's name is at its first instruction")
	require.Empty(t, insts[4].Symbol)

	// The statement is where the source says, and in the source the client can fetch.
	require.NotNil(t, stmt)
	require.Equal(t, 6, stmt.Line)
	require.Equal(t, 2, stmt.Column)
	require.Equal(t, dbgtest.MainFile, stmt.Location.Path)
	require.Equal(t, dbgtest.MainFile, stmt.Location.Name)

	// Operands are symbolized: the arguments are loaded by name.
	var text string
	for _, in := range insts[3 : 3+n] {
		text += in.Instruction + "\n"
	}
	require.Contains(t, text, "; a\n")
	require.Contains(t, text, "; b\n")

	// The filler is marked as the protocol says, which go-dap's type cannot show.
	frames := eh.tr.ServerFrames()
	require.Contains(t, frames[len(frames)-1], `"presentationHint":"invalid"`)

	// A breakpoint at an instruction patches it. The disassembly is as it was.
	bp, err := eh.s.Engine().AddInstructionBreakpoint(base + 1)
	require.NoError(t, err)
	require.True(t, bp.Verified, bp.Message)
	require.Equal(t, insts, disassemble(-3, 3+n+2))

	// The count is bounded, and the reference must be one.
	for _, args := range []dap.DisassembleArguments{
		{MemoryReference: add.BaseAddress, InstructionCount: 0},
		{MemoryReference: add.BaseAddress, InstructionCount: 100000},
		{MemoryReference: "1234", InstructionCount: 1},
		{MemoryReference: "0x00ff000000000000", InstructionCount: 1},
	} {
		resp := c.Call(&dap.DisassembleRequest{Request: codeHeader("disassemble"), Arguments: args})
		require.IsType(t, &dap.ErrorResponse{}, resp, "%+v", args)
	}
}

// loadedSources lists every file the program was compiled from with its checksum, and
// source answers with the text by sourceReference, which a client that asked for
// them is given, or by path.
func TestCodeSources(t *testing.T) {
	sum := sha256.Sum256([]byte(codeProgram))
	checksums := []dap.Checksum{{Algorithm: "SHA256", Checksum: hex.EncodeToString(sum[:])}}
	sourceText := func(c *daptest.Client, args dap.SourceArguments) string {
		return daptest.CallAs[*dap.SourceResponse](c, &dap.SourceRequest{Request: codeHeader("source"), Arguments: args}).Body.Content
	}
	loaded := func(c *daptest.Client) []dap.Source {
		return daptest.CallAs[*dap.LoadedSourcesResponse](c, &dap.LoadedSourcesRequest{Request: codeHeader("loadedSources")}).Body.Sources
	}

	t.Run("by path", func(t *testing.T) {
		_, c := attachCode(t, dapwire.AttachArguments{})
		require.Equal(t, []dap.Source{{Name: dbgtest.MainFile, Path: dbgtest.MainFile, Checksums: checksums}}, loaded(c),
			"no sourceReference: the client was not asked to fetch it")
		// A path as another client writes it names the same file.
		for _, path := range []string{dbgtest.MainFile, "./" + dbgtest.MainFile, "/work/project/" + dbgtest.MainFile} {
			require.Equal(t, codeProgram, sourceText(c, dap.SourceArguments{Source: &dap.Source{Path: path}}), path)
		}
		require.IsType(t, &dap.ErrorResponse{}, c.Call(&dap.SourceRequest{
			Request: codeHeader("source"), Arguments: dap.SourceArguments{Source: &dap.Source{Path: "other.b3"}}}))
	})

	t.Run("by reference", func(t *testing.T) {
		_, c := attachCode(t, dapwire.AttachArguments{SourceReferences: true})
		sources := loaded(c)
		require.Len(t, sources, 1)
		ref := sources[0].SourceReference
		require.Positive(t, ref)
		require.Equal(t, checksums, sources[0].Checksums)

		require.Equal(t, codeProgram, sourceText(c, dap.SourceArguments{Source: &dap.Source{SourceReference: ref}}))
		require.Equal(t, codeProgram, sourceText(c, dap.SourceArguments{SourceReference: ref}), "the argument of old clients")
		require.IsType(t, &dap.ErrorResponse{}, c.Call(&dap.SourceRequest{
			Request: codeHeader("source"), Arguments: dap.SourceArguments{SourceReference: ref + 1}}))
	})

	t.Run("of several packages", func(t *testing.T) {
		util := filepath.Join("util", "util.b3")
		files := map[string]string{
			dbgtest.MainFile: "import \"//util\"\nfunc main() { util.f() }\n",
			util:             "func f() {}\n",
		}
		eh := startCode(t, files)
		c := eh.dial()
		c.Connect(dapwire.AttachArguments{Token: testToken, SourceReferences: true})

		byPath := make(map[string]dap.Source)
		for _, src := range loaded(c) {
			byPath[src.Path] = src
		}
		require.Len(t, byPath, 2)
		require.NotEqual(t, byPath[util].SourceReference, byPath[dbgtest.MainFile].SourceReference)
		for path, text := range files {
			sum := sha256.Sum256([]byte(text))
			require.Equal(t, hex.EncodeToString(sum[:]), byPath[path].Checksums[0].Checksum, path)
			require.Equal(t, text, sourceText(c, dap.SourceArguments{Source: &dap.Source{SourceReference: byPath[path].SourceReference}}), path)
			require.Equal(t, text, sourceText(c, dap.SourceArguments{Source: &dap.Source{Path: path}}), path)
		}
	})
}

// bag3l/functions lists the functions that match a filter, with where each is, and
// bag3l/functionAt finds the one that has an address or a position, so that a client
// can disassemble all of it.
func TestCodeFunctionsAndFunctionAt(t *testing.T) {
	_, c := attachCode(t, dapwire.AttachArguments{})

	all := daptest.CallAs[*dapwire.FunctionsResponse](c, &dapwire.FunctionsRequest{Request: codeHeader(dapwire.CmdFunctions)})
	var names []string
	for _, f := range all.Body.Functions {
		names = append(names, f.Package+"."+f.Name)
	}
	require.Subset(t, names, []string{"main.add", "main.main", "main.$init"})

	add := codeFunction(t, c, "main.add")
	require.Equal(t, "func", add.Kind)
	require.Equal(t, dbgtest.MainFile, add.Source.Path)
	require.Equal(t, 5, add.Line)
	require.Equal(t, 7, add.EndLine)
	require.Positive(t, add.InstructionCount)
	filtered := daptest.CallAs[*dapwire.FunctionsResponse](c, &dapwire.FunctionsRequest{
		Request: codeHeader(dapwire.CmdFunctions), Arguments: &dapwire.FunctionsArguments{Filter: "main.add"}})
	require.Len(t, filtered.Body.Functions, 1)
	require.Equal(t, add, filtered.Body.Functions[0])

	functionAt := func(args dapwire.FunctionAtArguments) dapwire.FunctionInfo {
		return daptest.CallAs[*dapwire.FunctionAtResponse](c, &dapwire.FunctionAtRequest{
			Request: codeHeader(dapwire.CmdFunctionAt), Arguments: args}).Body
	}
	base, err := vm.ParseAddr(add.BaseAddress)
	require.NoError(t, err)
	require.Equal(t, add, functionAt(dapwire.FunctionAtArguments{Address: vm.FormatAddr(base + 2)}), "by address")
	require.Equal(t, add, functionAt(dapwire.FunctionAtArguments{
		Source: &dap.Source{Path: dbgtest.MainFile}, Line: 6}), "by position")
	main := functionAt(dapwire.FunctionAtArguments{Source: &dap.Source{Path: dbgtest.MainFile}, Line: 10, Column: 17})
	require.Equal(t, "main", main.Name)
	require.Equal(t, 9, main.Line)

	for _, args := range []dapwire.FunctionAtArguments{
		{},
		{Address: "nonsense"},
		{Address: vm.FormatAddr(base + 1<<20)},
		{Source: &dap.Source{Path: "other.b3"}, Line: 1},
	} {
		resp := c.Call(&dapwire.FunctionAtRequest{Request: codeHeader(dapwire.CmdFunctionAt), Arguments: args})
		require.IsType(t, &dap.ErrorResponse{}, resp, "%+v", args)
	}
}

// bag3l/packages lists the packages with the names they import others by and their
// global variables.
func TestCodePackages(t *testing.T) {
	_, c := attachCode(t, dapwire.AttachArguments{})
	resp := daptest.CallAs[*dapwire.PackagesResponse](c, &dapwire.PackagesRequest{Request: codeHeader(dapwire.CmdPackages)})
	pkgs := resp.Body.Packages
	require.Greater(t, len(pkgs), 2)

	byName := make(map[string]dapwire.PackageInfo)
	for i, p := range pkgs {
		require.Equal(t, i, p.Index)
		byName[p.Name] = p
	}
	require.True(t, byName["dbg"].Builtin)
	require.Empty(t, byName["dbg"].Globals)

	main := pkgs[len(pkgs)-1]
	require.Equal(t, "main", main.Name)
	require.False(t, main.Builtin)
	require.Len(t, main.Globals, 1)
	require.Equal(t, "counter", main.Globals[0].Name)
	require.Equal(t, 3, main.Globals[0].Line)
	require.Equal(t, dbgtest.MainFile, main.Globals[0].Source.Path)

	// The import of a file is in the scope of that file, and the automatic imports of
	// the main package, which include dbg, are in every one.
	var dbg []dapwire.ImportInfo
	for _, imp := range main.Imports {
		if imp.Name == "dbg" {
			dbg = append(dbg, imp)
		}
	}
	require.Len(t, dbg, 2)
	require.Nil(t, dbg[0].Source)
	require.NotNil(t, dbg[1].Source)
	require.Equal(t, dbgtest.MainFile, dbg[1].Source.Path)
	for _, imp := range dbg {
		require.Equal(t, "dbg", imp.Package)
		require.Equal(t, "dbg", pkgs[imp.PackageIndex].Name)
	}
}

// A disassembly waits for the program to stop, if it runs. It is given up when the
// session ends, and not answered, so that it does not hold up a disconnect while a
// native function keeps the program from reaching a stop.
func TestCodeDisassembleIsGivenUpWhenTheSessionEnds(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseSpin := func() { releaseOnce.Do(func() { close(release) }) }
	spin := func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
		close(started)
		<-release // The coroutine is busy in Go code: it cannot be stopped until this returns.
		return nil, nil
	}
	eh := startCode(t, map[string]string{dbgtest.MainFile: `import "dbg"

func main() {
	dbg.spin()
}
`}, dbgtest.WithNative("spin", spin))
	t.Cleanup(releaseSpin)
	c := eh.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken})
	c.ConfigurationDone()
	<-started

	main := codeFunction(t, c, "main.main")
	c.Send(&dap.DisassembleRequest{
		Request:   codeHeader("disassemble"),
		Arguments: dap.DisassembleArguments{MemoryReference: main.BaseAddress, InstructionCount: 1},
	})
	deadline := time.Now().Add(30 * time.Second)
	for eh.s.Engine().State() != debugger.StateStopping { // The request has asked for a stop.
		require.True(t, time.Now().Before(deadline), "the disassembly did not ask for a stop")
		runtime.Gosched()
	}
	require.IsType(t, &dap.DisconnectResponse{}, c.Disconnect(false), "and no response to the disassembly comes before it")

	releaseSpin()
	require.NoError(t, eh.s.WaitExit())
}

// bag3l/coroutines lists what a stopped program has, and is refused while it runs.
func TestCodeCoroutines(t *testing.T) {
	eh, c := attachCode(t, dapwire.AttachArguments{})
	c.ConfigurationDone()
	eh.s.WaitBlocked(1)

	// The program runs: it is blocked in dbg.block, which is not a stop.
	resp := c.Call(&dapwire.CoroutinesRequest{Request: codeHeader(dapwire.CmdCoroutines)})
	errResp, ok := resp.(*dap.ErrorResponse)
	require.True(t, ok, "%T", resp)
	require.Equal(t, dapwire.MessageNotStopped, errResp.Message)

	// A disassembly of a program that runs stops it for an instant, and says nothing
	// of it: the first event the client is sent is the stop that it causes itself.
	main := codeFunction(t, c, "main.main")
	disassembly := daptest.CallAs[*dap.DisassembleResponse](c, &dap.DisassembleRequest{
		Request:   codeHeader("disassemble"),
		Arguments: dap.DisassembleArguments{MemoryReference: main.BaseAddress, InstructionCount: main.InstructionCount},
	})
	require.Len(t, disassembly.Body.Instructions, main.InstructionCount)
	require.Equal(t, dapwire.StateRunning, c.Status().State)

	require.NoError(t, eh.s.Engine().Pause())
	require.Equal(t, "pause", daptest.ExpectEvent[*dap.StoppedEvent](c).Body.Reason)
	list := daptest.CallAs[*dapwire.CoroutinesResponse](c, &dapwire.CoroutinesRequest{Request: codeHeader(dapwire.CmdCoroutines)})
	require.Len(t, list.Body.Coroutines, 1)
	co := list.Body.Coroutines[0]
	require.Equal(t, 1, co.ID)
	require.Equal(t, "main", co.Name)
	require.Equal(t, dapwire.CoroutineStateBlocked, co.State)
	require.Equal(t, "dbg.block", co.BlockedIn)
	require.NotEmpty(t, co.Entry)
	require.NotNil(t, co.Top)
	require.Positive(t, co.Top.Id)
	require.Equal(t, "main", co.Top.Name)
	require.Equal(t, 12, co.Top.Line, "the call of the native function")
	require.Equal(t, dbgtest.MainFile, co.Top.Source.Path)
	require.NotEmpty(t, co.Top.InstructionPointerReference)
}
