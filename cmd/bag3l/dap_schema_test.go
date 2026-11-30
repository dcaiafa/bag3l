package main_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest/dapschema"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// These tests are evaluation E6 (docs/debugger_notes/E6.md): the debuggee as a client
// that is not ours sees it. A real bag3l process is driven over TCP, by the DAP test
// client, with the requests that VS Code sends (the sequence of the DAP overview, and
// what the VS Code sources do on a stop), and every frame that the debuggee writes is
// checked against the JSON schema of the protocol (dapschema). The frames are the bytes
// of the wire, not messages that were decoded and written again. The frames that the
// client writes are checked too: they show that the session is the one it claims to be.

// wireRecorder is a connection that keeps the bytes that cross it, in both directions.
type wireRecorder struct {
	net.Conn

	mu       sync.Mutex
	toServer bytes.Buffer
	toClient bytes.Buffer
}

func (w *wireRecorder) Read(p []byte) (int, error) {
	n, err := w.Conn.Read(p)
	w.mu.Lock()
	w.toClient.Write(p[:n])
	w.mu.Unlock()
	return n, err
}

func (w *wireRecorder) Write(p []byte) (int, error) {
	w.mu.Lock()
	w.toServer.Write(p)
	w.mu.Unlock()
	return w.Conn.Write(p)
}

// frames returns the bodies of the frames that were sent to the server, and of those
// that it sent.
func (w *wireRecorder) frames(t *testing.T) (toServer, toClient [][]byte) {
	t.Helper()
	w.mu.Lock()
	defer w.mu.Unlock()
	return splitFrames(t, w.toServer.Bytes()), splitFrames(t, w.toClient.Bytes())
}

// splitFrames returns the bodies of the frames in the bytes of a stream. What is left of a frame
// at the end is dropped: it is what the client had not finished reading when the test ended, in
// a session that failed.
func splitFrames(t *testing.T, raw []byte) [][]byte {
	t.Helper()
	r := dapwire.NewReader(bytes.NewReader(raw))
	var out [][]byte
	for {
		body, err := r.ReadFrame(dapwire.MaxBody)
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return out
		}
		require.NoError(t, err)
		out = append(out, body)
	}
}

// rawRequest is a request whose arguments are the JSON that a test gives, so that it
// sends the keys of a real client, including those that go-dap has no field for.
type rawRequest struct {
	dap.Request
	Arguments json.RawMessage `json:"arguments,omitempty"`
}

// vscode is a client that behaves as VS Code does, on the DAP test client. It sends
// requests without waiting (VS Code does, while it configures the debuggee) and files
// what comes back: a response under its request, an event in the order it came.
type vscode struct {
	t   *testing.T
	c   *daptest.Client
	rec *wireRecorder

	events    []dap.Message               // Events not yet taken by nextEvent.
	log       []dap.Message               // Every event, in order.
	responses map[int]dap.ResponseMessage // Responses that came before they were awaited.
}

// dialVSCode connects to a debuggee, with the bytes recorded.
func dialVSCode(t *testing.T, addr string) *vscode {
	t.Helper()
	nc, err := net.DialTimeout("tcp", addr, 5*time.Second)
	require.NoError(t, err)
	rec := &wireRecorder{Conn: nc}
	return &vscode{t: t, c: daptest.NewClient(t, rec), rec: rec, responses: make(map[int]dap.ResponseMessage)}
}

// send sends a request, and returns its sequence number. args is JSON, or empty.
func (v *vscode) send(command, args string) int {
	v.t.Helper()
	req := &rawRequest{Request: dapwire.RequestHeader(command)}
	if args != "" {
		require.True(v.t, json.Valid([]byte(args)), "the arguments of %s are not JSON: %s", command, args)
		req.Arguments = json.RawMessage(args)
	}
	return v.c.Send(req)
}

// read reads one message and files it.
func (v *vscode) read() {
	v.t.Helper()
	switch msg := v.c.Next().(type) {
	case dap.ResponseMessage:
		v.responses[msg.GetResponse().RequestSeq] = msg
	case dap.EventMessage:
		v.events = append(v.events, msg)
		v.log = append(v.log, msg)
	default:
		v.t.Fatalf("the debuggee sent %T", msg)
	}
}

// response waits for the response to the request with the sequence number.
func (v *vscode) response(seq int) dap.ResponseMessage {
	v.t.Helper()
	for {
		resp, ok := v.responses[seq]
		if ok {
			delete(v.responses, seq)
			return resp
		}
		v.read()
	}
}

// call sends a request and waits for its response, which must be a success.
func (v *vscode) call(command, args string) dap.ResponseMessage {
	v.t.Helper()
	resp := v.response(v.send(command, args))
	require.True(v.t, resp.GetResponse().Success, "%s failed: %+v", command, resp)
	return resp
}

// refused sends a request that the debuggee must answer with an error, and returns the
// error response.
func (v *vscode) refused(command, args string) *dap.ErrorResponse {
	v.t.Helper()
	resp := v.response(v.send(command, args))
	errResp, ok := resp.(*dap.ErrorResponse)
	require.True(v.t, ok, "%s succeeded, want an error: %+v", command, resp)
	require.NotNil(v.t, errResp.Body.Error, "%s: the error has no body.error", command)
	return errResp
}

// callAs is call with the type of the response.
func callAs[T dap.ResponseMessage](v *vscode, command, args string) T {
	v.t.Helper()
	resp := v.call(command, args)
	typed, ok := resp.(T)
	require.True(v.t, ok, "the response to %s is %T", command, resp)
	return typed
}

// nextEvent returns the next event of type T. The events before it are skipped (output and
// thread events come among the others); they stay in the log.
func nextEvent[T dap.EventMessage](v *vscode) T {
	v.t.Helper()
	for {
		for len(v.events) > 0 {
			ev := v.events[0]
			v.events = v.events[1:]
			typed, ok := ev.(T)
			if ok {
				return typed
			}
		}
		v.read()
	}
}

// logged returns the events of type T that have come so far.
func logged[T dap.EventMessage](v *vscode) []T {
	var out []T
	for _, ev := range v.log {
		typed, ok := ev.(T)
		if ok {
			out = append(out, typed)
		}
	}
	return out
}

// awaitLogged reads until at least n events of type T have come, and returns them.
func awaitLogged[T dap.EventMessage](v *vscode, n int) []T {
	v.t.Helper()
	for len(logged[T](v)) < n {
		v.read()
	}
	return logged[T](v)
}

// The arguments of the initialize request of VS Code, as DebugSession.initialize in
// src/vs/workbench/contrib/debug/browser/debugSession.ts of its main branch has them (read on
// 2026-11-29), with the locale of an English installation.
const vscodeInitialize = `{"clientID":"vscode","clientName":"Visual Studio Code","adapterID":"bag3l",
"pathFormat":"path","linesStartAt1":true,"columnsStartAt1":true,"supportsVariableType":true,
"supportsVariablePaging":true,"supportsRunInTerminalRequest":true,"locale":"en",
"supportsProgressReporting":true,"supportsInvalidatedEvent":true,"supportsMemoryReferences":true,
"supportsArgsCanBeInterpretedByShell":true,"supportsMemoryEvent":true,
"supportsStartDebuggingRequest":true,"supportsANSIStyling":true}`

// open starts a session as VS Code does: initialize, then the request of the launch
// configuration, which is the whole configuration of launch.json with the session id
// that VS Code adds, and then the initialized event.
func (v *vscode) open(request, token string, stopOnEntry bool) {
	v.t.Helper()
	caps := callAs[*dap.InitializeResponse](v, "initialize", vscodeInitialize)
	require.True(v.t, caps.Body.SupportsConfigurationDoneRequest)

	config := fmt.Sprintf(`{"type":"bag3l","request":%q,"name":"Bag3l","token":%q,"stopOnEntry":%t,
"forwardOutput":true,"__sessionId":"5f6a1c3e-7a7e-4b0b-9d57-0c2f7a9b1c11"}`, request, token, stopOnEntry)
	seq := v.send(request, config)
	nextEvent[*dap.InitializedEvent](v) // The response to the request comes first.
	require.True(v.t, v.response(seq).GetResponse().Success)
}

// configure sends what VS Code sends on initialized: all the kinds of breakpoints at
// once, without waiting for an answer (the adapter supports configurationDone), then
// configurationDone, then threads.
func (v *vscode) configure(sourcePath string, lines ...int) {
	v.t.Helper()
	bps := make([]string, len(lines))
	for i, line := range lines {
		bps[i] = fmt.Sprintf(`{"line":%d}`, line)
	}
	seqs := []int{
		v.send("setBreakpoints", fmt.Sprintf(`{"source":{"name":%q,"path":%q},"lines":[%s],"breakpoints":[%s],"sourceModified":false}`,
			filepath.Base(sourcePath), sourcePath, joinInts(lines), strings.Join(bps, ","))),
		v.send("setFunctionBreakpoints", `{"breakpoints":[]}`),
		v.send("setDataBreakpoints", `{"breakpoints":[]}`),
		v.send("setInstructionBreakpoints", `{"breakpoints":[]}`),
		v.send("setExceptionBreakpoints", `{"filters":["runtime","uncaught"]}`),
	}
	for _, seq := range seqs {
		require.True(v.t, v.response(seq).GetResponse().Success)
	}
	v.call("configurationDone", "")
	callAs[*dap.ThreadsResponse](v, "threads", "")
}

func joinInts(ns []int) string {
	parts := make([]string, len(ns))
	for i, n := range ns {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, ",")
}

// inspect does what VS Code does when the program stops: the threads, the stack in two
// requests (the top frame, then the rest), and for each frame its scopes, and the variables
// of each scope, and of the values in them. It returns the frames.
func (v *vscode) inspect(thread int) []dap.StackFrame {
	v.t.Helper()
	callAs[*dap.ThreadsResponse](v, "threads", "")
	top := callAs[*dap.StackTraceResponse](v, "stackTrace",
		fmt.Sprintf(`{"threadId":%d,"startFrame":0,"levels":1}`, thread))
	rest := callAs[*dap.StackTraceResponse](v, "stackTrace",
		fmt.Sprintf(`{"threadId":%d,"startFrame":1,"levels":19}`, thread))
	frames := append(top.Body.StackFrames, rest.Body.StackFrames...)
	require.Equal(v.t, top.Body.TotalFrames, len(frames))

	for _, frame := range frames {
		scopes := callAs[*dap.ScopesResponse](v, "scopes", fmt.Sprintf(`{"frameId":%d}`, frame.Id))
		for _, scope := range scopes.Body.Scopes {
			v.variables(scope.VariablesReference, 2)
		}
	}
	return frames
}

// variables fetches the children of a value as VS Code does: all of them in one request, or,
// for a value that has indexed children, the named ones and a page of the indexed ones.
func (v *vscode) variables(ref, depth int) {
	v.t.Helper()
	resp := callAs[*dap.VariablesResponse](v, "variables", fmt.Sprintf(`{"variablesReference":%d}`, ref))
	if depth == 0 {
		return
	}
	for _, child := range resp.Body.Variables {
		switch {
		case child.VariablesReference == 0: // Nothing to expand.
		case child.IndexedVariables > 0:
			if child.NamedVariables > 0 {
				callAs[*dap.VariablesResponse](v, "variables",
					fmt.Sprintf(`{"variablesReference":%d,"filter":"named"}`, child.VariablesReference))
			}
			callAs[*dap.VariablesResponse](v, "variables",
				fmt.Sprintf(`{"variablesReference":%d,"filter":"indexed","start":0,"count":%d}`,
					child.VariablesReference, child.IndexedVariables))
			callAs[*dap.VariablesResponse](v, "variables", // The next page: a client that pages.
				fmt.Sprintf(`{"variablesReference":%d,"filter":"indexed","start":1,"count":1}`, child.VariablesReference))
		default:
			v.variables(child.VariablesReference, depth-1)
		}
	}
}

// schemaRun is what the sessions of one test share: the schema, what has been checked and
// the reasons for which the program has stopped.
type schemaRun struct {
	schema  *dapschema.Schema
	tally   dapschema.Tally
	reasons map[string]bool
}

// stopped waits for a stopped event and notes its reason.
func (r *schemaRun) stopped(v *vscode) dap.StoppedEventBody {
	v.t.Helper()
	body := nextEvent[*dap.StoppedEvent](v).Body
	r.reasons[body.Reason] = true
	return body
}

// check validates the frames that crossed a client's connection against the schema, counts them,
// and fails the test for each one that has a problem. The connection is read to its end first, so
// that what the debuggee sent after the last message the test waited for is checked too: it must
// have closed it, which every session of these tests ends with.
func (r *schemaRun) check(t *testing.T, v *vscode) {
	t.Helper()
	if !t.Failed() {
		_ = v.c.DrainUntilClosed()
	}
	toServer, toClient := v.rec.frames(t)
	appendFrames(t, toServer, toClient)
	for _, frames := range [][][]byte{toServer, toClient} {
		for _, body := range frames {
			res := r.schema.Check(body)
			r.tally.Add(res)
			if !res.OK() {
				t.Errorf("%v\n  frame: %.600s", res, body)
			}
		}
	}
	t.Logf("%d frames to the debuggee, %d from it", len(toServer), len(toClient))
}

// appendFrames adds the frames of a session to the file that BAG3L_DAP_FRAMES names, if it is
// set, one to a line, for another tool: E6 checked them with ajv as well
// (docs/debugger_notes/E6/crosscheck).
func appendFrames(t *testing.T, toServer, toClient [][]byte) {
	t.Helper()
	path := os.Getenv("BAG3L_DAP_FRAMES")
	if path == "" {
		return
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	require.NoError(t, err)
	defer f.Close()
	for _, frames := range [][][]byte{toServer, toClient} {
		for _, body := range frames {
			_, err = f.Write(append(bytes.Clone(body), '\n'))
			require.NoError(t, err)
		}
	}
}

// startIn runs bag3l in a directory, as a user would run it in the workspace of the
// program. The process is killed when the test ends.
func startIn(t *testing.T, dir string, args ...string) *proc {
	t.Helper()
	p := &proc{
		cmd:    exec.Command(bag3lBin, args...),
		stdout: newOutput(),
		stderr: newOutput(),
		exited: make(chan struct{}),
	}
	p.cmd.Dir = dir
	p.cmd.Stdout = p.stdout
	p.cmd.Stderr = p.stderr
	require.NoError(t, p.cmd.Start())
	go func() {
		_ = p.cmd.Wait()
		close(p.exited)
	}()
	t.Cleanup(func() {
		_ = p.cmd.Process.Kill()
		<-p.exited
	})
	return p
}

// schemaLineOf returns the line (from 1) of the first line of src that has the text.
func schemaLineOf(t *testing.T, src, text string) int {
	t.Helper()
	for i, line := range strings.Split(src, "\n") {
		if strings.Contains(line, text) {
			return i + 1
		}
	}
	t.Fatalf("no line has %q", text)
	return 0
}

// vscodeProgram stops at entry, at a line, in a function, at an instruction, at a change of
// a variable, at an error; it starts a coroutine, which has a function to stop in; it
// writes to stdout, and ends with a runtime error.
const vscodeProgram = `import "co"

func add(a, b) {
  var sum = a + b
  return sum
}

func worker(n) {
  var doubled = n * 2
  print("worker", doubled)
}

func main() {
  var xs = [10, 20, 30]
  var m = {name: "bag3l", count: 3}
  var total = add(1, 2)
  co.start(func() { worker(total) })
  for x in xs {
    total = total + x
  }
  print("total", total)
  var zero = total - total
  print(10 / zero)
}
`

// sleeperProgram writes a line and waits for ever: a program that is running when the client
// has finished configuring it.
const sleeperProgram = `import "time"

func main() {
  print("ready")
  sleep(3600 * time.SECOND)
}
`

// The debuggee, driven as VS Code drives it, sends nothing that the schema of DAP does not
// allow. The custom messages (bag3l/*) are outside the schema: their envelope is checked, and
// the table says which they are.
func TestDebuggeeAgainstTheDAPSchema(t *testing.T) {
	schema, err := dapschema.New()
	require.NoError(t, err)
	run := &schemaRun{schema: schema, reasons: make(map[string]bool)}

	t.Run("attach and debug a program", run.attachAndDebug)
	t.Run("launch a program that runs", run.launchARunningProgram)

	if t.Failed() {
		return
	}
	t.Logf("what was checked:\n%s", run.tally.Table())
	t.Logf("values outside an open enumeration of the schema:\n%s", run.tally.Notes())
	total, bad := run.tally.Messages()
	t.Logf("%d messages, %d with a problem", total, bad)
	run.requireCoverage(t)
}

// requireCoverage fails the test if the sessions did not use a request, an event or a kind of
// stop that the debuggee has: the check is only as good as what it was shown.
func (r *schemaRun) requireCoverage(t *testing.T) {
	t.Helper()
	requests := []string{
		"initialize", "attach", "launch", "configurationDone", "disconnect", "terminate",
		"setBreakpoints", "breakpointLocations", "setFunctionBreakpoints", "setInstructionBreakpoints",
		"setExceptionBreakpoints", "dataBreakpointInfo", "setDataBreakpoints", "threads", "stackTrace",
		"scopes", "variables", "setVariable", "setExpression", "evaluate", "completions", "continue",
		"next", "stepIn", "stepOut", "pause", "disassemble", "source", "loadedSources", "exceptionInfo",
		"bag3l/status", "bag3l/coroutines", "bag3l/functions", "bag3l/functionAt", "bag3l/packages",
	}
	for _, name := range requests {
		require.Positive(t, r.tally.Count("request", name), "no %s request was sent", name)
		require.Positive(t, r.tally.Count("response", name), "no response to %s was checked", name)
	}
	for _, name := range []string{"initialized", "stopped", "continued", "thread", "breakpoint", "output", "exited", "terminated"} {
		require.Positive(t, r.tally.Count("event", name), "no %s event was checked", name)
	}
	for _, reason := range []string{
		"entry", "breakpoint", "step", "function breakpoint", "instruction breakpoint", "data breakpoint", "exception", "pause",
	} {
		require.True(t, r.reasons[reason], "the program never stopped with the reason %q", reason)
	}
}

// attachAndDebug is a session of VS Code with a program that it attaches to.
func (r *schemaRun) attachAndDebug(t *testing.T) {
	src := vscodeProgram
	path := writeFile(t, "prog.b3", src, 0o644)

	// The user runs bag3l in the workspace, and VS Code names the file by its absolute path.
	p := startIn(t, filepath.Dir(path), "--debug-listen=0", "prog.b3")
	addr, token := p.startup(t)
	v := dialVSCode(t, addr)
	defer r.check(t, v)

	v.open("attach", token, true)
	v.configure(path, schemaLineOf(t, src, "var sum = a + b"))

	// The entry stop.
	stop := r.stopped(v)
	require.Equal(t, "entry", stop.Reason)
	v.inspect(stop.ThreadId)

	// The breakpoint, in add.
	callAs[*dap.ContinueResponse](v, "continue", fmt.Sprintf(`{"threadId":%d}`, stop.ThreadId))
	stop = r.stopped(v)
	require.Equal(t, "breakpoint", stop.Reason)
	require.Equal(t, []int{1}, stop.HitBreakpointIds)
	thread := stop.ThreadId
	frames := v.inspect(thread)
	require.Equal(t, []string{"add", "main", "<program>"}, []string{frames[0].Name, frames[1].Name, frames[2].Name})
	require.Equal(t, schemaLineOf(t, src, "var sum = a + b"), frames[0].Line)
	add, main := frames[0], frames[1]
	frame := strconv.Itoa(add.Id)

	// What VS Code asks about the value under the mouse, the watch, the debug console and the
	// clipboard, and what it does when the expression is wrong.
	for _, context := range []string{"watch", "hover", "repl", "clipboard", "variables"} {
		got := callAs[*dap.EvaluateResponse](v, "evaluate",
			fmt.Sprintf(`{"expression":"a + b","frameId":%s,"context":%q}`, frame, context))
		require.Equal(t, "3", got.Body.Result, context)
	}
	compile := v.refused("evaluate", fmt.Sprintf(`{"expression":"a +","frameId":%s,"context":"repl"}`, frame))
	require.Equal(t, "compile error", compile.Message)
	runtime := v.refused("evaluate", fmt.Sprintf(`{"expression":"1 / 0","frameId":%s,"context":"repl"}`, frame))
	require.Equal(t, "runtime error", runtime.Message)
	callAs[*dap.CompletionsResponse](v, "completions", fmt.Sprintf(`{"frameId":%s,"text":"su","column":3,"line":1}`, frame))

	// The sources, the places for a breakpoint and the disassembly view.
	loaded := callAs[*dap.LoadedSourcesResponse](v, "loadedSources", `{}`)
	require.Len(t, loaded.Body.Sources, 1)
	callAs[*dap.SourceResponse](v, "source", fmt.Sprintf(`{"source":{"path":%q},"sourceReference":0}`, add.Source.Path))
	locations := callAs[*dap.BreakpointLocationsResponse](v, "breakpointLocations",
		fmt.Sprintf(`{"source":{"path":%q},"line":%d,"endLine":%d}`, path, add.Line, add.Line+1))
	require.NotEmpty(t, locations.Body.Breakpoints)
	callAs[*dap.DisassembleResponse](v, "disassemble", fmt.Sprintf(
		`{"memoryReference":%q,"offset":0,"instructionOffset":-3,"instructionCount":12,"resolveSymbols":true}`,
		add.InstructionPointerReference))

	// Changing a value: through the variable, and through an expression.
	scopes := callAs[*dap.ScopesResponse](v, "scopes", fmt.Sprintf(`{"frameId":%s}`, frame))
	locals := strconv.Itoa(scopes.Body.Scopes[0].VariablesReference)
	callAs[*dap.SetVariableResponse](v, "setVariable", fmt.Sprintf(`{"variablesReference":%s,"name":"a","value":"40"}`, locals))
	callAs[*dap.SetExpressionResponse](v, "setExpression", fmt.Sprintf(`{"expression":"b","value":"a + 2","frameId":%s}`, frame))

	// A watchpoint on a parameter, which goes away when the function returns.
	info := callAs[*dap.DataBreakpointInfoResponse](v, "dataBreakpointInfo", fmt.Sprintf(`{"variablesReference":%s,"name":"a"}`, locals))
	require.NotEmpty(t, info.Body.DataId)
	callAs[*dap.SetDataBreakpointsResponse](v, "setDataBreakpoints",
		fmt.Sprintf(`{"breakpoints":[{"dataId":%q,"accessType":"write"}]}`, info.Body.DataId))

	// The requests of the debugger's own.
	status := callAs[*dapwire.StatusResponse](v, "bag3l/status", "")
	require.Equal(t, dapwire.StateStopped, status.Body.State)
	v.call("bag3l/coroutines", "")
	v.call("bag3l/functions", `{}`)
	v.call("bag3l/packages", `{}`)
	v.call("bag3l/functionAt", fmt.Sprintf(`{"address":%q}`, add.InstructionPointerReference))

	// Stepping: in, out (the watchpoint's frame ends: the debuggee tells the client), over.
	callAs[*dap.StepInResponse](v, "stepIn", fmt.Sprintf(`{"threadId":%d,"granularity":"statement"}`, thread))
	require.Equal(t, "step", r.stopped(v).Reason)
	callAs[*dap.StepOutResponse](v, "stepOut", fmt.Sprintf(`{"threadId":%d,"granularity":"statement"}`, thread))
	require.Equal(t, "step", r.stopped(v).Reason)
	frames = v.inspect(thread)
	require.Equal(t, "main", frames[0].Name)
	callAs[*dap.NextResponse](v, "next", fmt.Sprintf(`{"threadId":%d,"granularity":"statement"}`, thread))
	require.Equal(t, "step", r.stopped(v).Reason)
	frames = v.inspect(thread)
	main = frames[0]
	require.Equal(t, "main", main.Name)
	removed := awaitLogged[*dap.BreakpointEvent](v, 1)
	require.Len(t, removed, 1, "the watchpoint on a parameter must be reported when its frame ends")
	require.Equal(t, "removed", removed[0].Body.Reason)

	// A breakpoint on a function, one on an instruction a little ahead, and a watchpoint on a
	// local of main, all set together, as a client sends them: each kind replaces its own.
	scopes = callAs[*dap.ScopesResponse](v, "scopes", fmt.Sprintf(`{"frameId":%d}`, main.Id))
	info = callAs[*dap.DataBreakpointInfoResponse](v, "dataBreakpointInfo",
		fmt.Sprintf(`{"variablesReference":%d,"name":"total"}`, scopes.Body.Scopes[0].VariablesReference))
	require.NotEmpty(t, info.Body.DataId)
	ahead := callAs[*dap.DisassembleResponse](v, "disassemble", fmt.Sprintf(
		`{"memoryReference":%q,"offset":0,"instructionOffset":3,"instructionCount":1,"resolveSymbols":true}`,
		main.InstructionPointerReference))
	require.Len(t, ahead.Body.Instructions, 1)
	callAs[*dap.SetFunctionBreakpointsResponse](v, "setFunctionBreakpoints", `{"breakpoints":[{"name":"worker"}]}`)
	callAs[*dap.SetInstructionBreakpointsResponse](v, "setInstructionBreakpoints",
		fmt.Sprintf(`{"breakpoints":[{"instructionReference":%q}]}`, ahead.Body.Instructions[0].Address))
	callAs[*dap.SetDataBreakpointsResponse](v, "setDataBreakpoints",
		fmt.Sprintf(`{"breakpoints":[{"dataId":%q,"accessType":"write"}]}`, info.Body.DataId))

	// Run on, and look at every stop, until the error that ends the program.
	for range 12 {
		callAs[*dap.ContinueResponse](v, "continue", fmt.Sprintf(`{"threadId":%d}`, thread))
		stop = r.stopped(v)
		thread = stop.ThreadId
		v.inspect(thread)
		if stop.Reason == "data breakpoint" {
			status = callAs[*dapwire.StatusResponse](v, "bag3l/status", "")
			require.NotEmpty(t, status.Body.DataChanges)
		}
		if stop.Reason == "exception" {
			break
		}
	}
	require.Equal(t, "exception", stop.Reason)
	require.True(t, r.reasons["function breakpoint"] && r.reasons["instruction breakpoint"] && r.reasons["data breakpoint"], "%v", r.reasons)
	info2 := callAs[*dap.ExceptionInfoResponse](v, "exceptionInfo", fmt.Sprintf(`{"threadId":%d}`, thread))
	require.Equal(t, "runtime", info2.Body.ExceptionId)

	// The end: the program writes its report and ends with an error, and the client says
	// goodbye.
	callAs[*dap.ContinueResponse](v, "continue", fmt.Sprintf(`{"threadId":%d}`, thread))
	nextEvent[*dap.TerminatedEvent](v)
	exited := logged[*dap.ExitedEvent](v)
	require.Len(t, exited, 1)
	require.Equal(t, 1, exited[0].Body.ExitCode)
	callAs[*dap.DisconnectResponse](v, "disconnect", `{"restart":false}`)
	require.Equal(t, 1, p.wait(t))
	require.Contains(t, p.stdout.String(), "total 142\n", "the output is forwarded in addition to being written")

	// The categories of output that the program and the debuggee produced.
	categories := map[string]bool{}
	for _, ev := range logged[*dap.OutputEvent](v) {
		categories[ev.Body.Category] = true
	}
	require.True(t, categories["stdout"] && categories["stderr"] && categories["console"], "%v", categories)
}

// launchARunningProgram is a session of VS Code that uses launch, with a program that is
// running when the client has configured it: what is refused while it runs, the pause, a
// stop in a function of Go, and the end of the session by terminate. A peer that has the
// wrong token and a second client are refused with errors that are frames too.
func (r *schemaRun) launchARunningProgram(t *testing.T) {
	path := writeFile(t, "sleeper.b3", sleeperProgram, 0o644)
	p := startIn(t, filepath.Dir(path), "--debug-listen=0", "sleeper.b3")
	addr, token := p.startup(t)

	// A peer with the wrong token is answered once and cut off.
	wrong := dialVSCode(t, addr)
	wrong.call("initialize", vscodeInitialize)
	denied := wrong.refused("attach", `{"token":"not-the-token"}`)
	require.Equal(t, "authentication failed", denied.Message)
	require.ErrorIs(t, wrong.c.ExpectClosed(), io.EOF)
	r.check(t, wrong)

	v := dialVSCode(t, addr)
	defer r.check(t, v)
	v.open("launch", token, false)
	v.configure(path)
	output := nextEvent[*dap.OutputEvent](v)
	require.Equal(t, "ready\n", output.Body.Output)

	// A second client, while this one is attached.
	other := dialVSCode(t, addr)
	busy := other.refused("initialize", vscodeInitialize)
	require.Equal(t, "busy", busy.Message)
	r.check(t, other)

	// The program runs: what needs a stop is refused, what DAP does not have is refused.
	for _, req := range []struct{ command, args string }{
		{"stackTrace", `{"threadId":1}`},
		{"scopes", `{"frameId":1}`},
		{"variables", `{"variablesReference":1}`},
		{"evaluate", `{"expression":"1","context":"repl"}`},
		{"exceptionInfo", `{"threadId":1}`},
		{"bag3l/coroutines", ""},
	} {
		require.Equal(t, "notStopped", v.refused(req.command, req.args).Message, req.command)
	}
	require.Equal(t, "unsupported request", v.refused("stepBack", `{"threadId":1}`).Message)
	require.Equal(t, "unsupported request", v.refused("restart", `{}`).Message)
	callAs[*dap.ThreadsResponse](v, "threads", "")

	// The pause: the program is in a function of Go, which has no source.
	callAs[*dap.PauseResponse](v, "pause", `{"threadId":1}`)
	stop := r.stopped(v)
	require.Equal(t, "pause", stop.Reason)
	frames := v.inspect(stop.ThreadId)
	require.Equal(t, "sleep", frames[0].Name)
	require.Equal(t, "subtle", frames[0].PresentationHint)
	require.Nil(t, frames[0].Source)

	// The end of the session by the request that VS Code sends to end a launched program.
	callAs[*dap.TerminateResponse](v, "terminate", `{"restart":false}`)
	nextEvent[*dap.TerminatedEvent](v)
	require.Equal(t, 1, p.wait(t))
}
