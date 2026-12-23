// Package compiler turns a correction a person approved into a check that
// holds without a model, and into the words that teach the agent the rule
// before it gets there.
package compiler

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/altrace-dev-role/rashomon/enterprise/gad"
)

// The rule shapes that can be checked from files alone.
const (
	// ExactLines: every entry of a list must be, whole, a line a command
	// prints. It is the shape of an allowlist of known findings.
	ExactLines = "exact_lines"
	// Protected: the agent does not edit these paths by hand.
	Protected = "protected"
	// OwnerApproval: an entry added to a file counts only with the approval
	// of one of its owners.
	OwnerApproval = "owner_approval"
)

// Rule is what the approver chose to enforce. Command is run in CI, so it
// comes from the approver's own configuration and never from the text of a
// pull request.
type Rule struct {
	Slug    string   `json:"slug"`
	Shape   string   `json:"shape"`
	Title   string   `json:"title"`
	Clause  string   `json:"clause"` // the rule in one sentence
	File    string   `json:"file,omitempty"`
	Command []string `json:"command,omitempty"`
	Paths   []string `json:"paths,omitempty"`
	// Sources are what generates the protected paths: a change to one of them
	// is how those paths are meant to change.
	Sources []string `json:"sources,omitempty"`
	// Approvers are the logins that may approve an entry in File. Like
	// Command, they come from the approver's configuration.
	Approvers []string `json:"approvers,omitempty"`
}

// Provenance is where the rule came from.
type Provenance struct {
	Repo     string `json:"repo"` // host/owner/name
	PR       int    `json:"pr"`
	Commit   string `json:"commit"` // the person's fix
	Reviewer string `json:"note"`   // what the reviewer wrote
	// What the rule rests on besides itself, kind by kind. A is empty when
	// there is no record of what the agent was given.
	A []gad.Exposure `json:"A,omitempty"`
	D []Check        `json:"D,omitempty"`
}

// Check is a result observed outside the agent, on the commit it was run on.
type Check struct {
	Name       string `json:"name"`
	Conclusion string `json:"conclusion"`
	Commit     string `json:"commit"`
}

// ErrRule is a rule the compiler will not write.
var ErrRule = errors.New("compiler: rule refused")

// Paths and names end up in shell, YAML and policy text. A file in a pull
// request can be named anything, so only this alphabet is let through, and
// everything written is quoted besides.
var (
	safePath = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`^[A-Za-z0-9_.][A-Za-z0-9_./-]*$`) })
	safeSlug = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`) })
	safeRepo = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+){2}$`) })
	safeSHA  = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`^[0-9a-f]{7,64}$`) })
)

func refuse(why string, v ...any) error {
	return fmt.Errorf("%w: "+why, append([]any{ErrRule}, v...)...)
}

func checkPath(p string) error {
	if !safePath().MatchString(p) || slices.Contains(strings.Split(p, "/"), "..") {
		return refuse("path %q", p)
	}
	return nil
}

func oneLine(s string) bool {
	return s != "" && len(s) <= 300 && !strings.ContainsFunc(s, unicode.IsControl)
}

// Check refuses a rule that cannot be written safely.
func (r Rule) Check(p Provenance) error {
	switch {
	case !safeSlug().MatchString(r.Slug):
		return refuse("slug %q", r.Slug)
	case !oneLine(r.Title) || !oneLine(r.Clause):
		return refuse("title and clause are one line each")
	case !safeRepo().MatchString(p.Repo) || p.PR <= 0 || !safeSHA().MatchString(p.Commit):
		return refuse("provenance")
	}
	switch r.Shape {
	case ExactLines:
		if len(r.Command) == 0 || !safePath().MatchString(r.Command[0]) {
			return refuse("an exact-lines rule names the command that prints the lines")
		}
		for _, a := range r.Command {
			if !oneLine(a) {
				return refuse("command argument %q", a)
			}
		}
		return checkPath(r.File)
	case Protected:
		if len(r.Paths) == 0 {
			return refuse("a protected rule names its paths")
		}
		for _, path := range slices.Concat(r.Paths, r.Sources) {
			if err := checkPath(path); err != nil {
				return err
			}
		}
		return nil
	case OwnerApproval:
		return r.checkOwners()
	}
	return refuse("shape %q", r.Shape)
}

// quote is s as one word of a POSIX shell.
func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
