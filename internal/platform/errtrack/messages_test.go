package errtrack

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// The log message of an error is sent to the error tracker, so it must be a constant: values belong in attributes,
// which are filtered.
func TestErrorLogMessagesAreConstants(t *testing.T) {
	seen := 0
	for _, root := range []string{"../..", "../../../cmd"} {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return err
			}
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, p, nil, 0)
			if err != nil {
				return err
			}
			ast.Inspect(f, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				at, ok := map[string]int{"Error": 0, "ErrorContext": 1}[sel.Sel.Name]
				receiver := strings.ToLower(types.ExprString(sel.X))
				if !ok || len(call.Args) <= at || !strings.Contains(receiver, "log") {
					return true
				}
				seen++
				if lit, ok := call.Args[at].(*ast.BasicLit); !ok || lit.Kind != token.STRING {
					t.Errorf("%s: the message of an error log must be a string literal", fset.Position(call.Pos()))
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if seen < 10 {
		t.Fatalf("only %d error logs found", seen)
	}
}
