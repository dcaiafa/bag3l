package daptest

import (
	"encoding/json"
	"fmt"
)

// CheckServerFrame checks one frame body that a server sent against the rules
// that the protocol and the pitfalls of go-dap (docs/debugger_notes/S5.md section
// 7) impose, and returns what is wrong with it, or nil.
//
//   - it is a JSON object, whose type is "response" or "event" (a server sends no
//     requests);
//   - seq is a positive number: go-dap leaves it to the sender, and a message that
//     was not sent through dapwire.Conn has seq 0 and no type;
//   - a response has request_seq, command and success, and an event has a name;
//   - no value is null, except dataId, which DAP defines as "string or null": a nil
//     slice encodes as null, which the schema does not allow;
//   - threadId, frameId and id are never zero: ids are positive, and a zero one is
//     dropped by go-dap's omitempty or means "none" (variablesReference, which
//     is zero for a value with no children, is not checked).
func CheckServerFrame(body []byte) error {
	var v any
	err := json.Unmarshal(body, &v)
	if err != nil {
		return fmt.Errorf("not JSON: %w", err)
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return fmt.Errorf("not an object")
	}

	seq, ok := obj["seq"].(float64)
	if !ok || seq < 1 {
		return fmt.Errorf("seq is %v: it must be a positive number", obj["seq"])
	}
	switch obj["type"] {
	case "response":
		_, hasRequestSeq := obj["request_seq"]
		if !hasRequestSeq {
			return fmt.Errorf("a response without request_seq")
		}
		_, hasSuccess := obj["success"]
		if !hasSuccess {
			return fmt.Errorf("a response without success")
		}
		_, hasCommand := obj["command"]
		if !hasCommand {
			return fmt.Errorf("a response without command")
		}
	case "event":
		name, _ := obj["event"].(string)
		if name == "" {
			return fmt.Errorf("an event without a name")
		}
	default:
		return fmt.Errorf("type is %q: a server sends responses and events", obj["type"])
	}

	return checkValues("", "", obj)
}

// checkValues walks a decoded JSON value and returns the first thing wrong in it.
// key is the name the value has in its parent.
func checkValues(path, key string, v any) error {
	switch v := v.(type) {
	case nil:
		if path == "body.dataId" {
			return nil
		}
		return fmt.Errorf("%s is null", path)
	case float64:
		switch key {
		case "threadId", "frameId", "id":
			if v == 0 {
				return fmt.Errorf("%s is 0: ids are positive", path)
			}
		}
	case map[string]any:
		for k, child := range v {
			err := checkValues(joinPath(path, k), k, child)
			if err != nil {
				return err
			}
		}
	case []any:
		for i, child := range v {
			err := checkValues(fmt.Sprintf("%s[%d]", path, i), key, child)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func joinPath(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}
