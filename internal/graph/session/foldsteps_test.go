package session

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

func said(o trace.Origin, text string) trace.Step {
	return trace.Step{Kind: trace.Said, Session: "s", Origin: o, Text: text}
}

// foldKeyed stands in for the keyed digest a caller folds with
// (intent.SaidDigest under the install key): a value no plain hash of the
// words gives.
func foldKeyed(words string) string { return "keyed:" + graph.ContentDigest([]byte("k\x00"+words)) }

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
		f := FoldSteps(c.steps, foldKeyed)
		if len(f.Intents) != c.n {
			t.Fatalf("%s: %d intents, want %d", c.name, len(f.Intents), c.n)
		}
		if c.n == 0 {
			continue
		}
		if got, want := f.Intents[0].Digest, foldKeyed(c.root); got != want {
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
	a, b := FoldSteps(steps, foldKeyed), FoldSteps(steps, foldKeyed)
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

// TestFold13_AnIntentsDigestIsTheCallersKeyedOne: the fold writes an
// intent's digest with the digest its caller gives, the keyed one of the
// person's words, and never a plain hash of them, which a guess at a short
// typed line reverses (D160). With no digest it writes none, and the intent
// keeps its id and its place. Break: hash the words in the fold, or write a
// digest the caller did not give, and this fails.
func TestFold13_AnIntentsDigestIsTheCallersKeyedOne(t *testing.T) {
	steps := []trace.Step{said(trace.OriginPerson, "tigerlily"), said(trace.OriginPerson, "run the tests")}
	plain := map[string]bool{graph.ContentDigest([]byte("tigerlily")): true, graph.ContentDigest([]byte("run the tests")): true}
	f := FoldSteps(steps, foldKeyed)
	if len(f.Intents) != 2 || f.Intents[0].Digest != foldKeyed("tigerlily") || f.Intents[1].Digest != foldKeyed("run the tests") {
		t.Errorf("with a digest: %+v; want each intent's digest to be the caller's of its words", f.Intents)
	}
	bare := FoldSteps(steps, nil)
	if len(bare.Intents) != 2 || bare.Intents[0].Digest != "" || bare.Intents[1].Digest != "" ||
		bare.Intents[0].ID != f.Intents[0].ID || bare.Intents[0].StatedAt != 1 || bare.Intents[1].StatedAt != 2 {
		t.Errorf("with no digest: %+v; want two intents with their ids and places and no digest", bare.Intents)
	}
	for _, in := range append(f.Intents, bare.Intents...) {
		if plain[in.Digest] {
			t.Errorf("intent %s holds a plain hash of the person's words", in.ID)
		}
	}
}
