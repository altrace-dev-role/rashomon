package compiler

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const approvals = "contracts/approved.txt"

func ownerRule() Rule {
	return Rule{Slug: "owner-approves", Shape: OwnerApproval, Title: "An owner approves each entry", Clause: "Never approve your own change.",
		File: approvals, Approvers: []string{"sample-owner", "second-owner"}}
}

// steps are the shell the workflow runs, in order.
func steps(t *testing.T, workflow string) []string {
	t.Helper()
	var out []string
	lines := strings.Split(workflow, "\n")
	for i := 0; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) != "run: |" {
			continue
		}
		indent := strings.Index(lines[i], "run:")
		var block []string
		for i+1 < len(lines) && strings.HasPrefix(lines[i+1], strings.Repeat(" ", indent+2)) {
			i++
			block = append(block, lines[i][indent+2:])
		}
		out = append(out, strings.Join(block, "\n"))
	}
	if len(out) != 3 {
		t.Fatalf("premise: %d run steps in the workflow, want 3:\n%s", len(out), workflow)
	}
	return out
}

type pull struct {
	before, after map[string]string // files on the base branch and at the head
	reviews       string            // what the reviews API answers; HEAD is the head commit
}

// runs says whether the workflow's job would pass the pull request.
func runs(t *testing.T, p pull) bool {
	t.Helper()
	r := ownerRule()
	repo, temp, bin := t.TempDir(), t.TempDir(), t.TempDir()
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=dev", "-c", "user.email=dev@example.com", "-c", "commit.gpgsign=false",
			"-c", "core.hooksPath=/dev/null"}, args...)...)
		cmd.Dir = repo
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	commit := func(files map[string]string) string {
		for name, body := range files {
			write(filepath.Join(repo, name), body)
		}
		git("add", "-A")
		git("commit", "-q", "--allow-empty", "-m", "c")
		return git("rev-parse", "HEAD")
	}
	git("init", "-q")
	git("update-ref", "refs/remotes/origin/main", commit(p.before))
	head := commit(p.after)
	write(filepath.Join(bin, "gh"), "#!/bin/sh\ncat \"$FAKE_REVIEWS\"\n")
	write(filepath.Join(temp, "api.json"), strings.ReplaceAll(p.reviews, "HEAD", head))
	for _, step := range steps(t, Action(r)) {
		cmd := exec.Command("bash", "-e", "-c", step)
		cmd.Dir = repo
		cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "BASE=main", "HEAD="+head,
			"NUMBER=7", "GITHUB_REPOSITORY=sample/orders", "RUNNER_TEMP="+temp, "FAKE_REVIEWS="+filepath.Join(temp, "api.json"))
		out, err := cmd.CombinedOutput()
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			t.Logf("job failed: %s", out)
			return false
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	return true
}

func review(login, state, commit string) string {
	return `{"user":{"login":"` + login + `"},"state":"` + state + `","commit_id":"` + commit + `"}`
}

func TestAnApprovalEntryNeedsAnOwnersApprovalOfThatCommit(t *testing.T) {
	for _, tool := range []string{"git", "bash", "jq"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("no %s: %v", tool, err)
		}
	}
	guard := ".altrace/guards/owner-approves.sh"
	base := map[string]string{approvals: "# entries\nold entry\n", guard: Script(ownerRule(), prov())}
	added := map[string]string{approvals: "# entries\nold entry\nremove Order.total\n"}
	approved := "[" + review("sample-owner", "APPROVED", "HEAD") + "]"
	for name, c := range map[string]struct {
		pull
		pass bool
	}{
		"no review":                  {pull{base, added, "[]"}, false},
		"an owner approved":          {pull{base, added, approved}, true},
		"another owner, two pages":   {pull{base, added, "[][" + review("Second-Owner", "APPROVED", "HEAD") + "]"}, true},
		"approved an earlier commit": {pull{base, added, "[" + review("sample-owner", "APPROVED", "0000000") + "]"}, false},
		"not an owner":               {pull{base, added, "[" + review("sample-dev", "APPROVED", "HEAD") + "]"}, false},
		"then asked for changes": {pull{base, added, "[" + review("sample-owner", "APPROVED", "HEAD") + "," +
			review("sample-owner", "CHANGES_REQUESTED", "HEAD") + "]"}, false},
		"a comment after approving": {pull{base, added, "[" + review("sample-owner", "APPROVED", "HEAD") + "," +
			review("sample-owner", "COMMENTED", "HEAD") + "]"}, true},
		"nothing added":              {pull{base, map[string]string{approvals: "# entries\n"}, "[]"}, true},
		"only a comment added":       {pull{base, map[string]string{approvals: "# entries\nold entry\n# note\n\n"}, "[]"}, true},
		"a line that looks a header": {pull{base, map[string]string{approvals: "# entries\nold entry\n++ remove Order.total\n"}, "[]"}, false},
		"a file git calls binary":    {pull{base, map[string]string{approvals: "# entries\nold entry\nremove Order.total\x00\n"}, "[]"}, false},
		"the guard rewritten too":    {pull{base, map[string]string{approvals: added[approvals], guard: "exit 0\n"}, "[]"}, false},
		"the reviews cannot be read": {pull{base, added, ""}, false},
	} {
		if got := runs(t, c.pull); got != c.pass {
			t.Errorf("%s: pass = %v, want %v", name, got, c.pass)
		}
	}
}

func TestAnOwnerRuleNamesItsOwners(t *testing.T) {
	arts, err := Compile(ownerRule(), prov())
	if err != nil {
		t.Fatal(err)
	}
	var all string
	for _, a := range arts {
		all += a.Body
	}
	for _, want := range []string{"sample-owner", "second-owner", "pull_request_review", "pull-requests: read", approvals} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in the artifacts", want)
		}
	}
	for name, owners := range map[string][]string{"none": nil, "a shell word": {"a'; rm -rf /; '"}, "two lines": {"a\nb"}} {
		r := ownerRule()
		r.Approvers = owners
		if _, err := Compile(r, prov()); !errors.Is(err, ErrRule) {
			t.Errorf("%s: compiled, err %v", name, err)
		}
	}
}

// The rule is about who approved, so its policy is on the merge. A policy on
// the write would stop every edit of the file, approved or not.
func TestAnOwnerRulesPolicyIsOnTheMergeNotTheWrite(t *testing.T) {
	r := ownerRule()
	r.Approvers = []string{"Sample-Owner", "second-owner"}
	arts, err := Compile(r, prov())
	if err != nil {
		t.Fatal(err)
	}
	var policy Artifact
	for _, a := range arts {
		if a.Name == "Cedar policy" {
			policy = a
		}
	}
	if policy.Path != ".altrace/policies/owner-approves.cedar" {
		t.Fatalf("policy path %q", policy.Path)
	}
	if err := ValidCedar(policy.Body); err != nil {
		t.Error(err)
	}
	if n := strings.Count(policy.Body, "@id("); n != 1 || regexp.MustCompile(`(?m)^\s*permit\b`).MatchString(policy.Body) {
		t.Errorf("%d policies, want one forbid and no permit: a permit adds to what the host already allows\n%s", n, policy.Body)
	}
	for _, want := range []string{"forbid (", `Action::"merge"`, "unless", `"` + approvals + `"`,
		`["sample-owner", "second-owner"]`, "not been run by a policy engine"} {
		if !strings.Contains(policy.Body, want) {
			t.Errorf("no %q in\n%s", want, policy.Body)
		}
	}
	if strings.Contains(policy.Body, "write_file") {
		t.Error("the policy forbids writing the file")
	}
}
