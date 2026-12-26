package xray

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-ai/rashomon/internal/episode"
	"github.com/altrace-ai/rashomon/internal/trace"
)

// repeated is a session in which each episode happened as often as it says.
func repeated(eps ...episode.Episode) []Session {
	s := Session{Path: "a.jsonl"}
	for _, e := range eps {
		s.Episodes = append(s.Episodes, e, e)
	}
	return []Session{s}
}

func execd(program, verb string) episode.ActSig {
	return episode.ActSig{Class: trace.ActExec, Program: program, Verb: verb}
}

// What bears on whether the work is right comes before what only cost time,
// however often the latter happened.
func TestMistakesAreListedByWhatTheySay(t *testing.T) {
	fail := func(a episode.ActSig, words ...string) episode.Episode {
		return episode.Episode{Key: episode.Key{Kind: episode.ActFailure, Act: a}, Template: "it broke", Words: words}
	}
	of := func(k episode.Kind, a episode.ActSig, detail string) episode.Episode {
		return episode.Episode{Key: episode.Key{Kind: k, Act: a, Detail: detail}}
	}
	ss := repeated(
		fail(execd("deploy", "push")),
		of(episode.SelfRevert, episode.ActSig{Class: trace.ActEdit}, ""),
		of(episode.Correction, execd("rm", ""), "pushback"),
		of(episode.Correction, execd("rm", ""), "block"),
		fail(execd("git", "commit"), "git", "commit", "--no-verify", "-m", "x"),
		of(episode.CheckRegression, execd("go", "test"), ""),
	)
	for range 9 {
		ss[0].Episodes = append(ss[0].Episodes, fail(execd("deploy", "push")))
	}
	m := FindMistakes(ss)
	var got []string
	for _, x := range m.List {
		got = append(got, x.Signal)
	}
	if want := []string{signalCheck, signalGate, signalRule, signalYou, signalRevert, signalTool}; !slices.Equal(got, want) {
		t.Errorf("listed %v, want %v", got, want)
	}
	if last := m.List[len(m.List)-1]; last.Times != 11 {
		t.Errorf("premise: the last happened %d times, want the most, 11", last.Times)
	}
}

// A test, a build or a lint that fails the same way is a check that broke,
// not one more command.
func TestAFailingCheckIsACheck(t *testing.T) {
	for act, want := range map[episode.ActSig]string{
		execd("go", "test"): signalCheck, execd("pytest", ""): signalCheck, execd("go", "build"): signalCheck, execd("go", "vet"): signalCheck,
		execd("git", "push"): signalTool, execd("python3", ""): signalTool, {Class: trace.ActRead}: signalTool,
	} {
		e := episode.Episode{Key: episode.Key{Kind: episode.ActFailure, Act: act}}
		if got := signalOf(e.Key, &group{eps: []episode.Episode{e}}); got != want {
			t.Errorf("%+v says %q, want %q", act, got, want)
		}
	}
}

// A read of a file that is not there is put right on the next call. It is
// counted and kept out of the list. The same words from a command are a
// command's failure, and a tool that failed in another way is a mistake.
func TestAToolsWrongArgumentsAreRoutine(t *testing.T) {
	fail := func(c trace.ActClass, program, said string) episode.Episode {
		return episode.Episode{Key: episode.Key{Kind: episode.ActFailure, Act: episode.ActSig{Class: c, Program: program}}, Template: said}
	}
	m := FindMistakes(repeated(
		fail(trace.ActRead, "", "Encountered error in step execution file does not exist"),
		fail(trace.ActEdit, "", "String to replace not found in file"),
		fail(trace.ActExec, "python3", "No such file or directory"),
		fail(trace.ActSearch, "", "the index is locked"),
	))
	if len(m.RoutineTool) != 2 || m.RoutineToolTimes != 4 {
		t.Errorf("%d routine, %d times: %+v; want the read and the edit, twice each", len(m.RoutineTool), m.RoutineToolTimes, m.RoutineTool)
	}
	if len(m.List) != 2 || m.Failures != 8 {
		t.Errorf("listed %+v, %d failures in all; want the command and the search, and all 8 counted", m.List, m.Failures)
	}
	// One failure of the group that is something else keeps the group listed.
	mixed := []Session{{Path: "a", Episodes: []episode.Episode{fail(trace.ActRead, "", "file does not exist"), fail(trace.ActRead, "", "the disk is full")}}}
	if m := FindMistakes(mixed); len(m.RoutineTool) != 0 || len(m.List) != 1 {
		t.Errorf("a group with another failure in it is routine: %+v", m.RoutineTool)
	}
}

// Routine retries are folded away: they are no row of the list, and the page
// says how many there were.
func TestThePageFoldsRoutineRetriesAway(t *testing.T) {
	m := listed()
	m.Sessions = 2
	m.Mistakes.List[0].Signal = signalCheck
	m.Mistakes.RoutineTool = []Mistake{{Title: "file read failed the same way", Times: 7, Sessions: 3, Evidence: "file does not exist"}}
	m.Mistakes.RoutineToolTimes = 9
	const js = `const fold = one(".routine-retries");
say("shut", !fold.open && all(".routine-row").every(n => !n.checkVisibility()));
say("rows", all(".mistake").length + " " + all(".routine-row").length + " " + fold.querySelectorAll(".mistake").length);
say("count", fold.querySelector("summary").textContent);
fold.open = true; say("open", one(".routine-row").checkVisibility());
say("signal", all(".signal").map(n => n.textContent).join("|"));`
	holds(t, usedXRay(t, m, js), `shut="true"`, `rows="3 1 0"`, `count="Routine tool-call retries (9)"`, `open="true"`, `signal="Check broke"`)

	m.Mistakes.List = nil
	holds(t, usedXRay(t, m, `say("alone", one("#mistakes").textContent.includes("Nothing repeated but retries of a tool's arguments."));`+js[:strings.Index(js, "\n")]),
		`alone="true"`)
	if html := rendered(t, listed()); strings.Contains(html, `class="routine-row"`) {
		t.Error("a page with no routine retry has a row of one")
	}
}

// A passing run is found before the session's output is let go of, and by its
// place in the steps the page is made from.
func TestLoadSessionsKeepsWhichTestRunsPassed(t *testing.T) {
	dir := t.TempDir()
	var lines []string
	add := func(id, command, output string) {
		in, err := json.Marshal(map[string]string{"command": command})
		if err != nil {
			t.Fatal(err)
		}
		out, err := json.Marshal(output)
		if err != nil {
			t.Fatal(err)
		}
		const head = `"timestamp":"2026-12-14T09:0%d:00.000Z","cwd":"/work/x","sessionId":"s",`
		at := fmt.Sprintf(head, len(lines)+1)
		lines = append(lines, `{"type":"assistant","uuid":"`+id+`-c",`+at+`"message":{"role":"assistant","content":[{"type":"tool_use","id":"`+id+`","name":"Bash","input":`+string(in)+`}]}}`)
		lines = append(lines, `{"type":"user","uuid":"`+id+`-r",`+at+`"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"`+id+`","content":`+string(out)+`,"is_error":false}]}}`)
	}
	add("quiet", "go test ./... | tail -3", "")
	add("tailed", "go test ./... | tail -3", "ok  \texample.com/x\t0.012s\n")
	add("passed", "go test ./... | tee /tmp/test.log", "ok  \texample.com/x\t0.012s\n")
	if err := os.WriteFile(filepath.Join(dir, "s.jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	files, err := Transcripts(dir)
	if err != nil {
		t.Fatal(err)
	}
	ss, unread := LoadSessions(files)
	if len(ss) != 1 || unread != 0 {
		t.Fatalf("read %d sessions, %d unread", len(ss), unread)
	}
	var passed []string
	for i := range ss[0].PassedTests {
		passed = append(passed, ss[0].Steps[i].Result.CallID)
	}
	if !slices.Equal(passed, []string{"passed"}) {
		t.Errorf("the runs that passed are %v, want the one whose output says so", passed)
	}
	for _, s := range ss[0].Steps {
		if s.Result != nil && s.Result.Output != "" {
			t.Errorf("the output of %s is still held", s.Result.CallID)
		}
	}
}
