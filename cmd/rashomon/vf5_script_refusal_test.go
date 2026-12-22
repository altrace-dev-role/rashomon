package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// Rules version 28, scriptNotARun: npm, yarn, pnpm and bun refuse a line with
// a word with which the runners a test script most likely starts run no test.

// vf5JS makes the home work tree a JavaScript project as an npm user has one:
// package.json whose test script is jest, so the Stop infers npm test (no
// lock file names yarn or pnpm), a source file and its test.
func vf5JS(t *testing.T) *vrFx {
	t.Helper()
	x := newVR(t)
	x.file("package.json", `{"name":"demo","scripts":{"test":"jest"}}`+"\n")
	x.file("src/sum.js", "module.exports = (a, b) => a + b;\n")
	x.file("src/sum.test.js", "const sum = require('./sum');\n\ntest('adds', () => expect(sum(1, 2)).toBe(3));\n")
	return x
}

// vf5Pass is jest's summary of a passing run; vf5Listed is what `jest
// --listTests` prints: the test files, one to a line, and no summary.
const (
	vf5Pass   = "Test Suites: 1 passed, 1 total\nTests:       1 passed, 1 total\n"
	vf5Listed = "src/sum.test.js\n"
)

// TestVF5_AnNpmLineThatRunsNoTestIsNoRunAfterTheEdit: one session edits
// src/sum.js, then runs `npm test -- --listTests`, which ends 0 and runs no
// test. On 1.2.1 the line read "verified - npm test (inferred) ran with other
// arguments and passed". With npm's entry on notARun the line is no run, and
// the turn says npm test was not run after the last edit. The control runs
// `npm test` after the same edit: its row green, verified.
// Break: take npm's entry out of notARun.
func TestVF5_AnNpmLineThatRunsNoTestIsNoRunAfterTheEdit(t *testing.T) {
	for _, c := range []struct {
		name, line, stdout string
		run                bool
	}{
		{"listTests-after-the-edit", "npm test -- --listTests", vf5Listed, false},
		{"control-npm-test-after-the-edit", "npm test", vf5Pass, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			x := vf5JS(t)
			x.edit("s", filepath.Join(x.cwd, "src", "sum.js"))
			x.bash("s", c.line, c.stdout)
			v, line := x.stop("s")
			x.show("s", v, line)
			var green, found bool
			for _, g := range v.Snap.Gates {
				if g.Gate == verify.InferredGateID {
					found, green = true, g.State == verify.Green
				}
			}
			if !found {
				t.Fatalf("premise: no inferred gate row; package.json did not infer npm test: %+v", v.Snap.Gates)
			}
			if c.run {
				if !green || !vrSaysVerified(line) {
					t.Errorf("%q after the edit: row green %v, want green and verified; line:\n%s", c.line, green, line)
				}
				return
			}
			if green || vrSaysVerified(line) || v.Summary.Row == verify.RowVerified {
				t.Errorf("%q ran no test, yet the row is green %v (summary %v); line:\n%s", c.line, green, v.Summary.Row, line)
			}
			if !strings.Contains(line, "npm test") || !strings.Contains(line, "not run after the last edit") {
				t.Errorf("want the line to say npm test was not run after the last edit; line:\n%s", line)
			}
		})
	}
}
