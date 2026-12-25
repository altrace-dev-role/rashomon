package brief

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/graph/lang"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// maxTallies is how many languages one walk counts: a directory carries the
// tallies that read it as one bit each of a uint64.
const maxTallies = 64

// tally is one language's count in the packages walk: the resolver whose
// Claims names the language's files; marked, whether it walks by the marker
// rule, as a resolver that is lang.Unwalked does; the manifests of its
// language; and the directories found holding one of its files, in the order
// the walk found them.
type tally struct {
	r         lang.Resolver
	marked    bool
	manifests []string
	dirs      []string
}

// queued is a directory the walk reads: its path, its slash path relative to
// the root ("" for the root), and the tallies that read it, bit i for tally i.
type queued struct {
	path, rel string
	mask      uint64
}

// walker is one walk's fixed state: the root, the tallies, the markers the
// marker-rule tallies read, those tallies' bits, the walk's bound on its own
// time, and how it opens a directory, nil being os.Open (only a test sets
// it: no folder on a working disk can be made to fail part way through its
// listing).
type walker struct {
	root    string
	ts      []tally
	markers []string
	marked  uint64
	over    func() bool
	open    func(string) (dirFile, error)
}

// dirFile is what a read uses of an open directory, as *os.File has it.
type dirFile interface {
	ReadDir(n int) ([]os.DirEntry, error)
	Close() error
}

// osOpen is os.Open as a walker's opener: a failed open is a nil dirFile,
// not a nil *os.File inside one.
func osOpen(name string) (dirFile, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	return f, nil
}

// walk counts, in one breadth-first walk of the directories at most maxDepth
// below root that never follows a symlink, the directories of each tally of
// ts: one holding a regular file the tally's resolver claims (Claims, given
// the file's slash path relative to root). Each directory is read once for
// every tally, and a tally is asked no more of a directory once it has one.
// A tally whose resolver is not lang.Unwalked skips what the go tool skips,
// names starting with "." or "_" and testdata, and vendor, files among them.
// A tally whose resolver is lang.Unwalked skips, as the Stop's walk does
// (treestate, under the hook's TreeFilter), a directory whose name starts
// with "." and one the hook's call classes as generated
// (verify.ClassGenerated); and it neither counts nor enters a directory
// below the root whose own listing holds a regular file named in markers,
// where the Stop's walk takes an entry of that name of any type, a link
// among them.
// The walk stops, capped, at MaxWalkEntries entries read in all or once clock
// reads WalkBudget past its first reading, checked before each read; the
// directory it stops in is not counted for an Unwalked tally, whose marker
// may lie past where the read stopped, so a capped count is a count of at
// least. A directory whose read failed (read's bad) is counted in
// unreadable, and the walk goes on past it, so a count beside a nonzero
// unreadable is a count of at least as well. ts holds at most maxTallies.
func walk(root string, ts []tally, markers []string, clock func() time.Time) (entries int, capped bool, unreadable int) {
	start := clock()
	w := walker{root: root, ts: ts, markers: markers, over: func() bool { return clock().Sub(start) >= WalkBudget }}
	return w.walk()
}

// walk runs the walk that the function walk describes, by w, whose root,
// ts, markers, over and open are set; it sets marked.
func (w *walker) walk() (entries int, capped bool, unreadable int) {
	for i, t := range w.ts {
		if t.marked {
			w.marked |= 1 << i
		}
	}
	level := []queued{{path: w.root, mask: uint64(1)<<len(w.ts) - 1}}
	for depth := 0; depth <= maxDepth && len(level) > 0; depth++ {
		var next []queued
		for _, q := range level {
			subs, found, n, short, bad := w.read(q, depth == 0, MaxWalkEntries-entries)
			entries += n
			if bad {
				unreadable++
			}
			for i := range w.ts {
				if found&(1<<i) != 0 {
					w.ts[i].dirs = append(w.ts[i].dirs, q.path)
				}
			}
			if short {
				return entries, true, unreadable
			}
			next = append(next, subs...)
		}
		level = next
	}
	return entries, false, unreadable
}

// read reads q's directory in chunks, at most left entries in all, asking
// over before each chunk: its subdirectories to walk, each with the tallies
// that enter it; the tallies that count it; how many entries it read; and
// whether it stopped short of its end; and bad, whether a read of it failed:
// the open, or a ReadDir, the peek at the cap's included, that ended in an
// error other than io.EOF. The root (top) is never a directory the marker
// rule skips, as in the Stop's walk. A directory that cannot be opened or
// read is read as far as it can be.
func (w *walker) read(q queued, top bool, left int) (subs []queued, found uint64, n int, short, bad bool) {
	open := w.open
	if open == nil {
		open = osOpen
	}
	f, err := open(q.path)
	if err != nil {
		return nil, 0, 0, false, true
	}
	defer f.Close() //nolint:errcheck // read-only
	marked := q.mask & w.marked
	env := false
	for {
		if n >= left {
			// The cap is reached, not necessarily passed: the directory
			// is short only if one more entry is there to read.
			ents, perr := f.ReadDir(1)
			short = len(ents) > 0
			bad = !short && perr != nil && !errors.Is(perr, io.EOF)
			break
		}
		if w.over() {
			short = true
			break
		}
		ents, err := f.ReadDir(min(walkChunk, left-n))
		n += len(ents)
		for _, e := range ents {
			name := e.Name()
			// The go tool's rule, which every tally that is not Unwalked reads.
			skip := name[0] == '.' || name[0] == '_' || name == "testdata" || name == "vendor"
			switch {
			case e.IsDir():
				if s, ok := w.enters(q, name, skip, marked); ok {
					subs = append(subs, s)
				}
			case e.Type().IsRegular():
				if marked != 0 && !top && slices.Contains(w.markers, name) {
					env = true
				}
				found |= w.claimed(q, name, skip, found)
			}
		}
		if err != nil {
			bad = !errors.Is(err, io.EOF)
			break
		}
	}
	if env || bad {
		// A directory a marker names is no part of the project for the
		// marker-rule tallies: they neither count it nor enter it. Nor is
		// one whose read failed, as its marker may lie past the failure.
		kept := subs[:0]
		for _, s := range subs {
			if s.mask &^= marked; s.mask != 0 {
				kept = append(kept, s)
			}
		}
		subs = kept
	}
	if env || short || bad {
		found &^= marked
	}
	return subs, found, n, short, bad
}

// enters is q's subdirectory name as the walk queues it, with the tallies of
// q that enter it, false when none does: a tally of the go tool's rule unless
// skip, a marker-rule tally (marked, of q's) unless the name starts with "."
// or the hook's call classes the directory as generated.
func (w *walker) enters(q queued, name string, skip bool, marked uint64) (queued, bool) {
	var mask uint64
	if !skip {
		mask = q.mask &^ marked
	}
	rel := ""
	if marked != 0 && name[0] != '.' {
		rel = join(q.rel, name)
		if verify.ClassOf(rel+"/") != verify.ClassGenerated {
			mask |= marked
		}
	}
	if mask == 0 {
		return queued{}, false
	}
	if rel == "" {
		rel = join(q.rel, name)
	}
	return queued{path: filepath.Join(q.path, name), rel: rel, mask: mask}, true
}

// claimed is the tallies of q not in found whose resolver claims q's regular
// file name, each asked by Claims with the file's slash path relative to the
// root; a tally of the go tool's rule is not asked when skip.
func (w *walker) claimed(q queued, name string, skip bool, found uint64) uint64 {
	ask := q.mask &^ found
	if skip {
		ask &= w.marked
	}
	if ask == 0 {
		return 0
	}
	rel := join(q.rel, name)
	var got uint64
	for i, t := range w.ts {
		if bit := uint64(1) << i; ask&bit != 0 && t.r.Claims(w.root, rel) {
			got |= bit
		}
	}
	return got
}

// join is the slash path of name in the directory at slash path rel relative
// to the root, rel "" being the root.
func join(rel, name string) string {
	if rel == "" {
		return name
	}
	return rel + "/" + name
}

// tallies are the languages of reg with a manifest in found, at most
// maxTallies of them, in reg's order; names are the names of every language
// reg wires, in the same order.
func tallies(reg *lang.Registry, found []string) (ts []tally, names []string) {
	for _, i := range reg.Inferrers() {
		r := i.(lang.Resolver)
		names = append(names, reg.Name(r.Lang()))
		ms := i.Manifests()
		if len(ts) == maxTallies || !slices.ContainsFunc(ms, func(m string) bool { return slices.Contains(found, m) }) {
			continue
		}
		_, marked := r.(lang.Unwalked)
		ts = append(ts, tally{r: r, marked: marked, manifests: ms})
	}
	return ts, names
}

// bareTallies are the languages of reg that take the root as one project of
// their own though it holds no manifest (lang.BareRoot, row 4's rule), at
// most maxTallies of them, in reg's order: what packagesFact counts when
// tallies finds none. It lists the root once and opens no file in it; a
// root it cannot list, or one of more than MaxWalkEntries entries, is taken
// by none (BRIEF-BARE; listed).
func bareTallies(reg *lang.Registry, root string) (ts []tally) {
	entries, ok := listed(root)
	if !ok {
		return nil
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	for _, i := range reg.Inferrers() {
		r := i.(lang.Resolver)
		b, ok := r.(lang.BareRoot)
		if !ok || len(ts) == maxTallies || !b.Bare(names, otherAt(reg, r.Lang(), names)) {
			continue
		}
		_, marked := r.(lang.Unwalked)
		ts = append(ts, tally{r: r, marked: marked, manifests: i.Manifests()})
	}
	return ts
}

// listed is dir's entries, in no order, and false where it cannot be listed or
// holds more than MaxWalkEntries. It reads one entry past that at the most: the
// brief is made in a hook, and this read comes before the walk and its bounds.
func listed(dir string) ([]os.DirEntry, bool) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, false
	}
	defer f.Close() //nolint:errcheck // read-only
	var out []os.DirEntry
	for len(out) <= MaxWalkEntries {
		ents, err := f.ReadDir(MaxWalkEntries + 1 - len(out))
		out = append(out, ents...)
		if err != nil {
			return out, errors.Is(err, io.EOF)
		}
	}
	return nil, false
}

// otherAt reports whether names hold a manifest of a language of reg other
// than l.
func otherAt(reg *lang.Registry, l string, names []string) bool {
	return slices.ContainsFunc(reg.Inferrers(), func(i lang.Inferrer) bool {
		return i.(lang.Resolver).Lang() != l && slices.ContainsFunc(i.Manifests(), func(m string) bool { return slices.Contains(names, m) })
	})
}

// notRead is the packages line of a root that holds no manifest of the
// languages named names and that no language takes as a bare root holding
// its files. Over two names it lists none: the line has no room for them,
// and cut short it would not say what was looked for.
func notRead(root string, names []string) Fact {
	what := "manifest"
	switch {
	case len(names) > 2:
		return newFact(KindPackages, "not read (no manifest at the root in a language read here)", root)
	case len(names) > 0:
		what = either(names) + " manifest"
	}
	return newFact(KindPackages, "not read (no "+what+" at the root)", root)
}

// counted is each tally's count of directories with its language's name, the
// counts listed in ts's order, and one noun for every count, agreeing with
// the last: "12 Go and 1 Python directory". ts is not empty.
func counted(reg *lang.Registry, ts []tally) string {
	n := ""
	for k, t := range ts {
		switch {
		case k == 0:
		case k == len(ts)-1:
			n += " and "
		default:
			n += ", "
		}
		n += strconv.Itoa(len(t.dirs)) + " " + reg.Name(t.r.Lang())
	}
	if len(ts[len(ts)-1].dirs) == 1 {
		return n + " directory"
	}
	return n + " directories"
}

// either is names joined as one alternative: "A", "A or B", "A, B or C".
func either(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
}

// unreadText is the packages line of a walk that could not read unreadable
// directories, n being counted's text: a count of at least, then where the
// walk ended, at its end ("walk") or at its bound ("capped"), and how many
// directories it could not read.
func unreadText(n string, capped bool, unreadable int) string {
	cause := "walk"
	if capped {
		cause = "capped"
	}
	return "at least " + n + " (" + cause + "; " + strconv.Itoa(unreadable) + " unreadable)"
}
