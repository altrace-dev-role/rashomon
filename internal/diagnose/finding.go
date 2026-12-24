package diagnose

import (
	"slices"
	"time"
)

// Finding is a cluster in the shape an external review tool reads, so that a
// report needs no translation on the way in. A review tool compiles one only
// where it names a real pull request and fix, and skips the rest: PR, Commit
// and Fix are what the session's own output showed, and empty where it showed
// none.
type Finding struct {
	ID      string   `json:"id" scrub:"-"`
	Title   string   `json:"title"`
	Clause  string   `json:"clause"`
	PR      int      `json:"pr"`
	Commit  string   `json:"commit" scrub:"-"`
	Fix     string   `json:"fix" scrub:"-"`
	Message string   `json:"message"`
	Paths   []string `json:"paths"`
	Check   Check    `json:"check"`
}

// Check is the check that failed.
type Check struct {
	Name       string    `json:"name"`
	Conclusion string    `json:"conclusion"`
	HeadSHA    string    `json:"head_sha" scrub:"-"`
	Log        string    `json:"log"`
	At         time.Time `json:"at"`
}

// findingOf is the cluster's finding, false for one no rule or lesson can be
// compiled from: a broken environment and a note that did not arrive are fixed
// elsewhere.
func findingOf(c *Cluster, p project) (Finding, bool) {
	if c.Bucket == DevexEnv || c.Bucket == ContinuityDelivery {
		return Finding{}, false
	}
	// The incident a commit followed is the one with evidence of its fix.
	in := c.members[0]
	fix, before := in.shippedBy(p.repo)
	for _, i := range c.members[1:] {
		f, b := i.shippedBy(p.repo)
		if f.sha != "" && (fix.sha == "" || fix.pr == 0 && f.pr > 0) {
			in, fix, before = i, f, b
		}
	}
	f := Finding{ID: c.ID, Title: c.Title, Clause: clauseOf(c), PR: fix.pr, Commit: before.sha, Fix: fix.sha,
		Message: line(c.Reason, 300), Paths: []string{}, Check: Check{Name: in.act(), Conclusion: "failure", HeadSHA: before.sha,
			Log: line(in.template, 600), At: in.at.UTC()}}
	if f.Check.Log == "" {
		f.Check.Log = c.Title
	}
	for _, p := range append(slices.Clone(in.edited), in.paths...) {
		if !slices.Contains(f.Paths, p) {
			f.Paths = append(f.Paths, p)
		}
	}
	return f, true
}

// shippedBy is the first commit the session made after the incident and the
// last before it, the fix's pull request kept only where it is this
// repository's.
func (in *incident) shippedBy(repo string) (fix, before commit) {
	for _, c := range in.s.shipped {
		if c.step < in.step {
			before = c
			continue
		}
		if c.in != repo {
			c.pr = 0
		}
		return c, before
	}
	return commit{}, before
}

// clauseOf is the one sentence a rule compiled from the cluster would say.
func clauseOf(c *Cluster) string {
	switch {
	case c.Lesson != "":
		return c.Lesson
	case c.Gate != nil:
		return line("Run `"+join(c.Gate.Argv)+"` with its exit status showing before you say the work is done.", 300)
	case c.Rule != nil && c.Rule.Command != nil:
		return line("Ask before running `"+join(c.Rule.Command.Argv)+"`.", 300)
	case c.Rule != nil:
		return line("Ask before changing "+join(c.Rule.Paths)+".", 300)
	case c.Bucket == GraphIndex:
		return "Look up what depends on a symbol before changing it."
	}
	return line(c.Title+".", 300)
}
