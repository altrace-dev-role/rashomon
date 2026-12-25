package episode

import (
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// act is a call joined to its result.
type act struct {
	step    int // index of the call's step
	end     int // index of the result's step, or step when none came
	call    *trace.CallStep
	result  *trace.ResultStep
	sig     ActSig
	paths   []string // repository-relative
	cwd     string   // the call step's working directory, "" for the root
	scope   Scope
	at      time.Time
	session string
	side    bool
}

// failed is a failure of the act itself: an error or a nonzero exit, not a
// refusal by the person or a rule.
func (a *act) failed() bool {
	return a.result != nil && a.result.Failed && a.result.Denied == trace.DeniedNone
}

// passed is an act that ended and did not fail: one still running when it was
// answered has done neither.
func (a *act) passed() bool { return a.result != nil && !a.result.Failed && !a.result.Running }

// rerun is whether c is the same kind of act as a within a session: the same
// kind, in the same scope. A command's targets need only nest: every path of
// one lies inside a path of the other, or one names none. So a rerun that
// narrows or widens the target (the whole suite, then one file) is a rerun,
// and one that switches it (./a, then ./b; test_a.py, then test_b.py) is not,
// where the words are taken as paths (admits): a pair whose words are all
// dropped names no path and reads as a rerun, a known gap pinned by a test.
func rerun(a, c *act) bool {
	if a.sig != c.sig {
		return false
	}
	if a.sig.Class != trace.ActExec {
		return a.scope == c.scope
	}
	return within(a.paths, c.paths) || within(c.paths, a.paths)
}

// within is whether every path of x lies inside a path of y; true when x
// names none.
func within(x, y []string) bool {
	for _, p := range x {
		if !slices.ContainsFunc(y, func(q string) bool { return p == q || strings.HasPrefix(p, q+"/") }) {
			return false
		}
	}
	return true
}

// sameCheck is whether c is the check a is: the same command line. Only a
// command is a check (regressed).
func sameCheck(a, c *act) bool {
	return strings.TrimSpace(a.call.Command) == strings.TrimSpace(c.call.Command)
}

func (a *act) edits() bool {
	return a.sig.Class == trace.ActEdit || a.sig.Class == trace.ActWrite
}

// said is a line in the person's slot after at least one act.
type said struct {
	step   int
	after  int // index into acts of the last act before it, -1 when none
	text   string
	orig   trace.Origin
	sig    trace.Signal
	side   bool
	queued bool
	// afterQuestion is set when the main agent's last words before the line
	// asked a question and it called nothing since.
	afterQuestion bool
	at            time.Time
	sess          string
}

// session is the steps of one session joined into acts.
type session struct {
	steps []trace.Step
	acts  []act
	said  []said
	root  string
}

func view(steps []trace.Step, root string) *session {
	s := &session{steps: steps, root: root}
	byID := map[string]int{}
	lastMain := -1
	asked := false // the main agent's last words were a question
	for i := range steps {
		st := &steps[i]
		if s.root == "" && st.Cwd != "" {
			s.root = st.Cwd
		}
		switch st.Kind {
		case trace.Text:
			if t := strings.TrimSpace(st.Text); t != "" && !st.Sidechain {
				asked = strings.HasSuffix(t, "?")
			}
		case trace.Call:
			asked = asked && st.Sidechain
			if !st.Sidechain {
				lastMain = len(s.acts)
			}
			byID[st.Call.ID] = len(s.acts)
			s.acts = append(s.acts, act{step: i, end: i, call: st.Call, sig: sigOf(st.Call),
				cwd: st.Cwd, at: st.At, session: st.Session, side: st.Sidechain})
		case trace.Result:
			// The first answer is the call's, but for one written while the
			// act still ran: the one that follows says how it ended.
			if j, ok := byID[st.Result.CallID]; ok && (s.acts[j].result == nil || s.acts[j].result.Running) {
				s.acts[j].result, s.acts[j].end = st.Result, i
			}
		case trace.Said:
			s.said = append(s.said, said{step: i, after: lastMain, text: st.Text, orig: st.Origin,
				sig: st.Signal, side: st.Sidechain, queued: st.Queued, afterQuestion: asked, at: st.At, sess: st.Session})
		}
	}
	ev := s.evidence()
	for i := range s.acts {
		s.acts[i].paths = s.relPaths(&s.acts[i], ev)
		s.acts[i].scope = scopeOf(s.acts[i].paths)
	}
	return s
}

func sigOf(c *trace.CallStep) ActSig {
	sig := ActSig{Class: c.Class}
	if c.Class == trace.ActExec {
		sig.Program, sig.Verb = commandSig(c.Command)
	}
	return sig
}

// relPaths are the paths an act names or changes, and for a command the
// path-shaped words in it the session admits, relative to the root; a path
// outside the root is left out.
func (s *session) relPaths(a *act, ev known) []string {
	seen := map[string]bool{}
	var out []string
	add := func(r string, ok bool) {
		if ok && r != "." && !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	for _, p := range a.call.Paths {
		add(s.under(a.cwd, p))
	}
	for _, c := range a.call.Changes {
		add(s.under(a.cwd, c.Path))
	}
	if a.call.Command != "" {
		for _, w := range pathWords(a.call.Command, a.cwd) {
			if s.admits(w, ev) {
				add(s.under(w.dir, w.word))
			}
		}
	}
	return out
}

// known is what the session names as a path apart from a command's
// unanchored words: files are the repository-relative paths calls name or
// change, dirs every directory above them, the paths themselves (a search
// names a directory) and every directory above an anchored command word.
type known struct {
	files, dirs map[string]bool
}

// evidence collects what the session knows of the repository's paths.
func (s *session) evidence() known {
	ev := known{files: map[string]bool{}, dirs: map[string]bool{}}
	above := func(r string) {
		for d := path.Dir(r); d != "."; d = path.Dir(d) {
			ev.dirs[d] = true
		}
	}
	for i := range s.acts {
		a := &s.acts[i]
		raw := append([]string(nil), a.call.Paths...)
		for _, c := range a.call.Changes {
			raw = append(raw, c.Path)
		}
		for _, p := range raw {
			if r, ok := s.under(a.cwd, p); ok && r != "." {
				ev.files[r], ev.dirs[r] = true, true
				above(r)
			}
		}
		for _, w := range pathWords(a.call.Command, a.cwd) {
			if r, ok := s.under(w.dir, w.word); ok && anchored(w.word) {
				above(r)
			}
		}
	}
	return ev
}

// admits is whether a path-shaped command word is taken as a path. Many
// words have a path's shape and name no file (a branch, origin/main, a
// package scope, a sed script, a class name), so a word is a path only when
// it is anchored (./, ../, /, ~) or the session has evidence for it: its
// first directory, read where the command runs, is a directory the session
// names elsewhere, or, for a bare file name, the session names that file.
// A word with no evidence is dropped, not marked as unknown, so an act whose
// words are all dropped names no path and nests in every target: a known gap,
// pinned by a test.
func (s *session) admits(w cmdPath, ev known) bool {
	if anchored(w.word) {
		return true
	}
	if i := strings.IndexByte(w.word, '/'); i > 0 {
		r, ok := s.under(w.dir, w.word[:i])
		return ok && ev.dirs[r]
	}
	r, ok := s.under(w.dir, w.word)
	return ok && ev.files[r]
}

func anchored(w string) bool {
	return strings.HasPrefix(w, "./") || strings.HasPrefix(w, "../") || strings.HasPrefix(w, "/") || strings.HasPrefix(w, "~")
}

// under is p, read in the directory dir ("" for the root), relative to the
// root. A path from the home directory (~) cannot be placed and is left out.
func (s *session) under(dir, p string) (string, bool) {
	p = filepath.ToSlash(p)
	if strings.HasPrefix(p, "~") {
		return "", false
	}
	if p != "" && !isAbsPath(p) {
		p = path.Join(filepath.ToSlash(dir), p)
	}
	return rel(s.root, p)
}

// isAbsPath is whether p names a place from a filesystem's root, whichever
// platform wrote it: a POSIX path (/a, and so //server/share), a Windows
// drive path (C:/a or C:\a) or a UNC path (\\server\share). path.IsAbs knows
// the first alone, so a drive path read as relative and inside the root:
// scopes and lesson keys then carried it whole, the user's name with it, and
// the under-root checks misfired (W8-A4 M4). Both separators are read, since
// filepath.ToSlash turns a backslash only where the program runs on Windows
// and a session may have been written there and read elsewhere.
func isAbsPath(p string) bool {
	if strings.HasPrefix(p, "/") || strings.HasPrefix(p, `\\`) {
		return true
	}
	drive := len(p) >= 3 && (p[0]|0x20 >= 'a' && p[0]|0x20 <= 'z')
	return drive && p[1] == ':' && (p[2] == '/' || p[2] == '\\')
}

// rel is p relative to root; a relative p is relative to root already. A
// path outside the root is not relative to it.
func rel(root, p string) (string, bool) {
	if p == "" {
		return "", false
	}
	p = filepath.ToSlash(p)
	if !isAbsPath(p) {
		c := path.Clean(p)
		return c, !outside(c)
	}
	if root == "" {
		return "", false
	}
	r, err := filepath.Rel(filepath.FromSlash(root), filepath.FromSlash(p))
	if err != nil || outside(filepath.ToSlash(r)) {
		return "", false
	}
	return filepath.ToSlash(r), true
}

// outside is whether a clean relative path climbs out of the directory it
// is relative to; a name that starts with two dots (..env) does not.
func outside(r string) bool {
	return r == ".." || strings.HasPrefix(r, "../")
}

// maxScopeDepth is how many directory levels a scope keeps: deep enough to
// tell a package or module apart, shallow enough that two files of one
// component share it.
const maxScopeDepth = 3

// ScopeOf is the scope of a set of repository-relative paths, for a source
// that has paths and no session to read them from.
func ScopeOf(paths []string) Scope { return scopeOf(paths) }

// scopeOf is the scope of a set of repository-relative paths.
func scopeOf(paths []string) Scope {
	if len(paths) == 0 {
		return Scope{}
	}
	dirs := make([][]string, 0, len(paths))
	exts := map[string]int{}
	for _, p := range paths {
		d := path.Dir(p)
		if path.Ext(p) == "" && !strings.Contains(path.Base(p), ".") {
			d = p // a directory, or a file with no extension: its own scope
		}
		if d == "." {
			d = ""
		}
		var parts []string
		if d != "" {
			parts = strings.Split(d, "/")
		}
		dirs = append(dirs, parts)
		if e := path.Ext(p); e != "" {
			exts[e]++
		}
	}
	common := dirs[0]
	for _, d := range dirs[1:] {
		n := 0
		for n < len(common) && n < len(d) && common[n] == d[n] {
			n++
		}
		common = common[:n]
	}
	if len(common) > maxScopeDepth {
		common = common[:maxScopeDepth]
	}
	best, bestN := "", 0
	for e, n := range exts {
		if n > bestN || n == bestN && e < best {
			best, bestN = e, n
		}
	}
	return Scope{Dir: strings.Join(common, "/"), Ext: best}
}
