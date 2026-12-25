package treestate

import (
	"errors"
	"hash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// MaxDirEntries is the most entries a walk reads of one folder, listed or
// not; over it the walk is no table. MaxFiles counts the files a walk keeps,
// and is asked only once a folder's listing is in memory, so alone it let a
// folder of two million entries be read and sorted whole before the first
// file was counted. Five times MaxFiles: about 11 MB of entries at the
// bound (an estimate, at 110 bytes an entry).
const MaxDirEntries = 5 * MaxFiles

// dirBatch is how many entries the walk reads of a folder at a time; between
// two batches it reads its deadline and counts the folder's entries.
const dirBatch = 1024

// errStop is a listing cut because the walk is no table: past its deadline,
// or a folder over its entry bound.
var errStop = errors.New("treestate: stop")

// Walk lists the files under root that f keeps, by their path relative to
// root with forward slashes, and reports whether it is a table: false past
// deadline, over MaxFiles, for a folder of over MaxDirEntries entries, for a
// root that is not an absolute folder, for a filter with no Listed, where
// the root cannot be listed or a file directly in it cannot be read, and
// over MaxSkipped skipped folders. It follows no link: a link is not a
// regular file, and a linked folder is not entered. The files f sets aside
// (Filter.Aside) are the rows of Walked.Aside, the rest those of Table;
// MaxFiles counts both.
//
// A folder under root that cannot be read is skipped whole and counted in
// Skipped: one whose listing fails, and one in which a listed file's
// metadata cannot be read (a folder listed but not searched), where the
// walk ends that folder's listing there. None of its files is listed, so
// two walks of one unreadable folder list the same files. The walk is
// depth-first in name order, so the rows and the skipped folders already
// taken under a folder skipped this way are the tails of their lists, and
// they are dropped with it: one unreadable folder counts once, whatever the
// order of the names in it. A folder or file gone when it is read is not
// there now, and is not counted.
//
// Cost: each folder is read dirBatch entries at a time and sorted once, so
// the walk holds one folder's entries for each level it is inside, at most
// MaxDirEntries and a batch each. The deadline is read once for every 256
// entries walked and once for every dirBatch entries a folder lists, so a
// folder too wide to list in time ends the walk while it is being listed
// (W8-A4 M5: filepath.WalkDir read and sorted the whole folder before its
// first call, and the deadline was not read until then).
func Walk(root string, key []byte, f Filter, deadline time.Time, now func() time.Time) (Walked, bool) {
	return walkWithin(root, key, f, deadline, now, MaxDirEntries)
}

// walkWithin is Walk with the bound on one folder's entries given, so a test
// reaches the bound without a hundred thousand files.
func walkWithin(root string, key []byte, f Filter, deadline time.Time, now func() time.Time, maxDir int) (Walked, bool) {
	if root == "" || !filepath.IsAbs(root) || f.Listed == nil {
		return Walked{}, false
	}
	if info, err := os.Lstat(root); err != nil || !info.IsDir() {
		return Walked{}, false
	}
	w := &walker{f: f, mac: domainMAC(key, pathDomain), deadline: deadline, now: now, maxDir: maxDir}
	if !w.tick() || !w.folder(root, "") || len(w.skipped) > MaxSkipped {
		return Walked{}, false
	}
	return walkedFrom(w.entries, w.skipped, f.Aside, deadline, now)
}

// walker is one walk: what it lists by, its bounds, the files it has listed
// and the folders it has skipped, both in walk order, and how many entries
// it has walked.
type walker struct {
	f        Filter
	mac      hash.Hash
	deadline time.Time
	now      func() time.Time
	maxDir   int
	entries  []walkEntry
	skipped  []walkFolder
	seen     int
}

// tick counts one entry walked and reads the deadline at every 256th; false
// past it.
func (w *walker) tick() bool {
	w.seen++
	return w.seen&255 != 0 || !w.now().After(w.deadline)
}

// skip counts the folder rel as skipped whole: the files listed and the
// folders skipped under it, the tails of their lists, are dropped with it.
func (w *walker) skip(rel string) {
	under := rel + "/"
	for len(w.entries) > 0 && strings.HasPrefix(w.entries[len(w.entries)-1].rel, under) {
		w.entries = w.entries[:len(w.entries)-1]
	}
	for len(w.skipped) > 0 && strings.HasPrefix(w.skipped[len(w.skipped)-1].rel, under) {
		w.skipped = w.skipped[:len(w.skipped)-1]
	}
	w.skipped = append(w.skipped, walkFolder{keyed(w.mac, rel), rel})
}

// list is the entries of the folder at path in name order, read dirBatch at
// a time. Its error is errStop where the folder holds over maxDir entries or
// the deadline passed between two batches, and the open's or the read's own
// where the folder cannot be listed; no entry comes with an error, so what a
// failed listing read before it failed is not walked. A named pipe put in the
// folder's place mid-walk is refused at the open (regfile.OpenDir), which the
// deadline could not have cut short.
func (w *walker) list(path string) ([]fs.DirEntry, error) {
	d, err := regfile.OpenDir(path)
	if err != nil {
		return nil, err
	}
	defer d.Close() //nolint:errcheck // read-only
	var all []fs.DirEntry
	for asked := dirBatch; ; {
		batch, err := d.ReadDir(dirBatch)
		if all == nil {
			all = batch // most folders end inside one batch: no copy
		} else {
			all = append(all, batch...)
		}
		if len(all) > w.maxDir {
			return nil, errStop
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if len(all) >= asked {
			if w.now().After(w.deadline) {
				return nil, errStop
			}
			asked = len(all) + dirBatch
		}
	}
	slices.SortFunc(all, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return all, nil
}

// folder walks the folder at path, rel under the root ("" for the root
// itself), and the folders in it; false where the walk is no table.
func (w *walker) folder(path, rel string) bool {
	list, err := w.list(path)
	if err != nil {
		// The root itself is never a skipped folder.
		if err == errStop || rel == "" || !w.tick() {
			return false
		}
		if !errors.Is(err, fs.ErrNotExist) {
			w.skip(rel)
		}
		return true
	}
	for _, d := range list {
		if !w.tick() {
			return false
		}
		name := d.Name()
		r := name
		if rel != "" {
			r = rel + "/" + name
		}
		if d.IsDir() {
			p := filepath.Join(path, name)
			if !w.f.skipDir(p, r, name) && !w.folder(p, r) {
				return false
			}
			continue
		}
		if !d.Type().IsRegular() || !w.f.Listed(r) {
			continue
		}
		if len(w.entries) == MaxFiles {
			return false
		}
		info, err := d.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue // removed during the walk: not there now
		}
		if err != nil {
			if rel == "" {
				return false
			}
			w.skip(rel)
			return true // ends this folder's listing
		}
		w.entries = append(w.entries, walkEntry{row: Row{keyed(w.mac, r), info.Size(), info.ModTime().UnixNano()}, rel: r})
	}
	return true
}
