// Package scip proves what the structural reader (package treesit) reads,
// from the index a compiler's own indexer wrote beside the source: a file
// named Sidecar, in a unit's directory or at the root, in the SCIP format
// that scip-typescript and the indexers of other languages write. The
// indexer runs out of band, by hand or in CI; nothing here starts a process
// or opens a socket, and the format is read by this package's own few lines
// (wire.go), so no generated code and no indexer is linked in.
//
// Identity stays the structural reader's: every id is one it gives, so an
// overlay of a file being edited replaces what the index said of it. The
// SCIP index adds proof. A declaration it defines is proven, and so is each
// use its compiler bound: a call, a reference, an import, a type that
// implements another. A call through an interface may call each method that
// implements it, and is recorded as that and no more.
//
// The format holds no digest of the source it was made from, so a document
// is held against the file as it stands (source.current). One that differs
// proves nothing of the file: the file is read by breadth and named among
// the refusals, since what it calls is then not known.
//
// An indexer that keeps a file's text lets the two be compared whole. Where it
// does not, names are what is compared: that of each definition, and of each
// declaration the file has. A use is proven where the name of what it is of
// stands in its place. Another name there may be one the file gives it, as an
// import under a name of its own does, or an edit made since; the index cannot
// say which, so the use is written by name and not proven. An edit that moves
// no place the index has, and declares nothing, is still not seen where it adds
// a use, where it changes one for another of the same name, a.open() for
// b.open(), or where it changes the name of a package a file imports.
package scip

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang/treesit"
	"github.com/altrace-dev-role/rashomon/internal/rootio"
)

// Sidecar is the name an index has.
const Sidecar = "index.scip"

// maxSidecarBytes bounds one index read. The index of a large project runs
// to tens of megabytes; one over this is refused and named.
const maxSidecarBytes = 128 << 20

// maxSourceBytes bounds one source file read, as treesit bounds it.
const maxSourceBytes = 1 << 20

// The provenance of what this package writes, and its half of the string
// Producer states.
const (
	provExtractor = "scip"
	provVersion   = "2"
)

// staleReason is why a file whose document no longer describes it is among
// the refusals.
const staleReason = "changed since " + Sidecar + " was written: read by its structure alone, and what it calls is not known"

// Resolver is treesit's resolver of one language with Extract proven by an
// index. Everything else, the overlay a hook runs among it, is treesit's.
type Resolver struct{ treesit.Resolver }

// Producer is the string this version of the reader writes into an index
// header as the producer of its records (lang.Versioned): this package's
// and treesit's, since the records hold both, so a new version of either
// makes the index an older reader's.
func (r Resolver) Producer() string {
	return provExtractor + "/" + provVersion + "+" + r.Resolver.Producer()
}

// Uses is treesit's, for a file no index describes as it stands, and for
// one an index does, what treesit says of it and every use of a symbol the
// index binds: calls, proven, the calls a dispatch may make, which rest on
// every implementer the index names, and references.
func (r Resolver) Uses() []lang.Uses {
	out := r.Resolver.Uses()
	bound := graph.Carried{graph.Calls, graph.MayCall, graph.References}
	return append(out, lang.Uses{Extractor: provExtractor, Lang: out[0].Lang, Suffixes: slices.Clone(out[0].Suffixes),
		Carried: append(bound, out[0].Carried...), Whole: graph.Carried{graph.MayCall}, Proves: true})
}

// Extract is treesit's records of files, each one an index confirms made
// proven, and with them the uses the index binds. An index that cannot be
// read, and a file that changed since, are named among the graph.Refusals
// it returns beside the records.
func (r Resolver) Extract(root string, files []string, rev graph.Rev) ([]graph.Record, error) {
	recs, err := r.Resolver.Extract(root, files, rev)
	var refused graph.Refusals
	if err != nil && !errors.As(err, &refused) {
		return nil, err
	}
	rt, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer rt.Close() //nolint:errcheck // the root holds only a directory handle
	docs, bad := r.documents(rt, files)
	refused = append(refused, bad...)
	p := prover{r: r, rev: rev, modules: map[string]string{}, targets: map[string]target{}, impls: map[string][]string{},
		seen: map[string]bool{}, weak: map[string]*graph.Edge{}, renamed: map[string]bool{}}
	for _, d := range docs {
		if _, ok := r.Module(d.path); !ok {
			continue // in no unit, so treesit passed it
		}
		s, ok := read(rt, d)
		if !ok {
			continue // treesit refused it
		}
		if !s.current {
			refused = append(refused, graph.Refusal{Path: d.path, Reason: staleReason})
		}
		p.sources = append(p.sources, s)
	}
	recs = p.prove(recs)
	if len(refused) > 0 {
		return recs, refused
	}
	return recs, nil
}

// documents is the document of each of files an index holds, in the order
// of files. The index in a unit's directory stands before the root's.
func (r Resolver) documents(rt *os.Root, files []string) ([]document, graph.Refusals) {
	dirs := slices.Clone(r.Units)
	slices.SortFunc(dirs, func(a, b string) int { return len(b) - len(a) })
	if dirs = slices.DeleteFunc(dirs, func(d string) bool { return d == "." }); len(r.Units) > 0 {
		dirs = append(dirs, ".")
	}
	by := map[string]document{}
	var refused graph.Refusals
	for _, dir := range dirs {
		at := path.Join(dir, Sidecar)
		b, err := rootio.ReadRegular(rt, filepath.FromSlash(at), maxSidecarBytes)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		var docs []document
		if err == nil {
			docs, err = parseIndex(b, dir)
		}
		if err != nil {
			refused = append(refused, graph.Refusal{Path: at, Reason: reason(err)})
			continue
		}
		for _, d := range docs {
			if _, ok := by[d.path]; !ok {
				by[d.path] = d
			}
		}
	}
	var out []document
	for _, f := range files {
		if d, ok := by[f]; ok {
			out = append(out, d)
		}
	}
	return out, refused
}

// reason is a read error's words without the path, which the refusal names.
func reason(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}
