package wrap

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// Op is what became of a file.
type Op string

const (
	Created  Op = "created"
	Modified Op = "modified"
	Deleted  Op = "deleted"
)

// Change is one file that is not as it was.
type Change struct {
	Path string `json:"path"`
	Op   Op     `json:"op"`
	// Unsure is true when the reading does not settle that the file changed:
	// only its time moved and its content was not read, or a reading cut short
	// may have missed it on one side.
	Unsure bool `json:"unsure,omitempty"`
	seq    int64
	at     int64 // when, in Unix milliseconds, as near as the files say
	// late is true when at is only a time the change was over by.
	late bool
	// since is the seq the change came after, for one that is late.
	since int64
	// added is, by code rule, how many more matches the file has than it had.
	added map[string]int
	// unread is true when added is not known: the content was not read, or holds
	// more matches than are counted.
	unread bool
}

// File is a file as one reading found it.
type File struct {
	// Digest is of the content, or of a link's target; "" when the content was
	// not read.
	Digest string      `json:"d,omitempty"`
	Size   int64       `json:"s,omitempty"`
	MTime  int64       `json:"t,omitempty"` // Unix nanoseconds
	Mode   fs.FileMode `json:"m,omitempty"`
	// Hits is the matches of each code rule that covers the file.
	Hits map[string]int `json:"h,omitempty"`
}

// unread reports whether how many matches the file has is not known.
func (f File) unread() bool { return f.Digest == "" || uncounted(f.Hits) }

// Tree is the working tree at one moment: every file under the root, those git
// ignores too, with git's hooks and config and none of its other files. A file
// of a generated class (verify.ClassGenerated) is left out unless a rule says
// to leave it alone.
type Tree struct {
	Files map[string]File `json:"files"`
	// Dirs is when each folder last had an entry come or go, in Unix
	// milliseconds, by its path; the root is ".".
	Dirs map[string]int64 `json:"dirs"`
	// Head is the commit HEAD names, "" with none.
	Head string `json:"head,omitempty"`
	// Cut says why the reading is not whole, "" when it is.
	Cut string `json:"cut,omitempty"`
	// At is when the reading began, in Unix milliseconds.
	At int64 `json:"at"`
}

// The words of Tree.Cut.
const (
	cutFiles  = "too_many_files"
	cutTime   = "out_of_time"
	cutFolder = "folder_not_read"
)

// special stands for the content of a file that is not opened: a pipe, a
// socket or a device.
const special = "special"

// Digest is one digest of the whole tree. A digest of one file is never given
// out: a short secret can be guessed from its digest.
func (t Tree) Digest() string {
	h := sha256.New()
	for _, p := range slices.Sorted(maps.Keys(t.Files)) {
		f := t.Files[p]
		fmt.Fprintf(h, "%q %o %s", p, f.Mode, f.Digest)
		if f.Digest == "" {
			fmt.Fprintf(h, "%d %d", f.Size, f.MTime)
		}
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// MarshalJSON writes each name as a quoted word of ASCII. JSON holds no name
// that is not UTF-8, and one that came back changed would read as a deletion
// and a creation.
func (t Tree) MarshalJSON() ([]byte, error) {
	type plain Tree
	t.Files, t.Dirs = quoted(t.Files), quoted(t.Dirs)
	return json.Marshal(plain(t))
}

// UnmarshalJSON reads what MarshalJSON writes, and no other form of name.
func (t *Tree) UnmarshalJSON(b []byte) error {
	type plain Tree
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	var bad, worse error
	p.Files, bad = unquoted(p.Files)
	p.Dirs, worse = unquoted(p.Dirs)
	*t = Tree(p)
	return errors.Join(bad, worse)
}

func quoted[V any](m map[string]V) map[string]V {
	out := make(map[string]V, len(m))
	for k, v := range m {
		out[strconv.QuoteToASCII(k)] = v
	}
	return out
}

func unquoted[V any](m map[string]V) (map[string]V, error) {
	out := make(map[string]V, len(m))
	for k, v := range m {
		name, err := strconv.Unquote(k)
		if err != nil {
			return nil, fmt.Errorf("wrap: the name %q: %w", k, err)
		}
		out[name] = v
	}
	return out, nil
}

func sum(b []byte) string {
	d := sha256.Sum256(b)
	return hex.EncodeToString(d[:])
}

// read reads the tree under root. Content and not time decides what changed,
// since a program may set a file's time.
func (w *watch) read(root string, skip []string, lim Limits, now func() time.Time) Tree {
	begun := now()
	t := Tree{Files: map[string]File{}, Dirs: map[string]int64{}, Head: head(root), At: begun.UnixMilli()}
	// full ends a reading that is over a limit. A folder counts as a file does,
	// since the tree holds a line for each.
	full := func() bool {
		switch {
		case max(len(t.Files), len(t.Dirs)) >= lim.Files:
			t.Cut = cutFiles
		case now().Sub(begun) > lim.Time:
			t.Cut = cutTime
		default:
			return false
		}
		return true
	}
	// lost says that a part of the tree was not read. What is gone since its
	// name was read is no longer part of the tree.
	lost := func(err error) {
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Cut = cmp.Or(t.Cut, cutFolder)
		}
	}
	take := func(abs, rel string, d fs.DirEntry) {
		fi, err := d.Info()
		if err != nil {
			lost(err)
			return
		}
		t.Files[rel] = w.file(abs, rel, fi, lim.Bytes)
	}
	enter := func(rel string, d fs.DirEntry) {
		fi, err := d.Info()
		if err != nil {
			lost(err)
			return
		}
		t.Dirs[rel] = fi.ModTime().UnixMilli()
	}
	left := func(rel string) bool {
		return slices.ContainsFunc(skip, func(s string) bool { return rel == s || strings.HasPrefix(rel, s+"/") })
	}
	_ = filepath.WalkDir(root, func(abs string, d fs.DirEntry, err error) error {
		// Before anything else: a generated file and a folder take time too.
		if full() {
			return fs.SkipAll
		}
		rel := filepath.ToSlash(strings.TrimPrefix(strings.TrimPrefix(abs, root), string(filepath.Separator)))
		switch {
		case err != nil:
			lost(err)
			return nil
		case rel == "":
			enter(".", d)
			return nil
		case d.Name() == ".git" || left(rel):
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		case d.IsDir():
			enter(rel, d)
			return nil
		case verify.ClassOf(rel) == verify.ClassGenerated && len(w.graph.Covering(rel, gad.FollowLeave)) == 0:
			return nil
		}
		take(abs, rel, d)
		return nil
	})
	if _, common, ok := baseline.GitDirs(root); ok {
		for _, dir := range [...]string{"", "hooks"} {
			if left(path.Join(".git", dir)) {
				continue
			}
			ds, err := os.ReadDir(filepath.Join(common, dir))
			lost(err)
			for _, d := range ds {
				rel := path.Join(".git", dir, d.Name())
				if !d.IsDir() && (dir != "" || d.Name() == "config") && !left(rel) && !full() {
					take(filepath.Join(common, dir, d.Name()), rel, d)
				}
			}
		}
	}
	return t
}

func (w *watch) file(abs, rel string, fi fs.FileInfo, most int64) File {
	f := File{Size: fi.Size(), MTime: fi.ModTime().UnixNano(), Mode: fi.Mode()}
	switch {
	case fi.Mode()&fs.ModeSymlink != 0:
		if to, err := os.Readlink(abs); err == nil {
			f.Digest = sum([]byte(to))
		}
	case !fi.Mode().IsRegular():
		f.Digest = special
	default:
		if b, err := regfile.ReadNoLink(abs, most); err == nil {
			f.Digest, f.Hits = sum(b), w.hits(rel, b)
		}
	}
	return f
}

// changed reports whether a file is not as it was, and whether that is not
// settled: a file whose content was not read, and whose time alone moved.
func changed(a, b File) (yes, unsure bool) {
	switch {
	case a.Mode != b.Mode:
		return true, false
	case a.Digest != "" && b.Digest != "":
		return a.Digest != b.Digest, false
	case a.Size != b.Size:
		return true, false
	}
	return a.MTime != b.MTime, true
}

// diff is what is not in b as it was in a, by path. A file only one reading
// has is unsettled when the other was cut short.
func diff(a, b Tree) []Change {
	var out []Change
	for p, was := range a.Files {
		is, there := b.Files[p]
		if !there {
			c := Change{Path: p, Op: Deleted, Unsure: b.Cut != "", late: true}
			c.at, _ = during(a, b, b.Dirs[path.Dir(p)])
			out = append(out, c)
			continue
		}
		if yes, unsure := changed(was, is); yes {
			c := Change{Path: p, Op: Modified, Unsure: unsure, added: more(was.Hits, is.Hits), unread: was.unread() || is.unread()}
			var own bool
			c.at, own = during(a, b, is.MTime/1e6)
			c.late = !own
			out = append(out, c)
		}
	}
	for p, is := range b.Files {
		if _, there := a.Files[p]; there {
			continue
		}
		c := Change{Path: p, Op: Created, Unsure: a.Cut != "", added: more(nil, is.Hits), unread: is.unread()}
		at, own := during(a, b, is.MTime/1e6)
		if !own {
			// A file moved in keeps the time it had; its folder's moved.
			at, _ = during(a, b, b.Dirs[path.Dir(p)])
		}
		c.at, c.late = at, !own
		out = append(out, c)
	}
	slices.SortFunc(out, func(x, y Change) int { return strings.Compare(x.Path, y.Path) })
	return out
}

// during is ms when it is between the two readings, else the last one's time and
// false: a time outside the run is not one the run made.
func during(a, b Tree, ms int64) (at int64, ok bool) {
	if a.At <= ms && ms <= b.At {
		return ms, true
	}
	return b.At, false
}

// more is the rules that match more in b than in a, and by how many.
func more(a, b map[string]int) map[string]int {
	var out map[string]int
	for r, n := range b {
		if n -= a[r]; n > 0 {
			if out == nil {
				out = map[string]int{}
			}
			out[r] = n
		}
	}
	return out
}

// gaps are the files that show no change and whose content was not read on
// both sides, so that they are as they were is not known.
func gaps(a, b Tree) []string {
	var out []string
	for p, was := range a.Files {
		is, there := b.Files[p]
		if yes, _ := changed(was, is); there && !yes && (was.Digest == "" || is.Digest == "") {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}

// head is the commit HEAD names in the repository at root, "" with none. It is
// read from git's files, since no process may be started here.
func head(root string) string {
	dir, common, ok := baseline.GitDirs(root)
	if !ok {
		return ""
	}
	line := func(p string) string {
		b, err := regfile.ReadCapped(p, baseline.MaxGitFileBytes)
		if err != nil {
			return ""
		}
		s, _, _ := strings.Cut(string(b), "\n")
		return strings.TrimSpace(s)
	}
	h := line(filepath.Join(dir, "HEAD"))
	ref, named := strings.CutPrefix(h, "ref: ")
	if !named {
		return commit(h)
	}
	if !strings.HasPrefix(ref, "refs/") || !within(ref) {
		return ""
	}
	if c := commit(line(filepath.Join(common, filepath.FromSlash(ref)))); c != "" {
		return c
	}
	b, err := regfile.ReadCapped(filepath.Join(common, "packed-refs"), 16<<20)
	if err != nil {
		return ""
	}
	for l := range strings.Lines(string(b)) {
		if c, r, ok := strings.Cut(strings.TrimSpace(l), " "); ok && r == ref {
			return commit(c)
		}
	}
	return ""
}

// commit is s when it is an object name, else "".
func commit(s string) string {
	if b, err := hex.DecodeString(s); err != nil || len(b) != 20 && len(b) != 32 {
		return ""
	}
	return s
}

// within reports a slash path that stays under where it is read from.
func within(rel string) bool { return rel != "" && path.Clean("/"+rel) == "/"+rel }
