package dapserver

import (
	"os"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
)

// statusHandler is the handler group of bag3l/status (spec 13.5). It is the one
// handler group that the server registers itself, and it proves the path of a
// custom request from the codec to the wire.
type statusHandler struct {
	engine Engine
	prog   ProgramInfo
}

func registerStatus(s *Server, engine Engine, prog ProgramInfo) error {
	g := &statusHandler{engine: engine, prog: prog}
	return Register(s, dapwire.CmdStatus, g.status)
}

// status answers bag3l/status: what state the program is in, why it stopped and
// in which coroutine, when it is stopped, which program it is, where, with
// which VM, and the version of the protocol, which the client checks. A program that
// is stopped at data breakpoints also has what changed (exec_data.go).
//
// The state comes from the engine at the moment of the call: "waiting" is a
// program that has not started (it is at the gate, or the VM has not run yet),
// "running" one that runs or is on its way to a stop that has not happened yet,
// "stopped" one that is stopped and not being resumed, and "exited" one that
// has. It can say something that is no longer true by the time the client reads
// it, like any snapshot, and an event that the client has not read yet may
// say it first.
func (g *statusHandler) status(rc *RequestContext, req *dapwire.StatusRequest) (*dapwire.StatusResponse, error) {
	body := dapwire.StatusBody{
		Program:          g.prog.Path,
		Args:             append([]string{}, g.prog.Args...), // Never nil.
		WorkingDirectory: g.prog.WorkDir,
		VMVersion:        g.prog.VMVersion,
		ProtocolVersion:  dapwire.ProtocolVersion,
	}
	if body.VMVersion == "" {
		body.VMVersion = defaultVMVersion()
	}
	if body.WorkingDirectory == "" {
		wd, err := os.Getwd()
		if err == nil {
			body.WorkingDirectory = wd
		}
	}

	stop, stopped := g.engine.CurrentStop()
	if stopped {
		body.State = dapwire.StateStopped
		body.StopReason = stop.Reason.String()
		body.ThreadID = int(stop.CoroutineID)
		if len(stop.Data) > 0 {
			body.DataChanges = dataChangesOf(stop.Data)
		}
		return &dapwire.StatusResponse{Body: body}, nil
	}
	switch g.engine.State() {
	case debugger.StateCreated, debugger.StateWaiting:
		body.State = dapwire.StateWaiting
	case debugger.StateExited:
		body.State = dapwire.StateExited
	default:
		// Running, Stopping, and Stopped that is being resumed.
		body.State = dapwire.StateRunning
	}
	return &dapwire.StatusResponse{Body: body}, nil
}
