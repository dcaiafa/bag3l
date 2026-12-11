package core_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/dcaiafa/bag3l/lib/core"
)

// failingCloser is a reader whose Close fails with err.
type failingCloser struct {
	*strings.Reader
	err error
}

func (c failingCloser) Close() error { return c.err }

func TestCloseReader(t *testing.T) {
	t.Run("not_a_closer", func(t *testing.T) {
		require.NoError(t, core.CloseReader(strings.NewReader("abc")))
	})

	t.Run("close_error_is_returned", func(t *testing.T) {
		errClose := errors.New("close failed")
		err := core.CloseReader(failingCloser{Reader: strings.NewReader("abc"), err: errClose})
		require.Same(t, errClose, err)
	})

	// A file that is closed already: the second close of an *os.File fails with
	// os.ErrClosed, which is not an error of the native that closes it again.
	t.Run("closed_already", func(t *testing.T) {
		f, err := os.Create(filepath.Join(t.TempDir(), "f.txt"))
		require.NoError(t, err)
		require.NoError(t, core.CloseReader(f))
		require.ErrorIs(t, f.Close(), os.ErrClosed)
		require.NoError(t, core.CloseReader(f))
	})
}
