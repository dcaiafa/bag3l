// Command testgraph prints, as JSON lines, every function declared in the test files
// (and the test helper files) of the given directories: its name, whether it is a test,
// the names it calls, the string values it contains and the qualified names it uses.
// The coverage walk of E7 builds on it: raw strings that hold Bag3l source, which fool a
// text scan, are single string literals here.
//
//	testgraph DIR...        (run from the repository root)
package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type funcInfo struct {
	Dir     string   `json:"dir"`
	File    string   `json:"file"`
	Func    string   `json:"func"`
	Test    bool     `json:"test"`
	Calls   []string `json:"calls"`
	Strings []string `json:"strings"`
	Sels    []string `json:"sels"`
}

func main() {
	enc := json.NewEncoder(os.Stdout)
	for _, dir := range os.Args[1:] {
		entries, err := os.ReadDir(dir)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") {
				continue
			}
			path := filepath.Join(dir, e.Name())
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			isTestFile := strings.HasSuffix(e.Name(), "_test.go")
			for _, d := range f.Decls {
				fd, ok := d.(*ast.FuncDecl)
				if !ok || fd.Body == nil {
					continue
				}
				info := funcInfo{Dir: dir, File: e.Name(), Func: fd.Name.Name}
				info.Test = isTestFile && (strings.HasPrefix(fd.Name.Name, "Test") || strings.HasPrefix(fd.Name.Name, "Fuzz")) &&
					fd.Recv == nil
				calls := map[string]bool{}
				strs := map[string]bool{}
				sels := map[string]bool{}
				ast.Inspect(fd.Body, func(n ast.Node) bool {
					switch x := n.(type) {
					case *ast.CallExpr:
						switch fn := x.Fun.(type) {
						case *ast.Ident:
							calls[fn.Name] = true
						case *ast.SelectorExpr:
							calls[fn.Sel.Name] = true
						}
					case *ast.BasicLit:
						if x.Kind == token.STRING {
							s, err := strconv.Unquote(x.Value)
							if err == nil && len(s) < 200 {
								strs[s] = true
							}
						}
					case *ast.SelectorExpr:
						id, ok := x.X.(*ast.Ident)
						if ok {
							sels[id.Name+"."+x.Sel.Name] = true
						}
					}
					return true
				})
				info.Calls = keys(calls)
				info.Strings = keys(strs)
				info.Sels = keys(sels)
				err := enc.Encode(info)
				if err != nil {
					fmt.Fprintln(os.Stderr, err)
					os.Exit(1)
				}
			}
		}
	}
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
