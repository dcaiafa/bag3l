package linemode

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
)

// This file is the renderer of --json (specs/debugger.md section 17.1): everything that the
// front end shows is one JSON object on a line of its own, and nothing else is written.
// The objects are made of the result types of internal/debugger/cmds, which are the
// schema: their fields have the names that they have in JSON.

// jsonRenderer is the renderer of --json.
type jsonRenderer struct {
	// partial is what the debuggee wrote on each stream after its last newline. A line is
	// one object, and so is not made before it is complete (what a read of the pipe of
	// the debuggee holds is up to the system, and a transcript must not depend on it).
	// endLine makes the objects of what is left.
	partial map[string]string
}

// field is a member of an object, which object writes with the name and the value in
// JSON. A part of an object that is not a field is a struct, whose fields are the members.
type field struct {
	name  string
	value any
}

// object makes the line of an object of the type typ: its members are "type" and then
// those of the parts, in order.
func object(typ string, parts ...any) string {
	var b strings.Builder
	b.WriteString(`{"type":` + encode(typ))
	for _, part := range parts {
		f, ok := part.(field)
		if ok {
			b.WriteString("," + encode(f.name) + ":" + encode(f.value))
			continue
		}
		members := strings.TrimSuffix(strings.TrimPrefix(encode(part), "{"), "}")
		if members != "" {
			b.WriteString("," + members)
		}
	}
	b.WriteString("}\n")
	return escapeControls(b.String())
}

// encode returns the JSON of v, with no newline. The characters that HTML cares about
// are written as they are.
func encode(v any) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	err := enc.Encode(v)
	if err != nil {
		return encodeFailed(err)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// encodeFailed is what a value that cannot be encoded is written as. The values here are
// made of strings, numbers and booleans, so this is not expected.
func encodeFailed(err error) string {
	return fmt.Sprintf("%q", "(not encodable: "+err.Error()+")")
}

// escapeControls writes as escapes the characters that encoding/json leaves as they are
// and that a terminal can act on: DEL and the C1 controls. What is left of a line of the
// output, then, has no character in it that moves the cursor or sets a mode, whatever the
// debuggee wrote (spec 16.4): the text of the debuggee is in strings, and its controls
// are escaped, so that it is data and not display.
func escapeControls(s string) string {
	if !strings.ContainsFunc(s, isTerminalControl) {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		if isTerminalControl(r) {
			fmt.Fprintf(&b, `\u%04x`, r)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func isTerminalControl(r rune) bool { return 0x7f <= r && r <= 0x9f }

func (r *jsonRenderer) result(command string, res cmds.Result, at *place) string {
	var parts []any
	if command != "" {
		parts = append(parts, field{"command", command})
	}
	typ := "result"
	switch res := res.(type) {
	case cmds.Stop:
		typ = "stopped"
		parts = append(parts, res)
		if res.Frame != nil {
			parts = append(parts, field{"function", res.Frame.Function})
			if res.Frame.File != "" && res.Frame.Line > 0 {
				parts = append(parts, field{"file", res.Frame.File}, field{"line", res.Frame.Line})
			}
		}
	case cmds.Exited:
		typ = "exited"
		parts = append(parts, res)
	default:
		parts = append(parts, field{"kind", res.Kind()}, res)
	}
	return r.endLine() + object(typ, append(parts, placeFields(at)...)...)
}

// placeFields are the members that an answer about a frame has besides the frame: the
// arguments of its function, and its line of source or, in IL mode, its instruction. A stop
// also has its display expressions, if there are any.
func placeFields(at *place) []any {
	if at == nil {
		return nil
	}
	var fields []any
	if at.hasArgs {
		args := at.args
		if args == nil {
			args = []cmds.Variable{} // "no arguments", not "unknown".
		}
		fields = append(fields, field{"args", args})
	}
	switch {
	case at.hasInstr:
		fields = append(fields, field{"instruction", struct {
			IP   int    `json:"ip"`
			Text string `json:"text"`
		}{at.ip, at.instr}})
	case at.hasSource:
		fields = append(fields, field{"source", at.source})
	}
	if len(at.displays) > 0 {
		fields = append(fields, field{"displays", at.displays})
	}
	return fields
}

func (r *jsonRenderer) failure(where string, err error) string {
	var parts []any
	var failed *cmds.Error
	if errors.As(err, &failed) {
		parts = append(parts, field{"command", failed.Command})
	}
	if where != "" {
		parts = append(parts, field{"where", strings.TrimSuffix(where, ": ")})
	}
	parts = append(parts, field{"message", err.Error()})
	return r.endLine() + object("error", parts...)
}

func (r *jsonRenderer) notice(text string) string {
	return r.endLine() + object("notice", field{"text", text})
}

func (r *jsonRenderer) coroutine(id int, started bool) string {
	event := "exited"
	if started {
		event = "started"
	}
	return r.endLine() + object("coroutine", field{"event", event}, field{"id", id})
}

// removed makes the object of a watchpoint that the debuggee removed: its entry of the list as
// it was, and why.
func (r *jsonRenderer) removed(w cmds.WatchpointRemoved) string {
	return r.endLine() + object("watchpoint", field{"event", "removed"}, w)
}

func (r *jsonRenderer) disconnected(err error) string {
	return r.endLine() + object("disconnected", field{"message", err.Error()})
}

// output makes an object of each line that text completes. What is left of the line goes
// with what comes next on its stream.
func (r *jsonRenderer) output(category, text string) string {
	text = r.partial[category] + text
	var b strings.Builder
	for {
		end := strings.IndexByte(text, '\n')
		if end < 0 {
			break
		}
		b.WriteString(object("output", field{"stream", category}, field{"text", text[:end+1]}))
		text = text[end+1:]
	}
	if text == "" {
		delete(r.partial, category)
	} else {
		if r.partial == nil {
			r.partial = make(map[string]string)
		}
		r.partial[category] = text
	}
	return b.String()
}

// endLine makes the objects of the lines that have no end yet, which come before what the
// front end writes next. A line that is cut so has no newline at its end.
func (r *jsonRenderer) endLine() string {
	var b strings.Builder
	for _, stream := range slices.Sorted(maps.Keys(r.partial)) {
		b.WriteString(object("output", field{"stream", stream}, field{"text", r.partial[stream]}))
	}
	clear(r.partial)
	return b.String()
}
