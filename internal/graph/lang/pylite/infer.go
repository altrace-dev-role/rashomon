package pylite

import (
	"cmp"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/graph/lang"
)

// Manifests is the files that mark a Python project, those Fallbacks names
// last.
func (Resolver) Manifests() []string {
	return []string{"pyproject.toml", "setup.cfg", "setup.py", "requirements.txt", "Pipfile"}
}

// Fallbacks is the manifests that mark a project only where no other does:
// one marks a project at its directory only when no other of Manifests is
// at, above or below that directory and no fallback manifest above it marks
// one, decided from the root down. So a requirements.txt beside a package,
// or at the root of a repository of pyproject.toml projects, marks none.
func (Resolver) Fallbacks() []string { return []string{"requirements.txt", "Pipfile"} }

// Infer is InferAmong with no project of another language: a .py file in
// no project is then named under the shallowest directory above it that
// holds no Python project.
func (r Resolver) Infer(files []string) lang.Inferred { return r.InferAmong(files, nil) }

// InferAmong is Python's units under a root with no configuration, by the
// layout alone (no manifest is parsed): a directory holding a manifest is a
// project, one Fallbacks names only as it says, and a bare root (bare) is
// one that no manifest marks; a project inside another is
// one of its own, as a nested Go module is, but one in a directory a
// default pytest run does not enter is left out, named at that directory
// (skippedAt); and a file belongs to the nearest project at or above
// it. A project's modules start at its src directory when that holds a
// package (a directory with an __init__.py), else at the project's own
// directory, and each name there that a module is imported by is a unit
// owning that module: a package, a directory of .py files with no
// __init__.py directly in it, and a .py file but the setup.py manifest and
// an __init__.py, which no import names. When the modules start at src, so
// is each such name outside it, its modules starting at the project's
// directory. The packages of the projects no fallback marks come first;
// every other unit yields (lang.Unit.Yields), is left out, named, when its
// directory is one a default pytest run does not enter (pytestSkipped), and,
// in path order, is left out, naming the owner, when another unit of its
// project already owns its module. Each .py file in no project is left out under the
// shallowest directory above it that holds no project, of Python or of
// another language the index reads (others, the directory of each of that
// language's manifests: lang.InferrerAmong), or by itself when each one
// above it holds one. Each reason is one of package lang's kinds, then what
// this rule checked, but leftPytestSkip, which is pytest's rule in its own
// words.
func (r Resolver) InferAmong(files, others []string) lang.Inferred {
	strong, weak := map[string]string{}, map[string]string{} // a directory: its first manifest of the kind
	for _, f := range files {
		name := path.Base(f)
		if !slices.Contains(r.Manifests(), name) {
			continue
		}
		at := strong
		if slices.Contains(r.Fallbacks(), name) {
			at = weak
		}
		if d := path.Dir(f); at[d] == "" || f < at[d] {
			at[d] = f
		}
	}
	from := maps.Clone(strong) // a project's directory: the manifest that marks it
	near := holders(strong)    // each directory at or above one holding a manifest no fallback
	for _, d := range slices.SortedFunc(maps.Keys(weak), shallowFirst) {
		if _, ok := projectAt(path.Dir(d), from); near[d] || ok && d != "." {
			continue
		}
		from[d] = weak[d]
	}
	if r.bare(files, others) {
		from["."] = fromBare
	}
	owned := map[string][]string{} // a project's directory: the files it owns
	for _, f := range files {
		if p, ok := projectAt(path.Dir(f), from); ok {
			owned[p] = append(owned[p], f)
		}
	}
	var got lang.Inferred
	var units []lang.Unit
	for p, m := range from {
		if at, ok := skippedAt(p); ok {
			got.Left = append(got.Left, lang.Left{Path: at, Why: leftPytestSkip})
			continue
		}
		units = append(units, inferProject(p, m, owned[p], strong[p] == "")...)
	}
	units, skipped := pytestOut(units)
	units, taken := guard(units)
	got.Units = units
	got.Left = append(got.Left, skipped...)
	got.Left = append(got.Left, taken...)
	got.Left = append(got.Left, r.noProject(files, from, weak, others)...)
	slices.SortFunc(got.Units, func(a, b lang.Unit) int { return strings.Compare(a.Path, b.Path) })
	slices.SortFunc(got.Left, func(a, b lang.Left) int {
		return cmp.Or(strings.Compare(a.Path, b.Path), strings.Compare(a.Why, b.Why))
	})
	// A directory pytest skips that two projects lie in, or that pytestOut
	// also names, is named once.
	got.Left = slices.Compact(got.Left)
	return got
}

// fromBare is the From of the project at a bare root: no manifest marks
// it, so the line naming each of its units says what did. It holds no
// slash, so its path.Dir is the root, the directory guard keys the project
// by.
const fromBare = "the repository root, which holds no manifest"

// bare reports whether the root holds no file of lang.BuildManifests or of
// Manifests and no manifest of another language the index reads (others):
// such a root is one Python project, owning each file no project below it
// owns (row 4). InferAmong asks it after the fallback pass, so a fallback
// manifest below the root still marks its project, and one at the root
// that marks none still keeps the root from being one.
func (r Resolver) bare(files, others []string) bool {
	if slices.Contains(others, ".") {
		return false
	}
	return !slices.ContainsFunc(files, func(f string) bool {
		return !strings.Contains(f, "/") && r.marksRoot(f)
	})
}

// Bare is bare's test for a caller that has listed the root alone, as the
// session brief has (lang.BareRoot): names are the names of the root's
// files, other whether a manifest of another language the index reads is
// among them (BRIEF-BARE).
func (r Resolver) Bare(names []string, other bool) bool {
	return !other && !slices.ContainsFunc(names, r.marksRoot)
}

// marksRoot reports whether name, a file at the root, keeps the root from
// being bare: a file of lang.BuildManifests or of Manifests.
func (r Resolver) marksRoot(name string) bool {
	return slices.Contains(lang.BuildManifests, name) || slices.Contains(r.Manifests(), name)
}

// projectAt is the project whose directory is dir or the nearest one above
// it, false for none: the project a file in dir belongs to, so a file in a
// project inside another belongs to the inner one alone.
func projectAt(dir string, from map[string]string) (string, bool) {
	for {
		if _, ok := from[dir]; ok {
			return dir, true
		}
		if dir == "." || dir == "/" {
			return "", false
		}
		dir = path.Dir(dir)
	}
}

// holders is each directory dirs holds as a key and each directory above
// one, "." among them.
func holders(dirs map[string]string) map[string]bool {
	out := map[string]bool{}
	for k := range dirs {
		for d := k; !out[d]; d = path.Dir(d) {
			out[d] = true
			if d == "." || d == "/" {
				break
			}
		}
	}
	return out
}

// shallowFirst orders directories by depth, then by name, so each is
// decided after every directory above it.
func shallowFirst(a, b string) int {
	return cmp.Or(cmp.Compare(depth(a), depth(b)), strings.Compare(a, b))
}

// depth is how many names below the root dir lies, "." being 0.
func depth(dir string) int {
	if dir == "." {
		return 0
	}
	return strings.Count(dir, "/") + 1
}

// The words of an inferred unit's rule: its shape, then its place.
const (
	shapePackage = "a package (a directory holding __init__.py)"
	shapeDir     = "a directory of .py files with no __init__.py directly in it"
	shapeFile    = "a .py file"
	placeAt      = "at the project's directory"
	placeSrc     = "in the project's src directory"
	placeOutside = "outside the project's src directory"
)

// inferProject is the units of the project at p, whose manifest is from,
// out of files, the files it owns: each name directly under its modules'
// root that a module is imported by, a package, a directory of .py files
// that is no package, and a .py file but the setup.py manifest and an
// __init__.py; and, when the modules start at src, each such name outside
// src, its modules starting at p. A package under the modules' root yields
// only when a fallback manifest marks the project; every other unit yields.
func inferProject(p, from string, files []string, fallback bool) []lang.Unit {
	rels := make([]string, 0, len(files))
	src := false
	for _, f := range files {
		rel := f
		if p != "." {
			rel = strings.TrimPrefix(f, p+"/")
		}
		rels = append(rels, rel)
		parts := strings.Split(rel, "/")
		src = src || len(parts) == 3 && parts[0] == "src" && parts[2] == "__init__.py"
	}
	modRoot, place := p, placeAt
	if src {
		modRoot, place = path.Join(p, "src"), placeSrc
	}
	pkgs, pyDirs, mods := map[string]bool{}, map[string]bool{}, map[string]bool{}
	outside, outPkg := map[string]bool{}, map[string]bool{} // each first name of a .py path outside src: true for a directory; true for one holding __init__.py
	for _, rel := range rels {
		py := strings.HasSuffix(rel, ".py")
		if src {
			var ok bool
			if rel, ok = strings.CutPrefix(rel, "src/"); !ok {
				if first, rest, dir := strings.Cut(rel, "/"); py && rel != "setup.py" && rel != "__init__.py" {
					outside[first] = dir
					outPkg[first] = outPkg[first] || rest == "__init__.py"
				}
				continue
			}
		}
		parts := strings.Split(rel, "/")
		switch {
		case len(parts) == 1 && py && (src || rel != "setup.py") && rel != "__init__.py":
			mods[rel] = true
		case len(parts) == 2 && parts[1] == "__init__.py":
			pkgs[parts[0]] = true
		case len(parts) >= 2 && py:
			pyDirs[parts[0]] = true
		}
	}
	var us []lang.Unit
	add := func(root, name, module, shape, place string, yields bool) {
		us = append(us, lang.Unit{Path: path.Join(root, name), ModRoot: root, Modules: []string{module},
			From: from, Rule: shape + " " + place, Yields: yields})
	}
	for d := range pkgs {
		add(modRoot, d, d, shapePackage, place, fallback)
	}
	for d := range pyDirs {
		if !pkgs[d] {
			add(modRoot, d, d, shapeDir, place, true)
		}
	}
	for f := range mods {
		add(modRoot, f, strings.TrimSuffix(f, ".py"), shapeFile, place, true)
	}
	for name, dir := range outside {
		switch {
		case !dir:
			add(p, name, strings.TrimSuffix(name, ".py"), shapeFile, placeOutside, true)
		case outPkg[name]:
			add(p, name, name, shapePackage, placeOutside, true)
		default:
			add(p, name, name, shapeDir, placeOutside, true)
		}
	}
	return us
}

// guard is units less each that yields whose module another unit of its
// project, the directory of the manifest that marks it (the root for
// fromBare), already owns, and
// those left out, each naming the owner; a unit of another project owning
// the same module takes nothing from it. The units that do not yield come
// first, so one that yields never displaces one, then those that do, in
// path order; of two that do not, both stay, as before.
func guard(units []lang.Unit) ([]lang.Unit, []lang.Left) {
	slices.SortFunc(units, func(a, b lang.Unit) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), strings.Compare(a.Path, b.Path))
	})
	owner := map[[2]string]string{} // a project's directory and a module: the unit that owns it
	var kept []lang.Unit
	var left []lang.Left
	for _, u := range units {
		m := u.Modules[0]
		k := [2]string{path.Dir(u.From), m}
		if o, ok := owner[k]; ok && u.Yields {
			left = append(left, lang.Left{Path: u.Path, Why: lang.LeftNameTaken + " (" + m + ", owned by " + o + ")"})
			continue
		}
		if _, ok := owner[k]; !ok {
			owner[k] = u.Path
		}
		kept = append(kept, u)
	}
	return kept, left
}

// rank is 1 for a unit that yields, 0 for one that does not.
func rank(u lang.Unit) int {
	if u.Yields {
		return 1
	}
	return 0
}

// pytestSkips is the directories a default pytest run does not enter (its
// norecursedirs, as its fnmatch patterns) that the index's walk enters: the
// walk already skips dot directories, node_modules, __pycache__ and
// environments. It is the one list read for a unit that yields, for a
// project's directory (skippedAt) and, through TestNames, for the test gate's
// walk, and leftPytestSkip names it.
var pytestSkips = []string{"build", "dist", "venv", "*.egg"}

// leftPytestSkip is why a unit that yields is left out when pytestSkips
// names its directory, and why a project is when it names a directory at or
// above the project's (skippedAt).
const leftPytestSkip = "a directory pytest skips by default (build, dist, venv or a name ending .egg)"

// pytestSkipped reports whether pytestSkips names a directory named name.
func pytestSkipped(name string) bool {
	return slices.ContainsFunc(pytestSkips, func(p string) bool {
		ok, _ := path.Match(p, name) // each pattern is well formed
		return ok
	})
}

// skippedAt is the shallowest directory at or above dir, a project's slash
// path, whose name pytestSkips names, false for none: a default pytest run
// enters no project there, as the go tool leaves a module under testdata out
// of ./..., so a source package unpacked in dist is no second copy of the
// project's own. The root is never one.
func skippedAt(dir string) (string, bool) {
	for _, d := range chain(dir) {
		if d != "." && pytestSkipped(path.Base(d)) {
			return d, true
		}
	}
	return "", false
}

// pytestOut is units less each that yields whose directory pytestSkips
// names, and those left out, named. A file unit's name ends .py, which no
// pattern matches, so only a directory is left out; a unit that does not
// yield stays, as before.
func pytestOut(units []lang.Unit) ([]lang.Unit, []lang.Left) {
	var kept []lang.Unit
	var left []lang.Left
	for _, u := range units {
		if u.Yields && pytestSkipped(path.Base(u.Path)) {
			left = append(left, lang.Left{Path: u.Path, Why: leftPytestSkip})
			continue
		}
		kept = append(kept, u)
	}
	return kept, left
}

// What this rule checked for source in no project, after its opener: that
// no manifest is at or above the path, or, where a fallback one is, why
// each such marks none, the names from Manifests and Fallbacks in their
// order. fallbackGlue is the one constant for that case's words.
const (
	dirOpener    = ".py files under it"
	fileOpener   = "a .py file"
	noneDirGlue  = ", and no %s in it or any directory above it"
	noneFileGlue = ", and no %s in its directory or any directory above it"
	fallbackGlue = "; each %s at or above it marks no project, because a %s sits under that manifest's directory"
)

// noProject is each .py file in no project, left out under the shallowest
// directory above it that holds no project at or below it, a Python one or
// one of another language at others, or by itself when each one above it
// holds one, each path once; so "." is named only where no language's
// project is anywhere. A manifest at or above such a path that marked a
// project would put the path in it, so no other than a fallback is there,
// and a fallback one there marks none only for one below it that is no
// fallback: the words say which holds.
func (r Resolver) noProject(files []string, from, weak map[string]string, others []string) []lang.Left {
	marked := maps.Clone(from) // each directory holding a project of a language the index reads
	for _, d := range others {
		if _, ok := marked[d]; !ok {
			marked[d] = ""
		}
	}
	held := holders(marked)
	seen := map[string]bool{}
	var out []lang.Left
	for _, f := range files {
		if _, ok := projectAt(path.Dir(f), from); ok || !strings.HasSuffix(f, ".py") {
			continue
		}
		at, top := f, path.Dir(f) // the path named, and the directory its words look from
		for _, d := range chain(path.Dir(f)) {
			if !held[d] {
				at, top = d, d
				break
			}
		}
		if seen[at] {
			continue
		}
		seen[at] = true
		fb := slices.ContainsFunc(chain(top), func(d string) bool { return weak[d] != "" })
		out = append(out, lang.Left{Path: at, Why: lang.LeftNoProject + " (" + r.noProjectChecked(at != f, fb) + ")"})
	}
	return out
}

// noProjectChecked is what noProject checked for a directory or a file,
// with a fallback manifest at or above it or none.
func (r Resolver) noProjectChecked(dir, fallback bool) string {
	opener, none := fileOpener, noneFileGlue
	if dir {
		opener, none = dirOpener, noneDirGlue
	}
	if !fallback {
		return opener + fmt.Sprintf(none, orList(r.Manifests()))
	}
	var others []string
	for _, m := range r.Manifests() {
		if !slices.Contains(r.Fallbacks(), m) {
			others = append(others, m)
		}
	}
	return opener + fmt.Sprintf(fallbackGlue, orList(r.Fallbacks()), orList(others))
}

// chain is dir and each directory above it, from "." down.
func chain(dir string) []string {
	var out []string
	for {
		out = append(out, dir)
		if dir == "." || dir == "/" {
			break
		}
		dir = path.Dir(dir)
	}
	slices.Reverse(out)
	return out
}

// orList is names as a person reads a list of them: commas, then "or"
// before the last.
func orList(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
}
