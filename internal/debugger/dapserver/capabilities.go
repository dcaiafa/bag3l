package dapserver

import (
	"github.com/google/go-dap"
)

// capabilities returns what the debuggee tells a client in the response to
// initialize (spec 13.2). Every flag that the spec lists as supported is set, and
// one more: supportsClipboardContext, which 13.2 does not list, and which the
// evaluate request honors, since 13.3 gives it the context clipboard. No other is:
// the flags that go-dap has for what the debugger does not do
// (conditional breakpoints, hit conditions, log points, step back, restart
// frame, goto targets, restart request, modules, memory reads and writes,
// single-thread execution, step-in targets) stay false, and so absent from the
// JSON. A golden test pins the whole object.
func capabilities() dap.Capabilities {
	return dap.Capabilities{
		SupportsConfigurationDoneRequest:   true,
		SupportsFunctionBreakpoints:        true,
		SupportsInstructionBreakpoints:     true,
		SupportsDataBreakpoints:            true,
		SupportsBreakpointLocationsRequest: true,
		SupportsSetVariable:                true,
		SupportsSetExpression:              true,
		SupportsEvaluateForHovers:          true,
		SupportsClipboardContext:           true,
		SupportsCompletionsRequest:         true,
		SupportsDisassembleRequest:         true,
		SupportsSteppingGranularity:        true,
		SupportsExceptionInfoRequest:       true,
		SupportsLoadedSourcesRequest:       true,
		SupportsDelayedStackTraceLoading:   true,
		SupportsTerminateRequest:           true,
		SupportTerminateDebuggee:           true,
		SupportsValueFormattingOptions:     true,
		SupportedChecksumAlgorithms:        []dap.ChecksumAlgorithm{"SHA256"},
		ExceptionBreakpointFilters: []dap.ExceptionBreakpointsFilter{
			{Filter: "runtime", Label: "Runtime errors", Default: true},
			{Filter: "uncaught", Label: "Uncaught throws", Default: true},
			{Filter: "throw", Label: "All throws", Default: false},
		},
	}
}
