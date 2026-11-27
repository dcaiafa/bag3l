package fiber

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// The VM reports a fiber's id as the id of its coroutine, and the debugger uses
// it as the thread id, so ids must be positive, unique and assigned in order.
func TestFiberID(t *testing.T) {
	s := NewScheduler()

	var ids []uint32
	for range 5 {
		ids = append(ids, s.NewFiber(func() {}).ID())
	}
	require.Equal(t, []uint32{1, 2, 3, 4, 5}, ids)

	// Another scheduler numbers its own fibers.
	require.Equal(t, uint32(1), NewScheduler().NewFiber(func() {}).ID())
}
