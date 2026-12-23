package index

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang"
)

// maxSeen is how many files and directories a repository with no
// configuration is looked through for its projects before the walk opens
// no further directory. What is read after is what it bounds: the Go 1.27
// tree is 17,300 of them, and its graph took 3 seconds and 1 GB of heap at
// the most (2026-12-22, an arm64 laptop), so this many take about 5 seconds
// and 2 GB.
const maxSeen = 30_000

// reading is how a repository is read into a graph: the languages whose
// rules find its units where it declares none, the resolver of a language,
// how a resolver reads files, and how many files and directories are looked
// through for units, 0 for all of them.
type reading struct {
	reg      *lang.Registry
	resolver func(name string, c Config) (lang.Resolver, error)
	extract  func(r lang.Resolver, root string, files []string, rev graph.Rev) ([]graph.Record, error)
	most     int
}

// provenOnly is the reading `rashomon graph index` writes an index from: what a
// language's producer proves, or its error.
func provenOnly() reading { return reading{resolver: resolverFor, extract: lang.Resolver.Extract} }

// inMemory is the reading of a repository nothing was set up in: where a
// language's producer has not run, the files' own source (lang.InProcess).
func inMemory() reading {
	return reading{reg: Wire(), resolver: resolverFor, extract: inProcess, most: maxSeen}
}

func inProcess(r lang.Resolver, root string, files []string, rev graph.Rev) ([]graph.Record, error) {
	if p, ok := r.(lang.InProcess); ok {
		return p.ExtractInProcess(root, files, rev)
	}
	return r.Extract(root, files, rev)
}

// DiscoverUnits is the units of root by the manifests in it (go.mod,
// package.json and the like: lang.Inferrer.Manifests) of each language Wire
// registers, whether or not root declares any. It reads no manifest and
// writes nothing. The walk goes a level at a time and opens no directory
// past maxSeen files and directories, so a project near the root is found
// however large one below it is. No unit is ErrNoConfig, the error naming
// the manifests looked for.
func DiscoverUnits(root string) ([]Unit, error) {
	units, _, err := inMemory().discover(root)
	return units, err
}

// BuildInMemory is the graph of root at commit with nothing set up first:
// the units its configuration declares, or, where it has no configuration,
// those DiscoverUnits finds, each language read by its producer's output
// where there is one and by the files' own source where there is none
// (lang.InProcess). What the source says is never proven, and the header
// names the reader that said it. It writes nothing. Each directory the walk
// did not open and each path a language's rule left out is among
// Result.Left, so an absence there is no absence in the repository. A
// configuration that is there and does not read is the error.
func BuildInMemory(root, commit string) (Result, error) { return inMemory().build(root, commit) }

func (m reading) build(root, commit string) (Result, error) {
	c, err := ReadConfig(root)
	switch {
	case err == nil:
		return m.index(root, commit, c, found{})
	case !errors.Is(err, fs.ErrNotExist):
		return Result{}, err
	}
	units, f, err := m.discover(root)
	if err != nil {
		return Result{}, err
	}
	return m.index(root, commit, Config{Units: units}, f)
}

// found is what a search for units left out: the directories it did not
// go into, which the index does not either, and the paths a language's rule
// made no unit of.
type found struct {
	unopened notOpened
	loose    []graph.LeftDir
}

// notOpened is why each of some directories was not gone into, by path: a
// lang.Leaver of them, so the walk of an index leaves them out and names
// them.
type notOpened map[string]string

// LeftOut is why rel is not gone into, false where it is.
func (n notOpened) LeftOut(_, rel string) (string, bool) {
	why, ok := n[rel]
	return why, ok
}

func (m reading) discover(root string) ([]Unit, found, error) {
	files, left, err := walkFiles(root, m.reg.Leavers(), m.most)
	if err != nil {
		return nil, found{}, err
	}
	f := found{unopened: notOpened{}}
	for _, l := range left {
		f.unopened[l.Path] = l.Why
	}
	inf, loose, manifests := unitsOf(m.reg, files)
	for _, l := range loose {
		f.loose = append(f.loose, graph.LeftDir{Path: l.Path, Why: l.Why})
	}
	slices.SortFunc(f.loose, func(a, b graph.LeftDir) int {
		return cmp.Or(strings.Compare(a.Path, b.Path), strings.Compare(a.Why, b.Why))
	})
	f.loose = slices.Compact(f.loose)
	if len(inf) == 0 {
		return nil, f, noUnit(manifests)
	}
	units := make([]Unit, 0, len(inf))
	for _, u := range inf {
		units = append(units, u.declared())
	}
	return units, f, nil
}

// noUnit is the error of a root no unit was found in.
func noUnit(manifests []string) error {
	return fmt.Errorf("%w: no unit inferred from %s", ErrNoConfig, strings.Join(manifests, ", "))
}
