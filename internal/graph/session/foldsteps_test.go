package session

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

func said(o trace.Origin, text string) trace.Step {
	return trace.Step{Kind: trace.Said, Session: "s", Origin: o, Text: text}
}

func TestFold13_Root(t *testing.T) {
	queued := said(trace.OriginPerson, "queued first")
	queued.Queued = true
	stop := said(trace.OriginPerson, "stop")
	stop.Signal = trace.SignalInterrupt
	side := said(trace.OriginPerson, "sub")
	side.Sidechain = true
	for _, c := range []struct {
		name  string
		steps []trace.Step
		root  string // text whose digest is the root's, "" for none
		n     int
	}{
		{"empty", nil, "", 0},
		{"first person line", []trace.Step{
			said(trace.OriginPerson, "a"), said(trace.OriginPerson, "b")}, "a", 2},
		{"queued prompt is the root", []trace.Step{
			queued, {Kind: trace.Text, Text: "ok"},
			said(trace.OriginPerson, "later")}, "queued first", 2},
		{"hook summary is never the root", []trace.Step{
			said(trace.OriginUnknown, "summary"),
			said(trace.OriginPerson, "real")}, "real", 1},
		{"only a summary leaves no root", []trace.Step{
			said(trace.OriginUnknown, "summary"),
			said(trace.OriginMachine, "out")}, "", 0},
		{"compaction in the middle keeps the root", []trace.Step{
			said(trace.OriginPerson, "root"),
			{Kind: trace.Text, Text: "work"},
			said(trace.OriginUnknown, "compact summary"),
			said(trace.OriginPerson, "after")}, "root", 2},
		{"signals and subagent lines are no intent", []trace.Step{
			stop, side, said(trace.OriginPerson, "x")}, "x", 1},
	} {
		f := FoldSteps(c.steps)
		if len(f.Intents) != c.n {
			t.Fatalf("%s: %d intents, want %d", c.name, len(f.Intents), c.n)
		}
		if c.n == 0 {
			continue
		}
		if got, want := f.Intents[0].Digest, graph.ContentDigest([]byte(c.root)); got != want {
			t.Errorf("%s: root digest %s, want that of %q", c.name, got, c.root)
		}
		if f.Intents[0].Status != ReqOpen || f.Session != "s" {
			t.Errorf("%s: %+v", c.name, f)
		}
	}
}

func TestFold13_PureAndInSyncWithSeq(t *testing.T) {
	steps := []trace.Step{
		{Kind: trace.Entry, Session: "s"},
		said(trace.OriginPerson, "a"),
		said(trace.OriginUnknown, "sum"),
		said(trace.OriginPerson, "b"),
	}
	a, b := FoldSteps(steps), FoldSteps(steps)
	if len(a.Intents) != 2 || a.Intents[0].StatedAt != 2 || a.Intents[1].StatedAt != 4 {
		t.Fatalf("%+v", a.Intents)
	}
	if a.Intents[0].ID != string(graph.PromptNodeID("s", 1)) || a.Intents[1].ID == a.Intents[0].ID {
		t.Errorf("ids %+v", a.Intents)
	}
	if a.Intents[0] != b.Intents[0] || a.Intents[1] != b.Intents[1] {
		t.Error("not pure")
	}
}
