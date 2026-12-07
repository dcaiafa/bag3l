package crypto_test

import (
	"io"
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/vm"
	libio "github.com/dcaiafa/bag3l/lib/io"
	"github.com/stretchr/testify/require"
)

// TestGenerateSecret covers the size and the charset of crypto.generate_secret.
// A negative size made make panic, and a charset shorter than the 62 characters
// of the default one was indexed out of range: both ended the process (issue
// #73). The secret is random, so what is checked is its length and which
// characters it has.
func TestGenerateSecret(t *testing.T) {
	// 0 is the smallest size that is not an error.
	btesting.RunSubO(t, "zero", `
		print(crypto.generate_secret(0) == "",
			crypto.generate_secret(0, "0123456789") == "")
	`, `true true`)

	// Trimming the characters of the charset from both ends leaves nothing only
	// if every character of the secret is one of them.
	btesting.RunSubO(t, "short_charset", `
		var s = crypto.generate_secret(64, "0123456789")
		print(len(s), str.trim(s, "0123456789") == "")
	`, `64 true`)

	// The index is taken modulo the length of the charset, so a long charset is
	// used past its 62nd character. This one has 62 'a' and then 194 'b' (256
	// characters, the longest allowed): a 'b' can only come from a position
	// past the 62nd, and any random byte of 62 or more makes one. A secret of
	// 1000 characters with none has a chance of about 10^-616.
	btesting.RunSubO(t, "long_charset", `
		var charset = str.repeat("a", 62) + str.repeat("b", 194)
		var s = crypto.generate_secret(1000, charset)
		print(len(s), str.contains(s, "b"))
	`, `1000 true`)

	runErr := func(t *testing.T, src string) error {
		t.Helper()
		m := vm.NewVM(btesting.CompileSource(t, src))
		libio.SetStdout(m, io.Discard)
		return m.Run(nil)
	}

	// The error has no sentinel: it is checked by its text. It is a runtime
	// error, so a try does not catch it: the program ends with it.
	t.Run("negative", func(t *testing.T) {
		err := runErr(t, `
			try {
				crypto.generate_secret(-1)
			} catch e {
				print("caught")
			}
		`)
		require.ErrorContains(t, err,
			"crypto.generate_secret: size cannot be negative: -1")
	})
}
