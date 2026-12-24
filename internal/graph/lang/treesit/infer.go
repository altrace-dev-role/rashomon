package treesit

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/graph/lang"
)

// The words of an inferred unit's rule.
const (
	ruleNearest   = "a project (the nearest manifest at or above its source)"
	ruleOutermost = "a project (the topmost manifest above its source)"
	ruleBare      = "the repository, one project"
	fromBare      = "the repository root, which holds no manifest"
)

// Infer is InferAmong with no project of another language.
func (r Resolver) Infer(files []string) lang.Inferred { return r.InferAmong(files, nil) }

// InferAmong is the language's units under a root with no configuration, by
// the layout alone: no manifest is parsed. A unit is the directory of the
// manifest nearest above a source file, or the topmost where the language's
// tools put one in every directory (spec.outermost); a manifest over no
// source marks none. A root that holds no manifest of any language is one
// project, of the files no project below it owns. Any other source is in no
// project, and is left out under the shallowest directory above it that
// holds no project of a language the index reads (others is the directory
// of each manifest of the others).
func (r Resolver) InferAmong(files, others []string) lang.Inferred {
	sp := specOf(r.Of)
	if sp == nil {
		return lang.Inferred{}
	}
	marks := map[string]string{} // a directory: the first manifest in it
	bare := !slices.Contains(others, ".")
	for _, f := range files {
		if underTestdata(f) {
			continue
		}
		name, d := path.Base(f), path.Dir(f)
		if d == "." && slices.Contains(lang.BuildManifests, name) {
			bare = false
		}
		if slices.Contains(sp.manifests, name) && (marks[d] == "" || f < marks[d]) {
			marks[d] = f
			bare = bare && d != "."
		}
	}
	units := map[string]lang.Unit{}
	var loose []string
	for _, f := range files {
		if underTestdata(f) || sp.suffix(f) == "" {
			continue
		}
		d, ok := projectOf(path.Dir(f), marks, sp.outermost)
		switch {
		case ok && sp.outermost:
			units[d] = lang.Unit{Path: d, ModRoot: d, From: marks[d], Rule: ruleOutermost}
		case ok:
			units[d] = lang.Unit{Path: d, ModRoot: d, From: marks[d], Rule: ruleNearest}
		case bare:
			units["."] = lang.Unit{Path: ".", ModRoot: ".", From: fromBare, Rule: ruleBare}
		default:
			loose = append(loose, f)
		}
	}
	var got lang.Inferred
	for _, u := range units {
		got.Units = append(got.Units, u)
	}
	slices.SortFunc(got.Units, func(a, b lang.Unit) int { return strings.Compare(a.Path, b.Path) })
	got.Left = noProject(sp, loose, marks, others)
	return got
}

// underTestdata reports whether p lies under a Go testdata directory, matching
// gopg and pylite so fixture manifests never become inferred repository units.
func underTestdata(p string) bool {
	return slices.Contains(strings.Split(path.Dir(p), "/"), "testdata")
}

// projectOf is the directory of the project a file in dir belongs to: of
// those at or above it that marks holds, the nearest, or the topmost.
func projectOf(dir string, marks map[string]string, outermost bool) (string, bool) {
	at, ok := "", false
	for _, d := range chain(dir) {
		if marks[d] != "" {
			at, ok = d, true
			if outermost {
				break
			}
		}
	}
	return at, ok
}

// chain is dir and each directory above it, from "." down.
func chain(dir string) []string {
	out := []string{dir}
	for dir != "." && dir != "/" {
		dir = path.Dir(dir)
		out = append(out, dir)
	}
	slices.Reverse(out)
	return out
}

// noProject is the source files loose, each under the shallowest directory
// above it with no project at or below it, or by itself where each one
// holds one; each path once, in order.
func noProject(sp *spec, loose []string, marks map[string]string, others []string) []lang.Left {
	held := map[string]bool{}
	for d := range marks {
		for _, up := range chain(d) {
			held[up] = true
		}
	}
	for _, d := range others {
		for _, up := range chain(d) {
			held[up] = true
		}
	}
	why := lang.LeftNoProject + " (no " + strings.Join(sp.manifests, " or ") + " at or above it)"
	var out []lang.Left
	seen := map[string]bool{}
	for _, f := range loose {
		at := f
		for _, d := range chain(path.Dir(f)) {
			if !held[d] {
				at = d
				break
			}
		}
		if !seen[at] {
			seen[at] = true
			out = append(out, lang.Left{Path: at, Why: why})
		}
	}
	slices.SortFunc(out, func(a, b lang.Left) int { return strings.Compare(a.Path, b.Path) })
	return out
}

// LeftOut names a directory a tool wrote, by a file that tool leaves in it
// (lang.Leaver): the packages a package manager installed, or what a build
// wrote. It stats that one name, follows no link and reads no file.
func (r Resolver) LeftOut(root, rel string) (string, bool) {
	mark, why := "", lang.LeftBuildOutput
	switch r.Of {
	case "php":
		// The file is written by hand too, so the directory's name counts.
		if path.Base(rel) != "vendor" {
			return "", false
		}
		mark, why = "autoload.php", lang.LeftEnvironment
	case "rust":
		mark = "CACHEDIR.TAG"
	case "cpp":
		mark = "CMakeCache.txt"
	default:
		return "", false
	}
	fi, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel), mark))
	if err != nil || !fi.Mode().IsRegular() {
		return "", false
	}
	return why + " (holds " + mark + ")", true
}
