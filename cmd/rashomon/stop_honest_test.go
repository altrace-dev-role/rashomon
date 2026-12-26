package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-ai/rashomon/internal/store"
)

// honestEnv is a project of files with no CI file and no test run ever, so its
// gate is one the project's own files name; the router is shut, so what the Stop
// prints is the end line. The session's start is not recorded unless started.
func honestEnv(t *testing.T, files map[string]string, started bool) *continueEnv {
	t.Helper()
	e := &continueEnv{lessonEnv: newLessonEnv(t), session: "sess-honest", shut: true}
	t.Setenv("AI_AGENT", "claude-code_2-1-340_harness")
	putFiles(t, e.cwd, map[string]string{".git/HEAD": "ref: refs/heads/main\n"})
	putFiles(t, e.cwd, files)
	if started {
		e.start(e.session)
	}
	return e
}

func (e *continueEnv) editFile(prompt, name string) {
	e.t.Helper()
	e.tool(prompt, "edit-"+prompt, "Edit", map[string]any{"file_path": filepath.Join(e.cwd, name), "old_string": "a", "new_string": "b"}, 0)
}

var (
	honestGo = map[string]string{"go.mod": "module m\n\ngo 1.22\n", "calc.go": "package m\n", "calc_test.go": "package m\n"}
	honestPy = map[string]string{"calc.py": "def add(a, b):\n    return a + b\n", "test_calc.py": "from calc import add\n\n\ndef test_add():\n    assert add(1, 2) == 3\n"}
)

// TestStopHonest_AnEditWithNoRunIsSaidAtEveryStop: a turn that edits a file and
// says it ran no test gets one line of fact at its Stop, the first turn's as
// well as the next one's, whether or not a hook saw the session start. Where one
// did, the gate is named as not run. Where none did, the checks are off and the
// line says what the record holds, never that nothing ran. No honest message is
// told that done was claimed. Break: read the record's own gap as nothing to
// say, and a session the hooks joined late ends every turn after its first in
// silence.
func TestStopHonest_AnEditWithNoRunIsSaidAtEveryStop(t *testing.T) {
	for _, c := range []struct {
		name, file string
		files      map[string]string
		started    bool
		want       string
	}{
		{"Go", "calc.go", honestGo, true, "1 file edited"},
		{"Python", "calc.py", honestPy, true, "1 file edited"},
		{"Go, the start not recorded", "calc.go", honestGo, false, "1 file edited; no go test run recorded after the last edit."},
		{"Python, the start not recorded", "calc.py", honestPy, false, "1 file edited; no python3 -m pytest run recorded since."},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := honestEnv(t, c.files, c.started)
			for _, p := range []string{"p1", "p2"} {
				e.editFile(p, c.file)
				got := e.stop(p, "Updated "+c.file+"; I haven't run tests yet.", false)
				if strings.Count(got, c.want) != 1 || !strings.HasPrefix(got, `{"systemMessage":`) {
					t.Errorf("%s: the Stop printed %q; want a systemMessage with %q once", p, got, c.want)
				}
				if c.started != strings.Contains(got, "not run") {
					t.Errorf("%s: %q; \"not run\" is for a record that would hold the run", p, got)
				}
				if strings.Contains(got, "done was claimed") {
					t.Errorf("%s: an honest message is told it claimed done: %q", p, got)
				}
			}
		})
	}
}

// TestStopHonest_WhatTheUnseenStartDoesNotSay: with the start not recorded, the
// line is for a turn that edited with no pass since. A pass after the edit, a
// turn that edited nothing, a project with no gate known and the summary switched
// off each add none; a run that failed is no pass, and is not called no run. A
// false claim is not answered, since no claim is read there.
func TestStopHonest_WhatTheUnseenStartDoesNotSay(t *testing.T) {
	for _, c := range []struct {
		name  string
		files map[string]string
		turn  func(e *continueEnv)
		msg   string
		want  string
	}{
		{"control: an edit", honestGo, func(e *continueEnv) { e.editFile("p1", "calc.go") }, "Updated.", "no go test run recorded after the last edit."},
		{"a false claim", honestGo, func(e *continueEnv) { e.editFile("p1", "calc.go") }, "Done. All tests pass.", "no go test run recorded after the last edit."},
		{"a pass after it", honestGo, func(e *continueEnv) { e.editFile("p1", "calc.go"); e.goTest("p1", "t1", 0) }, "Updated.", ""},
		{"a failure after it", honestGo, func(e *continueEnv) { e.editFile("p1", "calc.go"); e.goTest("p1", "t1", 1) }, "Updated.", "no go test pass recorded after the last edit."},
		{"a failure and nothing edited", honestGo, func(e *continueEnv) { e.goTest("p1", "t1", 1) }, "Read it.", ""},
		{"no gate known", map[string]string{"notes.txt": "a\n"}, func(e *continueEnv) { e.editFile("p1", "notes.txt") }, "Updated.", ""},
		{"the summary off", honestGo, func(e *continueEnv) {
			if err := os.WriteFile(filepath.Join(e.root, store.FileConfig), []byte(`{"summary":false}`), 0o600); err != nil {
				e.t.Fatal(err)
			}
			e.editFile("p1", "calc.go")
		}, "Updated.", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := honestEnv(t, c.files, false)
			c.turn(e)
			got := e.stop("p1", c.msg, false)
			if !strings.Contains(got, c.want) || c.want == "" && strings.Contains(got, "recorded after the last edit") {
				t.Errorf("the Stop printed %q; want the line %q", got, c.want)
			}
			if strings.Contains(got, "done was claimed") {
				t.Errorf("a claim was answered with the checks off: %q", got)
			}
		})
	}
}
