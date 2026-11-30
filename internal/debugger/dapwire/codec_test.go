package dapwire_test

import (
	"encoding/json"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// The extended codec decodes the custom request and its success response, which
// is what the client needs and go-dap's default codec cannot do.
func TestCodecDecodesCustomRequestsAndResponses(t *testing.T) {
	codec := dapwire.NewCodec()

	msg, err := codec.DecodeMessage([]byte(`{"seq":4,"type":"request","command":"bag3l/status"}`))
	require.NoError(t, err)
	req, ok := msg.(*dapwire.StatusRequest)
	require.True(t, ok, "%T", msg)
	require.Equal(t, 4, req.Seq)
	require.Equal(t, dapwire.CmdStatus, req.Command)

	msg, err = codec.DecodeMessage([]byte(`{"seq":5,"type":"response","request_seq":4,"success":true,"command":"bag3l/status",
		"body":{"state":"stopped","stopReason":"entry","threadId":1,"program":"wc.b3","args":["a","b"],
		"workingDirectory":"/work","vmVersion":"v1.2.3","protocolVersion":1}}`))
	require.NoError(t, err)
	resp, ok := msg.(*dapwire.StatusResponse)
	require.True(t, ok, "%T", msg)
	require.Equal(t, 4, resp.RequestSeq)
	require.Equal(t, dapwire.StatusBody{
		State:            dapwire.StateStopped,
		StopReason:       "entry",
		ThreadID:         1,
		Program:          "wc.b3",
		Args:             []string{"a", "b"},
		WorkingDirectory: "/work",
		VMVersion:        "v1.2.3",
		ProtocolVersion:  1,
	}, resp.Body)

	// go-dap's own codec knows neither.
	plain := dap.NewCodec()
	_, err = plain.DecodeMessage([]byte(`{"seq":4,"type":"request","command":"bag3l/status"}`))
	require.Error(t, err)

	// A failure response to a custom request decodes with either.
	failure := []byte(`{"seq":6,"type":"response","request_seq":4,"success":false,"command":"bag3l/status","message":"boom"}`)
	for _, c := range []*dap.Codec{plain, codec} {
		msg, err = c.DecodeMessage(failure)
		require.NoError(t, err)
		errResp, ok := msg.(*dap.ErrorResponse)
		require.True(t, ok, "%T", msg)
		require.Equal(t, "boom", errResp.Message)
		require.Equal(t, 4, errResp.RequestSeq)
	}
}

// The codec is built fresh each time and does not share its tables: registering
// in one cannot disturb another.
func TestNewCodecReturnsIndependentCodecs(t *testing.T) {
	a, b := dapwire.NewCodec(), dapwire.NewCodec()
	err := a.RegisterRequest("bag3l/extra", func() dap.Message { return &dapwire.StatusRequest{} },
		func() dap.Message { return &dapwire.StatusResponse{} })
	require.NoError(t, err)
	_, err = a.DecodeMessage([]byte(`{"seq":1,"type":"request","command":"bag3l/extra"}`))
	require.NoError(t, err)
	_, err = b.DecodeMessage([]byte(`{"seq":1,"type":"request","command":"bag3l/extra"}`))
	require.Error(t, err)
}

// The initialize defaults of the protocol are filled in by the codec, and only by
// it: decoding with encoding/json directly reads an absent flag as false.
func TestCodecFillsInTheInitializeDefaults(t *testing.T) {
	msg, err := dapwire.NewCodec().DecodeMessage([]byte(`{"seq":1,"type":"request","command":"initialize","arguments":{"adapterID":"x"}}`))
	require.NoError(t, err)
	init, ok := msg.(*dap.InitializeRequest)
	require.True(t, ok)
	require.True(t, init.Arguments.LinesStartAt1)
	require.True(t, init.Arguments.ColumnsStartAt1)
	require.Equal(t, "path", init.Arguments.PathFormat)

	var direct dap.InitializeRequest
	require.NoError(t, json.Unmarshal([]byte(`{"seq":1,"type":"request","command":"initialize","arguments":{"adapterID":"x"}}`), &direct))
	require.False(t, direct.Arguments.LinesStartAt1)
}

// The arguments of attach and launch: unknown keys are accepted (editors add
// several), and anything that is not an object with a string token is an error
// for the receiver to treat as an authentication failure.
func TestAttachArgumentsDecoding(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    dapwire.AttachArguments
		wantErr bool
	}{
		{
			name: "every field",
			raw:  `{"token":"s3cret","stopOnEntry":true,"forwardOutput":true,"sourceReferences":true}`,
			want: dapwire.AttachArguments{Token: "s3cret", StopOnEntry: true, ForwardOutput: true, SourceReferences: true},
		},
		{
			name: "defaults",
			raw:  `{"token":"s3cret"}`,
			want: dapwire.AttachArguments{Token: "s3cret"},
		},
		{
			name: "unknown keys are ignored",
			raw:  `{"token":"s3cret","stopOnEntry":true,"name":"Attach","type":"bag3l","request":"attach","__sessionId":"abc"}`,
			want: dapwire.AttachArguments{Token: "s3cret", StopOnEntry: true},
		},
		{name: "null", raw: `null`, want: dapwire.AttachArguments{}},
		{name: "empty object", raw: `{}`, want: dapwire.AttachArguments{}},
		{name: "token of the wrong type", raw: `{"token":5}`, wantErr: true},
		{name: "flag of the wrong type", raw: `{"token":"x","stopOnEntry":"yes"}`, wantErr: true},
		{name: "not an object", raw: `[1]`, wantErr: true},
		{name: "empty", raw: ``, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got dapwire.AttachArguments
			err := json.Unmarshal([]byte(tt.raw), &got)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}

	// The same holds when they come out of an attach or launch request.
	codec := dapwire.NewCodec()
	for _, command := range []string{"attach", "launch"} {
		msg, err := codec.DecodeMessage([]byte(`{"seq":2,"type":"request","command":"` + command + `","arguments":{"token":"t","stopOnEntry":true}}`))
		require.NoError(t, err)
		launchAttach, ok := msg.(dap.LaunchAttachRequest)
		require.True(t, ok, "%T", msg)
		var args dapwire.AttachArguments
		require.NoError(t, json.Unmarshal(launchAttach.GetArguments(), &args))
		require.Equal(t, dapwire.AttachArguments{Token: "t", StopOnEntry: true}, args)
	}

	// An attach with no arguments has no raw message at all.
	msg, err := codec.DecodeMessage([]byte(`{"seq":2,"type":"request","command":"attach"}`))
	require.NoError(t, err)
	require.Empty(t, msg.(dap.LaunchAttachRequest).GetArguments())
}

// A body that lists nothing must say so with an empty array: a nil slice would
// encode as null, which the protocol's schema rejects. The type documents the
// duty; this pins what each encoding looks like.
func TestStatusBodyEncoding(t *testing.T) {
	body := dapwire.StatusBody{State: dapwire.StateRunning, Program: "p.b3", Args: []string{}, ProtocolVersion: dapwire.ProtocolVersion}
	b, err := json.Marshal(body)
	require.NoError(t, err)
	require.JSONEq(t, `{"state":"running","program":"p.b3","args":[],"workingDirectory":"","vmVersion":"","protocolVersion":1}`, string(b))

	b, err = json.Marshal(dapwire.StatusBody{})
	require.NoError(t, err)
	require.Contains(t, string(b), `"args":null`, "a nil slice is the mistake that the server must not make")

	require.Equal(t, 1, dapwire.ProtocolVersion)
}
