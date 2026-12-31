package lib

import (
	"cmp"
	"slices"

	"github.com/dcaiafa/bag3l/internal/export"
	"github.com/dcaiafa/bag3l/lib/accum"
	"github.com/dcaiafa/bag3l/lib/buf"
	"github.com/dcaiafa/bag3l/lib/co"
	"github.com/dcaiafa/bag3l/lib/encoding/base64"
	libcsv "github.com/dcaiafa/bag3l/lib/encoding/csv"
	libhex "github.com/dcaiafa/bag3l/lib/encoding/hex"
	"github.com/dcaiafa/bag3l/lib/encoding/json"
	liberror "github.com/dcaiafa/bag3l/lib/error"
	"github.com/dcaiafa/bag3l/lib/exec"
	"github.com/dcaiafa/bag3l/lib/file"
	"github.com/dcaiafa/bag3l/lib/float"
	"github.com/dcaiafa/bag3l/lib/global"
	libint "github.com/dcaiafa/bag3l/lib/int"
	"github.com/dcaiafa/bag3l/lib/intrinsic"
	"github.com/dcaiafa/bag3l/lib/io"
	"github.com/dcaiafa/bag3l/lib/list"
	"github.com/dcaiafa/bag3l/lib/maps"
	libmath "github.com/dcaiafa/bag3l/lib/math"
	ospkg "github.com/dcaiafa/bag3l/lib/os"
	"github.com/dcaiafa/bag3l/lib/path/filepath"
	"github.com/dcaiafa/bag3l/lib/prompt"
	libruntime "github.com/dcaiafa/bag3l/lib/runtime"
	"github.com/dcaiafa/bag3l/lib/str"
	libtime "github.com/dcaiafa/bag3l/lib/time"
)

type BuiltinRegistry interface {
	RegisterBuiltins(pkgName string, exports export.Exports)
}

func RegisterAll(registry BuiltinRegistry) {
	// A copy: the code below appends to the slice and sorts it in place.
	globalPackage := slices.Clone(global.Exports)

	// The builtins that only the compiler's rewrites call: those of
	// lib/intrinsic, named with a $ prefix; $exec, which backs exec literals; and
	// $iterate and $next, which back the for statement. A program cannot name
	// them.
	for _, e := range intrinsic.Exports {
		e.N = "$" + e.N
		globalPackage = append(globalPackage, e)
	}
	globalPackage = append(globalPackage,
		export.Export{N: "$exec", T: export.Func, F: exec.Exec},
		export.Export{N: "$iterate", T: export.Func, F: global.Iterate},
		export.Export{N: "$next", T: export.Func, F: global.Next})

	slices.SortFunc(globalPackage, func(a, b export.Export) int {
		return cmp.Compare(a.N, b.N)
	})

	registry.RegisterBuiltins("$global", globalPackage)
	registry.RegisterBuiltins("accum", accum.Exports)
	registry.RegisterBuiltins("buf", buf.Exports)
	registry.RegisterBuiltins("co", co.Exports)
	registry.RegisterBuiltins("encoding/base64", base64.Exports)
	registry.RegisterBuiltins("encoding/csv", libcsv.Exports)
	registry.RegisterBuiltins("encoding/hex", libhex.Exports)
	registry.RegisterBuiltins("encoding/json", json.Exports)
	registry.RegisterBuiltins("error", liberror.Exports)
	registry.RegisterBuiltins("exec", exec.Exports)
	registry.RegisterBuiltins("file", file.Exports)
	registry.RegisterBuiltins("float", float.Exports)
	registry.RegisterBuiltins("int", libint.Exports)
	registry.RegisterBuiltins("io", io.Exports)
	registry.RegisterBuiltins("list", list.Exports)
	registry.RegisterBuiltins("maps", maps.Exports)
	registry.RegisterBuiltins("math", libmath.Exports)
	registry.RegisterBuiltins("os", ospkg.Exports)
	registry.RegisterBuiltins("path/filepath", filepath.Exports)
	registry.RegisterBuiltins("prompt", prompt.Exports)
	registry.RegisterBuiltins("runtime", libruntime.Exports)
	registry.RegisterBuiltins("str", str.Exports)
	registry.RegisterBuiltins("time", libtime.Exports)
}
