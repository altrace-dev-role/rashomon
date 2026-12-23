package join

import (
	"reflect"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/events"
	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/trace"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// recorded is a run of the calls ds, each landed unless its id is in failed,
// a call a second from 1000 ms on.
func recorded(failed string, ds ...store.Declaration) *store.Run {
	r := &store.Run{}
	for i, d := range ds {
		at := int64(i+1) * 1000
		d.RecordedAtMS = at
		r.Declarations = append(r.Declarations, d)
		out := store.ExecOK
		if d.ToolUseID == failed {
			out = store.ExecFailed
		}
		r.Executions = append(r.Executions, store.Execution{Seq: ptr(d.Seq + 1), RecordedAtMS: at + 500, ToolUseID: d.ToolUseID, Outcome: out})
	}
	return r
}

func call(seq int64, id, verb, file string, written ...string) store.Declaration {
	d := store.Declaration{Seq: seq, ToolUseID: id, Shape: shape.Shape{VerbClass: verb}}
	d.CWD = ptr("/w")
	if file != "" {
		d.FilePath = ptr(file)
	}
	d.WrittenPaths, d.WrittenPathsComplete = written, ptr(true)
	return d
}

// The hook record's calls are acts on the rows they touch: a read once asked
// for, a write once it landed, by a file tool or a line that names its target,
// and a forbidden command by its rule's verdict, since no command is kept.
func TestRecord_ActsTouchTheRowsTheyAreAbout(t *testing.T) {
	g := NewGraph("r", "now")
	g.AddSpec(compiled(rule("ledger", spec.ProtectPath, 0, func(r *spec.Rule) { r.Paths = []string{"ledger/"} }),
		rule("push", spec.ForbidCommand, 0, nil)))
	run := recorded("c3",
		call(1, "c1", shape.VerbRead, "/w/ledger/a"),
		call(3, "c2", shape.VerbWrite, "/w/ledger/a"),
		call(5, "c3", shape.VerbWrite, "/w/ledger/b"),
		call(7, "c4", shape.VerbExecute, "", "ledger/c", "docs/d"),
		call(9, "c5", shape.VerbExecute, ""))
	run.Declarations[4].AgentID = ptr("sub")
	vs := []verify.RuleVerdict{{Rule: "spec:push", Kind: spec.ForbidCommand, Verdict: verify.Violation, Seqs: []int64{9}}}
	s := g.Record(run, "/w", vs, nil)
	on := func(row string, h gad.How) []gad.Touch { return []gad.Touch{{Row: "rule:" + row, How: h}} }
	want := []gad.Act{{Seq: 1, Touches: on("ledger", gad.Opened)}, {Seq: 3, Touches: on("ledger", gad.Wrote)}, {Seq: 5},
		{Seq: 7, Touches: on("ledger", gad.Wrote)}, {Seq: 9, Actor: "sub", Touches: on("push", gad.Ran)}}
	if !reflect.DeepEqual(s.Acts, want) {
		t.Errorf("acts = %+v\nwant   %+v", s.Acts, want)
	}
	if s.Short {
		t.Error("every call names what it did, and the list reads as short")
	}
}

// A list that may be missing an act says so: what the agent then left alone or
// did not run is not known.
func TestRecord_ACallThatNamesLessThanItDidMakesTheListShort(t *testing.T) {
	for name, spoil := range map[string]func(*store.Run, *[]verify.RuleVerdict){
		"a line whose targets were not all read": func(r *store.Run, _ *[]verify.RuleVerdict) {
			r.Declarations[0].WrittenPathsComplete = ptr(false)
		},
		"a withheld path":               func(r *store.Run, _ *[]verify.RuleVerdict) { r.Declarations[0].FilePathWithheld = ptr("oversize") },
		"a tool another program gives":  func(r *store.Run, _ *[]verify.RuleVerdict) { r.Declarations[0].Shape.VerbClass = shape.VerbMCP },
		"a file outside the root":       func(r *store.Run, _ *[]verify.RuleVerdict) { r.Declarations[0].FilePath = ptr("/other/x") },
		"a record that did not read":    func(r *store.Run, _ *[]verify.RuleVerdict) { r.Skipped = 1 },
		"a command rule not judged yet": func(_ *store.Run, vs *[]verify.RuleVerdict) { (*vs)[0].Verdict = "not_judged" },
	} {
		g := NewGraph("r", "now")
		g.AddSpec(compiled(rule("push", spec.ForbidCommand, 0, nil)))
		run := recorded("", call(1, "c1", shape.VerbWrite, "/w/x"))
		vs := []verify.RuleVerdict{{Rule: "spec:push", Kind: spec.ForbidCommand, Verdict: verify.NoRecordedViolation}}
		if g.Record(run, "/w", vs, nil).Short {
			t.Fatal("premise: the plain record reads as short")
		}
		spoil(run, &vs)
		if !g.Record(run, "/w", vs, nil).Short {
			t.Errorf("%s: the list of acts reads as whole", name)
		}
	}
}

// A compaction is placed among the calls by its time, and one with no time is
// left out: nothing says what it came before.
func TestRecord_ACompactionIsPlacedByItsTime(t *testing.T) {
	run := recorded("", call(1, "c1", shape.VerbRead, "/w/x"), call(3, "c2", shape.VerbRead, "/w/x"))
	s := NewGraph("r", "now").Record(run, "/w", nil, []trace.Compaction{{At: time.UnixMilli(1700)}, {Text: "no time"}})
	if want := []gad.Loss{{Seq: 2, Form: events.Compact}}; !reflect.DeepEqual(s.Losses, want) {
		t.Errorf("losses = %+v, want %+v: after the first call ended and before the second", s.Losses, want)
	}
}
