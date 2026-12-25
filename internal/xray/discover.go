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
	"time"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/safe"
	"github.com/altrace-dev-role/rashomon/internal/trace"
	"github.com/altrace-dev-role/rashomon/internal/trace/readers"
)

// File is one session file, what reads it and the checkout it belongs to.
type File struct {
	Path   string
	Reader readers.Reader
	// Root is the checkout the session was tied to, as the session spells it,
	// "" for a file named by the person.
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

// Query is which session files Discover looks at; the zero one is all of them.
type Query struct {
	// Since leaves out a file last written before it, which is then not opened.
	Since time.Time
	// Skip says that the sessions of an agent, by its reader's name, are not
	// asked for. Nil skips none.
	Skip func(agent string) bool
}

// stale says that the file at path was last written before the query's window.
// One whose time cannot be read is not: opening it says what is wrong with it.
func (q Query) stale(path string) bool {
	if q.Since.IsZero() {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.ModTime().Before(q.Since)
}

// Found is a project's session files, and how many others were looked at and
// left out: those of other projects, those from before the window, and those
// that could not be read to tell whose they are.
type Found struct {
	Files                 []File
	Others, Stale, Unread int
}

// Discover lists the sessions under home, of every agent there is a reader
// for and q asks for, that belong to root, to one of its worktrees, or to a
// directory below either. The error is of folders that could not be looked in;
// the sessions of the others are returned with it.
func Discover(home, root string, q Query) (Found, error) {
	pr := scopeOf(home, root)
	var out Found
	var files []File
	var own []bool // the agent's own folder for a root holds the file
	var errs []error
	for _, r := range readers.All() {
		if q.Skip != nil && q.Skip(r.Agent) {
			continue
		}
		paths, err := r.Sessions(home)
		if err != nil {
			errs = append(errs, err)
		}
		for _, p := range paths {
			if q.stale(p) {
				out.Stale++
				continue
			}
			mine, could := false, false
			for _, dir := range pr.roots {
				o, b := r.Named(home, p, dir)
				mine, could = mine || o, could || o || b
			}
			if !could {
				out.Others++
				continue
			}
			files, own = append(files, File{Path: p, Reader: r}), append(own, mine)
		}
	}
	unread := make([]error, len(files))
	broke := each(len(files), func(i int) error {
		files[i].Root, unread[i] = homeOf(files[i], pr, own[i])
		return nil
	})
	for i, f := range files {
		switch {
		case f.Root != "":
			out.Files = append(out.Files, f)
		case unread[i] != nil || broke[i] != nil:
			out.Unread++
		default:
			out.Others++
		}
	}
	return out, errors.Join(append(errs, broke...)...)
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

// homeOf is which of the project's roots f's session belongs to, as the session
// spells it, "" for none. The directory the session records decides: a folder's
// name is lossy (a dash may have been a slash). A file that records none is of
// the project the first path its calls name is in, this one or another
// (elsewhere): a session that reads one file here and works in another
// repository is that repository's. In the agent's own folder for a root only a
// directory of the same folder name says otherwise (namesake), and a file
// whose paths say nothing is the folder's.
//
// The error is of a file that could not be read to tell. One in the agent's own
// folder is a root's all the same, and LoadSessions counts it; Discover counts
// any other, where a file dropped here would leave a page that says it read
// them all.
func homeOf(f File, pr scope, own bool) (string, error) {
	in := pr.in
	cwd, touched, theirs := "", "", false
	err := head(f.Path, f.Reader, func(st trace.Step) bool {
		if st.Call == nil || st.Session != "" {
			cwd = st.Cwd
		}
		if cwd != "" || st.Call == nil {
			return cwd != ""
		}
		for _, p := range named(&st) {
			if touched = in(p); touched != "" {
				break
			}
			if theirs = own && pr.namesake(f, p) || !own && pr.elsewhere(p); theirs {
				break
			}
		}
		return touched != "" || theirs
	})
	switch {
	case err != nil && own:
		return pr.roots[0], nil
	case err != nil:
		return "", err
	case cwd != "":
		return in(cwd), nil
	case theirs:
		return "", nil
	case touched == "" && own:
		return pr.roots[0], nil
	}
	return touched, nil
}

// named is every path a call names or changes, the directory it runs in first:
// in a file that names no session, the one a call carries is that call's own.
func named(st *trace.Step) []string {
	var out []string
	if st.Cwd != "" {
		out = append(out, st.Cwd)
	}
	out = append(out, st.Call.Paths...)
	for _, ch := range st.Call.Changes {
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
