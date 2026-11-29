package dapwire

import (
	"github.com/google/go-dap"
)

// Messages that DAP or this protocol give a fixed meaning: the short form
// (Response.message) of an error response.
const (
	// MessageNotStopped is the predefined message of a request that needs the
	// program to be stopped and found it running (spec 13.3).
	MessageNotStopped = "notStopped"

	// MessageCancelled is the predefined message of a request that was cancelled
	// before it finished.
	MessageCancelled = "cancelled"

	// MessageUnsupported answers a command the debuggee does not implement,
	// whether DAP knows it or not.
	MessageUnsupported = "unsupported request"

	// The short forms of the failures of an evaluation (evaluate, setExpression, an
	// expression given to setVariable, and the completions that evaluate a path),
	// besides MessageNotStopped for a program that is not stopped and MessageCancelled
	// for one that a pause or the end of the session cut short. The ids that go with
	// them are the ErrIDEval ones below.
	MessageEvalCompile    = "compile error"
	MessageEvalRuntime    = "runtime error"
	MessageEvalTimeout    = "timeout"
	MessageEvalInProgress = "evaluation in progress"
)

// The keys of body.error.variables of a compile error (ErrIDEvalCompile): where the
// first problem of the expression is, in the text that was compiled, in the unit and
// from the base that the client's initialize request chose (lines and columns, UTF-16
// code units). The text of the error, body.error.format, has every problem, one to
// a line, as line:column: message, with lines and columns from 1.
const (
	ErrVarLine   = "line"
	ErrVarColumn = "column"
)

// Identifiers of the structured error (body.error.id) of the error responses
// the debuggee sends. They are positive, as every id of the protocol is, and a
// client can match on them instead of on the text.
const (
	ErrIDGeneric        = 1 + iota // An error with no class of its own.
	ErrIDUnsupported               // MessageUnsupported.
	ErrIDInvalidRequest            // The request could not be decoded.
	ErrIDNotStopped                // MessageNotStopped.
	ErrIDAuthFailed                // attach or launch was refused.
	ErrIDBusy                      // Another client is connected.
	ErrIDExited                    // The program has exited.
	ErrIDInternal                  // A bug of the debuggee.
	ErrIDNotStarted                // The program has not started.
	ErrIDCancelled                 // MessageCancelled.
	ErrIDEvalCompile               // MessageEvalCompile: the expression does not compile.
	ErrIDEvalRuntime               // MessageEvalRuntime: the expression raised an error.
	ErrIDEvalTimeout               // MessageEvalTimeout: the evaluation took too long.
	ErrIDEvalInProgress            // MessageEvalInProgress: another evaluation is running.
)

// ErrorDetail describes an error response: what ErrorTo puts in it.
type ErrorDetail struct {
	// Message is Response.message: a short form that clients may interpret and do
	// not show.
	Message string

	// ID is body.error.id. Zero means ErrIDGeneric.
	ID int

	// Format is body.error.format, the text for the user. Empty means Message.
	Format string

	// ShowUser is body.error.showUser: whether the client should show the error to
	// the user.
	ShowUser bool

	// Variables is body.error.variables, which says more of the error than the text
	// does, in a form that a client can read: see ErrVarLine. Nil for most errors.
	Variables map[string]string
}

// ErrorTo returns the error response to the request identified by seq and
// command: Response.message is the short form, and body.error carries id,
// format and showUser (spec 13.3). Send fills in seq and type. It is also how a
// request that could not be decoded is answered: seq and command come from
// RequestOf.
func ErrorTo(seq int, command string, detail ErrorDetail) *dap.ErrorResponse {
	id := detail.ID
	if id <= 0 {
		id = ErrIDGeneric
	}
	format := detail.Format
	if format == "" {
		format = detail.Message
	}
	return &dap.ErrorResponse{
		Response: dap.Response{
			RequestSeq: seq,
			Command:    command,
			Success:    false,
			Message:    detail.Message,
		},
		Body: dap.ErrorResponseBody{
			Error: &dap.ErrorMessage{Id: id, Format: format, ShowUser: detail.ShowUser, Variables: detail.Variables},
		},
	}
}

// NotStopped returns the error response of a request that needs the program to
// be stopped when it is not: message "notStopped" (spec 13.3).
func NotStopped(seq int, command string) *dap.ErrorResponse {
	return ErrorTo(seq, command, ErrorDetail{
		Message: MessageNotStopped,
		ID:      ErrIDNotStopped,
		Format:  "the program is not stopped",
	})
}
