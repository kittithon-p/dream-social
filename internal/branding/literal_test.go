package branding

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// allowed are the places that must keep the product's own name.
var allowed = map[string]string{
	"internal/branding/branding.go":        "the one place",
	"internal/social/mastodon/mastodon.go": "our posts are recognised by this application name",
}

// People never read the product's name from anywhere else, so that an operator's brand is shown everywhere.
func TestTheNameIsInOnePlace(t *testing.T) {
	root := "../.."
	for _, dir := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return err
			}
			rel := filepath.ToSlash(strings.TrimPrefix(p, root+"/"))
			if allowed[rel] != "" {
				return nil
			}
			f, err := parser.ParseFile(token.NewFileSet(), p, nil, 0)
			if err != nil {
				return err
			}
			ast.Inspect(f, func(n ast.Node) bool {
				if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
					if s, err := strconv.Unquote(lit.Value); err == nil && strings.Contains(s, DefaultName) {
						t.Errorf("%s: use branding.Name()", rel)
					}
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	catalogues, err := filepath.Glob(root + "/apps/web/i18n/*/*.json")
	if err != nil || len(catalogues) < 4 {
		t.Fatal(catalogues, err)
	}
	for _, p := range catalogues {
		raw, err := os.ReadFile(p) //nolint:gosec // G304: files of this repository
		if err != nil || !json.Valid(raw) {
			t.Fatal(p, err)
		}
		if regexp.MustCompile(`(?i)dream[^a-z]{0,2}social`).Match(raw) {
			t.Errorf("%s: write {app} instead of the product's name", p)
		}
	}
}
