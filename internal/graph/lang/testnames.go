package lang

import "slices"

// TestNames is how a language's default test run finds its tests by the
// names of a project's files, as data, so that the test command's inference
// (package gateinfer, card PYGATE1) walks a project by it and names no
// language: where one of Manifests is a regular file at the root, or, for a
// rule that is Bare, where no file of Manifests or BuildManifests is, the
// first file whose name one of Files matches marks a project whose tests
// that run finds, in a directory the run enters, and the command is Argv.
type TestNames struct {
	// Manifests is the files, one of which, but for a Bare rule, must be a
	// regular file at the project's root, that mark a project of the
	// language there.
	Manifests []string
	// Bare is whether a root holding, as a regular file, none of Manifests
	// and none of BuildManifests is a project of the language by its files
	// alone (row 4).
	Bare bool
	// Files is path.Match patterns of a file's name, each a name the default
	// run collects tests from or reads first in a directory it enters.
	Files []string
	// Skips is path.Match patterns of a directory's name the default run
	// does not enter.
	Skips []string
	// Markers is the names of files whose presence, as a regular file,
	// marks a directory below the root the default run does not enter.
	Markers []string
	// Argv is the command, word for word.
	Argv []string
}

// TestNamer is the optional half of a language whose default test run
// finds its tests by the names of a project's files: TestNames is its rule.
type TestNamer interface {
	TestNames() TestNames
}

// TestNames is the rule of each registered resolver that is a TestNamer, in
// the order they were registered, each language once: what gateinfer walks
// a project by when nothing the project declares names its test command.
func (g *Registry) TestNames() []TestNames {
	var out []TestNames
	var seen []string
	for _, e := range g.es {
		t, ok := e.r.(TestNamer)
		if l := e.r.Lang(); ok && !slices.Contains(seen, l) {
			out = append(out, t.TestNames())
			seen = append(seen, l)
		}
	}
	return out
}
