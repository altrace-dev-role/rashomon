// Package platform reads a pgraph fact log for the ledger verb's replay of a
// Stop (PRD 1.5, PF-PL8): the Go packages whose files a run wrote, each a
// family the ledger owes a platform_impact row and holds the package's go
// test against (verify/platform.go), and whether the log's facts about each
// still hold (digests.go).
//
// Boundary. pgraph is a separate module that the rashomon module never
// imports (pgraph/doc.go); the crossing is a file in the format pgraph's
// (*Log).Encode writes, versioned by its header line. This package reads it
// with its own decoder, the header and the record grammar alone, never through
// pgraph.DecodeLog. A header it does not know, a log over its cap, a malformed
// line or a decode past the crash guard is unknown, never a guess (INV-14).
package platform

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"slices"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/safe"
)

// Lang is the language of the packages the fact log records: pgraph writes
// a log of this one language's packages, so every site Locate gives and
// every caller Callers reads is in it, and a port built on the two serves
// this language's files and no other.
const Lang = "go"

// deadline is a crash guard on one Read's decode of the log, not a budget:
// the answer must be the same for the same files (INV-11), and a decode
// within MaxLogBytes is milliseconds (11 to 17 ms for this repository's 3 MB
// log), so only a read that has stalled reaches it, and it reads
// LogTimedOut. A variable so a test can hold a decode past it.
var deadline = 10 * time.Second

// RunView is what Read reads of a run: the project root, the paths the run
// wrote (relative to Root, or absolute under it) and the pgraph log to read.
// The ledger verb fills LogPath with LogPath(Root) where that file exists
// (cmd's platformRead, card PL-WIRE1), else leaves it "".
type RunView struct {
	Root         string
	WrittenPaths []string
	LogPath      string
	// Deadline, when set, replaces the crash guard for this read: the Stop
	// hook's read passes one well inside its own entry's timeout.
	Deadline time.Duration
}

// Family is one Go package a run's writes touched. Package is its import
// path, the pgraph log's "pkg:" subject without the prefix. Hash is the hex
// SHA-256 over that package's live facts in the view's order (pgraph's
// View lines: subject, predicate, object, tier, config) whose subject is the
// package or a symbol it declares, a method's type included: a change
// detector per package, so a package whose facts change gets a new Hash. It is
// not pgraph's symbol identity (pgraph/identity.go names symbols, not
// packages).
type Family struct {
	Package string
	Hash    string
}

// Impact is the families of the packages paths belong to, read from the log at
// logPath, sorted by Package. A path's package is Go's own rule (packageOf);
// a package the log holds no "pkg:" subject for has no family. The decode
// runs in a worker (safe.Go: a panic in it is an error, never the process)
// that looks at ctx every checkEvery records; Impact returns ctx's error as
// soon as ctx is done, and the worker exits at its next look.
func Impact(ctx context.Context, root, logPath string, paths []string) ([]Family, error) {
	return impactWithin(ctx, root, logPath, paths, MaxLogBytes)
}

func impactWithin(ctx context.Context, root, logPath string, paths []string, limit int64) ([]Family, error) {
	return impactVouched(ctx, root, logPath, paths, limit, "", nil)
}

// impactVouched is impactWithin where want, when not "", is the sha256 the
// walk file names for the log: a log that hashes otherwise, read from the
// same open file as it is decoded, is errNotVouched. seen, when not nil,
// counts the log's build configurations (decode); the worker writes it, so
// the caller reads it only where the error is not ctx's.
func impactVouched(ctx context.Context, root, logPath string, paths []string, limit int64, want string, seen *configCounts) ([]Family, error) {
	hook := recordHook
	return inWorker(ctx, func() ([]Family, error) { return impact(ctx, root, logPath, paths, limit, want, hook, seen) })
}

// inWorker runs f in a worker (safe.Go: a panic in it is an error, never the
// process) and returns its result, or ctx's error as soon as ctx is done;
// f is to look at ctx itself and exit at its next look.
func inWorker[T any](ctx context.Context, f func() (T, error)) (T, error) {
	type result struct {
		v   T
		err error
	}
	done := make(chan result, 1)
	safe.Go(func() {
		v, err := f()
		done <- result{v, err}
	}, func(err error) { done <- result{err: err} })
	select {
	case r := <-done:
		return r.v, r.err
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	}
}

// impact resolves paths to packages, then decodes the log, at most limit
// bytes, and builds each wanted package's family from its live facts.
func impact(ctx context.Context, root, logPath string, paths []string, limit int64, want string, hook func(), seen *configCounts) ([]Family, error) {
	mods := map[string]goMod{}
	var wanted []string
	for _, p := range paths {
		if pkg := packageOf(root, p, mods); pkg != "" {
			wanted = append(wanted, pkg)
		}
	}
	slices.Sort(wanted)
	wanted = slices.Compact(wanted)

	live, err := readLogSeen(ctx, root, logPath, limit, want, hook, keepFor(wanted), seen)
	if err != nil {
		return nil, err
	}
	bySubject := map[string][]fact{}
	for k := range live {
		bySubject[k.subject] = append(bySubject[k.subject], k)
	}
	fams := []Family{}
	for _, pkg := range wanted {
		if _, ok := bySubject["pkg:"+pkg]; !ok {
			continue
		}
		fams = append(fams, Family{Package: pkg, Hash: familyHash(bySubject, "pkg:"+pkg)})
	}
	return fams, nil
}

// readLog is readLogSeen on root's own log, at most MaxLogBytes, counting no
// build configuration.
func readLog(ctx context.Context, root, want string, hook func(), keep func(subject, object []byte) bool) (map[fact]struct{}, error) {
	return readLogSeen(ctx, root, LogPath(root), MaxLogBytes, want, hook, keep, nil)
}

// readLogSeen decodes the log at logPath, a path under root (openUnder), at
// most limit bytes, holding the records keep keeps (decode). want, when not "",
// is the sha256 the walk file names for the log: a log that hashes otherwise,
// read from the same open file as it is decoded, is errNotVouched. seen, where
// it is not nil, counts the log's build configurations.
func readLogSeen(ctx context.Context, root, logPath string, limit int64, want string, hook func(), keep func(subject, object []byte) bool, seen *configCounts) (map[fact]struct{}, error) {
	f, err := openUnder(root, logPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() > limit {
		return nil, ErrOverCap
	}
	h := sha256.New()
	live, err := decode(ctx, io.TeeReader(f, h), hook, keep, seen)
	if err != nil {
		return nil, err
	}
	if want != "" && hex.EncodeToString(h.Sum(nil)) != want {
		return nil, errNotVouched
	}
	return live, nil
}

// keepFor is decode's keep for wanted's families: a subject that is a
// wanted package ("pkg:" and its path) or a symbol of one (pgraph's
// spelling: kind, ':', the declaring package's path, '.', the rest;
// pgraph/identity.go id). Every member familyHash reads is a package's own
// symbol, so the families are the ones the whole log gives; a path that is
// another's prefix up to a dot (gopkg.in/yaml, gopkg.in/yaml.v3) holds a
// few more facts, never fewer. The object is not read.
func keepFor(wanted []string) func(subject, object []byte) bool {
	return func(subject, _ []byte) bool {
		i := bytes.IndexByte(subject, ':')
		if i < 0 {
			return false
		}
		kind, rest := subject[:i], subject[i+1:]
		for _, p := range wanted {
			if len(rest) == len(p) && string(kind) == "pkg" && string(rest) == p {
				return true
			}
			if len(rest) > len(p) && rest[len(p)] == '.' && string(rest[:len(p)]) == p {
				return true
			}
		}
		return false
	}
}

// familyHash is the SHA-256 of the view lines whose subject is the package or
// a symbol it declares: its declares objects, and theirs, which are a type's
// methods (pgraph/extract.go). Lines are in the view's order: subject,
// predicate, object, then tier rank, then config (pgraph/log.go keyLess).
func familyHash(bySubject map[string][]fact, pkgSubject string) string {
	members := []string{pkgSubject}
	for _, d := range bySubject[pkgSubject] {
		if d.predicate != predDeclares {
			continue
		}
		members = append(members, d.object)
		for _, m := range bySubject[d.object] {
			if m.predicate == predDeclares {
				members = append(members, m.object)
			}
		}
	}
	slices.Sort(members)
	members = slices.Compact(members)
	var facts []fact
	for _, s := range members {
		facts = append(facts, bySubject[s]...)
	}
	slices.SortFunc(facts, func(a, b fact) int {
		return cmp.Or(cmp.Compare(a.subject, b.subject), cmp.Compare(a.predicate, b.predicate),
			cmp.Compare(a.object, b.object), cmp.Compare(tierRank(a.tier), tierRank(b.tier)), cmp.Compare(a.config, b.config))
	})
	h := sha256.New()
	for _, f := range facts {
		h.Write([]byte(f.subject + "\t" + f.predicate + "\t" + f.object + "\t" + f.tier + "\t" + f.config + "\n"))
	}
	return hex.EncodeToString(h.Sum(nil))
}
