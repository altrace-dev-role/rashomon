package pgraph

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// WalkDigest is the SHA-256 over every file whose change can change what a
// sync of root reads, found without the go tool: each go.mod and go.sum, and
// each .go file that is not a test, in each directory ScanRoots walks
// (testdata, vendor, and names starting with . or _ are skipped; symbolic
// links to directories are not followed). Each file counts as its slash path
// under root and the SHA-256 of its bytes, in path order; a link to a regular
// file counts as where it points and the bytes of the file it names, which is
// what a load reads through it. An edit of that file moves the digest, and so
// does a file of the same bytes put in the link's place, so a tree a sync
// refused for the link is another tree once it is gone. It is a superset of
// what a sync reads (a file a build tag leaves out still counts), so an equal
// digest means nothing a sync could read has changed, and a different one
// may sync to the same facts. A sync takes it before it loads, so an edit
// racing a sync costs one more sync, never a log the next walk calls
// current. O(bytes walked); ctx ends a walk of a tree too large for it.
func WalkDigest(ctx context.Context, root string) (string, error) {
	t, err := WalkTree(ctx, root)
	if err != nil {
		return "", err
	}
	return t.Digest(), nil
}

// Tree is the files a walk of a sync root counted (WalkDigest), in path
// order.
type Tree struct{ files []File }

// Digest is the tree's WalkDigest.
func (t Tree) Digest() string { return digestFiles(t.files) }

// Before is the Digest the tree had at the sync that wrote prev, on the
// supposition that nothing changed since but the files the two digests name:
// prev is that sync's digests and now the digests of the program the tree
// loads as (DecodeDigests). Each file prev names counts at prev's sha256,
// whether or not it is still there; a file only now names is new and is left
// out; every other file (go.mod, go.sum, a file a build tag leaves out)
// counts as it stands. So where Before equals the digest that sync recorded,
// the supposition held: no go.mod or go.sum has changed since, which the
// digests, being of Go files only, cannot say themselves. A change it cannot
// place makes the two differ, never agree.
func (t Tree) Before(now, prev map[string]map[string]string) string {
	was, is := byPath(prev), byPath(now)
	files := make([]File, 0, len(t.files))
	for _, f := range t.files {
		if sum, ok := was[f.Path]; ok {
			files = append(files, File{f.Path, sum})
			delete(was, f.Path)
		} else if _, ok := is[f.Path]; !ok {
			files = append(files, f)
		}
	}
	for p, sum := range was {
		files = append(files, File{p, sum})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return digestFiles(files)
}

// byPath is digests as one map from path to sha256.
func byPath(digests map[string]map[string]string) map[string]string {
	out := map[string]string{}
	for _, files := range digests {
		for p, sum := range files {
			out[p] = sum
		}
	}
	return out
}

// digestFiles is the SHA-256 over files in the order given.
func digestFiles(files []File) string {
	h := sha256.New()
	for _, f := range files {
		io.WriteString(h, f.Path+"\x00"+f.SHA256+"\n")
	}
	return hex.EncodeToString(h.Sum(nil))
}

// WalkTree is the walk WalkDigest digests.
func WalkTree(ctx context.Context, root string) (Tree, error) {
	var files []File
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if p != root && (name == "testdata" || name == "vendor" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")) {
				return filepath.SkipDir
			}
			return nil
		}
		source := false
		switch {
		case name == "go.mod" || name == "go.sum":
		case strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") &&
			!strings.HasPrefix(name, ".") && !strings.HasPrefix(name, "_"):
			source = true
		default:
			return nil
		}
		var info fs.FileInfo
		switch {
		case d.Type().IsRegular():
			if info, err = d.Info(); err != nil {
				return err
			}
		case d.Type()&fs.ModeSymlink != 0:
			// A load follows a link named like source and reads the file it
			// names. Stat follows it without an open, so a link to a pipe is
			// told from one to a file before anything could block; a link
			// that names nothing, or a directory, counts by its name below.
			if fi, serr := os.Stat(p); serr == nil && fi.Mode().IsRegular() {
				info = fi
			}
		}
		if info == nil {
			// A pipe named like source, or a link to none: its name counts,
			// not its bytes, so opening it can never block the walk.
			files = append(files, File{relSlash(root, p), "not-regular"})
			return nil
		}
		var sum string
		switch {
		case source:
			// A load hashes a Go file it compiled whole, whatever its size
			// (hashStream), so the walk counts every byte of one too.
			sum, err = hashStream(ctx, p)
		case info.Size() > MaxSourceFileBytes:
			// A go.mod or go.sum over the cap a sync reads one to, which no
			// sync loads: its size and time stand for its bytes.
			sum = fmt.Sprintf("over-cap %d %d", info.Size(), info.ModTime().UnixNano())
		default:
			sum, err = hashFile(p)
		}
		if err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 {
			target, err := os.Readlink(p)
			if err != nil {
				return err
			}
			sum = "link " + strconv.Quote(target) + " " + sum
		}
		files = append(files, File{relSlash(root, p), sum})
		return nil
	})
	if err != nil {
		return Tree{}, fmt.Errorf("pgraph: walking the tree: %w", err)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return Tree{files}, nil
}

// relSlash is p relative to root, slash-separated; p is under root.
func relSlash(root, p string) string {
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return filepath.ToSlash(p)
	}
	return filepath.ToSlash(rel)
}
