package diagnose

import (
	"cmp"
	"path"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/trace"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// The preview runs a proposed gate or rule over the sessions already on the
// disk: how many of the failures it was drafted from it catches, and how many
// clean sessions it would have stopped. A rule drafted from failures catches
// failures by construction; the second number is the one that says whether to
// keep it.

// gate proposes the check the cluster names as a required gate.
func (c *Cluster) gate(p project, ss []*session, reason string) {
	c.Bucket, c.Reason = GateSpec, reason
	in := c.members[0]
	r := in.runner
	if len(r.argv) == 0 {
		r.argv = usual(r.kind, ss)
	}
	c.Basis.G, c.Basis.Holds = p.gates(r.argv), "a spec gate for it"
	if len(r.argv) == 0 {
		c.Action = "Add a " + r.kind + " gate to " + specFile + "; no session ran one, so there is no command to propose."
		return
	}
	yes := true
	c.Gate = &spec.Gate{ID: slug("gate-"+r.kind, r.argv), Kind: r.kind, Argv: r.argv, Match: "prefix", Required: &yes}
	c.Action = "Add the drafted gate to `gates` in " + specFile + ", then `rashomon spec trust`."
	if c.Basis.G {
		c.Action = "The spec already has this gate; run it bare, so that its own exit status is the line's."
	}
	c.Preview = preview(c, ss, func(in *incident) bool {
		for _, end := range in.s.turns {
			if end >= in.calls[0] {
				return owes(c.Gate, in.s, end)
			}
		}
		return false
	}, func(s *session) bool {
		return slices.ContainsFunc(s.turns, func(end int) bool { return owes(c.Gate, s, end) })
	})
}

// usual is the check of a kind the sessions run most, nil for none.
func usual(kind string, ss []*session) []string {
	count, argv := map[string]int{}, map[string][]string{}
	for _, s := range ss {
		for i := range s.calls {
			for _, r := range s.calls[i].runs {
				if r.kind == kind {
					k := strings.Join(r.argv, " ")
					count[k]++
					argv[k] = r.argv
				}
			}
		}
	}
	best := ""
	for k, n := range count {
		if best == "" || cmp.Or(cmp.Compare(n, count[best]), cmp.Compare(best, k)) > 0 {
			best = k
		}
	}
	return argv[best]
}

// owes is whether the gate would have stopped a turn that ended after call end:
// a file it answers to had changed, and no run of the check since had passed
// with its status showing.
func owes(g *spec.Gate, s *session, end int) bool {
	owed := false
	for i := range s.calls[:end+1] {
		c := &s.calls[i]
		owed = owed || c.changes()
		for _, r := range c.runs {
			if prefixOf(g.Argv, r.argv) && !c.failed && !r.masked {
				owed = false
			}
		}
	}
	return owed
}

// boundary proposes the narrowest rule that covers what was refused and stops
// no clean session: from the widest reading of the refusals to the files or
// words themselves, the first with no false block, else the one with fewest.
func (c *Cluster) boundary(ss []*session, reason string) {
	c.Bucket, c.Reason = BoundaryPolicy, reason
	c.Basis.Holds = "a rule that refuses it"
	for _, r := range c.rules() {
		pv := preview(c, ss, func(in *incident) bool {
			return slices.ContainsFunc(in.about(), func(i int) bool { return ruleStops(r, in.s, &in.s.calls[i]) })
		}, func(s *session) bool {
			return slices.ContainsFunc(s.calls, func(k call) bool { return ruleStops(r, s, &k) })
		})
		if pv.MatchedFailures == 0 {
			continue
		}
		if c.Preview == nil || pv.FalseBlocks < c.Preview.FalseBlocks {
			c.Rule, c.Preview = r, pv
		}
	}
	switch {
	case c.Rule == nil:
		c.Action = "Say in " + specFile + " what may not be done there; the refusals name no one command or path to draft it from."
	case c.Preview.FalseBlocks > 0:
		c.Action = "Narrow the drafted rule before you add it: it would have stopped clean sessions too."
	default:
		c.Action = "Add the drafted rule to `rules` in " + specFile + ", then `rashomon spec trust`."
	}
}

// rules are the candidate rules, widest first.
func (c *Cluster) rules() []*spec.Rule {
	in := c.members[0]
	made := func(kind string, words []string) *spec.Rule {
		return &spec.Rule{ID: slug("no-"+c.ID, words), Kind: kind,
			Why:         line("Refused or undone "+plural(c.Episodes, "time")+" in "+plural(c.Sessions, "session")+": "+c.Title+".", spec.MaxWhyRunes),
			HardControl: "Ask the person before doing this, and wait for the answer.",
			Alternative: "Stop and ask first."}
	}
	var out []*spec.Rule
	if in.class == trace.ActExec {
		for _, argv := range c.argvs() {
			r := made(string(spec.ForbidCommand), argv)
			r.Command = &spec.CommandMatch{Argv: argv}
			out = append(out, r)
		}
		return out
	}
	files := []string{}
	for _, i := range c.members {
		for _, p := range i.paths {
			if !slices.Contains(files, p) {
				files = append(files, p)
			}
		}
	}
	slices.Sort(files)
	if in.dir != "" {
		r := made(string(spec.ProtectPath), []string{in.dir})
		r.Paths = []string{in.dir + "/**"}
		out = append(out, r)
	}
	if len(files) > 0 && len(files) <= 16 {
		r := made(string(spec.ProtectPath), append([]string{"files"}, path.Base(files[0])))
		r.Paths = files
		out = append(out, r)
	}
	return out
}

// argvs are the refused commands' common words, widest first: the program and
// its verb, then every word they share.
func (c *Cluster) argvs() [][]string {
	in := c.members[0]
	var common []string
	for n, i := range c.members {
		cmds, _ := shape.Commands(i.command)
		at := slices.IndexFunc(cmds, func(cm shape.Command) bool { return path.Base(cm.Words[0]) == in.program })
		if at < 0 {
			return nil
		}
		words := cmds[at].Words
		if e := slices.Index(cmds[at].Expands, true); e >= 0 {
			words = words[:e]
		}
		if n == 0 {
			common = slices.Clone(words)
			continue
		}
		k := 0
		for k < len(common) && k < len(words) && common[k] == words[k] {
			k++
		}
		common = common[:k]
	}
	if len(common) == 0 {
		return nil
	}
	wide := min(len(common), 1+len(strings.Fields(in.verb)))
	if wide == len(common) {
		return [][]string{common}
	}
	return [][]string{common[:wide], common}
}

// ruleStops is whether the rule refuses a call, read by the evaluator the
// hooks run and the matcher the spec has.
func ruleStops(r *spec.Rule, s *session, c *call) bool {
	if spec.RuleKind(r.Kind) == spec.ProtectPath {
		return c.edits() && slices.ContainsFunc(c.paths, r.Covers)
	}
	if c.command == "" {
		return false
	}
	sp := &spec.Compiled{Sources: []spec.Source{{Trust: spec.Trusted}}, Rules: []spec.DeclaredRule{{ID: r.ID, Rule: *r}}}
	view := verify.RulesAtCall(sp, verify.RuleCall{ToolName: shellTool, Command: c.command, Project: s.root, CWD: s.root},
		verify.Point{}, string(steer.EventPostToolUseFailure))
	return len(view.Hits) > 0
}

// preview counts the cluster's episodes that catches takes and the clean
// sessions that stops would have.
func preview(c *Cluster, ss []*session, catches func(*incident) bool, stops func(*session) bool) *Preview {
	pv := &Preview{}
	for _, in := range c.members {
		if len(in.about()) > 0 && catches(in) {
			pv.MatchedFailures++
		}
	}
	for _, s := range ss {
		if !s.clean() {
			continue
		}
		pv.CleanSessions++
		if stops(s) {
			pv.FalseBlocks++
		}
	}
	return pv
}

// slug is an id of a spec's form: lower case, digits and dashes, at most
// spec.MaxIDBytes. It is of the plain words alone: a path in it would be one no
// redaction knows, its slashes gone.
func slug(head string, words []string) string {
	words = slices.DeleteFunc(slices.Clone(words), func(w string) bool { return strings.ContainsAny(w, `/\~@`) })
	b := []byte(head)
	for _, r := range strings.ToLower(strings.Join(words, "-")) {
		ok := r >= 'a' && r <= 'z' || r >= '0' && r <= '9'
		switch {
		case ok && len(b) == len(head):
			b = append(b, '-', byte(r))
		case ok:
			b = append(b, byte(r))
		case b[len(b)-1] != '-' && len(b) > len(head):
			b = append(b, '-')
		}
	}
	return strings.TrimRight(string(b[:min(len(b), spec.MaxIDBytes)]), "-")
}
