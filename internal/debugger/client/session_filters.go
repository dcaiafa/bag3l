package client

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/go-dap"
)

// This file is the error filters of the session (specs/debugger.md, section 9.4), and
// what the session knows of the error that a stop is at.
//
// The filters are three, independent of one another: runtime, uncaught and throw. Which of
// them are on is the session's, as the breakpoint list is: it is what the user asked for,
// it is kept while there is no connection, and it is sent to the debuggee when it is
// changed, when the program is started (Start) and to a new debuggee (Reattach), so that a
// restart keeps it. A session starts with the defaults of the built-in client (spec 9.4):
// runtime and uncaught on, and throw off. The debuggee has them off until a client sets
// them, which is why Start sends them, and takes them as a set: what is sent replaces what
// it had.

// ErrNoSuchErrorFilter is wrapped by the error of SetErrorFilters for a value that is not
// one of the three filters.
var ErrNoSuchErrorFilter = errors.New("no such error filter")

// ErrorFilter is the id of an error filter, which is what the protocol calls it (spec
// 13.2): "runtime", "uncaught" or "throw".
type ErrorFilter string

// The error filters (spec 9.4).
const (
	// FilterRuntime stops at the errors that no try/catch can catch: a nil dereference,
	// a division by zero, a stack overflow, a type error.
	FilterRuntime ErrorFilter = "runtime"

	// FilterUncaught stops at the errors that a try/catch could catch, and that no try
	// block of the program will.
	FilterUncaught ErrorFilter = "uncaught"

	// FilterThrow stops at every error that a try/catch could catch, caught or not.
	FilterThrow ErrorFilter = "throw"
)

// AllErrorFilters returns the three filters, in the order that the session lists them:
// runtime, uncaught, throw.
func AllErrorFilters() []ErrorFilter {
	return []ErrorFilter{FilterRuntime, FilterUncaught, FilterThrow}
}

// DefaultErrorFilters returns the filters that a session starts with, which are the ones
// that the debuggee advertises as on by default (spec 13.2): runtime and uncaught.
func DefaultErrorFilters() []ErrorFilter {
	return []ErrorFilter{FilterRuntime, FilterUncaught}
}

// Valid reports whether f is one of the three filters.
func (f ErrorFilter) Valid() bool {
	return slices.Contains(AllErrorFilters(), f)
}

// ErrorFilters returns the error filters that are on, in the order runtime, uncaught,
// throw. A new session has the defaults (DefaultErrorFilters).
func (s *Session) ErrorFilters() []ErrorFilter {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.filters)
}

// SetErrorFilters makes filters the error filters that are on, and every other one off,
// as the debuggee takes them: it replaces the set, a filter that is listed twice is on
// once, and none turns them all off. A value that is not a filter fails with an error that
// wraps ErrNoSuchErrorFilter, and nothing changes.
//
// It works in every state of the program, and the debuggee is told at once: the next
// error that the program raises is judged by the new set. If the connection has ended
// there is nobody to tell, and the set is kept (a restart or a reconnection sends it,
// Reattach). If the debuggee cannot be told, the error is returned, the set is changed
// all the same, and the next change, Start or Reattach sends it again.
func (s *Session) SetErrorFilters(ctx context.Context, filters ...ErrorFilter) error {
	set, err := normalizeFilters(filters)
	if err != nil {
		return err
	}

	s.bpMu.Lock()
	defer s.bpMu.Unlock()
	s.mu.Lock()
	if !slices.Equal(s.filters, set) {
		s.filters, s.filtersSent = set, false
		s.notify(ErrorFiltersChanged{})
	}
	conn := s.conn
	s.mu.Unlock()
	if conn.Err() != nil {
		return nil // Reattach sends it.
	}
	return s.sendFiltersLocked(ctx, conn)
}

// normalizeFilters returns the set that filters are, in the order of AllErrorFilters, or
// an error that wraps ErrNoSuchErrorFilter for a value that is not a filter.
func normalizeFilters(filters []ErrorFilter) ([]ErrorFilter, error) {
	for _, f := range filters {
		if !f.Valid() {
			return nil, fmt.Errorf("%w: %q (the filters are runtime, uncaught and throw)", ErrNoSuchErrorFilter, string(f))
		}
	}
	var set []ErrorFilter
	for _, f := range AllErrorFilters() {
		if slices.Contains(filters, f) {
			set = append(set, f)
		}
	}
	return set, nil
}

// sendFilters sends the filters to conn, which is the session's connection, if the
// debuggee does not have them: Start does it before it ends the configuration.
func (s *Session) sendFilters(ctx context.Context, conn *Conn) error {
	s.bpMu.Lock()
	defer s.bpMu.Unlock()
	return s.sendFiltersLocked(ctx, conn)
}

// sendFiltersLocked is sendFilters for the code that holds s.bpMu: it is what keeps the
// debuggee from being told of two changes in the wrong order. It does nothing if conn is
// not the session's connection (a Reattach has changed it), or if the debuggee has the set
// already. It does not say that the debuggee has the set if the request failed.
func (s *Session) sendFiltersLocked(ctx context.Context, conn *Conn) error {
	s.mu.Lock()
	if s.conn != conn || s.filtersSent {
		s.mu.Unlock()
		return nil
	}
	ids := make([]string, len(s.filters))
	for i, f := range s.filters {
		ids[i] = string(f)
	}
	s.mu.Unlock()

	_, err := conn.SetExceptionBreakpoints(ctx, ids)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	// The set is changed only with s.bpMu held, and so is s.conn: both are what they were.
	s.filtersSent = s.conn == conn
	return nil
}

// ExceptionInfo is what the debuggee says of the error that the program has stopped at
// (the exceptionInfo request, spec 13.3): StopInfo.Exception, for a stop with the reason
// "exception".
type ExceptionInfo struct {
	// Filter is the filter that stopped the program. When several would have, it is the
	// most specific of them: uncaught, and not throw, for an error that no try block will
	// catch.
	Filter ErrorFilter

	// Message is the message of the error: the text of an error of the runtime, the
	// string that a throw threw, or the description of the type of an error that a type
	// created, joined to its detail. It is text of the debuggee, to be sanitized before
	// it is shown, and the debuggee cuts it at a few thousand characters.
	Message string

	// Catchable says that a try/catch of the program can catch an error of this kind: it
	// is false for a runtime error (the runtime filter), which nothing can.
	Catchable bool

	// WillBeCaught says that a try block of the program will catch this error as it
	// unwinds, which is the debuggee's prediction at the raise site (spec 9.4). It tells
	// a throw that is caught from one that is not when the throw filter stopped the program.
	WillBeCaught bool
}

// exceptionInfoOf converts the response to exceptionInfo, in the form that the debuggee
// gives it (exec_exception.go of dapserver): the filter is the exception id, whether the
// error will be caught is the break mode, and the message is the description.
func exceptionInfoOf(body dap.ExceptionInfoResponseBody) *ExceptionInfo {
	filter := ErrorFilter(body.ExceptionId)
	message := body.Description
	if body.Details != nil && body.Details.Message != "" {
		message = body.Details.Message
	}
	return &ExceptionInfo{
		Filter:       filter,
		Message:      message,
		Catchable:    filter != FilterRuntime,
		WillBeCaught: body.BreakMode == "always",
	}
}
