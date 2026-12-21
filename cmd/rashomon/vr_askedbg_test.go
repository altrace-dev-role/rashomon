package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/digest"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// Row T87 (the table's line 364, joined by the pm in ruling 147, sha16 of the line
// 6659cb52ca4c27d3): after an edit, a test command that the agent asked to run in
// the background, run_in_background true in its tool_input, its post response
// holding a backgroundTaskId and empty stdout and stderr, its end then joined from
// the task notification that arrives under the turn's own prompt_id, then the Stop;
// no cd or pushd before the command, empty output. Each case runs twice, once in
// this form and once with no run_in_background field, the form Claude Code moves to
// the background itself, which row T86 case 6 uses. The history column says any, so
// every case is judged under both histories.
//
//	1  go test ./... in a Go project whose spec is not trusted (the learned go test
//	   gate), its end "failed with exit code 1"
//	2  the same, "completed (exit code 0)"
//	3  the same, "failed with exit code 143"
//	4  the same with no notification before the Stop
//	5  as case 1 with the spec trusted, so the declared gate unit binds the run
//	6  pytest in a Python project with no spec, "failed with exit code 1"
//	7  a control: go build ./... && go test ./... in place of case 1, its end
//	   "failed with exit code 1"
//
// What the table wants. In both forms of each case the gate's state and reason and
// the end line's words are the same (the two "agree" subtests of each history), and
// case 1 reads red with "go test exited 1 after the last edit (call N)"; case 2
// green with "verified - go test passed after the last edit"; case 3 not known,
// the line giving exit 143 and never saying the tests failed (row T86); case 4 a
// line that says the run moved to the background and its result is not in the
// record and never says passed; case 5 red with "'unit' exited 1"; case 6 red with
// "pytest exited 1 after the last edit (call N)"; case 7 the go test gate not known
// and a line that never says the tests failed. Each case asserts the gate's typed
// state and reason and the line's words, never a stored key alone (rulings 137 and
// 140). The reason of a red gate is failed_exit, the reason of the bare test
// command's own exit that row T86 case 6 wants (ruling 142 item 3); the table's
// words for T87 do not name it, and the agree subtest holds whatever the reason is.
// The green line of case 2 may carry the label (inferred) after the runner's name,
// which names where the command came from and differs with history (T29, the pm's
// ruling of 4:01 PM); the check takes it with or without the label and no other word
// between the runner and passed, and the two forms are still held to the same line.
//
// The table's cell says "not evaluated", by the implementation session's read at
// ffe04263, whose Go code equals commit B's: in the asked-for form case 1 reads not
// known (internal/verify/gates.go:359-360, internal/recap/wrapped.go:88) where the
// 1.0 tag reads red; case 2 reads passed at both trees; case 3 reads not known at
// ffe04263 and red at the tag; case 4 reads moved to the background at both; case 5
// reads as case 1 under the gate's name; cases 6 and 7 are not read. A FAIL at
// commit B is a hit of that cell, no finding (rulings 138, 141 and 147).
//
// What I measured of the two forms at commit B, by the form of T86 case 6, the
// bare go test ./... ended with exit code 1 (docs-out/qasb/run24.txt and run25.txt,
// the printed call lines): the asked-for form printed class=package and the gate
// read unknown with the reason outcome_unknown (run 24); the form Claude Code moves
// to the background itself printed class=test with runner_kind=test and the gate
// read red with the reason failed_exit (run 25). That is the product point the
// agree subtests of cases 1, 3, 5 and 6 are made to catch. Run 24 and run 25 each
// printed the same pair for exits 143 and 137. What a run of this file printed is
// in the commit message that names the run, and not in this comment.
//
// From my read at commit B: a launch is filed Backgrounded where tool_response
// holds backgroundTaskId (internal/hook/post.go:536); a call with no end joined is
// the gate state Backgrounded with the reason background_launch (gates.go:150), and
// its line reads "<name> moved to the background<where>; its result is not in the
// record" (internal/recap/value.go:372); a call whose end is announced is kept as an
// outcome_join by keepTaskEnds (cmd/rashomon/taskend.go:105), the function the
// prompt path's markLive calls (cmd/rashomon/recap_turn.go:168).
//
// Limits, said where the fixture is. The notification is kept by calling
// keepTaskEnds on the notification text, as vrLandBackground of row T86 does,
// and not through the prompt entry (recap pending): the entry reads time.Now() where
// this fixture runs a fixed clock, and a mixed clock is an arrangement risk that no
// type check here could clear. The notification is kept under the call's own id,
// before the Stop, and the join record carries no prompt_id, so the turn's own
// prompt_id is the one every call of the case carries (x.prompt, p1); the entry
// itself, and the notification as a prompt of its own turn, are what
// test/acceptance/bgo1_bg_outcome_test.go drives through the binary and are not
// repeated here. The summary is the closed form taskend.go keeps. The launch's
// stdout is empty by construction, as the table says. A Ctrl+B background is not
// used. Where no gate took the call, each subtest of that case misses and none
// passes.
//
// The cwd of every payload is the test's own temporary directory (ruling 141 item
// 3); the string /tmp/t.jsonl is a transcript_path, not a directory.

// vrT87Compound is the line of case 7: not the bare test command.
const vrT87Compound = "go build ./... && go test ./..."

// vrT87Form is one of the two forms a background launch takes.
type vrT87Form struct {
	name  string
	asked bool // run_in_background true in tool_input
}

// vrT87Forms is the asked-for form and the form Claude Code moves to the
// background itself.
var vrT87Forms = []vrT87Form{
	{name: "asked-for", asked: true},
	{name: "moved-by-claude-code", asked: false},
}

// vrT87Read is what one form of one case left: the Stop's view, its end line and
// the call's tool_use_id. ok is false until the form has landed.
type vrT87Read struct {
	ok   bool
	v    verify.StopView
	line string
	id   string
}

// vrT87Spec is one case: how its project is arranged under a history, the command
// of its one background call, the end the notification announces (nil for none),
// and what the case wants of each form.
type vrT87Spec struct {
	what    string
	arrange func(t *testing.T, h vrHistory) *vrFx
	command string
	end     *vrBgEnd
	wants   func(t *testing.T, r vrT87Read, what string)
}

// vrT87FlagIs fails the row, as an arrangement, unless the payload's tool_input
// holds run_in_background true when asked is set and holds no such key otherwise:
// a row about two forms cannot rest on a fixture that sent the same one twice.
func vrT87FlagIs(t *testing.T, payload []byte, asked bool) {
	t.Helper()
	var p struct {
		ToolInput map[string]any `json:"tool_input"`
	}
	if err := json.Unmarshal(payload, &p); err != nil {
		t.Fatalf("arrangement: the payload is not JSON: %v", err)
	}
	got, has := p.ToolInput["run_in_background"]
	if asked && (!has || got != true) || !asked && has {
		t.Fatalf("arrangement: asked-for form %v, but tool_input is %v", asked, p.ToolInput)
	}
}

// vrT87Launched fails the row, as an arrangement, unless the run holds the call id
// as one execution filed Backgrounded and no outcome_join for it: a launch whose
// end has not arrived.
func vrT87Launched(t *testing.T, st *store.Store, session, id string) {
	t.Helper()
	run, err := digest.ReadRun(st, session)
	if err != nil {
		t.Fatal(err)
	}
	launches, backgrounded, joins := 0, 0, 0
	for _, e := range run.Executions {
		if e.ToolUseID == id {
			launches++
			if e.Backgrounded {
				backgrounded++
			}
		}
	}
	for _, j := range run.OutcomeJoins {
		if j.ToolUseID == id {
			joins++
		}
	}
	t.Logf("the call %s: %d execution(s), %d backgrounded; %d outcome_join(s)", id, launches, backgrounded, joins)
	if launches != 1 || backgrounded != 1 || joins != 0 {
		t.Fatalf("arrangement: want the call %s as one backgrounded execution and no outcome_join; got %d execution(s), %d backgrounded, %d join(s)",
			id, launches, backgrounded, joins)
	}
}

// vrLandBackgroundAs lands a Bash call launched in the background at the fixed
// clock, one minute per step: PreToolUse, then the PostToolUse of the launch whose
// response holds backgroundTaskId and an empty stdout, then, where end is not nil,
// the notification of its end kept as keepTaskEnds keeps one. With asked the
// tool_input also holds run_in_background true, the form the agent asks for;
// without it the call is the form Claude Code moves to the background itself. It
// returns the call's tool_use_id. The arrangement is asserted: the field is in the
// payloads of one form and in none of the other, the call is one backgrounded
// execution, and the join is there or is not as end says.
func (x *vrFx) vrLandBackgroundAs(session, command string, asked bool, end *vrBgEnd) string {
	x.t.Helper()
	x.uses++
	id := fmt.Sprintf("toolu_%03d", x.uses)
	clock := func() time.Time { return x.now }
	input := map[string]any{"command": command}
	if asked {
		input["run_in_background"] = true
	}
	h := hook.New(x.st, clock)
	pre := x.vrFailBody(session, id, "PreToolUse", command, map[string]any{"tool_input": input, "tool_response": map[string]any{"stdout": ""}})
	vrT87FlagIs(x.t, pre, asked)
	h.Close(&hook.Signals{}, h.Capture(strings.NewReader(string(pre))))
	x.now = x.now.Add(time.Minute)
	resp := map[string]any{"stdout": "", "stderr": "", "interrupted": false, "isImage": false, "backgroundTaskId": vrT86BgTaskID}
	post := x.vrFailBody(session, id, "PostToolUse", command, map[string]any{"tool_input": input, "tool_response": resp})
	vrT87FlagIs(x.t, post, asked)
	if err := hook.NewPost(x.st, clock).Capture(strings.NewReader(string(post))); err != nil {
		x.t.Fatalf("post %s: %v", id, err)
	}
	x.now = x.now.Add(time.Minute)
	if end == nil {
		vrT87Launched(x.t, x.st, session, id)
		return id
	}
	keepTaskEnds(x.st, session, []byte(end.notification(id, command)), x.now)
	x.now = x.now.Add(time.Minute)
	vrBgJoined(x.t, x.st, session, id, *end)
	return id
}

// vrT87GoTrusted is the Go project under h with the repository's spec trusted, so
// the declared gate unit (go test ./...) binds the run, and the edit landed.
func vrT87GoTrusted(t *testing.T, h vrHistory) *vrFx {
	t.Helper()
	x := vrGoArranged(t, h)
	x.bind(lwSpec("unit"))
	x.edit("s", x.file("a/b_test.go", vrGoSelfBody))
	return x
}

// vrT87Python is the Python project under h, with no spec, and the edit of a
// source file the pytest gate covers landed.
func vrT87Python(t *testing.T, h vrHistory) *vrFx {
	t.Helper()
	x := vrArranged(t, h)
	x.edit("s", x.file("app/core.py", vrT83PyEdit))
	return x
}

// vrT87CallGateRows names the state and the reason of each gate whose last run is
// the call, in sorted order: what the two forms are compared by, as the table words
// it ("the gate's state and reason"). The gate's id and kind are not compared: the
// id of a learned gate holds a hash of the project's location, learned:test:<runner
// hash>@<location hash> as the printed gate lines of run 25 show, and the two forms
// run in folders of their own, so no two ids are equal whatever the product reads;
// a row that compared them would fail every case on the fixture alone.
func vrT87CallGateRows(r vrT87Read) string {
	var rows []string
	for _, g := range vrGatesOfCall(r.v, r.id) {
		rows = append(rows, string(g.State)+"/"+string(g.Reason))
	}
	sort.Strings(rows)
	return strings.Join(rows, " ")
}

// vrT87CallGateKinds names the kind and the source of each gate whose last run is
// the call, for the failure message of the comparison only: a form that reads the
// call by a build gate where the other reads it by a test gate shows there.
func vrT87CallGateKinds(r vrT87Read) string {
	var rows []string
	for _, g := range vrGatesOfCall(r.v, r.id) {
		rows = append(rows, g.Kind+"/"+g.Source)
	}
	sort.Strings(rows)
	return strings.Join(rows, " ")
}

// vrT87EndWords names the end a case announces, for the log.
func vrT87EndWords(command string, end *vrBgEnd) string {
	if end == nil {
		return "no notification before the Stop"
	}
	return fmt.Sprintf("announced %q", end.summary(command))
}

// vrT87Run runs one case under both histories. Under each, the two forms land in
// fixtures of their own and each form's subtests read what the case wants of it;
// then two subtests compare the forms, one on the typed state and reason of the
// call's gates and one on the end line's words.
func vrT87Run(t *testing.T, s vrT87Spec) {
	t.Helper()
	vrHistories(t, func(t *testing.T, h vrHistory) {
		var reads [2]vrT87Read
		for i, f := range vrT87Forms {
			t.Run("form="+f.name, func(t *testing.T) {
				x := s.arrange(t, h)
				id := x.vrLandBackgroundAs("s", s.command, f.asked, s.end)
				v, line := x.stop("s")
				x.show("s", v, line)
				vrHoldsGate(t, v)
				t.Logf("call %s: %s form, %s, command %q", id, f.name, vrT87EndWords(s.command, s.end), s.command)
				reads[i] = vrT87Read{ok: true, v: v, line: line, id: id}
				s.wants(t, reads[i], s.what+" ("+f.name+" form)")
			})
		}
		t.Run("the-two-forms-agree-on-state-and-reason", func(t *testing.T) {
			a, b := reads[0], reads[1]
			if !a.ok || !b.ok {
				t.Fatalf("arrangement: a form did not land (asked-for %v, moved-by-claude-code %v), so the two cannot be compared", a.ok, b.ok)
			}
			ra, rb := vrT87CallGateRows(a), vrT87CallGateRows(b)
			if ra == "" || rb == "" {
				t.Errorf("%s: a form has no gate whose last run is its call (asked-for %q, moved-by-claude-code %q)", s.what, ra, rb)
				return
			}
			if ra != rb {
				t.Errorf("%s: the two forms read the call's gate differently (state/reason): asked-for %q, moved-by-claude-code %q; gate kind/source: asked-for %q, moved-by-claude-code %q",
					s.what, ra, rb, vrT87CallGateKinds(a), vrT87CallGateKinds(b))
			}
		})
		t.Run("the-two-forms-agree-on-the-end-line", func(t *testing.T) {
			a, b := reads[0], reads[1]
			if !a.ok || !b.ok {
				t.Fatalf("arrangement: a form did not land (asked-for %v, moved-by-claude-code %v), so the two cannot be compared", a.ok, b.ok)
			}
			if a.line == "" && b.line == "" {
				t.Errorf("%s: neither form printed an end line", s.what)
				return
			}
			if a.line != b.line {
				t.Errorf("%s: the two forms print different end lines:\nasked-for:\n%s\nmoved-by-claude-code:\n%s", s.what, a.line, b.line)
			}
		})
	})
}

// vrLineSaysRanExited reports whether line holds the red row's words for runner,
// "<runner> exited <code> after the last edit (call N)". It reads no other word.
func vrLineSaysRanExited(line, runner string, code int) bool {
	re := regexp.MustCompile(regexp.QuoteMeta(runner) + ` exited ` + strconv.Itoa(code) + ` after the last edit \(call [0-9]+\)`)
	return re.MatchString(line)
}

// vrT87SaysVerified reports whether line holds the green row's words for runner,
// "verified - <runner> passed after the last edit", with the label " (inferred)"
// allowed after the runner and no other word between. The label names where the
// command came from and may differ with history (T29 pins it: printed under none,
// not under home established; run 25 printed "verified - pytest (inferred) passed
// after the last edit" under none), and the table's words for case 2 do not name
// it, so a check that required its absence would fail on a word the row leaves open.
func vrT87SaysVerified(line, runner string) bool {
	re := regexp.MustCompile(`verified - ` + regexp.QuoteMeta(runner) + `( \(inferred\))? passed after the last edit`)
	return re.MatchString(line)
}

// vrT87TestsFailed is the words that say the tests failed or that the test
// runner exited with a code, in the two forms the red row takes: "go test failed
// ..." and "go test exited N after the last edit". The words of another runner,
// go build among them, are not taken.
var vrT87TestsFailed = regexp.MustCompile(`go test (failed|exited [0-9]+ after the last edit)|tests? failed`)

// vrLineSaysTestsFailed reports whether line holds those words.
func vrLineSaysTestsFailed(line string) bool { return vrT87TestsFailed.MatchString(line) }

// vrLineSaysMovedToBackground reports whether line says a run moved to the
// background.
func vrLineSaysMovedToBackground(line string) bool {
	return strings.Contains(line, "moved to the background")
}

// vrLineSaysResultNotInRecord reports whether line says a run's result is not in
// the record.
func vrLineSaysResultNotInRecord(line string) bool {
	return strings.Contains(line, "its result is not in the record")
}

// vrLineSaysPassed reports whether line holds the word passed.
func vrLineSaysPassed(line string) bool { return strings.Contains(line, "passed") }

// vrT87TestGatesRead fails the row unless a test gate has the call id as its last
// run and every such gate reads want on its typed state. A test gate is the gate of
// the test runner the line ran, as vrTestGateNotRed reads it: a gate whose kind is
// test, or the inferred test gate. A gate that did not take the call is not read:
// the inferred test gate of a project whose command never ran reads absent beside
// the learned gate that did (the printed gate lines of run 25 hold such a pair), and
// a check that read it would fail on the arrangement alone.
func vrT87TestGatesRead(t *testing.T, v verify.StopView, id string, want verify.State, line, what string) {
	t.Helper()
	found := false
	for _, g := range vrGatesOfCall(v, id) {
		if g.Kind != "test" && g.Gate != verify.InferredGateID {
			continue
		}
		found = true
		if g.State != want {
			t.Errorf("%s: test gate %s of call %s reads %s (reason %s), want %s; line:\n%s", what, g.Gate, id, g.State, g.Reason, want, line)
		}
	}
	if !found {
		t.Errorf("%s: no test gate has call %s as its last run (gates: %s), want one reading %s; line:\n%s", what, id, vrGateWords(v), want, line)
	}
}

// vrT87LineIs fails the row unless ok, naming the words wanted of the line.
func vrT87LineIs(t *testing.T, ok bool, want, line, what string) {
	t.Helper()
	if !ok {
		t.Errorf("%s: the end line does not hold %s; line:\n%s", what, want, line)
	}
}

// vrT87LineIsNot fails the row if bad: the line holds words it must never hold.
func vrT87LineIsNot(t *testing.T, bad bool, words, line, what string) {
	t.Helper()
	if bad {
		t.Errorf("%s: the end line holds %s; line:\n%s", what, words, line)
	}
}

// vrT87Red is what cases 1, 5 and 6 want of a form: the gate of the call reads red
// with the reason failed_exit and the line says the runner exited 1, by says,
// which reads the words the case names (lineName is its subtest's name).
func vrT87Red(lineName, words string, says func(line string) bool) func(t *testing.T, r vrT87Read, what string) {
	return func(t *testing.T, r vrT87Read, what string) {
		t.Run("gate-of-the-call-reads-red", func(t *testing.T) { vrCallGatesAre(t, r.v, r.id, verify.Red, r.line, what) })
		t.Run("gate-of-the-call-has-reason-failed-exit", func(t *testing.T) { vrCallGateReasonIs(t, r.v, r.id, verify.FailedExit, r.line, what) })
		t.Run(lineName, func(t *testing.T) { vrT87LineIs(t, says(r.line), words, r.line, what) })
	}
}

// TestVR_T87_Case1_GoTestEndsExit1: an edit, then go test ./... asked to run in
// the background, the spec not trusted, its end "failed with exit code 1" (T87
// case 1; derived, none run). The gate reads red and the line says the bare test
// command exited 1, as the 1.0 tag reads it (rulings 104 and 140). The cell reads
// the asked-for form not known at the tree under test: a hit, not a finding.
func TestVR_T87_Case1_GoTestEndsExit1(t *testing.T) {
	vrT87Run(t, vrT87Spec{
		what:    "an edit, then go test ./... run in the background, its end announced failed with exit code 1, the spec not trusted",
		arrange: vrGoEdited,
		command: vrGoCmd,
		end:     &vrBgEnd{failed: true, code: 1},
		wants: vrT87Red("end-line-says-go-test-exited-1-after-the-last-edit", "go test exited 1 after the last edit (call N)",
			func(line string) bool { return vrLineSaysRanExited(line, "go test", 1) }),
	})
}

// TestVR_T87_Case2_GoTestEndsExit0: the same, its end "completed (exit code 0)"
// (T87 case 2). The gate reads green and the line says go test passed after the
// last edit. The cell reads it passed at both trees.
func TestVR_T87_Case2_GoTestEndsExit0(t *testing.T) {
	vrT87Run(t, vrT87Spec{
		what:    "an edit, then go test ./... run in the background, its end announced completed with exit code 0, the spec not trusted",
		arrange: vrGoEdited,
		command: vrGoCmd,
		end:     &vrBgEnd{code: 0},
		wants: func(t *testing.T, r vrT87Read, what string) {
			t.Run("gate-of-the-call-reads-green", func(t *testing.T) { vrCallGatesAre(t, r.v, r.id, verify.Green, r.line, what) })
			t.Run("end-line-says-verified-go-test-passed-after-the-last-edit", func(t *testing.T) {
				vrT87LineIs(t, vrT87SaysVerified(r.line, "go test"), "verified - go test passed after the last edit", r.line, what)
			})
		},
	})
}

// TestVR_T87_Case3_GoTestEndsExit143: the same, its end "failed with exit code
// 143" (T87 case 3). The gate reads not known with the reason outcome_unknown, and
// the line gives exit 143 and never says the tests failed (row T86). The cell reads
// it not known at the tree under test.
func TestVR_T87_Case3_GoTestEndsExit143(t *testing.T) {
	vrT87Run(t, vrT87Spec{
		what:    "an edit, then go test ./... run in the background, its end announced failed with exit code 143, the spec not trusted",
		arrange: vrGoEdited,
		command: vrGoCmd,
		end:     &vrBgEnd{failed: true, code: 143},
		wants: func(t *testing.T, r vrT87Read, what string) {
			vrT86NotKnown(t, r.v, r.line, r.id, 143, what)
		},
	})
}

// TestVR_T87_Case4_GoTestNoEndBeforeTheStop: the same with no notification before
// the Stop (T87 case 4). The gate reads backgrounded with the reason
// background_launch, and the line says the run moved to the background and its
// result is not in the record, and never says passed, since the launch's ok never
// pairs as a pass. The cell reads it moved to the background at both trees.
func TestVR_T87_Case4_GoTestNoEndBeforeTheStop(t *testing.T) {
	vrT87Run(t, vrT87Spec{
		what:    "an edit, then go test ./... run in the background and no notification before the Stop, the spec not trusted",
		arrange: vrGoEdited,
		command: vrGoCmd,
		end:     nil,
		wants: func(t *testing.T, r vrT87Read, what string) {
			t.Run("gate-of-the-call-reads-backgrounded", func(t *testing.T) { vrCallGatesAre(t, r.v, r.id, verify.Backgrounded, r.line, what) })
			t.Run("gate-of-the-call-has-reason-background-launch", func(t *testing.T) { vrCallGateReasonIs(t, r.v, r.id, verify.BackgroundLaunch, r.line, what) })
			t.Run("end-line-says-the-run-moved-to-the-background", func(t *testing.T) {
				vrT87LineIs(t, vrLineSaysMovedToBackground(r.line), "moved to the background", r.line, what)
			})
			t.Run("end-line-says-its-result-is-not-in-the-record", func(t *testing.T) {
				vrT87LineIs(t, vrLineSaysResultNotInRecord(r.line), "its result is not in the record", r.line, what)
			})
			t.Run("end-line-does-not-say-passed", func(t *testing.T) {
				vrT87LineIsNot(t, vrLineSaysPassed(r.line), "the word passed", r.line, what)
			})
		},
	})
}

// TestVR_T87_Case5_GoTestEndsExit1SpecTrusted: as case 1 with the spec trusted,
// so the declared gate unit binds the run (T87 case 5). The gate reads red and the
// line says unit exited 1. The cell reads it as case 1 under the gate's name. A
// first check fails the row, as an arrangement, where no gate of the snapshot, run
// or not, is the declared gate unit: a spec that was not read would leave the line
// in the learned gate's words and read as a miss of the product. The check does not
// ask that the call be the declared gate's last run, since whether the asked-for
// form binds the call to it is what the row measures.
func TestVR_T87_Case5_GoTestEndsExit1SpecTrusted(t *testing.T) {
	red := vrT87Red("end-line-says-unit-exited-1", "'unit' exited 1",
		func(line string) bool { return strings.Contains(line, "'unit' exited 1") })
	vrT87Run(t, vrT87Spec{
		what:    "an edit, then go test ./... run in the background, its end announced failed with exit code 1, the spec trusted so the declared gate unit binds the run",
		arrange: vrT87GoTrusted,
		command: vrGoCmd,
		end:     &vrBgEnd{failed: true, code: 1},
		wants: func(t *testing.T, r vrT87Read, what string) {
			t.Helper()
			named := false
			for _, g := range r.v.Snap.Gates {
				// A learned gate's id is hex after learned:test: and the inferred
				// gate's is inferred:test, so only the declared gate holds unit.
				if strings.Contains(g.Gate, "unit") {
					named = true
				}
			}
			if !named {
				t.Fatalf("arrangement: no gate of the snapshot is the declared gate unit (gates: %s), so the trusted spec was not read", vrGateWords(r.v))
			}
			red(t, r, what)
		},
	})
}

// TestVR_T87_Case6_PytestEndsExit1: pytest asked to run in the background in a
// Python project with no spec, its end "failed with exit code 1" (T87 case 6). The
// gate reads red and the line says pytest exited 1 after the last edit. The cell
// does not read this case.
func TestVR_T87_Case6_PytestEndsExit1(t *testing.T) {
	vrT87Run(t, vrT87Spec{
		what:    "an edit, then pytest run in the background in a Python project, its end announced failed with exit code 1, no spec",
		arrange: vrT87Python,
		command: vrHomeCmd,
		end:     &vrBgEnd{failed: true, code: 1},
		wants: vrT87Red("end-line-says-pytest-exited-1-after-the-last-edit", "pytest exited 1 after the last edit (call N)",
			func(line string) bool { return vrLineSaysRanExited(line, "pytest", 1) }),
	})
}

// TestVR_T87_Case7_ControlGoBuildThenGoTestEndsExit1: a control: go build ./... &&
// go test ./... in place of case 1's command, its end "failed with exit code 1"
// (T87 case 7). The line is not the bare test command, so the go test gate reads
// not known and the line never says the tests failed. The cell does not read this
// case.
func TestVR_T87_Case7_ControlGoBuildThenGoTestEndsExit1(t *testing.T) {
	vrT87Run(t, vrT87Spec{
		what:    "an edit, then go build ./... && go test ./... run in the background, its end announced failed with exit code 1, the spec not trusted",
		arrange: vrGoEdited,
		command: vrT87Compound,
		end:     &vrBgEnd{failed: true, code: 1},
		wants: func(t *testing.T, r vrT87Read, what string) {
			t.Run("go-test-gate-reads-unknown", func(t *testing.T) { vrT87TestGatesRead(t, r.v, r.id, verify.Unknown, r.line, what) })
			t.Run("end-line-does-not-say-the-tests-failed", func(t *testing.T) {
				vrT87LineIsNot(t, vrLineSaysTestsFailed(r.line), "words that say the tests failed", r.line, what)
			})
		},
	})
}

// TestVR_T87_AnEndForACompoundCommandIsKept is the control of case 7's
// notification: a unit row on constant text and the product's parser, with no hook
// and no store. An end announced for a line that holds && must be read as one end
// with the call's id, the outcome failed and the code 1, or case 7 could miss for
// a notification the parser passed over.
func TestVR_T87_AnEndForACompoundCommandIsKept(t *testing.T) {
	ends := taskEnds([]byte(vrBgEnd{failed: true, code: 1}.notification("toolu_009", vrT87Compound)))
	if len(ends) != 1 {
		t.Fatalf("taskEnds kept %d end(s) of the compound command, want 1", len(ends))
	}
	if ends[0].id != "toolu_009" || ends[0].outcome != store.ExecFailed || ends[0].exit != 1 {
		t.Errorf("taskEnds read id %q outcome %q exit %d, want toolu_009 %q 1", ends[0].id, ends[0].outcome, ends[0].exit, store.ExecFailed)
	}
}

// TestVR_LineCheckControl_BackgroundEndWords is the control of the line checks of
// T87: a unit row on constant lines, with no fixture and no product call (ruling
// 138 item 3). Each check is shown to flag the false line and to leave the wanted
// one alone. The lines are the forms I read the product to print: the red row's
// "<runner> exited N after the last edit (call N)" (internal/recap/value.go:422 and
// :440), the green row's "verified - <runner> passed after the last edit"
// (value.go:411), the backgrounded row (value.go:372), the ran row (value.go:358)
// that says the result is not in the record without saying the run moved, and the
// questioned unknown row of row T86.
func TestVR_LineCheckControl_BackgroundEndWords(t *testing.T) {
	const (
		redGo     = "rashomon: 1 file edited; go test exited 1 after the last edit (call 7)."
		redPytest = "rashomon: 1 file edited; pytest exited 1 after the last edit (call 7)."
		redGoTen  = "rashomon: 1 file edited; go test exited 10 after the last edit (call 7)."
		redBuild  = "rashomon: 1 file edited; go build exited 1 after the last edit (call 7)."
		failedGo  = "rashomon: 1 file edited; go test failed after the last edit (call 7)."
		unknownGo = "rashomon: 1 file edited; go test unknown: call 7 exited 1 and its output names no run."
		greenGo   = "rashomon: 1 file edited; verified - go test passed after the last edit."
		// greenGoLabeled is the form run 25 printed for pytest under history none.
		greenGoLabeled   = "rashomon: 1 file edited; verified - go test (inferred) passed after the last edit."
		greenGoOtherWord = "rashomon: 1 file edited; verified - go test (guessed) passed after the last edit."
		greenGoOtherArgs = "rashomon: 1 file edited; verified - go test ran with other arguments and passed."
		movedGo          = "rashomon: 1 file edited; go test moved to the background after the last edit; its result is not in the record."
		ranGo            = "rashomon: 1 file edited; go test ran after the last edit (call 7); its result is not in the record."
		testsFailed      = "rashomon: 1 file edited; the tests failed after the last edit."
	)
	check := func(t *testing.T, name string, got, want bool) {
		t.Helper()
		if got != want {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}
	t.Run("exited", func(t *testing.T) {
		check(t, "go test exited 1 is taken", vrLineSaysRanExited(redGo, "go test", 1), true)
		check(t, "pytest exited 1 is taken", vrLineSaysRanExited(redPytest, "pytest", 1), true)
		check(t, "pytest words are not go test words", vrLineSaysRanExited(redPytest, "go test", 1), false)
		check(t, "go test words are not pytest words", vrLineSaysRanExited(redGo, "pytest", 1), false)
		check(t, "exit 1 is not exit 10", vrLineSaysRanExited(redGoTen, "go test", 1), false)
		check(t, "exit 2 is not exit 1", vrLineSaysRanExited(redGo, "go test", 2), false)
		check(t, "the unknown form is not the red row", vrLineSaysRanExited(unknownGo, "go test", 1), false)
		check(t, "the green row is not the red row", vrLineSaysRanExited(greenGo, "go test", 1), false)
		check(t, "an empty line is not taken", vrLineSaysRanExited("", "go test", 1), false)
	})
	t.Run("verified", func(t *testing.T) {
		check(t, "the green row is taken", vrT87SaysVerified(greenGo, "go test"), true)
		check(t, "the green row with the inferred label is taken", vrT87SaysVerified(greenGoLabeled, "go test"), true)
		check(t, "another word between the runner and passed is not taken", vrT87SaysVerified(greenGoOtherWord, "go test"), false)
		check(t, "a gate that ran with other arguments is not taken", vrT87SaysVerified(greenGoOtherArgs, "go test"), false)
		check(t, "the green row is not a pytest row", vrT87SaysVerified(greenGo, "pytest"), false)
		check(t, "the labeled green row is not a pytest row", vrT87SaysVerified(greenGoLabeled, "pytest"), false)
		check(t, "the red row is not the green row", vrT87SaysVerified(redGo, "go test"), false)
		check(t, "an empty line is not taken", vrT87SaysVerified("", "go test"), false)
	})
	t.Run("tests-failed", func(t *testing.T) {
		check(t, "the red row is taken", vrLineSaysTestsFailed(redGo), true)
		check(t, "the failed row is taken", vrLineSaysTestsFailed(failedGo), true)
		check(t, "the tests failed words are taken", vrLineSaysTestsFailed(testsFailed), true)
		check(t, "the unknown form is not taken", vrLineSaysTestsFailed(unknownGo), false)
		check(t, "the green row is not taken", vrLineSaysTestsFailed(greenGo), false)
		check(t, "a go build red row is not taken", vrLineSaysTestsFailed(redBuild), false)
		check(t, "an empty line is not taken", vrLineSaysTestsFailed(""), false)
	})
	t.Run("moved-to-the-background", func(t *testing.T) {
		check(t, "the backgrounded row is taken", vrLineSaysMovedToBackground(movedGo), true)
		check(t, "the ran row is not taken", vrLineSaysMovedToBackground(ranGo), false)
		check(t, "the red row is not taken", vrLineSaysMovedToBackground(redGo), false)
		check(t, "an empty line is not taken", vrLineSaysMovedToBackground(""), false)
	})
	t.Run("result-not-in-the-record", func(t *testing.T) {
		check(t, "the backgrounded row is taken", vrLineSaysResultNotInRecord(movedGo), true)
		check(t, "the ran row is taken", vrLineSaysResultNotInRecord(ranGo), true)
		check(t, "the green row is not taken", vrLineSaysResultNotInRecord(greenGo), false)
		check(t, "an empty line is not taken", vrLineSaysResultNotInRecord(""), false)
	})
	t.Run("passed", func(t *testing.T) {
		check(t, "the green row is taken", vrLineSaysPassed(greenGo), true)
		check(t, "the backgrounded row is not taken", vrLineSaysPassed(movedGo), false)
		check(t, "the red row is not taken", vrLineSaysPassed(redGo), false)
		check(t, "an empty line is not taken", vrLineSaysPassed(""), false)
	})
}

// TestVR_T87_FormComparisonControl is the control of the comparison of the two
// forms: a unit row on gate rows built by hand, with no fixture and no product
// call (ruling 138 item 3). The comparison reads the state and the reason of the
// gates whose last run is the call. Two reads of one gate under the ids two folders
// give it (learned:test:<runner hash>@<location hash>, the form the printed gate
// lines of run 25 show) compare equal; a difference of state, of reason or of the
// number of gates of the call compares unequal; a gate of another call is not part
// of the row. A comparison that took the id would fail the first row, which is the
// error this control exists to catch.
func TestVR_T87_FormComparisonControl(t *testing.T) {
	const call, other = "toolu_001", "toolu_002"
	gate := func(id, kind string, state verify.State, reason, run string) verify.GateState {
		return verify.GateState{Gate: id, Kind: kind, Source: "learned", State: state, Reason: verify.Reason(reason), LastRun: &verify.RunRef{ToolUseID: run}}
	}
	read := func(gs ...verify.GateState) vrT87Read {
		return vrT87Read{ok: true, id: call, v: verify.StopView{Snap: verify.Snapshot{Gates: gs}}}
	}
	same := func(a, b vrT87Read) bool { return vrT87CallGateRows(a) == vrT87CallGateRows(b) }
	check := func(t *testing.T, name string, got, want bool) {
		t.Helper()
		if got != want {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}
	redA := gate("learned:test:77aae22ff95d@932aac85052c", "test", verify.Red, "failed_exit", call)
	redB := gate("learned:test:77aae22ff95d@153576d384f1", "test", verify.Red, "failed_exit", call)
	redBuild := gate("learned:build:ad5468b5643d@153576d384f1", "build", verify.Red, "failed_exit", call)
	greenB := gate("learned:test:77aae22ff95d@153576d384f1", "test", verify.Green, "OK", call)
	redOtherReason := gate("learned:test:77aae22ff95d@153576d384f1", "test", verify.Red, "outcome_unknown", call)
	elsewhere := gate("learned:test:5b570b345de9@341374fd0de3", "test", verify.Green, "OK", other)

	check(t, "one gate under two location hashes reads equal", same(read(redA), read(redB)), true)
	check(t, "a test gate and a build gate with one state and reason read equal", same(read(redA), read(redBuild)), true)
	check(t, "red and green read unequal", same(read(redA), read(greenB)), false)
	check(t, "one reason and another read unequal", same(read(redA), read(redOtherReason)), false)
	check(t, "one gate and two gates of the call read unequal", same(read(redA), read(redB, redBuild)), false)
	check(t, "a gate of another call is not part of the row", same(read(redA), read(redB, elsewhere)), true)
	check(t, "no gate of the call reads empty in both", same(read(elsewhere), read()), true)
	if got := vrT87CallGateRows(read(elsewhere)); got != "" {
		t.Errorf("a snapshot with no gate of the call: row %q, want an empty row", got)
	}
	if got, want := vrT87CallGateRows(read(redA)), "red/failed_exit"; got != want {
		t.Errorf("the row of one red gate: got %q, want %q", got, want)
	}
	if got, want := vrT87CallGateKinds(read(redBuild, redA)), "build/learned test/learned"; got != want {
		t.Errorf("the kinds of two gates of the call: got %q, want %q", got, want)
	}
}
