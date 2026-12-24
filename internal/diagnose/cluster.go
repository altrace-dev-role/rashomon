package diagnose

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/trace"
	"github.com/altrace-dev-role/rashomon/internal/xray"
	"github.com/altrace-dev-role/rashomon/internal/xray/outage"
)

// The kinds of episode the detectors give, by the words they are kept under;
// a test holds them to the detectors' own.
const (
	kindFailure    = "act_failure"
	kindRegression = "check_regression"
	kindCorrection = "correction"
	kindRevert     = "self_revert"
	kindLoop       = "retry_loop"

	detailInterrupt = "interrupt"
	detailReject    = "reject"
	detailBlock     = "block"
	detailPushback  = "pushback"
)

// incident is one failure, with what the router and the preview read of it.
type incident struct {
	s            *session
	kind, detail string
	class        trace.ActClass
	program      string
	verb, dir    string // the verb as it may print (learn.ShownVerb)
	verbWords    int    // how many words the verb had as it was typed
	print        string // the failure's fingerprint
	template     string // its masked line, as it may print (shownTemplate)
	command      string
	paths        []string // the files the act was changing
	edited       []string // the files its fix changed
	runner       run
	at           time.Time
	step         int
	calls        []int // the failed calls, indexes into s.calls
	turned       []int // the call a person's own line turned back, which did not fail
	resolved     bool
	installed    bool // its fix installed something
	missing      bool // the program could not be run at all
	loop         bool // a loop of identical retries was part of it
}

// routine are programs whose nonzero exit is an answer ("no match", "the
// files differ"), not a mistake: the X-Ray's list.
func routine(program string) bool {
	return slices.Contains([]string{"grep", "egrep", "rg", "find", "ls", "diff", "cmp", "test", "[", "which", "pgrep", "command", "stat"}, program)
}

// installs is whether a kind of act puts a dependency or a tool in place.
func installs(verb string) bool {
	for w := range strings.FieldsSeq(verb) {
		if slices.Contains([]string{"install", "ci", "setup", "bootstrap", "sync"}, w) {
			return true
		}
	}
	return false
}

// readEpisodes keeps the session's own mistakes: a failure of a service is
// counted as an outage, and a program's nonzero answer as routine, and neither
// is the agent's to learn from.
func (s *session) readEpisodes(x *xray.Session, w window) {
	for i := range x.Episodes {
		e := &x.Episodes[i]
		if !w.holds(e.At) {
			continue
		}
		// The verb and the template are kept as they may print, so that nothing
		// made of them (a cluster's key, its title, a lesson, a pack's row) holds
		// a word the command typed. The outage is still read of the line as it was.
		in := &incident{s: s, kind: string(e.Key.Kind), detail: e.Key.Detail, class: e.Key.Act.Class,
			program: e.Key.Act.Program, verb: learn.ShownVerb(e.Key.Act.Verb), verbWords: len(strings.Fields(e.Key.Act.Verb)),
			dir: e.Key.Scope.Dir, print: e.Key.FP, template: shownTemplate(e.Template, e.Words, e.Key.Act.Program),
			at: e.At, step: e.From, resolved: e.Resolution != nil || string(e.Key.Kind) == kindRevert}
		out := false
		for _, n := range e.Evidence {
			if n >= len(x.Steps) {
				continue
			}
			if r := x.Steps[n].Result; r != nil {
				out = out || outage.Match(tail(r.Text)) != ""
				in.missing = in.missing || noProgram(r.Text)
			}
			if j := s.callAt(&x.Steps[n], n); j >= 0 && !slices.Contains(in.calls, j) {
				in.calls = append(in.calls, j)
			}
		}
		if in.kind != kindCorrection {
			if out || outage.Match(e.Template) != "" {
				s.outages++
				continue
			}
			if in.class == trace.ActExec && in.kind != kindLoop && routine(in.program) {
				s.routine++
				continue
			}
		}
		// An interrupt's or a pushback's evidence is the person's line; the act
		// it is about is the step the episode starts at.
		if in.kind == kindCorrection && len(in.calls) == 0 && e.From < len(x.Steps) {
			if j := s.callAt(&x.Steps[e.From], e.From); j >= 0 {
				in.turned = []int{j}
			}
		}
		if about := in.about(); len(about) > 0 {
			c := &s.calls[about[0]]
			in.command, in.paths = c.command, c.paths
			if len(c.runs) > 0 {
				in.runner = c.runs[len(c.runs)-1]
			}
		}
		if r := e.Resolution; r != nil {
			in.edited = r.Edited
			for _, b := range r.Before {
				in.installed = in.installed || installs(b.Verb)
			}
		}
		s.incidents = append(s.incidents, in)
	}
	s.foldLoops()
}

// shownTemplate is a failure's line with what its command typed masked in it
// (learn.ShownTemplate): `mysql -p WORD db` whose error repeats WORD shows <*>
// there. The program's own name is no typed value and stays, in the line as in
// the act (incident.act): a report that cannot name the program names nothing
// to fix.
func shownTemplate(template string, words []string, program string) string {
	typed := slices.DeleteFunc(slices.Clone(words), func(w string) bool { return w == program || path.Base(w) == program })
	return learn.ShownTemplate(template, typed)
}

// about is the calls a drafted rule is tried on: the failed ones or, where a
// person's line turned back a call that did not fail, that call. Only the
// failed ones are counted as waste (Cluster.calls).
func (in *incident) about() []int {
	if len(in.calls) > 0 {
		return in.calls
	}
	return in.turned
}

// callAt is the call a step is or answers, -1 for none kept.
func (s *session) callAt(st *trace.Step, n int) int {
	return slices.IndexFunc(s.calls, func(c call) bool {
		return c.step == n || st.Result != nil && st.Result.CallID == c.id
	})
}

// foldLoops drops a retry loop whose calls another failure already counts:
// both detectors read the same retries, and their cost was paid once.
func (s *session) foldLoops() {
	s.incidents = slices.DeleteFunc(s.incidents, func(l *incident) bool {
		if l.kind != kindLoop {
			return false
		}
		for _, in := range s.incidents {
			if in == nil || in.kind != kindFailure && in.kind != kindRegression {
				continue
			}
			if slices.ContainsFunc(l.calls, func(c int) bool { return slices.Contains(in.calls, c) }) {
				in.loop = true
				return true
			}
		}
		return false
	})
}

// tail is the end of a failure's output, where the cause is printed.
func tail(s string) string {
	if len(s) > 600 {
		return s[len(s)-600:]
	}
	return s
}

// key is what makes two incidents one mistake. A person who refuses a command
// refuses it wherever it was aimed, so a correction of one has no scope.
func (in *incident) key() string {
	dir := in.dir
	if in.kind == kindCorrection && in.class == trace.ActExec {
		dir = ""
	}
	return strings.Join([]string{in.kind, in.detail, fmt.Sprint(in.class), in.program, in.verb, dir, in.print}, "\x00")
}

// clusters groups the sessions' incidents and keeps the mistakes made more
// than once, or made once as a loop of the same call; oneOff counts the rest.
func clusters(ss []*session) (out []Cluster, oneOff int) {
	groups := map[string][]*incident{}
	var order []string
	for _, s := range ss {
		for _, in := range s.incidents {
			k := in.key()
			if groups[k] == nil {
				order = append(order, k)
			}
			groups[k] = append(groups[k], in)
		}
	}
	slices.Sort(order)
	out = []Cluster{}
	for _, k := range order {
		g := groups[k]
		if len(g) < 2 && g[0].kind != kindLoop && !g[0].loop {
			oneOff++
			continue
		}
		out = append(out, clusterOf(k, g))
	}
	return out, oneOff
}

func clusterOf(key string, g []*incident) Cluster {
	sum := sha256.Sum256([]byte(key))
	c := Cluster{ID: hex.EncodeToString(sum[:6]), Kind: g[0].kind, Title: title(g[0]), Where: g[0].dir, Episodes: len(g), members: g}
	seen := map[*session]bool{}
	for _, in := range g {
		if !seen[in.s] {
			seen[in.s] = true
			if in.s.told > 0 {
				c.Basis.Exposed++
			}
		}
		if !slices.Contains(c.Agents, in.s.agent) {
			c.Agents = append(c.Agents, in.s.agent)
		}
		if in.resolved {
			c.Resolved++
		}
		if c.Evidence == "" {
			c.Evidence = line(in.template, 200)
		}
	}
	slices.Sort(c.Agents)
	c.Sessions = len(seen)
	c.Rate = float64(c.Resolved) / float64(len(g))
	c.Basis.A, c.Basis.D = c.Basis.Exposed > 0, len(g)
	return c
}

// share is how much of the cluster ok accepts.
func (c *Cluster) share(ok func(*incident) bool) float64 {
	n := 0
	for _, in := range c.members {
		if ok(in) {
			n++
		}
	}
	return float64(n) / float64(len(c.members))
}

// callRef is one call of one session.
type callRef struct {
	s *session
	i int
}

// calls is every failed call of the cluster, once each.
func (c *Cluster) calls() []callRef {
	seen := map[callRef]bool{}
	var out []callRef
	for _, in := range c.members {
		for _, i := range in.calls {
			if r := (callRef{in.s, i}); !seen[r] {
				seen[r] = true
				out = append(out, r)
			}
		}
	}
	return out
}

// turns is how many of the agents' messages made the calls.
func turns(refs []callRef) int {
	type turn struct {
		s *session
		n int
	}
	seen := map[turn]bool{}
	for _, r := range refs {
		seen[turn{r.s, r.s.calls[r.i].message}] = true
	}
	return len(seen)
}

// act names what the agent was doing: the program and its verb, the verb's
// words that no list knows as <*> (readEpisodes), so a value typed after a
// flag (mysql -p WORD) is in no title, lesson or finding.
func (in *incident) act() string {
	if in.program != "" {
		return line(strings.TrimSpace(in.program+" "+in.verb), 60)
	}
	switch in.class {
	case trace.ActEdit, trace.ActWrite:
		return "a file edit"
	case trace.ActRead:
		return "a file read"
	case trace.ActSearch:
		return "a search"
	case trace.ActFetch:
		return "a web fetch"
	}
	return "a tool call"
}

func title(in *incident) string {
	act := in.act()
	switch in.kind {
	case kindMasked:
		return act + " ran with its result thrown away"
	case kindClaim:
		return "Said the " + in.program + " passes without a run that shows it"
	case kindRegression:
		return act + " passed, then broke after an edit"
	case kindRevert:
		return "Undid its own edit"
	case kindLoop:
		return "Retried " + act + " without changing anything"
	case kindCorrection:
		switch in.detail {
		case detailInterrupt:
			return "A person interrupted " + act
		case detailBlock:
			return "A rule blocked " + act
		case detailPushback:
			return "A person turned back " + act
		}
		return "A person refused " + act
	}
	return act + " failed the same way"
}

// line is s as one printable line of at most n runes.
func line(s string, n int) string {
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return r <= ' ' || r == 0x7f || r >= 0x80 && r < 0xa0 }), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n-3]) + "..."
	}
	return s
}
