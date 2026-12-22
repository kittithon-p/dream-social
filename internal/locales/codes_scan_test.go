package locales_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/kittithon-p/dream-social/internal/locales"
)

var snake = regexp.MustCompile(`^[a-z]+(_[a-z0-9]+)*$`)

// A code the server sends without a text would reach people as a bare code. This reads the sources for the places that
// send one, so a new code cannot be forgotten in the dictionary.
func TestEveryCodeInTheSourcesHasAText(t *testing.T) {
	// function name -> namespace and the index of the code argument
	calls := map[string]struct {
		namespace string
		arg       int
	}{"apiError": {"errors.codes", 1}, "codedError": {"errors.codes", 1}, "conflict": {"errors.codes", 0}, "unprocessable": {"errors.codes", 0},
		"newIssue": {"issueCodes", 1}, "add": {"issueCodes", 2}, "NewViolation": {"ruleCodes", 0}, "statusText": {"statusReasons", 0},
		"mediaError": {"statusReasons", 2}, "reasonColumns": {"statusReasons", 0}, "Conflict": {"errors.codes", 0}, "Forbidden": {"errors.codes", 0},
		"BadRequest": {"errors.codes", 0}, "Coded": {"errors.codes", 1}, "Reason": {"statusReasons", 0}, "ReasonText": {"statusReasons", 0},
		"CancelTargets": {"statusReasons", 4}, "StopVersion": {"statusReasons", 4}, "StopScheduled": {"statusReasons", 3},
		"WithdrawApproval": {"statusReasons", 3}, "missed": {"statusReasons", 0}, "tellNotScheduled": {"statusReasons", 4}}
	found := 0
	check := func(fset *token.FileSet, namespace string, e ast.Expr) {
		lit, ok := e.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return
		}
		code, err := strconv.Unquote(lit.Value)
		// Status reasons can be free text; single words there are not codes.
		if err != nil || !snake.MatchString(code) || (namespace == "statusReasons" && !strings.Contains(code, "_")) {
			return
		}
		found++
		if !locales.Has(namespace, code) {
			t.Errorf("%s: %s.%s has no text", fset.Position(lit.Pos()), namespace, code)
		}
	}
	var files []string
	if err := filepath.WalkDir("..", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go") {
			files = append(files, p)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	{
		for _, file := range files {
			dir := filepath.ToSlash(filepath.Dir(file))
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
					// "add" builds composer issues only there; elsewhere the name is used for other things.
					if c, ok := calls[name]; ok && len(x.Args) > c.arg && (name != "add" || strings.HasSuffix(dir, "compose")) {
						check(fset, c.namespace, x.Args[c.arg])
					}
				case *ast.CompositeLit: // &httpx.Error{Code: "code"}
					if sel, ok := x.Type.(*ast.SelectorExpr); ok && sel.Sel.Name == "Error" {
						if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "httpx" {
							for _, el := range x.Elts {
								if kv, ok := el.(*ast.KeyValueExpr); ok {
									if key, ok := kv.Key.(*ast.Ident); ok && key.Name == "Code" {
										check(fset, "errors.codes", kv.Value)
									}
								}
							}
						}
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
