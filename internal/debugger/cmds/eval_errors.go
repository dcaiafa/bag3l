package cmds

import (
	"errors"
	"fmt"
	"strings"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
)

// This file is how the failures of a request that evaluates an expression are told to
// the user. The debuggee answers with the text for the user in the error (spec 13.5, the
// failures of evaluate and setExpression); what a command makes of it is an error whose
// text is that, in the words of the command and not of the request, and that still wraps the
// *client.RequestError, so that errors.Is finds its class (client.ErrEvalCompile,
// client.ErrEvalRuntime and the others) and errors.As its fields.

// staleReference is the message of the answer to a request about a reference that the debuggee
// gave out before the program last ran (dapserver, engineFailure), which has no class of its
// own.
const staleReference = "stale reference"

// noValueText is what the language says when a call returns fewer values than it is
// expected to: for a call that returns nothing, where an expression is to have one value
// (spec 11.1). The debuggee has no marker for it: the text of a runtime error is all there
// is.
const noValueText = "expected to return at least 1 values"

// returnedNothing says whether the text of a runtime error (the message, and the frames of
// the stack that it was raised in, one to a line, the innermost first) is that a call that the
// expression itself makes returned nothing: the function that it called raised the error, so
// that the stack is that function and the expression. One that is raised deeper is an error
// of the program, which has the same text, and is not told as the expression's.
func returnedNothing(text string) bool {
	message, stack, _ := strings.Cut(text, "\n")
	return strings.Contains(message, noValueText) && strings.Count(stack, "\n") == 1
}

// noValueMessage is what a runtime error with noValueText is presented as.
const noValueMessage = "the expression has no value: it calls a function that returned nothing (the call was made)"

// inStop turns what a request about a stop is answered when the program ran after the stop
// was fetched into client.ErrStale, which is the class that Session.Query gives to a query
// whose answers are out of date. Query returns an error of its function as it is, and so
// it is for the function to say it: the debuggee says that it is not stopped, or that the
// reference that was given out is not valid any more.
func inStop(err error) error {
	var req *client.RequestError
	if errors.As(err, &req) && (errors.Is(err, client.ErrNotStopped) || req.Message == staleReference) {
		return fmt.Errorf("%w: %w", client.ErrStale, err)
	}
	return err
}

// expressionFailure returns the answer of the debuggee to a request that evaluates, if
// the error is that the expression could not be evaluated, and nil for any other error:
// that the program is not stopped, that it ran, that the connection ended, that the
// context of the request did.
func expressionFailure(err error) *client.RequestError {
	var req *client.RequestError
	if !errors.As(err, &req) {
		return nil
	}
	switch {
	case errors.Is(err, client.ErrEvalCompile),
		errors.Is(err, client.ErrEvalRuntime),
		errors.Is(err, client.ErrEvalTimeout),
		errors.Is(err, client.ErrEvalInProgress),
		errors.Is(err, client.ErrCancelled),
		req.ID == dapwire.ErrIDInvalidRequest: // An assignment, which is not an expression, or a text that is too long.
		return req
	}
	return nil
}

// failureText is the text of the failure of an evaluation, for the user. A text that does
// not compile is said to be that, since the position in it (line:column) is of the text of
// the expression. A call that returned nothing is said to have, since the language's own
// error does not say that an expression is to have a value.
func failureText(req *client.RequestError) string {
	text := req.Format
	if text == "" {
		text = req.Message
	}
	switch {
	case errors.Is(req, client.ErrEvalCompile):
		return "compile error: " + text
	case errors.Is(req, client.ErrEvalRuntime) && returnedNothing(text):
		return noValueMessage
	}
	return text
}

// evalError is the error of a command whose expression could not be evaluated: the
// text of the failure, and the error of the client that it is.
type evalError struct {
	text string
	err  error
}

func (e *evalError) Error() string { return e.text }
func (e *evalError) Unwrap() error { return e.err }

// evalFailure is the error of a command for the failure of a request that evaluates: nil
// for none.
func evalFailure(err error) error {
	if err == nil {
		return nil
	}
	err = inStop(err)
	failed := expressionFailure(err)
	if failed == nil {
		return err
	}
	return &evalError{text: failureText(failed), err: err}
}
