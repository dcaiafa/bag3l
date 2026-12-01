package tests

import (
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/dcaiafa/bag3l/internal/vm"
	libio "github.com/dcaiafa/bag3l/lib/io"
	"github.com/stretchr/testify/require"
)

func TestInterrupt(t *testing.T) {
	code := `
		func stuff() {
			try {
				while true {
				}
			} catch e {
				print(e.message)
			}
		}
		stuff()
		stuff()
		while true {
		}
`
	prog, err := compile(code)
	require.NoError(t, err)

	outBuilder := &strings.Builder{}

	vm := vm.NewVM(prog)
	libio.SetStdout(vm, outBuilder)

	go func() {
		time.Sleep(100 * time.Millisecond)
		vm.SignalError(errors.New("INT1"))
		time.Sleep(100 * time.Millisecond)
		vm.SignalError(errors.New("INT2"))
		time.Sleep(100 * time.Millisecond)
		vm.SignalError(io.EOF)
	}()

	err = vm.Run(nil)
	if err == nil || !errors.Is(err, io.EOF) {
		t.Fatalf("expected io.EOF, returned %v", err)
	}

	output := strings.Trim(outBuilder.String(), "\r\n\t ")

	expected := `
INT1
INT2
`
	expected = strings.Trim(output, "\r\n\t ")
	require.Equal(t, expected, output)
}
