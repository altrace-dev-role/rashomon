package join

import (
	"reflect"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/events"
	"github.com/altrace-dev-role/rashomon/internal/events/payload"
	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
	"github.com/altrace-dev-role/rashomon/internal/hookio/codex"
	"github.com/altrace-dev-role/rashomon/internal/spec"
)

func ev(t *testing.T, seq int64, kind events.Kind, form string, b payload.Body) events.Event {
	t.Helper()
	e, err := payload.Event(events.Agent{Name: "any"}, kind, form, "s1", b)
	if err != nil {
		t.Fatal(err)
	}
	e.Seq, e.At = seq, seq*1000
	return e
}

func pathed() *Graph {
	g := NewGraph("github.com/x/y", "c1")
	g.AddSpec(compiled(
		rule("ledger", spec.ProtectPath, 0, func(r *spec.Rule) { r.Paths, r.ExcludePaths = []string{"ledger/"}, []string{"ledger/doc.md"} }),
		rule("nopush", spec.ForbidCommand, 0, func(r *spec.Rule) { r.Command = &spec.CommandMatch{Argv: []string{"git", "push"}} })))
	g.AddRows([]knowledge.Row{{ID: "B1", Kind: knowledge.KindLesson, Status: knowledge.StatusApproved, Tier: knowledge.TierDeclared,
		AppliesTo: []string{"g:github.com/x/y#file:cmd/a.txt", "g:github.com/x/y#unit:l:lib", "g:github.com/x/y#sym:z"}}})
	return g
}

func TestStream_ActsAndWhatTheyTouched(t *testing.T) {
	call := func(id, class, cmd string, paths ...string) *payload.Call {
		return &payload.Call{ID: id, Tool: "T", Class: class, Command: cmd, Paths: paths}
	}
	done := func(id string, o payload.Outcome) *payload.Result { return &payload.Result{CallID: id, Outcome: o} }
	evs := []events.Event{
		// Declared at 1, landed at 3: one act at 1 that wrote.
		ev(t, 1, events.ActDeclared, "", payload.Body{Cwd: "/r", Call: call("c1", "edit", "", "/r/ledger/a.txt")}),
		// Read, relative to a folder below the root.
		ev(t, 2, events.ActDeclared, "", payload.Body{Cwd: "/r/ledger", Call: call("c2", "read", "", "b.txt")}),
		ev(t, 3, events.ActLanded, "", payload.Body{Cwd: "/r", Call: call("c1", "edit", "", "/r/ledger/a.txt"), Result: done("c1", payload.Succeeded)}),
		// Declared and failed: an act, and it wrote nothing.
		ev(t, 4, events.ActDeclared, "", payload.Body{Cwd: "/r", Call: call("c3", "write", "", "/r/ledger/c.txt")}),
		ev(t, 5, events.ActFailed, "", payload.Body{Cwd: "/r", Result: done("c3", payload.Failed)}),
		// Landed with no declaration, by a subagent.
		ev(t, 6, events.ActLanded, "", payload.Body{Cwd: "/r", Subagent: "sub1", Call: call("", "write", "", "cmd/a.txt", "lib/z.txt", "lib/deep/z.txt")}),
		// Outside the root, and an excluded path: acts that touched no row.
		ev(t, 7, events.ActLanded, "", payload.Body{Cwd: "/r", Call: call("", "write", "", "/elsewhere/ledger/a.txt")}),
		ev(t, 8, events.ActLanded, "", payload.Body{Cwd: "/r", Call: call("", "write", "", "ledger/doc.md")}),
		ev(t, 9, events.ActLanded, "", payload.Body{Cwd: "/r", Call: call("c9", "exec", "cd x && git push origin main")}),
		// A declared write nothing answered is an act and not a write.
		ev(t, 10, events.ActDeclared, "", payload.Body{Cwd: "/r", Call: call("c10", "write", "", "ledger/d.txt")}),
	}
	got, err := pathed().Stream(evs, "/r")
	if err != nil {
		t.Fatal(err)
	}
	want := []gad.Act{
		{Seq: 1, Touches: []gad.Touch{{Row: "rule:ledger", How: gad.Wrote}}},
		{Seq: 2, Touches: []gad.Touch{{Row: "rule:ledger", How: gad.Opened}}},
		{Seq: 4}, {Seq: 6, Actor: "sub1", Touches: []gad.Touch{{Row: "les:B1", How: gad.Wrote}}},
		{Seq: 7}, {Seq: 8}, {Seq: 9, Touches: []gad.Touch{{Row: "rule:nopush", How: gad.Ran}}}, {Seq: 10},
	}
	if !reflect.DeepEqual(got.Acts, want) {
		t.Errorf("acts = %+v\nwant   %+v", got.Acts, want)
	}
}

func TestStream_LossesAsksAndTimes(t *testing.T) {
	evs := []events.Event{
		ev(t, 2, events.Boundary, events.Compact, payload.Body{Phase: payload.PhaseBefore}),
		ev(t, 3, events.Boundary, events.Compact, payload.Body{Phase: payload.PhaseAfter}),
		ev(t, 4, events.Boundary, events.Compact, payload.Body{Subagent: "sub1"}),
		ev(t, 5, events.Boundary, events.Clear, payload.Body{}),
		ev(t, 6, events.Boundary, events.Resume, payload.Body{}),
		ev(t, 7, events.Stop, "", payload.Body{}),
		ev(t, 9, events.Stop, "", payload.Body{Continued: true}),
		ev(t, 11, events.Stop, "", payload.Body{}),
	}
	got, err := pathed().Stream(evs, "/r")
	if err != nil {
		t.Fatal(err)
	}
	// A compaction is lost to once, at the one report of it that counts.
	want := []gad.Loss{{Seq: 4, Form: events.Compact, Actor: "sub1"}, {Seq: 5, Form: events.Clear}}
	if !reflect.DeepEqual(got.Losses, want) || !reflect.DeepEqual(got.Asks, []int64{7}) {
		t.Errorf("losses %+v, asks %v", got.Losses, got.Asks)
	}
	for ms, want := range map[int64]int64{0: 0, 1999: 0, 2000: 2, 6500: 6, 8000: 7, 1 << 40: 11} {
		if n := got.SeqAt(ms); n != want {
			t.Errorf("SeqAt(%d) = %d, want %d", ms, n, want)
		}
	}
	if _, err := pathed().Stream([]events.Event{{Kind: events.Stop, Payload: []byte(`[`)}}, "/r"); err == nil {
		t.Error("a payload that is no body gave no error")
	}
}

// TestStream_OneCompactionIsOneLoss: an agent that reports a compaction three
// times and one that reports it once have each lost what they were told once,
// at the report after which the agent goes on.
func TestStream_OneCompactionIsOneLoss(t *testing.T) {
	const from = `{"session_id":"s1","cwd":"/r",`
	var three []events.Event
	for i, h := range [][2]string{{"PreCompact", `"trigger":"auto"}`}, {"PostCompact", `"trigger":"auto"}`}, {"SessionStart", `"source":"compact"}`}} {
		e, ok, err := codex.Decode(h[0], []byte(from+h[1]))
		if err != nil || !ok || e.Kind != events.Boundary || e.Form != events.Compact {
			t.Fatalf("%s = %+v, %v, %v; want a compact boundary", h[0], e, ok, err)
		}
		e.Seq = int64(i + 1)
		three = append(three, e)
	}
	once := []events.Event{ev(t, 3, events.Boundary, events.Compact, payload.Body{Cwd: "/r"})}
	for name, evs := range map[string][]events.Event{"three reports": three, "one report": once} {
		got, err := pathed().Stream(evs, "/r")
		if err != nil {
			t.Fatal(err)
		}
		if want := []gad.Loss{{Seq: 3, Form: events.Compact}}; !reflect.DeepEqual(got.Losses, want) {
			t.Errorf("%s: losses %+v, want %+v", name, got.Losses, want)
		}
	}
}
