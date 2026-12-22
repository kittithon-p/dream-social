package locales_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/kittithon-p/dream-social/internal/locales"
)

var snake = regexp.MustCompile(`^[a-z]+(_[a-z]+)+$`)

// A code the server sends without a text would reach people as a bare code. This reads the sources for the places that
// send one, so a new code cannot be forgotten in the dictionary.
func TestEveryCodeInTheSourcesHasAText(t *testing.T) {
	// function name -> namespace and the index of the code argument
	calls := map[string]struct {
		namespace string
		arg       int
	}{"apiError": {"errors.codes", 1}, "codedError": {"errors.codes", 1}, "conflict": {"errors.codes", 0}, "unprocessable": {"errors.codes", 0},
		"newIssue": {"issueCodes", 1}, "add": {"issueCodes", 2}, "NewViolation": {"ruleCodes", 0}, "statusText": {"statusReasons", 0},
		"mediaError": {"statusReasons", 2}, "reasonColumns": {"statusReasons", 0}}
	found := 0
	check := func(fset *token.FileSet, namespace string, e ast.Expr) {
		lit, ok := e.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return
		}
		code, err := strconv.Unquote(lit.Value)
		if err != nil || !snake.MatchString(code) {
			return
		}
		found++
		if !locales.Has(namespace, code) {
			t.Errorf("%s: %s.%s has no text", fset.Position(lit.Pos()), namespace, code)
		}
	}
	for _, dir := range []string{"publishing", "scheduling", "posts", "posts/compose", "socialaccounts"} {
		files, err := filepath.Glob(filepath.Join("..", dir, "*.go"))
		if err != nil || len(files) == 0 {
			t.Fatalf("%s: %v", dir, err)
		}
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, file, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(f, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.CallExpr:
					name := ""
					switch fn := x.Fun.(type) {
					case *ast.Ident:
						name = fn.Name
					case *ast.SelectorExpr:
						name = fn.Sel.Name
					}
					if c, ok := calls[name]; ok && len(x.Args) > c.arg {
						check(fset, c.namespace, x.Args[c.arg])
					}
				case *ast.KeyValueExpr: // finish{reason: "code"}
					if key, ok := x.Key.(*ast.Ident); ok && key.Name == "reason" && strings.HasSuffix(dir, "publishing") {
						check(fset, "statusReasons", x.Value)
					}
				case *ast.AssignStmt: // f.reason = "code"; status, reason := X, "code"
					for i, left := range x.Lhs {
						name := ""
						switch l := left.(type) {
						case *ast.Ident:
							name = l.Name
						case *ast.SelectorExpr:
							name = l.Sel.Name
						}
						if name == "reason" && i < len(x.Rhs) && strings.HasSuffix(dir, "publishing") {
							check(fset, "statusReasons", x.Rhs[i])
						}
					}
				}
				return true
			})
		}
	}
	if found < 50 {
		t.Fatalf("only %d codes found: the scan no longer matches the sources", found)
	}
}
