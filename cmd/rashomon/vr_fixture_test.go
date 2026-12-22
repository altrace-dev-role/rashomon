package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/digest"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/install"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// The end-of-turn verification regression table (rows T01 to T31 of
// docs-out/demo-2026-12-02/verification-root-causes.md, section 5).
//
// Every row is a list of hand-written hook payloads (tool, command text,
// event, directory, tool output) that the real PreToolUse and PostToolUse
// handlers record into a temporary store, then the real Stop composition
// (stopView and stopTurn.endLine) judges at a fixed clock. No model runs, no
// transcript is read, no row is a chosen run. Shape, runner, masked word,
// written paths and location come from the real classifier, not from a typed
// field; each row logs what the classifier made of its calls (vrShow) so a
// row that fails because the classifier read a line differently shows it.
//
// The rows are red where the product is wrong: a failing row is the point.
// Names are TestVR_<id>_..., so one row greps by its id.

// vrFx is lwFixture (the home work tree, a store at RASHOMON_HOME, the fixed
// clock) plus a second work tree with its own .git, the sibling repository.
type vrFx struct {
	*lwFixture
	sibling string // the sibling repository's root, named sibling-repo
	uses    int    // tool uses landed, for tool_use_id
	prompt  string // the prompt id the next calls carry
}

// vrHistory is the project index a row is evaluated with.
type vrHistory string

const (
	// vrNone: no command is established, so every gate is required.
	vrNone vrHistory = "none"
	// vrHome: the home test command has two sessions and the sibling's
	// command is first seen (the table's "home established").
	vrHome vrHistory = "home established"
)

// vrHomeCmd is the home test command history is built from: the same text a
// row's own home run uses where it should be the established one. It is the
// bare command, its exit status visible, which the table's "pytest with no
// path" means (T01); with -q the product reads other arguments.
const vrHomeCmd = "pytest"

func newVR(t *testing.T) *vrFx {
	t.Helper()
	x := &vrFx{lwFixture: newLW(t), prompt: "p1"}
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	x.sibling = filepath.Join(base, "sibling-repo")
	if err := os.MkdirAll(filepath.Join(x.sibling, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	return x
}

// vrPython makes root a Python project as a pytest user has one: pyproject
// naming pytest (so the Stop infers pytest as the test gate), a package
// folder and a tests folder.
func vrPython(t *testing.T, root string) {
	t.Helper()
	for rel, body := range map[string]string{
		"pyproject.toml":      "[project]\nname = \"demo\"\n\n[tool.pytest.ini_options]\ntestpaths = [\"tests\"]\n",
		"app/__init__.py":     "",
		"app/core.py":         "def add(a, b):\n    return a + b\n",
		"app/handlers.py":     "def handle():\n    return 1\n",
		"tests/__init__.py":   "",
		"tests/test_core.py":  "from app.core import add\n\n\ndef test_add():\n    assert add(1, 2) == 3\n",
		"tests/test_other.py": "def test_other():\n    assert True\n",
	} {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// vrPyIndex gives the home work tree the graph index a Python user has,
// whose two Python units, app and tests, are what the folder rows
// (platform_impact) are made from: without it no folder row can exist and a
// row about one passes for nothing.
func (x *vrFx) vrPyIndex() {
	x.t.Helper()
	x.file(".rashomon/graph.jsonl", "")
	x.file(".rashomon/graph.json", `{"units":[`+
		`{"path":"app","mod_root":"","modules":["app"],"lang":"py"},`+
		`{"path":"tests","mod_root":"","modules":["tests"],"lang":"py"}]}`)
}

// vrCall is one tool use: its input as the model sent it, the directory the
// hook payload names (the home work tree where "": a real session names the
// directory it started in even for a call that cds elsewhere), the tool
// output the post hook reads for a gate run, for a call that failed, the
// failure event's error text, and, for a call Claude Code ran in the
// background, the task id its PostToolUse response carries (as measured on
// 2.1.280, a background launch always carries one; see backgroundedCall).
//
// Three fields are read by the bad-endings matrix and by no earlier row; left
// at their zero values, a call sends the bytes it always sent. took is the
// call's length, sent as duration_ms on either event (zero: none on a
// PostToolUse and 1000 on a failure event). interrupt is the failure event's
// is_interrupt, and it makes the call a failure event even with no error text.
// exit, nonzero where fail is empty, makes the call a failure event whose error
// text is "Exit code N" and then stdout, as the harness writes one.
type vrCall struct {
	tool      string
	input     map[string]any
	cwd       string
	stdout    string
	fail      string
	bgTask    string
	effect    func() // what the call does to the disk, landed between the two hooks
	took      time.Duration
	interrupt bool
	exit      int
}

// run lands c in session at the fixed clock, one minute per hook event, as
// the hooks record a call: PreToolUse, then PostToolUse or
// PostToolUseFailure.
func (x *vrFx) run(session string, c vrCall) {
	x.t.Helper()
	x.uses++
	id := fmt.Sprintf("toolu_%03d", x.uses)
	cwd := c.cwd
	if cwd == "" {
		cwd = x.cwd
	}
	clock := func() time.Time { return x.now }
	send := func(event string, more map[string]any) []byte {
		body := map[string]any{"session_id": session, "tool_use_id": id, "prompt_id": x.prompt,
			"transcript_path": "/tmp/t.jsonl", "permission_mode": "default", "tool_name": c.tool, "cwd": cwd,
			"hook_event_name": event, "tool_input": c.input}
		for k, v := range more {
			body[k] = v
		}
		b, err := json.Marshal(body)
		if err != nil {
			x.t.Fatal(err)
		}
		return b
	}
	h := hook.New(x.st, clock)
	h.Close(&hook.Signals{}, h.Capture(strings.NewReader(string(send("PreToolUse", map[string]any{"tool_response": map[string]any{"stdout": ""}})))))
	if c.effect != nil {
		c.effect()
	}
	x.now = x.now.Add(time.Minute)
	failText := c.fail
	if failText == "" && c.exit != 0 {
		failText = fmt.Sprintf("Exit code %d\n%s", c.exit, c.stdout)
	}
	var post []byte
	if failText != "" || c.interrupt {
		more := map[string]any{"is_interrupt": c.interrupt, "duration_ms": 1000}
		if failText != "" {
			more["error"] = failText
		}
		if c.took > 0 {
			more["duration_ms"] = c.took.Milliseconds()
		}
		post = send(hook.FailureEvent, more)
	} else {
		resp := map[string]any{"stdout": c.stdout, "stderr": "", "interrupted": false, "isImage": false}
		if c.bgTask != "" {
			resp["backgroundTaskId"] = c.bgTask
		}
		more := map[string]any{"tool_response": resp}
		if c.took > 0 {
			more["duration_ms"] = c.took.Milliseconds()
		}
		post = send("PostToolUse", more)
	}
	if err := hook.NewPost(x.st, clock).Capture(strings.NewReader(string(post))); err != nil {
		x.t.Fatalf("post %s: %v", id, err)
	}
	x.now = x.now.Add(time.Minute)
}

// edit lands an Edit of the file at path, which it creates first when absent
// (the post hook hashes a named write's file).
func (x *vrFx) edit(session, path string) {
	x.t.Helper()
	if _, err := os.Stat(path); err != nil {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			x.t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x = 1\n"), 0o644); err != nil {
			x.t.Fatal(err)
		}
	}
	x.run(session, vrCall{tool: "Edit", input: lwEdit(path)})
}

// bash lands a Bash call in the home work tree's directory.
func (x *vrFx) bash(session, command, stdout string) {
	x.t.Helper()
	x.run(session, vrCall{tool: "Bash", input: lwBash(command), stdout: stdout})
}

// bashFail lands a Bash call that exited non-zero: the failure event, whose
// error text is "Exit code 1" and the output.
func (x *vrFx) bashFail(session, command, output string) {
	x.t.Helper()
	x.run(session, vrCall{tool: "Bash", input: lwBash(command), fail: "Exit code 1\n" + output})
}

// pytest output as pytest prints its last line, one passing and one failing.
const (
	vrPass = "============================== 5 passed in 0.31s ==============================\n"
	vrFail = "FAILED tests/test_core.py::test_add - assert 3 == 4\n=========================== 1 failed, 4 passed in 0.33s ===========================\n"
)

// stop is the Stop hook's view of session at the fixed clock, and the line
// the person reads: stopTurn.endLine over the digest, the plugin form off.
func (x *vrFx) stop(session string) (verify.StopView, string) {
	x.t.Helper()
	run, err := digest.ReadRun(x.st, session)
	if err != nil {
		x.t.Fatal(err)
	}
	d, err := digest.BuildFrom(run, x.st, session, "", "", x.now)
	if err != nil {
		x.t.Fatal(err)
	}
	p := recapPayload{SessionID: session, Harness: harnessSignal{HookEventName: install.EventStop}, OK: true, CWD: x.cwd}
	turn, err := stopView(x.st, run, d, p, false, x.now, nil)
	if err != nil {
		x.t.Fatal(err)
	}
	x.now = x.now.Add(time.Minute)
	line, _, _, _, _ := turn.endLine(d, false)
	return turn.view, line
}

// establish builds history "home established" from two real earlier
// sessions, each running the home test command once and ending in a Stop, so
// the index writer itself holds two sessions for it, then asserts that
// arrangement: a row must never be judged under the wrong history. A row run
// under history none calls nothing.
func (x *vrFx) establish(h vrHistory) {
	x.t.Helper()
	if h == vrNone {
		return
	}
	for _, s := range []string{"history-1", "history-2"} {
		x.cover(s)
		x.prompt = "ph-" + s
		x.bash(s, vrHomeCmd, vrPass)
		x.stop(s)
	}
	x.prompt = "p1"
	idx, err := verify.ReadIndex(verify.IndexPath(x.st.Root(), baseline.Key(x.cwd)))
	if err != nil || idx == nil {
		x.t.Fatalf("history arrangement: the project index does not read: %v", err)
	}
	if len(idx.Entries) != 1 || idx.Entries[0].Sessions != 2 || !idx.Required(idx.Entries[0].Family, x.now.UnixMilli()) {
		x.t.Fatalf("history arrangement: want one home family with 2 sessions that the index requires, got %+v", idx.Entries)
	}
}

// vrDeref is s, or "-" for nil.
func vrDeref(s *string) string {
	if s == nil {
		return "-"
	}
	return *s
}

// show logs what the classifier made of each recorded call of session, and
// each gate row and the open folder rows the Stop judged, so a failing row
// shows what it was fed and what was judged.
func (x *vrFx) show(session string, v verify.StopView, line string) {
	x.t.Helper()
	if run, err := digest.ReadRun(x.st, session); err == nil {
		for i := range run.Declarations {
			d := &run.Declarations[i]
			x.t.Logf("call seq=%d %s class=%s program=%s masked=%s runner_kind=%s written=%v file=%s", d.Seq, d.ToolName,
				d.Shape.VerbClass, vrDeref(d.Shape.Program), vrDeref(d.Shape.StatusMasked), vrDeref(d.Shape.RunnerKind),
				d.WrittenPaths, vrDeref(d.FilePath))
		}
	}
	for _, g := range v.Snap.Gates {
		x.t.Logf("gate %s family=%s required=%v state=%s reason=%s last_run=%+v", g.Gate, g.Family, g.Required, g.State, g.Reason, g.LastRun)
	}
	for _, o := range v.Obligations {
		x.t.Logf("ledger %s %s %s evidence=%v unit=%s", o.Kind, o.Source, o.State, o.Evidence, o.Unit)
	}
	x.t.Logf("record_green=%v", v.Snap.RecordGreen)
	x.t.Logf("end line (%d bytes):\n%s", len(line), line)
}

// vrOpenFolderRows is the ledger's open platform_impact rows.
func vrOpenFolderRows(v verify.StopView) []verify.Obligation {
	var out []verify.Obligation
	for _, o := range v.Obligations {
		if o.Kind == verify.PlatformImpact && o.State == verify.ObligationOpen {
			out = append(out, o)
		}
	}
	return out
}

// vrHistories runs body once under each history, as the table asks of a row
// whose history column says any.
func vrHistories(t *testing.T, body func(t *testing.T, h vrHistory)) {
	t.Helper()
	for _, h := range []vrHistory{vrNone, vrHome} {
		t.Run("history="+strings.ReplaceAll(string(h), " ", "-"), func(t *testing.T) { body(t, h) })
	}
}
