package dapserver_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
)

// syncBuffer is a writer that a test can read while the server writes.
type syncBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// Lines returns the lines written so far.
func (s *syncBuffer) Lines() []string {
	text := s.String()
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// logRecorder records the internal errors the server logs, which no test should
// provoke unless it says so.
type logRecorder struct {
	mu       sync.Mutex
	messages []string
}

func (l *logRecorder) Logf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.messages = append(l.messages, fmt.Sprintf(format, args...))
}

func (l *logRecorder) Messages() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.messages...)
}

// fakeEngine is an engine that a test controls: it records what the server calls
// and answers what the test says.
type fakeEngine struct {
	mu          sync.Mutex
	state       debugger.State
	stop        *debugger.StopInfo
	calls       []string
	startOpts   []debugger.StartOptions
	startErr    error
	continueErr error
	terminateFn func()
	continueFn  func()
}

func newFakeEngine(state debugger.State) *fakeEngine {
	return &fakeEngine{state: state}
}

func (e *fakeEngine) record(call string) {
	e.calls = append(e.calls, call)
}

func (e *fakeEngine) Start(opts debugger.StartOptions) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.record("Start")
	e.startOpts = append(e.startOpts, opts)
	return e.startErr
}

func (e *fakeEngine) Continue() error {
	e.mu.Lock()
	e.record("Continue")
	err := e.continueErr
	fn := e.continueFn
	e.mu.Unlock()
	if fn != nil {
		fn()
	}
	return err
}

// setContinueFn sets a function that Continue calls, without the lock held, before
// it returns: where a test makes something happen while the server resumes.
func (e *fakeEngine) setContinueFn(fn func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.continueFn = fn
}

func (e *fakeEngine) Terminate() error {
	e.mu.Lock()
	fn := e.terminateFn
	e.record("Terminate")
	e.mu.Unlock()
	if fn != nil {
		fn()
	}
	return nil
}

func (e *fakeEngine) State() debugger.State {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.state
}

func (e *fakeEngine) CurrentStop() (debugger.StopInfo, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.stop == nil {
		return debugger.StopInfo{}, false
	}
	return *e.stop, true
}

func (e *fakeEngine) set(state debugger.State, stop *debugger.StopInfo) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.state = state
	e.stop = stop
}

// Mark adds an entry to the record of calls, for a test that wants to know what
// happened before or after a call.
func (e *fakeEngine) Mark(label string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.record(label)
}

func (e *fakeEngine) setStartErr(err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.startErr = err
}

func (e *fakeEngine) setContinueErr(err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.continueErr = err
}

func (e *fakeEngine) setTerminateFn(fn func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.terminateFn = fn
}

func (e *fakeEngine) Calls() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.calls...)
}

func (e *fakeEngine) StartOptions() []debugger.StartOptions {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]debugger.StartOptions(nil), e.startOpts...)
}

// harness is a started server over an in-memory listener, with a transcript of
// everything that goes over it, and the token that authenticates.
type harness struct {
	t      *testing.T
	srv    *dapserver.Server
	ln     *daptest.Listener
	tr     *daptest.Transcript
	stderr *syncBuffer
	logs   *logRecorder
	token  string
	sink   *dapserver.EventSink
}

type harnessConfig struct {
	engine    dapserver.Engine
	sink      *dapserver.EventSink
	sleep     func(context.Context, time.Duration)
	program   dapserver.ProgramInfo
	token     string
	tokenFile string // The content of the token file, if not token and a newline.
	expectLog bool
}

type harnessOption func(*harnessConfig)

func withEngine(e dapserver.Engine) harnessOption {
	return func(c *harnessConfig) { c.engine = e }
}

func withSink(sink *dapserver.EventSink) harnessOption {
	return func(c *harnessConfig) { c.sink = sink }
}

func withSleep(f func(context.Context, time.Duration)) harnessOption {
	return func(c *harnessConfig) { c.sleep = f }
}

func withProgram(p dapserver.ProgramInfo) harnessOption {
	return func(c *harnessConfig) { c.program = p }
}

func withToken(token string) harnessOption {
	return func(c *harnessConfig) { c.token = token }
}

// withTokenFile sets the exact content of the token file; withToken says what
// authenticates.
func withTokenFile(content string) harnessOption {
	return func(c *harnessConfig) { c.tokenFile = content }
}

// expectingLogs says that the test provokes internal errors, which are logged.
func expectingLogs() harnessOption {
	return func(c *harnessConfig) { c.expectLog = true }
}

// writeTokenFile writes a token file with the mode the server requires, and
// returns its path.
func writeTokenFile(t testing.TB, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "token")
	err := os.WriteFile(path, []byte(content), 0o600)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

const testToken = "0123456789abcdef0123456789abcdef"

// startServer creates and starts a server over an in-memory listener. It is
// closed when the test ends, and the test fails if the close leaves a goroutine
// behind, if the server sent a frame that breaks the rules of the protocol, or, unless
// expectingLogs says otherwise, if it logged an internal error.
//
// It works in a testing/synctest bubble if it is called inside it.
func startServer(t *testing.T, opts ...harnessOption) *harness {
	t.Helper()
	cfg := &harnessConfig{token: testToken}
	for _, opt := range opts {
		opt(cfg)
	}
	if cfg.engine == nil {
		cfg.engine = newFakeEngine(debugger.StateWaiting)
	}

	daptest.CheckLeaks(t) // First: its check runs last, after the server is closed.
	h := &harness{
		t:      t,
		ln:     daptest.NewListener(),
		tr:     daptest.NewTranscript(t),
		stderr: &syncBuffer{},
		logs:   &logRecorder{},
		token:  cfg.token,
		sink:   cfg.sink,
	}
	tokenFile := cfg.tokenFile
	if tokenFile == "" {
		tokenFile = cfg.token + "\n"
	}
	srv, err := dapserver.New(dapserver.Config{
		Engine:    cfg.engine,
		Listener:  h.ln,
		TokenFile: writeTokenFile(t, tokenFile),
		Events:    cfg.sink,
		Program:   cfg.program,
		Stderr:    h.stderr,
		Logf:      h.logs.Logf,
		Sleep:     cfg.sleep,
	})
	if err != nil {
		t.Fatalf("dapserver.New: %v", err)
	}
	h.srv = srv
	t.Cleanup(func() {
		err := srv.Close()
		if err != nil {
			t.Errorf("Close: %v", err)
		}
		if !cfg.expectLog {
			for _, msg := range h.logs.Messages() {
				t.Errorf("the server logged an internal error: %s", msg)
			}
		}
	})
	err = srv.Start()
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	return h
}

// dial connects a new client, with its writes and the server's recorded.
func (h *harness) dial() *daptest.Client {
	h.t.Helper()
	return daptest.NewClient(h.t, h.ln.DialTapped(h.tr))
}

// deliver passes events to the sink from a goroutine of its own, the way the
// engine's event goroutine does. An event that is not held is written to the
// client, and a write over a pipe completes when the client reads it, so a test
// cannot deliver from its own goroutine and read afterwards. wait returns when
// the events have been delivered.
func deliver(sink *dapserver.EventSink, events ...debugger.Event) (wait func()) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		for _, ev := range events {
			sink.Handle(ev)
		}
	}()
	return func() { <-done }
}
