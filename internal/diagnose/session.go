package diagnose

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/safe"
	"github.com/altrace-dev-role/rashomon/internal/trace"
	"github.com/altrace-dev-role/rashomon/internal/xray"
)

// parallel bounds the sessions held in memory whole at once: a long one is
// hundreds of megabytes of steps, and only its facts are kept.
const parallel = 4

// session is what is kept of one session file.
type session struct {
	path, agent, id string
	root            string // the checkout its paths are read against
	calls           []call
	turns           []int // the last call of each turn, indexes into calls
	incidents       []*incident
	shipped         []commit
	told            int // steer notes that reached it
	// dropped is set when a compaction's summary left out a rule the person
	// had typed, and cut is the first compaction whose summary did.
	dropped bool
	cut     time.Time
	// outside is set when it changed a file of another repository.
	outside bool

	outages, external, routine int
}

// clean is a session with no failure counted.
func (s *session) clean() bool { return len(s.incidents) == 0 }

// call is one call the main agent made.
type call struct {
	step    int
	id      string
	at      time.Time
	message int // which of the agent's messages made it
	class   trace.ActClass
	command string
	paths   []string // changed files, relative to the checkout
	failed  bool
	refused bool
	running bool  // it had not ended when it was last answered
	runs    []run // the checks the command line runs
}

func (c *call) edits() bool { return c.class == trace.ActEdit || c.class == trace.ActWrite }

// commit is one the session made, and the pull request of this repository it
// went to, 0 where the session showed none (ship).
type commit struct {
	step int
	sha  string
	pr   int
}

// readSessions reads the project's sessions written in the window, oldest
// first by path order of the readers, and counts those it could not read. The
// error is of folders that could not be listed.
func readSessions(home string, p project, w window) (ss []*session, unread int, err error) {
	found, err := xray.Discover(home, p.root, xray.Query{Since: w.from})
	files, unread := found.Files, found.Unread
	read := make([]*session, len(files))
	failed := make([]bool, len(files))
	done := make([]<-chan struct{}, len(files))
	slots := make(chan struct{}, min(parallel, runtime.NumCPU()))
	for i, f := range files {
		slots <- struct{}{}
		done[i] = safe.Go(func() {
			defer func() { <-slots }()
			s, err := readSession(f, p, w)
			read[i], failed[i] = s, err != nil
		}, func(error) { failed[i] = true })
	}
	for i := range files {
		<-done[i]
		switch {
		case failed[i]:
			unread++
		case read[i] != nil:
			ss = append(ss, read[i])
		}
	}
	return ss, unread, err
}

// readSession is one file's facts, nil where nothing in it is in the window.
func readSession(f xray.File, p project, w window) (*session, error) {
	x, err := xray.LoadSession(f)
	if err != nil {
		return nil, err
	}
	inside := func(st trace.Step) bool { return w.holds(st.At) }
	if !slices.ContainsFunc(x.Steps, inside) {
		return nil, nil
	}
	s := &session{path: f.Path, agent: f.Reader.Agent, root: f.Root}
	if s.root == "" {
		s.root = p.root
	}
	for i := range x.External {
		if w.holds(x.External[i].At) {
			s.external++
		}
	}
	for i := range x.Steps {
		if x.Steps[i].Session != "" {
			s.id = x.Steps[i].Session
			break
		}
	}
	// Each compaction is measured alone: a failure between one that kept every
	// rule and one that dropped a rule came after no loss.
	for i := range x.Cuts {
		one := x
		one.Cuts = x.Cuts[i : i+1]
		if xray.MeasureAmnesia([]xray.Session{one}).Dropped > 0 {
			s.cut, s.dropped = x.Cuts[i].At, true
			break
		}
	}
	s.readCalls(x.Steps, p.repo, w)
	s.readEpisodes(&x, w)
	s.readChecks(x.Steps)
	return s, nil
}

// readCalls keeps the main agent's calls, and the commits they made in repo.
func (s *session) readCalls(steps []trace.Step, repo string, w window) {
	at := map[string]int{}
	message := 0
	for i := range steps {
		st := &steps[i]
		if st.Sidechain {
			continue
		}
		switch st.Kind {
		case trace.Message:
			message++
		case trace.Call:
			if !w.holds(st.At) {
				continue
			}
			c := call{step: i, id: st.Call.ID, at: st.At, message: message, class: st.Call.Class, command: st.Call.Command}
			if c.edits() {
				for _, p := range changed(st.Call) {
					rel, in := s.under(st.Cwd, p)
					if !in {
						s.outside = s.outside || repository(rel)
						continue
					}
					if !slices.Contains(c.paths, rel) {
						c.paths = append(c.paths, rel)
					}
				}
			}
			c.runs = runsOf(c.command)
			at[c.id] = len(s.calls)
			s.calls = append(s.calls, c)
		case trace.Result:
			j, ok := at[st.Result.CallID]
			if !ok {
				continue
			}
			c := &s.calls[j]
			c.failed, c.running = st.Result.Failed, st.Result.Running
			c.refused = st.Result.Denied != trace.DeniedNone
			if !c.failed && !c.running {
				s.shipped = ship(s.shipped, i, c.command, st.Result.Output, repo)
			}
		}
	}
}

// changed is the files a call changes, as it names them.
func changed(c *trace.CallStep) []string {
	out := slices.Clone(c.Paths)
	for _, ch := range c.Changes {
		if ch.Path != "" {
			out = append(out, ch.Path)
		}
	}
	return out
}

// under is p relative to the session's checkout, with slashes, and true; or p
// absolute and false where it is outside.
func (s *session) under(cwd, p string) (string, bool) {
	if !filepath.IsAbs(p) {
		if cwd == "" {
			cwd = s.root
		}
		p = filepath.Join(cwd, p)
	}
	p = filepath.Clean(p)
	rel, err := filepath.Rel(s.root, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return p, false
	}
	return filepath.ToSlash(rel), true
}

// repository is whether a file is in a repository: a scratch file an agent
// writes to a temporary folder is no change to another project.
func repository(p string) bool {
	for dir := filepath.Dir(p); ; dir = filepath.Dir(dir) {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return true
		}
		if dir == filepath.Dir(dir) {
			return false
		}
	}
}
