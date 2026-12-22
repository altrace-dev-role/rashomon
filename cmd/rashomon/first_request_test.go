package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// A session's first typed request that names no file and no identifier still
// gets what rashomon knows of how the project is checked: the note a request
// that names a file gets, less its paths line. These tests drive the real
// prompt entry (recap pending), in a Go and a Python project.

// firstAsk names no path and no identifier, as the request a person types
// first often does.
const firstAsk = "fix the failing parser test"

const (
	firstPytestConfig = "[project]\nname = \"scratch\"\n\n[tool.pytest.ini_options]\naddopts = \"-q\"\n"
	// firstRule is a trusted spec rule that covers every request.
	firstRule = `{"id": "k1", "kind": "require_evidence", "at": ["done"], "evidence": ["kind:test"], "why": "a done claim carries a test run", "hard_control": "h"}`
)

// firstGoFiles and firstPyFiles are the two projects the rows run in, each
// with the manifest its test command is read from.
var (
	firstGoFiles = map[string]string{"go.mod": inferredGoMod, "add.go": inferredGoFile}
	firstPyFiles = map[string]string{"pyproject.toml": firstPytestConfig, "add.py": "def add(a, b):\n    return a + b\n"}
)

// firstRepo is a started session over a scratch repository holding files
// (slash paths to contents) and a .git, with specText, where it is not "",
// bound as the project's trusted spec before the session starts. Without it
// the repository has no spec and no check history, as a first run finds it.
func firstRepo(t *testing.T, files map[string]string, specText string) *lessonEnv {
	t.Helper()
	e := newLessonEnv(t)
	project, err := filepath.EvalSymlinks(e.cwd)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(project, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range files {
		full := filepath.Join(project, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if specText != "" {
		cfBindSpecText(t, e.root, project, specText)
	}
	e.start("s1")
	return e
}

// TestFirstRequest_NamingNoFileGetsTheProjectsChecks: in a project with a
// test command rashomon can read, the first typed request that names no file
// sends the agent the note's header and its checks line, marked inferred, and
// nothing else: no paths line, and no word of the request. The person's line
// says the agent was told. Break: leave the preflight's early exit as it was,
// and the agent is sent nothing.
func TestFirstRequest_NamingNoFileGetsTheProjectsChecks(t *testing.T) {
	for _, row := range []struct {
		name  string
		files map[string]string
		line  string
	}{
		{"go", firstGoFiles, inferredGoLine},
		{"python", firstPyFiles, inferredPytestLine},
	} {
		t.Run(row.name, func(t *testing.T) {
			e := firstRepo(t, row.files, "")
			out := e.prompt("s1", "p1", firstAsk)
			if !strings.HasSuffix(out.context, row.line) || strings.Count(out.context, "\n") != 1 {
				t.Errorf("the agent was sent %q, want the note's header and %q alone", out.context, row.line)
			}
			if !strings.Contains(out.system, toldTheAgent) {
				t.Errorf("the person's line is %q, want it to say the agent was told", out.system)
			}
			if strings.Contains(out.context+out.system, "parser") {
				t.Errorf("a word of the request reached the note: context %q, system %q", out.context, out.system)
			}
		})
	}
}

// TestFirstRequest_WithNothingToGiveItPrintsNothing: where the project has no
// check to list and no rule for every request, the first request that names
// no file gets nothing, as before: a project with no known test command, a
// document request (which lists no check), and an untrusted spec that
// declares the check (which lists none and leaves no inferred one).
func TestFirstRequest_WithNothingToGiveItPrintsNothing(t *testing.T) {
	untrusted := map[string]string{"go.mod": inferredGoMod, "add.go": inferredGoFile,
		".claude/rashomon/spec.json": rv1Spec(rv1Gate)}
	for _, row := range []struct {
		name  string
		files map[string]string
		ask   string
	}{
		{"no known test command", map[string]string{"notes.txt": "nothing here\n"}, firstAsk},
		{"a document request", firstGoFiles, "document how this project works"},
		{"an untrusted spec that declares the check", untrusted, firstAsk},
	} {
		t.Run(row.name, func(t *testing.T) {
			e := firstRepo(t, row.files, "")
			out := e.prompt("s1", "p1", row.ask)
			if note, _ := e.rv1Lines("s1", "p1"); out.context != "" || note != nil {
				t.Errorf("the agent was sent %q and a note line was logged (%v), want neither", out.context, note.row())
			}
		})
	}
}

// TestFirstRequest_ATrustedSpecsRuleAndCheckAreListed: a trusted spec's rule
// that covers every request, and its check, are listed for a first request
// that names no file; a rule over a path is not, and a spec with a rule and no
// check still sends the agent the rule.
func TestFirstRequest_ATrustedSpecsRuleAndCheckAreListed(t *testing.T) {
	t.Run("rule and check", func(t *testing.T) {
		e := firstRepo(t, nil, rv1Spec(rv1Gate, firstRule))
		out := e.prompt("s1", "p1", firstAsk)
		note, _ := e.rv1Lines("s1", "p1")
		rv1Holds(t, note, 0, 1, 1)
		for _, want := range []string{"a done claim carries a test run", "go test"} {
			if !strings.Contains(out.context, want) {
				t.Errorf("the agent was sent %q, want it to hold %q", out.context, want)
			}
		}
	})
	t.Run("rule alone", func(t *testing.T) {
		e := firstRepo(t, nil, rv1Spec("", firstRule))
		out := e.prompt("s1", "p1", firstAsk)
		note, _ := e.rv1Lines("s1", "p1")
		rv1Holds(t, note, 0, 1, 0)
		if !strings.Contains(out.context, "a done claim carries a test run") {
			t.Errorf("the agent was sent %q, want the rule", out.context)
		}
	})
}

// TestFirstRequest_TheChecksAreGivenOnceAndOnlyBeforeTheFirstCall: a second
// request typed before the agent has made a call is not told the checks
// again, and a request that names no file after the session's first recorded
// call gets nothing, as before: the note fills the silence of a session's
// start and no later one. A peer's message that opens the session is no typed
// request, and gets nothing.
func TestFirstRequest_TheChecksAreGivenOnceAndOnlyBeforeTheFirstCall(t *testing.T) {
	t.Run("twice before a call", func(t *testing.T) {
		e := firstRepo(t, firstGoFiles, "")
		if out := e.prompt("s1", "p1", firstAsk); !strings.HasSuffix(out.context, inferredGoLine) {
			t.Fatalf("premise: the first request was sent %q", out.context)
		}
		out := e.prompt("s1", "p2", "fix it")
		if note, _ := e.rv1Lines("s1", "p2"); out.context != "" || note != nil {
			t.Errorf("the second request was sent %q and logged a note line (%v)", out.context, note.row())
		}
	})
	t.Run("after a call", func(t *testing.T) {
		e := firstRepo(t, firstGoFiles, "")
		e.call("s1", "p0", "tu0")
		out := e.prompt("s1", "p1", firstAsk)
		if note, _ := e.rv1Lines("s1", "p1"); out.context != "" || note != nil {
			t.Errorf("a request after a call was sent %q and logged a note line (%v)", out.context, note.row())
		}
	})
	t.Run("a peer's message", func(t *testing.T) {
		e := firstRepo(t, firstGoFiles, "")
		out := e.prompt("s1", "p1", rv3Bare(firstAsk))
		if lines := e.rv3Lines("s1", "p1"); out.context != "" || len(lines) != 0 {
			t.Errorf("a peer's message was sent %q and logged %d task-preflight lines", out.context, len(lines))
		}
	})
}

// TestFirstRequest_ALessonKeepsItsOwnNote: where the prompt already has a note
// to give, the checks do not join it or replace it: a project with an
// approved lesson sends the lesson as it did.
func TestFirstRequest_ALessonKeepsItsOwnNote(t *testing.T) {
	e := firstRepo(t, firstGoFiles, "")
	e.ledger([][2]string{{"go-test-cwd", cwdLesson}}, "go-test-cwd")
	if out := e.prompt("s1", "p1", "continue please"); out.context != cwdNote {
		t.Errorf("the agent was sent %q, want the lesson alone, %q", out.context, cwdNote)
	}
}

// TestFirstRequest_TheDecisionComesBeforeTheScopeIsRead: whether there is
// anything to give is decided before the store's record scope is read (and
// the steer environment built): a first request with nothing to give reads no
// scope even in a project that has a check, and one that goes on to a note
// reads it once.
func TestFirstRequest_TheDecisionComesBeforeTheScopeIsRead(t *testing.T) {
	was := readPromptScope
	reads := 0
	readPromptScope = func(st *store.Store) string { reads++; return was(st) }
	defer func() { readPromptScope = was }()
	for _, row := range []struct {
		name, ask string
		want      int
	}{
		{"nothing to give", "document how this project works", 0},
		{"a note to give", firstAsk, 1},
	} {
		t.Run(row.name, func(t *testing.T) {
			e := firstRepo(t, firstGoFiles, "")
			reads = 0
			e.prompt("s1", "p1", row.ask)
			if reads != row.want {
				t.Errorf("%d reads of the record scope, want %d", reads, row.want)
			}
		})
	}
}
