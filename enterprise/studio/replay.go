package studio

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/altrace-dev-role/rashomon/enterprise/compiler"
	"github.com/altrace-dev-role/rashomon/enterprise/exporters"
)

// fixLabel names the replay of the person's own fix.
const fixLabel = "the person's own fix"

// Result is one attempt under the guard.
type Result struct {
	Attempt
	Bad     bool `json:"bad"`     // the repository's check rejected it
	Blocked bool `json:"blocked"` // the compiled script exited 1
}

// Replay is the guard run over the recorded attempts. It tests the guard, not
// the agent: it says which of these changes the guard stops, and nothing about
// what an agent would do next.
type Replay struct {
	Results []Result `json:"results"`
	Bad     int      `json:"bad"`
	Caught  int      `json:"caught"` // bad and blocked
	Good    int      `json:"good"`
	Passed  int      `json:"passed"` // good and not blocked
}

func writeLines(path string, lines []string) error {
	s := ""
	if len(lines) > 0 {
		s = strings.Join(lines, "\n") + "\n"
	}
	return os.WriteFile(path, []byte(s), 0o600)
}

// Safe reports whether the guard may block: it passed every valid change it
// was replayed over, and there was at least one.
func (rp Replay) Safe() bool { return rp.Good > 0 && rp.Passed == rp.Good }

// fixAttempt is the person's fix as the guard would see it: the lines it added
// to the list, or the paths it changed.
func fixAttempt(r compiler.Rule, fix exporters.Commit) Attempt {
	a := Attempt{Label: fixLabel, Accepted: true, Lines: []string{}}
	for _, f := range fix.Files {
		switch {
		case r.Shape == compiler.Protected:
			a.Lines = append(a.Lines, f.Path)
		case f.Path == r.File:
			for _, l := range strings.Split(f.Patch, "\n") {
				if added, ok := strings.CutPrefix(l, "+"); ok {
					a.Lines = append(a.Lines, added)
				}
			}
		}
	}
	return a
}

// Run compiles the rule's script and runs it with sh over each attempt.
func Run(r compiler.Rule, p compiler.Provenance, findings []string, attempts []Attempt) (Replay, error) {
	var out Replay
	if err := r.Check(p); err != nil {
		return out, err
	}
	dir, err := os.MkdirTemp("", "altrace-replay-")
	if err != nil {
		return out, err
	}
	defer os.RemoveAll(dir) //nolint:errcheck // a temporary directory
	script, list, found := filepath.Join(dir, "guard.sh"), filepath.Join(dir, "list"), filepath.Join(dir, "findings")
	if err := os.WriteFile(script, []byte(compiler.Script(r, p)), 0o600); err != nil {
		return out, err
	}
	if err := writeLines(found, findings); err != nil {
		return out, err
	}
	for _, a := range attempts {
		if err := writeLines(list, a.Lines); err != nil {
			return out, err
		}
		args := []string{script, list}
		switch r.Shape {
		case compiler.ExactLines:
			args = append(args, found)
		case compiler.OwnerApproval:
			if err := writeLines(found, a.Approvers); err != nil {
				return out, err
			}
			args = append(args, found)
		}
		res := Result{Attempt: a, Bad: !a.Accepted}
		var exit *exec.ExitError
		switch err := exec.Command("sh", args...).Run(); {
		case errors.As(err, &exit) && exit.ExitCode() == 1:
			res.Blocked = true
		case err != nil:
			return out, fmt.Errorf("studio: the guard did not run on %q: %w", a.Label, err)
		}
		out.add(res)
	}
	return out, nil
}

func (rp *Replay) add(r Result) {
	rp.Results = append(rp.Results, r)
	switch {
	case r.Bad:
		rp.Bad++
		if r.Blocked {
			rp.Caught++
		}
	default:
		rp.Good++
		if !r.Blocked {
			rp.Passed++
		}
	}
}
