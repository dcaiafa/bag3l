package dapserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
)

// attachRequest is what authenticate learned from a peer that passed: the request
// that authenticated it, what it asked for, and what it said about itself at
// initialize.
type attachRequest struct {
	req    dap.LaunchAttachRequest
	args   dapwire.AttachArguments
	client dap.InitializeRequestArguments
}

// authenticate runs the phase before a successful attach (spec 5 and 13.1). The
// only request it answers is initialize, once. attach or launch, after it, with
// the right token, ends the phase. Everything else ends the connection: a request
// of any other kind (the peer gets no answer, which is all an unauthenticated peer
// is told), a message that is not a request, a message that cannot be decoded, a
// frame over 64 KiB or one with a malformed header, and the deadline. A wrong,
// missing or malformed token is the one failure that is answered, with the same
// generic error whatever is wrong (nothing tells a wrong token from a missing
// one), and then errAuthFailed is returned.
//
// The whole phase has one absolute deadline for reads and writes.
func (c *clientConn) authenticate() (*attachRequest, error) {
	deadline := time.Now().Add(preAuthTimeout)
	err := c.wire.SetReadDeadline(deadline)
	if err != nil {
		return nil, err
	}
	err = c.wire.SetWriteDeadline(deadline)
	if err != nil {
		return nil, err
	}

	initialized := false
	var client dap.InitializeRequestArguments
	for {
		msg, err := c.wire.Read(dapwire.MaxPreAuthBody)
		if err != nil {
			return nil, fmt.Errorf("before attach: %w", err)
		}
		switch req := msg.(type) {
		case *dap.InitializeRequest:
			if initialized {
				return nil, errors.New("before attach: duplicate initialize")
			}
			initialized = true
			client = req.Arguments
			_, err = c.wire.Send(&dap.InitializeResponse{
				Response: dapwire.ResponseTo(req),
				Body:     capabilities(),
			})
			if err != nil {
				return nil, err
			}

		case *dap.AttachRequest, *dap.LaunchRequest:
			// The concrete types are listed, and dap.LaunchAttachRequest is not matched:
			// this is the authentication gate, and it must not widen if go-dap gives
			// another request that interface (RestartRequest already carries the same raw
			// arguments, and only lacks the accessor).
			if !initialized {
				return nil, errors.New("before attach: attach before initialize")
			}
			launchAttach := msg.(dap.LaunchAttachRequest)
			args, ok := c.checkToken(launchAttach)
			if !ok {
				hdr := launchAttach.GetRequest()
				// The reply is best effort: the connection is closed whatever it does.
				_, _ = c.wire.Send(dapwire.ErrorTo(hdr.Seq, hdr.Command, authFailedDetail))
				return nil, errAuthFailed
			}
			return &attachRequest{req: launchAttach, args: args, client: client}, nil

		default:
			return nil, fmt.Errorf("before attach: unexpected %T", msg)
		}
	}
}

// authFailedDetail is the one error that every failed attempt gets.
var authFailedDetail = dapwire.ErrorDetail{
	Message:  "authentication failed",
	ID:       dapwire.ErrIDAuthFailed,
	Format:   "authentication failed",
	ShowUser: true,
}

// checkToken decodes the arguments of an attach or launch request and compares
// the token with the session's. Any failure, whether the arguments do not decode,
// have no token, or have the wrong one, is the same: ok is false. An empty token
// never matches (see tokenMatches).
func (c *clientConn) checkToken(req dap.LaunchAttachRequest) (args dapwire.AttachArguments, ok bool) {
	raw := req.GetArguments()
	if len(raw) > 0 {
		err := json.Unmarshal(raw, &args)
		if err != nil {
			return dapwire.AttachArguments{}, false
		}
	}
	return args, tokenMatches(args.Token, c.hub.Token())
}

// refuse handles a connection that arrived while another holds the slot (spec 5,
// one client at a time). A response must carry the seq and command of a
// request, so the peer is read for its first message, under the limit and the
// deadline of the pre-auth phase, and that request is answered with an error
// response; then the connection is closed. A peer that says nothing in time, or
// whose first message cannot be answered (a malformed frame, an over-limit one, a
// message that is not a request), is closed in silence. The token is not looked at,
// so a refused peer learns nothing about it, and the client that is attached is
// not disturbed.
func (c *clientConn) refuse() {
	deadline := time.Now().Add(preAuthTimeout)
	err := c.wire.SetReadDeadline(deadline)
	if err != nil {
		return
	}
	err = c.wire.SetWriteDeadline(deadline)
	if err != nil {
		return
	}
	msg, err := c.wire.Read(dapwire.MaxPreAuthBody)
	seq, command, ok := dapwire.RequestOf(msg, err)
	if !ok {
		return
	}
	// The reply is best effort: the connection is closed whatever it does.
	_, _ = c.wire.Send(dapwire.ErrorTo(seq, command, dapwire.ErrorDetail{
		Message:  "busy",
		ID:       dapwire.ErrIDBusy,
		Format:   "another debugger client is connected",
		ShowUser: true,
	}))
}
