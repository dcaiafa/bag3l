// Package dapschema checks DAP messages against the JSON schema of the protocol
// (debugAdapterProtocol.json, vendored in testdata/: see testdata/README.md for
// where it came from). It is test support, for the evaluation of how a third-party
// client sees the debuggee (docs/debugger_notes/E6.md): no network, no module
// outside the standard library.
//
// # The validator
//
// It implements the subset of JSON Schema (draft 4) that the DAP schema uses:
//
//	$ref (to #/definitions/NAME), allOf, oneOf, type (a name or a list of them),
//	properties, required, enum, items, additionalProperties, minimum, maximum, and
//	format for the integer formats int32, uint32, int64 and uint64
//
// and the annotations description, title, enumDescriptions, definitions and
// $schema, which it ignores. Parse refuses a schema with any other keyword, so that
// an update of the file that brings one in fails the tests instead of being skipped.
// Numbers of the message are read as written: an integer is a number with no
// fraction and no exponent.
//
// "_enum" is DAP's open enumeration: the values are the ones clients know, and others
// are allowed. A value outside it is a note on the result and not a problem.
//
// # Which definition a message is checked against
//
// A request is checked against <Command>Request, a response against
// <Command>Response, an event against <Event>Event, with the first letter of the name
// in upper case, and a response whose success is false against ErrorResponse. A
// message that the schema has no definition for is custom (the debugger's bag3l/*
// requests and responses): only its envelope is checked, against Request, Response
// (or ErrorResponse) or Event, and the result says so.
package dapschema

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
)

//go:embed testdata/debugAdapterProtocol.json
var embedded []byte

// The keywords of a schema node that the validator implements, and the annotations
// it ignores.
var (
	implemented = []string{
		"$ref", "allOf", "oneOf", "type", "properties", "required", "enum", "items",
		"additionalProperties", "minimum", "maximum", "format", "_enum",
	}
	annotations = []string{"description", "title", "enumDescriptions", "definitions", "$schema"}
)

const refPrefix = "#/definitions/"

// Schema is the DAP schema, ready to check messages. It is safe for concurrent use.
type Schema struct {
	defs map[string]map[string]any
}

// New returns the schema of testdata/debugAdapterProtocol.json.
func New() (*Schema, error) {
	return Parse(embedded)
}

// Parse returns the schema in data, which must be a JSON Schema document with
// "definitions" that uses only the keywords the package documents.
func Parse(data []byte) (*Schema, error) {
	root, err := decode(data)
	if err != nil {
		return nil, fmt.Errorf("dapschema: %w", err)
	}
	rootObj, ok := root.(map[string]any)
	if !ok {
		return nil, errors.New("dapschema: the schema is not an object")
	}
	defs, ok := rootObj["definitions"].(map[string]any)
	if !ok {
		return nil, errors.New("dapschema: the schema has no definitions")
	}

	s := &Schema{defs: make(map[string]map[string]any, len(defs))}
	for name, def := range defs {
		node, ok := def.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("dapschema: definition %s is not an object", name)
		}
		s.defs[name] = node
	}
	for _, name := range sortedKeys(s.defs) {
		err = s.checkNode(s.defs[name], name)
		if err != nil {
			return nil, fmt.Errorf("dapschema: %w", err)
		}
	}
	return s, nil
}

// Has reports whether the schema has a definition called name.
func (s *Schema) Has(name string) bool {
	_, ok := s.defs[name]
	return ok
}

// checkNode checks that a schema node and everything below it uses only keywords
// that the validator implements, and that its references resolve.
func (s *Schema) checkNode(node map[string]any, path string) error {
	for _, key := range sortedKeys(node) {
		if !slices.Contains(implemented, key) && !slices.Contains(annotations, key) {
			return fmt.Errorf("%s: the keyword %q is not supported by the validator", path, key)
		}
	}

	ref, hasRef := node["$ref"]
	if hasRef {
		name, ok := ref.(string)
		if !ok || !strings.HasPrefix(name, refPrefix) || !s.Has(strings.TrimPrefix(name, refPrefix)) {
			return fmt.Errorf("%s: $ref %v does not name a definition", path, ref)
		}
	}
	if typ, ok := node["type"]; ok {
		for _, name := range typeNames(typ) {
			if !slices.Contains(jsonTypes, name) {
				return fmt.Errorf("%s: unknown type %q", path, name)
			}
		}
	}

	rawProps, present := node["properties"]
	if present {
		props, isMap := rawProps.(map[string]any)
		if !isMap {
			return fmt.Errorf("%s: properties is not an object", path)
		}
		for _, name := range slices.Sorted(maps.Keys(props)) {
			child, isObj := props[name].(map[string]any)
			if !isObj {
				return fmt.Errorf("%s.%s: not a schema", path, name)
			}
			err := s.checkNode(child, path+"."+name)
			if err != nil {
				return err
			}
		}
	}

	for _, key := range []string{"allOf", "oneOf"} {
		list, present := node[key]
		if !present {
			continue
		}
		items, isList := list.([]any)
		if !isList {
			return fmt.Errorf("%s: %s is not a list", path, key)
		}
		for i, item := range items {
			child, isObj := item.(map[string]any)
			if !isObj {
				return fmt.Errorf("%s.%s[%d]: not a schema", path, key, i)
			}
			err := s.checkNode(child, fmt.Sprintf("%s.%s[%d]", path, key, i))
			if err != nil {
				return err
			}
		}
	}

	rawItems, present := node["items"]
	if present {
		child, isObj := rawItems.(map[string]any)
		if !isObj {
			return fmt.Errorf("%s: items is not a schema (the list form is not supported)", path)
		}
		err := s.checkNode(child, path+".items")
		if err != nil {
			return err
		}
	}

	rawExtra, present := node["additionalProperties"]
	if present {
		switch extra := rawExtra.(type) {
		case bool:
		case map[string]any:
			err := s.checkNode(extra, path+".additionalProperties")
			if err != nil {
				return err
			}
		default:
			return fmt.Errorf("%s: additionalProperties is neither a boolean nor a schema", path)
		}
	}
	return nil
}

// Result is what Check found out about one message.
type Result struct {
	// Kind is "request", "response" or "event"; empty if the message has no usable type.
	Kind string

	// Name is the command of a request or response, or the name of an event.
	Name string

	// Def is the definition of the schema that the message was checked against.
	Def string

	// Custom is set if the schema has no definition for the message: only its envelope
	// was checked, against Def.
	Custom bool

	// Problems is what is wrong with the message, each as "$.path: what", in the order
	// they were found. The message is valid if there are none.
	Problems []string

	// Notes are values that are outside an open enumeration ("_enum"): allowed, and
	// worth knowing about.
	Notes []string
}

// OK reports whether the message has no problem.
func (r Result) OK() bool { return len(r.Problems) == 0 }

// String describes the result in one line.
func (r Result) String() string {
	what := fmt.Sprintf("%s %s", r.Kind, r.Name)
	if r.Def != "" {
		what += " (" + r.Def + ")"
	}
	if r.OK() {
		return what + ": valid"
	}
	return what + ": " + strings.Join(r.Problems, "; ")
}

// Check checks one message, as the body of a frame (the JSON, without its
// Content-Length header).
func (s *Schema) Check(body []byte) Result {
	var res Result
	msg, err := decode(body)
	if err != nil {
		res.Problems = []string{"$: not JSON: " + err.Error()}
		return res
	}
	obj, ok := msg.(map[string]any)
	if !ok {
		res.Problems = []string{"$: want object, got " + jsonTypeName(msg)}
		return res
	}

	kind, _ := obj["type"].(string)
	var suffix, nameKey string
	switch kind {
	case "request":
		suffix, nameKey = "Request", "command"
	case "response":
		suffix, nameKey = "Response", "command"
	case "event":
		suffix, nameKey = "Event", "event"
	default:
		res.Problems = []string{fmt.Sprintf("$.type: want request, response or event, got %v", obj["type"])}
		return res
	}
	res.Kind = kind
	res.Name, _ = obj[nameKey].(string)

	typed := capitalize(res.Name) + suffix
	res.Custom = res.Name == "" || strings.Contains(res.Name, "/") || !s.Has(typed)
	res.Def = typed
	if res.Custom {
		res.Def = suffix
	}
	if kind == "response" && obj["success"] == false {
		res.Def = "ErrorResponse"
	}

	c := &checker{s: s}
	c.check(s.defs[res.Def], obj, "$")
	res.Problems, res.Notes = c.problems, c.notes
	return res
}

// capitalize returns name with its first letter in upper case.
func capitalize(name string) string {
	if name == "" {
		return name
	}
	return strings.ToUpper(name[:1]) + name[1:]
}

// checker collects the problems and the notes of one check.
type checker struct {
	s        *Schema
	problems []string
	notes    []string
}

func (c *checker) problem(path, format string, args ...any) {
	text := path + ": " + fmt.Sprintf(format, args...)
	if !slices.Contains(c.problems, text) {
		c.problems = append(c.problems, text)
	}
}

func (c *checker) note(path, format string, args ...any) {
	text := path + ": " + fmt.Sprintf(format, args...)
	if !slices.Contains(c.notes, text) {
		c.notes = append(c.notes, text)
	}
}

// check checks the value v, found at path, against a schema node.
func (c *checker) check(node map[string]any, v any, path string) {
	ref, ok := node["$ref"].(string)
	if ok {
		// Draft 4: the keywords next to a $ref are ignored.
		c.check(c.s.defs[strings.TrimPrefix(ref, refPrefix)], v, path)
		return
	}

	for _, sub := range listOf(node["allOf"]) {
		c.check(sub, v, path)
	}
	alternatives := listOf(node["oneOf"])
	if len(alternatives) > 0 {
		matched := 0
		for _, sub := range alternatives {
			alt := &checker{s: c.s}
			alt.check(sub, v, path)
			if len(alt.problems) == 0 {
				matched++
			}
		}
		if matched != 1 {
			c.problem(path, "matches %d of the %d alternatives of oneOf, want 1", matched, len(alternatives))
		}
	}

	typ, hasType := node["type"]
	if hasType && !slices.ContainsFunc(typeNames(typ), func(name string) bool { return isType(name, v) }) {
		c.problem(path, "want %s, got %s", strings.Join(typeNames(typ), " or "), describe(v))
		return // Its other keywords are about a value of another type.
	}

	enum, ok := node["enum"].([]any)
	if ok && !slices.ContainsFunc(enum, func(e any) bool { return jsonEqual(e, v) }) {
		c.problem(path, "%s is not one of %s", literal(v), literals(enum))
	}
	open, ok := node["_enum"].([]any)
	if ok {
		_, isString := v.(string)
		if isString && !slices.ContainsFunc(open, func(e any) bool { return jsonEqual(e, v) }) {
			c.note(path, "%s is not one of the values the schema lists (%s)", literal(v), literals(open))
		}
	}

	switch v := v.(type) {
	case map[string]any:
		c.checkObject(node, v, path)
	case []any:
		items, ok := node["items"].(map[string]any)
		if ok {
			for i, item := range v {
				c.check(items, item, fmt.Sprintf("%s[%d]", path, i))
			}
		}
	case json.Number:
		c.checkNumber(node, v, path)
	}
}

func (c *checker) checkObject(node map[string]any, obj map[string]any, path string) {
	for _, name := range listOfStrings(node["required"]) {
		_, ok := obj[name]
		if !ok {
			c.problem(path+"."+name, "required property is missing")
		}
	}

	props, _ := node["properties"].(map[string]any)
	for _, name := range sortedKeys(obj) {
		prop, declared := props[name].(map[string]any)
		if declared {
			c.check(prop, obj[name], path+"."+name)
			continue
		}
		switch extra := node["additionalProperties"].(type) {
		case bool:
			if !extra {
				c.problem(path+"."+name, "property is not allowed")
			}
		case map[string]any:
			c.check(extra, obj[name], path+"."+name)
		}
	}
}

func (c *checker) checkNumber(node map[string]any, n json.Number, path string) {
	f, err := strconv.ParseFloat(string(n), 64)
	if err != nil {
		c.problem(path, "%s is not a number", n)
		return
	}
	lowest, ok := node["minimum"].(json.Number)
	if ok {
		bound, _ := strconv.ParseFloat(string(lowest), 64)
		if f < bound {
			c.problem(path, "%s is below the minimum %s", n, lowest)
		}
	}
	highest, ok := node["maximum"].(json.Number)
	if ok {
		bound, _ := strconv.ParseFloat(string(highest), 64)
		if f > bound {
			c.problem(path, "%s is above the maximum %s", n, highest)
		}
	}

	format, _ := node["format"].(string)
	if !isInteger(n) {
		return // The type says whether an integer is wanted.
	}
	var low, high float64
	switch format {
	case "int32":
		low, high = math.MinInt32, math.MaxInt32
	case "uint32":
		low, high = 0, math.MaxUint32
	case "int64":
		low, high = math.MinInt64, math.MaxInt64
	case "uint64":
		low, high = 0, math.MaxUint64
	default:
		return
	}
	if f < low || f > high {
		c.problem(path, "%s does not fit the format %s", n, format)
	}
}

// Decoding and the JSON types.

var jsonTypes = []string{"object", "array", "string", "integer", "number", "boolean", "null"}

func decode(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	err := dec.Decode(&v)
	if err != nil {
		return nil, err
	}
	_, err = dec.Token()
	if !errors.Is(err, io.EOF) {
		return nil, errors.New("data after the value")
	}
	return v, nil
}

// isInteger reports whether the number is written as an integer: digits only, with an
// optional minus sign, no fraction and no exponent.
func isInteger(n json.Number) bool {
	return !strings.ContainsAny(string(n), ".eE")
}

func isType(name string, v any) bool {
	switch name {
	case "object":
		_, ok := v.(map[string]any)
		return ok
	case "array":
		_, ok := v.([]any)
		return ok
	case "string":
		_, ok := v.(string)
		return ok
	case "boolean":
		_, ok := v.(bool)
		return ok
	case "null":
		return v == nil
	case "integer":
		n, ok := v.(json.Number)
		return ok && isInteger(n)
	case "number":
		_, ok := v.(json.Number)
		return ok
	}
	return false
}

func jsonTypeName(v any) string {
	switch v := v.(type) {
	case map[string]any:
		return "object"
	case []any:
		return "array"
	case string:
		return "string"
	case bool:
		return "boolean"
	case nil:
		return "null"
	case json.Number:
		if isInteger(v) {
			return "integer"
		}
		return "number"
	}
	return fmt.Sprintf("%T", v)
}

// describe says what a value is, briefly: its type, and its value if it is a scalar.
func describe(v any) string {
	switch v := v.(type) {
	case string, json.Number, bool:
		return jsonTypeName(v) + " " + literal(v)
	}
	return jsonTypeName(v)
}

// literal returns a scalar as JSON writes it.
func literal(v any) string {
	switch v := v.(type) {
	case string:
		return strconv.Quote(v)
	case json.Number:
		return string(v)
	case bool:
		return strconv.FormatBool(v)
	}
	return jsonTypeName(v)
}

func literals(list []any) string {
	parts := make([]string, len(list))
	for i, e := range list {
		parts[i] = literal(e)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func typeNames(typ any) []string {
	switch typ := typ.(type) {
	case string:
		return []string{typ}
	case []any:
		return listOfStrings(typ)
	}
	return nil
}

func jsonEqual(a, b any) bool {
	an, aIsNum := a.(json.Number)
	bn, bIsNum := b.(json.Number)
	if aIsNum && bIsNum {
		af, _ := strconv.ParseFloat(string(an), 64)
		bf, _ := strconv.ParseFloat(string(bn), 64)
		return af == bf
	}
	return a == b
}

func listOf(v any) []map[string]any {
	items, _ := v.([]any)
	var out []map[string]any
	for _, item := range items {
		node, ok := item.(map[string]any)
		if ok {
			out = append(out, node)
		}
	}
	return out
}

func listOfStrings(v any) []string {
	items, _ := v.([]any)
	var out []string
	for _, item := range items {
		s, ok := item.(string)
		if ok {
			out = append(out, s)
		}
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	return slices.Sorted(maps.Keys(m))
}

// Tally counts the messages that were checked, by kind and name, with the definition
// each was checked against: the table of what a session covered. It is safe for
// concurrent use.
type Tally struct {
	mu    sync.Mutex
	rows  map[string]*tallyRow
	notes map[string]int
}

type tallyRow struct {
	kind, name, def string
	custom          bool
	count, bad      int
}

var indexPattern = regexp.MustCompile(`\[\d+\]`)

// Add counts a result.
func (t *Tally) Add(r Result) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.rows == nil {
		t.rows = make(map[string]*tallyRow)
		t.notes = make(map[string]int)
	}
	key := r.Kind + " " + r.Name + " " + r.Def
	row := t.rows[key]
	if row == nil {
		row = &tallyRow{kind: r.Kind, name: r.Name, def: r.Def, custom: r.Custom}
		t.rows[key] = row
	}
	row.count++
	if !r.OK() {
		row.bad++
	}
	for _, note := range r.Notes {
		t.notes[indexPattern.ReplaceAllString(note, "[]")]++
	}
}

// Messages returns how many messages were counted, and how many had a problem.
func (t *Tally) Messages() (total, bad int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, row := range t.rows {
		total += row.count
		bad += row.bad
	}
	return total, bad
}

// Count returns how many messages of the kind ("request", "response" or "event") and
// the name were counted.
func (t *Tally) Count(kind, name string) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	n := 0
	for _, row := range t.rows {
		if row.kind == kind && row.name == name {
			n += row.count
		}
	}
	return n
}

// Table returns the counts, one line for each kind, name and definition: kind, name,
// the definition ("(custom)" if only the envelope is in the schema), how many messages,
// how many with a problem.
func (t *Tally) Table() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	rows := make([]*tallyRow, 0, len(t.rows))
	for _, row := range t.rows {
		rows = append(rows, row)
	}
	order := map[string]int{"request": 0, "response": 1, "event": 2}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if order[a.kind] != order[b.kind] {
			return order[a.kind] < order[b.kind]
		}
		if a.name != b.name {
			return a.name < b.name
		}
		return a.def < b.def
	})

	var out strings.Builder
	fmt.Fprintf(&out, "%-9s %-26s %-32s %5s %4s\n", "kind", "name", "checked against", "count", "bad")
	for _, row := range rows {
		def := row.def
		if row.custom {
			def += " (custom)"
		}
		fmt.Fprintf(&out, "%-9s %-26s %-32s %5d %4d\n", row.kind, row.name, def, row.count, row.bad)
	}
	return out.String()
}

// Notes returns the values that were outside an open enumeration, each once with how
// many times it came, one to a line; array indexes in the paths are written [].
func (t *Tally) Notes() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out strings.Builder
	for _, note := range sortedKeys(t.notes) {
		fmt.Fprintf(&out, "%4dx %s\n", t.notes[note], note)
	}
	return out.String()
}
