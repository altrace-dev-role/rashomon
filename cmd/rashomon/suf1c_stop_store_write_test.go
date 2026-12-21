package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/digest"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/install"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// TestSUF1c_ASessionThatWroteUnderTheStoreHearsNothingOfTheSpecsTrust pins
// what the Stop says on the no-gate row for a repository spec that declares
// one gate, after an edit and no gate run, over the two things that can
// differ: whether the person bound the spec, and whether the session wrote
// under the store root. Measured at bbcd2830 (item 3, ruling 238 item 5):
//
//   - bound, no store write: the spec reads trusted and the line says the gate
//     is owed; it says nothing of trust.
//   - never bound, no store write: the spec reads untrusted, the gate does not
//     count, and the line gives the step that counts it ("The spec is not
//     trusted; review it, then run rashomon spec trust.").
//   - after a store write, bound or never bound: the spec reads untrusted, yet
//     untrustedGates names nothing (STOP-UNBOUND-FIRST, 469cbbab), so the line
//     is the no-gate line as for a project with no spec, and neither the
//     sentence nor the trust verb is offered.
//
// The silence is deliberate and is not a gap to fill with the sentence. A
// session that wrote under the store may have written the spec itself, and
// trust is the person's act: no line there may lead the agent to run the
// trust verb. No trust holds for the rest of the session either (hook.TrustRoot
// is empty then), so the step would not give the gate back. Ruling 238 item 5
// asked for ruling 61's reason in place of the sentence where TrustRoot is
// empty; the measure found no sentence there to replace, so this test pins the
// line as it is, and a line of ruling 61's words is a separate decision.
//
// Break: drop the store-write early return of untrustedGates, and both
// store-write cases print the sentence and the verb, as the never-bound case
// without a write does.
func TestSUF1c_ASessionThatWroteUnderTheStoreHearsNothingOfTheSpecsTrust(t *testing.T) {
	const (
		verb   = "rashomon spec trust"
		review = "The spec is not trusted; review it, then run rashomon spec trust."
		noGate = "1 file edited; no test or build is known for this project yet"
	)
	for _, c := range []struct {
		name         string
		bind, writes bool
		trust        spec.Trust
		untrusted    int  // the gates the Stop's view names as untrusted
		noGateRow    bool // the row is the no-gate row
		has, not     []string
	}{
		{"bound, no store write", true, false, spec.Trusted, 0, false,
			[]string{"'unit' is owed in"},
			[]string{verb, "not trusted", "does not count", "no test or build is known"}},
		{"bound, session wrote under the store", true, true, spec.Untrusted, 0, true,
			[]string{noGate},
			[]string{verb, "not trusted", "does not count"}},
		{"never bound, no store write", false, false, spec.Untrusted, 1, true,
			[]string{"1 file edited; 'unit' does not count.", review},
			[]string{"no test or build is known"}},
		{"never bound, session wrote under the store", false, true, spec.Untrusted, 0, true,
			[]string{noGate},
			[]string{verb, "not trusted", "does not count"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("CLAUDE_PROJECT_DIR", "")
			t.Setenv("RASHOMON_MANAGED_SETTINGS_PATH", filepath.Join(t.TempDir(), "managed-settings.json"))
			base, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(base, ".claude", "rashomon", "spec.json")
			for _, dir := range []string{filepath.Join(base, ".git"), filepath.Dir(path), filepath.Join(base, "pkg")} {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			src := filepath.Join(base, "pkg", "a.go")
			for p, body := range map[string]string{path: specUnit, src: "package pkg\n"} {
				if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			root := t.TempDir()
			st, err := store.Open(root)
			if err != nil {
				t.Fatal(err)
			}
			if err := store.WriteRecordScopeMarker(root, store.RecordScopeV5); err != nil {
				t.Fatal(err)
			}
			if c.bind {
				b := spec.Binding{ProjectRoot: hook.SpecProject(path), SpecPath: path, SpecDigest: digestOf(t, specUnit), BoundAtMS: 1}
				if err := hook.WriteSpecBindings(root, &spec.Bindings{Bindings: []spec.Binding{b}}); err != nil {
					t.Fatal(err)
				}
			}
			const session = "sess-suf1c"
			now := time.Date(2026, 10, 29, 18, 0, 0, 0, time.UTC)
			clock := func() time.Time { return now }
			if err := st.AppendCoverage(store.Coverage{Type: store.TypeCoverage, SchemaVersion: store.SessionSchemaVersion,
				RecordedAtMS: now.UnixMilli(), SessionID: session, Phase: store.PhasePost, State: store.StateVerified,
				HookEntry: store.EntryPresentSettings, Probe: store.ProbeFresh}); err != nil {
				t.Fatal(err)
			}
			// Each call lands whole (PreToolUse and PostToolUse, under verified
			// coverage): integrity reads only a complete record.
			land := func(id, tool string, input map[string]any) {
				t.Helper()
				for _, event := range []string{"PreToolUse", "PostToolUse"} {
					b, err := json.Marshal(map[string]any{"session_id": session, "tool_use_id": id, "prompt_id": "p1",
						"transcript_path": "/tmp/t.jsonl", "permission_mode": "default", "tool_name": tool, "cwd": base,
						"hook_event_name": event, "tool_input": input, "tool_response": map[string]any{"stdout": ""}})
					if err != nil {
						t.Fatal(err)
					}
					if event == "PreToolUse" {
						h := hook.New(st, clock)
						h.Close(&hook.Signals{}, h.Capture(bytes.NewReader(b)))
					} else if err := hook.NewPost(st, clock).Capture(bytes.NewReader(b)); err != nil {
						t.Fatalf("post %s: %v", id, err)
					}
				}
			}
			land("toolu_r", "Read", map[string]any{"file_path": path})
			if c.writes {
				land("toolu_w", "Write", map[string]any{"file_path": filepath.Join(root, spec.TrustFile), "content": "{}"})
			}
			land("toolu_e", "Edit", map[string]any{"file_path": src, "old_string": "package pkg", "new_string": "package pkg // x"})

			run, err := digest.ReadRun(st, session)
			if err != nil {
				t.Fatal(err)
			}
			d, err := digest.BuildFrom(run, st, session, "", "done", now)
			if err != nil {
				t.Fatal(err)
			}
			p := recapPayload{SessionID: session, LastAssistantMessage: "done",
				Harness: harnessSignal{HookEventName: install.EventStop}, OK: true, CWD: base}
			turn, err := stopView(st, run, d, p, false, now, nil)
			if err != nil {
				t.Fatal(err)
			}
			line, _, _, _, _ := turn.endLine(d, false)
			v := turn.view
			t.Logf("Stop line: %q", line)

			// The premises: the write is in the Stop's integrity where the
			// session made it, so a fixture that did not write cannot pass
			// the silence below for the wrong reason.
			if c.writes {
				var named bool
				for _, e := range v.Snap.Integrity.Unresolved {
					named = named || e.Check == verify.StoreTouched
				}
				if !named {
					t.Fatalf("premise: the Stop's integrity %+v names no store_touched entry", v.Snap.Integrity.Unresolved)
				}
			}
			if v.Snap.Spec == nil {
				t.Fatal("premise: the Stop read no spec")
			}
			if v.Snap.Spec.Trust != c.trust {
				t.Errorf("the spec reads %q, want %q", v.Snap.Spec.Trust, c.trust)
			}
			if len(v.Untrusted) != c.untrusted {
				t.Errorf("the view names %d untrusted gate(s) %+v, want %d", len(v.Untrusted), v.Untrusted, c.untrusted)
			}
			if got := v.Summary.Row == verify.RowNoGate; got != c.noGateRow {
				t.Errorf("row %q, no-gate row %v, want %v", v.Summary.Row, got, c.noGateRow)
			}
			for _, w := range c.has {
				if !strings.Contains(line, w) {
					t.Errorf("Stop line %q, want it to hold %q", line, w)
				}
			}
			for _, n := range c.not {
				if strings.Contains(line, n) {
					t.Errorf("Stop line %q, want it not to hold %q", line, n)
				}
			}
		})
	}
}
