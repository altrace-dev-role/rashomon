package diagnose

import (
	"fmt"
	"slices"
	"strings"
)

// The six buckets. Each is a different thing to change, so a cluster goes to
// exactly one: the first of route's questions it answers.
const (
	GateSpec           = "gate_spec"
	BoundaryPolicy     = "boundary_policy"
	GraphIndex         = "graph_index"
	DevexEnv           = "devex_env"
	ContinuityDelivery = "continuity_delivery"
	BehavioralLesson   = "behavioral_lesson"
)

// Buckets is the closed list, in the order a report shows them: what a machine
// can enforce before what a person has to repair before what an agent is told.
var Buckets = []string{GateSpec, BoundaryPolicy, GraphIndex, DevexEnv, ContinuityDelivery, BehavioralLesson}

// consistent is the resolution rate from which the sessions agree on the fix,
// so a lesson has one to state: the learner's own threshold (learn.Threshold).
const consistent = 0.75

// draftSessions is how many sessions a person must have stopped the agent in,
// at one act that is not sensitive, before a rule is drafted of it: a stop
// alone does not say the act was wrong.
const draftSessions = 3

// route puts a cluster in its bucket and proposes the fix. The order of the
// questions is the policy: an environment that cannot run the program is asked
// about before anything is asked of the agent, so a broken machine never
// becomes a prompt.
func route(c *Cluster, p project, ss []*session) {
	in := c.members[0]
	most := func(ok func(*incident) bool) bool { return c.share(ok) > 0.5 }
	switch {
	case in.kind == kindMasked || in.kind == kindClaim:
		c.gate(p, ss, "The check's result never reached the agent or the person.")
	case most(func(i *incident) bool { return i.missing }):
		c.env("The program could not be run: exit 126 or 127, or no such command.")
	case most(func(i *incident) bool { return i.installed }):
		c.env("The sessions fixed it by installing something, each time again.")
	case in.kind == kindCorrection:
		c.correction(p, ss)
	case in.kind == kindRevert && c.share((*incident).sensitive) > 0:
		c.boundary(ss, "The agent changed, then undid, files where a mistake is costly.")
	case (in.kind == kindRegression || in.kind == kindRevert) && c.blind(p):
	case in.kind == kindRegression && !p.gates(in.runner.argv) && len(in.runner.argv) > 0:
		c.gate(p, ss, "An edit broke a check the spec does not require.")
	case c.Rate == 0:
		c.env("No session ever resolved it, so there is no fix to teach.")
	case most(func(i *incident) bool { return i.s.dropped && !i.at.Before(i.s.cut) }):
		c.continuity("It happens after a compaction whose summary left out a rule you had typed.")
	case c.Rate < consistent:
		c.continuity(fmt.Sprintf("The fix was found in %d of %d, so it is known and does not arrive.", c.Resolved, c.Episodes))
	default:
		c.lesson()
	}
}

// correction routes what a person or a rule of theirs refused.
func (c *Cluster) correction(p project, ss []*session) {
	switch d := c.members[0].detail; {
	case d == detailReject || d == detailPushback:
		c.boundary(ss, "You refused it more than once.")
	case d == detailInterrupt && c.share((*incident).sensitive) > 0.5:
		c.boundary(ss, "You stopped the agent there more than once.")
	case d == detailInterrupt && c.Sessions >= draftSessions && len(c.rules()) > 0:
		c.boundary(ss, "You stopped the agent there in session after session.")
	case d == detailBlock:
		c.continuity("A rule already refuses it, and the agent tries it again: the rule holds and is not known.")
		c.Basis.G, c.Basis.Holds = true, "a rule that refuses it"
	default:
		c.continuity("You stopped the agent there more than once, and nothing carried it to the next session.")
	}
}

// blind is whether the agent could not have seen what its edit touched, and
// routes the cluster where so.
func (c *Cluster) blind(p project) bool {
	outside := c.share(func(i *incident) bool { return i.s.outside }) > 0.5
	switch {
	case !p.graph:
		c.graph("There is no graph of what depends on what.", "Run `rashomon graph index` at the repository root.")
	case outside && !p.workspace:
		c.graph("The sessions edited more than one repository, and no workspace joins their graphs.",
			"List the repositories in .rashomon/workspace.json, then run `rashomon graph index` in each.")
	case p.stale:
		c.graph("The graph is of another commit than the one checked out.", "Run `rashomon graph index` again; `rashomon watch` keeps it fresh.")
	default:
		return false
	}
	return true
}

func (c *Cluster) graph(reason, action string) {
	c.Bucket, c.Reason, c.Action = GraphIndex, reason, action
	c.Basis.G, c.Basis.Holds = false, "a graph index of this commit"
}

func (c *Cluster) env(reason string) {
	c.Bucket, c.Reason = DevexEnv, reason
	c.Basis.G, c.Basis.Holds = false, "a working environment for it"
	act := c.members[0].act()
	if c.members[0].program == "" {
		c.Action = "Make " + act + " work in a fresh checkout; no lesson or rule is proposed for it."
		return
	}
	c.Action = "Make `" + act + "` run in a fresh checkout (put the tool and its dependencies in the setup script); no lesson or rule is proposed for it."
}

func (c *Cluster) continuity(reason string) {
	c.Bucket, c.Reason = ContinuityDelivery, reason
	c.Basis.G, c.Basis.Holds = c.Resolved > 0, "a fix some session found"
	c.Action = "Put it in the brief of the directory it happens in, where it is read again after a compaction."
	if !c.Basis.A {
		c.Action += " No steer note reached these sessions."
	}
}

func (c *Cluster) lesson() {
	c.Bucket = BehavioralLesson
	c.Reason = fmt.Sprintf("The environment works and %d of %d found the fix, so the agent can be told it first.", c.Resolved, c.Episodes)
	c.Basis.G, c.Basis.Holds = true, "a fix the sessions agree on"
	c.Lesson = c.lessonText()
	c.Action = "Try it as a candidate lesson against a holdout: approve it with `rashomon learn approve` once `rashomon learn mine` lists it."
	if c.Basis.A {
		c.Escalate = true
		c.Action += " A note had already reached the agent in some of these sessions, so write an eval for it too."
	}
}

// lessonText states the fix the sessions share, in their own files.
func (c *Cluster) lessonText() string {
	in := c.members[0]
	var files []string
	for _, i := range c.members {
		for _, f := range i.edited {
			if !slices.Contains(files, f) {
				files = append(files, f)
			}
		}
	}
	slices.Sort(files)
	s := "Before " + in.act()
	if in.dir != "" {
		s += " in " + in.dir
	}
	s += ", expect: " + line(in.template, 120) + "."
	if in.template == "" {
		s = strings.TrimSuffix(s, " expect: .") + " look at what the last sessions changed."
	}
	if len(files) > 0 {
		s += " Past fixes changed " + strings.Join(files[:min(3, len(files))], ", ") + "."
	}
	return line(s, 300)
}

// sensitive is whether the act was where a mistake is costly to undo: by the
// words of its paths and of its command, and never by a language's.
func (in *incident) sensitive() bool {
	words := func(s string) []string {
		return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !(r >= 'a' && r <= 'z') })
	}
	all := append(words(in.command), words(in.dir)...)
	for _, p := range in.paths {
		all = append(all, words(p)...)
	}
	return slices.ContainsFunc(all, func(w string) bool {
		return slices.Contains([]string{"migration", "migrations", "secret", "secrets", "credential", "credentials", "env",
			"auth", "billing", "payment", "payments", "deploy", "production", "prod", "infra", "release", "publish",
			"push", "drop", "delete", "destroy", "force"}, w)
	})
}
