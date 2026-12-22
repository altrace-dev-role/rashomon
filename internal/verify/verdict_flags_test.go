package verify

import (
	"encoding/json"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// The verdict flags (shape.VerdictFlagsRulesVersion): a run's runner digest
// is compared with a gate's words as the record asRan read digested them
// (wordsWrittenBit, wordsOf). A declaration's keeps every word at every
// version, and so does an execution's below 28, so each is compared with the
// gate's words as written; an execution's from 28 reads `pytest -q` as
// `pytest`.

// vfRun is named, with the run's records stamped at rules and holding what
// the hooks write at that version. The declaration holds its runner as
// written at every version (recorded, shape.DeriveDeclared). Below
// shape.VerdictFlagsRulesVersion the execution holds the same and no executed
// digest, so asRan reads the declaration; from it, the execution holds the
// current reading's runner (shape.Derive) and an executed digest, the line as
// it ran, so asRan reads the execution.
func vfRun(t *testing.T, r *store.Run, seq int64, line string, rules int) {
	t.Helper()
	named(t, r, seq, line)
	input, err := json.Marshal(map[string]string{"command": line})
	if err != nil {
		t.Fatal(err)
	}
	s := shape.Derive("Bash", input, dgKey)
	id, n := callID(seq), 0
	for i := range r.Declarations {
		if d := &r.Declarations[i]; d.ToolUseID == id {
			d.RulesVersion = rules
			n++
		}
	}
	for i := range r.Executions {
		if e := &r.Executions[i]; e.ToolUseID == id {
			e.RulesVersion = rules
			if rules >= shape.VerdictFlagsRulesVersion {
				e.StatusMasked, e.RunnerDigest, e.RunnerKind, e.ExecutedDigest = s.StatusMasked, s.RunnerDigest, s.RunnerKind, s.Digest
			}
			n++
		}
	}
	if n != 2 {
		t.Fatalf("vfRun: %d records for call %s, want its declaration and its execution", n, id)
	}
}

// TestVF2a_ARunIsReadByItsRecordsWords: the inferred gate `pytest -q` binds
// each run at its runner and reads it green; the run is the gate's own words
// where its record's digest is the gate's as that record's version wrote it.
// Before 28 a `pytest` is other arguments and a `pytest -q` is not, as they
// read then; from 28 both are the gate's own words; a `pytest -k core` is
// other arguments at either. Break: read every run by the words of one
// version, or never mark a run as written before 28.
func TestVF2a_ARunIsReadByItsRecordsWords(t *testing.T) {
	inf := &InferredGate{Argv: []string{"pytest", "-q"}}
	for _, c := range []struct {
		line  string
		rules int
		other bool
	}{
		{"pytest", 0, true},
		{"pytest", shape.VerdictFlagsRulesVersion, false},
		{"pytest -q", 0, false},
		{"pytest -q", shape.VerdictFlagsRulesVersion, false},
		{"pytest -k core", 0, true},
		{"pytest -k core", shape.VerdictFlagsRulesVersion, true},
	} {
		r := runOf(t, edit(1, "app/core.py"), gateCall(2, "pytest", store.ExecOK))
		vfRun(t, r, 2, c.line, c.rules)
		ranIn(r, "/repo", "")
		g, ok := gateNamed(giStop(r, nil, inf).Snap.Gates, InferredGateID)
		if !ok || g.State != Green || g.LastRun == nil {
			t.Fatalf("%q at rules %d: row %+v, want %s green from the run", c.line, c.rules, g, InferredGateID)
		}
		if g.LastRun.OtherArgs != c.other {
			t.Errorf("%q at rules %d: other arguments %v, want %v", c.line, c.rules, g.LastRun.OtherArgs, c.other)
		}
	}
}

// TestVF2c_ADeclarationIsReadAsWrittenAtEveryVersion: where the execution saw
// no input (no executed digest), asRan reads the declaration, whose runner
// the pre hook writes as written at every version (shape.DeriveDeclared), so
// a run at 28 is compared with the gate's words as written: `pytest -q` is
// the gate `pytest -q`'s own words and `pytest` is other arguments, as before
// 28. Break: read the declaration by its record's rules version.
func TestVF2c_ADeclarationIsReadAsWrittenAtEveryVersion(t *testing.T) {
	inf := &InferredGate{Argv: []string{"pytest", "-q"}}
	for _, c := range []struct {
		line  string
		other bool
	}{
		{"pytest -q", false},
		{"pytest", true},
	} {
		r := runOf(t, edit(1, "app/core.py"), gateCall(2, "pytest", store.ExecOK))
		vfRun(t, r, 2, c.line, shape.VerdictFlagsRulesVersion)
		execOf(r, 2).ExecutedDigest = ""
		ranIn(r, "/repo", "")
		g, ok := gateNamed(giStop(r, nil, inf).Snap.Gates, InferredGateID)
		if !ok || g.State != Green || g.LastRun == nil {
			t.Fatalf("%q: row %+v, want %s green from the run", c.line, g, InferredGateID)
		}
		if g.LastRun.OtherArgs != c.other {
			t.Errorf("%q read from its declaration at rules %d: other arguments %v, want %v", c.line, shape.VerdictFlagsRulesVersion, g.LastRun.OtherArgs, c.other)
		}
	}
}

// TestVF2b_TheIndexFamilyOfEitherDigestIsOwn: an index entry carries no rules
// version, so the inferred gate `pytest -q` owns the family of its words as
// 28 digests them and as a record before 28 did. Controls: neither digest of
// `pytest -k core`, nor either digest at another location, is its own.
// Break: read owns by the words of one version.
func TestVF2b_TheIndexFamilyOfEitherDigestIsOwn(t *testing.T) {
	inf := &InferredGate{Argv: []string{"pytest", "-q"}}
	g, _, ok := inferredGate(inf, dgKey, "/repo")
	if !ok || g.location == "" {
		t.Fatal("premise: no inferred gate with a location")
	}
	s, was := gateShape(inf.Argv, dgKey)
	if s.RunnerDigest == nil || was == nil || *was == *s.RunnerDigest {
		t.Fatalf("premise: `pytest -q` has digests %v and %v, want both, apart", s.RunnerDigest != nil, was != nil)
	}
	for _, d := range []string{*s.RunnerDigest, *was} {
		if !g.owns(d + "@" + g.location) {
			t.Errorf("the family %s at the gate's location is not its own", d)
		}
		if g.owns(d + "@elsewhere") {
			t.Errorf("the family %s at another location is the gate's own", d)
		}
	}
	o, owas := gateShape([]string{"pytest", "-k", "core"}, dgKey)
	if o.RunnerDigest == nil || owas == nil {
		t.Fatal("premise: `pytest -k core` has no runner digest")
	}
	for _, d := range []string{*o.RunnerDigest, *owas} {
		if g.owns(d + "@" + g.location) {
			t.Errorf("the family of `pytest -k core` (%s) is the gate `pytest -q`'s own", d)
		}
	}
}
