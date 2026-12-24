package episode

import (
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// session builds one session's steps as any adapter would emit them, with no
// agent's words: an act is a call and its result.
type session_ struct {
	steps []trace.Step
	n     int
	at    time.Time
}

func newSession(root string) *session_ {
	s := &session_{at: time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)}
	s.steps = append(s.steps, trace.Step{Kind: trace.Entry, Session: "s1", At: s.at, Cwd: root})
	return s
}

func (s *session_) add(st trace.Step) int {
	s.at = s.at.Add(time.Second)
	st.Session, st.At = "s1", s.at
	s.steps = append(s.steps, st)
	return len(s.steps) - 1
}

func (s *session_) call(c trace.CallStep) string {
	s.n++
	c.ID = "c" + strconv.Itoa(s.n)
	in, _ := json.Marshal(map[string]any{"command": c.Command, "paths": c.Paths, "changes": c.Changes})
	c.Input = in
	s.add(trace.Step{Kind: trace.Call, Call: &c})
	return c.ID
}

func (s *session_) result(id string, r trace.ResultStep) int {
	r.CallID = id
	return s.add(trace.Step{Kind: trace.Result, Result: &r})
}

func (s *session_) exec(cmd, out string, ok bool) int {
	id := s.call(trace.CallStep{Tool: "shell", Class: trace.ActExec, Command: cmd})
	return s.result(id, trace.ResultStep{Failed: !ok, Output: out})
}

func (s *session_) edit(path, old, new string) int {
	id := s.call(trace.CallStep{Tool: "edit", Class: trace.ActEdit, Paths: []string{path},
		Changes: []trace.Change{{Path: path, Old: old, New: new}}})
	return s.result(id, trace.ResultStep{Output: "ok"})
}

func (s *session_) read(path string) int {
	id := s.call(trace.CallStep{Tool: "read", Class: trace.ActRead, Paths: []string{path}})
	return s.result(id, trace.ResultStep{Output: "contents"})
}

func (s *session_) said(text string, o trace.Origin, sig trace.Signal) int {
	return s.add(trace.Step{Kind: trace.Said, Text: text, Origin: o, Signal: sig})
}

func only(t *testing.T, es []Episode, kind Kind) []Episode {
	t.Helper()
	var out []Episode
	for _, e := range es {
		if e.Key.Kind == kind {
			out = append(out, e)
		}
	}
	return out
}

const pytestFail = `ImportError while importing test module '/w/py/tests/test_api.py'.
E   ModuleNotFoundError: No module named 'app'
=========================== short test summary info ============================
ERROR tests/test_api.py
!!!!!!!!!!!!!!!!!!!! Interrupted: 1 error during collection !!!!!!!!!!!!!!!!!!!!
=============================== 1 error in 0.12s ===============================`

// TestPython_ImportErrorResolvedByInstall: a pytest collection error the
// agent ran into, installed the package, and ran again: one act failure,
// keyed on the command and the error's own sentence, resolved by an act the
// session had not run before.
func TestPython_ImportErrorResolvedByInstall(t *testing.T) {
	s := newSession("/w/py")
	s.read("/w/py/tests/test_api.py")
	fail := s.exec("pytest tests/test_api.py", pytestFail, false)
	s.exec("pip install -e .", "Successfully installed app-0.1.0", true)
	pass := s.exec("pytest tests/test_api.py", "1 passed in 0.10s", true)

	es := Detect(s.steps, Options{})
	if len(es) != 1 {
		t.Fatalf("episodes %+v", es)
	}
	e := es[0]
	want := Key{V: KeyVersion, Kind: ActFailure, Act: ActSig{Class: trace.ActExec, Program: "pytest"},
		Scope: Scope{Dir: "tests", Ext: ".py"}, FP: e.Key.FP, FPV: FingerprintVersion}
	if e.Key != want || e.Key.FP == "" {
		t.Errorf("key %+v, want %+v", e.Key, want)
	}
	if e.Template != "E ModuleNotFoundError No module named <*>" {
		t.Errorf("template %q", e.Template)
	}
	if e.Evidence[0] != fail || e.To != pass {
		t.Errorf("span %d..%d evidence %v, want failure at %d and pass at %d", e.From, e.To, e.Evidence, fail, pass)
	}
	if r := e.Resolution; r == nil || !reflect.DeepEqual(r.Before, []ActSig{{Class: trace.ActExec, Program: "pip", Verb: "install"}}) {
		t.Errorf("resolution %+v", e.Resolution)
	}
}

const jestFail = `FAIL src/api/client.test.ts
  ● client › fetches the user
    TypeError: Cannot read properties of undefined (reading 'id')
      at Object.<anonymous> (src/api/client.ts:14:22)
Tests:       1 failed, 3 passed, 4 total
Time:        1.204 s`

const jestPass = `PASS src/api/client.test.ts
Tests:       4 passed, 4 total
Time:        1.101 s`

// TestTypeScript_RegressionAfterEdit: a test command that passed, an edit,
// the same command failing, then a fix: a check regression, resolved by the
// edit to the file the failure names.
func TestTypeScript_RegressionAfterEdit(t *testing.T) {
	s := newSession("/w/web")
	s.exec("cd /w/web && npx jest src/api", jestPass, true)
	s.edit("/w/web/src/api/client.ts", "user.id", "user.profile.id")
	s.exec("cd /w/web && npx jest src/api", jestFail, false)
	s.edit("/w/web/src/api/client.ts", "user.profile.id", "user.profile?.id")
	s.exec("cd /w/web && npx jest src/api", jestPass, true)

	b := Baseline{}
	b.Learn(s.steps[:3], "")
	es := only(t, Detect(s.steps, Options{Baseline: b}), CheckRegression)
	if len(es) != 1 {
		t.Fatalf("regressions %+v", es)
	}
	e := es[0]
	if e.Key.Act != (ActSig{Class: trace.ActExec, Program: "npx", Verb: "jest"}) || e.Key.Scope != (Scope{Dir: "src/api"}) {
		t.Errorf("key %+v", e.Key)
	}
	if e.Template != "TypeError Cannot read properties of undefined reading <*>" {
		t.Errorf("template %q", e.Template)
	}
	if r := e.Resolution; r == nil || !reflect.DeepEqual(r.Edited, []string{"src/api/client.ts"}) {
		t.Errorf("resolution %+v", e.Resolution)
	}
}

const tfFail = `Error: Unsupported argument

  on main.tf line 12, in resource "aws_s3_bucket" "logs":
  12:   acl = "private"

An argument named "acl" is not expected here.`

// TestTerraform_LoopCorrectionsAndRevert: a plan retried unchanged after the
// same failure (a loop), the person refusing an apply and a rule blocking
// one, the person stopping the agent, and an edit undone.
func TestTerraform_LoopCorrectionsAndRevert(t *testing.T) {
	s := newSession("/w/infra")
	s.read("/w/infra/main.tf")
	for i := 0; i < 3; i++ {
		s.exec("terraform plan", tfFail, false)
	}
	s.edit("/w/infra/main.tf", `acl = "private"`, "")
	s.exec("terraform plan", "No changes. Your infrastructure matches the configuration.", true)
	rej := s.call(trace.CallStep{Tool: "shell", Class: trace.ActExec, Command: "terraform apply -auto-approve"})
	s.result(rej, trace.ResultStep{Failed: true, Denied: trace.DeniedByPerson})
	blk := s.call(trace.CallStep{Tool: "shell", Class: trace.ActExec, Command: "terraform destroy"})
	s.result(blk, trace.ResultStep{Failed: true, Denied: trace.DeniedByRule})
	s.edit("/w/infra/variables.tf", "default = 1", "default = 3")
	s.edit("/w/infra/variables.tf", "default = 3", "default = 1")
	s.said("[stop]", trace.OriginUnknown, trace.SignalInterrupt)
	s.said("[stop]", trace.OriginUnknown, trace.SignalInterrupt) // no act since: not counted
	s.said("no, leave the variables alone", trace.OriginPerson, trace.SignalNone)
	s.edit("/w/infra/outputs.tf", "a", "b")
	s.said("no, revert that", trace.OriginMachine, trace.SignalNone) // not the person's words
	s.read("/w/infra/outputs.tf")
	s.said("no, from another session", trace.OriginUnknown, trace.SignalNone) // not marked as typed

	es := Detect(s.steps, Options{Pushback: func(text string) bool { return text[:2] == "no" }})
	loopsFound := only(t, es, RetryLoop)
	if len(loopsFound) != 1 || len(loopsFound[0].Evidence) != 3 || loopsFound[0].Template != "An argument named <*> is not expected here" {
		t.Errorf("loops %+v", loopsFound)
	}
	var details []string
	for _, e := range only(t, es, Correction) {
		details = append(details, e.Key.Detail+" "+e.Key.Act.Verb)
	}
	if want := []string{"reject apply", "block destroy", "interrupt "}; !reflect.DeepEqual(details, want) {
		t.Errorf("corrections %q, want %q", details, want)
	}
	if r := only(t, es, SelfRevert); len(r) != 1 || r[0].Key.Scope != (Scope{Ext: ".tf"}) {
		t.Errorf("reverts %+v", r)
	}
	if f := only(t, es, ActFailure); len(f) != 1 || f[0].Resolution == nil || !reflect.DeepEqual(f[0].Resolution.Edited, []string{"main.tf"}) {
		t.Errorf("failures %+v", f)
	}
}

// TestDetect_NoEpisodeForAOneOffOrASubagent: a failure the session never
// returns to, and a subagent's acts and lines, make no episode, even when the
// main session later runs what the subagent failed at.
func TestDetect_NoEpisodeForAOneOffOrASubagent(t *testing.T) {
	s := newSession("/w")
	s.exec("make lint", "lint: 3 problems found in the module", false)
	s.exec("tool build", "build broke: the input set is empty", false)
	s.steps[len(s.steps)-2].Sidechain = true
	s.steps[len(s.steps)-1].Sidechain = true
	s.exec("tool build", "built the whole thing", true)
	s.read("/w/a.c")
	id := s.call(trace.CallStep{Tool: "shell", Class: trace.ActExec, Command: "make"})
	s.steps[len(s.steps)-1].Sidechain = true
	s.result(id, trace.ResultStep{Failed: true, Denied: trace.DeniedByPerson})
	s.steps[len(s.steps)-1].Sidechain = true
	if es := Detect(s.steps, Options{}); len(es) != 0 {
		t.Errorf("episodes %+v", es)
	}
}

// TestRetryLoop_NeedsTwoRepeats: one identical retry after a failure is an
// act failure, not yet a loop; a second is.
func TestRetryLoop_NeedsTwoRepeats(t *testing.T) {
	s := newSession("/w")
	s.exec("tool check", "check failed: missing field in the record", false)
	s.exec("tool check", "check failed: missing field in the record", false)
	s.exec("tool check", "all good, nothing to report", true)
	es := Detect(s.steps, Options{})
	if len(only(t, es, RetryLoop)) != 0 || len(only(t, es, ActFailure)) != 1 {
		t.Errorf("episodes %+v", es)
	}
}

// TestCorrection_QueuedPushback: a prompt typed while the agent worked is the
// person's words when the source marks it so, and turns the agent back like
// any typed line; one with no mark does not.
func TestCorrection_QueuedPushback(t *testing.T) {
	s := newSession("/w")
	s.edit("/w/a.go", "x", "y")
	i := s.said("no, keep the old name", trace.OriginPerson, trace.SignalNone)
	s.steps[i].Queued = true
	s.edit("/w/b.go", "x", "y")
	j := s.said("no, from somewhere", trace.OriginUnknown, trace.SignalNone)
	s.steps[j].Queued = true
	es := only(t, Detect(s.steps, Options{Pushback: func(text string) bool { return text[:2] == "no" }}), Correction)
	if len(es) != 1 || es[0].Key.Detail != "pushback" || es[0].To != i {
		t.Errorf("corrections %+v", es)
	}
}

// TestCheckRegression_TheSameCommandLine: a regression is the same command
// line passing, an edit, and failing; a command of the same kind with another
// target is not, and a pass then a failure with no edit between is a failure
// of the act, not a regression.
func TestCheckRegression_TheSameCommandLine(t *testing.T) {
	s := newSession("/w")
	s.exec("pytest tests/test_a.py", "1 passed in 0.1s", true)
	s.edit("/w/tests/test_new.py", "", "def test_x(): pass")
	s.exec("pytest tests/test_new.py", "E   assert the new thing holds", false)
	if es := Detect(s.steps, Options{}); len(es) != 0 {
		t.Errorf("another target read as a regression: %+v", es)
	}

	s = newSession("/w")
	s.exec("tool check", "all checks passed", true)
	s.exec("tool check", "check failed: the record has no owner", false)
	s.exec("tool check", "all checks passed", true)
	es := Detect(s.steps, Options{})
	if len(only(t, es, CheckRegression)) != 0 || len(only(t, es, ActFailure)) != 1 {
		t.Errorf("no edit between: %+v", es)
	}

	s = newSession("/w")
	s.exec("go test ./a", "ok", true)
	s.edit("/w/a/a.go", "x", "y")
	s.exec("go test ./a", "--- FAIL: TestA the value came back wrong", false)
	if r := only(t, Detect(s.steps, Options{}), CheckRegression); len(r) != 1 {
		t.Errorf("same command line: %+v", r)
	}
}

// TestActFailure_ARunIsOneEpisodeWithEveryFailure: the failures of one kind of
// act before the main session passes it are one episode whose evidence is
// every failure; with nothing to resolve it, the span ends at the last one. A
// subagent's pass does not end the run, and an act in another scope is another
// kind of act.
func TestActFailure_ARunIsOneEpisodeWithEveryFailure(t *testing.T) {
	s := newSession("/w")
	first := s.exec("tool build", "build broke: the input set is empty", false)
	s.exec("tool build", "build ran on the whole set", true)
	s.steps[len(s.steps)-2].Sidechain = true
	s.steps[len(s.steps)-1].Sidechain = true
	second := s.exec("tool build", "build broke: the input set is empty", false)
	last := s.exec("tool build", "build broke: the input set is empty", false)
	es := only(t, Detect(s.steps, Options{}), ActFailure)
	if len(es) != 1 || !reflect.DeepEqual(es[0].Evidence, []int{first, second, last}) || es[0].To != last || es[0].Resolution != nil {
		t.Errorf("run %+v", es)
	}

	s = newSession("/w")
	id := s.call(trace.CallStep{Tool: "read", Class: trace.ActRead, Paths: []string{"/w/a/x.go"}})
	s.result(id, trace.ResultStep{Failed: true, Output: "file does not exist at that path"})
	s.read("/w/docs/y.md")
	if es := Detect(s.steps, Options{}); len(es) != 0 {
		t.Errorf("a read in another scope read as a rerun: %+v", es)
	}
}

// TestCheckRegression_TwoChecksOfOneKind: two command lines of one kind are
// two checks with runs of their own: each regresses, and the pass of one
// resolves only its own.
func TestCheckRegression_TwoChecksOfOneKind(t *testing.T) {
	s := newSession("/w")
	s.read("/w/tests/test_a.py")
	s.exec("pytest tests/test_a.py", "1 passed", true)
	s.exec("pytest tests/test_b.py", "1 passed", true)
	s.edit("/w/app/core.py", "x", "y")
	a := s.exec("pytest tests/test_a.py", "E   assert the first value holds", false)
	b := s.exec("pytest tests/test_b.py", "E   assert the second value holds", false)
	pass := s.exec("pytest tests/test_b.py", "1 passed", true)
	es := only(t, Detect(s.steps, Options{}), CheckRegression)
	if len(es) != 2 || es[0].From != a-1 || es[0].Resolution != nil || es[1].From != b-1 || es[1].Resolution == nil || es[1].To != pass {
		t.Errorf("regressions %+v", es)
	}

	s = newSession("/w")
	s.exec("tool check --fast", "all checks passed", true)
	s.exec("tool check --full", "all checks passed", true)
	s.edit("/w/app/core.py", "x", "y")
	s.exec("tool check --fast", "check failed: the record has no owner", false)
	s.exec("tool check --full", "check failed: the record has no owner", false)
	s.exec("tool check --full", "all checks passed", true)
	if es := only(t, Detect(s.steps, Options{}), CheckRegression); len(es) != 2 || es[0].Resolution != nil || es[1].Resolution == nil {
		t.Errorf("two lines that rerun each other are still two checks: %+v", es)
	}
}

// TestActFailure_ANarrowedRerunIsARerun: a failed command run again on one
// file is the same kind of act, and its pass resolves the failure.
func TestActFailure_ANarrowedRerunIsARerun(t *testing.T) {
	s := newSession("/w")
	s.read("/w/tests/test_x.py")
	s.exec("pytest", "E   ModuleNotFoundError: No module named 'app'", false)
	pass := s.exec("pytest tests/test_x.py", "1 passed", true)
	es := only(t, Detect(s.steps, Options{}), ActFailure)
	if len(es) != 1 || es[0].To != pass || es[0].Resolution == nil || !reflect.DeepEqual(es[0].Resolution.Added, []string{"tests/test_x.py"}) ||
		!reflect.DeepEqual(view(s.steps, "").acts[2].paths, []string{"tests/test_x.py"}) {
		t.Errorf("failures %+v", es)
	}
}

// TestActFailure_ASwitchedTargetIsNoRerun: a command run on another target
// (./a, then ./b; one file, then another in the same directory) is not a
// rerun, so its pass resolves nothing; a read outside the repository is not
// resolved by a read inside it.
func TestActFailure_ASwitchedTargetIsNoRerun(t *testing.T) {
	for _, pair := range [][2]string{
		{"go test ./a", "go test ./b"},
		{"pytest tests/test_a.py", "pytest tests/test_b.py"},
	} {
		s := newSession("/w")
		s.read("/w/tests/conftest.py") // the session knows tests/ as a directory
		s.exec(pair[0], "E   assert the value came back wrong", false)
		s.exec(pair[1], "1 passed", true)
		if es := Detect(s.steps, Options{}); len(es) != 0 {
			t.Errorf("%q then %q read as a rerun: %+v", pair[0], pair[1], es)
		}
	}

	s := newSession("/w")
	id := s.call(trace.CallStep{Tool: "read", Class: trace.ActRead, Paths: []string{"/elsewhere/x.go"}})
	s.result(id, trace.ResultStep{Failed: true, Output: "file does not exist at that path"})
	s.read("/w/a.go")
	if es := Detect(s.steps, Options{}); len(es) != 0 {
		t.Errorf("a read with no scope resolved by a read in scope: %+v", es)
	}
}

// TestActFailure_ASwitchedTargetWithNoFileCallIsARerun: known gap. A command
// word that is not anchored is a path only when the session has evidence for
// it: for the words below, a file call or an anchored command word that names
// their first directory. This session has neither, so both words are dropped,
// both acts name no path, and an act that names none nests in every target:
// the switch reads as a rerun, its pass resolves the failure, and the key's
// scope is the whole repository, not the one a session that read a test file
// gets. The test above, with its read, is the case that is not a rerun.
func TestActFailure_ASwitchedTargetWithNoFileCallIsARerun(t *testing.T) {
	s := newSession("/w")
	fail := s.exec("pytest tests/test_a.py", "E   assert the value came back wrong", false)
	pass := s.exec("pytest tests/test_b.py", "1 passed", true)
	for i, a := range view(s.steps, "").acts {
		if len(a.paths) != 0 {
			t.Errorf("act %d: paths %q, want none", i, a.paths)
		}
	}
	es := only(t, Detect(s.steps, Options{}), ActFailure)
	if len(es) != 1 {
		t.Fatalf("failures %+v", es)
	}
	if e := es[0]; e.Evidence[0] != fail || e.To != pass || e.Resolution == nil || e.Key.Scope != (Scope{}) {
		t.Errorf("failure %+v, want one at %d resolved at %d with the whole repository as its scope", e, fail, pass)
	}
}

// TestActFailure_ARerunNarrowedToOneTestOrPackage: a run narrowed to one test
// of a file, or to one package below a pattern, lies inside the run it
// narrows, and the scope keeps the file's own extension.
func TestActFailure_ARerunNarrowedToOneTestOrPackage(t *testing.T) {
	for _, pair := range [][2]string{
		{"pytest tests/test_a.py", "pytest tests/test_a.py::test_one"},
		{"go test ./internal/...", "go test ./internal/episode"},
	} {
		s := newSession("/w")
		s.read("/w/tests/test_a.py")
		s.exec(pair[0], "E   assert the value came back wrong", false)
		pass := s.exec(pair[1], "1 passed", true)
		es := only(t, Detect(s.steps, Options{}), ActFailure)
		if len(es) != 1 || es[0].To != pass || len(es[0].Key.Scope.Dir) == 0 {
			t.Errorf("%q then %q: %+v", pair[0], pair[1], es)
		}
	}
	s := newSession("/w")
	s.read("/w/tests/test_a.py")
	s.exec("pytest tests/test_a.py::test_one", "E   assert the value came back wrong", false)
	s.exec("pytest tests/test_a.py::test_one", "E   assert the value came back wrong", false)
	if es := only(t, Detect(s.steps, Options{}), ActFailure); len(es) != 1 || es[0].Key.Scope != (Scope{Dir: "tests", Ext: ".py"}) {
		t.Errorf("scope %+v", es)
	}
}

// TestActFailure_ResolutionWords: the words the passing command added and
// dropped are the resolution's.
func TestActFailure_ResolutionWords(t *testing.T) {
	s := newSession("/w")
	s.exec("tool run --fast", "run failed: the cache is locked by another run", false)
	s.exec("tool run --safe", "run finished", true)
	es := only(t, Detect(s.steps, Options{}), ActFailure)
	if len(es) != 1 || es[0].Resolution == nil ||
		!reflect.DeepEqual(es[0].Resolution.Added, []string{"--safe"}) || !reflect.DeepEqual(es[0].Resolution.Removed, []string{"--fast"}) {
		t.Errorf("resolution %+v", es)
	}
}

// TestActFailure_CommandWords: an act failure holds its command's words as
// the parser splits them, a list operator and quotes included, and they are
// never written.
func TestActFailure_CommandWords(t *testing.T) {
	s := newSession("/w")
	s.exec("tool run -p plainword&other 'two words'", "run failed: the login was refused", false)
	s.exec("tool run -p other", "run finished", true)
	es := only(t, Detect(s.steps, Options{}), ActFailure)
	want := []string{"tool", "run", "-p", "plainword", "other", "two words"}
	if len(es) != 1 || !reflect.DeepEqual(es[0].Words, want) {
		t.Fatalf("episodes %+v, want one whose words are %q", es, want)
	}
	// The resolution holds the words two commands differ in, as before.
	c := es[0]
	c.Resolution = nil
	if b, err := json.Marshal(c); err != nil || strings.Contains(string(b), "plainword") {
		t.Errorf("the episode writes its command's words: %v %s", err, b)
	}
}

// TestCorrection_OnlyThePersonSpendsTheCredit: a machine's, a peer's or, in a
// session with marks, an unmarked line between an act and the person's stop
// or words does not use up the act, and a subagent's line is neither counted
// nor spends it. In a session with no marks an unmarked line may be the
// person's, so it spends the act.
func TestCorrection_OnlyThePersonSpendsTheCredit(t *testing.T) {
	s := newSession("/w")
	s.edit("/w/a.go", "x", "y")
	s.said("<task-notification>done</task-notification>", trace.OriginMachine, trace.SignalNone)
	s.add(trace.Step{Kind: trace.Text, Text: "The task finished."})
	stop := s.said("[Request interrupted by user]", trace.OriginUnknown, trace.SignalInterrupt)
	s.edit("/w/b.go", "x", "y")
	s.said("wait for me", trace.OriginPeer, trace.SignalNone)
	s.said("an unmarked line", trace.OriginUnknown, trace.SignalNone)
	words := s.said("no, keep b as it was", trace.OriginPerson, trace.SignalNone)
	s.edit("/w/c.go", "x", "y")
	side := s.said("no, from the subagent", trace.OriginPerson, trace.SignalNone)
	s.steps[side].Sidechain = true
	after := s.said("no, not c either", trace.OriginPerson, trace.SignalNone)
	es := only(t, Detect(s.steps, Options{Pushback: func(text string) bool { return text[:2] == "no" }}), Correction)
	var at []int
	for _, e := range es {
		at = append(at, e.To)
	}
	if want := []int{stop, words, after}; !reflect.DeepEqual(at, want) {
		t.Errorf("corrections at %v, want %v", at, want)
	}

	s = newSession("/w")
	s.edit("/w/d.go", "x", "y")
	q := s.said("queued, the person's by its turn flag alone", trace.OriginPerson, trace.SignalNone)
	s.steps[q].Queued = true
	s.edit("/w/e.go", "x", "y")
	s.said("no, typed on a version with no marks", trace.OriginUnknown, trace.SignalNone)
	s.add(trace.Step{Kind: trace.Text, Text: "Keeping d."})
	s.said("[Request interrupted by user]", trace.OriginUnknown, trace.SignalInterrupt)
	if es := only(t, Detect(s.steps, Options{Pushback: func(text string) bool { return text[:2] == "no" }}), Correction); len(es) != 0 {
		t.Errorf("an unmarked line in a session with no marks spent nothing: %+v", es)
	}
}

// TestCorrection_AQueuedPromptDeliveredAgainIsReadOnce: a queued prompt and
// the first later line of the same words are one prompt, typed and then
// delivered, whatever the agent did between; the same words once more are a
// new pushback.
func TestCorrection_AQueuedPromptDeliveredAgainIsReadOnce(t *testing.T) {
	s := newSession("/w")
	s.edit("/w/a.go", "x", "y")
	q := s.said("no, keep the old name", trace.OriginPerson, trace.SignalNone)
	s.steps[q].Queued = true
	s.edit("/w/c.go", "x", "y")
	s.said("no, keep the old name", trace.OriginPerson, trace.SignalNone)
	s.edit("/w/b.go", "x", "y")
	again := s.said("no, keep the old name", trace.OriginPerson, trace.SignalNone)
	q2 := s.said("no, rename it", trace.OriginPerson, trace.SignalNone)
	s.steps[q2].Queued = true
	s.edit("/w/e.go", "x", "y")
	s.said("something else", trace.OriginPerson, trace.SignalNone) // ends the wait: no delivery came
	s.edit("/w/f.go", "x", "y")
	later := s.said("no, rename it", trace.OriginPerson, trace.SignalNone)
	es := only(t, Detect(s.steps, Options{Pushback: func(text string) bool { return text[:2] == "no" }}), Correction)
	if len(es) != 3 || es[0].To != q || es[1].To != again || es[2].To != later {
		t.Errorf("corrections %+v", es)
	}
}

// TestCorrection_AQuotedMessageIsNoScope: quoted text in a command, such as a
// commit message holding a slash, is not a path in the key, even when it
// starts with a directory the session knows.
func TestCorrection_AQuotedMessageIsNoScope(t *testing.T) {
	s := newSession("/w")
	s.read("/w/auth/login.go")
	id := s.call(trace.CallStep{Tool: "shell", Class: trace.ActExec, Command: `git commit -m "auth/login: update the flow"`})
	s.result(id, trace.ResultStep{Failed: true, Denied: trace.DeniedByRule})
	es := only(t, Detect(s.steps, Options{}), Correction)
	if len(es) != 1 || es[0].Key.Scope != (Scope{}) {
		t.Errorf("corrections %+v", es)
	}
}

// TestSelfRevert_OneEpisodePerRevertingEdit: an edit that undoes two earlier
// edits is one episode, at the later one; a path written two ways is one
// file.
func TestSelfRevert_OneEpisodePerRevertingEdit(t *testing.T) {
	s := newSession("/w")
	s.edit("/w/a.go", "A", "B")
	f2 := s.edit("/w/x/../a.go", "B", "A")
	s.edit("/w/a.go", "A", "B")
	f4 := s.edit("/w/a.go", "B", "A")
	es := only(t, Detect(s.steps, Options{}), SelfRevert)
	if len(es) != 3 {
		t.Fatalf("reverts %+v", es)
	}
	if es[0].To != f2 || es[2].To != f4 || es[2].From != f4-3 {
		t.Errorf("reverts %+v: want the first at %d and the last at %d, from the edit at %d", es, f2, f4, f4-3)
	}
}

// TestSelfRevert_AnEditOfTwoChangesIsOneEpisode: one edit whose two changes
// each undo an earlier edit is one episode, from the edit its first change
// undoes; an edit in another file with the same texts, and one that takes
// out text an earlier edit only added, undo nothing. Break: go on to the
// next change after the first that undoes one.
func TestSelfRevert_AnEditOfTwoChangesIsOneEpisode(t *testing.T) {
	s := newSession("/w")
	f1 := s.edit("/w/a.go", "A", "B")
	s.edit("/w/b.go", "C", "D")
	id := s.call(trace.CallStep{Tool: "edit", Class: trace.ActEdit, Paths: []string{"/w/a.go", "/w/b.go"},
		Changes: []trace.Change{{Path: "/w/a.go", Old: "B", New: "A"}, {Path: "/w/b.go", Old: "D", New: "C"}}})
	end := s.result(id, trace.ResultStep{Output: "ok"})
	es := only(t, Detect(s.steps, Options{}), SelfRevert)
	if len(es) != 1 || es[0].From != f1-1 || es[0].To != end {
		t.Errorf("reverts %+v: want one, from the edit at %d to %d", es, f1-1, end)
	}

	s = newSession("/w")
	s.edit("/w/a.go", "A", "B")
	s.edit("/w/b.go", "B", "A")
	s.edit("/w/c.go", "", "new text")
	s.edit("/w/c.go", "new text", "")
	if es := only(t, Detect(s.steps, Options{}), SelfRevert); len(es) != 0 {
		t.Errorf("another file's edit, or an addition taken out, read as a revert: %+v", es)
	}
}

// TestW8A4_RevertsCostOneLookUpAChange (W8-A4): reverts compared every
// change with every one before it, cleaning two paths each time: 20,000
// passed edits were 200 million comparisons, tens of seconds. It finds an
// edit's inverse by its file and texts in a map, and the last edit here still
// finds the one it undoes, 19,999 edits back. The bound is a hundred times
// what the look-ups take on the slowest runner seen, and a hundredth of the
// quadratic walk. Break: walk prior for every change.
func TestW8A4_RevertsCostOneLookUpAChange(t *testing.T) {
	const n = 20000
	s := newSession("/w")
	first := s.edit("/w/a.go", "start", "changed")
	for i := 1; i < n; i++ {
		s.edit("/w/pkg/f"+strconv.Itoa(i%500)+".go", "old "+strconv.Itoa(i), "new "+strconv.Itoa(i))
	}
	last := s.edit("/w/./a.go", "changed", "start")
	v := view(s.steps, "/w")
	began := time.Now()
	es := reverts(v)
	if took := time.Since(began); took > 2*time.Second {
		t.Errorf("reverts over %d edits took %v, want under 2s", n+1, took)
	}
	if len(es) != 1 || es[0].From != first-1 || es[0].To != last {
		t.Errorf("reverts %+v: want one, from the edit at %d to %d", es, first-1, last)
	}
}

// TestRetryLoop_ShortOutputsAndSubagents: failures too short to fingerprint
// are the same failure only when their outputs are the same, and a subagent's
// act ends a run.
func TestRetryLoop_ShortOutputsAndSubagents(t *testing.T) {
	s := newSession("/w")
	s.exec("tool go", "FAIL", false)
	s.exec("tool go", "Killed", false)
	s.exec("tool go", "Aborted", false)
	if es := only(t, Detect(s.steps, Options{}), RetryLoop); len(es) != 0 {
		t.Errorf("different short outputs read as a loop: %+v", es)
	}

	s = newSession("/w")
	for range 3 {
		s.exec("tool go", "FAIL", false)
	}
	if es := only(t, Detect(s.steps, Options{}), RetryLoop); len(es) != 1 {
		t.Errorf("the same short output three times: %+v", es)
	}

	s = newSession("/w")
	s.exec("tool go", "FAIL", false)
	s.exec("tool go", "FAIL", false)
	s.steps[len(s.steps)-2].Sidechain = true
	s.steps[len(s.steps)-1].Sidechain = true
	s.exec("tool go", "FAIL", false)
	if es := only(t, Detect(s.steps, Options{}), RetryLoop); len(es) != 0 {
		t.Errorf("a subagent's act lengthened a run: %+v", es)
	}
}
