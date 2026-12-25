package verify

import "testing"

// TestPG13_ABoundaryIsTheLinesOwnLastCommand: a call ends a window only where
// the record shows the boundary landed. A line that reports and commits
// nothing, and a line whose exit is another command's (so it ends ok whether
// or not a hook refused the commit), end none: the window is then longer than
// the work, never shorter, and a write before the line is not hidden.
func TestPG13_ABoundaryIsTheLinesOwnLastCommand(t *testing.T) {
	for _, c := range []struct {
		name, line, kind string
		want             bool
	}{
		{"a commit as the line's last command", "git add -A && git commit -m one", PointCommit, true},
		{"a commit whose message is a here-document", "git commit -m \"$(cat <<'EOF'\nfix: a; b | c\nEOF\n)\"", PointCommit, true},
		{"a commit reported in short form", "git commit --short", PointCommit, false},
		{"a commit reported for a script", "git commit --porcelain", PointCommit, false},
		{"a commit reported in long form", "git commit --long", PointCommit, false},
		{"a commit whose failure is discarded", "git commit -m one || true", PointCommit, false},
		{"a commit before another command", "git commit -m one; echo done", PointCommit, false},
		{"a commit piped to another program", "git commit -m one 2>&1 | tail -3", PointCommit, false},
		{"a commit before a push, at a commit", "git commit -m one && git push", PointCommit, false},
		{"a commit before a push, at a push", "git commit -m one && git push", PointPush, true},
		{"a negated commit", "! git commit -m one", PointCommit, false},
		{"a commit left running", "git commit -m one &", PointCommit, false},
		{"a pull request", "gh pr create --title t --body b", PointPR, true},
		{"a pull request's dry run", "gh pr create --fill --dry-run", PointPR, false},
		{"a pull request whose failure is discarded", "gh pr create --fill || true", PointPR, false},
		{"a push whose failure is discarded", "git push origin main || true", PointPush, false},

		// A line that exits 0 where the boundary may not have run.
		{"a commit skipped with nothing staged", "git diff --cached --quiet || git commit -m x", PointCommit, false},
		{"a commit in a group a || may skip", "git diff --cached --quiet || (git add -A && git commit -m x)", PointCommit, false},
		{"a push skipped by a ||", "test -f skip || git push origin main", PointPush, false},
		{"a commit past an exit", "git diff --cached --quiet && exit 0; git commit -m x", PointCommit, false},
		{"a commit past an exec", "test -f skip && exec true; git commit -m x", PointCommit, false},
		{"a commit past a return", "git diff --cached --quiet && return 0; git commit -m x", PointCommit, false},
		{"a commit under an if", "if ! git diff --cached --quiet; then git commit -m x; fi", PointCommit, false},
		{"a commit under an if on lines of its own", "if ! git diff --cached --quiet; then\n  git commit -m x\nfi", PointCommit, false},
		{"a commit left running before a comment", "git commit -m x & # note", PointCommit, false},

		// A command that prints, or opens a browser, and lands nothing.
		{"a commit's help", "git commit --help", PointCommit, false},
		{"a commit's short help", "git commit -h", PointCommit, false},
		{"a push's help", "git push --help", PointPush, false},
		{"a pull request's help", "gh pr create --help", PointPR, false},
		{"a pull request opened in the browser", "gh pr create --web", PointPR, false},
		{"a pull request opened in the browser, in short", "gh pr create -w", PointPR, false},
		{"a pull request opened in the browser, in a cluster", "gh pr create -fw", PointPR, false},
		{"a push's dry run in a cluster", "git push -nu origin main", PointPush, false},
		{"a push's dry run at a cluster's end", "git push -un origin main", PointPush, false},

		// None of that takes a boundary that landed.
		{"a commit past a || of another list", "test -d out || mkdir out; git add -A && git commit -m one", PointCommit, true},
		{"a commit past a group with a || in it", "{ test -d out || mkdir out; } && git commit -m one", PointCommit, true},
		{"a commit past a || inside [[ ]]", "[[ -f a || -f b ]] && git commit -m one", PointCommit, true},
		{"a commit whose output is redirected", "git commit -m one > commit.log 2>&1", PointCommit, true},
		{"a push that sets its upstream", "git push -u origin main", PointPush, true},
		{"a pull request whose base is worded in short", "gh pr create -f -B work", PointPR, true},
	} {
		r := ordered(t, edit(1, "pkg/a.go"), shc(2, c.line), edit(3, "pkg/b.go"))
		if got := LastBoundarySeq(r, c.kind, 100); (got > 0) != c.want {
			t.Errorf("%s: LastBoundarySeq %d, want a boundary %t", c.name, got, c.want)
		}
	}
}

// TestPG13_ABoundaryOfAnotherProjectEndsNoWindow: read for a project
// (LastBoundarySeqIn), a commit made from a call the record places in another
// project took none of this project's work out and ends no window of its; one
// from the project itself, from a directory inside it, or from a call whose
// project the record does not say, does, as every commit does with no root.
func TestPG13_ABoundaryOfAnotherProjectEndsNoWindow(t *testing.T) {
	const root = "/work/repo"
	for _, c := range []struct {
		name    string
		project *string
		cwd     *string
		want    bool
	}{
		{"the project itself", ptr(root), ptr(root), true},
		{"a project inside it", ptr(root + "/vendor/dep"), ptr(root + "/vendor/dep"), true},
		{"another project", ptr("/work/other"), ptr("/work/other"), false},
		{"a call proved in no project", nil, ptr("/tmp/scratch"), false},
		{"a call whose project the record does not say", nil, nil, true},
	} {
		r := ordered(t, edit(1, "pkg/a.go"), shc(2, "git commit -m one"), edit(3, "pkg/b.go"))
		d := &r.Declarations[1]
		d.Project, d.CWD = c.project, c.cwd
		if got := LastBoundarySeqIn(r, PointCommit, 100, root); (got > 0) != c.want {
			t.Errorf("%s: LastBoundarySeqIn %d, want a boundary %t", c.name, got, c.want)
		}
		if got := LastBoundarySeq(r, PointCommit, 100); got == 0 {
			t.Errorf("%s: with no root the commit ends no window", c.name)
		}
	}
	// A task-list update is the session's, whatever directory its call ran in.
	r := ordered(t, edit(1, "pkg/a.go"), tool(2, "TaskUpdate", "other"), edit(3, "pkg/b.go"))
	r.Declarations[1].Project, r.Declarations[1].CWD = ptr("/work/other"), ptr("/work/other")
	if got := LastBoundarySeqIn(r, PointSubtask, 100, root); got == 0 {
		t.Error("a task-list update from another directory ends no subtask window")
	}
}

// TestPG13_GitVerbPassesEveryValueOption: the value of each of git's own
// options is passed over, so the verb after it is read; written with an =, the
// option is one word.
func TestPG13_GitVerbPassesEveryValueOption(t *testing.T) {
	long := []string{"--git-dir", "--work-tree", "--namespace", "--exec-path", "--super-prefix", "--config-env", "--attr-source"}
	for _, verb := range []string{"commit", "push"} {
		for _, opt := range append([]string{"-C", "-c"}, long...) {
			if got := GitVerb([]string{"git", opt, "a=B", verb, "-m", "x"}); got != verb {
				t.Errorf("git %s a=B %s: verb %q", opt, verb, got)
			}
		}
		for _, opt := range long {
			if got := GitVerb([]string{"git", opt + "=v", verb}); got != verb {
				t.Errorf("git %s=v %s: verb %q", opt, verb, got)
			}
		}
	}
	if GitLongValueOption("--no-pager") || GitVerb([]string{"git", "--no-pager", "commit"}) != "commit" {
		t.Error("--no-pager is read as an option that takes a value")
	}
	words := []string{"git", "--config-env", "a=B", "commit"}
	if n := testing.AllocsPerRun(20, func() { GitVerb(words) }); n != 0 {
		t.Errorf("GitVerb made %v allocations, want none", n)
	}
}
