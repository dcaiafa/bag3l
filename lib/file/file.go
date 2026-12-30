package file

import (
	"errors"
	"fmt"
	"io"
	"io/ioutil"
	"os"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
	"github.com/dcaiafa/bag3l/lib/time"
)

//go:generate go run ../../internal/stub/stubgen file.stubgen

// File is an open file. It embeds a core.IOFile: its Read, Write, WriteString,
// ReadFrom and WriteTo return the errors of the file as I/O errors, so every consumer
// of the file (read, lines, sha1, ...) raises an error.IO without classifying anything.
// GetNativeReader and GetNativeWriter return the raw *os.File: exec hands it to a
// command as its standard input or error.
type File struct {
	core.IOFile
}

func newFile(f *os.File) *File {
	return &File{IOFile: core.IOFile{File: f}}
}

func init() {
	FileType.SetTraits(vm.Traits{
		Call:     fileCall,
		Reader:   fileReader,
		IsReader: true,
		Writer:   fileWriter,
		Close:    fileClose,
	})
}

func fileCall(m *vm.VM, v vm.Value, args []vm.Value, nRet int) ([]vm.Value, error) {
	return v.(*File).Call(m, args, nRet)
}

func fileReader(_ *vm.VM, v vm.Value) (vm.Reader, error) {
	return v.(*File), nil
}

func fileWriter(_ *vm.VM, v vm.Value) (vm.Writer, error) {
	return v.(*File), nil
}

func fileClose(_ *vm.VM, v vm.Value) error {
	return vm.CloseReader(v.(*File))
}

var _ /* implements */ vm.Callable = (*File)(nil)
var _ /* implements */ core.NativeReader = (*File)(nil)
var _ /* implements */ core.NativeWriter = (*File)(nil)

func (f *File) String() string { return fmt.Sprintf("File:%v", f.Name()) }
func (f *File) Type() *vm.Type { return FileType }

func (f *File) GetNativeReader() io.Reader {
	return f.File
}

func (f *File) GetNativeWriter() io.Writer {
	return f.File
}

func (f *File) Call(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	if len(args) != 1 {
		return nil, core.ErrWriterCallUsage
	}

	// A nil is the empty reader, although it is not readable.
	if args[0] != nil && !vm.IsReadable(args[0]) {
		return nil, core.ErrWriterCallUsage
	}

	reader, err := vm.MakeReader(m, args[0])
	if err != nil {
		return nil, err
	}

	n, err := io.Copy(f, reader)
	if err != nil {
		return nil, err
	}

	return []vm.Value{vm.NewInt(n)}, nil
}

func (f *File) SetIndex(key, value vm.Value) error {
	return fmt.Errorf("file is not assignable")
}

func create0(m *vm.VM, name string) (*File, error) {
	f, err := os.Create(name)
	if err != nil {
		return nil, core.IOError(err)
	}
	file := newFile(f)
	m.RegisterCloser(file)
	return file, nil
}

func open0(m *vm.VM, name string, opts *OpenOptions) (*File, error) {
	if opts == nil {
		f, err := os.Open(name)
		if err != nil {
			return nil, core.IOError(err)
		}
		file := newFile(f)
		m.RegisterCloser(file)
		return file, nil
	}

	// TODO: permissions from Options.
	var perm os.FileMode = 0666
	flags := 0
	if opts.Read && !opts.Write {
		flags = flags | os.O_RDONLY
	} else if !opts.Read && opts.Write {
		flags = flags | os.O_WRONLY
	} else if opts.Read && opts.Write {
		flags = flags | os.O_RDWR
	} else {
		return nil, fmt.Errorf(
			`invalid options: "read" and/or "write" must be true`)
	}

	if opts.Append {
		flags = flags | os.O_APPEND
	}
	if opts.Create {
		flags = flags | os.O_CREATE
	}
	if opts.Excl {
		if !opts.Create {
			return nil, fmt.Errorf(
				`invalid options: "excl" also required "create" to be true`)
		}
		flags = flags | os.O_EXCL
	}
	if opts.Trunc {
		flags = flags | os.O_TRUNC
	}

	f, err := os.OpenFile(name, flags, perm)
	if err != nil {
		return nil, core.IOError(err)
	}
	file := newFile(f)
	m.RegisterCloser(file)
	return file, nil
}

func stat0(m *vm.VM, f *File) (*vm.Map, error) {
	fi, err := f.Stat()
	if err != nil {
		return nil, core.IOError(err)
	}
	return fileInfoToMap(fi), nil
}

func stat1(m *vm.VM, name string) (*vm.Map, error) {
	fi, err := os.Stat(name)
	if err != nil {
		return nil, core.IOError(err)
	}
	return fileInfoToMap(fi), nil
}

func fileInfoToMap(fi os.FileInfo) *vm.Map {
	res := vm.NewMap()
	res.Put(vm.NewString("name"), vm.NewString(fi.Name()))
	res.Put(vm.NewString("size"), vm.NewInt(fi.Size()))
	res.Put(vm.NewString("mod_time"), time.NewTime(fi.ModTime()))
	res.Put(vm.NewString("is_dir"), vm.NewBool(fi.IsDir()))
	return res
}

func seek0(m *vm.VM, f *File, offset int64, whenceStr string) (int64, error) {
	var whence int

	switch whenceStr {
	case "set":
		whence = os.SEEK_SET
	case "cur":
		whence = os.SEEK_CUR
	case "end":
		whence = os.SEEK_END
	default:
		return 0, fmt.Errorf(
			`%q is not a valid whence value. Valid values include: "set", "cur", "end"`,
			whenceStr)
	}

	newOffset, err := f.Seek(offset, whence)
	if err != nil {
		return 0, core.IOError(err)
	}

	return newOffset, nil
}

func read_all0(m *vm.VM, f *File) (_ string, err error) {
	// TODO: this should be an alias to io.read_all.
	defer func() {
		err = vm.CleanupError(err, core.CloseReader(f))
	}()
	data, err := ioutil.ReadAll(f)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func read_all1(m *vm.VM, name string) (string, error) {
	data, err := ioutil.ReadFile(name)
	if err != nil {
		return "", core.IOError(err)
	}
	return string(data), nil
}

func write_to0(m *vm.VM, r vm.Reader, filename string) (err error) {
	defer func() {
		err = vm.CleanupError(err, core.CloseReader(r))
	}()

	w, err := os.Create(filename)
	if err != nil {
		return core.IOError(err)
	}
	defer w.Close()

	// The file classifies its own errors, and the errors of r are returned as they are.
	_, err = io.Copy(&core.IOFile{File: w}, r)
	if err != nil {
		return err
	}

	err = w.Close()
	if err != nil {
		return core.IOError(err)
	}

	return nil
}

func create_temp0(m *vm.VM, pattern string, dir string) (*File, error) {
	f, err := ioutil.TempFile(dir, pattern)
	if err != nil {
		if core.HasPathSeparator(pattern) {
			// The pattern is the caller's mistake, not a failure of the file system.
			return nil, err
		}
		return nil, core.IOError(err)
	}
	file := newFile(f)
	m.RegisterCloser(file)
	return file, nil
}

func remove0(m *vm.VM, f *File) (bool, error) {
	f.Close()
	err := os.Remove(f.Name())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, core.IOError(err)
	}
	return true, nil
}

func name0(m *vm.VM, f *File) (string, error) {
	return f.Name(), nil
}
