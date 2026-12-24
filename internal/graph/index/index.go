// Package index builds a repository's graph: each declared language's
// extractor over the files under its units, the repository node, and the
// knowledge records and service map from .rashomon/graph.json, and the
// imported rows under .rashomon/knowledge/.
package index

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang/gopg"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang/pylite"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang/scip"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang/treesit"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// ConfigFile is the repository's graph configuration.
const ConfigFile = ".rashomon/graph.json"

// Config is what a repository declares: its units (one per deployable,
// package or module root, each in a language), the module names each unit
// owns, the service map, and its knowledge records.
type Config struct {
	Units      []Unit            `json:"units"`
	ServiceMap map[string]string `json:"service_map"`
	Knowledge  []Knowledge       `json:"knowledge"`
}

// Unit is a package root: its path, the language whose resolver reads the
// files under it (gopg.Lang, pylite.Lang), the directory its modules start
// at, and the top-level module names it owns. A Go unit is a module root
// to read the pgraph sync for; the units the graph holds for Go are the
// package directories the sync names (gopg).
type Unit struct {
	Path    string   `json:"path"`
	ModRoot string   `json:"mod_root"`
	Modules []string `json:"modules"`
	Lang    string   `json:"lang"`
}

// Knowledge is one lesson or decision: its id (les:... or dec:...), the
// node ids it applies to, and its words.
type Knowledge struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"`
	Title     string   `json:"title"`
	AppliesTo []string `json:"applies_to"`
	Text      string   `json:"text"`
	// Clause is the one sentence the brief carries for the record, under
	// the approved-text rules (slot.Approved): ASCII, 160 bytes, no
	// double quote; Text is the record's full words, kept for the person.
	Clause string `json:"clause"`
	Source string `json:"source"`
}

// MaxConfigBytes bounds ReadConfig's read of a repository's configuration.
// A person writes the file, or `rashomon graph index` writes the one Infer
// made where there is none, under this same cap; nothing but this cap
// bounds its size: it is a bound on a file written by hand, not a size
// measured from one. Over it, `rashomon graph index` fails with an error
// naming the file and the cap, and the Stop names no unit.
const MaxConfigBytes = 64 << 10

// errConfigOverCap is ReadConfig's error, under the file's path, for a
// configuration over MaxConfigBytes. It is an errors.New value, which the
// compiler lays out statically, so process init allocates nothing for it
// (RES-2; regfile.ErrOverCap says what the init trace shows for such a
// value); a fmt call here would run at init. The number in its words is
// MaxConfigBytes, which TestWire_ARefusedConfigurationIsTheError checks.
var errConfigOverCap = errors.New("over 65536 bytes")

// ReadConfig reads root's configuration, for `rashomon graph index` and for
// the Stop (the unit a write is in) alike, so the two cannot disagree on
// whether it reads. It opens through regfile.Open, so a named pipe at the
// path cannot hold the hook (STORE-READ-REGULAR1), and reads at most
// MaxConfigBytes, a file over that being an error that names the file and
// the cap. A missing file is the open's own error, matching fs.ErrNotExist.
func ReadConfig(root string) (Config, error) {
	var c Config
	b, err := readCapped(filepath.Join(root, filepath.FromSlash(ConfigFile)))
	if err != nil {
		return c, err
	}
	return c, json.Unmarshal(b, &c)
}

// readCapped is the whole of the regular file at p, one a person writes by
// hand, refused over MaxConfigBytes.
func readCapped(p string) ([]byte, error) {
	f, err := regfile.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // read-only
	b, err := io.ReadAll(io.LimitReader(f, MaxConfigBytes+1))
	if err == nil && len(b) > MaxConfigBytes {
		err = fmt.Errorf("%s: %w", p, errConfigOverCap)
	}
	return b, err
}

// Result is what Build made: the store, the header that names it, and the
// number of files the resolvers were handed.
type Result struct {
	Store  *graph.Store
	Header graph.Header
	Files  int
	// Refused is every file a resolver was handed and refused, by path;
	// the header names the first graph.MaxRefusedNamed.
	Refused []graph.Refusal
	// Left is every directory a configured language's rule left out of
	// the walk (lang.Leaver), by path; the header names the first
	// graph.MaxRefusedNamed.
	Left []graph.LeftDir
	// Skipped counts the directories the walk skipped by name (skipDir).
	Skipped Skipped
}

// Skipped is how many directories Build's walk skipped by name, by kind: a
// directory whose name starts with a dot, but not one named .git,
// .rashomon or .pgraph, at any depth, which hold version control's or
// rashomon's own state and never a project's source, and of which every
// index root holds one or more; node_modules; __pycache__. A skipped
// directory's own subdirectories are not walked, so not counted.
type Skipped struct{ Dot, NodeModules, PyCache int }

// Build indexes root at commit: the repository node (baseline.RepoIDErr),
// a declared node per unit, then for each language the configuration
// declares a unit of, that language's resolver over the files under its
// units (a unit the resolver knows better takes the resolver's record),
// then the knowledge records. A file outside every unit of its language,
// and every file of an undeclared language, is not indexed. A file a
// resolver refuses (graph.Refusals: it could not be read, or its extractor
// cannot parse it) is a gap, not a failure: the index is written without
// it, Result.Refused lists every such file by path, and the header counts
// them and names the first graph.MaxRefusedNamed, so a reader of the index
// knows an absence in it is not proven. A directory a configured language's
// rule leaves out (lang.Leaver: an environment its tools installed packages
// into) is not walked: Result.Left lists each by path, and the header
// counts them and names the first graph.MaxRefusedNamed, so a module one of
// them holds reads as absent by a named cause. Only the configured
// languages' rules are asked, so an index of no such language asks none and
// its header is as before. Where root is in a workspace, its contracts and
// tables are joined to their other ends in the workspace's repositories
// (joinWorkspace), and one of those whose index does not read is among
// Result.Left. Result.Skipped counts the directories the walk skipped by
// name. The header names the repository, the commit, and each
// producer that wrote records. Any other resolver
// error is the error. A refused git read (a pointer, commondir or config that is not a regular
// file or is over baseline.MaxGitFileBytes) is the error: no index is keyed
// under no id, or under the path form a later build would not give.
func Build(root, commit string, c Config) (Result, error) {
	return provenOnly().index(root, commit, c, found{})
}

// index is Build by m: without the directories f says a search for units
// did not go into, and with what else it left out among Result.Left.
func (m reading) index(root, commit string, c Config, f found) (Result, error) {
	ps, err := producers(c, m.resolver)
	if err != nil {
		return Result{}, err
	}
	w, err := claimed(root, ps, f.unopened)
	if err != nil {
		return Result{}, err
	}
	rev := graph.RevCommit(commit)
	s := graph.NewStore()
	rid, ephemeral, err := baseline.RepoIDErr(root)
	if err != nil {
		return Result{}, err
	}
	s.AssertNode(repoNode(rid, ephemeral, rev))
	for _, u := range c.Units {
		s.AssertNode(graph.Node{ID: graph.UnitID(u.Lang, u.Path), Kind: "unit", Tier: graph.Declared, Conf: 1.0, Rev: rev,
			Attrs: map[string]string{"path": u.Path, "lang": u.Lang}})
	}
	wrote := map[string]string{}
	var refused []graph.Refusal
	for i, p := range ps {
		recs, err := m.extract(p.res, root, w.files[i], rev)
		var rf graph.Refusals
		switch {
		case errors.As(err, &rf):
			refused = append(refused, rf...)
		case err != nil:
			return Result{}, err
		}
		if v, ok := producerOf(p.res, recs); ok {
			wrote[p.res.Lang()] = v
		}
		apply(s, recs)
	}
	apply(s, declared(c, rev))
	rows, err := knowledge.ReadDir(root)
	if err != nil {
		return Result{}, err
	}
	apply(s, knowledge.Records(rows, rid, rev))
	apart, err := joinWorkspace(s, root, rid, rev)
	if err != nil {
		return Result{}, err
	}
	w.left = append(append(w.left, apart...), f.loose...)
	slices.SortFunc(w.left, func(a, b graph.LeftDir) int { return strings.Compare(a.Path, b.Path) })
	sort.SliceStable(refused, func(a, b int) bool { return refused[a].Path < refused[b].Path })
	h := graph.Header{Schema: graph.Schema, Repo: rid, Rev: graph.HeaderRev{Commit: commit}, Producers: wrote,
		Refused: len(refused), RefusedFiles: slices.Clone(refused[:min(len(refused), graph.MaxRefusedNamed)]),
		LeftOut: len(w.left), LeftOutDirs: slices.Clone(w.left[:min(len(w.left), graph.MaxRefusedNamed)])}
	return Result{Store: s, Header: h, Files: w.total, Refused: refused, Left: w.left, Skipped: w.skipped}, nil
}

// producer is one declared language's resolver and its units' paths.
type producer struct {
	res   lang.Resolver
	paths []string
}

// producers is the resolver per language the configuration declares, in
// order of first appearance; a unit with no lang, or a lang no resolver is
// wired for, is an error naming it.
func producers(c Config, resolver func(string, Config) (lang.Resolver, error)) ([]producer, error) {
	var out []producer
	at := map[string]int{}
	for _, u := range c.Units {
		if u.Lang == "" {
			return nil, fmt.Errorf("graph: unit %q declares no lang", u.Path)
		}
		i, seen := at[u.Lang]
		if !seen {
			res, err := resolver(u.Lang, c)
			if err != nil {
				return nil, err
			}
			i = len(out)
			at[u.Lang] = i
			out = append(out, producer{res: res})
		}
		out[i].paths = append(out[i].paths, u.Path)
	}
	return out, nil
}

// resolverFor is the resolver wired for a language: this is the one place
// the index names languages.
func resolverFor(name string, c Config) (lang.Resolver, error) {
	switch name {
	case gopg.Lang:
		return gopg.Resolver{}, nil
	case pylite.Lang:
		return python(c), nil
	}
	if slices.Contains(treesit.Langs(), name) {
		return structural(name, c), nil
	}
	return nil, fmt.Errorf("graph: unit lang %q is none of %s", name, strings.Join(Wire().Langs(), ", "))
}

// structural is the resolver of a language with no reader of its own: the
// structural reader over the units the configuration declares in it, and
// what an indexer's file beside the source proves (package scip).
func structural(name string, c Config) scip.Resolver {
	r := treesit.Resolver{Of: name}
	for _, u := range c.Units {
		if u.Lang == name {
			r.Units = append(r.Units, u.Path)
		}
	}
	return scip.Resolver{Resolver: r}
}

// configured is the configuration a hook's reader is made from under root:
// none where the root has no configuration file (fs.ErrNotExist), and the
// *lang.Refusal naming the file where it is refused.
func configured(root string) (Config, error) {
	c, err := ReadConfig(root)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return Config{}, nil
	case err != nil:
		return Config{}, refusal(ConfigFile, fmt.Errorf("%s: %w", ConfigFile, err))
	}
	return c, nil
}

// python is the Python resolver the configuration's Python units declare:
// the units, and each top-level module name with the path of every unit
// that owns it, once each and in configuration order (Owners), so an
// import resolves within the importing file's project before any other.
// Modules still names one unit per name, the last, as it did.
func python(c Config) pylite.Resolver {
	r := pylite.Resolver{Modules: map[string]string{}, Owners: map[string][]string{}}
	for _, u := range c.Units {
		if u.Lang != pylite.Lang {
			continue
		}
		r.Units = append(r.Units, pylite.Unit{Path: u.Path, ModRoot: u.ModRoot})
		for _, m := range u.Modules {
			r.Modules[m] = u.Path
			if !slices.Contains(r.Owners[m], u.Path) {
				r.Owners[m] = append(r.Owners[m], u.Path)
			}
		}
	}
	return r
}

// Wire is the registry a hook reads a file through (LANG-REG1): each
// language this build reads, go, then py, then each language only the
// structural reader covers (treesit.Langs), with the step that reads its
// configuration under a root, run once per root on the first Claim of a
// path there. Go's step is the import map an overlay maps imports by: the
// root go.mod's module path (gopg.ReadModulePath, one read of that one
// file, bounded in bytes, through an open that never waits) and a directory
// check under root, no map where there is no go.mod or no module path, and
// the error, naming go.mod, where go.mod is there and is refused (not a
// regular file, or a failed read), so a named pipe there cannot hold it.
// Python's step is ReadConfig and python, the rule Build's resolver is made
// by: the configuration's py units and the module names each owns, none
// where the root has no configuration file (fs.ErrNotExist), and the error,
// naming the file, where the file is refused (not a regular file, over
// MaxConfigBytes, not JSON, JSON of another shape). Each step's refusal is
// a *lang.Refusal naming the file it refused and why (refusal), so a hook
// says which file was not read without naming the language whose step read
// it. Python is registered indexed
// (lang.Registry.RegisterIndexed): where the index header's producers name
// no py producer, or one other than the string pylite states
// (lang.Versioned), a hook builds no overlay of a .py file and reads no
// configuration, and says so. Go is not, so a Go edit under an index with
// no go records is read as it was before. The languages after Python are
// registered as it is: indexed, and configured from the same file by the
// rule Build's resolver is made by (structural), with the disk checks a hook
// asks in place of Build's file list. Build still wires through resolverFor.
func Wire() *lang.Registry {
	var reg lang.Registry
	reg.RegisterConfigured(gopg.Resolver{}, func(root string) (lang.Resolver, error) {
		mod, err := gopg.ReadModulePath(root)
		switch {
		case err != nil:
			return nil, refusal(gopg.ManifestFile, err)
		case mod == "":
			return gopg.Resolver{}, nil
		}
		return gopg.Resolver{Imports: &gopg.ImportMap{Module: mod, IsDir: gopg.DirUnder(root)}}, nil
	})
	reg.RegisterIndexed(pylite.Resolver{}, func(root string) (lang.Resolver, error) {
		c, err := configured(root)
		if err != nil {
			return nil, err
		}
		res := python(c)
		res.IsModule = pylite.ModuleUnder(root, res)
		return res, nil
	})
	for _, name := range treesit.Langs() {
		if slices.Contains(reg.Langs(), name) {
			continue // it has a reader of its own, registered above
		}
		reg.RegisterIndexed(structural(name, Config{}), func(root string) (lang.Resolver, error) {
			c, err := configured(root)
			if err != nil {
				return nil, err
			}
			res := structural(name, c)
			res.Modules, res.Names = res.ModulesUnder(root), res.NamesUnder(root)
			return res, nil
		})
	}
	return &reg
}

// refusal is a configuration step's refusal of file, a slash path under
// the root, for err, the step's error: the reason is err's class, tested
// in this order. A syntax error is tested before a type error because a
// type error can wrap one (json.UnmarshalTypeError's Err, under go1.27's
// JSON v2), and that file does not parse as JSON at all.
func refusal(file string, err error) error {
	var syntax *json.SyntaxError
	var typ *json.UnmarshalTypeError
	r := lang.ReadFailed
	switch {
	case errors.Is(err, regfile.ErrNotRegular):
		r = lang.NotRegular
	case errors.Is(err, errConfigOverCap):
		r = lang.OverCap
	case errors.As(err, &syntax):
		r = lang.NotJSON
	case errors.As(err, &typ):
		r = lang.WrongShape
	}
	return &lang.Refusal{File: file, Reason: r, Err: err}
}

// walked is what Build's walk found: per producer, the repository's files
// its resolver claims under its units, as slash paths relative to root,
// sorted, and their count; each directory a producer's rule left out, by
// path, sorted; and the directories skipped by name, by kind.
type walked struct {
	files   [][]string
	total   int
	left    []graph.LeftDir
	skipped Skipped
}

// claimed is Build's walk of root for ps. It skips the directories skipDir
// names and counts them (Skipped), then leaves out each directory a
// producer's resolver leaves out (lang.Leaver), or unopened does, and names
// it; a directory below either is not walked. claims.producer picks a file's producer: the
// one rule UnitOf files a single path by, though UnitOf asks no Leaver.
func claimed(root string, ps []producer, unopened notOpened) (walked, error) {
	cl := claimsOf(ps)
	leavers := append(cl.reg.Leavers(), unopened)
	w := walked{files: make([][]string, len(ps))}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel == "." {
				return nil
			}
			if skipDir(d.Name()) {
				w.skipped.count(d.Name())
				return filepath.SkipDir
			}
			if why, ok := leftOut(leavers, root, rel); ok {
				w.left = append(w.left, graph.LeftDir{Path: rel, Why: why})
				return filepath.SkipDir
			}
			return nil
		}
		if i, ok := cl.producer(root, rel); ok {
			w.files[i] = append(w.files[i], rel)
			w.total++
		}
		return nil
	})
	for i := range w.files {
		sort.Strings(w.files[i])
	}
	slices.SortFunc(w.left, func(a, b graph.LeftDir) int { return strings.Compare(a.Path, b.Path) })
	return w, err
}

// leftOut is the reason of the first of leavers that leaves rel, a
// directory's slash path relative to root, out of a walk; false where none
// does.
func leftOut(leavers []lang.Leaver, root, rel string) (string, bool) {
	for _, l := range leavers {
		if why, ok := l.LeftOut(root, rel); ok {
			return why, true
		}
	}
	return "", false
}

// count adds one directory skipDir names, named name, to its kind; .git,
// .rashomon and .pgraph are not counted (Skipped).
func (s *Skipped) count(name string) {
	switch name {
	case ".git", ".rashomon", ".pgraph":
	case "node_modules":
		s.NodeModules++
	case "__pycache__":
		s.PyCache++
	default:
		s.Dot++
	}
}

// claims is the rule Build claims a file by: the producers' resolvers in a
// registry, in configuration order, and each language's producer.
type claims struct {
	ps  []producer
	reg lang.Registry
	at  map[string]int
}

func claimsOf(ps []producer) claims {
	c := claims{ps: ps, at: map[string]int{}}
	for i, p := range ps {
		c.reg.Register(p.res)
		c.at[p.res.Lang()] = i
	}
	return c
}

// producer is the index in ps of the producer whose resolver claims rel, a
// slash path relative to root, false where no resolver claims it or rel is
// under none of that producer's units.
func (c *claims) producer(root, rel string) (int, bool) {
	res, ok := c.reg.For(root, rel)
	if !ok {
		return 0, false
	}
	i := c.at[res.Lang()]
	return i, under(rel, c.ps[i].paths)
}

// skipDir reports whether Build's walk skips a directory named name: a dot
// directory, node_modules or __pycache__ (W-DEBT.6).
func skipDir(name string) bool {
	return strings.HasPrefix(name, ".") || name == "node_modules" || name == "__pycache__"
}

// UnitOf is the unit an index built under c files a path in, by the rule
// Build claims files by: rel, a slash path relative to the index root, is
// under no directory Build's walk skips by name, a resolver claims it, and
// it is under one of that resolver's language's units; the resolver's Unit
// then names it. false for a path Build would not index, with one known
// exception: a directory a language's rule leaves out of Build's walk by a
// stat (lang.Leaver; a Python environment, which holds pyvenv.cfg) is not
// seen here, so a path under one inside a unit is filed in that unit though
// Build holds no file there, until the Stop asks the language's rule
// (TestUnitOf_KnownLimit_APathUnderANamedEnvironmentStillMapsToItsUnit).
// It reads no file, so the Stop maps the paths a session wrote with it
// without loading the graph; the error is the configuration's, as
// Build's would be.
func UnitOf(c Config) (func(root, rel string) (graph.ID, bool), error) {
	ps, err := producers(c, resolverFor)
	if err != nil {
		return nil, err
	}
	cl := claimsOf(ps)
	return func(root, rel string) (graph.ID, bool) {
		dirs := strings.Split(rel, "/")
		for _, d := range dirs[:len(dirs)-1] {
			if skipDir(d) {
				return "", false
			}
		}
		i, ok := cl.producer(root, rel)
		if !ok {
			return "", false
		}
		return cl.ps[i].res.Unit(root, rel)
	}, nil
}

// under reports whether rel is at or below one of paths ("." is the root).
func under(rel string, paths []string) bool {
	for _, p := range paths {
		if p == "." || p == "" || rel == p || strings.HasPrefix(rel, p+"/") {
			return true
		}
	}
	return false
}

// producerOf is the producer the header names for res where recs, what it
// wrote, holds a record with provenance: the string res states
// (lang.Versioned), the one a hook compares, or for a reader that states
// none, extractor/version from the first such record.
func producerOf(res lang.Resolver, recs []graph.Record) (string, bool) {
	for _, r := range recs {
		var p graph.Prov
		switch {
		case r.Node != nil:
			p = r.Node.Prov
		case r.Edge != nil:
			p = r.Edge.Prov
		}
		if p.Extractor != "" {
			if v, ok := res.(lang.Versioned); ok {
				return v.Producer(), true
			}
			return p.Extractor + "/" + p.Version, true
		}
	}
	return "", false
}

// repoNode is the node that stands for the repository: its id as the
// header carries it, and whether that id is ephemeral.
func repoNode(rid string, ephemeral bool, rev graph.Rev) graph.Node {
	attrs := map[string]string{"rid": rid}
	if ephemeral {
		attrs["ephemeral"] = "true"
	}
	return graph.Node{ID: graph.RepoNodeID(rid), Kind: "repo", Tier: graph.Proven, Conf: 1.0, Rev: rev, Attrs: attrs,
		Prov: graph.Prov{Extractor: "index", Version: "1"}}
}

func apply(s *graph.Store, recs []graph.Record) {
	for _, r := range recs {
		switch {
		case r.Node != nil:
			s.AssertNode(*r.Node)
		case r.Edge != nil:
			s.AssertEdge(*r.Edge)
		}
	}
}

// declared is the records of the configuration's lessons and decisions: a
// declared node each, and an applies_to edge to every target. An entry is
// read only under its kind's own id (les:B227 for a lesson): the id of a
// file, a unit or a symbol would write a declared node over the code's own,
// and a kind that is none of knowledge's would stand in the store as one.
func declared(c Config, rev graph.Rev) []graph.Record {
	var recs []graph.Record
	for _, k := range c.Knowledge {
		pre, rest, ok := strings.Cut(k.ID, ":")
		if !ok || pre == "" || rest == "" || knowledge.NodeID(k.Kind, rest) != graph.ID(k.ID) {
			continue
		}
		id := graph.ID(k.ID)
		recs = append(recs, graph.Record{Node: &graph.Node{ID: id, Kind: k.Kind, Tier: graph.Declared, Conf: 1.0, Rev: rev,
			Attrs: map[string]string{"title": k.Title, "text": k.Text, "clause": k.Clause, "source": k.Source}}})
		for _, t := range k.AppliesTo {
			recs = append(recs, graph.Record{Edge: &graph.Edge{Src: id, Pred: graph.AppliesTo, Dst: graph.ID(t), Tier: graph.Declared, Conf: 1.0, Rev: rev}})
		}
	}
	return recs
}

// ErrNoConfig is Build's answer when root has no configuration.
var ErrNoConfig = errors.New("graph: no " + ConfigFile)
