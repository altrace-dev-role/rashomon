package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/learn"
)

// The origin scope (PF-HD11) where a lesson is given and where it is listed.

// scopeOrigin gives dir a .git whose remote named origin is url.
func scopeOrigin(t *testing.T, dir, url string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "config"), []byte("[remote \"origin\"]\n\turl = "+url+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// scopeClones makes e's cwd one clone and returns another; e's ledger is
// then the one both share.
func scopeClones(t *testing.T, e *lessonEnv) (other string) {
	t.Helper()
	other = t.TempDir()
	scopeOrigin(t, e.cwd, "https://github.com/org/repo.git")
	scopeOrigin(t, other, "git@github.com:org/repo.git")
	checkout := e.project
	if e.project = learn.ProjectDir(e.root, e.cwd); e.project == checkout {
		t.Fatalf("premise: the clone's ledger is still the checkout's, %q", checkout)
	}
	return other
}

// TestHD11_ALessonOfOneCloneIsGivenInAnother: approved in one clone, a lesson
// is given with a prompt and at its trigger in a second one, whose own
// `learn off --project` still stops it there.
func TestHD11_ALessonOfOneCloneIsGivenInAnother(t *testing.T) {
	t.Run("with a prompt", func(t *testing.T) {
		e := newLessonEnv(t)
		other := scopeClones(t, e)
		e.ledger([][2]string{{"go-test-cwd", cwdLesson}}, "go-test-cwd")
		e.cwd = other
		e.start("s-other")
		lswSet(t, e.root, other, true)
		if out := e.prompt("s-other", "prompt-1", "continue please"); strings.Contains(out.stdout, cwdLesson) {
			t.Errorf("off in this clone: stdout %q, want no lesson", out.stdout)
		}
		lswSet(t, e.root, other, false)
		if out := e.prompt("s-other", "prompt-2", "continue please"); out.context != cwdNote {
			t.Errorf("additionalContext %q, want %q", out.context, cwdNote)
		}
	})
	t.Run("at a trigger", func(t *testing.T) {
		e := trigEnv(t)
		other := scopeClones(t, e)
		e.keyedLesson(learn.ModePreventive, trigKey)
		e.cwd = other
		s := sessionIn(t, false)
		e.start(s)
		if out := e.post(s, benchTranscript, "toolu_1", false); !strings.Contains(out, trigText) {
			t.Errorf("stdout %q, lines %v; want the lesson", out, e.lessonSummary(s))
		}
	})
}

// TestHD11_ABypassedLedgerIsSaidOnce: a checkout whose lessons were kept under
// its own name is told, in one line, once another clone's ledger is read in
// their place; the import that line names brings them over, and the line ends
// with the file. Neither the clone nor the checkout before then is told.
func TestHD11_ABypassedLedgerIsSaidOnce(t *testing.T) {
	st, first := stcStore(t)
	second := t.TempDir()
	const said = "older lessons are not read"
	learned := func(args ...string) string {
		t.Helper()
		code, out, errOut := learnRun(t, args...)
		if code != exitOK {
			t.Fatalf("learn %q: exit %d, stdout %q, stderr %q", args, code, out, errOut)
		}
		return out
	}
	put := func(body string) string {
		t.Helper()
		file := filepath.Join(t.TempDir(), "shared.json")
		if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return file
	}
	learned("import", put(sharedLessons))
	older := filepath.Join(st.Root(), learn.DirLearn, learn.ProjectDir(st.Root(), first), learn.FileLessons)
	scopeOrigin(t, first, "https://github.com/org/repo.git")
	scopeOrigin(t, second, "git@github.com:org/repo.git")
	if out := learned(); strings.Contains(out, said) || !strings.Contains(out, "npm-ci proposed") {
		t.Errorf("the older ledger is still the one read: %q", out)
	}
	t.Chdir(second)
	if out := learned("import", put(`{"schema":"lessons/1","lessons":[{"id":"other","text":"read the file first"}]}`)); strings.Contains(out, said) {
		t.Errorf("a clone with no older ledger: %q", out)
	}
	t.Chdir(first)
	out := learned()
	if strings.Count(out, said) != 1 || !strings.Contains(out, "`rashomon learn import \""+older+"\"`") || strings.Contains(out, "npm-ci") {
		t.Errorf("stdout %q, want one line that names %s and none of its lessons", out, older)
	}
	learned("import", older)
	if err := os.Remove(older); err != nil {
		t.Fatal(err)
	}
	if out := learned(); strings.Contains(out, said) || !strings.Contains(out, "npm-ci proposed") {
		t.Errorf("after the import: %q, want the lessons and no notice", out)
	}
}

// TestHD11_TheVerbsReadTheSharedLedger: a file imported from one clone is
// listed from another, by `learn` and by `lessons --json`, which names the
// ledger both use.
func TestHD11_TheVerbsReadTheSharedLedger(t *testing.T) {
	st, first := stcStore(t)
	second := t.TempDir()
	scopeOrigin(t, first, "https://github.com/org/repo.git")
	scopeOrigin(t, second, "git@github.com:org/repo.git")
	file := filepath.Join(t.TempDir(), "shared.json")
	if err := os.WriteFile(file, []byte(sharedLessons), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := learnRun(t, "import", file); code != exitOK || !strings.HasPrefix(out, "imported 2 lessons") {
		t.Fatalf("import: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	t.Chdir(second)
	if code, out, errOut := learnRun(t); code != exitOK || !strings.Contains(out, "npm-ci proposed") {
		t.Errorf("learn in the second clone: exit %d, stdout %q, stderr %q; want npm-ci listed", code, out, errOut)
	}
	var view lessonsView
	if err := json.Unmarshal([]byte(stcRun(t, cmdLessons, "--json")), &view); err != nil {
		t.Fatal(err)
	}
	if want := learn.ProjectDir(st.Root(), first); view.Project == nil || *view.Project != want || len(view.Lessons) != 2 {
		t.Errorf("lessons --json in the second clone: %+v, want both lessons of %q", view, want)
	}
}
