package dapserver_test

import (
	"encoding/json"
	"fmt"

	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
)

// attachRequest is an attach request with the given token.
func attachRequest(token string, stopOnEntry bool) *dap.AttachRequest {
	raw, err := json.Marshal(dapwire.AttachArguments{Token: token, StopOnEntry: stopOnEntry})
	if err != nil {
		panic(err)
	}
	return &dap.AttachRequest{Request: dapwire.RequestHeader("attach"), Arguments: raw}
}

// launchRequest is a launch request with the given token.
func launchRequest(token string) *dap.LaunchRequest {
	raw, err := json.Marshal(dapwire.AttachArguments{Token: token})
	if err != nil {
		panic(err)
	}
	return &dap.LaunchRequest{Request: dapwire.RequestHeader("launch"), Arguments: raw}
}

// frameOf returns the bytes of a frame with body.
func frameOf(body string) string {
	return string(dapwire.AppendFrame(nil, []byte(body)))
}

// requestFrame returns the frame of a request with the given seq, command and,
// if not empty, the raw JSON of its arguments.
func requestFrame(seq int, command, arguments string) string {
	if arguments == "" {
		return frameOf(fmt.Sprintf(`{"seq":%d,"type":"request","command":%q}`, seq, command))
	}
	return frameOf(fmt.Sprintf(`{"seq":%d,"type":"request","command":%q,"arguments":%s}`, seq, command, arguments))
}

const initializeArguments = `{"adapterID":"bag3l","linesStartAt1":true,"columnsStartAt1":true}`

func initializeFrame(seq int) string {
	return requestFrame(seq, "initialize", initializeArguments)
}

func attachFrame(seq int, token string) string {
	return requestFrame(seq, "attach", fmt.Sprintf(`{"token":%q}`, token))
}
