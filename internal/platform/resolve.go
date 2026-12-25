package platform

import (
	"bufio"
	"errors"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// goMod is what one directory's go.mod says for packageOf: whether the
// directory holds one, and the module path its first module directive names
// ("" for none).
type goMod struct {
	found bool
	path  string
}

// packageOf is the import path of the Go package a written file belongs to,
// by Go's own rule (D132): one directory, one package, its import path the
// module path of the nearest go.mod at or above the file's directory joined
// with the directory relative to that go.mod. The walk up stops at root. A
// file under a directory the go tool ignores (testdata, or a name starting
// with . or _) is in no package; a _test.go file counts for its directory's
// package, the conservative reading. It is "" when the path leaves root, when
// no go.mod is found at or under root, or when the nearest go.mod names no
// module: that directory is in a module the go tool cannot build, not in the
// one above it. mods caches each directory's go.mod for one call.
func packageOf(root, file string, mods map[string]goMod) string {
	return locate(root, file, mods).pkg
}

// pkgLoc is where packageOf found a file's package: its import path, its
// directory and the directory of the go.mod that names its module, both
// relative to root and slash-separated, "." for root itself; all "" for no
// package.
type pkgLoc struct{ pkg, dir, modDir string }

// locate is packageOf with the two directories the Stop's rows resolve a
// run's patterns against (verify.PlatformFamily).
func locate(root, file string, mods map[string]goMod) pkgLoc {
	rel, ok := relUnder(root, file)
	if !ok {
		return pkgLoc{}
	}
	dir := path.Dir(rel)
	for _, e := range strings.Split(dir, "/") {
		if e == "testdata" || e != "." && (strings.HasPrefix(e, ".") || strings.HasPrefix(e, "_")) {
			return pkgLoc{}
		}
	}
	for d := dir; ; d = path.Dir(d) {
		if m := moduleAt(root, d, mods); m.found {
			switch {
			case m.path == "":
				return pkgLoc{}
			case d == dir:
				return pkgLoc{m.path, dir, d}
			case d == ".":
				return pkgLoc{m.path + "/" + dir, dir, d}
			}
			return pkgLoc{m.path + "/" + strings.TrimPrefix(dir, d+"/"), dir, d}
		}
		if d == "." {
			return pkgLoc{}
		}
	}
}

// relUnder is file relative to root, clean and slash-separated, and whether
// it lies under root: a relative file is taken as relative to root already.
// One that is not local to it (filepath.IsLocal) does not, which on Windows
// takes in a path relative to a drive's own directory (C:foo).
func relUnder(root, file string) (string, bool) {
	rel := file
	if filepath.IsAbs(file) {
		r, err := filepath.Rel(root, file)
		if err != nil {
			return "", false
		}
		rel = r
	}
	rel = filepath.Clean(rel)
	if rel == "." || !filepath.IsLocal(rel) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

// moduleAt is what the go.mod in dir (relative to root) says, cached in mods.
func moduleAt(root, dir string, mods map[string]goMod) goMod {
	if m, ok := mods[dir]; ok {
		return m
	}
	m := readModule(filepath.Join(root, filepath.FromSlash(dir), "go.mod"))
	mods[dir] = m
	return m
}

// readModule reads the go.mod at p for its first module directive: `module
// PATH` or `module "PATH"`, comments and blank lines skipped. replace, vendor
// and the block form are not read (D132). A go.mod that exists but cannot be
// read, or is no regular file (a named pipe would hold the read), names no
// module, and neither does one with no such line in its first maxSourceBytes:
// an edit's hook waits on this read.
func readModule(p string) goMod {
	f, err := regfile.Open(p)
	if errors.Is(err, fs.ErrNotExist) {
		return goMod{}
	}
	if err != nil {
		return goMod{found: true}
	}
	defer f.Close()
	// Once the limit is used up the last line may be cut short, so no more are
	// taken: half a module path would name another package.
	limited := &io.LimitedReader{R: f, N: maxSourceBytes}
	sc := bufio.NewScanner(limited)
	for sc.Scan() && limited.N > 0 {
		line := sc.Text()
		if i := strings.Index(line, "//"); i >= 0 {
			line = line[:i]
		}
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module")
		if !ok || rest == "" || (rest[0] != ' ' && rest[0] != '\t') {
			continue
		}
		mod := strings.TrimSpace(rest)
		if u, err := strconv.Unquote(mod); err == nil {
			mod = u
		}
		if mod == "(" {
			return goMod{found: true}
		}
		return goMod{found: true, path: mod}
	}
	return goMod{found: true}
}
