package vm_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

func testList(vs ...vm.Value) *vm.List {
	return vm.NewListWithSlice(vs)
}

func testMap(k string, v vm.Value) *vm.Map {
	m := vm.NewMap()
	m.Put(vm.NewString(k), v)
	return m
}

// A list or a map that contains itself, directly or through others, has a String
// that returns: it writes <cycle> where it comes back to a list or a map that it
// is writing.
func TestCollectionStringOfCycles(t *testing.T) {
	// The list is in itself twice: finding the first does not end the second.
	xs := testList(nil, vm.NewInt(1), nil)
	xs.Put(0, xs)
	xs.Put(2, xs)
	require.Equal(t, "[<cycle> 1 <cycle>]", xs.String())

	m := vm.NewMap()
	m.Put(vm.NewString("self"), m)
	require.Equal(t, "{self: <cycle>}", m.String())

	// A list and a map that contain each other, written from either one.
	l := testList(nil)
	lm := testMap("l", l)
	l.Put(0, lm)
	require.Equal(t, "[{l: <cycle>}]", l.String())
	require.Equal(t, "{l: [<cycle>]}", lm.String())

	// A list that contains itself and is written twice is written the same way
	// both times: the second time is not a cycle of the whole list.
	inner := testList(nil)
	inner.Put(0, inner)
	require.Equal(t, "[[<cycle>] {k: [<cycle>]}]", testList(inner, testMap("k", inner)).String())
}

// A list or a map that is written twice and does not contain itself is written in
// full both times.
func TestCollectionStringOfSharedValues(t *testing.T) {
	m := testMap("a", vm.NewInt(1))
	l := testList(vm.NewString("p"))

	mm := testMap("x", m)
	mm.Put(vm.NewString("y"), m)
	require.Equal(t, `{x: {a: 1}, y: {a: 1}}`, mm.String())
	require.Equal(t, `[{a: 1} {a: 1}]`, testList(m, m).String())

	ml := testMap("x", l)
	ml.Put(vm.NewString("y"), l)
	require.Equal(t, `{x: [p], y: [p]}`, ml.String())
	require.Equal(t, `[[p] [p]]`, testList(l, l).String())

	// A list passes the formatter on to the maps in it.
	mlm := testMap("x", testList(m))
	mlm.Put(vm.NewString("y"), testList(m))
	require.Equal(t, `{x: [{a: 1}], y: [{a: 1}]}`, mlm.String())
}

// What a list and a map write when nothing is cyclic: a list writes a string
// bare and a map quotes it, also for the lists and maps inside them.
func TestCollectionStringOfNestedValues(t *testing.T) {
	inner := testList(vm.NewString("b"), vm.NewString("c"))
	m := testMap("k", vm.NewString("v"))
	m.Put(vm.NewString("l"), inner)

	xs := testList(vm.NewInt(1), vm.NewString("a"), nil, vm.NewBool(true), inner, m)
	require.Equal(t, `[1 a <nil> true [b c] {k: "v", l: [b c]}]`, xs.String())
	require.Equal(t, `{k: "v", l: [b c]}`, m.String())
}
