package lang

import "slices"

// Inferrer is the optional half of a language that lets `rashomon graph
// index` write a configuration for a repository that has none: the names of
// the manifest files that mark one of its projects, and the rule that reads
// its units from the repository's files. Infer reads no file: files is every
// regular file the index's walk found under the root, as slash paths
// relative to it and sorted, with the walk's skips already applied, so the
// rule and Build skip the same directories.
type Inferrer interface {
	Manifests() []string
	Infer(files []string) Inferred
}

// InferrerAmong is the optional half of an Inferrer whose rule names source
// that lies in no project of its language: InferAmong is its Infer, given
// also others, the directory of each file another registered Inferrer's
// Manifests names, so that a directory it names as holding such source
// holds no project of another language the index reads either. The
// inference of package index asks it in place of Infer.
type InferrerAmong interface {
	InferAmong(files, others []string) Inferred
}

// Inferred is what one language's rule found under a root: its units, and
// each path it left out with why.
type Inferred struct {
	Units []Unit
	Left  []Left
}

// Unit is one inferred unit: its path, the directory its modules start at,
// and the top-level module names it owns, as a configuration declares a
// unit; the manifest and the words of the rule it came from, for the line
// that names it; and whether it yields: a unit the rule ranks below those
// it always keeps, which, when the file has no room for every unit, gives
// way first, the last in the file's order first, and is left out, named.
type Unit struct {
	Path, ModRoot string
	Modules       []string
	From, Rule    string
	Yields        bool
}

// Left is a path a rule left out, and why, for a person to read and then
// add by hand if it is a unit.
type Left struct{ Path, Why string }

// BuildManifests is the build manifest of each language, Python's among
// them, whose presence at a root marks a project there: the closed list
// package brief looks for at the root, less Makefile, which names no
// language, with Package.swift and pubspec.yaml, which the test gate reads
// (package gateinfer). A root holding none of them, nor a manifest of a
// rule's own, is bare: a rule that takes one (TestNames.Bare, pylite's
// inference) makes the root a project of its language by its files alone.
var BuildManifests = []string{"go.mod", "package.json", "pyproject.toml", "setup.py", "Cargo.toml", "pom.xml",
	"build.gradle", "build.gradle.kts", "CMakeLists.txt", "Gemfile", MixManifest, "composer.json",
	"Package.swift", "pubspec.yaml"}

// MixManifest is the build manifest of a Mix project, the file Elixir's build
// tool reads at a project's root. It is named here, where a language's file
// names live, so that the test gate, which reads its presence at a root as it
// reads the others' (package gateinfer), asks for it by this name and writes
// no language's file name of its own.
const MixManifest = "mix.exs"

// Leaver is the optional half of a language that names a directory its
// tools made, not the project's source, so the walks of `rashomon graph
// index` (Build's and Infer's) leave it out and name it: LeftOut is asked
// of each directory a walk enters below the root, rel its slash path
// relative to root, and is why, one of the kinds below then what the rule
// checked, and true for a directory to leave out. Unlike Claims and Unit
// it may stat one name in the directory, so no hook asks it.
type Leaver interface {
	LeftOut(root, rel string) (why string, ok bool)
}

// The kinds of reason a rule leaves a path out for, in words that name no
// language, so a person reads one set of reasons whatever the language: a
// rule's Why is one of them, then, where it adds something, what the rule
// checked in its own language's terms, in parentheses.
const (
	// LeftNested is a project whose manifest lies inside another project's
	// directory; a workspace file's list of members is not read.
	LeftNested = "a project inside another project"
	// LeftLooseModule is a source file directly at the modules' root, in no
	// package.
	LeftLooseModule = "a module file at the modules' root, not in a package"
	// LeftNotPackage is a directory at the modules' root that holds source
	// but not what makes a directory a package in its language; the rule
	// reads no manifest, so it does not say why.
	LeftNotPackage = "a directory of source that is not a package"
	// LeftOutsideRoot is source in a project but outside the directory its
	// modules start at.
	LeftOutsideRoot = "source outside the modules' root"
	// LeftEnvironment is a directory a language's tool installed packages
	// into: its files are other projects' modules, not this one's source.
	LeftEnvironment = "an environment a tool installed packages into"
	// LeftBuildOutput is a directory a build wrote: what it holds is made
	// from the project's source.
	LeftBuildOutput = "a directory a build wrote"
	// LeftNameTaken is a unit that yields whose top-level module another
	// unit already owns: the index holds one owner for each module name.
	LeftNameTaken = "a module name another unit already owns"
	// LeftNoProject is source in no project: no manifest at or above it
	// marks one.
	LeftNoProject = "source in no project"
)

// Inferrers is the registered resolvers that are Inferrers, in the order
// they were registered, each language once.
func (g *Registry) Inferrers() []Inferrer {
	var out []Inferrer
	var seen []string
	for _, e := range g.es {
		i, ok := e.r.(Inferrer)
		if l := e.r.Lang(); ok && !slices.Contains(seen, l) {
			out = append(out, i)
			seen = append(seen, l)
		}
	}
	return out
}

// Leavers is the registered resolvers that are Leavers, in the order they
// were registered, each language once: what a walk of `rashomon graph
// index` asks of each directory it enters.
func (g *Registry) Leavers() []Leaver {
	var out []Leaver
	var seen []string
	for _, e := range g.es {
		v, ok := e.r.(Leaver)
		if l := e.r.Lang(); ok && !slices.Contains(seen, l) {
			out = append(out, v)
			seen = append(seen, l)
		}
	}
	return out
}
