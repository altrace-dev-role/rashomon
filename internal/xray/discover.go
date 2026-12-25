package xray

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/safe"
	"github.com/altrace-dev-role/rashomon/internal/trace"
	"github.com/altrace-dev-role/rashomon/internal/trace/readers"
)

// File is one session file, what reads it and the checkout it belongs to.
type File struct {
	Path   string
	Reader readers.Reader
	// Root is the checkout the session was tied to, "" for a file named by the
	// person. A session that records its own directory keeps its own.
	Root string
}

// gitFileCap bounds a worktree's .git file and the record that names it:
// each holds one path.
const gitFileCap = 1 << 16

// checkouts is root and the linked worktrees git records under it, each also
// with its links resolved, since an agent may record either. Only a main
// checkout has the record; from inside a linked worktree, root stands alone.
//
// A record alone adds no worktree: it is a line in a file, and a line can
// name any directory, the person's home or the file system's root among
// them, whose every session would then be read as this project's. The
// directory is a worktree of root when its own .git file names the record
// back (pointsBack), which is the pair git itself writes.
func checkouts(root string) []string {
	out := []string{root}
	record := filepath.Join(root, ".git", "worktrees")
	es, _ := os.ReadDir(record) // no record: root alone
	for _, e := range es {
		admin := filepath.Join(record, e.Name())
		b, err := regfile.ReadCapped(filepath.Join(admin, "gitdir"), gitFileCap)
		if err != nil {
			continue
		}
		p := strings.TrimSpace(string(b))
		if !filepath.IsAbs(p) {
			p = filepath.Join(admin, p)
		}
		if filepath.Base(p) != ".git" || !pointsBack(p, admin) {
			continue
		}
		out = append(out, filepath.Dir(p))
	}
	for _, p := range slices.Clone(out) {
		if r, err := filepath.EvalSymlinks(p); err == nil && !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	return out
}

// pointsBack says whether gitFile, a worktree's .git, is a file whose
// "gitdir:" line names admin, the directory under .git/worktrees that
// recorded it. A path it holds that is not absolute is from the worktree's
// own directory, as git reads it. The two are one directory when they are
// spelled the same or resolve to the same.
func pointsBack(gitFile, admin string) bool {
	b, err := regfile.ReadCapped(gitFile, gitFileCap)
	if err != nil {
		return false
	}
	line, _, _ := strings.Cut(string(b), "\n")
	to, ok := strings.CutPrefix(line, "gitdir:")
	if to = strings.TrimSpace(to); !ok || to == "" {
		return false
	}
	if !filepath.IsAbs(to) {
		to = filepath.Join(filepath.Dir(gitFile), to)
	}
	if filepath.Clean(to) == filepath.Clean(admin) {
		return true
	}
	named, nerr := filepath.EvalSymlinks(to)
	recorded, rerr := filepath.EvalSymlinks(admin)
	return nerr == nil && rerr == nil && named == recorded
}

// Discover lists the sessions under home, of every agent there is a reader
// for, that belong to root, to one of its worktrees, or to a directory below
// either. The error is of folders that could not be looked in; the sessions of
// the others are returned with it.
func Discover(home, root string) ([]File, error) {
	roots := checkouts(root)
	var files []File
	var own []bool // the agent's own folder for a root holds the file
	var errs []error
	for _, r := range readers.All() {
		paths, err := r.Sessions(home)
		if err != nil {
			errs = append(errs, err)
		}
		for _, p := range paths {
			mine, could := false, false
			for _, dir := range roots {
				o, b := r.Named(home, p, dir)
				mine, could = mine || o, could || o || b
			}
			if could {
				files, own = append(files, File{Path: p, Reader: r}), append(own, mine)
			}
		}
	}
	errs = append(errs, each(len(files), func(i int) error {
		files[i].Root = homeOf(files[i], roots, own[i])
		return nil
	})...)
	return slices.DeleteFunc(files, func(f File) bool { return f.Root == "" }), errors.Join(errs...)
}

// each runs do for 0 to n-1, a few at a time, and returns the error of each
// when all are done. A panic in one is its error: a session file a reader
// falls over on costs that session and not the page.
func each(n int, do func(i int) error) []error {
	errs, done := make([]error, n), make([]<-chan struct{}, n)
	slots := make(chan struct{}, min(parallel, runtime.NumCPU()))
	for i := range n {
		slots <- struct{}{}
		done[i] = safe.Go(func() {
			defer func() { <-slots }()
			errs[i] = do(i)
		}, func(err error) { errs[i] = err })
	}
	for _, d := range done {
		<-d
	}
	return errs
}

// homeOf is which of roots f's session belongs to, "" for none. The directory
// the session records decides: a folder's name is lossy (a dash may have been
// a slash). A file that records no directory belongs where a path one of its
// calls names is, or else where the agent's own folder says. So does one that
// cannot be read: LoadSessions then counts it, where a file dropped here would
// leave a page that says it read them all.
func homeOf(f File, roots []string, own bool) string {
	in := func(p string) string {
		if i := slices.IndexFunc(roots, func(r string) bool { return under(p, r) }); i >= 0 {
			return roots[i]
		}
		return ""
	}
	cwd, touched := "", ""
	err := head(f.Path, f.Reader, func(st trace.Step) bool {
		cwd = st.Cwd
		if st.Call != nil && touched == "" {
			for _, p := range named(st.Call) {
				if touched = in(p); touched != "" {
					break
				}
			}
		}
		return cwd != "" || touched != ""
	})
	switch {
	case err != nil && own:
		return roots[0]
	case err != nil:
		return ""
	case cwd != "":
		return in(cwd)
	case touched == "" && own:
		return roots[0]
	}
	return touched
}

// named is every path a call names or changes.
func named(c *trace.CallStep) []string {
	out := slices.Clone(c.Paths)
	for _, ch := range c.Changes {
		out = append(out, ch.Path)
	}
	return out
}

// head hands the steps of the file at path to enough until it says so.
func head(path string, r readers.Reader, enough func(trace.Step) bool) error {
	f, err := regfile.Open(path)
	if err != nil {
		return err
	}
	defer f.Close() //nolint:errcheck // read only
	done := false
	_, err = r.Read(until{f, &done}, func(st trace.Step) {
		if !done {
			done = enough(st)
		}
	})
	return err
}

// until is r up to the read after done is set, so a reader that knows no way
// to stop early stops.
type until struct {
	r    io.Reader
	done *bool
}

func (u until) Read(p []byte) (int, error) {
	if *u.done {
		return 0, io.EOF
	}
	return u.r.Read(p)
}

// Transcripts lists the session files directly in dir, in name order, each
// with the reader of the agent whose steps it holds. A link by such a name is
// one too: what it leads to is read when that is a regular file, and counted
// as unread (LoadSessions) when it is not, or is not there.
func Transcripts(dir string) ([]File, error) {
	es, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []File
	for _, e := range es {
		if (e.Type().IsRegular() || e.Type()&fs.ModeSymlink != 0) && filepath.Ext(e.Name()) == ".jsonl" {
			p := filepath.Join(dir, e.Name())
			out = append(out, File{Path: p, Reader: readerOf(p)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

// readerOf is the reader that finds a step in the file at path, the first
// agent's when none does: the file then reads as one that holds no session.
func readerOf(path string) readers.Reader {
	all := readers.All()
	for _, r := range all {
		found := false
		if head(path, r, func(trace.Step) bool { found = true; return true }) == nil && found {
			return r
		}
	}
	return all[0]
}

func under(p, root string) bool {
	return p == root || strings.HasPrefix(p, root+string(filepath.Separator))
}
