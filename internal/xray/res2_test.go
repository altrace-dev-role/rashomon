package xray

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/test/perf"
)

// RES-2's own test reads only what the binary links, so a package not yet
// linked can carry a compile at init and stay green until the day it is wired
// in. This runs the same scan over these packages before that day.
func TestNoRegexpIsCompiledAtInitInThePackagesNotYetLinked(t *testing.T) {
	fset := token.NewFileSet()
	byDir := map[string][]*ast.File{}
	for _, top := range []string{"internal/xray", "internal/ui", "enterprise"} {
		err := filepath.WalkDir(filepath.Join("../..", top), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return err
			}
			f, err := parser.ParseFile(fset, p, nil, 0)
			if err != nil {
				return err
			}
			dir := strings.TrimPrefix(filepath.ToSlash(filepath.Dir(p)), "../../")
			byDir[dir] = append(byDir[dir], f)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(byDir) < 8 {
		t.Fatalf("premise: scanned %d packages, want at least 8", len(byDir))
	}
	var pkgs []perf.SrcPackage
	for dir, files := range byDir {
		pkgs = append(pkgs, perf.SrcPackage{Path: path.Join("github.com/altrace-dev-role/rashomon", dir), Files: files})
	}
	for _, c := range perf.RegexpCompilesAtInit(pkgs) {
		t.Errorf("regexp compiled at init at %s (%s)", fset.Position(c.Pos), c.Via)
	}
}
