package csv

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
	libio "github.com/dcaiafa/bag3l/lib/io"
)

//go:generate go run ../../../internal/stub/stubgen csv.stubgen

func decode0(m *vm.VM, input vm.Reader, opts *DecodeOptions) (vm.Iterator, error) {
	var columns []int
	if opts != nil && opts.Columns != nil {
		columns = make([]int, opts.Columns.Len())
		for i := 0; i < opts.Columns.Len(); i++ {
			intVal, ok := opts.Columns.Get(i).(vm.Int)
			if !ok {
				return nil, fmt.Errorf("columns must contain integers")
			}
			columns[i] = int(intVal.Int64())
		}
	}

	i := &csvIter{
		origReader: input,
		csvReader:  csv.NewReader(input),
		columns:    columns,
	}
	i.csvReader.ReuseRecord = true

	return vm.NewIterator(i.next, i.close, 1), nil
}

// classifyReadError classifies err, an error that csv.Reader.Read returned (and
// not io.EOF): a *csv.ParseError is an error.Parse, and any other error is one of
// the reader that csv.Reader reads from, which is returned as it is.
func classifyReadError(err error) error {
	var parseErr *csv.ParseError
	if errors.As(err, &parseErr) {
		return core.ParseError(err)
	}
	return err
}

type csvIter struct {
	origReader io.Reader
	csvReader  *csv.Reader
	columns    []int
}

func (i *csvIter) next(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	record, err := i.csvReader.Read()
	if err != nil {
		// The VM closes the iterator after next returns no values or an error,
		// and reports the error of the close when next returned no error, or a
		// fault of the close in place of an error with a type (vm.CleanupError).
		// Closing the reader here too would close it twice.
		if err == io.EOF {
			return nil, nil
		}
		return nil, classifyReadError(err)
	}

	var res []vm.Value
	if i.columns != nil {
		res = make([]vm.Value, len(i.columns))
		for j, col := range i.columns {
			if col < 0 || col >= len(record) {
				err := fmt.Errorf(
					"column %v requested, but csv record has %v columns",
					col, len(record))
				if col < 0 {
					// No record has a negative column: it is a mistake in the
					// options, not a property of the input.
					return nil, err
				}
				return nil, core.ParseError(err)
			}
			res[j] = vm.NewString(record[col])
		}
	} else {
		res = make([]vm.Value, len(record))
		for j, entry := range record {
			res[j] = vm.NewString(entry)
		}
	}

	return []vm.Value{vm.NewListWithSlice(res)}, nil
}

func (i *csvIter) close(m *vm.VM) error {
	return core.CloseReader(i.origReader)
}

func encode0(m *vm.VM, iter vm.Iterator, out vm.Writer) (err error) {
	defer core.CloseIter(m, iter, &err)

	var w io.Writer
	if out == nil {
		w = libio.Stdout(m)
	} else {
		w = out
	}

	var records []string
	csvOut := csv.NewWriter(w)

	for {
		vals, err := m.IterNext(iter, 1)
		if err != nil {
			return err
		}
		if vals == nil {
			break
		}

		recordValues, ok := vals[0].(*vm.List)
		if !ok {
			return fmt.Errorf(
				"iterator must return lists, but returned %v",
				vm.TypeName(vals[0]))
		}

		if records == nil {
			records = make([]string, recordValues.Len())
		} else if len(records) != recordValues.Len() {
			return fmt.Errorf("all csv rows must have the same number of records")
		}

		// Getting the text of a field can change the row, so its fields are all
		// read first.
		fields := make([]vm.Value, recordValues.Len())
		for j := range fields {
			fields[j] = recordValues.Get(j)
		}

		for j, field := range fields {
			if field == nil {
				// A missing value is an empty field, as a spreadsheet writes it.
				records[j] = ""
				continue
			}
			records[j], err = m.ToText(field)
			if err != nil {
				return err
			}
		}

		err = csvOut.Write(records)
		if err != nil {
			return err
		}
	}

	csvOut.Flush()

	return csvOut.Error()
}
