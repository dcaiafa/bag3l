package dapserver

import (
	"context"
	"errors"
	"strings"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
)

// RequestError is the error a handler returns to choose what the client's error
// response says: the short message (Response.message, which clients may
// interpret and do not show), the text for the user, the id of the structured
// error and whether the client should show it. Any other error a handler
// returns is mapped by errorDetail.
type RequestError struct {
	// Message is the short form. Required.
	Message string

	// Format is the text for the user. Message if empty.
	Format string

	// ID is the id of the structured error, one of dapwire's ErrID constants.
	// dapwire.ErrIDGeneric if zero.
	ID int

	// ShowUser asks the client to show the error to the user.
	ShowUser bool

	// Variables are the body.error.variables of the response (dapwire.ErrVarLine).
	Variables map[string]string
}

func (e *RequestError) Error() string {
	if e.Format != "" {
		return e.Format
	}
	return e.Message
}

// errorDetail is the one place where the error of a handler becomes the error
// response of the client. In order:
//
//   - a *RequestError says it itself;
//   - the engine's typed errors have classes of their own: debugger.ErrNotStopped
//     is the predefined message "notStopped" (spec 13.3), ErrNotStarted is
//     "notStarted", ErrExited is "exited" and ErrTerminating, and ErrTerminated,
//     which is what an evaluation that Terminate cut short ends with, are
//     "terminating";
//   - context.Canceled, which is what a handler returns when the session ended
//     under it, is the predefined message "cancelled";
//   - anything else is a generic error whose short message is the first line
//     of the error, cut to 100 bytes, and whose text for the user is all of it.
func errorDetail(err error) dapwire.ErrorDetail {
	var reqErr *RequestError
	switch {
	case errors.As(err, &reqErr):
		return dapwire.ErrorDetail{
			Message:   reqErr.Message,
			ID:        reqErr.ID,
			Format:    reqErr.Format,
			ShowUser:  reqErr.ShowUser,
			Variables: reqErr.Variables,
		}
	case errors.Is(err, debugger.ErrNotStopped):
		return dapwire.ErrorDetail{
			Message: dapwire.MessageNotStopped,
			ID:      dapwire.ErrIDNotStopped,
			Format:  "the program is not stopped",
		}
	case errors.Is(err, debugger.ErrNotStarted):
		return dapwire.ErrorDetail{
			Message: "notStarted",
			ID:      dapwire.ErrIDNotStarted,
			Format:  "the program has not started: it waits for the client to finish configuring",
		}
	case errors.Is(err, debugger.ErrExited):
		return dapwire.ErrorDetail{
			Message:  "exited",
			ID:       dapwire.ErrIDExited,
			Format:   "the program has exited",
			ShowUser: true,
		}
	case errors.Is(err, debugger.ErrTerminating), errors.Is(err, debugger.ErrTerminated):
		return dapwire.ErrorDetail{
			Message: "terminating",
			ID:      dapwire.ErrIDExited,
			Format:  "the program is being terminated",
		}
	case errors.Is(err, context.Canceled):
		return dapwire.ErrorDetail{
			Message: dapwire.MessageCancelled,
			ID:      dapwire.ErrIDCancelled,
			Format:  "the request was cancelled",
		}
	default:
		return dapwire.ErrorDetail{
			Message:  shortMessage(err.Error()),
			ID:       dapwire.ErrIDGeneric,
			Format:   err.Error(),
			ShowUser: true,
		}
	}
}

// shortMessage returns the first line of text, cut to 100 bytes at a character
// boundary.
func shortMessage(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	const max = 100
	if len(line) <= max {
		return line
	}
	cut := max
	for cut > 0 && !isRuneStart(line[cut]) {
		cut--
	}
	return line[:cut]
}

func isRuneStart(b byte) bool { return b&0xC0 != 0x80 }
