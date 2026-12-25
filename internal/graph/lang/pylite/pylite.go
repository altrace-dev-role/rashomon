// Package pylite is the reduced Python extractor: one file, read in
// process, no interpreter. It sees definitions and their signatures,
// module constants, imports, and calls by name with their argument count.
// It copies no text of a value, a default, an annotation, a keyword
// argument or a string literal into a record: a signature names its
// parameters only, and a constant is its name and its line. The inside of
// every string and every comment is blanked before any line is read
// (blank.go), so what a string or a comment holds reaches no record but a
// table's name (sqltable.go) and a contract's path or topic (contracts.go). It
// resolves a callee to a symbol only when the name is defined in the same
// module or imported from a module in a known unit, or is a method of a
// class a file it read declares, called on a local every binding of which
// constructs a class it read, or on a self attribute every binding of
// which, None aside, does: an edge to each such class's method, at a lower
// value when there are several. A method a class does not define is looked
// up through its bases in Python's method order, as far as each base is a
// class it read, at the lower value. A call is followed at the lower value
// too through a parameter annotated with one class name, a class body's
// field annotated with one, a parameter of __init__ for which the
// constructor calls of the files read pass constructed classes, and a local
// set to a call of a def whose return annotation is one class name. Anything
// else is left out rather than guessed. It is the Overlay half of
// lang.Resolver and, in this slice, also the Extract half.
package pylite

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang"
	"github.com/altrace-dev-role/rashomon/internal/rootio"
)

// Lang is the language namespace pylite writes under.
const Lang = "py"

// Name is the language's name in a line printed to the person (lang.Named);
// Lang stays the key of every record, file name and marker.
const Name = "Python"

// provExtractor and provVersion are the provenance of every record pylite
// writes and the one source of the string Producer states: an index header
// names the producer of its py records as the two joined by a slash. The
// third version writes no text of a value, a default, an annotation, a
// keyword argument or a string literal, and no record from a string
// literal; an index an earlier version wrote may hold such text. The fourth
// version reads a call that directly follows the open paren of another
// call, writes the line each def's body ends on, and reads a lambda's
// commas as its own, so a sig, a def's bounds and a call's argc count a
// lambda once; an index the third version wrote split it. The fifth
// version reads a from-import of a module as an import of that module, so
// a call through it is a call edge and no references edge names a symbol
// for it; an index the fourth version wrote lacks those edges. The sixth
// version resolves an import to the unit that owns its top-level name in
// the importing file's own project first, and to none where two units of
// that project, or two elsewhere and none in it, own the name (owner); an
// index the fifth version wrote may hold edges into another project's unit
// of that name. The seventh version ends a def's header at the first colon
// outside every bracket on the logical line its parameters close on, so a
// return annotation may span lines; an index the sixth version wrote
// refused such a file. The eighth version follows x.m(), where every
// binding of the local x in the def is a constructor of one class, to that
// class's method m, and self.a.m(), where every binding of the attribute a
// in the class body and in each method is a constructor of a class or None,
// to method m of each such class, when a file the index read declares the
// class and its body defines m; more than one such class gives an edge to
// each at a lower value. An index the seventh version wrote lacks those
// edges. The ninth version reads each class's bases and orders its methods
// as Python does (C3), as far as each base is a class a file the index
// read declares: self.m() and cls.m() where the class does not define m,
// and super().m(), reach the method m of the first class past it in that
// order that defines m, and the reads of the eighth version follow the
// order too, so a binding or a method in a base counts. A local x whose
// bindings are constructors of more than one class reaches method m of
// each, as self.a does. An edge to one of several classes, or whose method
// or binding lies past the class itself, is at the lower value. An index
// the eighth version wrote lacks those edges. The tenth version reads a
// parameter's annotation when it is one dotted name: x.m() on a parameter
// x so annotated, and self.a.m() where a is set to such a parameter or a
// class body annotates a with one name and sets no value, as a dataclass
// field does, reach method m of that class. self.a set in __init__ to a
// parameter with no annotation reaches method m of each class the calls of
// the class in the files read pass for it, as a constructor or as a local
// every binding of which is one. Every such edge is at the lower value. An
// index the ninth version wrote lacks those edges. The eleventh version
// reads a table's name from a SQL string (sqltable.go): in a string that
// stands as a value and whose first word is SELECT, INSERT, UPDATE or
// DELETE in capitals, the plain name right after FROM, JOIN, INSERT's INTO
// or UPDATE is a table the def around the string, or its file, writes
// (after INSERT's INTO, UPDATE or DELETE's FROM) or reads. No other word of
// a string is kept. An index the tenth version wrote lacks those edges. The
// twelfth version reads contracts (contracts.go): the path of a route a
// decorator serves or a client's call requests, and the topic of an event
// published or taken, each a literal that is a call's whole first argument;
// it also refuses a file whose brackets nest deeper than maxBrackets. An
// index the eleventh version wrote lacks those edges. The thirteenth
// version reads a def nested in a def's body as a scope of its own
// (closure.go): its parameters are no longer names of the outer def, a
// parameter of it annotated with one class name reaches that class's
// methods, and a name it does not bind is the one the def around it binds. A
// name set to a call of a def whose return annotation is one class name, or
// bound to such a call by a with statement, reaches that class's methods at
// the lower value. Every edge is still the outer def's. An index the
// twelfth version wrote lacks those edges. The fourteenth version reads a
// nested def's header on past a default whose call spans lines, so the calls
// of the defaults after its close are read too. An index the thirteenth
// version wrote lacks those edges.
const (
	provExtractor = "pylite"
	provVersion   = "15"
)

// ErrParse is the refusal for content the reduced extractor cannot read:
// a bracket that does not balance, or a def with no colon. No records are
// written for the file. Overlay returns the refusal as an error that is
// ErrParse to errors.Is and carries the line it stopped at; Extract goes
// on past the file and names it among the graph.Refusals it returns.
var ErrParse = errors.New("pylite: content not parsed")

// parseError is one parse refusal: the 1-based line the reader stopped at
// and why, in words a person can act on. It is ErrParse to errors.Is.
type parseError struct {
	line int
	why  string
}

func (e parseError) Error() string { return fmt.Sprintf("%v: line %d: %s", ErrParse, e.line, e.why) }

// Is makes a parse refusal match ErrParse.
func (e parseError) Is(target error) bool { return target == ErrParse }

// Unit is one Python unit: the directory that holds it, and the prefix
// stripped from a file's path before it is read as a dotted module name.
type Unit struct {
	Path    string
	ModRoot string
}

// Resolver is the language's lang.Resolver. Owners maps a top-level module
// name to the path of every unit that owns it, in configuration order, so
// an import can be followed across units to the unit owner picks; Modules
// maps a name to one unit path, the map an import follows where Owners is
// nil. IsModule reports whether a dotted name is a module file of a unit,
// the owner an import of it resolves to (a .py file or a package's
// __init__.py under that unit's module root): Extract sets it from the
// files it is given when it is nil, and a hook sets it from the files
// under its root (ModuleUnder). Nil reads no name as a module.
type Resolver struct {
	Units    []Unit
	Modules  map[string]string
	Owners   map[string][]string
	IsModule func(owner, mod string) bool
}

// project is the directory of the project a unit is part of, read from its
// module root alone: the module root, cleaned, less a last "/src", and "."
// for a module root of "", "." or "src". Inference sets every unit's module
// root to its project's directory or that directory's src, so for an
// inferred configuration this is the project's directory, but for a
// project whose directory is itself named src: a module root at that
// directory reads as the directory above it.
func project(u Unit) string {
	root := path.Clean(u.ModRoot)
	if root == "src" {
		return "."
	}
	return strings.TrimSuffix(root, "/src")
}

// ProjectDir is project(u) for a caller outside the package: the Stop's
// Python platform rows place a test run at it (parity row 6).
func ProjectDir(u Unit) string { return project(u) }

// owner is the path of the unit an import of mod, from a file of unit
// from, resolves to, by mod's top-level name. With Owners nil it is the
// unit Modules names. Otherwise it is from itself when from owns the name,
// as every relative import and every import of the file's own package
// does; else the one owner in from's project; else the only owner there
// is, a library another project holds. Two owners in from's project, or
// two elsewhere and none in it, is none: the import writes no edge and no
// call resolves through it, rather than one guessed.
func (r Resolver) owner(from Unit, mod string) (string, bool) {
	top := strings.SplitN(mod, ".", 2)[0]
	if r.Owners == nil {
		up, known := r.Modules[top]
		return up, known
	}
	owners := r.Owners[top]
	switch {
	case slices.Contains(owners, from.Path):
		return from.Path, true
	case len(owners) == 1:
		return owners[0], true
	}
	home, n := "", 0
	for _, o := range owners {
		if u, ok := r.unitAt(o); ok && project(u) == project(from) {
			home, n = o, n+1
		}
	}
	if n != 1 {
		return "", false
	}
	return home, true
}

// unitAt is the first unit whose Path is p.
func (r Resolver) unitAt(p string) (Unit, bool) {
	for _, u := range r.Units {
		if u.Path == p {
			return u, true
		}
	}
	return Unit{}, false
}

// isModule is IsModule of the unit an import of mod from a file of unit
// from resolves to (owner), false when IsModule is nil or the import
// resolves to no unit.
func (r Resolver) isModule(from Unit, mod string) bool {
	if r.IsModule == nil {
		return false
	}
	up, known := r.owner(from, mod)
	return known && r.IsModule(up, mod)
}

// moduleFiles are the two files that can hold module mod of unit u, clean
// slash paths under u's module root ("" and "." both the root's own
// directory, as inference writes "." for a project there): mod's .py file
// and its package's __init__.py.
func moduleFiles(u Unit, mod string) [2]string {
	rel := path.Join(u.ModRoot, strings.ReplaceAll(mod, ".", "/"))
	return [2]string{rel + ".py", rel + "/__init__.py"}
}

// moduleSet is the IsModule of files: the check ModuleUnder makes on disk,
// made against the files given instead, so Build and a hook answer alike.
// mod is a module of owner when one of its moduleFiles under a unit whose
// Path is owner is among files.
func (r Resolver) moduleSet(files []string) func(owner, mod string) bool {
	set := make(map[string]bool, len(files))
	for _, rel := range files {
		set[rel] = true
	}
	byPath := map[string][]Unit{}
	for _, u := range r.Units {
		byPath[u.Path] = append(byPath[u.Path], u)
	}
	return func(owner, mod string) bool {
		for _, u := range byPath[owner] {
			for _, cand := range moduleFiles(u, mod) {
				if set[cand] {
					return true
				}
			}
		}
		return false
	}
}

// ModuleUnder is the IsModule of a hook under root, for the units of r:
// mod is a module of owner when its file, or its package's __init__.py, is
// a regular file under the module root of a unit whose Path is owner. It
// reads no file, only its mode.
func ModuleUnder(root string, r Resolver) func(owner, mod string) bool {
	return func(owner, mod string) bool {
		for _, u := range r.Units {
			if u.Path != owner {
				continue
			}
			for _, cand := range moduleFiles(u, mod) {
				if fi, err := os.Lstat(filepath.Join(root, filepath.FromSlash(cand))); err == nil && fi.Mode().IsRegular() {
					return true
				}
			}
		}
		return false
	}
}

// Lang is "py".
func (Resolver) Lang() string { return Lang }

// Name is "Python".
func (Resolver) Name() string { return Name }

// Producer is the string this version of the reader writes into an index
// header as the producer of its py records (lang.Versioned): an index whose
// header names any other is read as holding no py records.
func (Resolver) Producer() string { return provExtractor + "/" + provVersion }

// SessionKeptScope is the first consent scope whose screen names a .py file
// among what a yes keeps of a session's edits ("for each Write, Edit or
// MultiEdit there of a file in a language the index of that repository was
// built to read"): under a yes below it a .py edit keeps nothing in the
// session graph log, whatever a later screen says.
const SessionKeptScope = 9

// sessionKeptAttrs is what the session graph log holds of a .py group's
// records (lang.KeptFrom), each a name the screen of SessionKeptScope
// states: the file's SHA-256 and module, each declaration's kind and line,
// each call's line. The counts it names, of a declaration's parameters and
// of a call's arguments, are not kept in 1.0, and no doc text is written.
// Read only; a package slice, so no call allocates it.
var sessionKeptAttrs = []string{"node file digest", "node file module", "node sym symkind", "node sym line", "edge calls line"}

// SessionKept is true: the consent text from SessionKeptScope on names the
// files of each language an index was built to read, .py among them
// (lang.Kept).
func (Resolver) SessionKept() bool { return true }

// SessionKeptFrom is SessionKeptScope (lang.KeptFrom).
func (Resolver) SessionKeptFrom() int { return SessionKeptScope }

// SessionKeptAttrs is sessionKeptAttrs (lang.KeptFrom).
func (Resolver) SessionKeptAttrs() []string { return sessionKeptAttrs }

// unwalkedMarkers is the file a virtual environment holds at its top
// (PEP 405), read only.
var unwalkedMarkers = []string{"pyvenv.cfg"}

// UnwalkedMarkers is unwalkedMarkers (lang.Unwalked): an environment inside
// a project is no part of it, and may hold more files than a walk lists.
func (Resolver) UnwalkedMarkers() []string { return unwalkedMarkers }

// Claims is every .py file.
func (Resolver) Claims(_, rel string) bool { return strings.HasSuffix(rel, ".py") }

// Unit is the id of the unit whose Path is rel's longest prefix.
func (r Resolver) Unit(_, rel string) (graph.ID, bool) {
	u, ok := r.unit(rel)
	if !ok {
		return "", false
	}
	return graph.UnitID(Lang, u.Path), true
}

// unit is rel's unit by longest Path prefix.
func (r Resolver) unit(rel string) (Unit, bool) {
	var best Unit
	found := false
	for _, u := range r.Units {
		if (rel == u.Path || strings.HasPrefix(rel, u.Path+"/")) && (!found || len(u.Path) > len(best.Path)) {
			best, found = u, true
		}
	}
	return best, found
}

// maxSourceBytes bounds one source file Extract reads: eight times the
// largest tracked Python file in the repositories indexed on the reference
// machine when it was set (73294 bytes), rounded up to a power of two. A file over it is refused,
// not parsed.
const maxSourceBytes = 1 << 20

// Extract reads each file under root and parses it at rev with the
// committed confidences: definitions and imports 1.0, calls 0.9, and an
// uncertain call (calleeOf) 0.5. The reads
// go through one root opened at root: a link inside the repository is
// followed, and a source that is a link leaving it, is not a regular file,
// or is over maxSourceBytes is refused, not read. A file it cannot read,
// or whose content it refuses, is a gap and not the end of the index:
// Extract goes on, and returns the records of every other file with a
// refusedError as its error, one refusal per such file in the order given
// (a read refusal has no line, and its reason is the read error's words
// without the path; a parse refusal has the line and the reason).
func (r Resolver) Extract(root string, files []string, rev graph.Rev) ([]graph.Record, error) {
	if len(files) == 0 {
		return nil, nil
	}
	rt, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer rt.Close() //nolint:errcheck // the root holds only a directory handle
	if r.IsModule == nil {
		r.IsModule = r.moduleSet(files)
	}
	var kept []scanned
	var refused graph.Refusals
	var causes []error
	for _, rel := range files {
		b, err := rootio.ReadRegular(rt, filepath.FromSlash(rel), maxSourceBytes)
		if err != nil {
			causes = append(causes, err)
			refused = append(refused, graph.Refusal{Path: rel, Reason: readReason(err)})
			continue
		}
		s, ok, err := r.read(rel, b)
		var pe parseError
		switch {
		case errors.As(err, &pe):
			causes = append(causes, err)
			refused = append(refused, graph.Refusal{Path: rel, Line: pe.line, Reason: pe.why})
			continue
		case err != nil:
			return nil, err
		case !ok:
			continue
		}
		s.contracts, s.tables = contracts(string(b)), sqlTables(string(b))
		kept = append(kept, s)
	}
	// The second pass: every file read is in the table before any file's
	// calls are followed, so a call reaches a class another file declares.
	t := newTable(r, kept)
	// The third: what every file's constructor calls pass for a parameter
	// of __init__ (inject), before a self attribute set to one is followed.
	t.inject(kept)
	var out []graph.Record
	bases := contractBases(kept)
	for _, s := range kept {
		out = append(out, r.write(s, t, rev, 1.0, 0.9, 0.5, true)...)
		out = append(out, contractRecords(s, bases, rev)...)
	}
	if len(refused) > 0 {
		return out, refusedError{refused: refused, causes: causes}
	}
	return out, nil
}

// readReason is a read error's words without the path, which the refusal
// already names.
func readReason(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}

// refusedError is Extract's error when it refused some files. To
// errors.As it is the graph.Refusals, so the index writes the store
// without those files as it does for any resolver; to errors.Is it is
// each refusal's cause, the read error or the parse refusal (a missing
// file is fs.ErrNotExist, refused content ErrParse); and its words name
// the first graph.MaxRefusedNamed refused files, as an index header
// does, and then say how many more. causes[i] is the cause of
// refused[i].
type refusedError struct {
	refused graph.Refusals
	causes  []error
}

// Error is the count, then each of the first graph.MaxRefusedNamed
// refused files with its line when it has one and its reason, then how
// many more when there are more, as in "22 file(s) refused: u/a.py:3: a
// bracket opened at this line is not closed; u/b.py: no such file or
// directory; ...; and 2 more". A tree can refuse thousands of files: the
// words stay bounded, and every refusal is still in the graph.Refusals.
func (e refusedError) Error() string {
	var b strings.Builder
	b.WriteString(e.refused.Error())
	sep := ": "
	for _, f := range e.refused[:min(len(e.refused), graph.MaxRefusedNamed)] {
		b.WriteString(sep)
		b.WriteString(f.Path)
		if f.Line > 0 {
			b.WriteString(":" + strconv.Itoa(f.Line))
		}
		b.WriteString(": " + f.Reason)
		sep = "; "
	}
	if n := len(e.refused) - graph.MaxRefusedNamed; n > 0 {
		b.WriteString("; and " + strconv.Itoa(n) + " more")
	}
	return b.String()
}

// As gives the refusals to a *graph.Refusals target.
func (e refusedError) As(target any) bool {
	p, ok := target.(*graph.Refusals)
	if ok {
		*p = e.refused
	}
	return ok
}

// Unwrap is each refusal's cause, in the refusals' order.
func (e refusedError) Unwrap() []error { return e.causes }

// Overlay parses one file's post-edit content at the overlay revision with
// the reduced confidences: definitions and imports 0.9, calls 0.7 (no
// cross-file resolution happened), and an uncertain call (calleeOf) 0.4.
// Its table holds the classes of the file alone, so a call is followed to
// no class another file declares, and it reads no constructor call into a
// parameter of __init__ (inject): those calls may be in any file.
func (r Resolver) Overlay(rel string, content []byte, base graph.Rev, seq int64) ([]graph.Record, error) {
	s, ok, err := r.read(rel, content)
	if err != nil || !ok {
		return nil, err
	}
	return r.write(s, newTable(r, []scanned{s}), graph.RevOverlay(base.Commit, seq), 0.9, 0.7, 0.4, false), nil
}

// OverlayCarried is exactly the predicates Overlay emits: declarations,
// imports, calls and the references of from-imports. Contains is
// index-time structure and is not among them.
func (Resolver) OverlayCarried() graph.Carried {
	return graph.Carried{graph.Declares, graph.Imports, graph.Calls, graph.References}
}

// Uses is what this reader says of uses: the calls it can name, none of
// them proven, and the tables. A call names no callee where the callee is a
// value's method, so a count is of the calls it can name. The references it
// writes are those of an import alone and are not stated, and neither are the
// contracts, whose clients and routers it knows by name alone: with some
// unread, a count of a route's callers is no count. An edited file's
// calls are read again and its tables are not.
func (Resolver) Uses() []lang.Uses {
	return []lang.Uses{{Extractor: provExtractor, Lang: Lang, Suffixes: []string{".py"},
		Carried: graph.Carried{graph.Calls, graph.Reads, graph.Writes}, Edited: graph.Carried{graph.Calls}}}
}

// module is rel's dotted module name within its unit.
func module(u Unit, rel string) string {
	m := strings.TrimSuffix(rel, ".py")
	if u.ModRoot != "" {
		m = strings.TrimPrefix(m, u.ModRoot+"/")
	}
	m = strings.TrimSuffix(m, "/__init__")
	return strings.ReplaceAll(m, "/", ".")
}

// absolute is name, a from-import's module with leading dots, as the module
// it names from the file whose module is mod (PEP 328): the package is mod
// itself for an __init__.py and mod less its last part otherwise, and each
// dot past the first goes one package up. It is false when the dots go
// past the top package, an import Python refuses.
func absolute(name, mod string, init bool) (string, bool) {
	rest := strings.TrimLeft(name, ".")
	dots := len(name) - len(rest)
	pkg := mod
	if !init {
		pkg = ""
		if i := strings.LastIndex(mod, "."); i >= 0 {
			pkg = mod[:i]
		}
	}
	var parts []string
	if pkg != "" {
		parts = strings.Split(pkg, ".")
	}
	if dots > len(parts) {
		return "", false
	}
	base := strings.Join(parts[:len(parts)-dots+1], ".")
	if rest == "" {
		return base, true
	}
	return base + "." + rest, true
}

// resolveRelative rewrites each relative import of f as the absolute
// module it names, and drops one whose dots go past the top package, so
// no edge is written for it and no call resolves through it.
func (f fileScan) resolveRelative(mod string, init bool) {
	for name, im := range f.imports {
		if !strings.HasPrefix(im.module, ".") {
			continue
		}
		abs, ok := absolute(im.module, mod, init)
		if !ok {
			delete(f.imports, name)
			continue
		}
		im.module = abs
		f.imports[name] = im
	}
}

// scanned is one file as read reads it: its path, its unit, its module, its
// scan with relative imports resolved, the digest of its bytes as written,
// and, where Extract reads it, the tables its SQL strings name (sqlTables)
// and the contracts its strings name (contracts). No other byte of the file
// is kept.
type scanned struct {
	rel       string
	u         Unit
	mod       string
	f         fileScan
	digest    string
	tables    []tableRef
	contracts []contractRef
}

// read is the first half of the one parser behind Extract and Overlay: it
// blanks rel's content, checks its brackets balance and scans it. It is
// false, with no error, when rel is in no unit; its error is the parse
// refusal.
func (r Resolver) read(rel string, content []byte) (scanned, bool, error) {
	u, ok := r.unit(rel)
	if !ok {
		return scanned{}, false, nil
	}
	// Strings and comments are blanked before any line is read (blank.go);
	// the digest is of the bytes as written. What the strings name, the tables
	// and the contracts, Extract alone writes, so it reads them, not this.
	src := blank(strings.TrimPrefix(string(content), "\xef\xbb\xbf"))
	if err := balanced(src); err != nil {
		return scanned{}, false, err
	}
	mod := module(u, rel)
	f, err := scan(src)
	if err != nil {
		return scanned{}, false, err
	}
	f.resolveRelative(mod, strings.HasSuffix("/"+rel, "/__init__.py"))
	return scanned{rel: rel, u: u, mod: mod, f: f, digest: graph.ContentDigest(content)}, true, nil
}

// write is the second half: the records of file s, a call past its name
// followed through table t (newReach). A call edge is at callConf, and at
// reachConf when the call is uncertain (calleeOf). Unit membership (the
// contains edge) is index-time structure an edit cannot change, so only a
// committed write writes it; an overlay that re-wrote it would turn a
// certain edge uncertain. The tables the file's SQL strings name are
// written by a committed write alone too (tableRecords): Overlay carries no
// table, so an edit leaves the index's reads and writes edges standing.
func (r Resolver) write(s scanned, t *table, rev graph.Rev, defConf, callConf, reachConf float64, committed bool) []graph.Record {
	u, mod, f := s.u, s.mod, s.f
	file := graph.FileID(s.rel)
	algo := graph.Prov{Extractor: provExtractor, Version: provVersion}
	recs := []graph.Record{{Node: &graph.Node{ID: file, Kind: "file", Tier: graph.Algorithmic, Conf: 1.0, Rev: rev, Prov: algo,
		Attrs: map[string]string{"digest": s.digest, "module": mod, "lang": Lang}}}}
	if committed {
		recs = append(recs, graph.Record{Edge: &graph.Edge{Src: graph.UnitID(Lang, u.Path), Pred: graph.Contains, Dst: file,
			Tier: graph.Algorithmic, Conf: 1.0, Rev: rev, Prov: algo}})
	}
	// The file declares its module's id, the id an import of the module ends
	// at, so an importer reaches the file at depth 2. No node carries it.
	recs = append(recs, graph.Record{Edge: &graph.Edge{Src: file, Pred: graph.Declares, Dst: graph.SymID(Lang, u.Path, "mod", mod),
		Tier: graph.Algorithmic, Conf: defConf, Rev: rev, Prov: algo}})
	local, byKey := symbols(f.defs, u.Path, mod)
	x := newReach(t, s)
	for _, d := range f.defs {
		id, kind := byKey[d.key()], "func"
		if d.class != "" {
			kind = "method"
		}
		recs = append(recs,
			graph.Record{Node: &graph.Node{ID: id, Kind: "sym", Tier: graph.Algorithmic, Conf: defConf, Rev: rev, Prov: algo,
				Attrs: map[string]string{"symkind": kind, "sig": d.sig, "arity_min": strconv.Itoa(d.min), "arity_max": d.max, "line": strconv.Itoa(d.line), "end": strconv.Itoa(d.end)}}},
			graph.Record{Edge: &graph.Edge{Src: file, Pred: graph.Declares, Dst: id, Tier: graph.Algorithmic, Conf: defConf, Rev: rev, Prov: algo}})
	}
	for _, c := range f.consts {
		id := graph.SymID(Lang, u.Path, "const", mod+"."+c.name)
		recs = append(recs,
			graph.Record{Node: &graph.Node{ID: id, Kind: "sym", Tier: graph.Algorithmic, Conf: defConf, Rev: rev, Prov: algo,
				Attrs: map[string]string{"symkind": "const", "line": strconv.Itoa(c.line)}}},
			graph.Record{Edge: &graph.Edge{Src: file, Pred: graph.Declares, Dst: id, Tier: graph.Algorithmic, Conf: defConf, Rev: rev, Prov: algo}})
	}
	for _, m := range r.imported(u, f) {
		if up, known := r.owner(u, m); known {
			recs = append(recs, graph.Record{Edge: &graph.Edge{Src: file, Pred: graph.Imports, Dst: graph.SymID(Lang, up, "mod", m),
				Tier: graph.Algorithmic, Conf: defConf, Rev: rev, Prov: algo}})
		}
	}
	recs = append(recs, r.extras(u, f, file, rev, defConf, algo)...)
	for _, c := range f.calls {
		callees, unsure := r.calleeOf(u, c, local, byKey, f.imports, x)
		conf := callConf
		if unsure {
			conf = reachConf
		}
		for _, callee := range callees {
			attrs := map[string]string{"argc": strconv.Itoa(c.argc), "line": strconv.Itoa(c.line)}
			recs = append(recs, graph.Record{Edge: &graph.Edge{Src: byKey[c.caller], Pred: graph.Calls, Dst: callee,
				Tier: graph.Algorithmic, Conf: conf, Rev: rev, Prov: algo, Attrs: attrs}})
		}
	}
	if committed {
		recs = append(recs, tableRecords(s.tables, f.defs, byKey, file, rev, callConf, algo)...)
	}
	return recs
}

// callee is the symbol a call name in a file of unit from resolves to: a
// def of this module, an imported name, or an attribute of an imported
// module of the unit the import resolves to (owner): the last of the name's
// parts, of the module those before it name as an import writes it, as
// import app.handlers; app.handlers.charge().
func (r Resolver) callee(from Unit, name string, local map[string]graph.ID, imports map[string]importRef) (graph.ID, bool) {
	if id, ok := local[name]; ok {
		return id, true
	}
	if im, ok := imports[name]; ok && im.attr != "" {
		return r.symIn(from, im.module, im.attr)
	}
	dot := strings.LastIndexByte(name, '.')
	if dot < 0 {
		return "", false
	}
	attr := name[dot+1:]
	im, ok := imports[name[:dot]]
	switch {
	case !ok:
		return "", false
	case im.attr == "":
		return r.symIn(from, im.module, attr)
	case r.isModule(from, im.module+"."+im.attr):
		// from app import handlers; handlers.charge(): the name is a module.
		return r.symIn(from, im.module+"."+im.attr, attr)
	}
	return "", false
}

// imported is the distinct modules f, a file of unit from, imports, sorted:
// each import's module, and each from-import name that is itself a module
// of the unit the import resolves to, as app.handlers in from app import
// handlers.
func (r Resolver) imported(from Unit, f fileScan) []string {
	mods := f.importedModules()
	seen := map[string]bool{}
	for _, m := range mods {
		seen[m] = true
	}
	for _, im := range f.imports {
		if sub := im.module + "." + im.attr; im.attr != "" && !seen[sub] && r.isModule(from, sub) {
			seen[sub] = true
			mods = append(mods, sub)
		}
	}
	sort.Strings(mods)
	return mods
}

// symIn is the symbol attr of module mod in the unit an import of mod from
// a file of unit from resolves to (owner), when there is one: a class when
// attr is CapWords and a func otherwise (a name called is no const).
func (r Resolver) symIn(from Unit, mod, attr string) (graph.ID, bool) {
	up, known := r.owner(from, mod)
	if !known {
		return "", false
	}
	kind := "func"
	if capWords(attr) {
		kind = "class"
	}
	return graph.SymID(Lang, up, kind, mod+"."+attr), true
}

// maxBrackets is how deep CPython's tokenizer lets brackets nest (MAXLEVEL):
// a file past it is no program.
const maxBrackets = 200

// balanced is nil when the brackets of src balance, and otherwise the parse
// refusal: a closer with no opener at the line it is on, or, at the end of
// the file, the outermost opener still open at the line it opened (the last
// line depth rose from zero). Brackets that nest deeper than maxBrackets are
// refused at the line that does: each call is read to its close, so the depth
// is how often one byte is read. src is read after blank (blank.go), which
// leaves no bracket inside a string or a comment, so every bracket here is
// the code's, as it is the scan's, and no quote is followed. A quote that
// opens a string its line does not close, which blank ends there, would
// otherwise hide every bracket up to the next quote of its kind from this
// count and from maxBrackets, and none of them from the scan. A # opens
// nothing here for the same reason: blank ends a comment at a carriage return
// alone too, so a skip to the newline would pass brackets the scan reads, and
// maxBrackets with them. Break: skip from a # to the next newline.
func balanced(src string) error {
	depth, line, opened := 0, 1, 0
	for i := 0; i < len(src); i++ {
		c := src[i]
		if c == '\n' {
			line++
		}
		switch {
		case c == '(' || c == '[' || c == '{':
			if depth == 0 {
				opened = line
			}
			if depth++; depth > maxBrackets {
				return parseError{line: line, why: "brackets nest deeper than Python reads"}
			}
		case c == ')' || c == ']' || c == '}':
			depth--
			if depth < 0 {
				return parseError{line: line, why: "a bracket closed at this line was not opened"}
			}
		}
	}
	if depth > 0 {
		return parseError{line: opened, why: "a bracket opened at this line is not closed"}
	}
	return nil
}

// extras are the records beyond defs, consts, imports and calls: a
// references edge from the file, a file of unit from, to every name a
// from-import brings in from the unit the import resolves to (owner): a
// const when the name is upper case, a class when it is CapWords, a
// function otherwise, the lite extractor's one guess. Nothing inside a
// string literal becomes a record.
func (r Resolver) extras(from Unit, f fileScan, file graph.ID, rev graph.Rev, conf float64, algo graph.Prov) []graph.Record {
	var recs []graph.Record
	for _, im := range f.imports {
		if im.attr == "" || r.isModule(from, im.module+"."+im.attr) {
			// A name that is a module is an import (imported), no symbol.
			continue
		}
		up, known := r.owner(from, im.module)
		if !known {
			continue
		}
		kind := "func"
		if strings.ToUpper(im.attr) == im.attr {
			kind = "const"
		} else if capWords(im.attr) {
			kind = "class"
		}
		recs = append(recs, graph.Record{Edge: &graph.Edge{Src: file, Pred: graph.References, Dst: graph.SymID(Lang, up, kind, im.module+"."+im.attr),
			Tier: graph.Algorithmic, Conf: conf, Rev: rev, Prov: algo}})
	}
	return recs
}
