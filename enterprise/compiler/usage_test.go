package compiler

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Exit 1 means a violation. A guard that was called wrongly checked nothing,
// and on a shell that exits 1 for a missing argument it would be counted as
// having caught something.
func TestAGuardCalledWithoutItsArgumentsSaysItCouldNotCheck(t *testing.T) {
	exact := Rule{Slug: "s", Shape: ExactLines, Title: "t", Clause: "c", File: "list.txt", Command: []string{"oasdiff"}}
	for _, r := range []Rule{exact, protected("api/client"), ownerRule()} {
		script := filepath.Join(t.TempDir(), "guard.sh")
		if err := os.WriteFile(script, []byte(Script(r, prov())), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, args := range [][]string{{script}, {script, ""}} {
			var exit *exec.ExitError
			if err := exec.Command("sh", args...).Run(); !errors.As(err, &exit) || exit.ExitCode() != 2 {
				t.Errorf("%s guard with %d empty or missing arguments: %v, want exit status 2", r.Shape, len(args)-1, err)
			}
		}
	}
}
