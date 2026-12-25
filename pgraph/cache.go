package pgraph

import (
	"path/filepath"
	"runtime"
	"strings"

	"golang.org/x/tools/go/packages"
)

// ExtractStats counts the packages of one extraction: PkgsCached had their
// facts taken from the log, PkgsExtracted were walked.
type ExtractStats struct{ PkgsTotal, PkgsCached, PkgsExtracted int }

// ExtractCached is Extract(p), the same triples in the same order, with the
// facts of each clean package taken from prev, the log an earlier sync left,
// and not read from its syntax again (PF-PL6). prevDigests is what that sync
// read (DecodeDigests). A package is clean when
//
//   - prev holds live PROVEN facts of it under p's config, every one written
//     by this extractor version;
//   - its compiled files are the ones prevDigests names for it, each at the
//     same sha256; and
//   - everything it imports, transitively, is clean, or is outside p where
//     its content is fixed: the standard library, or a module go.mod names by
//     its version and replaces with no directory (fixedContent).
//
// The third is what makes the first two enough. go/types resolves a call or a
// method set through the packages imported, so a package whose own files are
// unchanged can still have changed facts, but only if something it imports
// changed. A satisfaction fact joins two packages neither of which need import
// the other, so it is reused only where both are clean.
//
// The caller vouches for what no argument here can show: that prevDigests was
// written by the last sync of prev, and that no go.mod or go.sum changed
// since, either of which can move a dependency to another version under
// unchanged source. Tree.Before is how a sync checks the second. A changed Go
// toolchain is seen by neither, as it is not by WalkDigest. With prev or
// prevDigests nil nothing is clean and this is Extract.
//
// Time is O(live facts + files) to decide, then Extract's own for the
// packages that are not clean. Naming still reads the whole program's syntax
// (newNamer), since a package that is walked may name any other's symbols.
func ExtractCached(p *Program, prev *Log, prevDigests map[string]map[string]string) ([]Triple, ExtractStats) {
	clean := cleanPackages(p, prev, prevDigests)
	st := ExtractStats{PkgsTotal: len(p.pkgs), PkgsCached: len(clean), PkgsExtracted: len(p.pkgs) - len(clean)}
	if len(clean) == 0 {
		return Extract(p), st
	}
	cfg := p.cfg.String()
	var kept []Triple
	for _, f := range prev.live {
		if f.tier != Proven || f.config != cfg || !clean[ownerPackage(f.t.Subject)] {
			continue
		}
		switch f.t.Predicate {
		case Declares, Calls, Embeds:
			kept = append(kept, f.t)
		case Implements, ImplementsViaPointer:
			if clean[ownerPackage(f.t.Object)] {
				kept = append(kept, f.t)
			}
		}
	}
	return extractExcept(p, clean, kept), st
}

// cleanPackages is the import paths of p's clean packages (ExtractCached).
func cleanPackages(p *Program, prev *Log, prevDigests map[string]map[string]string) map[string]bool {
	if prev == nil || len(prevDigests) == 0 {
		return nil
	}
	cfg, label := p.cfg.String(), gotypesProducer().String()
	held, foreign := map[string]bool{}, map[string]bool{}
	for _, f := range prev.live {
		if f.tier != Proven {
			continue
		}
		if f.config != cfg {
			// A digests file does not say which config it was written under.
			// A log synced under two may hold this one's facts from before
			// the files the digests name.
			return nil
		}
		// Reconcile moves a fact that still holds to the label of the version
		// that found it again, but a log written before it did can hold one
		// package's facts under two, and neither half alone is its facts.
		if owner := ownerPackage(f.t.Subject); f.extractor == label {
			held[owner] = true
		} else {
			foreign[owner] = true
		}
	}
	sums := make(map[string]string, len(p.files))
	for _, f := range p.files {
		sums[f.Path] = f.SHA256
	}
	scanned := make(map[*packages.Package]bool, len(p.pkgs))
	for _, pk := range p.pkgs {
		scanned[pk] = true
	}
	memo, std := map[*packages.Package]bool{}, stdRoot(p.pkgs)
	var isClean func(pk *packages.Package) bool
	isClean = func(pk *packages.Package) bool {
		if c, ok := memo[pk]; ok {
			return c
		}
		var c bool
		if scanned[pk] {
			c = held[pk.PkgPath] && !foreign[pk.PkgPath] && sameFiles(p.root, pk, sums, prevDigests[pk.PkgPath])
		} else {
			// A package of another module under the sync root is one p does
			// not hold but prevDigests names: its files may have moved on.
			c = len(prevDigests[pk.PkgPath]) == 0 && fixedContent(pk, std)
		}
		for _, imp := range pk.Imports {
			c = c && isClean(imp)
		}
		memo[pk] = c
		return c
	}
	clean := map[string]bool{}
	for _, pk := range p.pkgs {
		if isClean(pk) {
			clean[pk.PkgPath] = true
		}
	}
	return clean
}

// sameFiles is whether pk's compiled files are exactly prev's, by path and
// sha256. sums is keyed relative to the scan root and prev to the sync root,
// which for a nested module is above it, so prev's paths must be pk's under
// one common prefix.
func sameFiles(root string, pk *packages.Package, sums, prev map[string]string) bool {
	if len(prev) == 0 {
		return false
	}
	now := make(map[string]string, len(pk.CompiledGoFiles))
	one := ""
	for _, f := range pk.CompiledGoFiles {
		rel, err := normaliseUnder(root, f)
		if err != nil {
			return false
		}
		now[rel], one = sums[rel], rel
	}
	if len(now) != len(prev) {
		return false
	}
	for q := range prev {
		prefix, ok := strings.CutSuffix(q, one)
		if !ok || prefix != "" && !strings.HasSuffix(prefix, "/") {
			continue
		}
		same := true
		for rel, sum := range now {
			same = same && sum != "" && prev[prefix+rel] == sum
		}
		if same {
			return true
		}
	}
	return false
}

// fixedContent is whether pk, a package outside the program, is one whose
// content cannot change while go.mod and go.sum do not: a package of a module
// they name by version, which the go tool reads from the module cache, or of
// the standard library, the packages under std (stdRoot). The module says
// which, as the go tool resolved it (packages.Module), and never the path: a
// directory a go.mod replace names is not fixed, whatever it is called (a
// checkout under repo@v2/, a ./deps/x@v1.0.0), and neither is a package of the
// main module that ./... leaves out. Its importers are always walked: nothing
// records what it held at the last sync.
func fixedContent(pk *packages.Package, std string) bool {
	if pk.PkgPath == "unsafe" {
		return true
	}
	if mod := pk.Module; mod != nil {
		// A replacement by a directory is the one with no version.
		return !mod.Main && (mod.Replace == nil || mod.Replace.Version != "")
	}
	last := ""
	for _, f := range pk.CompiledGoFiles {
		dir := filepath.Dir(f)
		if dir == last {
			continue
		}
		if !under(std, dir) {
			return false
		}
		last = dir
	}
	return len(pk.CompiledGoFiles) > 0
}

// stdRoot is the directory the standard library's packages lie under, its
// links resolved, or "" where it is not known, and then no package is taken
// as the standard library's. It is the Go root's src. A binary built with
// -trimpath, as a release is, knows no Go root, and there it is the directory
// the load read the standard library from (loadedStd).
func stdRoot(pkgs []*packages.Package) string {
	src := ""
	if g := runtime.GOROOT(); g != "" {
		src = filepath.Join(g, "src")
	} else if src = loadedStd(pkgs); src == "" {
		return ""
	}
	real, err := filepath.EvalSymlinks(src)
	if err != nil {
		return ""
	}
	return real
}

// loadedStd is the directory package runtime was loaded from, less its name,
// or "" where nothing pkgs import, transitively, imports it. The go command
// looks for an import in the standard library before any module, so no replace
// can put another directory at that path.
func loadedStd(pkgs []*packages.Package) string {
	src := ""
	packages.Visit(pkgs, func(pk *packages.Package) bool {
		if pk.PkgPath == "runtime" && len(pk.CompiledGoFiles) > 0 {
			src = filepath.Dir(filepath.Dir(pk.CompiledGoFiles[0]))
		}
		return src == ""
	}, nil)
	return src
}

// under is whether dir, its links resolved, is root or lies below it. A root
// of "" holds nothing.
func under(root, dir string) bool {
	real, err := filepath.EvalSymlinks(dir)
	if root == "" || err != nil {
		return false
	}
	rel, err := filepath.Rel(root, real)
	return err == nil && filepath.IsLocal(rel)
}

// ownerPackage is the import path of the package an id Extract writes as a
// subject, or as the interface of a satisfaction fact, belongs to; "" for any
// other. It reads from the right: an import path may hold dots, and so
// example.com/m/a is a prefix of example.com/m/a.b, while the names after it
// hold none (identity.go), and every such symbol is of package scope.
func ownerPackage(id string) string {
	kind, s, _ := strings.Cut(id, ":")
	names := 0
	switch kind {
	case "pkg":
	case "func", "type":
		names = 1
	case "method":
		names = 2
	default:
		return ""
	}
	for ; names > 0; names-- {
		i := strings.LastIndexByte(s, '.')
		if i < 0 {
			return ""
		}
		s = s[:i]
	}
	return s
}

// HoldsDispatch is whether the log holds live ALGORITHMIC facts under cfg
// that this version of Dispatch wrote: whether a sync may leave them as they
// are for now (SyncOptions.KeepDispatch).
func (l *Log) HoldsDispatch(cfg Config) bool {
	label, config := chaProducer().String(), cfg.String()
	for _, f := range l.live {
		if f.tier == Algorithmic && f.config == config && f.extractor == label {
			return true
		}
	}
	return false
}
