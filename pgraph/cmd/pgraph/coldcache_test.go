package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/pgraph"
)

// coldModule requires a module no cache holds; the go.sum lines make the go
// tool look the module up rather than stop at a missing checksum.
var coldModule = map[string]string{
	"go.mod": "module example.test/off\n\ngo 1.25.0\n\nrequire example.invalid/nope v1.2.3\n",
	"go.sum": "example.invalid/nope v1.2.3 h1:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=\n" +
		"example.invalid/nope v1.2.3/go.mod h1:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=\n",
	"m.go": "package off\n\nimport _ \"example.invalid/nope\"\n",
}

// TestBRRANK1_ColdCacheIsReadFromEveryMessage: a load that wanted a module
// the cache does not hold is told from any other failure, also where the
// message that says so is past the five a LoadError prints. Break: ask the
// error's text alone, and the sixth message is never seen.
func TestBRRANK1_ColdCacheIsReadFromEveryMessage(t *testing.T) {
	cold := "dependency example.invalid/nope: m.go:3:8: example.invalid/nope@v1.2.3: module lookup disabled by GOPROXY=off"
	sixth := &pgraph.LoadError{Messages: []string{"a: x", "b: x", "c: x", "d: x", "da: x", cold}}
	if strings.Contains(sixth.Error(), "GOPROXY") {
		t.Fatal("the fixture's sixth message is in the error's text, so it proves nothing")
	}
	for name, c := range map[string]struct {
		err  error
		want bool
	}{
		"no error":              {nil, false},
		"a type error":          {&pgraph.LoadError{Messages: []string{"a: cannot use s as int"}}, false},
		"the go tool's failure": {errors.New("pgraph: err: exit status 1: go: x@v1.0.0: module lookup disabled by GOPROXY=off"), true},
		"the sixth message":     {fmt.Errorf("module .: %w", sixth), true},
	} {
		if got := isColdModCache(c.err); got != c.want {
			t.Errorf("%s: isColdModCache = %v, want %v", name, got, c.want)
		}
	}
}

// TestBRRANK1_AColdCacheSaysWhatToRun: a sync over a cold module cache exits
// 1, writes nothing, and prints the two commands on lines of their own; every
// line fits 80 columns and none names the root, the home directory or any
// other absolute path. Break: print the loader's error, and the person reads
// imports that did not resolve and not what to do.
func TestBRRANK1_AColdCacheSaysWhatToRun(t *testing.T) {
	root := module(t, coldModule)
	code, out, errs := sync(root)
	if code != 1 || out != "" {
		t.Fatalf("a cold cache: exit %d, stdout %q, stderr %q; want 1 and no stdout", code, out, errs)
	}
	if !strings.HasPrefix(errs, "pgraph: the Go module cache ") ||
		!strings.HasSuffix(errs, "\n        go mod download\n        pgraph sync .\n") {
		t.Errorf("stderr:\n%s\nwant the reason, then the two commands on lines of their own", errs)
	}
	home, _ := os.UserHomeDir()
	for _, line := range strings.Split(strings.TrimSuffix(errs, "\n"), "\n") {
		if len(line) > columns {
			t.Errorf("a line of %d columns: %q", len(line), line)
		}
		if strings.Contains(line, root) || home != "" && strings.Contains(line, home) {
			t.Errorf("%q names an absolute path", line)
		}
		for _, w := range strings.Fields(line) {
			if filepath.IsAbs(w) {
				t.Errorf("%q names the absolute path %s", line, w)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".pgraph")); err == nil {
		t.Error("a sync that failed wrote .pgraph")
	}
}

// TestBRRANK1_TheHookNamesAColdCache: the hook's one line has a class for a
// cold module cache and stays within 78 bytes, with nothing of the error's
// own text. Break: leave the class out, and the line says "sync failed", as
// for code that does not compile.
func TestBRRANK1_TheHookNamesAColdCache(t *testing.T) {
	err := &pgraph.LoadError{Messages: []string{"dependency zq7leak: /zq7/m.go:3:8: zq7leak@v1.2.3: module lookup disabled by GOPROXY=off"}}
	got := hookLine(context.Background(), err)
	if want := "pgraph: not synced (module cache empty); run pgraph sync <root> for the detail"; got != want {
		t.Errorf("hookLine = %q, want %q", got, want)
	}
	if len(got) > 78 {
		t.Errorf("the hook line is %d bytes, want at most 78", len(got))
	}
}
