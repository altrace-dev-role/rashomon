package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/trace"
	"github.com/altrace-dev-role/rashomon/internal/trace/claudecode"
)

// `rashomon learn off|on` (HD10): the switch, and each thing it stops.

const learnOffText = "learning is off; run rashomon learn on to re-enable"

// lswConfig writes config.json as a hand would.
func lswConfig(t *testing.T, root, raw string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, store.FileConfig), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
}

// lswSet turns the learner off or on for cwd's project, past the guard.
func lswSet(t *testing.T, root, cwd string, off bool) {
	t.Helper()
	if _, err := store.UpdateConfig(root, learnChange(off, true, baseline.Key(cwd))); err != nil {
		t.Fatal(err)
	}
}

// TestHD10_LearnOffAndOnSetTheirOwnScope: each scope's key is written and
// cleared alone, and the notes' switch does not move with the learner's.
func TestHD10_LearnOffAndOnSetTheirOwnScope(t *testing.T) {
	st, _ := stcStore(t)
	key, err := projectKey()
	if err != nil {
		t.Fatal(err)
	}
	read := func() store.Config {
		t.Helper()
		c, err := store.ReadConfig(st.Root())
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	for _, c := range []struct {
		args          []string
		want          string
		here, another bool
	}{
		{[]string{"off"}, "learn: off (you: off; this project: on, ", true, true},
		{[]string{"on"}, "learn: on (you: on; this project: on, ", false, false},
		{[]string{"off", "--project"}, "learn: off (you: on; this project: off, ", true, false},
		{[]string{"off", "--user"}, "learn: off (you: off; this project: off, ", true, true},
		{[]string{"on", "--user"}, "learn: off (you: on; this project: off, ", true, false},
		{[]string{"on", "--project"}, "learn: on (you: on; this project: on, ", false, false},
	} {
		if out := stcRun(t, cmdLearn, c.args...); !strings.HasPrefix(out, c.want) {
			t.Errorf("learn %q printed %q, want %q", c.args, out, c.want)
		}
		got := read()
		if got.LearnOffFor(key) != c.here || got.LearnOffFor("/another") != c.another {
			t.Errorf("after learn %q the config is %+v; want off here %t, in another project %t", c.args, got, c.here, c.another)
		}
		if got.SteerOffFor(key) {
			t.Errorf("learn %q turned the notes off", c.args)
		}
	}
	if c := read(); c.LearnUser != "" || len(c.LearnProjects) != 0 {
		t.Errorf("both scopes on left keys: %+v", c)
	}
	for _, args := range [][]string{{"off", "--user", "--project"}, {"off", "now"}, {"on", "--repair"}} {
		if err := cmdLearn(args, new(strings.Builder)); err == nil {
			t.Errorf("learn %q was accepted", args)
		}
	}
}

// TestHD10_ALearnSwitchFailsClosed: absent and exactly "on" are on; any other
// value, in either scope, and a file that does not read are off.
func TestHD10_ALearnSwitchFailsClosed(t *testing.T) {
	root := t.TempDir()
	if learnOff(root, "/p") {
		t.Error("no config.json reads as off")
	}
	for v, off := range map[string]bool{"": false, "on": false, "off": true, "Off": true, "disabled": true, "On": true, " on": true} {
		for _, c := range []store.Config{{LearnUser: v}, {LearnProjects: map[string]string{"/p": v}}} {
			b, err := json.Marshal(c)
			if err != nil {
				t.Fatal(err)
			}
			lswConfig(t, root, string(b))
			if got := learnOff(root, "/p"); got != off {
				t.Errorf("%s: off = %t, want %t", b, got, off)
			}
		}
	}
	lswConfig(t, root, `{"learn_projects":{"/p":"off"}}`)
	if learnOff(root, "/other") {
		t.Error("a project's switch turned another project off")
	}
	lswConfig(t, root, `{"learn_user":`)
	if !learnOff(root, "/p") {
		t.Error("a config.json that does not read is on")
	}
}

// TestHD10_LearnOffRefusesWhatWritesAndLeavesWhatReads: off by either scope, by
// a typo, or by a config that does not read, each verb that adds to or changes
// what is learned refuses and changes nothing, and each that only reads still
// answers and says the learner is off. On again, the import lands.
func TestHD10_LearnOffRefusesWhatWritesAndLeavesWhatReads(t *testing.T) {
	st, _ := stcStore(t)
	key, err := projectKey()
	if err != nil {
		t.Fatal(err)
	}
	project, err := json.Marshal(map[string]any{"learn_projects": map[string]string{key: "off"}})
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "shared.json")
	if err := os.WriteFile(file, []byte(sharedLessons), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct{ raw, says string }{
		"the user's":    {`{"learn_user":"off"}`, learnOffText},
		"the project's": {string(project), learnOffText + " (it is off for this project: add --project)"},
		"a typo":        {`{"learn_user":"Off"}`, learnOffText},
		"unreadable":    {`{"learn_user":`, learnOffText + ", once config.json reads: "},
	} {
		lswConfig(t, st.Root(), c.raw)
		before := treeState(t, st.Root())
		for _, args := range [][]string{{"mine"}, {"import", file}, {"label", "s1"}, {"label", "--closed"}, {"propose"}, {"ingest"}, {"promote", "npm-ci", "--to", "repository"}} {
			if code, out, errOut := learnRun(t, args...); code != exitFail || out != "" || !strings.Contains(errOut, c.says) {
				t.Errorf("%s switch, learn %q: exit %d, stdout %q, stderr %q; want refused with %q", name, args, code, out, errOut, c.says)
			}
		}
		if after := treeState(t, st.Root()); after != before {
			t.Errorf("%s switch: a refused verb changed the store:\n%s\nwas:\n%s", name, after, before)
		}
		for _, args := range [][]string{nil, {"report"}, {"replay"}} {
			if code, out, errOut := learnRun(t, args...); code != exitOK || !strings.HasPrefix(out, "learn: off (") {
				t.Errorf("%s switch, learn %q: exit %d, stdout %q, stderr %q; want it to answer and open with learn: off", name, args, code, out, errOut)
			}
		}
	}
	lswConfig(t, st.Root(), `{}`)
	if code, out, errOut := learnRun(t, "import", file); code != exitOK || !strings.HasPrefix(out, "imported 2 lessons") {
		t.Errorf("import with the learner on: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if _, out, _ := learnRun(t); strings.Contains(out, "learn: ") {
		t.Errorf("the list speaks of the switch while it is on: %q", out)
	}
}

// TestHD10_LearnOffGivesNoLesson: with the learner off an approved lesson is
// given neither with a prompt nor at its trigger, and writes no line that would
// count it as given; on again, the same prompt and the same call give it.
func TestHD10_LearnOffGivesNoLesson(t *testing.T) {
	t.Run("with a prompt", func(t *testing.T) {
		e := newLessonEnv(t)
		e.start("s-off")
		e.ledger([][2]string{{"go-test-cwd", cwdLesson}}, "go-test-cwd")
		lswSet(t, e.root, e.cwd, true)
		if out := e.prompt("s-off", "prompt-1", "continue please"); strings.Contains(out.stdout, cwdLesson) || len(e.lessonLines("s-off")) != 0 {
			t.Errorf("off: stdout %q, lines %v; want no lesson", out.stdout, e.lessonLines("s-off"))
		}
		lswSet(t, e.root, e.cwd, false)
		if out := e.prompt("s-off", "prompt-2", "continue please"); out.context != cwdNote {
			t.Errorf("on again: additionalContext %q, want %q", out.context, cwdNote)
		}
	})
	t.Run("at a trigger", func(t *testing.T) {
		e := trigEnv(t)
		s := sessionIn(t, false)
		e.start(s)
		e.keyedLesson(learn.ModePreventive, trigKey)
		lswSet(t, e.root, e.cwd, true)
		if out := e.post(s, benchTranscript, "toolu_1", false); out != "" || len(e.lessonLines(s)) != 0 {
			t.Errorf("off: stdout %q, lines %v; want no lesson", out, e.lessonSummary(s))
		}
		lswSet(t, e.root, e.cwd, false)
		if out := e.post(s, benchTranscript, "toolu_2", false); !strings.Contains(out, trigText) {
			t.Errorf("on again: stdout %q, lines %v; want the lesson", out, e.lessonSummary(s))
		}
	})
}

// TestHD10_AnAgentSessionCannotSetTheLearnSwitch: off and on, in either scope,
// refuse an agent session in the one form and write nothing. The seed is not
// in the writer's form, so even a write that moves no switch would show.
func TestHD10_AnAgentSessionCannotSetTheLearnSwitch(t *testing.T) {
	st, _ := stcStore(t)
	lswConfig(t, st.Root(), "{ \"learn_user\": \"off\" }\n")
	before := treeState(t, st.Root())
	t.Setenv("CLAUDECODE", "1")
	for _, c := range []struct {
		args []string
		run  string
	}{
		{[]string{"off"}, "learn off --user"}, {[]string{"off", "--project"}, "learn off --project"},
		{[]string{"on"}, "learn on --user"}, {[]string{"on", "--project"}, "learn on --project"},
	} {
		code, out, errOut := learnRun(t, c.args...)
		if code != exitFail || out != "" {
			t.Errorf("learn %q in an agent session: exit %d, stdout %q", c.args, code, out)
		}
		wantRefusal(t, c.run, errOut, c.run, "written")
	}
	if after := treeState(t, st.Root()); after != before {
		t.Errorf("an agent session changed the store:\n%s\nwas:\n%s", after, before)
	}
}

// TestHD10_APushbackAfterTheLessonIsItsRecurrence: a lesson mined from a
// pushback is refuted when the person turns the agent back again after it was
// given: learn label reads a pushback by the lexicon learn mine reads one by.
func TestHD10_APushbackAfterTheLessonIsItsRecurrence(t *testing.T) {
	e := trigEnv(t)
	s := sessionIn(t, false)
	line := func(typ string, more, message map[string]any) string {
		rec := map[string]any{"type": typ, "sessionId": s, "cwd": e.cwd, "message": message}
		for k, v := range more {
			rec[k] = v
		}
		b, err := json.Marshal(rec)
		if err != nil {
			t.Fatal(err)
		}
		return string(b) + "\n"
	}
	ran := func(id string) string {
		return line("assistant", nil, map[string]any{"content": []map[string]any{{"type": "tool_use", "id": id, "name": "Bash", "input": map[string]any{"command": trigCmd}}}}) +
			line("user", nil, map[string]any{"content": []map[string]any{{"type": "tool_result", "tool_use_id": id, "content": "3 passed"}}})
	}
	body := ran("toolu_1") + ran("toolu_2") +
		line("user", map[string]any{"origin": map[string]any{"kind": "human"}}, map[string]any{"content": "no, only the first test"})
	transcript := filepath.Join(t.TempDir(), s+".jsonl")
	if err := os.WriteFile(transcript, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	// The key is the one the miner's options find in this very transcript.
	var steps []trace.Step
	if _, err := claudecode.ReadContent(strings.NewReader(body), func(st trace.Step) { steps = append(steps, st) }); err != nil {
		t.Fatal(err)
	}
	es := episode.Detect(steps, episode.Options{Pushback: episode.DefaultPushback})
	if len(es) != 1 || es[0].Key.Kind != episode.Correction || es[0].Key.Detail != "pushback" {
		t.Fatalf("premise: the transcript holds %+v, want one pushback", es)
	}

	e.start(s)
	e.keyedLesson(learn.ModePreventive, es[0].Key)
	for _, id := range []string{"toolu_1", "toolu_2"} {
		e.declare(s, transcript, id)
		e.post(s, transcript, id, false)
	}
	if n := len(e.lessonLines(s)); n != 1 {
		t.Fatalf("premise: %d lesson lines, want the one the first call's trigger wrote", n)
	}
	t.Chdir(e.cwd)
	out := e.label(s)
	if rows := e.pairLabels(); len(rows) != 1 || rows[0].Label != steer.LabelRefuted {
		t.Errorf("the pair's rows are %+v, want one refuted\n%s", rows, out)
	}
}
