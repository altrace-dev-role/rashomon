package engine

import (
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// pathClass is what a path's place in the tree says its code is for. The
// order is the ranking's: production before documentation before tests, so a
// lower class is the one to name first.
type pathClass int

const (
	roleProd pathClass = iota
	roleDoc
	roleTest
)

// The share of its score a node of each class keeps. A test and an example
// repeat the words of the code they exercise, so by words alone they stand
// level with it or over it; the weight breaks that without hiding them.
const (
	weightDoc  = 0.45
	weightTest = 0.35
)

func (c pathClass) String() string {
	switch c {
	case roleDoc:
		return "doc"
	case roleTest:
		return "test"
	}
	return "prod"
}

// roleWeight is the share of a score a node of class c keeps.
func roleWeight(c pathClass) float64 {
	switch c {
	case roleDoc:
		return weightDoc
	case roleTest:
		return weightTest
	}
	return 1
}

// weighRole is score s at class c's weight. A learned score may be below
// zero, where a share of it would rise: there it is divided, so a test never
// gains by being one.
func weighRole(s float64, c pathClass) float64 {
	if s < 0 {
		return s / roleWeight(c)
	}
	return s * roleWeight(c)
}

// pathRole is the class of a slash-separated path by the common marks: a
// directory named for tests or for documentation, a test, spec or benchmark
// suffix before the file's extension, or a test file's prefix. Case is
// folded, a directory is matched whole, and a test under a documentation
// directory is a test.
func pathRole(p string) pathClass {
	p = strings.ToLower(p)
	for _, mark := range [...]string{"_test.", ".test.", "_spec.", ".spec.", "_bench.", ".bench."} {
		if strings.Contains(p, mark) {
			return roleTest
		}
	}
	class, rest := roleProd, p
	for {
		dir, after, ok := strings.Cut(rest, "/")
		if !ok {
			break
		}
		rest = after
		switch dir {
		case "test", "tests", "__tests__", "testdata", "e2e", "bench", "benchmarks":
			return roleTest
		case "doc", "docs", "examples":
			class = roleDoc
		default:
			if strings.HasSuffix(dir, "_doc") || strings.HasSuffix(dir, "_docs") {
				class = roleDoc
			}
		}
	}
	if strings.HasPrefix(rest, "test_") || strings.HasPrefix(rest, "conftest.") {
		return roleTest
	}
	return class
}

// fileRole is the class an id alone gives: a file's by its path, a unit's by
// its directory, a symbol's by its unit and qualified name, in whichever
// repository. A table, a contract and a record are no file's, so they are
// production.
func fileRole(id graph.ID) pathClass {
	if _, local, foreign := graph.SplitGlobal(id); foreign {
		id = local
	}
	if p, ok := strings.CutPrefix(string(id), "file:"); ok {
		return pathRole(p)
	}
	if strings.HasPrefix(string(id), "unit:") {
		return unitRole(unitPath(id))
	}
	if _, unit, qual, ok := symbolParts(id); ok {
		return pathRole(unit + "/" + qual)
	}
	return roleProd
}

// unitRole is the class of a unit's directory.
func unitRole(p string) pathClass { return pathRole(p + "/") }

// nodeRole is a node's class at rev: a symbol's is its declaring file's,
// since a test can share its unit with the code it tests; any other node's,
// and that of a symbol no file declares, is by its id.
func nodeRole(g Reader, rev graph.Rev, id graph.ID) pathClass {
	if g != nil && strings.HasPrefix(string(id), "sym:") {
		if file := declaring(g, rev, id); file != "" {
			return fileRole(file)
		}
	}
	return fileRole(id)
}
