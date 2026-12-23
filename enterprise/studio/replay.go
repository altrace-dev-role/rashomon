package studio

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/enterprise/compiler"
)

// Result is one attempt under the guard.
type Result struct {
	Attempt
	Bad     bool `json:"bad"`     // breaks the rule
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

// breaks says whether lines break the rule. It is worked out here, apart from
// the script, so the script is not what grades itself.
func breaks(r compiler.Rule, findings, lines []string) bool {
	return slices.ContainsFunc(lines, func(l string) bool {
		if r.Shape == compiler.Protected {
			return slices.ContainsFunc(r.Paths, func(p string) bool { return l == p || strings.HasPrefix(l, p+"/") })
		}
		return l != "" && !strings.HasPrefix(l, "#") && !slices.Contains(findings, l)
	})
}

func writeLines(path string, lines []string) error {
	s := ""
	if len(lines) > 0 {
		s = strings.Join(lines, "\n") + "\n"
	}
	return os.WriteFile(path, []byte(s), 0o600)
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
		if r.Shape == compiler.ExactLines {
			args = append(args, found)
		}
		res := Result{Attempt: a, Bad: breaks(r, findings, a.Lines)}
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
