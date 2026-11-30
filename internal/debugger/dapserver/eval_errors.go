package dapserver

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/dcaiafa/bag3l/internal/compiler"
	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/google/go-dap"
)

// This file is where the failures of an evaluation become error responses. It is the
// one place for the requests that evaluate (evaluate, setExpression, the expression of
// setVariable, and the paths that completions evaluate), so that the same failure has
// the same message and id for all of them. The shapes (spec 13.3 fixes the first, the
// rest are what the implementation chose; dapwire has the messages and ids):
//
//	why                                message               id
//	the program is not stopped         notStopped            ErrIDNotStopped
//	the text does not compile          compile error         ErrIDEvalCompile
//	the expression raised an error     runtime error         ErrIDEvalRuntime
//	it took longer than its limit      timeout               ErrIDEvalTimeout
//	a pause (or a resume) cut it short cancelled             ErrIDCancelled
//	another evaluation is running      evaluation in progress ErrIDEvalInProgress
//	the program is being terminated    terminating           ErrIDExited
//	an assignment given to evaluate    not an expression     ErrIDInvalidRequest
//
// Their text for the user (body.error.format) is the compiler's, with the position of
// each problem, for a compile error (a client that wants the position of the first has it
// in body.error.variables: dapwire.ErrVarLine), and the language's message with the
// stack of the expression, for a runtime error. The user is asked to be shown the
// failures of a request that assigns, which has no other place to say what went wrong,
// and not of the others, which a client shows where it asked.

// maxDiagnostics is how many problems of a compile error the text for the user has. An
// expression is at most maxExpressionBytes long, and a text of nothing but unknown names
// has one problem for each.
const maxDiagnostics = 20

// textFile is the name that the text of an expression has in the lines that convert its
// positions: sourceLines knows texts by the file they are in.
const textFile = "<text>"

// evalFailure returns the error response for the failure err of an evaluation of text,
// the text that was compiled, which the positions of a compile error are in. showUser is
// for the requests that assign. A failure that is not one of the evaluation's (the
// program is not stopped, a reference is stale, the session ended) is returned as the
// dispatcher says it: see errorDetail and engineFailure.
func evalFailure(rc *RequestContext, err error, text string, showUser bool) error {
	var compileErr *compiler.EvalError
	var runtimeErr *vm.RuntimeError

	switch {
	case errors.Is(err, debugger.ErrNotStopped):
		return err

	case errors.Is(err, debugger.ErrEvalInProgress):
		return &RequestError{
			Message:  dapwire.MessageEvalInProgress,
			ID:       dapwire.ErrIDEvalInProgress,
			Format:   "another evaluation is in progress: wait for it, or cancel it with pause",
			ShowUser: showUser,
		}

	case errors.As(err, &compileErr):
		return compileFailure(rc.Session().Client(), compileErr, text, showUser)

	case errors.Is(err, debugger.ErrEvalTimeout):
		return &RequestError{
			Message:  dapwire.MessageEvalTimeout,
			ID:       dapwire.ErrIDEvalTimeout,
			Format:   fmt.Sprintf("the evaluation took longer than %v and was aborted", debugger.EvalTimeout),
			ShowUser: showUser,
		}

	case errors.Is(err, debugger.ErrEvalCancelled):
		return &RequestError{
			Message:  dapwire.MessageCancelled,
			ID:       dapwire.ErrIDCancelled,
			Format:   "the evaluation was cancelled",
			ShowUser: showUser,
		}

	case errors.Is(err, debugger.ErrTerminated), errors.Is(err, vm.ErrEvalAborted):
		// The program is being ended, or the session is: not the expression's doing, and
		// it is a *vm.RuntimeError as well, which it must not be taken for.
		return err

	case errors.As(err, &runtimeErr):
		return runtimeFailure(runtimeErr, showUser)

	case errors.Is(err, debugger.ErrNotAnExpression):
		return &RequestError{
			Message:  "not an expression",
			ID:       dapwire.ErrIDInvalidRequest,
			Format:   "the text is an assignment, not an expression: assign with setExpression or setVariable",
			ShowUser: showUser,
		}
	}
	return engineFailure(err)
}

// compileFailure is the error response for text that does not compile. Its text for the
// user has the problems that the compiler found, one to a line as line:column: message,
// with lines and columns from 1, and the column is in UTF-16 code units, which is what
// the user counts in. The position of the first problem is also in variables, in the
// client's own base and unit, to be read without parsing the text.
func compileFailure(client dap.InitializeRequestArguments, ee *compiler.EvalError, text string, showUser bool) *RequestError {
	lines := newSourceLines(func(path string) (string, bool) { return text, path == textFile })
	human := lines.For(dap.InitializeRequestArguments{LinesStartAt1: true, ColumnsStartAt1: true})
	mine := lines.For(client)

	var b strings.Builder
	for i, d := range ee.Diags {
		if i == maxDiagnostics {
			fmt.Fprintf(&b, "\n... and %d more", len(ee.Diags)-i)
			break
		}
		if i > 0 {
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, "%d:%d: %s", d.Line, human.ToClientColumn(textFile, d.Line, d.Col), d.Msg)
	}

	failure := &RequestError{
		Message:  dapwire.MessageEvalCompile,
		ID:       dapwire.ErrIDEvalCompile,
		Format:   b.String(),
		ShowUser: showUser,
	}
	if len(ee.Diags) > 0 {
		first := ee.Diags[0]
		failure.Variables = map[string]string{
			dapwire.ErrVarLine:   strconv.Itoa(mine.ToClientLine(first.Line)),
			dapwire.ErrVarColumn: strconv.Itoa(mine.ToClientColumn(textFile, first.Line, first.Col)),
		}
	}
	return failure
}

// runtimeFailure is the error response for an error that the expression raised: its
// message, and the stack it was raised in, which has the frames of the expression
// (<eval>) and of what it called. The message is not asked of the error (RuntimeError's
// own Error asks the value that was thrown for its String, which does not return for a
// list that contains itself): the debugger's rendering of the error, which is cut at 200
// characters, is the message, and the language's own text of the stack goes after it.
func runtimeFailure(re *vm.RuntimeError, showUser bool) *RequestError {
	message := debugger.Summary(re, debugger.ValueFormat{})
	text := (&vm.RuntimeError{Err: errors.New(message), Stack: re.Stack}).Error()
	return &RequestError{
		Message:  dapwire.MessageEvalRuntime,
		ID:       dapwire.ErrIDEvalRuntime,
		Format:   text,
		ShowUser: showUser,
	}
}
