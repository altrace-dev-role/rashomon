package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/install"
	"github.com/altrace-dev-role/rashomon/internal/settings"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// Part 33 row T80 (ruling 107, item 5 of senior-engineer-1's step 1 answer;
// ruling 136: it fails by design, since its wanted sentence has no product
// text): the last Stop's recording is incomplete while a gate is known.
//
// What prints today, read from the code and not yet run (overview.go:287-289,
// evaluate.go:148-150): at a Stop whose recording is incomplete, evaluate
// returns with no gates, so the checkpoint holds none, and the report's Stop part
// has no case for that. It prints the head TASK COMPLETION NOT VERIFIED with
// "Rashomon cannot confirm the final work: no verification gate (a test, build
// or lint command whose result settles a check) is known for this project."
// That sentence is false where a gate is known and was only not read.
//
// Must hold (ruling 107): the box does not say that no gate is known, its Stop
// part prints the incomplete line, and in case 2 no two lines of the box
// contradict each other. The wanted words are ruling 107's:
// "The recording was incomplete when this turn ended: its checks were not
// read, and where it wrote is not known." They replace ruling 90's incomplete
// form wherever it prints, and the tense is past because the box's first part
// reads the whole record at report time, so a present-tense line under
// RECORDING COMPLETE would be a new contradiction.
//
// A gate is known because the first turn ends verified (an edit and a passing
// pytest), which the arrangement asserts from the Stop's own gate rows.
//
// The recording is incomplete at the second Stop because a call is declared and
// has no outcome: recording() (verify/recording.go) reads a declaration at or
// before the Stop as unanswered until an execution or a terminal of its id is in
// the record. The PreToolUse hook is captured and left open, so it has written
// no terminal, and its PostToolUse has not landed. That is the arrangement of
// "the outcome lands after the Stop", and it is made, not assumed: the second
// Stop's snapshot must read Incomplete or the row stops as an arrangement.
//
// Case 1: the outcome never lands. Case 2: it lands after the Stop (the hook
// closes and the post hook lands), and the report is read again. The report's
// first part can read RECORDING COMPLETE only when it has read a transcript
// (overview.go:190-194), which no earlier row of this fixture supplies. Every
// call of this row's session therefore names one transcript file the row writes,
// one tool_use block and, where its outcome landed, one tool_result block per
// call, which is the shape the report reads (report/transcript.go:collectIDs).
// Case 2 asserts that the first part reads RECORDING COMPLETE, so the row
// cannot pass without the contradiction it is about being possible.
//
// A transcript is not all the first part needs. It reads RECORDING INCOMPLETE
// for a settings file that does not hold the recorder's entry (hook_entry_absent,
// text.go), a session with no start record (probe_absent) and a session with no
// end record (run_not_closed), whatever the transcript holds; run 33 printed
// exactly these three for case 2, with the integrity line "transcript readable".
// Case 2 therefore arranges the three as a recorded session has them, and case 1
// does not: the recorder's entry written into this test's own config directory
// (installRecorder, which writes nowhere else and stops the row otherwise), the
// start probe before the first call, and the end probe after the last call
// closes. A call's coverage record is written when the call closes, so the entry
// and the start probe come first. The probes are the product's own
// (hook.RunProbe). The consent views they sync are wired by main and by no test,
// so in this binary they are nil and the record scope the fixture wrote stays.

const (
	// vrT80Wanted is the incomplete line, ruling 107's words.
	vrT80Wanted = "The recording was incomplete when this turn ended: its checks were not read, and where it wrote is not known."
	// vrT80NoGate is the sentence the box prints today in its place
	// (overview.go:288-289), whole.
	vrT80NoGate = "Rashomon cannot confirm the final work: no verification gate (a test, build or lint command whose result settles a check) is known for this project."
	// vrT80Old is ruling 90's incomplete form, which ruling 107 replaces: the
	// sentence verify's TurnSummary gives a Stop whose recording is incomplete
	// (evaluate.go:520), and which the box does not print today.
	vrT80Old = "recording incomplete for this turn; verification state unknown"
)

// vrSaysNoGateKnown reports whether the box's flattened text says that no
// verification gate is known.
func vrSaysNoGateKnown(flat string) bool {
	return strings.Contains(flat, "no verification gate")
}

// vrHasIncompleteLine reports whether the box's flattened text holds the
// wanted incomplete line, whole.
func vrHasIncompleteLine(flat string) bool {
	return strings.Contains(flat, vrT80Wanted)
}

// vrT80First is the heading of the box's first part: the one of the three
// recording headings the flattened box holds, or "" when it holds none.
func vrT80First(ov string) string {
	flat := vrFlat(ov)
	for _, head := range []string{"RECORDING COMPLETE", "RECORDING INCOMPLETE", "RECORDING NOT CHECKED AGAINST A TRANSCRIPT"} {
		if strings.Contains(flat, head) {
			return head
		}
	}
	return ""
}

// vrT80Contradictions is the phrases, in the order checked, that the flattened
// box holds and that contradict a first part reading RECORDING COMPLETE: the
// incomplete heading, an "is incomplete" sentence, and the no-gate sentence. The
// wanted line is past tense ("was incomplete") and holds none of them.
func vrT80Contradictions(flat string) []string {
	var found []string
	for _, bad := range []string{"RECORDING INCOMPLETE", "is incomplete", "no verification gate"} {
		if strings.Contains(flat, bad) {
			found = append(found, bad)
		}
	}
	return found
}

// vrSettingsDirIsOwn reports whether dir lies inside own, the temp root of the
// running test (the parent of what its t.TempDir() hands out), and is not own
// itself. A row writes a settings file only where this holds, so no test writes
// into the real ~/.claude (ruling 178, item 3). Both paths must be absolute and
// are taken as given: the caller resolves symlinks first, since macOS's /var is
// /private/var. The relative path is read, not a string prefix, so "/r/T2/001"
// is not inside "/r/T".
func vrSettingsDirIsOwn(dir, own string) bool {
	if !filepath.IsAbs(dir) || !filepath.IsAbs(own) {
		return false
	}
	rel, err := filepath.Rel(own, dir)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// vrT80Call is one call of the row's session: its tool_use_id, and whether its
// outcome (the post hook) has landed.
type vrT80Call struct {
	id   string
	done bool
}

// vrT80Fx is the fixture of vrFx with every call of the session naming one
// transcript file, written by writeTranscript, so the report can read one.
type vrT80Fx struct {
	*vrFx
	path  string
	calls []vrT80Call
}

func vrT80Arranged(t *testing.T, h vrHistory) *vrT80Fx {
	t.Helper()
	return &vrT80Fx{vrFx: vrArranged(t, h), path: filepath.Join(t.TempDir(), "transcript.jsonl")}
}

// body is one hook payload of a call, built as vrFx.run builds it but naming
// the row's transcript file.
func (f *vrT80Fx) body(session, id, event, tool string, input, more map[string]any) []byte {
	f.t.Helper()
	body := map[string]any{"session_id": session, "tool_use_id": id, "prompt_id": f.prompt,
		"transcript_path": f.path, "permission_mode": "default", "tool_name": tool, "cwd": f.cwd,
		"hook_event_name": event, "tool_input": input}
	for k, v := range more {
		body[k] = v
	}
	b, err := json.Marshal(body)
	if err != nil {
		f.t.Fatal(err)
	}
	return b
}

// open lands the PreToolUse capture of a call and leaves its hook open: no
// terminal is written until finish closes it. It returns the handler and the
// call's id.
func (f *vrT80Fx) open(session, tool string, input map[string]any) (*hook.Handler, string) {
	f.t.Helper()
	f.uses++
	id := fmt.Sprintf("toolu_%03d", f.uses)
	clock := func() time.Time { return f.now }
	h := hook.New(f.st, clock)
	pre := f.body(session, id, "PreToolUse", tool, input, map[string]any{"tool_response": map[string]any{"stdout": ""}})
	if err := h.Capture(strings.NewReader(string(pre))); err != nil {
		f.t.Fatalf("arrangement: pre %s: %v", id, err)
	}
	f.calls = append(f.calls, vrT80Call{id: id})
	return h, id
}

// finish closes the call's pre hook (its terminal) and lands its post hook,
// one minute per event as vrFx.run does.
func (f *vrT80Fx) finish(h *hook.Handler, session, id, tool string, input map[string]any, stdout string) {
	f.t.Helper()
	h.Close(&hook.Signals{}, nil)
	f.now = f.now.Add(time.Minute)
	clock := func() time.Time { return f.now }
	post := f.body(session, id, "PostToolUse", tool, input,
		map[string]any{"tool_response": map[string]any{"stdout": stdout, "stderr": "", "interrupted": false, "isImage": false}})
	if err := hook.NewPost(f.st, clock).Capture(strings.NewReader(string(post))); err != nil {
		f.t.Fatalf("arrangement: post %s: %v", id, err)
	}
	f.now = f.now.Add(time.Minute)
	for i := range f.calls {
		if f.calls[i].id == id {
			f.calls[i].done = true
		}
	}
}

// call lands one whole call.
func (f *vrT80Fx) call(session, tool string, input map[string]any, stdout string) {
	f.t.Helper()
	h, id := f.open(session, tool, input)
	f.finish(h, session, id, tool, input, stdout)
}

// writeTranscript writes the transcript the report reads: one tool_use block
// per call and one tool_result block for each call whose outcome landed.
func (f *vrT80Fx) writeTranscript() {
	f.t.Helper()
	var b strings.Builder
	for _, c := range f.calls {
		fmt.Fprintf(&b, `{"message":{"role":"assistant","content":[{"type":"tool_use","id":%q}]}}`+"\n", c.id)
		if c.done {
			fmt.Fprintf(&b, `{"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":%q,"content":"ok"}]}}`+"\n", c.id)
		}
	}
	if err := os.WriteFile(f.path, []byte(b.String()), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

// knownGateTurn is the first turn: an edit and a passing pytest, ended by a Stop.
// A gate is known after it, which the arrangement asserts from the Stop's own
// gate rows and its end line.
func (f *vrT80Fx) knownGateTurn(session string) {
	f.t.Helper()
	f.prompt = "p1"
	f.call(session, "Edit", lwEdit(f.cwd+"/app/core.py"), "")
	f.call(session, "Bash", lwBash(vrHomeCmd), vrPass)
	v, line := f.stop(session)
	f.show(session, v, line)
	if len(v.Snap.Gates) == 0 || !vrSaysVerified(line) {
		f.t.Fatalf("arrangement: the first turn, an edit and a passing pytest, should end with a gate known and verified; %d gate rows, line:\n%s", len(v.Snap.Gates), line)
	}
}

// pendingTurn is the second turn: an edit lands whole, then pytest is declared
// (its pre hook captured and left open) and the turn ends with no outcome for
// it. It returns the open hook, the call's id and the Stop's view.
func (f *vrT80Fx) pendingTurn(session string) (*hook.Handler, string, verify.StopView) {
	f.t.Helper()
	f.prompt = "p2"
	f.call(session, "Edit", lwEdit(f.cwd+"/app/core.py"), "")
	h, id := f.open(session, "Bash", lwBash(vrHomeCmd))
	f.now = f.now.Add(time.Minute)
	v, line := f.stop(session)
	f.show(session, v, line)
	if v.Snap.Recording != verify.Incomplete {
		f.t.Fatalf("arrangement: the second Stop should read the recording incomplete (a call declared, its outcome not landed); it reads %q with notes %v", v.Snap.Recording, v.Snap.Notes)
	}
	return h, id, v
}

// installRecorder writes the recorder's hook entries, as watch installs them,
// into the settings file the hooks resolve (settings.UserPath), so a call's
// coverage record can resolve the entry as present. It writes only where that
// file's directory, symlinks resolved, lies inside this test's own temp root,
// which the testing package names and the CLAUDE_CONFIG_DIR that newLW set
// cannot vouch for. Anywhere else the row stops with a line that begins
// "arrangement:" and writes nothing, so no test writes into the real ~/.claude
// (ruling 178, item 3).
func (f *vrT80Fx) installRecorder() {
	f.t.Helper()
	path, err := settings.UserPath()
	if err != nil {
		f.t.Fatalf("arrangement: the settings file is not known, so the row writes none: %v", err)
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		f.t.Fatalf("arrangement: the settings directory %s does not resolve, so the row writes no file there: %v", filepath.Dir(path), err)
	}
	own, err := filepath.EvalSymlinks(filepath.Dir(f.t.TempDir()))
	if err != nil {
		f.t.Fatalf("arrangement: this test's temp root does not resolve: %v", err)
	}
	if !vrSettingsDirIsOwn(dir, own) {
		f.t.Fatalf("arrangement: the settings directory %s is not inside this test's own temp root %s, so the row writes no settings file there", dir, own)
	}
	doc, err := settings.Parse(nil)
	if err != nil {
		f.t.Fatalf("arrangement: an empty settings document: %v", err)
	}
	changed, err := install.Apply(doc, install.Spec{Executable: "/usr/local/bin/rashomon", InstallID: f.st.InstallID()})
	if err != nil || !changed {
		f.t.Fatalf("arrangement: installing the recorder's entries: changed %v, err %v", changed, err)
	}
	if err := os.WriteFile(path, doc.Bytes(), 0o600); err != nil {
		f.t.Fatalf("arrangement: writing the settings file: %v", err)
	}
}

// sessionHook runs the recorder's session probe as Claude Code runs it for the
// session's start (store.PhaseStart, SessionStart) or end (store.PhaseEnd,
// SessionEnd): the product's own hook.RunProbe over a payload of the shape the
// bench uses, one minute per event as finish does.
func (f *vrT80Fx) sessionHook(session, phase string) {
	f.t.Helper()
	body := map[string]any{"session_id": session, "transcript_path": f.path, "cwd": f.cwd, "permission_mode": "default"}
	switch phase {
	case store.PhaseStart:
		body["hook_event_name"], body["source"] = "SessionStart", "startup"
	case store.PhaseEnd:
		body["hook_event_name"], body["reason"] = "SessionEnd", "other"
	default:
		f.t.Fatalf("arrangement: no session event is arranged for phase %q", phase)
	}
	b, err := json.Marshal(body)
	if err != nil {
		f.t.Fatal(err)
	}
	clock := func() time.Time { return f.now }
	if err := hook.RunProbe(&hook.Signals{}, phase, strings.NewReader(string(b)), f.st, clock); err != nil {
		f.t.Fatalf("arrangement: the %s probe: %v", phase, err)
	}
	f.now = f.now.Add(time.Minute)
}

// vrT80Reads is the two assertions both cases share, each its own failure.
func vrT80Reads(t *testing.T, ov string, h vrHistory) {
	t.Helper()
	flat := vrFlat(ov)
	t.Logf("the box's first part reads %q", vrT80First(ov))
	t.Run("box-does-not-say-no-gate-is-known", func(t *testing.T) {
		if vrSaysNoGateKnown(flat) {
			t.Errorf("history %q: the box says no gate is known after a turn whose recording was incomplete, where a gate is known (the first turn read pytest green); overview:\n%s", h, ov)
		}
	})
	t.Run("stop-part-prints-the-incomplete-line", func(t *testing.T) {
		if !vrHasIncompleteLine(flat) {
			t.Errorf("history %q: the box's Stop part does not print %q; overview:\n%s", h, vrT80Wanted, ov)
		}
	})
}

// TestVR_T80_StopRecordingIncompleteWhileAGateIsKnown (any history; FAILS today,
// by design, as run 34 measured it. Case 1 fails both assertions: the wanted
// sentence is new words and the box prints the no-gate sentence. Case 2, whose
// first part reads RECORDING COMPLETE, passes the no-gate assertion and fails
// the incomplete-line one, because the product does not print the wanted
// sentence).
func TestVR_T80_StopRecordingIncompleteWhileAGateIsKnown(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		t.Run("case-1-the-outcome-never-lands", func(t *testing.T) {
			x := vrT80Arranged(t, h)
			x.knownGateTurn("s")
			x.pendingTurn("s")
			x.writeTranscript()
			vrT80Reads(t, x.overview("s"), h)
		})
		t.Run("case-2-the-outcome-lands-after-the-stop", func(t *testing.T) {
			x := vrT80Arranged(t, h)
			x.installRecorder()
			x.sessionHook("s", store.PhaseStart)
			x.knownGateTurn("s")
			hk, id, _ := x.pendingTurn("s")
			x.finish(hk, "s", id, "Bash", lwBash(vrHomeCmd), vrPass)
			x.sessionHook("s", store.PhaseEnd)
			x.writeTranscript()
			ov := x.overview("s")
			if first := vrT80First(ov); first != "RECORDING COMPLETE" {
				t.Fatalf("arrangement: after the outcome landed, the box's first part should read RECORDING COMPLETE (the report's own predicate, read over a transcript that names every call); it reads %q; overview:\n%s", first, ov)
			}
			vrT80Reads(t, ov, h)
			t.Run("no-two-lines-of-the-box-contradict", func(t *testing.T) {
				for _, bad := range vrT80Contradictions(vrFlat(ov)) {
					t.Errorf("history %q: the box's first part reads RECORDING COMPLETE and the box also holds %q; overview:\n%s", h, bad, ov)
				}
			})
		})
	})
}

// TestVR_T80_Controls feeds each line check of T80 constant text, the false
// line the product prints and the true one, so a check that cannot tell them
// apart fails here and is not read as a measure of the product. The box text
// of the first control is a box line as the report draws it.
func TestVR_T80_Controls(t *testing.T) {
	box := func(head string) string { return "│ ✓ " + head + "  The record is complete. │" }
	cases := []struct {
		name string
		got  bool
		want bool
	}{
		{"no-gate-check-reads-the-product-sentence-as-no-gate", vrSaysNoGateKnown(vrFlat(vrT80NoGate)), true},
		{"no-gate-check-reads-a-gate-state-sentence-as-a-gate", vrSaysNoGateKnown(vrFlat("At the last Stop (call 9): 1 file edited; pytest ran after it. Gates: pytest green.")), false},
		{"incomplete-line-check-reads-the-wanted-sentence", vrHasIncompleteLine(vrFlat(vrT80Wanted)), true},
		{"incomplete-line-check-reads-ruling-90-form-as-not-the-wanted", vrHasIncompleteLine(vrFlat(vrT80Old)), false},
		{"incomplete-line-check-reads-the-no-gate-sentence-as-not-the-wanted", vrHasIncompleteLine(vrFlat(vrT80NoGate)), false},
		{"first-part-reads-complete", vrT80First(box("RECORDING COMPLETE")) == "RECORDING COMPLETE", true},
		{"first-part-reads-incomplete-not-complete", vrT80First(box("RECORDING INCOMPLETE")) == "RECORDING COMPLETE", false},
		{"first-part-reads-none-for-no-heading", vrT80First("nothing here") == "", true},
		{"contradiction-check-flags-an-incomplete-heading-beside-a-complete-one", strings.Join(vrT80Contradictions(vrFlat(box("RECORDING COMPLETE")+"\n"+box("RECORDING INCOMPLETE"))), "|") == "RECORDING INCOMPLETE", true},
		{"contradiction-check-flags-an-is-incomplete-sentence", strings.Join(vrT80Contradictions(vrFlat("Task verification is incomplete")), "|") == "is incomplete", true},
		{"contradiction-check-flags-the-no-gate-sentence", strings.Join(vrT80Contradictions(vrFlat(vrT80NoGate)), "|") == "no verification gate", true},
		{"contradiction-check-does-not-flag-the-wanted-line", len(vrT80Contradictions(vrFlat(vrT80Wanted))) == 0, true},
		{"contradiction-check-does-not-flag-a-complete-box", len(vrT80Contradictions(vrFlat(box("RECORDING COMPLETE")))) == 0, true},
		{"settings-guard-takes-a-child-of-the-test-root", vrSettingsDirIsOwn("/r/TestX/001", "/r/TestX"), true},
		{"settings-guard-takes-a-deeper-directory-of-the-test-root", vrSettingsDirIsOwn("/r/TestX/001/cfg", "/r/TestX"), true},
		{"settings-guard-refuses-the-real-claude-directory", vrSettingsDirIsOwn("/home/user/.claude", "/r/TestX"), false},
		{"settings-guard-refuses-another-tests-root", vrSettingsDirIsOwn("/r/TestY/001", "/r/TestX"), false},
		{"settings-guard-refuses-a-name-that-only-starts-like-the-root", vrSettingsDirIsOwn("/r/TestX2/001", "/r/TestX"), false},
		{"settings-guard-refuses-the-root-itself", vrSettingsDirIsOwn("/r/TestX", "/r/TestX"), false},
		{"settings-guard-refuses-the-parent-of-the-root", vrSettingsDirIsOwn("/r", "/r/TestX"), false},
		{"settings-guard-refuses-a-relative-directory", vrSettingsDirIsOwn("001", "/r/TestX"), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.got != c.want {
				t.Errorf("control %s: the check read %v, want %v", c.name, c.got, c.want)
			}
		})
	}
}
