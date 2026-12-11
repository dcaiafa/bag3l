package filepath

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
)

//go:generate go run ../../../internal/stub/stubgen filepath.stubgen

func abs0(m *vm.VM, path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", core.IOError(err)
	}
	return abs, nil
}

func base0(m *vm.VM, path string) (string, error) {
	return filepath.Base(path), nil
}

func clean0(m *vm.VM, path string) (string, error) {
	return filepath.Clean(path), nil
}

func dir0(m *vm.VM, path string) (string, error) {
	return filepath.Dir(path), nil
}

func eval_symlinks0(m *vm.VM, path string) (string, error) {
	res, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", core.IOError(err)
	}
	return res, nil
}

func ext0(m *vm.VM, path string) (string, error) {
	return filepath.Ext(path), nil
}

func from_slash0(m *vm.VM, path string) (string, error) {
	return filepath.FromSlash(path), nil
}

func is_abs0(m *vm.VM, path string) (bool, error) {
	return filepath.IsAbs(path), nil
}

func join0(m *vm.VM, elems []string) (string, error) {
	return filepath.Join(elems...), nil
}

func match0(m *vm.VM, path, pattern string) (bool, error) {
	res, err := doublestar.PathMatch(pattern, path)
	if err != nil {
		return false, err
	}
	return res, nil
}

func rel0(m *vm.VM, targPath, basePath string) (string, error) {
	res, err := filepath.Rel(basePath, targPath)
	if err != nil {
		return "", err
	}
	return res, nil
}

func split_list0(_ *vm.VM, path string) (*vm.List, error) {
	list := filepath.SplitList(path)
	res := make([]vm.Value, len(list))
	for i, elem := range list {
		res[i] = vm.NewString(elem)
	}
	return vm.NewListWithSlice(res), nil
}

func to_slash0(m *vm.VM, path string) (string, error) {
	return filepath.ToSlash(path), nil
}

func volume_name0(m *vm.VM, path string) (string, error) {
	return filepath.VolumeName(path), nil
}

func is_dir0(m *vm.VM, path string) (bool, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, core.IOError(err)
	}
	return fi.IsDir(), nil
}

func rename0(m *vm.VM, oldPath, newPath string) error {
	return core.IOError(os.Rename(oldPath, newPath))
}

func exists0(m *vm.VM, path string) (bool, error) {
	_, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, core.IOError(err)
	}
	return true, nil
}

type lsDoubleStarIterEntry struct {
	path     string
	dirEntry fs.DirEntry
}

type lsDoubleStarIter struct {
	base    string
	pattern string
	outChan chan *lsDoubleStarIterEntry
	wg      sync.WaitGroup
	cancel  context.CancelFunc
}

func newLSDoubleStarIter(base, pattern string) *lsDoubleStarIter {
	i := &lsDoubleStarIter{
		base:    base,
		pattern: pattern,
		outChan: make(chan *lsDoubleStarIterEntry, 100),
	}

	var ctx context.Context
	ctx, i.cancel = context.WithCancel(context.Background())
	i.wg.Add(1)
	go i.run(ctx)

	return i
}

func (i *lsDoubleStarIter) run(ctx context.Context) {
	defer i.wg.Done()
	defer close(i.outChan)

	fsys := os.DirFS(i.base)
	doublestar.GlobWalk(fsys, i.pattern, func(path string, d fs.DirEntry) error {
		if d.Name() == "." || d.Name() == ".." {
			return ctx.Err()
		}

		select {
		case i.outChan <- &lsDoubleStarIterEntry{path, d}:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})
}

func (i *lsDoubleStarIter) Next(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	entry, ok := <-i.outChan
	if !ok {
		i.cancel()
		return nil, nil
	}

	return []vm.Value{
		vm.NewString(filepath.FromSlash(filepath.Join(i.base, entry.path))),
		vm.NewBool(entry.dirEntry.IsDir())}, nil
}

func (i *lsDoubleStarIter) Close(m *vm.VM) error {
	i.cancel()
	return nil
}

type lsSimpleIter struct {
	root    string
	entries []fs.DirEntry
}

func (i *lsSimpleIter) Next(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	if len(i.entries) == 0 {
		return nil, nil
	}

	res := []vm.Value{
		vm.NewString(filepath.Join(i.root, i.entries[0].Name())),
		vm.NewBool(i.entries[0].IsDir())}

	i.entries = i.entries[1:]
	return res, nil
}

func ls0(m *vm.VM, path string) (vm.Iterator, error) {
	base, pattern := doublestar.SplitPattern(filepath.ToSlash(path))
	if pattern == "" || pattern == "." {
		// This is a simple path. I.e. it does not include a pattern. Using
		// os.ReadDir is simpler/faster/leaner (no goroutines).
		entries, err := os.ReadDir(path)
		if err != nil {
			return nil, core.IOError(err)
		}

		iter := &lsSimpleIter{
			root:    path,
			entries: entries,
		}

		return vm.NewIterator(iter.Next, nil, 2), nil
	}

	iter := newLSDoubleStarIter(base, pattern)
	return vm.NewIterator(iter.Next, iter.Close, 2), nil
}

func remove0(m *vm.VM, path string) (bool, error) {
	err := os.Remove(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, core.IOError(err)
	}
	return true, nil
}

func remove_all0(m *vm.VM, path string) error {
	return core.IOError(os.RemoveAll(path))
}

func mkdir0(m *vm.VM, path string) error {
	return core.IOError(os.Mkdir(path, 0777))
}

func mkdir_all0(m *vm.VM, path string) error {
	return core.IOError(os.MkdirAll(path, 0777))
}

func mkdir_temp0(m *vm.VM, pattern, dir string) (string, error) {
	tempDir, err := os.MkdirTemp(dir, pattern)
	if err != nil {
		if hasPathSeparator(pattern) {
			// The pattern is the caller's mistake, not a failure of the file system.
			return "", err
		}
		return "", core.IOError(err)
	}
	return tempDir, nil
}

// hasPathSeparator reports whether s has a path separator, which os.MkdirTemp rejects
// in a pattern.
func hasPathSeparator(s string) bool {
	for i := 0; i < len(s); i++ {
		if os.IsPathSeparator(s[i]) {
			return true
		}
	}
	return false
}
