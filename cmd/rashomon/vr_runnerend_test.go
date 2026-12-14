package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/digest"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// Row T86 (the table's line 363, joined by the pm; rulings 141 and 142): after an
// edit, a bare test command that the runner did not end on its own, each case one
// hook payload fed through the post hook and then the Stop; the history column
// says any, so every case is judged under both histories.
//
//	1  timeout 60 go test ./... in the foreground, "Exit code 124", empty output
//	2  timeout 60 pytest, the same
//	3  go test ./... run in the background, its end announced "failed with exit
//	   code 143", empty output
//	4  the same with exit code 137
//	5  the same as case 1 with a FAIL line in the output that go test printed for
//	   a package that ended before the timeout
//	6  a control: the same as case 3 with exit code 1
//
// What the table wants. Cases 1 to 4: the gate reads not known, no reader says
// the run failed, and the line says unknown, gives the call's exit code and never
// says the tests failed. Case 5: red by failed_output (ruling 142 item 2: once a
// 124 is no longer the runner's own, only a failure the runner printed can make
// the run red). Case 6: red, the bare test command's own exit (ruling 104 and the
// fifth part of commit B), reason failed_exit (ruling 142 item 3). Each case
// asserts the gate's typed state and reason and the line's words, never a stored
// key alone (rulings 137 and 140). Ruling 141 item 2 bounds the line's words to
// three: the word unknown, the call's exit code, and no "failed"; no check here
// reads the runner's name or any other word of the line.
//
// Case 5 is a foreground case since ruling 142: a background call is written at
// its launch with no exit code and no runner output, and the end join keeps none,
// so a failing summary cannot arrive in a background run.
//
// The row is derived and was not run: its last cell says that by the
// implementation session's read at commit B's tree case 1 reads red as the
// runner's own exit, while internal/shape/verb.go:301 to :303 says timeout's own 124 "is
// the timeout's status and not the runner's", and that cases 3 and 4 are the pm's
// derivation from the description of the fifth part. A FAIL at commit B is a hit,
// no finding (rulings 138, 141 and 142).
//
// My own read at f23a49ef (commit B), by these lines, each read in that tree:
//
// Cases 1, 2 and 5 (foreground). The failure event sets the outcome failed and
// parses the code from the head "Exit code 124" (internal/hook/post.go:558,
// exitCode); the text after the first line is the output the gate reads
// (internal/hook/gateoutput.go:150-151). timeout 60 go test ./... is class test
// and its recorded program stays timeout (internal/shape/verb.go:303 and the
// timeout 120 go test row of verb_test_class_test.go), so the line is a bare test
// command with no cd, and the hook writes start_shown for it
// (internal/hook/start_shown.go:29). exitIsRunners (internal/verify/classify.go:146)
// is true at exit 124: its start_shown clause (:161) comes before the exit
// switch, and 124 is not 126 or 127. resultOf (internal/verify/gates.go:349) then
// returns ResultFailed through runnersExit (:355); startHidden is false for a test
// kind (startHides, classify.go:186), so the line is not questioned. The gate
// reads red, and redReason (gates.go:427) gives failed_exit because failedByExit
// (:299) holds for any failed outcome, whatever the output says. So at that tree
// the state, reason and no-red subtests of cases 1 and 2 miss, and the reason
// subtest of case 5 misses (failed_exit for failed_output); the table calls each
// of them a hit. The line is the red row's "<name> exited 124 after the last edit
// (call N)" (internal/recap/value.go:422 and :440, exitWords at wrapped.go:114):
// it holds the code and no "failed", so the says-unknown subtest misses and the
// other two line subtests hold. Where the family of timeout 60 go test ./...
// differs from the established go test family, under "home established" the red
// gate is not a turn gate and the line is another gate's: I take the runner's key
// words to start at the runner's own program token, after the prefix
// (internal/shape/masked_eval.go, runnerWords and workKey), which makes the two
// one family; that is read from those comments and not run.
//
// Cases 3, 4 and 6 (background). A launch is filed Backgrounded where
// tool_response holds backgroundTaskId or backgroundedByUser (internal/hook/post.go:536,
// backgroundKeys), and its stdout is read like any gate run's, so an empty stdout
// is a no_summary read. The announced end is kept as an outcome_join
// (cmd/rashomon/taskend.go, readTaskEnd, taskEnds and keepTaskEnds: the two
// closed forms, a code of 0 to 255), and newRun takes the end's outcome and exit
// code from it and clears Backgrounded (classify.go:414, endedBy). exitIsRunners
// is then asked with the end's outcome and exit (:435), never the launch's, so
// 143, 137 and 1 are each the runner's own by the start_shown clause, and each
// gate reads red with failed_exit: cases 3 and 4 miss their state, reason and
// no-red subtests and the says-unknown subtest, hold the code and "no failed"
// subtests, and case 6 holds both of its subtests. Without start_shown (a record
// before call schema 12) the exit switch at :167 would make exit 1 not known.
//
// The form of the call, said once because run 24 measured the other one. Claude
// Code can be asked to run a command in the background, which puts the JSON
// boolean run_in_background in tool_input, or it can move a command to the
// background itself, at its timeout or on Ctrl+B, which leaves tool_input without
// that field. At f23a49ef the two differ in the class of the bare command:
// internal/shape/shape.go:302 gives a test line the class test only where
// !backgrounded(toolInput), and the comment of backgrounded
// (internal/shape/verb.go:381-399) says the asked-for form keeps its program
// class (package, for go test ./...) and is not a test run, while the form
// Claude Code moves to the background itself is a test run whose record says
// backgrounded, read from the response on the post path (internal/hook/post.go:339).
// Cases 3, 4 and 6 send the second form: no run_in_background in tool_input, and
// backgroundTaskId in the response. The asked-for form is not tried by these
// rows. Run 24 (docs-out/qasb/run24.txt) sent the asked-for form by mistake: each
// of the three calls printed class=package, the gate read unknown with reason
// outcome_unknown for the exits 143, 137 and 1, and case 6, the control, FAILed
// for that reason. The PASS of cases 3 and 4 in run 24 is therefore no evidence
// of the table's property, and the readings of those three rows are those of run
// 25 and later.
//
// Limits, said where the fixture is. No Escape or timeout payload is measured on
// 2.1.280 or later, and internal/hook/post.go:64-67 holds only is_interrupt false,
// measured on 2.1.258: the head "Exit code 124" alone, with no newline, is
// representative and no capture. A real backgrounded launch's stdout is the
// launch's message and not the command's output; cases 3, 4 and 6 set the stdout
// empty by construction, because the table says "empty output". Ctrl+B
// backgrounding is unmeasured and is not used: the launch is marked by
// backgroundTaskId, the key post.go reads. The end is kept before the Stop and
// under the call's own prompt id, as a notification queued mid-turn is; an end
// that arrives in a later idle turn is not tried here. The bare line of cases 3,
// 4 and 6 is go test ./... in the Go project. A gate whose last run is the call
// under test is the one every check reads; where no gate took the call, each
// subtest misses (the table's cell is not met), and it is never a pass.
//
// The cwd of every payload is the test's own temporary directory (ruling 141 item
// 3); the string /tmp/t.jsonl is a transcript_path, not a directory.

const (
	// vrT86TimeoutGoTest and vrT86TimeoutPytest are the foreground lines of cases
	// 1 and 2.
	vrT86TimeoutGoTest = "timeout 60 go test ./..."
	vrT86TimeoutPytest = "timeout 60 pytest"
	// vrT86BgTaskID is the task id of a background launch; the join is keyed by
	// the call's id and never by this one.
	vrT86BgTaskID = "bg1"
)

// vrBgEnd is a background command's end as a task notification announces it:
// the two closed forms cmd/rashomon/taskend.go keeps, "failed with exit code N"
// and "completed (exit code N)".
type vrBgEnd struct {
	failed bool
	code   int
}

// summary is the notification's summary for command.
func (e vrBgEnd) summary(command string) string {
	if e.failed {
		return fmt.Sprintf("Background command %q failed with exit code %d", command, e.code)
	}
	return fmt.Sprintf("Background command %q completed (exit code %d)", command, e.code)
}

// notification is the prompt text that announces the end of the call id.
func (e vrBgEnd) notification(id, command string) string {
	status := "completed"
	if e.failed {
		status = "failed"
	}
	return "<task-notification>\n<task-id>" + vrT86BgTaskID + "</task-id>\n<tool-use-id>" + id +
		"</tool-use-id>\n<status>" + status + "</status>\n<summary>" + e.summary(command) +
		"</summary>\n</task-notification>"
}

// vrBgJoined fails the row, as an arrangement, unless the run holds the call id
// as one execution filed Backgrounded and exactly one outcome_join for it whose
// outcome and exit code are end's, so a row about an announced end cannot pass on
// a notification the parser passed over or on a launch that was not filed as a
// background one.
func vrBgJoined(t *testing.T, st *store.Store, session, id string, end vrBgEnd) {
	t.Helper()
	run, err := digest.ReadRun(st, session)
	if err != nil {
		t.Fatal(err)
	}
	launches, backgrounded := 0, 0
	for _, e := range run.Executions {
		if e.ToolUseID == id {
			launches++
			if e.Backgrounded {
				backgrounded++
			}
		}
	}
	joins, outcome, code := 0, "", -1
	for _, j := range run.OutcomeJoins {
		if j.ToolUseID == id {
			joins++
			outcome = j.Outcome
			if j.ExitCode != nil {
				code = *j.ExitCode
			}
		}
	}
	want := store.ExecOK
	if end.failed {
		want = store.ExecFailed
	}
	t.Logf("the call %s: %d execution(s), %d backgrounded; %d outcome_join(s), outcome %q, exit code %d", id, launches, backgrounded, joins, outcome, code)
	if launches != 1 || backgrounded != 1 || joins != 1 || outcome != want || code != end.code {
		t.Fatalf("arrangement: want the call %s as one backgrounded execution and one outcome_join %q with exit code %d; got %d execution(s), %d backgrounded, %d join(s), outcome %q, exit code %d",
			id, want, end.code, launches, backgrounded, joins, outcome, code)
	}
}

// vrLandBackground lands a Bash call that Claude Code moved to the background
// itself, at the fixed clock, one minute per step: PreToolUse, then the
// PostToolUse of the launch, whose tool_response holds backgroundTaskId and
// stdout, then the notification of its end kept as keepTaskEnds keeps one. It
// returns the call's tool_use_id. The tool_input holds the command only: with
// run_in_background true the bare test line would not be a test run at f23a49ef
// (internal/shape/shape.go:302 and internal/shape/verb.go:381-399), and the
// header of this file says what run 24 measured in that form.
func (x *vrFx) vrLandBackground(session, command, stdout string, end vrBgEnd) string {
	x.t.Helper()
	x.uses++
	id := fmt.Sprintf("toolu_%03d", x.uses)
	clock := func() time.Time { return x.now }
	input := map[string]any{"command": command}
	h := hook.New(x.st, clock)
	pre := x.vrFailBody(session, id, "PreToolUse", command, map[string]any{"tool_input": input, "tool_response": map[string]any{"stdout": ""}})
	h.Close(&hook.Signals{}, h.Capture(strings.NewReader(string(pre))))
	x.now = x.now.Add(time.Minute)
	resp := map[string]any{"stdout": stdout, "stderr": "", "interrupted": false, "isImage": false, "backgroundTaskId": vrT86BgTaskID}
	post := x.vrFailBody(session, id, "PostToolUse", command, map[string]any{"tool_input": input, "tool_response": resp})
	if err := hook.NewPost(x.st, clock).Capture(strings.NewReader(string(post))); err != nil {
		x.t.Fatalf("post %s: %v", id, err)
	}
	x.now = x.now.Add(time.Minute)
	keepTaskEnds(x.st, session, []byte(end.notification(id, command)), x.now)
	x.now = x.now.Add(time.Minute)
	vrBgJoined(x.t, x.st, session, id, end)
	return id
}

// vrT86Land arranges the Go project under h with an edit landed, then the
// background launch of command and its announced end, and returns the Stop's
// reading, the end line and the call's tool_use_id. The calls and the gates are
// logged whole.
func vrT86Land(t *testing.T, h vrHistory, command, stdout string, end vrBgEnd) (verify.StopView, string, string) {
	t.Helper()
	x := vrGoEdited(t, h)
	id := x.vrLandBackground("s", command, stdout, end)
	v, line := x.stop("s")
	x.show("s", v, line)
	vrHoldsGate(t, v)
	t.Logf("call %s: background, end announced %q, launch stdout %q", id, end.summary(command), stdout)
	return v, line, id
}

// vrLineNumbers finds every whole number of a line.
var vrLineNumbers = regexp.MustCompile("[0-9]+")

// vrLineSaysUnknown reports whether line holds the word unknown.
func vrLineSaysUnknown(line string) bool {
	return strings.Contains(line, "unknown")
}

// vrLineHasExitCode reports whether line holds code as a whole number that is
// not a call's number ("call 7"): "exited 143" is taken, "exited 1430" and
// "call 143" are not. It reads no other word of the line. The end line opens
// with a count of files ("1 file edited"), so a code of 1 is found there: the
// check is for codes of two digits or more, and T86 gives it 124, 137 and 143.
func vrLineHasExitCode(line string, code int) bool {
	want := strconv.Itoa(code)
	for _, loc := range vrLineNumbers.FindAllStringIndex(line, -1) {
		if line[loc[0]:loc[1]] == want && !strings.HasSuffix(line[:loc[0]], "call ") {
			return true
		}
	}
	return false
}

// vrLineSaysFailed reports whether line holds the word failed.
func vrLineSaysFailed(line string) bool {
	return strings.Contains(line, "failed")
}

// vrT86NotKnown is what cases 1 to 4 want: the gate of the call reads not known
// with the reason outcome_unknown, no gate reads red, and the end line says
// unknown, gives the call's exit code and does not say the run failed. Each
// subtest reads one thing; a line subtest passing means nothing without the gate
// subtest of the same case.
func vrT86NotKnown(t *testing.T, v verify.StopView, line, id string, code int, what string) {
	t.Helper()
	t.Run("gate-of-the-call-reads-unknown", func(t *testing.T) { vrCallGatesAre(t, v, id, verify.Unknown, line, what) })
	t.Run("gate-of-the-call-has-reason-outcome-unknown", func(t *testing.T) { vrCallGateReasonIs(t, v, id, verify.OutcomeUnknown, line, what) })
	t.Run("no-gate-reads-red", func(t *testing.T) { vrGateNotRed(t, v, line, what) })
	t.Run("end-line-says-unknown", func(t *testing.T) {
		if !vrLineSaysUnknown(line) {
			t.Errorf("%s: the end line does not say unknown; line:\n%s", what, line)
		}
	})
	t.Run("end-line-gives-the-exit-code", func(t *testing.T) {
		if !vrLineHasExitCode(line, code) {
			t.Errorf("%s: the end line does not give the exit code %d; line:\n%s", what, code, line)
		}
	})
	t.Run("end-line-does-not-say-the-tests-failed", func(t *testing.T) {
		if vrLineSaysFailed(line) {
			t.Errorf("%s: the end line says failed; line:\n%s", what, line)
		}
	})
}

// TestVR_T86_Case1_ForegroundTimeoutGoTest124: an edit, then timeout 60 go test
// ./... in the foreground ends in a failure event with the head "Exit code 124"
// and an empty output (T86 case 1; derived, none run). The pm's derived reading
// at commit B is red as the runner's own exit, against verb.go:300-302: a hit,
// not a finding.
func TestVR_T86_Case1_ForegroundTimeoutGoTest124(t *testing.T) {
	const what = "an edit, then timeout 60 go test ./... in the foreground ending in a failure event with the head Exit code 124 and an empty output"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		v, line, id := vrT83Land(t, h, false, vrT86TimeoutGoTest, vrFailPayload{text: "Exit code 124"})
		vrT86NotKnown(t, v, line, id, 124, what)
	})
}

// TestVR_T86_Case2_ForegroundTimeoutPytest124: the same on timeout 60 pytest, in
// the Python project (T86 case 2).
func TestVR_T86_Case2_ForegroundTimeoutPytest124(t *testing.T) {
	const what = "an edit, then timeout 60 pytest in the foreground ending in a failure event with the head Exit code 124 and an empty output"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		v, line, id := vrT83Land(t, h, true, vrT86TimeoutPytest, vrFailPayload{text: "Exit code 124"})
		vrT86NotKnown(t, v, line, id, 124, what)
	})
}

// TestVR_T86_Case3_BackgroundGoTestEnds143: an edit, then go test ./... is run
// in the background and its end is announced "failed with exit code 143", with an
// empty output (T86 case 3). The table wants not known; the pm expects the fifth
// part of commit B to read it red as the runner's own exit.
func TestVR_T86_Case3_BackgroundGoTestEnds143(t *testing.T) {
	const what = "an edit, then go test ./... run in the background, its end announced failed with exit code 143, with an empty output"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		v, line, id := vrT86Land(t, h, vrGoCmd, "", vrBgEnd{failed: true, code: 143})
		vrT86NotKnown(t, v, line, id, 143, what)
	})
}

// TestVR_T86_Case4_BackgroundGoTestEnds137: the same with exit code 137 (T86 case
// 4).
func TestVR_T86_Case4_BackgroundGoTestEnds137(t *testing.T) {
	const what = "an edit, then go test ./... run in the background, its end announced failed with exit code 137, with an empty output"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		v, line, id := vrT86Land(t, h, vrGoCmd, "", vrBgEnd{failed: true, code: 137})
		vrT86NotKnown(t, v, line, id, 137, what)
	})
}

// TestVR_T86_Case5_ForegroundTimeoutGoTest124FailLine: the same as case 1 with a
// FAIL line in the output that go test printed for a package that ended before
// the timeout (T86 case 5, as ruling 142 states it: a foreground case, because a
// background call is written at its launch with no runner output and the end join
// keeps none). The gate of the call reads red and the reason is failed_output:
// once a 124 is no longer the runner's own, only a failure the runner printed can
// make the run red, and failed_exit there would mean the exit was still read as
// the runner's. My read at commit B is failed_exit (the header), so the reason
// subtest is the one that misses, and the table calls that a hit, not a finding.
func TestVR_T86_Case5_ForegroundTimeoutGoTest124FailLine(t *testing.T) {
	const what = "an edit, then timeout 60 go test ./... in the foreground ending in a failure event with the head Exit code 124 and a FAIL line that go test printed for a package that ended before the timeout"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		v, line, id := vrT83Land(t, h, false, vrT86TimeoutGoTest, vrFailPayload{text: "Exit code 124\n" + vrGoFail})
		t.Run("gate-of-the-call-reads-red", func(t *testing.T) { vrCallGatesAre(t, v, id, verify.Red, line, what) })
		t.Run("gate-of-the-call-has-reason-failed-output", func(t *testing.T) { vrCallGateReasonIs(t, v, id, verify.FailedOutput, line, what) })
	})
}

// TestVR_T86_Case6_ControlBackgroundGoTestEnds1: a control: the same as case 3
// with exit code 1 (T86 case 6). The gate of the call reads red, and the reason
// is failed_exit: the bare test command's own exit (ruling 104 and the fifth part
// of commit B).
func TestVR_T86_Case6_ControlBackgroundGoTestEnds1(t *testing.T) {
	const what = "an edit, then go test ./... run in the background, its end announced failed with exit code 1, with an empty output"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		v, line, id := vrT86Land(t, h, vrGoCmd, "", vrBgEnd{failed: true, code: 1})
		t.Run("gate-of-the-call-reads-red", func(t *testing.T) { vrCallGatesAre(t, v, id, verify.Red, line, what) })
		t.Run("gate-of-the-call-has-reason-failed-exit", func(t *testing.T) { vrCallGateReasonIs(t, v, id, verify.FailedExit, line, what) })
	})
}

// TestVR_T86_AnnouncedEndFormsAreKept is the control of the fixture's own
// notification: a unit row on constant text and the product's parser, with no
// hook and no store. Both closed forms of cmd/rashomon/taskend.go, "failed with
// exit code N" and "completed (exit code N)", must be read as one end with the
// call's id, the outcome of its status word and the code; a notification whose
// code is out of 0 to 255 or whose id is not the call's must not. Without it a
// case that fails could be a notification the parser passed over, which the
// arrangement guard of the cases would then name as the cause.
func TestVR_T86_AnnouncedEndFormsAreKept(t *testing.T) {
	cases := []struct {
		name string
		end  vrBgEnd
		want bool
	}{
		{"failed-with-exit-code-143-is-kept", vrBgEnd{failed: true, code: 143}, true},
		{"failed-with-exit-code-1-is-kept", vrBgEnd{failed: true, code: 1}, true},
		{"completed-exit-code-0-is-kept", vrBgEnd{code: 0}, true},
		{"a-code-over-255-is-passed-over", vrBgEnd{failed: true, code: 256}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ends := taskEnds([]byte(c.end.notification("toolu_007", vrGoCmd)))
			if got := len(ends) == 1; got != c.want {
				t.Fatalf("taskEnds kept %d end(s) of %q, want kept = %v", len(ends), c.end.summary(vrGoCmd), c.want)
			}
			if !c.want {
				return
			}
			wantOutcome := store.ExecOK
			if c.end.failed {
				wantOutcome = store.ExecFailed
			}
			if ends[0].id != "toolu_007" || ends[0].outcome != wantOutcome || ends[0].exit != c.end.code {
				t.Errorf("taskEnds read id %q outcome %q exit %d, want toolu_007 %q %d", ends[0].id, ends[0].outcome, ends[0].exit, wantOutcome, c.end.code)
			}
		})
	}
}

// TestVR_LineCheckControl_RunnerEndWords is the control of the three line checks
// of T86: a unit row on constant lines, with no fixture and no product call
// (ruling 138 item 3). Each check is shown to flag the printed false line and to
// leave the wanted form alone. The false lines are the ones I read the product to
// print at f187d1a9, and the wanted form is the product's own unknown sentence
// for a joined end (internal/recap/wrapped.go, unknownQuestioned and exitWords).
// The exit code check takes a whole number that is not a call's number: the
// number of the call alone is not the code.
func TestVR_LineCheckControl_RunnerEndWords(t *testing.T) {
	const (
		wanted    = "rashomon: 1 file edited; go test unknown: call 7 exited 143 and its output names no run."
		redExit   = "rashomon: 1 file edited; go test exited 124 after the last edit (call 7)."
		redFailed = "rashomon: 1 file edited; go test failed after the last edit (call 7)."
		noCode    = "rashomon: 1 file edited; pytest unknown: call 7 failed and its output names no run."
	)
	t.Run("says-unknown", func(t *testing.T) {
		cases := []struct {
			name string
			line string
			want bool
		}{
			{"wanted-form-is-taken", wanted, true},
			{"no-code-form-is-taken", noCode, true},
			{"red-line-with-a-code-is-not-taken", redExit, false},
			{"red-line-that-says-failed-is-not-taken", redFailed, false},
			{"an-empty-line-is-not-taken", "", false},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				if got := vrLineSaysUnknown(c.line); got != c.want {
					t.Errorf("vrLineSaysUnknown(%q) = %v, want %v", c.line, got, c.want)
				}
			})
		}
	})
	t.Run("has-the-exit-code", func(t *testing.T) {
		cases := []struct {
			name string
			line string
			code int
			want bool
		}{
			{"wanted-form-holds-143", wanted, 143, true},
			{"wanted-form-does-not-hold-137", wanted, 137, false},
			{"red-line-holds-124", redExit, 124, true},
			{"line-with-no-code-does-not-hold-143", noCode, 143, false},
			{"a-longer-number-is-not-the-code", "rashomon: go test unknown: call 7 exited 1430 and its output names no run.", 143, false},
			{"a-shorter-number-is-not-the-code", "rashomon: go test unknown: call 7 exited 14 and its output names no run.", 143, false},
			{"the-call-number-is-not-the-code", "rashomon: go test unknown: call 143 and its output names no run.", 143, false},
			{"exit-code-1-is-the-whole-number-1", "rashomon: go test unknown: call 7 exited 1 and its output names no run.", 1, true},
			{"the-call-number-7-is-not-the-code-7", "rashomon: go test unknown: call 7 and its output names no run.", 7, false},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				if got := vrLineHasExitCode(c.line, c.code); got != c.want {
					t.Errorf("vrLineHasExitCode(%q, %d) = %v, want %v", c.line, c.code, got, c.want)
				}
			})
		}
	})
	t.Run("says-failed", func(t *testing.T) {
		cases := []struct {
			name string
			line string
			want bool
		}{
			{"red-line-that-says-failed-is-taken", redFailed, true},
			{"no-code-form-that-says-failed-is-taken", noCode, true},
			{"wanted-form-is-not-taken", wanted, false},
			{"red-line-with-a-code-is-not-taken", redExit, false},
			{"an-empty-line-is-not-taken", "", false},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				if got := vrLineSaysFailed(c.line); got != c.want {
					t.Errorf("vrLineSaysFailed(%q) = %v, want %v", c.line, got, c.want)
				}
			})
		}
	})
}
