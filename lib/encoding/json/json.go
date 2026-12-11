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
		closeErr := core.CloseReader(input)
		if err == nil {
			err = closeErr
		}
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

	jsonBytes, err := ToJSON(v, prefix, indent)
	if err != nil {
		return "", err
	}

	return string(jsonBytes), nil
}

func pretty0(m *vm.VM, v vm.Value) (string, error) {
	jsonBytes, err := ToJSON(v, "", "  ")
	if err != nil {
		return "", err
	}
	return string(jsonBytes), nil
}

func ParseJSON(r io.Reader) (vm.Value, error) {
	parser := &jsonParser{
		dec: json.NewDecoder(r),
	}
	parser.dec.UseNumber()
	v, err := parser.parseValue()
	if err != nil {
		return nil, fmt.Errorf("couldn't parse JSON: %w", err)
	}
	return v, nil
}

type jsonParser struct {
	dec *json.Decoder
	tok json.Token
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

func ToJSON(v vm.Value, prefix, indent string) ([]byte, error) {
	marshaler := newJSONMarshaler()
	err := marshaler.marshal(v)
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
	buf bytes.Buffer

	// onPath holds the lists and maps that are being written: the ones on the path
	// from the value that ToJSON was given to the one that marshal is writing. A
	// list or a map leaves it when it is written, so one that appears twice without
	// containing itself is written in full both times.
	onPath map[vm.Value]bool
}

func newJSONMarshaler() *jsonMarshaler {
	return &jsonMarshaler{onPath: make(map[vm.Value]bool)}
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
		v.ForEach(func(k, v vm.Value) bool {
			if i != 0 {
				m.buf.WriteByte(',')
			}
			i++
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
		b, err := json.Marshal(v.String())
		if err != nil {
			return err
		}
		m.buf.Write(b)
	}

	return nil
}
