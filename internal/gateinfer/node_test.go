package gateinfer

import (
	"strings"
	"testing"
)

// TestVS3c_ACIStepNamesNodesOwnRunner: node --test in a workflow is the
// project's test command, and node running a script is none, so the manifest
// after it stands. Break: drop the row from the closed table.
func TestVS3c_ACIStepNamesNodesOwnRunner(t *testing.T) {
	const wf = ".github/workflows/ci.yml"
	step := func(line string) string { return "jobs:\n  t:\n    steps:\n      - run: " + line + "\n" }
	for _, c := range []struct{ line, argv, from string }{
		{"node --test test/", "node --test test/", wf},
		{"node server.js", "go test ./...", "go.mod"},
	} {
		got, ok := Infer(project(t, map[string]string{wf: step(c.line), "go.mod": goMod}))
		if !ok || strings.Join(got.Argv, " ") != c.argv || got.From != c.from {
			t.Errorf("%s: Infer = %q from %q (%v), want %q from %q", c.line, got.Argv, got.From, ok, c.argv, c.from)
		}
	}
}

// TestLANE1A_ACIStepNamesBunAndPest: the test commands of bun, Pest and
// Laravel in a workflow are the project's, word for word, and another command
// of the same program is none. Break: drop a row from the closed table.
func TestLANE1A_ACIStepNamesBunAndPest(t *testing.T) {
	const wf = ".github/workflows/ci.yml"
	for _, c := range []struct{ line, argv, from string }{
		{"bun test --coverage", "bun test --coverage", wf},
		{"bun run test", "bun run test", wf},
		{"pest --parallel", "pest --parallel", wf},
		{"vendor/bin/pest", "vendor/bin/pest", wf},
		{"php artisan test --compact", "php artisan test --compact", wf},
		{"bun install", "go test ./...", "go.mod"},
		{"php artisan migrate", "go test ./...", "go.mod"},
	} {
		got, ok := Infer(project(t, map[string]string{wf: "jobs:\n  t:\n    steps:\n      - run: " + c.line + "\n", "go.mod": goMod}))
		if !ok || strings.Join(got.Argv, " ") != c.argv || got.From != c.from {
			t.Errorf("%s: Infer = %q from %q (%v), want %q from %q", c.line, got.Argv, got.From, ok, c.argv, c.from)
		}
	}
}
