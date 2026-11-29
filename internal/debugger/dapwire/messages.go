package dapwire

import (
	"github.com/google/go-dap"
)

// Custom request commands (spec 13.5). The other four custom requests of the
// spec (bag3l/coroutines, bag3l/functions, bag3l/functionAt and bag3l/packages)
// are in code_messages.go, and registered in NewCodec.
const (
	CmdStatus = "bag3l/status"
)

// ProtocolVersion is reported by bag3l/status. It is the major version of the
// protocol between the debuggee and the built-in client: a change that a client
// of the previous version cannot handle (a message removed or changed in
// meaning) increments it, and the built-in client refuses a debuggee whose
// protocol version is not the one it was built for. Adding a request, or an
// optional field, is not a change of major version.
const ProtocolVersion = 1

// The attributes that the debuggee adds to the presentationHint of a variable, besides
// the readOnly of DAP (spec 13.3): DAP lets an attribute be any string, and a client
// that does not know these ignores them. They say what the engine says a variable is,
// which the client cannot tell from the name: the Locals scope lists the parameters
// with the locals.
const (
	// AttrParam marks a parameter of the function of the frame, or a capture that stands
	// for a parameter of the function a generator body or a defer thunk is part of.
	AttrParam = "bag3l.param"

	// AttrExtraArg marks an argument that the caller passed beyond the declared
	// parameters (args[N]).
	AttrExtraArg = "bag3l.extraArg"
)

// AttachArguments are the arguments of the attach and launch requests
// (spec 13.1). go-dap leaves them as json.RawMessage; the receiver decodes
// them into this type. Keys it does not know are ignored: editors add
// "name", "type", "request" and others to the arguments of every launch
// configuration.
type AttachArguments struct {
	// Token is the session token (spec 5). Required.
	Token string `json:"token"`

	// StopOnEntry stops the program at the first statement it executes, if it has
	// not started yet.
	StopOnEntry bool `json:"stopOnEntry"`

	// ForwardOutput sends what the program writes through the VM's stdout and
	// stderr writers as output events, in addition to writing it normally.
	ForwardOutput bool `json:"forwardOutput"`

	// SourceReferences gives every source a sourceReference, so that the client
	// always fetches text from the debuggee.
	SourceReferences bool `json:"sourceReferences"`
}

// The values of StatusBody.State.
const (
	// StateWaiting: the program has not started: it waits for the client to
	// finish configuring (configurationDone).
	StateWaiting = "waiting"

	// StateRunning: the program runs, or is on its way to a stop.
	StateRunning = "running"

	// StateStopped: the program is stopped.
	StateStopped = "stopped"

	// StateExited: the program has exited.
	StateExited = "exited"
)

// StatusRequest is bag3l/status. It has no arguments.
type StatusRequest struct {
	dap.Request
}

// StatusResponse is the response to bag3l/status.
type StatusResponse struct {
	dap.Response

	Body StatusBody `json:"body"`
}

// StatusBody is the body of StatusResponse.
type StatusBody struct {
	// State is one of StateWaiting, StateRunning, StateStopped and StateExited.
	State string `json:"state"`

	// StopReason is why the program stopped (the reason of the stopped event), when
	// State is StateStopped.
	StopReason string `json:"stopReason,omitempty"`

	// ThreadID is the coroutine of the stop, which is the DAP thread id, when
	// State is StateStopped. Ids are positive: zero is omitted.
	ThreadID int `json:"threadId,omitempty"`

	// DataChanges are the changes that a stop at data breakpoints is for, one for each
	// breakpoint in hitBreakpointIds of the stopped event and in its order, when State
	// is StateStopped and StopReason is "data breakpoint". At most the first 1,000 are
	// given. It is how a client learns the old and new values, which DAP has no place for.
	DataChanges []DataChange `json:"dataChanges,omitempty"`

	// Program is the path of the program, as the debuggee was given it.
	Program string `json:"program"`

	// Args are the arguments of the program. Never nil: nil would encode as null.
	Args []string `json:"args"`

	// WorkingDirectory is the working directory of the debuggee.
	WorkingDirectory string `json:"workingDirectory"`

	// VMVersion is the version of the Bag3l VM that runs the program.
	VMVersion string `json:"vmVersion"`

	// ProtocolVersion is the ProtocolVersion of the debuggee.
	ProtocolVersion int `json:"protocolVersion"`
}

// NewCodec returns go-dap's codec extended with the bag3l/* requests. The
// returned codec must not be modified after it is shared: DecodeMessage only
// reads its tables, so concurrent decoding is safe.
func NewCodec() *dap.Codec {
	c := dap.NewCodec()
	register(c, CmdStatus,
		func() dap.Message { return &StatusRequest{} },
		func() dap.Message { return &StatusResponse{} })
	registerCode(c)
	return c
}

func register(c *dap.Codec, command string, req, resp func() dap.Message) {
	err := c.RegisterRequest(command, req, resp)
	if err != nil {
		panic(err) // A duplicate command is a programming error.
	}
}
