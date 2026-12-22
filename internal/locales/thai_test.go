package locales_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// thaiAllowed are the files that need Thai text in the source. Everything a person reads comes from the translation
// files in apps/web/i18n instead, so that it can be shown in every language.
var thaiAllowed = []string{
	"internal/ai/factcheck.go",           // reads Thai dates and numbers in generated text
	"internal/tcas/render.go",            // the Thai admission posts this module writes
	"internal/social/bluesky/bluesky.go", // counts a Thai vowel sign as part of its character
}

func TestNoNewThaiStringsInTheCode(t *testing.T) {
	seen := 0
	for _, root := range []string{"../../cmd", "../../internal", "../../apps/web/i18n", "../../db", "../../api"} {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return err
			}
			seen++
			if slices.Contains(thaiAllowed, strings.TrimPrefix(filepath.ToSlash(p), "../../")) {
				return nil
			}
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, p, nil, 0)
			if err != nil {
				return err
			}
			ast.Inspect(f, func(n ast.Node) bool {
				lit, ok := n.(*ast.BasicLit)
				if !ok || (lit.Kind != token.STRING && lit.Kind != token.CHAR) {
					return true
				}
				text, err := strconv.Unquote(lit.Value)
				if err != nil {
					text = lit.Value
				}
				if strings.ContainsFunc(text, func(r rune) bool { return r >= 0x0E00 && r <= 0x0E7F }) {
					t.Errorf("%s: Thai text in the code; give it a code and put the words in apps/web/i18n", fset.Position(lit.Pos()))
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if seen < 100 {
		t.Fatalf("only %d files read: the walk no longer finds the sources", seen)
	}
}
