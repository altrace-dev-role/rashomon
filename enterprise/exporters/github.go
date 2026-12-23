package exporters

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/enterprise/source"
)

// Bundle is one pull request as exported.
type Bundle struct {
	Repo     string    `json:"repo"` // host/owner/name
	PR       int       `json:"pr"`
	Title    string    `json:"title"`
	Comments []Comment `json:"comments"`
	Checks   []Check   `json:"checks"`
	Commits  []Commit  `json:"commits"`
}

// Comment is one review comment on a file.
type Comment struct {
	ID          string    `json:"id"`
	Association string    `json:"association"` // the author's relation to the repository
	Body        string    `json:"body"`
	Path        string    `json:"path"`
	At          time.Time `json:"at"`
}

// Check is one finished CI check.
type Check struct {
	Name            string    `json:"name"`
	Conclusion      string    `json:"conclusion"`
	RerunConclusion string    `json:"rerun_conclusion,omitempty"`
	HeadSHA         string    `json:"head_sha"`
	Log             string    `json:"log"`
	At              time.Time `json:"at"`
}

// Commit is one commit of the pull request.
type Commit struct {
	SHA     string    `json:"sha"`
	Agent   bool      `json:"agent"` // written by a coding agent
	Message string    `json:"message"`
	At      time.Time `json:"at"`
	Files   []File    `json:"files"`
}

// File is one changed file and its diff.
type File struct {
	Path  string `json:"path"`
	Patch string `json:"patch"`
}

// Correction is a commit that did not stand and the person's commit that put
// it right. Failed.Agent says whether that commit carried an agent's mark.
type Correction struct {
	Repo    string    `json:"repo"`
	PR      int       `json:"pr"`
	Title   string    `json:"title"`
	Check   Check     `json:"check"`
	Failed  *Commit   `json:"failed"`
	Fix     Commit    `json:"fix"`
	Reviews []Comment `json:"reviews"`
}

// trusted says whether the comment's author may speak for the repository. A
// comment from anyone else can be written to be picked up as an instruction,
// so it never counts as a reviewer's.
func trusted(c Comment) bool {
	return slices.Contains([]string{"OWNER", "MEMBER", "COLLABORATOR"}, c.Association)
}

func paths(c Commit) []string {
	var out []string
	for _, f := range c.Files {
		if source.RepoPath(f.Path) {
			out = append(out, f.Path)
		}
	}
	return out
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func clip(s string, max int) string {
	if len(s) > max {
		s = strings.ToValidUTF8(s[len(s)-max:], "")
	}
	return s
}

// passed says whether the check of that name succeeded on the commit.
func passed(checks []Check, name, sha string) bool {
	return slices.ContainsFunc(checks, func(k Check) bool {
		return k.Name == name && k.HeadSHA == sha && k.Conclusion == "success"
	})
}

// pair finds the commit k failed on and the first commit by a person after it
// that can be called its fix. Where the failed commit carries an agent's mark,
// a person following it is enough. Where it carries none, a later commit may be
// about anything, so it is the fix only if the same check passed on it. why is
// "" when the two were found.
func pair(b Bundle, k Check) (failed *Commit, fix Commit, why string) {
	for _, m := range b.Commits {
		if m.SHA == k.HeadSHA {
			failed = &m
		}
	}
	if failed == nil {
		return nil, fix, "its commit is not one of the pull request's"
	}
	for _, m := range b.Commits {
		if !m.Agent && m.At.After(k.At) && (failed.Agent || passed(b.Checks, k.Name, m.SHA)) {
			return failed, m, ""
		}
	}
	if failed.Agent {
		return nil, fix, "no commit by a person follows the agent's"
	}
	return nil, fix, "no agent mark, and no later commit by a person passed it"
}

// Corrections pairs each real failed check with the commit it ran on and the
// person's commit that fixed it.
func Corrections(b Bundle) ([]Correction, []Skipped) {
	var out []Correction
	var skipped []Skipped
	for _, k := range b.Checks {
		if why := noise(k); why != "" {
			if why != "passed" {
				skipped = append(skipped, Skipped{What: k.Name, Why: why})
			}
			continue
		}
		failed, fix, why := pair(b, k)
		if why != "" {
			skipped = append(skipped, Skipped{What: k.Name, Why: why})
			continue
		}
		c := Correction{Repo: b.Repo, PR: b.PR, Title: b.Title, Check: k, Failed: failed, Fix: fix}
		for _, r := range b.Comments {
			if trusted(r) && slices.Contains(paths(c.Fix), r.Path) {
				c.Reviews = append(c.Reviews, r)
			}
		}
		out = append(out, c)
	}
	return out, skipped
}

// Records is what the pull request adds to the team's history: each trusted
// review comment, and for each correction the failure and the fix.
func Records(b Bundle) ([]source.Record, []Skipped) {
	corrections, skipped := Corrections(b)
	var out []source.Record
	for _, r := range b.Comments {
		id := fmt.Sprintf("pr-%d#%s", b.PR, r.ID)
		if !trusted(r) {
			skipped = append(skipped, Skipped{What: "comment " + r.ID, Why: "the author does not speak for the repository"})
			continue
		}
		out = append(out, source.Record{V: 1, Source: source.Review, ID: id, At: stamp(r.At), Paths: []string{r.Path},
			Text: clip(r.Body, 4<<10), AuthorRole: "reviewer"})
	}
	for _, c := range corrections {
		fix := source.Record{V: 1, Source: source.Git, ID: c.Fix.SHA, At: stamp(c.Fix.At), Commit: c.Fix.SHA,
			Paths: paths(c.Fix), Text: clip(c.Fix.Message, 2<<10)}
		failed := source.Record{V: 1, Source: source.Ticket, ID: fmt.Sprintf("pr-%d#check-%s", c.PR, c.Check.Name),
			At: stamp(c.Check.At), Commit: c.Check.HeadSHA, Paths: paths(c.Fix), Text: clip(c.Check.Log, 4<<10), Links: []string{c.Fix.SHA}}
		out = append(out, fix, failed)
	}
	return out, skipped
}

// Export writes the records under base, adding to skipped what the reader
// would refuse.
func Export(base, project string, records []source.Record, skipped []Skipped) ([]string, []Skipped) {
	var written []string
	for _, r := range records {
		name, err := source.Write(base, project, r)
		if err != nil {
			skipped = append(skipped, Skipped{What: r.Source + " " + r.ID, Why: err.Error()})
			continue
		}
		written = append(written, name)
	}
	return written, skipped
}
