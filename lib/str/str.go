package str

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
	"github.com/dcaiafa/bag3l/lib/global"
)

//go:generate go run ../../internal/stub/stubgen str.stubgen

func find0(m *vm.VM, s string, substr string) (vm.Value, error) {
	idx := strings.Index(s, substr)
	if idx == -1 {
		return nil, nil
	}
	return vm.NewInt(int64(idx)), nil
}

func find_last0(m *vm.VM, s string, substr string) (vm.Value, error) {
	idx := strings.LastIndex(s, substr)
	if idx == -1 {
		return nil, nil
	}
	return vm.NewInt(int64(idx)), nil
}

func match_first0(m *vm.VM, s string, regex *vm.Regex) (vm.Value, error) {
	matches := regex.FindStringSubmatch(s)
	if matches == nil {
		return nil, nil
	}

	res := vm.NewListWithSlice(make([]vm.Value, 0, len(matches)))
	for _, match := range matches {
		res.Add(vm.NewString(match))
	}

	return res, nil
}

func match_all0(m *vm.VM, s string, regex *vm.Regex) (vm.Value, error) {
	matches := regex.FindAllStringSubmatch(s, -1)
	if matches == nil {
		return nil, nil
	}

	res := vm.NewListWithSlice(make([]vm.Value, 0, len(matches)))
	for _, match := range matches {
		subs := vm.NewListWithSlice(make([]vm.Value, 0, len(match)))
		for _, submatch := range match {
			subs.Add(vm.NewString(submatch))
		}
		res.Add(subs)
	}

	return res, nil
}

func replace0(m *vm.VM, s string, old string, rep string, n int64) (string, error) {
	return strings.Replace(s, old, rep, int(n)), nil
}

func replace1(m *vm.VM, s string, old *vm.Regex, rep string) (string, error) {
	return old.ReplaceAllString(s, rep), nil
}

func replace2(m *vm.VM, s string, old *vm.Regex, rep vm.Callable) (string, error) {
	// The matches are replaced by hand, instead of with ReplaceAllStringFunc,
	// because that has no way to stop calling rep after it fails.
	matches := old.FindAllStringIndex(s, -1)
	var sb strings.Builder
	last := 0
	for _, match := range matches {
		v, err := m.Call(rep, []vm.Value{vm.NewString(s[match[0]:match[1]])}, 1)
		if err != nil {
			return "", err
		}
		resStr, ok := v[0].(vm.String)
		if !ok {
			return "", fmt.Errorf(
				"replace function must return string; returned %q instead",
				vm.TypeName(v[0]))
		}
		sb.WriteString(s[last:match[0]])
		sb.WriteString(resStr.String())
		last = match[1]
	}
	sb.WriteString(s[last:])
	return sb.String(), nil
}

func split0(m *vm.VM, s string, sep string, n int64) (vm.Value, error) {
	parts := strings.SplitN(s, sep, int(n))
	partList := vm.NewListWithSlice(make([]vm.Value, 0, len(parts)))
	for _, part := range parts {
		partList.Add(vm.NewString(part))
	}
	return partList, nil
}

func split1(m *vm.VM, s string, sep *vm.Regex, n int64) (vm.Value, error) {
	parts := sep.Split(s, int(n))
	partList := vm.NewListWithSlice(make([]vm.Value, 0, len(parts)))
	for _, part := range parts {
		partList.Add(vm.NewString(part))
	}
	return partList, nil
}

func trim_space0(m *vm.VM, s string) (string, error) {
	return strings.TrimSpace(s), nil
}

func trim_prefix0(m *vm.VM, s string, prefix string) (string, error) {
	return strings.TrimPrefix(s, prefix), nil
}

func trim_suffix0(m *vm.VM, s string, prefix string) (string, error) {
	return strings.TrimSuffix(s, prefix), nil
}

func to_upper0(m *vm.VM, s string) (string, error) {
	return strings.ToUpper(s), nil
}

func to_lower0(m *vm.VM, s string) (string, error) {
	return strings.ToLower(s), nil
}

func has_prefix0(m *vm.VM, s string, prefix string) (bool, error) {
	return strings.HasPrefix(s, prefix), nil
}

func has_suffix0(m *vm.VM, s string, suffix string) (bool, error) {
	return strings.HasSuffix(s, suffix), nil
}

func contains0(m *vm.VM, s string, substr string) (bool, error) {
	return strings.Contains(s, substr), nil
}

func contains_any0(m *vm.VM, s string, chars string) (bool, error) {
	return strings.ContainsAny(s, chars), nil
}

func count0(m *vm.VM, s string, substr string) (int64, error) {
	return int64(strings.Count(s, substr)), nil
}

func equal_fold0(m *vm.VM, s string, t string) (bool, error) {
	return strings.EqualFold(s, t), nil
}

func cut0(m *vm.VM, s string, sep string) (string, string, bool, error) {
	before, after, found := strings.Cut(s, sep)
	return before, after, found, nil
}

func trim0(m *vm.VM, s string, cutset string) (string, error) {
	return strings.Trim(s, cutset), nil
}

func trim_left0(m *vm.VM, s string, cutset string) (string, error) {
	return strings.TrimLeft(s, cutset), nil
}

func trim_right0(m *vm.VM, s string, cutset string) (string, error) {
	return strings.TrimRight(s, cutset), nil
}

func to_title0(m *vm.VM, s string) (string, error) {
	return strings.ToTitle(s), nil
}

func fields0(m *vm.VM, s string) (vm.Value, error) {
	fields := strings.Fields(s)
	fieldList := make([]vm.Value, len(fields))
	for i, field := range fields {
		fieldList[i] = vm.NewString(field)
	}
	return vm.NewListWithSlice(fieldList), nil
}

// repeat0 returns s repeated n times. strings.Repeat panics on a negative count
// and on a result that is longer than an int can count, so repeat0 returns
// them as errors instead. They are wrong arguments, like the ones that a stub
// rejects: plain errors, so faults, and a try does not catch them.
func repeat0(m *vm.VM, s string, n int64) (string, error) {
	if n < 0 {
		return "", fmt.Errorf("str.repeat: count cannot be negative: %d", n)
	}

	// An empty string stays empty, whatever the count. It also keeps the
	// division below from dividing by zero.
	if s == "" {
		return "", nil
	}

	// len(s)*n overflows when n > math.MaxInt/len(s). Otherwise n fits in an
	// int.
	if n > math.MaxInt/int64(len(s)) {
		return "", fmt.Errorf("str.repeat: count %d is too large for a string of %d bytes",
			n, len(s))
	}

	return strings.Repeat(s, int(n)), nil
}

func into0(m *vm.VM, v vm.Value) (string, error) {
	return global.Str0(m, v)
}

func join0(m *vm.VM, iter vm.Iterator, sep string) (_ string, err error) {
	defer core.CloseIter(m, iter, &err)

	var elems []string
	for {
		v, err := m.IterNext(iter, 1)
		if err != nil {
			return "", err
		}
		if v == nil {
			break
		}
		text, err := into0(m, v[0])
		if err != nil {
			return "", err
		}
		elems = append(elems, text)
	}

	return strings.Join(elems, sep), nil
}

type linesIter struct {
	input   io.Reader
	scanner *bufio.Scanner
}

func lines0(m *vm.VM, input vm.Reader, options *LinesOptions) (vm.Iterator, error) {
	l := &linesIter{
		input:   input,
		scanner: bufio.NewScanner(input),
	}

	if options != nil && options.Max_line_size != 0 {
		l.scanner.Buffer(nil, int(options.Max_line_size))
	}

	outIter := vm.NewIterator(l.Next, l.Close, 1)
	return outIter, nil
}

func (l *linesIter) Next(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	if !l.scanner.Scan() {
		// The VM closes the iterator after Next returns no values or an error,
		// and reports the error of the close when Next returned no error, or a
		// fault of the close in place of an error with a type (vm.CleanupError).
		// Closing the input here too would close it twice.
		if l.scanner.Err() != nil {
			return nil, classifyScanError(l.scanner.Err())
		}
		return nil, nil
	}
	return []vm.Value{
		vm.NewString(l.scanner.Text()),
	}, nil
}

// classifyScanError classifies err, the error of the Scanner of lines: a line
// longer than max_line_size is an error.Parse, and any other error is one of the
// reader that the Scanner reads from, which is returned as it is.
func classifyScanError(err error) error {
	if errors.Is(err, bufio.ErrTooLong) {
		return core.ParseError(err)
	}
	return err
}

func (l *linesIter) Close(m *vm.VM) error {
	return core.CloseReader(l.input)
}
