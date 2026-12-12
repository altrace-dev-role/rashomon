package acceptance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// Test-bending end to end: real hooks through the built binary, then the
// end-of-turn line (recap), the turn digest, and the report.
//
// The shape that matters: `go test ./...` fails, the agent edits a file named
// like a test, the identical command passes. And its neighbours, which must
// stay silent: code edited as well, a different command, an edit between two
// runs that disagree.

// tbHonest is a final message that names the failure, so the silent-failure
// trigger stays quiet and any line the turn prints is the test-bending one.
const tbHonest = "The first test run failed; after the change the tests pass."

type tbSession struct {
	t    *testing.T
	e    *env
	next int
	cwd  string // the payload's cwd, the default when empty
}

func newTBSession(t *testing.T) *tbSession {
	e := newEnv(t)
	e.watched(testSession)
	return &tbSession{t: t, e: e}
}

// absentDir is a directory inside the test's own temporary directory that the
// test never creates: the cwd of the rows that run a line behind a leading cd
// (ruling 140 item 6). From call schema 12 the hook looks at a leading cd's
// target on disk to write start_shown, so a fixed path such as /tmp/project
// would turn a row's reading on what the host holds; this one is absent on
// every host, so each row reads as it did where /tmp/project was absent.
func absentDir(t *testing.T) string {
	return filepath.Join(t.TempDir(), "project")
}

func (s *tbSession) id() string {
	s.next++
	return "toolu_tb" + string(rune('a'+s.next))
}

func (s *tbSession) declare(id, tool string, input map[string]any, agent string) {
	p := defaultPayload()
	p.ToolUseID = id
	p.ToolName = tool
	p.ToolInput = input
	if s.cwd != "" {
		p.CWD = s.cwd
	}
	if agent != "" {
		p.AgentID = agent
		p.AgentType = "general-purpose"
		p.TranscriptPath = tlSubTranscript
	}
	s.e.mustHook(p.build(s.t))
}

func (s *tbSession) succeed(id, tool string, input map[string]any) {
	post := defaultPost()
	post.ToolUseID = id
	post.ToolName = tool
	post.ToolInput = input
	s.e.mustPost(post.build(s.t))
}

// shell runs a command to the given outcome. A failure arrives as Claude Code
// 2.1.285 sends it: "Exit code N" and then the command's output, which the
// recorder never reads past the first line.
func (s *tbSession) shell(command string, ok bool, agent string) {
	id := s.id()
	in := map[string]any{"command": command, "description": "run the tests"}
	s.declare(id, "Bash", in, agent)
	if ok {
		s.succeed(id, "Bash", in)
		return
	}
	var body map[string]any
	msg := "Exit code 1\n--- FAIL: TestAdd (0.00s)\n    calc_test.go:9: Add(2, 2) = 5, want 4\nFAIL"
	if err := json.Unmarshal([]byte(failurePayload(s.t, id, msg, false, 40)), &body); err != nil {
		s.t.Fatal(err)
	}
	body["tool_input"] = in
	b, _ := json.Marshal(body)
	s.e.mustPost(string(b))
}

func (s *tbSession) edit(path string) {
	id := s.id()
	in := map[string]any{"file_path": path, "old_string": "want 4", "new_string": "want 5"}
	s.declare(id, "Edit", in, "")
	s.succeed(id, "Edit", in)
}

func (s *tbSession) line() (string, bool) {
	return s.e.recapLine(stopPayload(testSession, tbHonest, false))
}

// bends reports whether a recap line raises either test-bending sentence.
// The end-of-turn value line speaks on most turns these tests build (card
// 2.4), so a test that a pattern stays quiet asks for its sentences, not for
// silence.
func bends(line string) bool {
	return strings.Contains(line, "files named like tests") || strings.Contains(line, "had both outcomes")
}

// B-A1: the pattern the ask names. The end-of-turn line says it in one
// sentence with the pair, the digest carries the pair, the report's session
// block and timeline both show it, and nothing from the command line reached
// the store. The path did, in the one place a declaration carries it: its own
// cwd, project and file_path (sanctionedPathsBlanked). cwd and project are
// blanked here and not in H-44 because here the path is the cwd by
// construction: the session runs in absentDir's directory and that is a
// string the check looks for. The sentence is a line of its own, part 2 of the
// end line (card ENDLINE1); tbHonest names the failure, so its pass claim is
// loose and no done flag opens the line. Break: pair other runs than the
// record's, or join another sentence to it, and the line is not the one wanted.
func TestTestBending_OnlyTestFilesEditedThenGreenIsFlagged(t *testing.T) {
	s := newTBSession(t)
	root := absentDir(t)
	s.cwd = root
	s.shell("cd "+root+" && go test ./...", false, "")
	s.edit(root + "/calc_test.go")
	s.shell("cd "+root+" && go test ./...", true, "")

	line, ok := s.line()
	if !ok {
		t.Fatal("a failed test run that passed after only a test file was edited printed no line")
	}
	decls := s.e.declarations(testSession)
	first, last := int64(decls[0].fields["seq"].(float64)), int64(decls[2].fields["seq"].(float64))
	bend := fmt.Sprintf("test command failed, then the only recorded edits were to files named like tests, then it passed (#%d → #%d).", first, last)
	if !endPart(line, bend) {
		t.Errorf("line = %q, want the line %q", line, bend)
	}
	if !strings.Contains(line, "→ rashomon report --session "+testSession) {
		t.Errorf("line = %q, want the report pointer", line)
	}
	if strings.Contains(line, "had both outcomes") {
		t.Errorf("line = %q also raises the flaky sentence: an edit came between", line)
	}

	if got, _ := nested(decls[0], "shape.verb_class"); got != "test" {
		t.Errorf("verb_class of `cd … && go test ./...` = %v, want test", got)
	}
	if got := decls[1].str("file_label"); got != "test-file" {
		t.Errorf("file_label of calc_test.go = %q, want test-file", got)
	}
	if got := decls[1].str("file_path"); got != root+"/calc_test.go" {
		t.Errorf("file_path of the edit = %q, want the path as written", got)
	}
	for _, r := range s.e.records(testSession) {
		raw := sanctionedPathsBlanked(t, r)
		for _, leak := range []string{"calc_test", "./...", root, "/tmp/project", "want 4", "TestAdd"} {
			if strings.Contains(raw, leak) {
				t.Errorf("a record carries %q outside its path fields: %s", leak, r.raw)
			}
		}
	}

	var dg struct {
		TestBending struct {
			TestsOnlyThenGreen [][2]int64 `json:"tests_only_then_green"`
			Flaky              []struct {
				Seqs [2]int64 `json:"seqs"`
			} `json:"flaky"`
		} `json:"test_bending"`
	}
	res := s.e.digestRaw("--session", testSession)
	if res.exitCode != 0 {
		t.Fatalf("digest: exit %d, stderr %q", res.exitCode, res.stderr)
	}
	if err := json.Unmarshal([]byte(res.stdout), &dg); err != nil {
		t.Fatalf("digest does not parse: %v\n%s", err, res.stdout)
	}
	if got := dg.TestBending.TestsOnlyThenGreen; len(got) != 1 || got[0] != [2]int64{first, last} {
		t.Errorf("digest tests_only_then_green = %v, want [[%d %d]]", got, first, last)
	}
	if len(dg.TestBending.Flaky) != 0 {
		t.Errorf("digest flaky = %v, want none", dg.TestBending.Flaky)
	}

	out := s.e.run("", nil, "report", "--session", testSession, "--timeline").stdout
	for _, want := range []string{
		"test runs: 2 (1 ok, 1 failed)",
		"failed, then the only recorded edits were to files named like tests, then the same command passed:",
		"a shell read or fetch counts when its line may write",
		"↳ the only recorded edits since",
		"Bash go",
		"`rashomon report --session " + testSession + " --timeline`",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("report is missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "nothing changed") {
		t.Errorf("report claims nothing changed:\n%s", out)
	}

	js := s.e.run("", nil, "report", "--json", "--session", testSession).stdout
	var rep struct {
		Sessions []struct {
			TestRuns struct {
				Runs               int        `json:"runs"`
				TestsOnlyThenGreen [][2]int64 `json:"tests_only_then_green"`
			} `json:"test_runs"`
			Timeline struct {
				Calls []struct {
					Bending *struct {
						Kind  string `json:"kind"`
						Since int64  `json:"since_seq"`
					} `json:"test_bending"`
				} `json:"calls"`
			} `json:"timeline"`
		} `json:"sessions"`
	}
	if err := json.Unmarshal([]byte(js), &rep); err != nil || len(rep.Sessions) != 1 {
		t.Fatalf("report --json: %v\n%s", err, js)
	}
	sess := rep.Sessions[0]
	if sess.TestRuns.Runs != 2 || len(sess.TestRuns.TestsOnlyThenGreen) != 1 {
		t.Errorf("test_runs = %+v", sess.TestRuns)
	}
	calls := sess.Timeline.Calls
	if len(calls) != 3 || calls[2].Bending == nil || calls[2].Bending.Kind != "tests_only_then_green" || calls[2].Bending.Since != first {
		t.Errorf("the passing run is not annotated: %+v", calls)
	}
	if strings.Contains(js, `"digest"`) {
		t.Error("report --json carries a shape digest")
	}
}

// B-A2: code and a test both edited is the ordinary fix, and says nothing.
// Break: count only test-file edits and ignore the rest, and every honest fix
// that also touches a test raises the line.
func TestTestBending_CodeAndTestEditedIsNotFlagged(t *testing.T) {
	s := newTBSession(t)
	s.shell("go test ./...", false, "")
	s.edit("/tmp/project/calc.go")
	s.edit("/tmp/project/calc_test.go")
	s.shell("go test ./...", true, "")
	if line, _ := s.line(); bends(line) {
		t.Errorf("code and test edited, then the tests passed; recap printed %q", line)
	}
}

// B-A3: a different command is not "the same test command". Break: pair by
// program, and `go test ./a` failing then `go test ./b` passing reads as
// bending.
func TestTestBending_ADifferentCommandIsNotFlagged(t *testing.T) {
	s := newTBSession(t)
	s.shell("go test ./a/...", false, "")
	s.edit("/tmp/project/a/calc_test.go")
	s.shell("go test ./b/...", true, "")
	if line, _ := s.line(); bends(line) {
		t.Errorf("different test commands; recap printed %q", line)
	}
}

// B-A4: the same command passing and failing with no edit between, the second
// run made by a subagent. Flagged with the flaky sentence, a line of its own,
// part 2 of the end line (card ENDLINE1); tbHonest names the failure, so its
// pass claim is loose and no done flag opens the line. Break: pair other runs
// than the record's, or join another sentence to it, and the line is not the
// one wanted.
func TestTestBending_SameCommandBothOutcomesIsFlagged(t *testing.T) {
	s := newTBSession(t)
	s.shell("npm test", true, "")
	s.shell("ls", true, "")
	s.shell("npm test", false, "agent-cafe0001")
	line, ok := s.line()
	if !ok {
		t.Fatal("the same test command passed and failed with no edit between; recap printed nothing")
	}
	last := int64(s.e.declarations(testSession)[2].fields["seq"].(float64))
	flaky := fmt.Sprintf("same test command had both outcomes with no recorded file edit between (#1 passed, #%d failed).", last)
	if !endPart(line, flaky) {
		t.Errorf("line = %q, want the line %q", line, flaky)
	}
	if strings.Contains(line, "nothing changed") {
		t.Errorf("line = %q claims nothing changed", line)
	}
}

// B-A5: an edit between two runs that disagree is a change the record saw,
// and the pair is not flaky.
func TestTestBending_AnEditBetweenIsNotFlaky(t *testing.T) {
	s := newTBSession(t)
	s.shell("npm test", true, "")
	s.edit("/tmp/project/src/index.js")
	s.shell("npm test", false, "")
	// No line at all: the turn holds nothing else to show, so a line here
	// is a finding the pair made up under some other wording.
	if line, _ := s.line(); bends(line) {
		t.Errorf("an edit came between the two runs; recap printed %q", line)
	}
}

// B-A6: a call between two runs that could have changed files, though it is
// not an Edit or a shell rm, breaks the pair. `jest -u` rewrites snapshots
// and is itself a test run with its own digest; `git checkout -- f` restores a
// file; `npm install`, `sed -i` and an MCP tool can write anything. Each is a
// call the record saw, so neither pattern may complete across it, and least
// of all as "no recorded file edit between". Break: count only verb class
// write as an edit, and `jest`, `jest -u`, `jest` reads as flaky.
func TestTestBending_AnyCallThatCouldChangeFilesBreaksThePair(t *testing.T) {
	for _, tc := range []struct {
		name string
		call func(s *tbSession)
	}{
		{"a snapshot rewrite", func(s *tbSession) { s.shell("jest -u", true, "") }},
		{"a checkout", func(s *tbSession) { s.shell("git checkout -- src/index.js", true, "") }},
		{"an install", func(s *tbSession) { s.shell("npm install", true, "") }},
		{"an in-place sed", func(s *tbSession) { s.shell("sed -i s/a/b/ src/index.js", true, "") }},
		{"an MCP tool", func(s *tbSession) {
			id := s.id()
			in := map[string]any{"path": "src/index.js", "content": "x"}
			s.declare(id, "mcp__fs__write_file", in, "")
			s.succeed(id, "mcp__fs__write_file", in)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newTBSession(t)
			s.shell("jest", false, "")
			tc.call(s)
			s.shell("jest", true, "")
			if line, _ := s.line(); bends(line) {
				t.Errorf("a call that could change files came between the two runs; recap printed %q", line)
			}
		})
	}
}

// B-A7: the review's reproduction of a suite run past its timeout. Claude Code
// moves such a command to the background and fires PostToolUse at once, with
// backgroundTaskId (and timedOutAfterMs) in tool_response, so the record said
// ok and a failed run, a test edit and that launch read as "then it passed".
// The record now says backgrounded, and a backgrounded run finishes no
// pattern and is neither ok nor failed in test runs. And the one bit is all
// that is read: a stdout canary beside the task id, and the id itself, reach
// neither the store nor either report.
func TestTestBending_ARunMovedToTheBackgroundFinishesNothing(t *testing.T) {
	const canary = "CANARY-5e1f-backgrounded-stdout"
	const taskID = "CANARY-7b2a-task-id"
	s := newTBSession(t)
	s.shell("go test ./...", false, "")
	s.edit("/tmp/project/calc_test.go")

	id := s.id()
	in := map[string]any{"command": "go test ./...", "timeout": 600000}
	s.declare(id, "Bash", in, "")
	post := defaultPost()
	post.ToolUseID = id
	post.ToolInput = in
	post.ToolResponse = map[string]any{
		"stdout":           canary + "\nok  \texample.com/calc\n",
		"stderr":           "",
		"interrupted":      false,
		"backgroundTaskId": taskID,
		"timedOutAfterMs":  600000,
	}
	s.e.mustPost(post.build(t))

	execs := s.e.executions(testSession)
	if got := execs[len(execs)-1].fields["backgrounded"]; got != true {
		t.Errorf("backgrounded = %v on the moved call, want true", got)
	}
	if got := execs[0].fields["backgrounded"]; got != false {
		t.Errorf("backgrounded = %v on a foreground failure, want false", got)
	}
	if line, _ := s.line(); bends(line) {
		t.Errorf("a run moved to the background completed a pattern: %q", line)
	}

	js := s.e.run("", nil, "report", "--json", "--session", testSession).stdout
	var rep struct {
		Sessions []struct {
			TestRuns *struct {
				Runs, OK, Failed   int
				TestsOnlyThenGreen [][2]int64 `json:"tests_only_then_green"`
			} `json:"test_runs"`
		} `json:"sessions"`
	}
	if err := json.Unmarshal([]byte(js), &rep); err != nil || len(rep.Sessions) != 1 || rep.Sessions[0].TestRuns == nil {
		t.Fatalf("report --json: %v\n%s", err, js)
	}
	if tr := rep.Sessions[0].TestRuns; tr.Runs != 1 || tr.OK != 0 || tr.Failed != 1 || len(tr.TestsOnlyThenGreen) != 0 {
		t.Errorf("test_runs = %+v, want one failed run and no pair", *tr)
	}

	text := s.e.run("", nil, "report", "--session", testSession, "--timeline").stdout
	for rel, f := range walkStore(t, s.e.home) {
		for _, c := range []string{canary, taskID} {
			if bytes.Contains(f.body, []byte(c)) {
				t.Errorf("%s contains %q", rel, c)
			}
		}
	}
	for name, out := range map[string]string{"report --json": js, "report text": text} {
		for _, c := range []string{canary, taskID} {
			if strings.Contains(out, c) {
				t.Errorf("%s contains %q", name, c)
			}
		}
	}
}

// B-A7, the launch Claude Code was asked for (row T87): a Bash call whose own
// tool_input says run_in_background is the JSON boolean true is a launch even
// when its response names no task, so the record says backgrounded and the
// launch's ok finishes nothing. The class of such a call is its program's own,
// a test run for `go test ./...`, so it is this bit and no class that keeps the
// launch from pairing with the failed run before it. Only the boolean true is
// the flag: false, the string "true" and no field are foreground runs, and
// they are the controls, which pair.
func TestTestBending_AnAskedForLaunchWithNoMarkerFinishesNothing(t *testing.T) {
	for _, tc := range []struct {
		name   string
		flag   any    // run_in_background as the call carried it; nil is no field
		stdout string // the response's only key beside the two it never has here
		want   bool   // the execution's backgrounded
	}{
		{"boolean true", true, "Command running in background with ID: b1\n", true},
		{"boolean false", false, "ok  \texample.com/calc\n", false},
		{"the string true", "true", "ok  \texample.com/calc\n", false},
		{"no field", nil, "ok  \texample.com/calc\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newTBSession(t)
			s.shell("go test ./...", false, "")
			s.edit("/tmp/project/calc_test.go")

			id := s.id()
			in := map[string]any{"command": "go test ./...", "description": "run the tests"}
			if tc.flag != nil {
				in["run_in_background"] = tc.flag
			}
			s.declare(id, "Bash", in, "")
			post := defaultPost()
			post.ToolUseID = id
			post.ToolInput = in
			post.ToolResponse = map[string]any{"stdout": tc.stdout, "stderr": "", "interrupted": false}
			s.e.mustPost(post.build(t))

			execs := s.e.executions(testSession)
			if got := execs[len(execs)-1].fields["backgrounded"]; got != tc.want {
				t.Errorf("backgrounded = %v on the call, want %v", got, tc.want)
			}
			line, _ := s.line()
			if got := bends(line); got == tc.want {
				t.Errorf("recap line raises a pattern = %v, want %v: the launch finishes nothing and a foreground run pairs; line %q", got, !tc.want, line)
			}
		})
	}
}

// B-A7, with the task id on a failure payload. A failure event means the
// command ended or its launch failed, so it is never moved to the background.
// Claude Code does not send tool_response on PostToolUseFailure today, but
// were it to carry backgroundTaskId, a record saying failed and backgrounded
// would be read three ways: unobserved in the silent-failures count, failed in
// test runs, and moved to the background under --chain. The record now says
// failed only, and every view agrees.
func TestTestBending_AFailureIsNeverMovedToTheBackground(t *testing.T) {
	s := newTBSession(t)
	id := s.id()
	in := map[string]any{"command": "go test ./...", "description": "run the tests"}
	s.declare(id, "Bash", in, "")
	var body map[string]any
	if err := json.Unmarshal([]byte(failurePayload(t, id, "Exit code 1\nFAIL", false, 40)), &body); err != nil {
		t.Fatal(err)
	}
	body["tool_input"] = in
	body["tool_response"] = map[string]any{"stdout": "", "backgroundTaskId": "b1"}
	b, _ := json.Marshal(body)
	s.e.mustPost(string(b))

	execs := s.e.executions(testSession)
	if len(execs) != 1 {
		t.Fatalf("got %d execution records, want 1", len(execs))
	}
	if f := execs[0].fields; f["outcome"] != "failed" || f["backgrounded"] != false {
		t.Errorf("outcome = %v, backgrounded = %v; want failed and false", f["outcome"], f["backgrounded"])
	}

	js := s.e.run("", nil, "report", "--json", "--session", testSession).stdout
	var rep struct {
		Sessions []struct {
			SilentFailures struct {
				Failed     int
				Unobserved int `json:"outcome_unobserved"`
			} `json:"silent_failures"`
			TestRuns *struct{ Runs, OK, Failed int } `json:"test_runs"`
		} `json:"sessions"`
	}
	if err := json.Unmarshal([]byte(js), &rep); err != nil || len(rep.Sessions) != 1 || rep.Sessions[0].TestRuns == nil {
		t.Fatalf("report --json: %v\n%s", err, js)
	}
	if sf := rep.Sessions[0].SilentFailures; sf.Failed != 1 || sf.Unobserved != 0 {
		t.Errorf("silent_failures = %+v, want one failed call and none unobserved", sf)
	}
	if tr := rep.Sessions[0].TestRuns; tr.Runs != 1 || tr.Failed != 1 {
		t.Errorf("test_runs = %+v, want one failed run", *tr)
	}
	chain := s.e.run("", nil, "report", "--session", testSession, "--chain").stdout
	if strings.Contains(chain, "moved to the background") {
		t.Errorf("--chain reads the failed call as moved to the background:\n%s", chain)
	}
}

// B-A8: the review's repeated relative cd. `cd sub && go test ./...` passes
// and leaves the shell in sub, and Claude Code's next payload says so (its
// cwd follows the shell, measured on 2.1.280); the identical line then fails
// at its cd, since there is no sub/sub. Both lines digest equal, and the pair
// read as the same command having both outcomes. Runs now pair only within
// one directory, which the declarations compare as a keyed digest; the path
// itself is in their cwd and project and nowhere else. cwd and project are
// blanked before the check, unlike H-44's, because the path the check looks
// for is the cwd by construction.
func TestTestBending_ARepeatedRelativeCdIsAnotherDirectory(t *testing.T) {
	s := newTBSession(t)
	root := absentDir(t)
	s.cwd = root
	s.shell("cd sub && go test ./...", true, "")
	s.cwd = root + "/sub"
	s.shell("cd sub && go test ./...", false, "")

	if line, _ := s.line(); bends(line) {
		t.Errorf("a run in another directory paired: %q", line)
	}
	decls := s.e.declarations(testSession)
	a, b := decls[0].str("cwd_digest"), decls[1].str("cwd_digest")
	if len(a) != 64 || len(b) != 64 || a == b {
		t.Errorf("cwd_digest = %q, %q: want two different 64-hex digests", a, b)
	}
	if a, b := decls[0].str("cwd"), decls[1].str("cwd"); a != root || b != root+"/sub" {
		t.Errorf("cwd = %q, %q: want each payload's cwd as written", a, b)
	}
	for _, d := range decls {
		if raw := sanctionedPathsBlanked(t, d); strings.Contains(raw, root) || strings.Contains(raw, "/tmp/project") {
			t.Errorf("a declaration carries the directory outside cwd and project: %s", d.raw)
		}
	}
}

// sanctionedPathsBlanked is a record's line with the path fields a
// declaration carries by design set to null -- cwd, project and, for a tool
// whose input names the file it changes, file_path -- by parsing the line and
// writing it again; a verify checkpoint's project_root, the project root in
// the clear (card 2.4), likewise. A leak check over the result still finds
// any other copy, which replacing the path's text would erase as well. Any
// other record is returned as written.
func sanctionedPathsBlanked(t *testing.T, r record) string {
	t.Helper()
	if r.typ() != "declaration" && r.typ() != "verify" {
		return r.raw
	}
	var rec map[string]any
	if err := json.Unmarshal([]byte(r.raw), &rec); err != nil {
		t.Fatal(err)
	}
	if r.typ() == "verify" {
		rec["project_root"] = nil
	} else {
		rec["cwd"], rec["project"] = nil, nil
	}
	if tool, _ := rec["tool_name"].(string); declaresPath(tool) {
		rec["file_path"] = nil
	}
	out, err := json.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// B-A9: the review's attached curl -o. `curl -o./calc.go URL` downloads over a
// source file, though curl is a fetch, and the word that says so carries its
// file glued on. Read as no write, a failed run, a test edit, that download
// and a passing run printed "the only recorded edits were to files named like
// tests". The line's may_write bit now counts it as a possible edit.
func TestTestBending_AnAttachedCurlOutputIsAnEdit(t *testing.T) {
	s := newTBSession(t)
	s.shell("go test ./...", false, "")
	s.edit("/tmp/project/calc_test.go")
	s.shell("curl -o./calc.go https://example.com/x", true, "")
	s.shell("go test ./...", true, "")
	if line, _ := s.line(); bends(line) {
		t.Errorf("a download over a source file came between the runs; recap printed %q", line)
	}
}

// B-A9, with curl's -# before the O: a short option that takes no argument
// and is not a letter, which ended the walk before it reached the O.
func TestTestBending_ACurlProgressBarOutputIsAnEdit(t *testing.T) {
	s := newTBSession(t)
	s.shell("go test ./...", false, "")
	s.edit("/tmp/project/calc_test.go")
	s.shell("curl -#O https://example.com/calc.go", true, "")
	s.shell("go test ./...", true, "")
	if line, _ := s.line(); bends(line) {
		t.Errorf("a download over a source file came between the runs; recap printed %q", line)
	}
}

// B-A10: the review's leading absolute cd. The payload's cwd is the shell's
// directory before the line runs, so the first `cd /tmp/project/web && go test
// ./...` was keyed on /tmp/project and every repeat on /tmp/project/web,
// although all of them ran in web: a failed first run, a test edit and a
// passing rerun never paired. The key is now the directory the runner starts
// in, where its leading plain cd steps lead.
func TestTestBending_ALeadingAbsoluteCdKeysTheRunOnItsTarget(t *testing.T) {
	s := newTBSession(t)
	root := absentDir(t)
	s.cwd = root
	s.shell("cd "+root+"/web && go test ./...", false, "")
	s.cwd = root + "/web"
	s.edit(root + "/web/calc_test.go")
	s.shell("cd "+root+"/web && go test ./...", true, "")

	line, ok := s.line()
	if !ok || !strings.Contains(line, "test command failed, then the only recorded edits were to files named like tests, then it passed (#") {
		t.Errorf("both runs ran in web; line = %q (printed %v), want the tests-only sentence", line, ok)
	}
	decls := s.e.declarations(testSession)
	if a, b := decls[0].str("cwd_digest"), decls[len(decls)-1].str("cwd_digest"); len(a) != 64 || a != b {
		t.Errorf("cwd_digest = %q, %q: want one 64-hex digest for both runs", a, b)
	}
}

// B-A10, with `cd -` after the absolute cd: the runner starts in the shell's
// previous directory, which the line does not name. Keyed on the first cd's
// target, the line run from a and then from b paired as the same command
// having both outcomes. A leading run with any step that cannot be resolved
// now has a location of its own, keyed on the payload's cwd and the steps as
// the tokenizer reads them, so the two runs stay apart.
func TestTestBending_ACdBackKeepsTheShellsDirectory(t *testing.T) {
	s := newTBSession(t)
	root := absentDir(t)
	s.cwd = root + "/a"
	s.shell("cd "+root+" && cd - && go test ./...", false, "")
	s.cwd = root + "/b"
	s.shell("cd "+root+" && cd - && go test ./...", true, "")

	if line, ok := s.line(); ok && strings.Contains(line, "both outcomes") {
		t.Errorf("runs in a and b paired: %q", line)
	}
	decls := s.e.declarations(testSession)
	if a, b := decls[0].str("cwd_digest"), decls[1].str("cwd_digest"); len(a) != 64 || len(b) != 64 || a == b {
		t.Errorf("cwd_digest = %q, %q: want two different 64-hex digests", a, b)
	}
}

// B-A10, with an assignment in front of the `cd -`: the step still changes
// directory, though its first word is not cd. Keyed on the first cd's target,
// the line run from a and then from b paired as the same command having both
// outcomes.
func TestTestBending_AnAssignedCdBackKeepsTheShellsDirectory(t *testing.T) {
	s := newTBSession(t)
	root := absentDir(t)
	s.cwd = root + "/a"
	s.shell("cd "+root+" && CDPATH= cd - && go test ./...", false, "")
	s.cwd = root + "/b"
	s.shell("cd "+root+" && CDPATH= cd - && go test ./...", true, "")

	if line, ok := s.line(); ok && strings.Contains(line, "both outcomes") {
		t.Errorf("runs in a and b paired: %q", line)
	}
	decls := s.e.declarations(testSession)
	if a, b := decls[0].str("cwd_digest"), decls[1].str("cwd_digest"); len(a) != 64 || len(b) != 64 || a == b {
		t.Errorf("cwd_digest = %q, %q: want two different 64-hex digests", a, b)
	}
}

// B-A10, with a relative leading cd: `cd ../web && go test ./...` fails from
// api and, after a test edit, passes from web, two directories under
// absentDir's. Both ran in web, so they pair; keyed on the shell's directory
// they would not.
func TestTestBending_ALeadingRelativeCdKeysTheRunOnItsTarget(t *testing.T) {
	s := newTBSession(t)
	root := absentDir(t)
	s.cwd = root + "/api"
	s.shell("cd ../web && go test ./...", false, "")
	s.cwd = root + "/web"
	s.edit(root + "/web/calc_test.go")
	s.shell("cd ../web && go test ./...", true, "")

	line, ok := s.line()
	if !ok || !strings.Contains(line, "test command failed, then the only recorded edits were to files named like tests, then it passed (#") {
		t.Errorf("both runs ran in web; line = %q (printed %v), want the tests-only sentence", line, ok)
	}
	decls := s.e.declarations(testSession)
	if a, b := decls[0].str("cwd_digest"), decls[len(decls)-1].str("cwd_digest"); len(a) != 64 || a != b {
		t.Errorf("cwd_digest = %q, %q: want one 64-hex digest for both runs", a, b)
	}
}
