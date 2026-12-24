package treesit

import (
	"path"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// place is where the file whose imports are resolved stands: its path less
// its suffix, the unit it is in, every unit, and the package it states.
type place struct {
	stem, unit string
	units      []string
	pkg        string
}

// dir is the file's directory.
func (p place) dir() string { return path.Dir(p.stem) }

// imported is the ids the file's imports end at, each once and in the order
// written: the module of a file of the repository, or a unit by the name
// its manifest gives it. An import of neither, a library's, ends at none,
// and so does one of the file itself.
func (r Resolver) imported(sp *spec, at place, f File) []graph.ID {
	if r.Modules == nil {
		return nil
	}
	own := r.module(sp, at.unit, at.stem)
	seen := map[graph.ID]bool{own: true, graph.UnitID(r.Of, at.unit): true}
	var out []graph.ID
	add := func(id graph.ID) {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, im := range f.Imports {
		if len(im.Spec) > maxSpecBytes {
			continue // no path of a repository: one a reader took whole from a string
		}
		if u, ok := r.named(im.Spec); ok {
			add(graph.UnitID(r.Of, u))
			continue
		}
		for _, alts := range sp.targets(im, at) {
			if stem, ok := r.first(sp, alts); ok {
				if u, ok := unitOf(r.Units, stem); ok {
					add(r.module(sp, u, stem))
				}
			}
		}
	}
	return out
}

// maxSpecBytes is how long the path of an import may be. Each place a path
// may lie at is spelled as long as the path (targets), for every import of
// it, and a use that shares one path among the names in its braces spells it
// once for each of them; no file of a repository lies at a path so long. A
// longer one is no import: the readers that spell a path token by token keep
// none (spelling, reader.imports), and one a reader took whole, as a string
// is, ends nowhere (imported).
const maxSpecBytes = 4096

// spelling is a name spelled token by token, as the path of an import is. It
// is held to maxSpecBytes, past which it is no name and spells "": joined as
// strings, each token would copy what the ones before it spelled.
type spelling struct {
	b    strings.Builder
	over bool
}

// add spells text after what is spelled.
func (s *spelling) add(text string) {
	if s.over = s.over || s.b.Len()+len(text) > maxSpecBytes; !s.over {
		s.b.WriteString(text)
	}
}

// String is the name spelled, "" for none and for one past maxSpecBytes.
func (s *spelling) String() string {
	if s.over {
		return ""
	}
	return s.b.String()
}

// imports keeps an import of the path spec read at line, and reports whether
// it did. It keeps none of no path or of one past maxSpecBytes, and none once
// the paths kept would spell more than a file may hold (maxSourceBytes): the
// names in a use's braces each spell the path before the braces again, so a
// file of them spells its own length many times over. The first import there
// is no room for ends them, and the file's imports say less, never wrong.
func (r *reader) imports(spec string, line int) bool {
	if spec == "" || len(spec) > maxSpecBytes {
		return false
	}
	if r.spelled+len(spec) > maxSourceBytes {
		r.spelled = maxSourceBytes
		return false
	}
	r.spelled += len(spec)
	r.f.Imports = append(r.f.Imports, Import{Spec: spec, Line: line})
	return true
}

// maxSegments is how many parts of an import's path are read, from its
// first. Each part is one more prefix of the path to try (named, targetsRust,
// targetsJava) or one more directory to climb, each as long as the path, so
// a path of a file's length would cost its square; and no file of a
// repository lies as many directories deep. A longer import ends where its
// first maxSegments parts do, or nowhere.
const maxSegments = 64

// segments is the parts of spec that sep divides, the first maxSegments of
// them.
func segments(spec, sep string) []string {
	parts := strings.SplitN(spec, sep, maxSegments+1)
	return parts[:min(len(parts), maxSegments)]
}

// named is the unit whose manifest gives it the name spec starts with.
func (r Resolver) named(spec string) (string, bool) {
	if strings.Count(spec, "/") >= maxSegments {
		spec = strings.Join(segments(spec, "/"), "/")
	}
	for name := spec; name != "." && name != "/" && name != ""; name = path.Dir(name) {
		if u, ok := r.Names[name]; ok {
			return u, true
		}
	}
	return "", false
}

// first is the first of alts that is a file's path less its suffix, or the
// directory of a file that is its directory's own module.
func (r Resolver) first(sp *spec, alts []string) (string, bool) {
	for _, c := range alts {
		if c == ".." || strings.HasPrefix(c, "../") || strings.HasPrefix(c, "/") {
			continue // outside the root
		}
		if r.Modules(c) {
			return c, true
		}
		if sp.index != "" {
			if in := path.Join(c, sp.index); r.Modules(in) {
				return in, true
			}
		}
	}
	return "", false
}

// module is the id of the module the file at stem is, in the unit u. No
// node carries it: the file declares it, and an import ends at it, so an
// importer reaches the file at depth 2.
func (r Resolver) module(sp *spec, u, stem string) graph.ID {
	return graph.SymID(r.Of, u, "mod", inUnit(sp, u, stem))
}

// inUnit is the name of the module at stem within the unit u: its path
// there, and of a file that is its directory's own module, the directory's.
func inUnit(sp *spec, u, stem string) string {
	if u != "." {
		stem = strings.TrimPrefix(stem, u+"/")
	}
	if sp.index != "" {
		stem = strings.TrimSuffix(stem, "/"+sp.index)
	}
	return stem
}

// targetsTS is where a TypeScript or JavaScript import may lie: a relative
// path from the file, as written and less the suffix of what it compiles
// to; and an alias of the kind bundlers set up, in the unit's src or in the
// unit. Any other name is a package's.
func targetsTS(im Import, at place) [][]string {
	if rest, ok := strings.CutPrefix(im.Spec, "@/"); ok {
		return [][]string{{path.Join(at.unit, "src", rest), path.Join(at.unit, rest)}}
	}
	if im.Spec != "." && im.Spec != ".." && !strings.HasPrefix(im.Spec, "./") && !strings.HasPrefix(im.Spec, "../") {
		return nil
	}
	to := path.Join(at.dir(), im.Spec)
	for _, s := range [...]string{".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts"} {
		if less, ok := strings.CutSuffix(to, s); ok {
			return [][]string{{to, less}}
		}
	}
	return [][]string{{to}}
}

// targetsPython is where a Python import may lie: under the unit or its src
// directory, or, for one with leading dots, a package up for each dot past
// the first. A name taken from a module is a module of its own or it is
// the module's.
func targetsPython(im Import, at place) [][]string {
	rest := strings.TrimLeft(im.Spec, ".")
	bases := []string{at.unit, path.Join(at.unit, "src")}
	if dots := len(im.Spec) - len(rest); dots > 0 {
		if dots > maxSegments {
			return nil
		}
		d := at.dir()
		for ; dots > 1; dots-- {
			d = path.Join(d, "..")
		}
		bases = []string{d}
	}
	var mods []string
	for _, b := range bases {
		mods = append(mods, path.Join(b, strings.ReplaceAll(rest, ".", "/")))
	}
	if len(im.Names) == 0 {
		return [][]string{mods}
	}
	var out [][]string
	for _, n := range im.Names {
		var alts []string
		for _, m := range mods {
			alts = append(alts, path.Join(m, n))
		}
		out = append(out, append(alts, mods...))
	}
	return out
}

// targetsRust is where a Rust path may lie: from the crate's root, the
// file's own module or the one above it, its longest part that is a file,
// and the module it starts from where none is. A path that starts with a
// name is another crate's.
func targetsRust(im Import, at place) [][]string {
	src := path.Join(at.unit, "src")
	dir := at.stem // what the file's own modules lie in
	switch path.Base(dir) {
	case "mod", "lib", "main":
		dir = path.Dir(dir)
	}
	parts := segments(im.Spec, "::")
	switch parts[0] {
	case "crate":
		dir = src
	case "self":
	case "super":
		dir = path.Join(dir, "..")
	default:
		return nil
	}
	parts = parts[1:]
	for len(parts) > 0 && parts[0] == "super" {
		dir, parts = path.Join(dir, ".."), parts[1:]
	}
	var alts []string
	for n := len(parts); n >= 0; n-- {
		alts = append(alts, path.Join(dir, strings.Join(parts[:n], "/")))
	}
	if dir == src {
		alts = append(alts, path.Join(src, "lib"), path.Join(src, "main"))
	}
	return [][]string{alts}
}

// targetsJava is where a Java import may lie: under the directory the
// file's own packages start at, or that of any unit by the layout the build
// tools share, by its longest part that is a file, as the class around an
// inner one or a static name is.
func targetsJava(im Import, at place) [][]string {
	roots := []string{at.dir()}
	if pkg := strings.ReplaceAll(at.pkg, ".", "/"); at.dir() == pkg {
		roots[0] = "."
	} else if root, ok := strings.CutSuffix(at.dir(), "/"+pkg); ok {
		roots[0] = root
	}
	roots = append(roots, path.Join(at.unit, "src/main/java"))
	for _, u := range at.units {
		if u != at.unit {
			roots = append(roots, path.Join(u, "src/main/java"))
		}
	}
	parts := segments(strings.TrimSuffix(im.Spec, ".*"), ".")
	var alts []string
	for n := len(parts); n > 0; n-- {
		for _, root := range roots {
			alts = append(alts, path.Join(root, strings.Join(parts[:n], "/")))
		}
	}
	return [][]string{alts}
}

// targetsPHP is where a PHP import may lie. A path a file requires lies
// from the file's directory or the unit's. A class's name lies by the rule
// that maps the file's own namespace to its directory (PSR-4), read from
// the two as they stand; a name outside that namespace is tried by the
// layouts projects share, the first part in lower case as a directory, or
// src holding what follows the first or the second.
func targetsPHP(im Import, at place) [][]string {
	if less, ok := strings.CutSuffix(im.Spec, ".php"); ok {
		return [][]string{{path.Join(at.dir(), less), path.Join(at.unit, less)}}
	}
	name := strings.Split(im.Spec, `\`)
	var alts []string
	if at.pkg != "" {
		ns, dir := strings.Split(at.pkg, `\`), strings.Split(at.dir(), "/")
		for len(ns) > 0 && len(dir) > 0 && ns[len(ns)-1] == dir[len(dir)-1] {
			ns, dir = ns[:len(ns)-1], dir[:len(dir)-1]
		}
		if len(name) > len(ns) && strings.Join(name[:len(ns)], `\`) == strings.Join(ns, `\`) {
			alts = append(alts, path.Join(strings.Join(dir, "/"), strings.Join(name[len(ns):], "/")))
		}
	}
	if len(name) > 1 {
		alts = append(alts, path.Join(at.unit, strings.ToLower(name[0]), strings.Join(name[1:], "/")),
			path.Join(at.unit, "src", strings.Join(name[1:], "/")))
	}
	if len(name) > 2 {
		alts = append(alts, path.Join(at.unit, "src", strings.Join(name[2:], "/")))
	}
	return [][]string{alts}
}

// targetsRuby is where a Ruby file may lie: beside the file for a path that
// starts with a dot, else in the unit's lib or in the unit.
func targetsRuby(im Import, at place) [][]string {
	spec := strings.TrimSuffix(im.Spec, ".rb")
	if strings.HasPrefix(spec, ".") {
		return [][]string{{path.Join(at.dir(), spec)}}
	}
	return [][]string{{path.Join(at.unit, "lib", spec), path.Join(at.unit, spec)}}
}

// targetsCpp is where a C or C++ header may lie: from the file's directory
// for one in quotes, then in the unit's include, its src and the unit. One
// with no suffix is the standard library's.
func targetsCpp(im Import, at place) [][]string {
	spec := strings.Trim(im.Spec, "<>")
	less := strings.TrimSuffix(spec, path.Ext(spec))
	if less == spec {
		return nil
	}
	alts := []string{path.Join(at.unit, "include", less), path.Join(at.unit, "src", less), path.Join(at.unit, less)}
	if spec == im.Spec {
		alts = append([]string{path.Join(at.dir(), less)}, alts...)
	}
	return [][]string{alts}
}
