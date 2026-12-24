package diagnose

import (
	"slices"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/spec"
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

	// Bucket, Gate, Rule and Preview are the cluster's own, so that a compiler
	// takes the draft as it was replayed and joins nothing to find it. A reader
	// of the fields above alone reads the report as before. A gate or rule that
	// redaction took a word out of is left off, as it is of a pack (gone): it
	// would match nothing. The cluster still shows it.
	Bucket  string     `json:"bucket,omitempty"`
	Gate    *spec.Gate `json:"gate,omitempty"`
	Rule    *spec.Rule `json:"rule,omitempty"`
	Preview *Preview   `json:"preview,omitempty"`
}

// attachDrafts gives each finding its cluster's bucket, draft and preview. It
// runs on a report already scrubbed, so what it copies is what may leave.
func attachDrafts(rep *Report) {
	of := make(map[string]*Cluster, len(rep.Clusters))
	for i := range rep.Clusters {
		of[rep.Clusters[i].ID] = &rep.Clusters[i]
	}
	for i := range rep.Findings {
		f := &rep.Findings[i]
		c := of[f.ID]
		if c == nil {
			continue
		}
		f.Bucket, f.Preview = c.Bucket, c.Preview
		if c.Gate != nil && !gone(c.Gate.Argv) {
			f.Gate = c.Gate
		}
		if c.Rule != nil && !gone(matched(c.Rule)) {
			f.Rule = c.Rule
		}
	}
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
