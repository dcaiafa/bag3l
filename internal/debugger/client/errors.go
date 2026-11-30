package client

import (
	"errors"
	"fmt"

	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
)

var (
	// ErrClosed is what a connection reports, to the requests that were waiting and to
	// the ones that follow, when it ended as it was expected to: this client closed it
	// (Close, Detach), or the debuggee ended the session (the terminated event) and
	// then closed it.
	ErrClosed = errors.New("client: the connection is closed")

	// ErrConnectionLost is wrapped by what a connection reports when it ended and was
	// not expected to: the debuggee went away, the network broke, or the debuggee sent
	// something that is not the protocol. The error also wraps the cause. It is what
	// the requests that were waiting get, and the ones that follow, and what Conn.Err
	// returns.
	ErrConnectionLost = errors.New("client: the connection to the debuggee was lost")
)

// The classes of error response that a caller acts on. A *RequestError wraps the one
// that has its id, so errors.Is finds it; the other error responses have no class of
// their own, and are told apart by their message or their text.
var (
	// ErrBusy: another debugger client is connected (dapwire.ErrIDBusy). Connect retries
	// it, and returns it when the retries are used up.
	ErrBusy = errors.New("another debugger client is connected")

	// ErrAuthFailed: attach was refused, which is a wrong token (dapwire.ErrIDAuthFailed).
	ErrAuthFailed = errors.New("authentication failed")

	// ErrNotStopped: the request needs the program to be stopped, and it runs
	// (dapwire.ErrIDNotStopped, the message "notStopped" of spec 13.3).
	ErrNotStopped = errors.New("the program is not stopped")

	// ErrNotStarted: the program waits for the client to finish configuring
	// (dapwire.ErrIDNotStarted).
	ErrNotStarted = errors.New("the program has not started")

	// ErrExited: the program has exited, or is being terminated (dapwire.ErrIDExited).
	ErrExited = errors.New("the program has exited")

	// ErrCancelled: the request was cancelled before it finished (dapwire.ErrIDCancelled,
	// the message "cancelled"): an evaluation that a pause cut short.
	ErrCancelled = errors.New("the request was cancelled")

	// The failures of a request that evaluates an expression (Evaluate, SetExpression, and
	// SetVariable, whose value is one), besides ErrNotStopped and ErrCancelled. The rest of
	// what can go wrong with the expression has no class, and is told by the text.

	// ErrEvalCompile: the text does not compile (dapwire.ErrIDEvalCompile). Format has the
	// problems, one to a line as line:column: message, and Variables the position of the
	// first, by the keys dapwire.ErrVarLine and dapwire.ErrVarColumn, which count from 1,
	// as the client's initialize says, and the columns in UTF-16 code units.
	ErrEvalCompile = errors.New("the expression does not compile")

	// ErrEvalRuntime: the expression raised an error when it ran (dapwire.ErrIDEvalRuntime).
	// Format has the message and the stack, and the program is as the expression left it.
	ErrEvalRuntime = errors.New("the expression raised an error")

	// ErrEvalTimeout: the evaluation took longer than the debuggee lets one of its context
	// take (dapwire.ErrIDEvalTimeout) and was aborted.
	ErrEvalTimeout = errors.New("the evaluation timed out")

	// ErrEvalInProgress: another evaluation is running (dapwire.ErrIDEvalInProgress). The
	// debuggee runs one at a time.
	ErrEvalInProgress = errors.New("another evaluation is in progress")
)

// RequestError is the error response of the debuggee to a request: it says what the
// debuggee said, and fails the request. It wraps the class of the error that has
// one (ErrBusy, ErrAuthFailed, ErrNotStopped, ErrNotStarted, ErrExited, ErrCancelled and
// the ErrEval ones), so errors.Is(err, ErrNotStopped) works; errors.As gets the fields.
type RequestError struct {
	// Command is the request that failed.
	Command string

	// Message is the short form of the error (Response.message), which a client may
	// interpret and does not show: "notStopped", "busy", "cancelled" or the first
	// line of an error's text.
	Message string

	// ID is the id of the structured error (body.error.id), one of the dapwire.ErrID
	// constants, or 0 if the response has no structured error.
	ID int

	// Format is the text for the user (body.error.format).
	Format string

	// ShowUser is body.error.showUser: whether the debuggee asks the client to show
	// the error to the user.
	ShowUser bool

	// Variables is body.error.variables: what the debuggee says of the error in a form
	// that is read without parsing the text. It is nil for most errors; ErrEvalCompile
	// has the position of the problem in it.
	Variables map[string]string
}

// requestErrorOf returns the error that the error response resp is, for command.
func requestErrorOf(command string, resp *dap.ErrorResponse) *RequestError {
	e := &RequestError{Command: command, Message: resp.Message}
	detail := resp.Body.Error
	if detail != nil {
		e.ID = detail.Id
		e.Format = detail.Format
		e.ShowUser = detail.ShowUser
		e.Variables = detail.Variables
	}
	return e
}

func (e *RequestError) Error() string {
	text := e.Format
	if text == "" {
		text = e.Message
	}
	if text == "" {
		text = "the request failed"
	}
	return e.Command + ": " + text
}

// Unwrap returns the class of the error, if it has one.
func (e *RequestError) Unwrap() error {
	switch e.ID {
	case dapwire.ErrIDBusy:
		return ErrBusy
	case dapwire.ErrIDAuthFailed:
		return ErrAuthFailed
	case dapwire.ErrIDNotStopped:
		return ErrNotStopped
	case dapwire.ErrIDNotStarted:
		return ErrNotStarted
	case dapwire.ErrIDExited:
		return ErrExited
	case dapwire.ErrIDCancelled:
		return ErrCancelled
	case dapwire.ErrIDEvalCompile:
		return ErrEvalCompile
	case dapwire.ErrIDEvalRuntime:
		return ErrEvalRuntime
	case dapwire.ErrIDEvalTimeout:
		return ErrEvalTimeout
	case dapwire.ErrIDEvalInProgress:
		return ErrEvalInProgress
	default:
		return nil
	}
}

// VersionError is what Connect fails with when the debuggee speaks another major
// version of the debugger protocol than this client (spec 13.5): the two are not
// the same build of bag3l, and what one sends the other may not understand. The
// connection is closed without a disconnect, so the debuggee is as it was.
type VersionError struct {
	// Debuggee is the protocol version that the debuggee reports.
	Debuggee int

	// Client is the one this client speaks, dapwire.ProtocolVersion.
	Client int

	// VMVersion is the version of the VM that the debuggee reports, for the message.
	VMVersion string
}

func (e *VersionError) Error() string {
	return fmt.Sprintf("client: the debuggee (bag3l %s) speaks version %d of the debugger protocol and this debugger speaks version %d: use the same bag3l on both sides",
		e.VMVersion, e.Debuggee, e.Client)
}
