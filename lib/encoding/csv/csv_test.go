package csv_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestCsvDecode(t *testing.T) {
	btesting.RunSubO(t, "basic", `
		var data = buf.Buffer()
		"a,b,c\n1,2,3\n" | data
		for row in data | csv.decode {
			print(row)
		}
	`, `
[a b c]
[1 2 3]
`)

	btesting.RunSubO(t, "columns", `
		var data = buf.Buffer()
		"a,b,c\n1,2,3\n" | data
		for row in data | csv.decode({columns: [0, 2]}) {
			print(row)
		}
	`, `
[a c]
[1 3]
`)
}

// Malformed input, and a record without a requested column, are an error.Parse,
// with the message that they had. The options that are wrong are not: they are
// mistakes of the caller. An error that the reader returns is not reclassified: the
// program catches the type of the error that the generator behind a stream()
// threw.
func TestCsvDecodeErrors(t *testing.T) {
	btesting.RunSubO(t, "malformed", `
		var data = buf.Buffer()
		"a,b\n1,2,3\n" | data
		try {
			for row in data | csv.decode {
			}
		} catch e is error.Parse {
			print(e.message)
		}
	`, `record on line 2: wrong number of fields`)

	btesting.RunSubO(t, "missing_column", `
		var data = buf.Buffer()
		"a,b\n1,2\n" | data
		try {
			for row in data | csv.decode({columns: [5]}) {
			}
		} catch e is error.Parse {
			print(e.message)
		}
	`, `column 5 requested, but csv record has 2 columns`)

	// A column that the options name wrongly is a mistake of the caller: a fault,
	// which no clause catches.
	btesting.RunSubFault(t, "negative_column_is_not_parse_error", `
		var data = buf.Buffer()
		"a,b\n1,2\n" | data
		try {
			for row in data | csv.decode({columns: [-1]}) {
			}
		} catch e is error.Parse {
			print("parse error")
		} catch e {
			print(e.message)
		}
	`, `column -1 requested, but csv record has 2 columns`)

	btesting.RunSubFault(t, "columns_not_integers_is_not_parse_error", `
		var data = buf.Buffer()
		"a,b\n" | data
		try {
			csv.decode(data, {columns: ["x"]})
		} catch e is error.Parse {
			print("parse error")
		} catch e {
			print(e.message)
		}
	`, `columns must contain integers`)

	btesting.RunSubO(t, "reader_error", `
		var MyError = error.new("my error")
		func gen() {
			yield "a,b\n"
			throw MyError("boom")
		}
		try {
			for row in csv.decode(stream(gen())) {
				print(row)
			}
		} catch e is error.Parse {
			print("parse error")
		} catch e is MyError {
			print(e.message)
		}
	`, `
[a b]
my error: boom
`)
}

func TestCsvEncode(t *testing.T) {
	btesting.RunSubO(t, "basic", `
		var data = buf.Buffer()
		[["a", "b", "c"], ["1", "2", "3"]] | csv.encode(data)
		print(data)
	`, `
a,b,c
1,2,3
`)

	btesting.RunSubO(t, "nil_out", `
		[["a", "b"], ["1", "2"]] | csv.encode(nil)
	`, `
a,b
1,2
`)

	btesting.RunSubO(t, "nil_field", `
		var data = buf.Buffer()
		[["a", nil, "c"], [nil, 2, nil]] | csv.encode(data)
		print(data)
	`, `
a,,c
,2,
`)
}
