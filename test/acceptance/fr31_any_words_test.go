package acceptance

// FR31: a visible failing summary clears a pass, whatever words ran the
// tests, and a line that only shows text runs none (rules version 31).

import (
	"encoding/json"
	"strings"
	"testing"
)

const (
	fr31PytestFail = "FAILED test_a.py::test_a - assert 5 == 4\n========================= 1 failed, 2 passed in 0.02s =========================\n"
	fr31PytestPass = "============================== 3 passed in 0.02s ==============================\n"
	fr31JestFail   = "FAIL ./a.test.js\nTests:       1 failed, 2 passed, 3 total\nTime:        0.4 s\n"
	fr31JestPass   = "PASS ./a.test.js\nTests:       3 passed, 3 total\nTime:        0.4 s\n"
	fr31VitestFail = " Test Files  1 failed (1)\n      Tests  1 failed | 2 passed (3)\n"
	fr31VitestPass = " Test Files  1 passed (1)\n      Tests  3 passed (3)\n"
)

// fr31Project is one project the table runs in: its files, the plain command
// that passes, and the output of it and of a failing run.
type fr31Project struct {
	files        map[string]string
	plain        string
	passed, fail string
}

var fr31Projects = map[string]fr31Project{
	"go":     {map[string]string{"go.mod": "module m\n"}, "go test ./...", wr1GoPass, wr1GoFail},
	"pytest": {map[string]string{"pytest.ini": "[pytest]\n", "test_a.py": "def test_a(): pass\n"}, "pytest", fr31PytestPass, fr31PytestFail},
	"npm": {map[string]string{"package.json": `{"name":"m","scripts":{"test":"jest"}}`, "package-lock.json": "{}"},
		"npm test", fr31JestPass, fr31JestFail},
	"pnpm": {map[string]string{"package.json": `{"name":"m","scripts":{"test":"vitest run"}}`, "pnpm-lock.yaml": ""},
		"pnpm test", fr31VitestPass, fr31VitestFail},
}

// TestFR31_AFailingSummaryInAnyWordsClearsThePass: an edit, the project's
// plain test command passing, then one more call. A failing summary in words
// no list reads makes a runner's gate red and a delegate's not verified; a
// line that only shows an old log, and a pass in unread words, change
// nothing. Break: never read the call, bind it to no gate, or read a line that
// only shows text.
func TestFR31_AFailingSummaryInAnyWordsClearsThePass(t *testing.T) {
	const (
		red      = " failed in another command (call "
		doubt    = " not verified: a later test run failed (call "
		verified = "verified - "
	)
	for _, c := range []struct {
		project, name, command string
		pass                   bool   // the call's output is a passing run's
		want                   string // "" is the plain command's line, unchanged
	}{
		{"go", "env", "env CI=1 go test ./...", false, red},
		{"go", "env, piped", "env CI=1 go test ./... 2>&1 | tail -20", false, red},
		{"go", "docker", "docker compose exec -T app go test ./...", false, red},
		{"go", "ssh", "ssh box 'cd app && go test ./...'", false, red},
		{"go", "a hook of git commit", "git commit -m 'fix the sum'", false, red},
		{"go", "a program of the user's", "check-all", false, red},
		{"go", "a loop", "for i in 1 2; do go test ./...; done", false, red},
		{"go", "find -exec", "find . -maxdepth 0 -exec go test ./... ';'", false, red},
		{"go", "a substitution", "echo \"$(go test ./...)\"", false, red},
		{"go", "a gh extension", "gh act-run test", false, red},
		{"pytest", "env", "env CI=1 pytest -q", false, red},
		{"npm", "env", "env CI=1 npm test", false, doubt},
		{"npm", "a script", "bash scripts/test.sh", false, doubt},
		{"npm", "docker", "docker compose exec -T web npm test", false, doubt},
		{"pnpm", "env", "env CI=1 pnpm test", false, doubt},

		{"go", "cat", "cat old.log", false, ""},
		{"go", "tail", "tail -40 old.log", false, ""},
		{"go", "grep, sorted", "grep -n FAIL old.log | sort | uniq -c", false, ""},
		{"go", "git show", "git show HEAD:old.log", false, ""},
		{"go", "git -C", "git -C . --no-pager log -p -1", false, ""},
		{"go", "gh run view", "gh run view 7 --log-failed", false, ""},
		{"go", "sed", "sed -n '1,40p' old.log", false, ""},
		{"go", "awk", "awk '/FAIL/ {print $2}' old.log", false, ""},
		{"go", "jq", "jq -r .output old.json", false, ""},
		{"npm", "cat", "cat old.log", false, ""},
		{"npm", "docker logs", "docker logs web | tail -30", false, ""},
		{"go", "a pass in unread words", "env CI=1 go test ./...", true, ""},
		{"npm", "a pass in unread words", "env CI=1 npm test", true, ""},
	} {
		// No t.Parallel(): 28 concurrent subtests, each running the binary for
		// every hook, starved the 3-core macOS runner of the REC-34 job past
		// gateOutputBudget (50ms), and the hook then left the output unread.
		t.Run(c.project+", "+c.name, func(t *testing.T) {
			p := fr31Projects[c.project]
			e := newSteerEnv(t)
			out := p.fail
			if c.pass {
				out = p.passed
			}
			line, raw := e.wr1Session(gi1Project(t, p.files), "sess-fr31", wr1Call{command: p.plain, stdout: p.passed},
				wr1Call{command: c.command, stdout: out})
			gb1Columns(t, line)
			// The runs the report counts: the plain one, and the failing one
			// by its output.
			runs := wr1Runs{1, 1, 0, 0}
			if c.want == "" {
				if !strings.Contains(line, verified) || strings.Contains(line, red) || strings.Contains(line, doubt) {
					t.Errorf("Stop line %q, want the plain command's pass to stand", line)
				}
			} else {
				runs = wr1Runs{2, 1, 1, 1}
				if !strings.Contains(line, c.want) || strings.Contains(line, verified) {
					t.Errorf("Stop line %q, want %q and no %q", line, c.want, verified)
				}
			}
			var got wr1Runs
			if err := json.Unmarshal([]byte(raw), &got); err != nil {
				t.Fatalf("test_runs %s: %v", raw, err)
			}
			if got != runs {
				t.Errorf("test_runs %+v, want %+v", got, runs)
			}
		})
	}
}

// TestFR31_APassInUnreadWordsClearsNoFailure: after a red, a pass in words no
// list reads leaves the red, and one plain run clears it. The same for a
// delegate's gate in doubt.
func TestFR31_APassInUnreadWordsClearsNoFailure(t *testing.T) {
	for project, other := range map[string]string{"go": "env CI=1 go test ./...", "npm": "env CI=1 npm test"} {
		p := fr31Projects[project]
		fail, pass := wr1Call{command: other, stdout: p.fail}, wr1Call{command: other, stdout: p.passed}
		plain := wr1Call{command: p.plain, stdout: p.passed}
		e := newSteerEnv(t)
		if line, _ := e.wr1Session(gi1Project(t, p.files), "sess-fr31b", plain, fail, pass); strings.Contains(line, "verified - ") {
			t.Errorf("%s: Stop line %q, want no pass from unread words", project, line)
		}
		e = newSteerEnv(t)
		if line, _ := e.wr1Session(gi1Project(t, p.files), "sess-fr31c", plain, fail, plain); !strings.Contains(line, "verified - ") {
			t.Errorf("%s: Stop line %q, want the plain run to clear the failure", project, line)
		}
	}
}
