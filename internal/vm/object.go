package vm

import (
	"strconv"
	"strings"
)

type mapNode struct {
	next, prev *mapNode
	key        Value
	value      Value
}

func newMapNodeList() *mapNode {
	l := &mapNode{}
	l.prev = l
	l.next = l
	return l
}

func (n *mapNode) InsertAfter(o *mapNode) {
	n.prev = o
	n.next = o.next
	o.next.prev = n
	o.next = n
}

func (n *mapNode) Remove() {
	n.prev.next = n.next
	n.next.prev = n.prev
	n.next = nil
	n.prev = nil
}

type Map struct {
	data map[Value]*mapNode
	list *mapNode
}

var _ Iterable = (*Map)(nil)

func NewMap() *Map {
	return NewMapWithCapacity(0)
}

func NewMapWithCapacity(c int) *Map {
	return &Map{
		data: make(map[Value]*mapNode, c),
		list: newMapNodeList(),
	}
}

func (o *Map) Type() *Type { return MapType }

func (o *Map) Len() int {
	return len(o.data)
}

func (o *Map) Has(k Value) bool {
	_, ok := o.data[k]
	return ok
}

func (o *Map) Get(k Value) (Value, bool) {
	n, ok := o.data[k]
	if !ok {
		return nil, false
	}
	return n.value, true
}

func (o *Map) Put(k, v Value) {
	n := o.data[k]
	if n == nil {
		n = &mapNode{key: k}
		n.InsertAfter(o.list.prev)
		o.data[k] = n
	}
	n.value = v
}

func (o *Map) Clone() *Map {
	r := NewMapWithCapacity(o.Len())
	o.ForEach(func(k, v Value) bool {
		r.Put(k, v)
		return true
	})
	return r
}

func (o *Map) Index(k Value) (Value, bool, error) {
	n, ok := o.data[k]
	if !ok {
		return nil, false, nil
	}
	return n.value, true, nil
}

func (o *Map) SetIndex(k, value Value) error {
	o.Put(k, value)
	return nil
}

func (o *Map) GetFirst() (key Value, val Value) {
	if len(o.data) == 0 {
		return nil, nil
	}
	return o.list.next.key, o.list.next.value
}

func (o *Map) GetNext(key Value) (nextKey Value, nextVal Value, ok bool) {
	node := o.data[key]
	if node == nil || node.next == o.list {
		return nil, nil, false
	}
	return node.next.key, node.next.value, true
}

func (o *Map) Delete(key Value) {
	node := o.data[key]
	if node == nil {
		return
	}
	node.Remove()
	delete(o.data, key)
}

func (o *Map) ForEach(f func(k, v Value) bool) {
	for n := o.list.next; n != o.list; n = n.next {
		if !f(n.key, n.value) {
			return
		}
	}
}

func (o *Map) String() string {
	return formatMap(o)
}

func (o *Map) MakeIterator() Iterator {
	key, _ := o.GetFirst()

	i := &mapIter{
		obj: o,
		key: key,
	}

	return NewIterator(i.Next, nil, 2)
}

type mapFormatter struct {
	// visited holds the lists and maps that are being formatted: the ones on the
	// path from the value that formatMap was given to the one that format is
	// writing. A list or a map leaves it when it is written, so one that appears
	// twice without containing itself is written in full both times.
	visited map[Value]bool
	w       *strings.Builder

	// text returns the text of a value that is not a list or a map.
	text func(v Value) (string, error)

	// runsCode says that text can run code of the program, which can change a map
	// while it is being written.
	runsCode bool

	// err is the first error of text, which is not called again after it.
	err error
}

func newMapFormatter(
	text func(v Value) (string, error),
	runsCode bool,
) *mapFormatter {
	return &mapFormatter{
		visited:  make(map[Value]bool),
		w:        &strings.Builder{},
		text:     text,
		runsCode: runsCode,
	}
}

// formatMap returns the String of v, a list or a map.
func formatMap(v Value) string {
	of := newMapFormatter(plainText, false)
	of.format(v)
	return of.w.String()
}

// formatText is the Str of the lists and the maps: the text of each element is
// the one that ToText gives.
func formatText(m *VM, v Value) (string, error) {
	of := newMapFormatter(m.ToText, true)
	of.format(v)
	if of.err != nil {
		return "", of.err
	}
	return of.w.String(), nil
}

func plainText(v Value) (string, error) {
	return ToString(v), nil
}

func (of *mapFormatter) format(v Value) {
	switch v := v.(type) {
	case String:
		// TODO: escape special characters.
		of.str(`"` + v.String() + `"`)
	case Int:
		of.str(strconv.FormatInt(v.Int64(), 10))
	case Float:
		of.str(strconv.FormatFloat(v.Float64(), 'g', -1, 64))
	case Bool:
		if v.Bool() {
			of.str("true")
		} else {
			of.str("false")
		}
	case *Map:
		if !of.enter(v) {
			return
		}
		defer of.leave(v)
		of.str("{")
		first := true
		entries := v
		if of.runsCode {
			// ForEach cannot go on from an entry that was deleted.
			entries = v.Clone()
		}
		entries.ForEach(func(k, v Value) bool {
			if !first {
				of.str(", ")
			} else {
				first = false
			}
			if ks, ok := k.(String); ok {
				of.str(ks.String())
			} else {
				of.str("[")
				of.format(k)
				of.str("]")
			}
			of.str(": ")
			of.format(v)
			return of.err == nil
		})
		of.str("}")
	case *List:
		if !of.enter(v) {
			return
		}
		defer of.leave(v)
		of.str("[")
		first := true
		for i := 0; i < v.Len() && of.err == nil; i++ {
			if !first {
				of.str(" ")
			} else {
				first = false
			}
			// A list writes a string bare, and format quotes it, so format writes
			// only a list or a map. It cannot leave those to text: the text of one
			// comes from a formatter that does not know the lists and maps that of
			// is writing, and would not see a cycle through them.
			switch e := v.Get(i).(type) {
			case *List, *Map:
				of.format(e)
			default:
				of.element(e)
			}
		}
		of.str("]")

	default:
		of.element(v)
	}
}

// element writes the text of v, which is not a list or a map.
func (of *mapFormatter) element(v Value) {
	if of.err != nil {
		return
	}
	s, err := of.text(v)
	if err != nil {
		of.err = err
		return
	}
	of.str(s)
}

// enter marks c, a list or a map that format is about to write, as being
// written. If c is being written already, it is inside itself: enter writes
// <cycle> in its place and returns false, and format must not write c. Otherwise
// format calls leave when it is done with c.
func (of *mapFormatter) enter(c Value) bool {
	if of.visited[c] {
		of.str("<cycle>")
		return false
	}
	of.visited[c] = true
	return true
}

// leave unmarks c, which enter marked.
func (of *mapFormatter) leave(c Value) {
	delete(of.visited, c)
}

func (of *mapFormatter) str(s string) {
	of.w.WriteString(s)
}

type mapIter struct {
	obj *Map
	key Value
	end bool
}

func (i *mapIter) Next(m *VM, args []Value, nRet int) ([]Value, error) {
	if i.end {
		return nil, nil
	}

	key := i.key

	val, ok, err := i.obj.Index(key)
	if err != nil {
		return nil, err
	}
	if !ok {
		i.end = true
		return nil, nil
	}

	i.key, _, ok = i.obj.GetNext(key)
	if !ok {
		i.end = true
	}

	return []Value{key, val}, nil
}
