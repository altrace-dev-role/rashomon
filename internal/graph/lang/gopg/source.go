package gopg

import (
	"bytes"
	"cmp"
	"errors"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/altrace-ai/rashomon/internal/graph"
	"github.com/altrace-ai/rashomon/internal/platform"
	"github.com/altrace-ai/rashomon/internal/rootio"
)

// srcProv names the reader of the source as what a record of it is from:
// neither pgraph's, whose facts are proven, nor the overlay's, which reads
// no call.
var srcProv = graph.Prov{Extractor: "gosource", Version: "v1"}

// SourceProducer is srcProv as an index's header names a producer.
func (Resolver) SourceProducer() string { return srcProv.Extractor + "/" + srcProv.Version }

// ToolRan is whether pgraph has written its folder under root.
func (Resolver) ToolRan(root string) bool {
	_, err := os.Stat(filepath.Join(root, ".pgraph"))
	return err == nil
}

// srcCallConf is the confidence of a call the source resolves: what it
// names was followed through declared types, and no type was checked.
const srcCallConf = 0.9

// maxSourceBytes bounds one source file read, as the other readers of a
// language bound it.
const maxSourceBytes = 1 << 20

// ExtractInProcess is Extract where root holds a pgraph sync, and where it
// holds none the records of files' own source (lang.InProcess): the same
// packages, files, declarations and imports under the same ids, the types a
// struct embeds, and each call whose callee the source names; and, inferred,
// which types may stand behind an interface and so what a call through it
// may reach. None of them is proven: no type is checked and no build
// constraint applied. A sync that is there and does not read is its error. A file that does not read or parse is among
// the graph.Refusals returned beside the rest.
func (r Resolver) ExtractInProcess(root string, files []string, rev graph.Rev) ([]graph.Record, error) {
	recs, err := r.Extract(root, files, rev)
	if !errors.Is(err, platform.ErrNotSynced) {
		return recs, err
	}
	return readSource(root, files, rev)
}

// srcFile is one file read: its syntax, its package, and the packages of
// the repository its imports name, by the name the file calls each.
type srcFile struct {
	rel, digest string
	syntax      *ast.File
	pkg         *srcPkg
	imports     map[string]*srcPkg
	dirs        []string // the directory of each package it imports, once each
}

// srcPkg is one package: the files of one directory that state one name,
// and what they declare at the top level.
type srcPkg struct {
	dir, name, path string
	files           []*srcFile
	funcs           map[string]*srcFunc
	types           map[string]*srcType
	vars            map[string]*srcVar
	methods         map[string]map[string]*srcFunc // by type, then by name
}

// srcFunc is a function, a method or an interface's method, and its type.
type srcFunc struct {
	kind, qual string
	pkg        *srcPkg
	typ        texpr
	abstract   bool // an interface's: the sync gives it no place
}

func (f *srcFunc) id() graph.ID { return graph.SymID(Lang, f.pkg.dir, f.kind, f.qual) }

// srcType is a type declared at the top level of a package.
type srcType struct {
	name   string
	pkg    *srcPkg
	in     *srcFile
	spec   *ast.TypeSpec
	params []string
}

func (d *srcType) id() graph.ID { return graph.SymID(Lang, d.pkg.dir, "type", d.name) }

// srcVar is a variable or a constant declared at the top level of a package:
// the i-th name of its declaration, and its type once asked for.
type srcVar struct {
	in    *srcFile
	spec  *ast.ValueSpec
	i     int
	asked bool
	typ   texpr
}

// goModule is a module of the repository: its path and its directory.
type goModule struct{ path, dir string }

// source is every package read, and the modules they lie in. rt is the root
// its files and their go.mod files are read through.
type source struct {
	rt    *os.Root
	rev   graph.Rev
	fset  *token.FileSet
	pkgs  map[string][]*srcPkg // by directory
	mods  map[string]goModule  // the module a directory lies in, by directory
	named []goModule           // the modules one directory alone holds, the longest path first
	isDir func(dir string) bool
}

func readSource(root string, files []string, rev graph.Rev) ([]graph.Record, error) {
	rt, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer rt.Close() //nolint:errcheck // the root holds only a directory handle
	s := &source{rt: rt, rev: rev, fset: token.NewFileSet(), pkgs: map[string][]*srcPkg{}, mods: map[string]goModule{}, isDir: DirUnder(root)}
	var refused graph.Refusals
	for _, rel := range files {
		if strings.HasSuffix(rel, "_test.go") || skippedByGo(path.Dir(rel)) || vendored(path.Dir(rel)) {
			continue
		}
		b, err := rootio.ReadRegular(rt, filepath.FromSlash(rel), maxSourceBytes)
		if err != nil {
			refused = append(refused, unread(rel, err))
			continue
		}
		f, err := parser.ParseFile(s.fset, rel, b, parser.SkipObjectResolution|parser.ParseComments)
		if err != nil {
			refused = append(refused, unread(rel, err))
			continue
		}
		s.add(&srcFile{rel: rel, digest: graph.ContentDigest(b), syntax: f})
	}
	s.nameModules()
	for _, p := range s.sorted() {
		for _, f := range p.files {
			s.link(f)
		}
	}
	if recs := s.records(); len(refused) == 0 {
		return recs, nil
	} else {
		return recs, refused
	}
}

// vendored reports whether dir, a slash path, is in a vendor directory,
// which ./... leaves out: its packages are other projects'.
func vendored(dir string) bool { return slices.Contains(strings.Split(dir, "/"), "vendor") }

// unread is the refusal of the file rel for err: a parse error's first line
// and words, a read error's words without the path, which the refusal names.
func unread(rel string, err error) graph.Refusal {
	var list scanner.ErrorList
	if errors.As(err, &list) && len(list) > 0 {
		return graph.Refusal{Path: rel, Line: list[0].Pos.Line, Reason: list[0].Msg}
	}
	var pe *fs.PathError
	if errors.As(err, &pe) {
		err = pe.Err
	}
	return graph.Refusal{Path: rel, Reason: err.Error()}
}

// add puts f in the package its directory and its package clause name.
func (s *source) add(f *srcFile) {
	dir, name := path.Dir(f.rel), f.syntax.Name.Name
	i := slices.IndexFunc(s.pkgs[dir], func(p *srcPkg) bool { return p.name == name })
	if i < 0 {
		i = len(s.pkgs[dir])
		m := s.module(dir)
		in, _ := filepath.Rel(filepath.FromSlash(m.dir), filepath.FromSlash(dir))
		s.pkgs[dir] = append(s.pkgs[dir], &srcPkg{dir: dir, name: name, path: path.Join(m.path, filepath.ToSlash(in)),
			funcs: map[string]*srcFunc{}, types: map[string]*srcType{}, vars: map[string]*srcVar{}, methods: map[string]map[string]*srcFunc{}})
	}
	f.pkg = s.pkgs[dir][i]
	f.pkg.files = append(f.pkg.files, f)
	for _, d := range f.syntax.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			f.declareFunc(d)
		case *ast.GenDecl:
			f.declareGen(d)
		}
	}
}

// module is the module dir lies in, the nearest go.mod's that names one at
// or above it, "" where there is none.
func (s *source) module(dir string) goModule {
	if m, ok := s.mods[dir]; ok {
		return m
	}
	m := goModule{dir: "."}
	if p := s.modulePath(dir); p != "" {
		m = goModule{path: p, dir: dir}
	} else if dir != "." {
		m = s.module(path.Dir(dir))
	}
	s.mods[dir] = m
	return m
}

// modulePath is the module path of dir's go.mod as ReadModulePath reads the
// root's, by its complete lines within MaxGoModBytes, "" for none. The file
// is read through the root the source's files are read through, so no link
// on the way to it leads out of the repository: opened by its path, the
// go.mod of a directory that is a link, or a go.mod that is one, would be
// another tree's, and its module the name of this tree's packages. One that
// does not read so, or is larger than a source file may be, names no module.
func (s *source) modulePath(dir string) string {
	b, err := rootio.ReadRegular(s.rt, filepath.Join(filepath.FromSlash(dir), ManifestFile), maxSourceBytes)
	if err != nil {
		return ""
	}
	if len(b) >= MaxGoModBytes {
		b = b[:bytes.LastIndexByte(b[:MaxGoModBytes], '\n')+1]
	}
	return ModulePath(b)
}

// nameModules is the modules an import of any file can end in: one whose
// path two directories hold is left out, since which is meant is no fact
// of the source, but for a file of its own.
func (s *source) nameModules() {
	at := map[string][]string{}
	for _, m := range s.mods {
		if m.path != "" && !slices.Contains(at[m.path], m.dir) {
			at[m.path] = append(at[m.path], m.dir)
		}
	}
	for p, dirs := range at {
		if len(dirs) == 1 {
			s.named = append(s.named, goModule{path: p, dir: dirs[0]})
		}
	}
	slices.SortFunc(s.named, func(a, b goModule) int {
		return cmp.Or(cmp.Compare(len(b.path), len(a.path)), strings.Compare(a.path, b.path))
	})
}

// importedDir is the directory the import path p of a file in dir ends at:
// one of its own module's, or of the module p starts with.
func (s *source) importedDir(dir, p string) (string, bool) {
	for _, m := range append([]goModule{s.module(dir)}, s.named...) {
		rest, ok := importDir(m.path, p)
		if !ok {
			continue
		}
		if to := path.Join(m.dir, rest); s.pkgs[to] != nil || s.isDir(to) {
			return to, true
		}
	}
	return "", false
}

// link fills in what the imports of f end at.
func (s *source) link(f *srcFile) {
	f.imports = map[string]*srcPkg{}
	for _, spec := range f.syntax.Imports {
		p, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		dir, ok := s.importedDir(f.pkg.dir, p)
		if !ok || dir == f.pkg.dir {
			continue
		}
		if !slices.Contains(f.dirs, dir) {
			f.dirs = append(f.dirs, dir)
		}
		q := importable(s.pkgs[dir])
		switch {
		case q == nil:
		case spec.Name != nil:
			f.imports[spec.Name.Name] = q
		default:
			f.imports[q.name] = q
		}
	}
}

// importable is the package of one directory an import of it names: the
// one with the most files that is no command, nil for none.
func importable(ps []*srcPkg) *srcPkg {
	var best *srcPkg
	for _, p := range ps {
		if p.name != "main" && (best == nil || len(p.files) > len(best.files)) {
			best = p
		}
	}
	return best
}

// sorted is every package, by directory, then in the order it was read.
func (s *source) sorted() []*srcPkg {
	var out []*srcPkg
	for _, dir := range slices.Sorted(maps.Keys(s.pkgs)) {
		out = append(out, s.pkgs[dir]...)
	}
	return out
}

// declareFunc enters a function or a method in its package's tables. An
// init function has no name a call can use and is not entered.
func (f *srcFile) declareFunc(d *ast.FuncDecl) {
	fn := &srcFunc{kind: "func", qual: d.Name.Name, pkg: f.pkg, typ: texpr{e: d.Type, in: f, params: fieldNames(d.Type.TypeParams)}}
	if d.Recv == nil || len(d.Recv.List) == 0 {
		if d.Name.Name != "init" && f.pkg.funcs[fn.qual] == nil {
			f.pkg.funcs[fn.qual] = fn
		}
		return
	}
	of := recvName(d.Recv.List[0].Type)
	if f.pkg.methods[of] == nil {
		f.pkg.methods[of] = map[string]*srcFunc{}
	}
	fn.kind, fn.qual, fn.typ.params = "method", of+"."+d.Name.Name, recvParams(d.Recv.List[0].Type)
	if f.pkg.methods[of][d.Name.Name] == nil {
		f.pkg.methods[of][d.Name.Name] = fn
	}
}

// declareGen enters the types, variables and constants of one declaration.
// A constant that states neither a type nor a value has those of the one
// before it.
func (f *srcFile) declareGen(d *ast.GenDecl) {
	var said *ast.ValueSpec
	for _, spec := range d.Specs {
		switch spec := spec.(type) {
		case *ast.TypeSpec:
			if f.pkg.types[spec.Name.Name] == nil {
				f.pkg.types[spec.Name.Name] = &srcType{name: spec.Name.Name, pkg: f.pkg, in: f, spec: spec, params: fieldNames(spec.TypeParams)}
			}
		case *ast.ValueSpec:
			if said == nil || spec.Type != nil || len(spec.Values) > 0 {
				said = spec
			}
			for i, n := range spec.Names {
				if f.pkg.vars[n.Name] == nil {
					f.pkg.vars[n.Name] = &srcVar{in: f, spec: said, i: i}
				}
			}
		}
	}
}

// fieldNames is every name a field list declares.
func fieldNames(l *ast.FieldList) []string {
	var out []string
	if l != nil {
		for _, f := range l.List {
			for _, n := range f.Names {
				out = append(out, n.Name)
			}
		}
	}
	return out
}

// recvParams is the type parameters a receiver names: T of *Box[T].
func recvParams(e ast.Expr) []string {
	var out []string
	ast.Inspect(e, func(n ast.Node) bool {
		var args []ast.Expr
		switch x := n.(type) {
		case *ast.IndexExpr:
			args = []ast.Expr{x.Index}
		case *ast.IndexListExpr:
			args = x.Indices
		}
		for _, a := range args {
			if id, ok := a.(*ast.Ident); ok {
				out = append(out, id.Name)
			}
		}
		return args == nil
	})
	return out
}

// srcRecords is the records of a source as they are written: each node
// once, by the first file that has it, and each edge once. mays is how many
// calls through an interface it has been asked to write (reach).
type srcRecords struct {
	rev   graph.Rev
	nodes []graph.Record
	edges []graph.Record
	seen  map[string]bool
	mays  int
}

func (w *srcRecords) node(id graph.ID, kind string, attrs map[string]string) {
	if !w.seen[string(id)] {
		w.seen[string(id)] = true
		w.nodes = append(w.nodes, graph.Record{Node: &graph.Node{ID: id, Kind: kind, Tier: graph.Algorithmic, Conf: 1.0, Rev: w.rev, Prov: srcProv, Attrs: attrs}})
	}
}

func (w *srcRecords) edge(src graph.ID, pred graph.Pred, dst graph.ID, conf float64) {
	w.put(graph.Edge{Src: src, Pred: pred, Dst: dst, Tier: graph.Algorithmic, Conf: conf, Rev: w.rev, Prov: srcProv})
}

// may is an edge that is a possibility: what matchInterfaces found.
func (w *srcRecords) may(src graph.ID, pred graph.Pred, dst graph.ID) {
	w.put(graph.Edge{Src: src, Pred: pred, Dst: dst, Tier: graph.Inferred, Conf: mayCallConf, Rev: w.rev, Prov: srcProv})
}

func (w *srcRecords) put(e graph.Edge) {
	if !w.seen[e.Key()] {
		w.seen[e.Key()] = true
		w.edges = append(w.edges, graph.Record{Edge: &e})
	}
}

// records is every record of the source: the packages with their files and
// what each declares, then the edges by key, then the contracts by file.
func (s *source) records() []graph.Record {
	w := &srcRecords{rev: s.rev, seen: map[string]bool{}}
	found, behind := s.matchInterfaces()
	for _, m := range found {
		w.may(m.typ.id(), graph.ResolvesTo, m.iface.id())
	}
	for _, p := range s.sorted() {
		unit := graph.UnitID(Lang, p.dir)
		w.node(unit, "unit", map[string]string{"path": p.dir, "pkg": p.path, "lang": Lang})
		for _, f := range p.files {
			file := graph.FileID(f.rel)
			w.node(file, "file", map[string]string{"digest": f.digest, "pkg": p.path, "lang": Lang})
			w.edge(unit, graph.Contains, file, 1.0)
			for _, dir := range f.dirs {
				w.edge(file, graph.Imports, graph.UnitID(Lang, dir), 1.0)
			}
			s.symbols(w, f, behind)
		}
	}
	slices.SortStableFunc(w.edges, func(a, b graph.Record) int { return strings.Compare(a.Edge.Key(), b.Edge.Key()) })
	out := append(w.nodes, w.edges...)
	for _, p := range s.sorted() {
		for _, f := range p.files {
			out = append(out, contractRecs(s.fset, f.syntax, f.rel, s.rev)...)
		}
	}
	return out
}

// symbols writes what f declares, and of each the calls it makes, those it
// may make by behind, the methods it has and the types it embeds.
func (s *source) symbols(w *srcRecords, f *srcFile, behind map[graph.ID][]*srcFunc) {
	declare := func(kind, qual string, name *ast.Ident, doc string) graph.ID {
		id := graph.SymID(Lang, f.pkg.dir, kind, qual)
		attrs := map[string]string{"name": name.Name, "symkind": kind, "pkg": f.pkg.path, "line": strconv.Itoa(s.fset.Position(name.Pos()).Line)}
		if d := synopsis(doc); d != "" {
			attrs["doc"] = d
		}
		w.node(id, "sym", attrs)
		w.edge(graph.FileID(f.rel), graph.Declares, id, 1.0)
		return id
	}
	for _, d := range f.syntax.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			kind, qual := "func", d.Name.Name
			if d.Recv != nil && len(d.Recv.List) > 0 {
				of := recvName(d.Recv.List[0].Type)
				kind, qual = "method", of+"."+qual
				if of == "" {
					continue
				}
			}
			if d.Name.Name == "_" || qual == "init" {
				continue
			}
			id := declare(kind, qual, d.Name, declDoc(d.Doc, nil, 1))
			if of, _, ok := strings.Cut(qual, "."); ok && f.pkg.types[of] != nil {
				w.edge(graph.SymID(Lang, f.pkg.dir, "type", of), graph.Declares, id, 1.0)
			}
			for _, to := range s.calls(f, d) {
				if to.abstract {
					w.node(to.id(), "sym", map[string]string{"name": nameOf(to.qual), "symkind": to.kind, "pkg": to.pkg.path})
					w.edge(graph.UnitID(Lang, to.pkg.dir), graph.Declares, to.id(), 1.0)
				}
				w.edge(id, graph.Calls, to.id(), srcCallConf)
				w.reach(id, behind[to.id()])
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch spec := spec.(type) {
				case *ast.TypeSpec:
					if spec.Name.Name == "_" {
						continue
					}
					id := declare("type", spec.Name.Name, spec.Name, declDoc(spec.Doc, d.Doc, len(d.Specs)))
					if _, ptr := spec.Type.(*ast.StarExpr); ptr || spec.Assign.IsValid() {
						continue // a pointer embeds nothing, and an alias is another's name
					}
					for _, to := range (texpr{e: spec.Type, in: f, params: fieldNames(spec.TypeParams)}).embeds() {
						w.edge(id, graph.References, to.id(), 1.0)
					}
				case *ast.ValueSpec:
					for _, n := range spec.Names {
						if n.Name != "_" {
							declare(strings.ToLower(d.Tok.String()), n.Name, n, declDoc(spec.Doc, d.Doc, len(d.Specs)))
						}
					}
				}
			}
		}
	}
}
