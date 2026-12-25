package platform

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// Where `pgraph sync <root>` writes root's log and digests, and so where the
// ledger verb reads them (pgraph/syncroot.go StateDir, LogFile, DigestsFile):
// in the repository's tree, under pgraph's own directory, which deleting
// forgets; rashomon writes neither file. The names are the boundary, as
// LogHeader is; the acceptance item that runs pgraph sync and then the
// ledger verb (TestH156_*) fails if the two sides part.
const (
	stateDir    = ".pgraph"
	logFile     = "pgraph.log"
	digestsFile = "pgraph.digests"
)

// LogPath is where pgraph sync writes the log of the repository at root.
func LogPath(root string) string { return filepath.Join(root, stateDir, logFile) }

func digestsPath(root string) string { return filepath.Join(root, stateDir, digestsFile) }

// DigestsHeader is the one digests format this package reads, the first
// line pgraph's EncodeDigests writes: then one line per Go file the sync
// read, "package path sha256", tab-separated, the path relative to the sync
// root. Any other header is a format this package does not know, so every
// package the log holds reads stale.
const DigestsHeader = "pgraph-digests v0"

// The bounds of a digests read (INV-10): the file, one line (three fields at
// pgraph's field cap and two tabs), and the files hashed for one Read. A
// package with a file past maxHashed reads stale: an unknown hash, never a
// guess. One file hashed has no cap of its own, as the sync that listed it had
// none (hashFile): it is streamed. maxSourceBytes, pgraph's
// MaxSourceFileBytes, is the most of one Go file read whole, for its imports
// (hasCgoImport).
const (
	MaxDigestsBytes = 16 << 20
	maxDigestLine   = 3*maxFieldBytes + 2
	maxHashed       = 512
	maxSourceBytes  = 8 << 20
)

// digests is a digests file read whole: each path's sha256, and each
// package's paths in path order, those in its own directory first (ownFirst).
type digests struct {
	files map[string]string
	byPkg map[string][]string
	// sum is the file's sha256, which the walk file vouches for.
	sum string
	// ctx is the deadline of the one read these digests are for, nil for none
	// (within), and cut is whether hashing a file ran into it: every answer of
	// fresh from then on is "not in time" and never "stale", and the read that
	// asked is timed out.
	ctx context.Context
	cut bool
}

// within gives d, nil or not, the deadline of the read it was opened for.
func (d *digests) within(ctx context.Context) {
	if d != nil {
		d.ctx = ctx
	}
}

// timedOut is whether d's deadline ended a hash of fresh's.
func (d *digests) timedOut() bool { return d != nil && d.cut }

// readDigests is root's digests file, refused whole over MaxDigestsBytes, when
// it is no regular file or a link leads to it out of the root (openUnder), or
// wherever parseDigests refuses it.
func readDigests(root string) (*digests, error) {
	f, err := openUnder(root, digestsPath(root))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() > MaxDigestsBytes {
		return nil, fmt.Errorf("platform: the digests are over %d bytes", MaxDigestsBytes)
	}
	h := sha256.New()
	dg, err := parseDigests(io.TeeReader(f, h))
	if err != nil {
		return nil, err
	}
	dg.sum = hex.EncodeToString(h.Sum(nil))
	return dg, nil
}

// parseDigests reads a v0 digests file. It refuses another header, a line
// over maxDigestLine, a torn last line, a line that is not three non-empty
// tab-separated fields, a sha256 that is not 64 lower-case hex digits, a path
// named twice for one package, and one named with two sums, so a staleness
// answer is never read from a file this package cannot read whole. A path
// named for two packages at one sum is no fault: a Go file linked into a
// second package is compiled into both, and pgraph lists it, resolved, under
// each.
func parseDigests(r io.Reader) (*digests, error) {
	br := bufio.NewReaderSize(r, maxDigestLine+1)
	header, err := readLine(br)
	if err != nil || string(header) != DigestsHeader {
		return nil, errors.New("platform: the digests' header is not " + DigestsHeader)
	}
	out := &digests{files: map[string]string{}, byPkg: map[string][]string{}}
	rows := map[[2]string]struct{}{}
	for n := 2; ; n++ {
		line, err := readLine(br)
		if err == io.EOF {
			for pkg, ps := range out.byPkg {
				slices.Sort(ps)
				ownFirst(pkg, ps)
			}
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("platform: digests line %d: %w", n, err)
		}
		f := strings.Split(string(line), "\t")
		if len(f) != 3 || f[0] == "" || f[1] == "" || !isSHA256(f[2]) {
			return nil, fmt.Errorf("platform: digests line %d is not package, path and sha256", n)
		}
		row := [2]string{f[0], f[1]}
		_, again := rows[row]
		if sum, had := out.files[f[1]]; again || had && sum != f[2] {
			return nil, fmt.Errorf("platform: digests line %d names %s again", n, f[1])
		}
		rows[row] = struct{}{}
		out.files[f[1]] = f[2]
		out.byPkg[f[0]] = append(out.byPkg[f[0]], f[1])
	}
}

// ownFirst moves the paths of files, pkg's in path order, that are in pkg's
// own directory ahead of the rest, so the first path's directory is the
// package's: a Go package is one directory, and a path in another is a linked
// file, listed where it resolves. The package's own is the longest directory
// its import path ends in, or else the root's where it has a file there, or
// else the first path's.
func ownFirst(pkg string, files []string) {
	own, longest := path.Dir(files[0]), -1
	for _, f := range files {
		d := path.Dir(f)
		n := len(d)
		if d == "." {
			n = 0
		} else if pkg != d && !strings.HasSuffix(pkg, "/"+d) {
			continue
		}
		if n > longest {
			own, longest = d, n
		}
	}
	slices.SortStableFunc(files, func(a, b string) int {
		inA, inB := path.Dir(a) == own, path.Dir(b) == own
		switch {
		case inA == inB:
			return 0
		case inA:
			return -1
		}
		return 1
	})
}

// inTree reports whether rel, a slash path a file of the sync names, is one
// inside the root: no rooted path, and none with a ".." or an empty part.
// The sync's files lie in the repository's tree, where a commit can write
// them, so a path they name is followed nowhere else on their word.
func inTree(rel string) bool {
	return fs.ValidPath(rel) && filepath.IsLocal(filepath.FromSlash(rel))
}

// outside is the first path in path order the digests list that is not one
// inside the root (inTree), "" where every path is.
func (d *digests) outside() string {
	bad := ""
	for rel := range d.files {
		if !inTree(rel) && (bad == "" || rel < bad) {
			bad = rel
		}
	}
	return bad
}

func isSHA256(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if c := s[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// fresh reports whether the sync's digests dg vouch for package pkg now:
// every file they list for it reads as the sync read it, and every .go file
// of it the session wrote is among them (S3). A _test.go file the session
// wrote is passed over: no sync reads one, so no fact rests on it. No
// digests, an unreadable file, or a file past the maxHashed'th hashed by this
// Read (hashed counts them) is not fresh: an unknown hash, never a guess. Nor
// is a listed path that is not one inside root: the digests are a file in the
// repository's tree, and no file outside it is read on their word. Nor is one
// a link carries out of root: each file is opened under the root (openIn). Nor
// is one not hashed by dg's deadline, and timedOut then says so.
func fresh(root string, dg *digests, pkg string, written []string, hashed *int) bool {
	if dg == nil {
		return false
	}
	for _, p := range written {
		rel, ok := relUnder(root, p)
		if !ok {
			return false
		}
		if _, listed := dg.files[rel]; !listed && !strings.HasSuffix(rel, "_test.go") {
			return false
		}
	}
	if len(dg.byPkg[pkg]) == 0 {
		return true
	}
	rt, err := os.OpenRoot(root)
	if err != nil {
		return false
	}
	defer rt.Close() //nolint:errcheck // read-only
	for _, rel := range dg.byPkg[pkg] {
		if !fs.ValidPath(rel) || !filepath.IsLocal(filepath.FromSlash(rel)) {
			return false
		}
		if *hashed == maxHashed {
			return false
		}
		*hashed++
		if got, err := dg.hashFile(rt, rel); err != nil || got != dg.files[rel] {
			return false
		}
	}
	return true
}

// openIn opens rel, a slash path the sync names, under rt for reading, with
// the fstat of the descriptor it opened. The open is the root's: a link on the
// path, at its last name or at any directory above it, that leaves the root is
// refused, where an open of the joined path followed it (a committed link
// a -> ../sibling had the sibling's files hashed, listed and parsed as the
// repository's own). A link that stays inside the root is followed. The open
// does not wait (O_NONBLOCK), and its caller checks the mode it is handed, so
// a named pipe or a device holds no read.
func openIn(rt *os.Root, rel string) (*os.File, fs.FileInfo, error) {
	f, err := rt.OpenFile(filepath.FromSlash(rel), os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close() //nolint:errcheck // read-only; the fstat's error is the one to report
		return nil, nil, err
	}
	return f, fi, nil
}

// openUnder opens the regular file at p, a path under root, by openIn: how the
// log, the digests and the symbols are opened. A commit can write each of them,
// and one written as a link to another project's would otherwise have that
// project's facts read as this one's.
func openUnder(root, p string) (*os.File, error) {
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return nil, err
	}
	rt, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer rt.Close() //nolint:errcheck // read-only
	f, fi, err := openIn(rt, filepath.ToSlash(rel))
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		f.Close() //nolint:errcheck // read-only; what it is not is the error to report
		return nil, &fs.PathError{Op: "open", Path: p, Err: regfile.ErrNotRegular}
	}
	return f, nil
}

// hashFile is the hex sha256 of the regular file at rel under rt (openIn),
// read through a fixed buffer whatever its size, so its size costs time and no
// memory: the digests list Go files alone, and pgraph's sync hashes a Go file
// with no cap (pgraph/ingest.go hashStream), so a cap here read a package with
// one generated file over it stale after every sync. Its time is bounded by
// d's deadline, looked at before the open and between two reads. Anything but
// a regular file is refused before a byte is read.
func (d *digests) hashFile(rt *os.Root, rel string) (string, error) {
	r := untilDone{d: d}
	if err := r.done(); err != nil {
		return "", err
	}
	f, fi, err := openIn(rt, rel)
	if err != nil {
		return "", err
	}
	defer f.Close() //nolint:errcheck // read-only
	if !fi.Mode().IsRegular() {
		return "", &fs.PathError{Op: "open", Path: rel, Err: regfile.ErrNotRegular}
	}
	h := sha256.New()
	r.r = f
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// untilDone reads r until d's deadline, and marks d cut when it stops there.
type untilDone struct {
	d *digests
	r io.Reader
}

func (u untilDone) done() error {
	if u.d.ctx == nil || u.d.ctx.Err() == nil {
		return nil
	}
	u.d.cut = true
	return u.d.ctx.Err()
}

func (u untilDone) Read(p []byte) (int, error) {
	if err := u.done(); err != nil {
		return 0, err
	}
	return u.r.Read(p)
}

// readState is the file name in root's .pgraph, whole and refused over max
// bytes. It is opened under the root (openIn), as the sources are, so a
// .pgraph a commit made a link to another tree is refused (its error is no
// fs.ErrNotExist) and that tree's sync is never read as this one's: pgraph
// writes through no such link either (its stateDir).
func readState(root, name string, max int64) ([]byte, error) {
	rt, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer rt.Close() //nolint:errcheck // read-only
	f, fi, err := openIn(rt, stateDir+"/"+name)
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // read-only
	return regfile.ReadCappedFrom(f, filepath.Join(root, stateDir, name), fi, max)
}
