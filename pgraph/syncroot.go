package pgraph

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

// Where a sync writes, relative to its sync root (card PL-WIRE1). The
// rashomon ledger verb reads both files at the same place and imports nothing
// from here: the names are the boundary, as LogHeader is, and its own copies
// are pinned against these by a test that runs this command and then the
// verb.
//
// The directory is pgraph's own, in the repository's tree: pgraph is a tool
// the person runs, rashomon writes no file in a repository, and deleting the
// directory forgets the graph. The log is names read from the tree's own
// source (packages, functions, the calls between them), so next to the source
// it holds nothing the tree does not already hold. Its name starts with a
// dot, which the go tool skips when it resolves ./..., so the log never
// becomes part of the graph it describes, and the command writes a
// .gitignore of "*" into it so a commit of the tree does not pick it up.
const (
	StateDir    = ".pgraph"
	LogFile     = "pgraph.log"
	DigestsFile = "pgraph.digests"
	SymbolsFile = "pgraph.symbols" // symbols.go: where each symbol is and what its doc says
)

// DigestsHeader is the first line of a digests file: one line per Go file a
// sync read, "package path sha256", tab-separated, path relative to the sync
// root and slash-separated, in path order. A reader compares a file's content
// now against it to tell whether the log's facts about its package still hold
// (PF-PL6, first half). A change of line meaning takes a new header.
const DigestsHeader = "pgraph-digests v0"

// MaxModules bounds the go.mod files one sync root may hold.
const MaxModules = 256

// ScanRoots is every directory at or under root that holds a go.mod, root
// first when it holds one, then in path order: the scan roots one sync
// loads. Directories the go tool ignores (testdata, and names starting with
// . or _) and vendor are not walked, so a fixture module is never a scan
// root; symbolic links are not followed. None is an error, and so is more
// than MaxModules, and so is a go.mod that is not a regular file (a link,
// say): the go tool would take its directory as a module, and leaving it out
// without a word would write a graph that reads as the whole tree's. That one
// is a *LoadError, the tree's own refusal. For the same reason a go.mod that
// cannot be looked at is an error; only one that is not there is no module.
func ScanRoots(root string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		if n := d.Name(); p != root && (n == "testdata" || n == "vendor" || strings.HasPrefix(n, ".") || strings.HasPrefix(n, "_")) {
			return filepath.SkipDir
		}
		gomod := filepath.Join(p, "go.mod")
		fi, err := os.Lstat(gomod)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return nil
		case err != nil:
			return fmt.Errorf("pgraph: looking for a module: %w", err)
		case fi.IsDir():
			return nil
		case !fi.Mode().IsRegular():
			return &LoadError{[]string{gomod + " is not a regular file, so its module cannot be synced"}}
		case len(out) == MaxModules:
			return fmt.Errorf("pgraph: more than %d modules under %s", MaxModules, root)
		}
		out = append(out, p)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("pgraph: no go.mod at or under %s", root)
	}
	return out, nil
}

// SyncPrograms reconciles the PROVEN facts of every program in progs, then
// their ALGORITHMIC dispatch facts, into l at commit, as one program per
// tier: Reconcile retracts whatever a producer held under a config and was
// not given, so syncing module by module would retract each module's facts
// in the next one's pass. Every program must have been loaded under one
// Config, with dependency bodies (Load). Dispatch runs per program, so a call
// from one module into another is no may-call fact.
func SyncPrograms(l *Log, progs []*Program, commit string) (proven, algorithmic Delta, err error) {
	r, err := SyncIncremental(l, progs, commit, SyncOptions{})
	return r.Proven, r.Algorithmic, err
}

// SyncOptions is what one sync may reuse of the sync before it. The zero
// value reuses nothing.
type SyncOptions struct {
	// Prev is the digests the log's last sync wrote (DecodeDigests), which
	// ExtractCached reuses PROVEN facts by; see it for what the caller vouches
	// for. nil extracts every package.
	Prev map[string]map[string]string
	// KeepDispatch leaves the ALGORITHMIC facts as the log holds them:
	// Dispatch does not run, and the programs may come from LoadScanRoot.
	KeepDispatch bool
}

// SyncReport is what one sync did, and the time each tier took: its
// extraction and its reconcile, without the load both read.
type SyncReport struct {
	Proven, Algorithmic      Delta
	Stats                    ExtractStats
	ProvenTime, DispatchTime time.Duration
}

// SyncIncremental is SyncPrograms with what opt lets it reuse. An error in
// either tier's extraction leaves the log as it was.
//
// A package path two of progs hold is refused, as a *LoadError that names
// both module directories, before anything is extracted: ids are spelled
// from the package path (identity.go), so the facts and the symbols of two
// modules of one module path would be written as one package's, and a
// symbols file that names an id twice is one no reader takes. It is a
// LoadError because, like a package that does not type-check, it is the tree
// that cannot be read as one program, and stays so until the tree changes.
func SyncIncremental(l *Log, progs []*Program, commit string, opt SyncOptions) (SyncReport, error) {
	if len(progs) == 0 {
		return SyncReport{}, errors.New("pgraph: no program to sync")
	}
	cfg := progs[0].cfg.String()
	for _, p := range progs {
		if p.cfg.String() != cfg {
			return SyncReport{}, fmt.Errorf("pgraph: programs loaded under %s and %s", cfg, p.cfg.String())
		}
	}
	if err := onePackagePerPath(progs); err != nil {
		return SyncReport{}, err
	}
	var r SyncReport
	var pt, at []Triple
	start := time.Now()
	if !opt.KeepDispatch {
		for _, p := range progs {
			ts, err := Dispatch(p)
			if err != nil {
				return SyncReport{}, err
			}
			at = append(at, ts...)
		}
		r.DispatchTime = time.Since(start)
	}
	start = time.Now()
	for _, p := range progs {
		ts, st := ExtractCached(p, l, opt.Prev)
		pt = append(pt, ts...)
		r.Stats.PkgsTotal += st.PkgsTotal
		r.Stats.PkgsCached += st.PkgsCached
		r.Stats.PkgsExtracted += st.PkgsExtracted
	}
	var err error
	if r.Proven, err = l.Reconcile(gotypesProducer(), cfg, commit, pt); err != nil {
		return SyncReport{}, err
	}
	r.ProvenTime = time.Since(start)
	if opt.KeepDispatch {
		return r, nil
	}
	start = time.Now()
	if r.Algorithmic, err = l.Reconcile(chaProducer(), cfg, commit, at); err != nil {
		return SyncReport{}, err
	}
	r.DispatchTime += time.Since(start)
	return r, nil
}

// onePackagePerPath is nil where no two of progs hold a package of one
// import path, and else a LoadError with one message per such path, in path
// order, naming the two module directories that hold it (the first two, where
// there are more).
func onePackagePerPath(progs []*Program) error {
	holder := map[string]*Program{}
	said := map[string]bool{}
	var msgs []string
	for _, p := range progs {
		for _, pk := range p.pkgs {
			first, held := holder[pk.PkgPath]
			switch {
			case !held:
				holder[pk.PkgPath] = p
			case first != p && !said[pk.PkgPath]:
				said[pk.PkgPath] = true
				msgs = append(msgs, fmt.Sprintf("%s: declared by the modules at %s and at %s; one sync root holds a package path once", pk.PkgPath, first.root, p.root))
			}
		}
	}
	if len(msgs) == 0 {
		return nil
	}
	sort.Strings(msgs)
	return &LoadError{msgs}
}

// digestLine is one line of a digests file.
type digestLine struct{ pkg, path, sum string }

const (
	digestFields = 3
	// maxDigestBytes bounds one line: three fields at their cap and the tabs
	// between them.
	maxDigestBytes = digestFields*MaxFieldBytes + digestFields - 1
)

// EncodeDigests is the digests file of progs read under root, the sync root
// they were found under (ScanRoots): every Go file each program's packages
// compiled, with its package's import path and the sha256 Load hashed it to.
// Test files are no part of a Program and so of no line: the facts are not
// read from them.
func EncodeDigests(root string, progs []*Program) ([]byte, error) {
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	var lines []digestLine
	for _, p := range progs {
		sums := make(map[string]string, len(p.files))
		for _, f := range p.files {
			sums[f.Path] = f.SHA256
		}
		for _, pk := range p.pkgs {
			for _, f := range pk.CompiledGoFiles {
				inMod, err := normaliseUnder(p.root, f)
				if err != nil {
					return nil, err
				}
				rel, err := normaliseUnder(real, f)
				if err != nil {
					return nil, err
				}
				lines = append(lines, digestLine{pk.PkgPath, rel, sums[inMod]})
			}
		}
	}
	return encodeDigests(lines)
}

// encodeDigests renders lines under DigestsHeader in path order, then in
// package order (a file two packages compile, one through a link, has a line
// for each), refusing a field the format cannot carry (empty, a tab or a
// newline in it). A line given twice is written once: a package that compiles
// a file and a link to it in its own directory gives the file, resolved, for
// each of the two, and a reader refuses a file named twice for one package.
func encodeDigests(lines []digestLine) ([]byte, error) {
	sort.Slice(lines, func(i, j int) bool {
		if lines[i].path != lines[j].path {
			return lines[i].path < lines[j].path
		}
		return lines[i].pkg < lines[j].pkg
	})
	var b strings.Builder
	b.WriteString(DigestsHeader + "\n")
	for _, l := range slices.Compact(lines) {
		for _, f := range [...]string{l.pkg, l.path, l.sum} {
			if err := checkField("digest field", f); err != nil {
				return nil, err
			}
		}
		b.WriteString(l.pkg + "\t" + l.path + "\t" + l.sum + "\n")
	}
	return []byte(b.String()), nil
}

// DecodeDigests reads a digests file into package path, then file path, to
// sha256. It refuses what EncodeDigests does not write: another header, no
// final newline, a line that is not three fields, a sum that is not a sha256
// in lower-case hex, a file named twice for one package, and more than
// MaxLogBytes. It takes one line at a time, bounded before it is split, as
// DecodeLinks does and for the same reason: the file is read from a directory
// a repository can carry, and a hook decodes it.
func DecodeDigests(b []byte) (map[string]map[string]string, error) {
	if len(b) > MaxLogBytes {
		return nil, fmt.Errorf("pgraph: digests are %d bytes, cap %d", len(b), MaxLogBytes)
	}
	if len(b) == 0 || b[len(b)-1] != '\n' {
		return nil, errors.New("pgraph: digests are empty or lack a final newline")
	}
	head, b, _ := bytes.Cut(b, []byte("\n"))
	if string(head) != DigestsHeader {
		return nil, errors.New("pgraph: bad digests header")
	}
	out := map[string]map[string]string{}
	for i := 0; len(b) > 0; i++ {
		var line []byte
		line, b, _ = bytes.Cut(b, []byte("\n"))
		if len(line) > maxDigestBytes {
			return nil, fmt.Errorf("pgraph: digests line %d is over %d bytes", i+2, maxDigestBytes)
		}
		if n := bytes.Count(line, []byte("\t")) + 1; n != digestFields {
			return nil, fmt.Errorf("pgraph: digests line %d: %d fields, want %d", i+2, n, digestFields)
		}
		c := strings.Split(string(line), "\t")
		for _, f := range c {
			if err := checkField("digest field", f); err != nil {
				return nil, fmt.Errorf("pgraph: digests line %d: %w", i+2, err)
			}
		}
		if sum, err := hex.DecodeString(c[2]); err != nil || len(sum) != sha256.Size || strings.ToLower(c[2]) != c[2] {
			return nil, fmt.Errorf("pgraph: digests line %d: not a sha256", i+2)
		}
		files := out[c[0]]
		if files == nil {
			files = map[string]string{}
			out[c[0]] = files
		}
		if _, dup := files[c[1]]; dup {
			return nil, fmt.Errorf("pgraph: digests line %d: a file named twice", i+2)
		}
		files[c[1]] = c[2]
	}
	return out, nil
}
