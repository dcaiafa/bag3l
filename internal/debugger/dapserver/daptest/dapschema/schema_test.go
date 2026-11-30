package dapschema_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest/dapschema"
	"github.com/stretchr/testify/require"
)

// requireProblem requires that a problem of the result has the text.
func requireProblem(t *testing.T, res dapschema.Result, want string) {
	t.Helper()
	found := slices.ContainsFunc(res.Problems, func(p string) bool { return strings.Contains(p, want) })
	require.True(t, found, "no problem says %q: %v", want, res.Problems)
}

func newSchema(t *testing.T) *dapschema.Schema {
	t.Helper()
	s, err := dapschema.New()
	require.NoError(t, err)
	return s
}

// The vendored schema loads, which also means it uses only the keywords the
// validator implements.
func TestNewLoadsTheVendoredSchema(t *testing.T) {
	s := newSchema(t)
	for _, name := range []string{"Request", "Response", "ErrorResponse", "Event", "StoppedEvent", "InitializeResponse"} {
		require.True(t, s.Has(name), name)
	}
}

// A schema that needs something the validator lacks is refused at load, and not
// checked as if the keyword were not there.
func TestParseRefusesWhatItCannotCheck(t *testing.T) {
	tests := []struct {
		name, schema, want string
	}{
		{"unknown keyword", `{"definitions": {"A": {"type": "string", "pattern": "^a"}}}`, `"pattern" is not supported`},
		{"nested unknown keyword", `{"definitions": {"A": {"properties": {"p": {"anyOf": []}}}}}`, `A.p: the keyword "anyOf"`},
		{"dangling reference", `{"definitions": {"A": {"$ref": "#/definitions/B"}}}`, "does not name a definition"},
		{"items as a list", `{"definitions": {"A": {"items": [{"type": "string"}]}}}`, "list form is not supported"},
		{"unknown type", `{"definitions": {"A": {"type": "text"}}}`, `unknown type "text"`},
		{"no definitions", `{"type": "object"}`, "no definitions"},
		{"not JSON", `{`, "unexpected EOF"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := dapschema.Parse([]byte(tc.schema))
			require.ErrorContains(t, err, tc.want)
		})
	}
}

const (
	stoppedOK    = `{"seq":2,"type":"event","event":"stopped","body":{"reason":"breakpoint","threadId":1,"allThreadsStopped":true,"hitBreakpointIds":[1]}}`
	threadsOK    = `{"seq":3,"type":"response","request_seq":2,"success":true,"command":"threads","body":{"threads":[{"id":1,"name":"main"}]}}`
	stackTraceOK = `{"seq":4,"type":"response","request_seq":3,"success":true,"command":"stackTrace","body":{"stackFrames":[{"id":1,"name":"add","source":{"path":"a.b3"},"line":2,"column":1}],"totalFrames":1}}`
	attachOK     = `{"seq":2,"type":"response","request_seq":2,"success":true,"command":"attach"}`
)

func TestCheckAcceptsValidMessages(t *testing.T) {
	s := newSchema(t)
	tests := []struct {
		name, msg, def string
	}{
		{"event", stoppedOK, "StoppedEvent"},
		{"response with a body", threadsOK, "ThreadsResponse"},
		{"response with nested objects", stackTraceOK, "StackTraceResponse"},
		{"response that has no body", attachOK, "AttachResponse"},
		{"initialize request", `{"seq":1,"type":"request","command":"initialize","arguments":{"adapterID":"bag3l","linesStartAt1":true}}`, "InitializeRequest"},
		{"error response", `{"seq":5,"type":"response","request_seq":4,"success":false,"command":"threads","message":"notStopped","body":{"error":{"id":1,"format":"not stopped","showUser":true}}}`, "ErrorResponse"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res := s.Check([]byte(tc.msg))
			require.True(t, res.OK(), "%v", res)
			require.Equal(t, tc.def, res.Def)
			require.False(t, res.Custom)
			require.Empty(t, res.Notes)
		})
	}
}

func TestCheckFindsProblems(t *testing.T) {
	s := newSchema(t)
	tests := []struct {
		name, msg, want string
	}{
		{"missing body", `{"seq":3,"type":"response","request_seq":2,"success":true,"command":"threads"}`,
			"$.body: required property is missing"},
		{"null for an array", `{"seq":3,"type":"response","request_seq":2,"success":true,"command":"threads","body":{"threads":null}}`,
			"$.body.threads: want array, got null"},
		{"string for an integer", `{"seq":4,"type":"response","request_seq":3,"success":true,"command":"stackTrace","body":{"stackFrames":[{"id":"1","name":"f","line":1,"column":1}]}}`,
			`$.body.stackFrames[0].id: want integer, got string "1"`},
		{"fraction for an integer", `{"seq":2,"type":"event","event":"stopped","body":{"reason":"step","threadId":1.5}}`,
			"$.body.threadId: want integer, got number 1.5"},
		{"exponent for an integer", `{"seq":2,"type":"event","event":"stopped","body":{"reason":"step","threadId":1e0}}`,
			"$.body.threadId: want integer, got number 1e0"},
		{"seq below its minimum", `{"seq":0,"type":"event","event":"initialized"}`,
			"$.seq: 0 is below the minimum 1"},
		{"missing required property of an element", `{"seq":3,"type":"response","request_seq":2,"success":true,"command":"threads","body":{"threads":[{"id":1}]}}`,
			"$.body.threads[0].name: required property is missing"},
		{"missing reason", `{"seq":2,"type":"event","event":"stopped","body":{"threadId":1}}`,
			"$.body.reason: required property is missing"},
		{"missing request_seq", `{"seq":2,"type":"response","success":true,"command":"attach"}`,
			"$.request_seq: required property is missing"},
		{"event with the type of a response", `{"seq":2,"type":"response","event":"stopped"}`,
			"$.request_seq: required property is missing"},
		{"error response without a body", `{"seq":5,"type":"response","request_seq":4,"success":false,"command":"threads","message":"notStopped"}`,
			"$.body: required property is missing"},
		{"a number in variables of an error", `{"seq":5,"type":"response","request_seq":4,"success":false,"command":"evaluate","body":{"error":{"id":11,"format":"x","variables":{"line":3}}}}`,
			"$.body.error.variables.line: want string, got integer 3"},
		{"an id outside int32", `{"seq":2,"type":"event","event":"stopped","body":{"reason":"step","threadId":2147483648}}`,
			"does not fit the format int32"},
		{"not an object", `[]`, "$: want object, got array"},
		{"no type", `{"seq":1}`, "$.type: want request, response or event"},
		{"data after the message", `{"seq":1,"type":"event","event":"initialized"} {}`, "data after the value"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res := s.Check([]byte(tc.msg))
			require.False(t, res.OK(), "accepted: %v", res)
			requireProblem(t, res, tc.want)
		})
	}
}

// The values of an open enumeration ("_enum") are the ones clients know: another one
// is a note. A message the schema does not define is checked as an envelope only.
func TestCheckOpenEnumsAndCustomMessages(t *testing.T) {
	s := newSchema(t)

	res := s.Check([]byte(`{"seq":2,"type":"event","event":"stopped","body":{"reason":"my own reason"}}`))
	require.True(t, res.OK(), "%v", res)
	require.Len(t, res.Notes, 1)
	require.Contains(t, res.Notes[0], `$.body.reason: "my own reason" is not one of the values the schema lists`)

	res = s.Check([]byte(`{"seq":2,"type":"response","request_seq":1,"success":true,"command":"bag3l/status","body":{"state":"waiting"}}`))
	require.True(t, res.OK(), "%v", res)
	require.True(t, res.Custom)
	require.Equal(t, "Response", res.Def)

	res = s.Check([]byte(`{"seq":2,"type":"response","request_seq":1,"success":false,"command":"bag3l/status","body":{}}`))
	require.True(t, res.OK(), "%v", res)
	require.True(t, res.Custom)
	require.Equal(t, "ErrorResponse", res.Def)

	res = s.Check([]byte(`{"seq":2,"type":"response","success":true,"command":"bag3l/status"}`))
	requireProblem(t, res, "$.request_seq: required property is missing")
}

// The keywords that the DAP schema uses only rarely are checked too: they are tried on a
// schema of their own.
func TestKeywordsOfTheSubset(t *testing.T) {
	const doc = `{"definitions": {
	  "Request":       {"type": "object", "required": ["seq", "type", "command"]},
	  "Response":      {"type": "object", "required": ["seq", "type", "request_seq", "success", "command"]},
	  "ErrorResponse": {"type": "object"},
	  "Event":         {"type": "object", "required": ["seq", "type", "event"]},
	  "ProbeEvent": {
	    "allOf": [{"$ref": "#/definitions/Event"}, {"properties": {"body": {
	      "type": "object",
	      "properties": {
	        "either": {"oneOf": [{"type": "string"}, {"type": "integer"}]},
	        "strict": {"type": "object", "properties": {"a": {"type": "integer"}}, "additionalProperties": false},
	        "names":  {"type": "object", "additionalProperties": {"type": "string"}},
	        "small":  {"type": "integer", "minimum": 1, "maximum": 3},
	        "wide":   {"type": ["integer", "null"], "format": "uint32"},
	        "mode":   {"enum": ["a", "b"]}
	      }
	    }}}]
	  }
	}}`
	s, err := dapschema.Parse([]byte(doc))
	require.NoError(t, err)

	probe := func(body string) dapschema.Result {
		return s.Check([]byte(`{"seq":1,"type":"event","event":"probe","body":` + body + `}`))
	}
	require.True(t, probe(`{"either":"x","strict":{"a":1},"names":{"k":"v"},"small":3,"wide":null,"mode":"b"}`).OK())

	tests := []struct {
		body, want string
	}{
		{`{"either":1.5}`, "$.body.either: matches 0 of the 2 alternatives of oneOf, want 1"},
		{`{"strict":{"b":1}}`, "$.body.strict.b: property is not allowed"},
		{`{"names":{"k":1}}`, "$.body.names.k: want string, got integer 1"},
		{`{"small":4}`, "$.body.small: 4 is above the maximum 3"},
		{`{"small":0}`, "$.body.small: 0 is below the minimum 1"},
		{`{"wide":-1}`, "$.body.wide: -1 does not fit the format uint32"},
		{`{"mode":"c"}`, `$.body.mode: "c" is not one of ["a", "b"]`},
	}
	for _, tc := range tests {
		requireProblem(t, probe(tc.body), tc.want)
	}
}

func TestTallyCountsMessagesByKind(t *testing.T) {
	s := newSchema(t)
	var tally dapschema.Tally
	for _, msg := range []string{
		stoppedOK, stoppedOK, threadsOK,
		`{"seq":3,"type":"response","request_seq":2,"success":true,"command":"threads"}`,
		`{"seq":2,"type":"response","request_seq":1,"success":true,"command":"bag3l/status","body":{}}`,
		`{"seq":2,"type":"event","event":"stopped","body":{"reason":"other"}}`,
	} {
		tally.Add(s.Check([]byte(msg)))
	}
	total, bad := tally.Messages()
	require.Equal(t, 6, total)
	require.Equal(t, 1, bad)
	require.Equal(t, 3, tally.Count("event", "stopped"))
	require.Equal(t, 0, tally.Count("request", "stopped"))
	require.Regexp(t, `event\s+stopped\s+StoppedEvent\s+3\s+0`, tally.Table())
	require.Regexp(t, `response\s+bag3l/status\s+Response \(custom\)\s+1\s+0`, tally.Table())
	require.Regexp(t, `1x \$\.body\.reason: "other" is not one of`, tally.Notes())
}
