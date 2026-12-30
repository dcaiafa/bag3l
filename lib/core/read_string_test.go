package core_test

import (
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
)

// closeRecorder is a vm.Reader that records whether it was closed.
type closeRecorder struct {
	io.Reader
	Closed bool
}

func newCloseRecorder(data string) *closeRecorder {
	return &closeRecorder{Reader: strings.NewReader(data)}
}

func (r *closeRecorder) String() string    { return "<reader>" }
func (r *closeRecorder) Type() *vm.Type    { return vm.ReaderType }
func (r *closeRecorder) Traits() vm.Traits { return vm.TraitNone }

func (r *closeRecorder) Close() error {
	r.Closed = true
	return nil
}

func TestReadStringNegativeCount(t *testing.T) {
	for _, count := range []int64{-1, -2} {
		t.Run(fmt.Sprintf("count=%d", count), func(t *testing.T) {
			r := newCloseRecorder("hello world")
			s, err := core.ReadString(r, count)
			require.NoError(t, err)
			require.Equal(t, "hello world", s)
			require.True(t, r.Closed)
		})
	}
}

func TestReadStringCount(t *testing.T) {
	tests := []struct {
		name  string
		data  string
		count int64
		want  string
	}{
		{name: "less than available", data: "hello world", count: 5, want: "hello"},
		{name: "more than available", data: "hello", count: 10, want: "hello"},
		{name: "zero", data: "hello", count: 0, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newCloseRecorder(tt.data)
			s, err := core.ReadString(r, tt.count)
			require.NoError(t, err)
			require.Equal(t, tt.want, s)
			require.False(t, r.Closed)
		})
	}
}
