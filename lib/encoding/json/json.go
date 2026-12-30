package json

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
)

//go:generate go run ../../../internal/stub/stubgen json.stubgen

func decode0(m *vm.VM, input string) (vm.Value, error) {
	v, err := ParseJSON(strings.NewReader(input))
	if err != nil {
		return nil, err
	}
	return v, nil
}

func decode1(m *vm.VM, input vm.Reader) (_ vm.Value, err error) {
	defer func() {
		err = vm.CleanupError(err, core.CloseReader(input))
	}()
	v, err := ParseJSON(input)
	if err != nil {
		return nil, err
	}
	return v, nil
}

func encode0(m *vm.VM, v vm.Value, opts *EncodeOptions) (string, error) {
	indent := ""
	prefix := ""

	if opts != nil {
		indent = opts.Indent
		prefix = opts.Prefix
	}

	jsonBytes, err := ToJSON(m, v, prefix, indent)
	if err != nil {
		return "", err
	}

	return string(jsonBytes), nil
}

func pretty0(m *vm.VM, v vm.Value) (string, error) {
	jsonBytes, err := ToJSON(m, v, "", "  ")
	if err != nil {
		return "", err
	}
	return string(jsonBytes), nil
}

// ParseJSON parses the JSON value that r holds, which must be followed by
// nothing but white space. Text that is not a value, and text after the value,
// is an error.Parse. A failure of r is not: the error that r returned is
// wrapped with %w, so an error that Bag3l code raised (r is a stream() of an
// iterator) keeps its type, and a plain Go error stays plain.
func ParseJSON(r io.Reader) (vm.Value, error) {
	input := newRecordingReader(r)
	parser := &jsonParser{
		dec: json.NewDecoder(input),
	}
	parser.dec.UseNumber()
	v, err := parser.parseValue()
	if err == nil {
		err = parser.expectEnd()
	}
	if err != nil {
		readErr := input.Err()
		if readErr != nil {
			// The reader failed: its error is the error of the call, and not a
			// failure to parse. It is not always err, because the decoder can drop
			// the error of its reader (More does) and read again, and then it
			// returns the end of the input.
			return nil, fmt.Errorf("couldn't parse JSON: %w", readErr)
		}
		return nil, core.ParseError(fmt.Errorf("couldn't parse JSON: %w", err))
	}
	return v, nil
}

// recordingReader is the reader that the decoder reads from. It reads from
// another one and remembers its first error other than io.EOF, to tell an error
// of the reader from an error of the decoder.
type recordingReader struct {
	r   io.Reader
	err error
}

func newRecordingReader(r io.Reader) *recordingReader {
	return &recordingReader{r: r}
}

func (r *recordingReader) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	if err != nil && err != io.EOF && r.err == nil {
		r.err = err
	}
	return n, err
}

// Err returns the first error other than io.EOF that the reader returned.
func (r *recordingReader) Err() error {
	return r.err
}

type jsonParser struct {
	dec *json.Decoder
	tok json.Token
}

// expectEnd returns an error unless the input has nothing but white space left.
func (p *jsonParser) expectEnd() error {
	_, err := p.dec.Token()
	if err == io.EOF {
		return nil
	}
	if err == nil {
		return errors.New("unexpected text after the JSON value")
	}
	return err
}

func (p *jsonParser) parseValue() (vm.Value, error) {
	t, err := p.dec.Token()
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, nil
	}
	switch t := t.(type) {
	case json.Delim:
		if t == '[' {
			a := vm.NewList()
			for p.dec.More() {
				v, err := p.parseValue()
				if err != nil {
					return nil, err
				}
				a.Add(v)
			}
			_, err := p.dec.Token()
			if err != nil {
				return nil, err
			}
			return a, nil
		} else {
			o := vm.NewMap()
			for p.dec.More() {
				k, err := p.parseValue()
				if err != nil {
					return nil, err
				}
				v, err := p.parseValue()
				if err != nil {
					return nil, err
				}
				o.Put(k, v)
			}
			_, err := p.dec.Token()
			if err != nil {
				return nil, err
			}
			return o, nil
		}

	case bool:
		return vm.NewBool(t), nil

	case json.Number:
		i, err := t.Int64()
		if err == nil {
			return vm.NewInt(i), nil
		}
		f, err := t.Float64()
		if err == nil {
			return vm.NewFloat(f), nil
		}
		return nil, err

	case string:
		return vm.NewString(t), nil

	default:
		return nil, fmt.Errorf("unexpected token %q", t)
	}
}

// ToJSON returns the JSON of v. A value that has no JSON form of its own is
// written as the string of its text, which m gives.
func ToJSON(m *vm.VM, v vm.Value, prefix, indent string) ([]byte, error) {
	marshaler := newJSONMarshaler(m)
	err := marshaler.marshal(v)
	// The failure to get the text of a value is returned as it is, without the
	// path to the value that the errors of marshal have.
	if marshaler.textErr != nil {
		return nil, marshaler.textErr
	}
	if err != nil {
		return nil, err
	}

	jsonBytes := marshaler.buf.Bytes()

	if indent != "" {
		buf := bytes.Buffer{}
		err = json.Indent(&buf, jsonBytes, prefix, indent)
		if err != nil {
			return nil, err
		}
		jsonBytes = buf.Bytes()
	}

	return jsonBytes, nil
}

// errContainsItself is the error of a list or a map that contains itself,
// directly or through others: it has no JSON form.
var errContainsItself = errors.New("json: cannot encode a value that contains itself")

type jsonMarshaler struct {
	vm  *vm.VM
	buf bytes.Buffer

	// textErr is the error that getting the text of a value failed with.
	textErr error

	// onPath holds the lists and maps that are being written: the ones on the path
	// from the value that ToJSON was given to the one that marshal is writing. A
	// list or a map leaves it when it is written, so one that appears twice without
	// containing itself is written in full both times.
	onPath map[vm.Value]bool
}

func newJSONMarshaler(m *vm.VM) *jsonMarshaler {
	return &jsonMarshaler{vm: m, onPath: make(map[vm.Value]bool)}
}

// enter marks c, a list or a map that marshal is about to write, as being
// written. If c is being written already, it is inside itself: enter returns
// false and marshal must not write c. Otherwise marshal calls leave when it is
// done with c.
func (m *jsonMarshaler) enter(c vm.Value) bool {
	if m.onPath[c] {
		return false
	}
	m.onPath[c] = true
	return true
}

// leave unmarks c, which enter marked.
func (m *jsonMarshaler) leave(c vm.Value) {
	delete(m.onPath, c)
}

func (m *jsonMarshaler) marshal(v vm.Value) error {
	if v == nil {
		m.buf.WriteString("null")
		return nil
	}

	switch v := v.(type) {
	case vm.Int:
		b, err := json.Marshal(v.Int64())
		if err != nil {
			return err
		}
		m.buf.Write(b)
	case vm.Float:
		b, err := json.Marshal(v.Float64())
		if err != nil {
			return err
		}
		m.buf.Write(b)
	case vm.Bool:
		b, err := json.Marshal(v.Bool())
		if err != nil {
			return err
		}
		m.buf.Write(b)

	case *vm.List:
		if !m.enter(v) {
			return errContainsItself
		}
		defer m.leave(v)
		m.buf.WriteByte('[')
		for i := 0; i < v.Len(); i++ {
			if i != 0 {
				m.buf.WriteByte(',')
			}
			err := m.marshal(v.Get(i))
			if err != nil {
				return fmt.Errorf("while marshaling array: %w", err)
			}
		}
		m.buf.WriteByte(']')

	case *vm.Map:
		if !m.enter(v) {
			return errContainsItself
		}
		defer m.leave(v)
		m.buf.WriteByte('{')
		var err error
		var i int
		// Getting the text of a value can delete the entry that is being written,
		// and ForEach cannot go on from an entry that was deleted.
		v.Clone().ForEach(func(k, v vm.Value) bool {
			if i != 0 {
				m.buf.WriteByte(',')
			}
			i++
			// The names of a JSON object are strings, and marshal writes a key of
			// another type as it writes a value, which may not be one.
			_, ok := k.(vm.String)
			if !ok {
				err = fmt.Errorf("json: map key must be Str, got %v", vm.TypeName(k))
				return false
			}
			err = m.marshal(k)
			if err != nil {
				err = fmt.Errorf("while marshaling key: %w", err)
				return false
			}
			m.buf.WriteByte(':')
			err = m.marshal(v)
			if err != nil {
				err = fmt.Errorf(
					"while marshaling value for key %q: %w",
					k, err)
				return false
			}
			return true
		})
		if err != nil {
			return fmt.Errorf("while marshaling object: %w", err)
		}
		m.buf.WriteByte('}')

	default:
		text, err := m.vm.ToText(v)
		if err != nil {
			m.textErr = err
			return err
		}
		b, err := json.Marshal(text)
		if err != nil {
			return err
		}
		m.buf.Write(b)
	}

	return nil
}
