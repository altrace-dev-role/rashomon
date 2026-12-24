package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/hookio"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// TestPRGate_CommitBoundaryCall pins which calls are a commit: git's own
// options are passed over, a dry run and -n are none, and a line that also
// pushes or opens a pull request is read as that. The first look sees each
// and allocates nothing.
func TestPRGate_CommitBoundaryCall(t *testing.T) {
	const heredoc = "git commit -m \"$(cat <<'EOF'\nfix: the sum\nEOF\n)\""
	const none, commit, push, pr = "", verify.PointCommit, verify.PointPush, verify.PointPR
	for _, c := range []struct{ name, line, want string }{
		{"commit", "git add . && git commit -m 'fix the sum'", commit},
		{"commit alone", "git commit", commit},
		{"git's own options", "git -C sub -c user.name=x --no-pager commit -am wip", commit},
		{"amend", "git commit --amend --no-edit", commit},
		{"a heredoc message", heredoc, commit},
		{"a dry run", "git commit --dry-run", none},
		{"-n (--no-verify)", "git commit -n -m wip", commit},
		{"another verb", "git commit-graph write", none},
		{"a log of commits", "git log commit", none},
		{"a search for the words", `grep "git commit" notes`, none},
		{"commit, then push", "git commit -m wip && git push", push},
		{"a heredoc message, then push", heredoc + " && git push", push},
		{"commit, then a pull request", "git commit -m wip && gh pr create --fill", pr},
	} {
		t.Run(c.name, func(t *testing.T) {
			input := map[string]any{"command": c.line}
			in, _ := json.Marshal(input)
			b, is := boundaryCall("Bash", in, t.TempDir())
			got := none
			if is {
				got = b.PointKind()
			}
			if got != c.want {
				t.Errorf("read as %q, want %q", got, c.want)
			}
			p, err := hookio.IntakeBytes(benchJSON(t, map[string]any{"tool_name": "Bash", "tool_input": input}))
			if err != nil {
				t.Fatal(err)
			}
			if c.want != none && !atBoundary(p) {
				t.Error("the first look passed over a boundary")
			}
			if n := testing.AllocsPerRun(20, func() { atBoundary(p) }); n != 0 {
				t.Errorf("the first look made %v allocations, want none", n)
			}
		})
	}
	words := []string{"git", "-C", "sub", "commit", "-m", "x"}
	if n := testing.AllocsPerRun(20, func() { gitCommit(words) }); n != 0 {
		t.Errorf("gitCommit made %v allocations, want none", n)
	}
}

// TestPRGate_CommitIsTold: the hook before a commit says which check still
// fails, with no decision on the call, and says nothing once it passed.
func TestPRGate_CommitIsTold(t *testing.T) {
	for _, exit := range []string{"1", "0"} {
		s := prSession(t, store.RecordScopeV4)
		s.ran("t1", prCheck, exit)
		n, raw := s.fire("PreToolUse", "t2", "Bash", map[string]any{"command": "git commit -m 'fix the sum'"}, "")
		if told := strings.Contains(n.Specific.Context, "before this commit: "); told != (exit == "1") || !told && raw != "" ||
			strings.Contains(raw, "permissionDecision") {
			t.Errorf("after exit %s the commit's hook printed %q", exit, raw)
		}
	}
}
