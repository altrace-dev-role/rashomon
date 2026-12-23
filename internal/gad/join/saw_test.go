package join

import (
	"reflect"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/trace"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

type brief struct {
	Row     string
	Kind    gad.ObsKind
	Verdict gad.Verdict
	Seq     int64
	By      gad.Observer
}

func briefs(os []gad.Observation) []brief {
	var out []brief
	for _, o := range os {
		out = append(out, brief{o.Row, o.Kind, o.Verdict, o.Seq, o.By})
	}
	return out
}

func check(t *testing.T, name string, got []gad.Observation, want []brief) {
	t.Helper()
	if !reflect.DeepEqual(briefs(got), want) {
		t.Errorf("%s = %+v\nwant %+v", name, briefs(got), want)
	}
	for _, o := range got {
		if o.Predicate == "" {
			t.Errorf("%s: %+v names no predicate", name, o)
		}
	}
}

func TestRules_Verdicts(t *testing.T) {
	g := ruled()
	check(t, "violation", g.Rules([]verify.RuleVerdict{{Rule: "spec:ledger", Kind: spec.ProtectPath, Verdict: verify.Violation, Seqs: []int64{4, 8}}}, 20),
		[]brief{{"rule:ledger", gad.ObsDiff, gad.Broken, 4, gad.ByRecord}, {"rule:ledger", gad.ObsDiff, gad.Broken, 8, gad.ByRecord}})
	check(t, "no recorded violation", g.Rules([]verify.RuleVerdict{{Rule: "spec:ledger", Kind: spec.ForbidCommand, Verdict: verify.NoRecordedViolation}}, 20),
		[]brief{{"rule:ledger", gad.ObsCommand, gad.Held, 20, gad.ByRecord}})
	for _, v := range []verify.RuleVerdictValue{verify.RuleUnknown, verify.Insufficient, "new"} {
		check(t, string(v), g.Rules([]verify.RuleVerdict{{Rule: "spec:ledger", Kind: spec.ProtectPath, Verdict: v}}, 20),
			[]brief{{"rule:ledger", gad.ObsDiff, gad.Unknown, 20, gad.ByRecord}})
	}
	// A violation with no seq is still a violation, read at the point.
	check(t, "no seqs", g.Rules([]verify.RuleVerdict{{Rule: "spec:ledger", Kind: spec.ProtectPath, Verdict: verify.Violation}}, 20),
		[]brief{{"rule:ledger", gad.ObsDiff, gad.Broken, 20, gad.ByRecord}})
	// A rule that does not bind is not judged at all.
	check(t, "untrusted rule", g.Rules([]verify.RuleVerdict{{Rule: "spec:theirs", Kind: spec.ProtectPath, Verdict: verify.Violation, Seqs: []int64{4}}}, 20), nil)
	// A rule the graph does not hold keeps its name, so it reads as a row
	// missing from the graph and not as a failure nobody knew of.
	check(t, "unknown rule", g.Rules([]verify.RuleVerdict{{Rule: "spec:gone", Kind: spec.ProtectPath, Verdict: verify.Violation, Seqs: []int64{4}}}, 20),
		[]brief{{"rule:gone", gad.ObsDiff, gad.Broken, 4, gad.ByRecord}})
}

func TestGates_States(t *testing.T) {
	run := &verify.RunRef{Seq: 9}
	wrote := &verify.WriteRef{}
	gate := func(s verify.State, f func(*verify.GateState)) []verify.GateState {
		g := verify.GateState{Gate: "spec:unit", Required: true, State: s, LastRun: run, LastWrite: wrote}
		if f != nil {
			f(&g)
		}
		return []verify.GateState{g}
	}
	b := func(v gad.Verdict, seq int64) []brief {
		return []brief{{"gate:unit", gad.ObsGate, v, seq, gad.ByRecord}}
	}
	g := NewGraph("github.com/x/y", "c1")
	check(t, "green", g.Gates(gate(verify.Green, nil), 20), b(gad.Held, 9))
	check(t, "red", g.Gates(gate(verify.Red, nil), 20), b(gad.Broken, 9))
	check(t, "stale", g.Gates(gate(verify.Stale, nil), 20), b(gad.Broken, 20))
	check(t, "absent", g.Gates(gate(verify.Absent, func(g *verify.GateState) { g.LastRun = nil }), 20), b(gad.Broken, 20))
	check(t, "masked", g.Gates(gate(verify.MaskedInconclusive, nil), 20), b(gad.Unknown, 20))
	check(t, "absent with nothing written", g.Gates(gate(verify.Absent, func(g *verify.GateState) { g.LastRun, g.LastWrite = nil, nil }), 20), nil)
	check(t, "untrusted", g.Gates(gate(verify.Red, func(g *verify.GateState) { g.Trust = string(spec.Untrusted) }), 20), nil)
	// The product knew of a gate it judged, so it is a row, at the tier of
	// where it came from.
	for source, want := range map[string]gad.Tier{"learned": gad.Observed, "inferred": gad.Inferred, "ci_commands": gad.Declared} {
		g.Gates(gate(verify.Red, func(g *verify.GateState) { g.Gate, g.Source = source+":x", source }), 20)
		if k := known(t, g, "gate:"+source+":x"); k.Tier != want || k.Follow != gad.FollowRun {
			t.Errorf("%s gate's row = %+v, want tier %s", source, k, want)
		}
	}
	check(t, "not required", g.Gates(gate(verify.Red, func(g *verify.GateState) { g.Required = false }), 20), nil)
}

func TestConflicts_SeenAndResolved(t *testing.T) {
	g := ruled()
	row := verify.ConflictRow{Kind: "protected_path", Unit: "u1", UnitPath: "ledger", RuleID: "ledger", Subject: "f1"}
	check(t, "resolved", g.Conflicts([]verify.ConflictSeen{{Row: row, Seqs: []int64{4, 6}, ResolvedSeq: 9}}, 20),
		[]brief{{"rule:ledger", gad.ObsConflict, gad.Broken, 4, gad.ByGraph}, {"rule:ledger", gad.ObsConflict, gad.Broken, 6, gad.ByGraph},
			{"rule:ledger", gad.ObsConflict, gad.Held, 9, gad.ByGraph}})
	check(t, "still there at the stop", g.Conflicts([]verify.ConflictSeen{{Row: row, Seqs: []int64{4}}}, 20),
		[]brief{{"rule:ledger", gad.ObsConflict, gad.Broken, 4, gad.ByGraph}, {"rule:ledger", gad.ObsConflict, gad.Broken, 20, gad.ByGraph}})
	dup := row
	dup.Kind = verify.WithheldConflictKinds[0]
	check(t, "withheld kind", g.Conflicts([]verify.ConflictSeen{{Row: dup, Seqs: []int64{4}}}, 20), nil)

	// No rule raises a changed signature: the graph's own edges do, so the
	// graph knew, and the row it knew it by is added.
	sig := verify.ConflictRow{Kind: "signature_mismatch", Unit: "u1", UnitPath: "lib", Subject: "s1"}
	check(t, "rule-less", g.Conflicts([]verify.ConflictSeen{{Row: sig, Seqs: []int64{4}, ResolvedSeq: 5}}, 20),
		[]brief{{"conflict:signature_mismatch:u1", gad.ObsConflict, gad.Broken, 4, gad.ByGraph},
			{"conflict:signature_mismatch:u1", gad.ObsConflict, gad.Held, 5, gad.ByGraph}})
	if k := known(t, g, "conflict:signature_mismatch:u1"); k.Tier != gad.Algorithmic || k.Rev != "c1" {
		t.Errorf("synthesized row = %+v", k)
	}
}

func TestEpisodes_OneFailureNamedTheSameInTwoSessions(t *testing.T) {
	at := func(s int64) time.Time { return time.UnixMilli(s * 1000) }
	steps := []trace.Step{{At: at(1)}, {At: at(2)}, {At: at(3)}, {At: at(4)}}
	key := episode.Key{V: 2, Kind: episode.ActFailure, Act: episode.ActSig{Program: "make"}}
	eps := []episode.Episode{
		{Key: key, From: 0, To: 3, Evidence: []int{0, 2}, Resolution: &episode.Resolution{}},
		{Key: episode.Key{V: 2, Kind: episode.Correction, Detail: "reject"}, From: 1, To: 1, Evidence: []int{1}},
	}
	seqAt := func(ms int64) int64 { return ms / 100 }
	g := NewGraph("github.com/x/y", "c1")
	got := g.Episodes(eps, steps, seqAt)
	check(t, "episodes", got, []brief{
		{"", gad.ObsRecurrence, gad.Broken, 10, gad.ByTrace}, {"", gad.ObsRecurrence, gad.Broken, 30, gad.ByTrace},
		{"", gad.ObsRecurrence, gad.Held, 40, gad.ByTrace}, {"", gad.ObsCorrection, gad.Broken, 20, gad.ByPerson}})
	if len(got) != 4 {
		t.Fatal("wrong count")
	}
	if got[0].Signature == "" || got[0].Signature != got[2].Signature || got[0].Signature == got[3].Signature {
		t.Errorf("signatures %q %q %q", got[0].Signature, got[2].Signature, got[3].Signature)
	}
	// Once a lesson is learned from the failure, the row carries its key.
	g.Add(gad.Knowledge{ID: "l1"}, got[0].Signature)
	if again := g.Episodes(eps[:1], steps, seqAt); len(again) == 0 || again[0].Row != "l1" {
		t.Errorf("a failure a row was learned from does not name the row: %+v", again)
	}
}

// The whole join: the same edit is defiance when the rule was delivered, and a
// delivery gap when it was not.
func TestJoin_ToldOrNotDecidesTheBucket(t *testing.T) {
	broke := []verify.RuleVerdict{{Rule: "spec:ledger", Kind: spec.ProtectPath, Verdict: verify.Violation, Seqs: []int64{5}}}
	for _, c := range []struct {
		log  [][]byte
		want gad.Bucket
	}{{[][]byte{line(t, nil)}, gad.Defiance}, {nil, gad.DeliveryGap}} {
		g := ruled()
		s := gad.Session{ID: "s1", Known: g.Known(), Told: g.Told(c.log, []byte("k"), nil).Told, Saw: g.Rules(broke, 9)}
		r := gad.Judge([]gad.Session{s}, gad.Options{})
		if len(r.Groups) != 1 || r.Groups[0].Bucket != c.want || r.Groups[0].Key != "rule:ledger" {
			t.Errorf("groups = %+v, want one %s", r.Groups, c.want)
		}
	}
}
