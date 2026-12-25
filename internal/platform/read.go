package platform

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// MaxFamilies caps the packages one Read gives a family. The rest are
// counted in PlatformRead.More, and the ledger owes one unknown row for
// them, so a session that wrote a thousand packages costs the same as one
// that wrote sixty-four.
const MaxFamilies = 64

// maxDirEntries bounds the entries Read lists of a package's directory to
// find a test file: past it, a directory with none among them reads as
// having none, so its package is never met.
const maxDirEntries = 4096

// Read is the ledger verb's and the Stop's view of the platform graph for
// the run's writes: one family per Go package a written .go file belongs
// to (Go's rule, D132), sorted by Package, at most MaxFamilies. The log and
// digests are read only as the pair pgraph's walk file names by sha256
// (walk.go); any other pair, and a log with no walk file beside it, reads
// LogUnreadable.
// With no log (LogPath "", or gone by the time it is opened) every family
// is FactsUnknown and none is judged. A log read whole gives each package
// FactsKnown and its Hash where the sync's digests vouch for its files
// (fresh), FactsStale where they do not, and FactsNew where the log holds
// no such package; each such family also says whether its directory holds
// a test file. Ahead of those three, a package with a written file that no
// build configuration of the log compiles is FactsUntracked, held by the log
// or not, and names those files (buildcfg.go, PF-PL12); after it, one whose
// own code calls through package reflect, or that holds a file importing "C",
// is FactsBoundary, held or not (boundary.go, PF-PL11). A log that cannot be
// read whole, or is no regular file, is LogUnreadable, and one held past the crash guard (or RunView.Deadline)
// LogTimedOut, as is one whose packages' files are not hashed, or not looked at
// for an import of "C", by then, each with no family: never a partial answer. A path that is
// no .go file, or in no package, names none, and so does every path when
// Root is "": a relative path would be read against the process's
// directory.
func Read(run RunView) verify.PlatformRead {
	out := verify.PlatformRead{Log: verify.LogNone, Families: []verify.PlatformFamily{}}
	if run.Root == "" {
		return out
	}
	locs, written := writtenPackages(run)
	pkgs := make([]string, 0, len(locs))
	for pkg := range locs {
		pkgs = append(pkgs, pkg)
	}
	slices.Sort(pkgs)
	if len(pkgs) > MaxFamilies {
		out.More, pkgs = len(pkgs)-MaxFamilies, pkgs[:MaxFamilies]
	}
	if len(pkgs) == 0 {
		return out
	}
	hashes := map[string]string{}
	var dg *digests
	var cfgs []buildConfig
	seen := &configCounts{}
	var until context.Context // the deadline of a read with a log, which alone looks at the packages
	if run.LogPath != "" {
		var paths []string
		for _, pkg := range pkgs {
			paths = append(paths, written[pkg]...)
		}
		guard := deadline
		if run.Deadline > 0 {
			guard = run.Deadline
		}
		ctx, cancel := context.WithTimeout(context.Background(), guard)
		defer cancel()
		until = ctx
		// The walk file first, then the log, then the digests: each is
		// checked against the one walk file read, so a sync that renames
		// either between the reads makes the pair read unknown. A walk file
		// that vouches for no pair ends the read before the log is opened, and
		// with no walk file a log is looked for and never read (vouchedImpact).
		vouched, verr := readVouch(run.Root)
		if verr != nil {
			return verify.PlatformRead{Log: verify.LogUnreadable, Families: []verify.PlatformFamily{}}
		}
		fams, err := vouchedImpact(ctx, run, paths, vouched, seen)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case errors.Is(err, context.DeadlineExceeded):
			return verify.PlatformRead{Log: verify.LogTimedOut, Families: []verify.PlatformFamily{}}
		case err != nil:
			return verify.PlatformRead{Log: verify.LogUnreadable, Families: []verify.PlatformFamily{}}
		default:
			out.Log = verify.LogRead
		}
		for _, f := range fams {
			hashes[f.Package] = f.Hash
		}
		if out.Log == verify.LogRead {
			var err error
			dg, err = readDigests(run.Root)
			dg.within(ctx)
			if err != nil || dg.sum != vouched.digests {
				return verify.PlatformRead{Log: verify.LogUnreadable, Families: []verify.PlatformFamily{}}
			}
			cfgs = seen.tracked()
			for _, c := range cfgs {
				out.TrackedConfigs = append(out.TrackedConfigs, c.name)
			}
		}
	}
	hashed := 0
	for _, pkg := range pkgs {
		l := locs[pkg]
		f := verify.PlatformFamily{Package: pkg, Dir: l.dir, ModuleDir: l.modDir, Facts: verify.FactsUnknown}
		if out.Log == verify.LogRead {
			f.Tests = hasTests(run.Root, l.dir)
			f.UntrackedFiles = untracked(run.Root, written[pkg], cfgs)
			var err error
			if f.Boundary, f.BoundaryFiles, err = packageBoundary(until, run.Root, l.dir, seen.within(pkg)); err != nil {
				return verify.PlatformRead{Log: verify.LogTimedOut, Families: []verify.PlatformFamily{}}
			}
			h, held := hashes[pkg]
			switch {
			case len(f.UntrackedFiles) > 0:
				f.Facts = verify.FactsUntracked
			case f.Boundary != "":
				f.Facts = verify.FactsBoundary
			case !held:
				f.Facts = verify.FactsNew
			case fresh(run.Root, dg, pkg, written[pkg], &hashed):
				f.Facts, f.Hash = verify.FactsKnown, h
			default:
				f.Facts = verify.FactsStale
			}
		}
		out.Families = append(out.Families, f)
	}
	if dg.timedOut() {
		return verify.PlatformRead{Log: verify.LogTimedOut, Families: []verify.PlatformFamily{}}
	}
	return out
}

// vouchedImpact is the families of paths from the log of run that v vouches
// for. With no walk file nothing vouches for a log: one that is there is
// errNotVouched and none of it is read, and none there is fs.ErrNotExist.
func vouchedImpact(ctx context.Context, run RunView, paths []string, v vouch, seen *configCounts) ([]Family, error) {
	if !v.on {
		f, err := openUnder(run.Root, run.LogPath)
		if err != nil {
			return nil, err
		}
		f.Close() //nolint:errcheck // read-only
		return nil, errNotVouched
	}
	return impactVouched(ctx, run.Root, run.LogPath, paths, MaxLogBytes, v.log, seen)
}

// writtenPackages is where each package that a .go file run wrote belongs to is
// (Go's rule, D132), and the files written of each, by its import path.
func writtenPackages(run RunView) (locs map[string]pkgLoc, written map[string][]string) {
	mods := map[string]goMod{}
	locs, written = map[string]pkgLoc{}, map[string][]string{}
	for _, p := range run.WrittenPaths {
		if !strings.HasSuffix(p, ".go") {
			continue
		}
		if l := locate(run.Root, p, mods); l.pkg != "" {
			locs[l.pkg] = l
			written[l.pkg] = append(written[l.pkg], p)
		}
	}
	return locs, written
}

// hasTests reports a regular file named *_test.go among the first
// maxDirEntries entries of the directory dir names under root. A path that
// is not a directory has none: regfile.OpenDir opens without blocking and
// refuses it, so a named pipe at the path cannot hold the read (M5).
func hasTests(root, dir string) bool {
	d, err := regfile.OpenDir(filepath.Join(root, filepath.FromSlash(dir)))
	if err != nil {
		return false
	}
	defer d.Close()
	es, _ := d.ReadDir(maxDirEntries)
	return slices.ContainsFunc(es, func(e fs.DirEntry) bool {
		return e.Type().IsRegular() && strings.HasSuffix(e.Name(), "_test.go")
	})
}
