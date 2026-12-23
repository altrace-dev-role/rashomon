package gad

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// TestGAD_OneVocabulary: G, A and D are declared here and nowhere else, so a
// letter means one thing on every page and in every report. The enterprise
// module may give the letters its own name for them and no letter of its own.
// Break: declare a KindG with a letter in another package.
func TestGAD_OneVocabulary(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	read := 0
	for _, top := range []string{"cmd", "internal", "enterprise"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "testdata" || filepath.ToSlash(rel) == "internal/gad" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(p, ".go") {
				return nil
			}
			f, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			read++
			for _, name := range lettersOf(f) {
				t.Errorf("%s declares %s; the three letters are internal/gad's", rel, name)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if read < 1000 {
		t.Fatalf("read %d files; want the whole tree", read)
	}
	planted, err := parser.ParseFile(fset, "x.go", "package x\n\ntype K string\n\nconst KindG K = \"G\"\n\nconst KindA = other.KindA\n", 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := lettersOf(planted); len(got) != 1 || got[0] != "KindG" {
		t.Errorf("a planted KindG and a renamed KindA read as %v, want KindG alone", got)
	}
}

// lettersOf is the names of the three kinds that f gives a value of its own.
func lettersOf(f *ast.File) []string {
	var out []string
	for _, d := range f.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.CONST && g.Tok != token.VAR {
			continue
		}
		for _, s := range g.Specs {
			v := s.(*ast.ValueSpec)
			for i, n := range v.Names {
				if n.Name != "KindG" && n.Name != "KindA" && n.Name != "KindD" {
					continue
				}
				if i < len(v.Values) {
					if _, ok := v.Values[i].(*ast.SelectorExpr); ok {
						continue // another package's letter under this name
					}
				}
				out = append(out, n.Name)
			}
		}
	}
	return out
}
