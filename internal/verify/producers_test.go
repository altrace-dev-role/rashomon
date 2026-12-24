package verify

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// TestPG5_ForbidCodeUnknownCarriesContentNotRead: a forbid_code rule over a
// write whose content no post read owes an unknown row that says why, in the
// row and in its JSON. A row that is met, one unknown for no fixed reason, and
// a decided verdict that carries a reason all say none, and their JSON has no
// reason key.
func TestPG5_ForbidCodeUnknownCarriesContentNotRead(t *testing.T) {
	sp := ruleSpec(spec.Trusted, noTodo())
	r := runOf(t, edit(1, "src/a.go"))
	_, obs := specLedgerAt(r, sp, stopPoint(r))
	rows := specRows(obs)
	if len(rows) != 1 || rows[0].State != ObligationUnknown || rows[0].Reason != ReasonContentNotRead {
		t.Fatalf("rows %+v, want one unknown, reason %q", rows, ReasonContentNotRead)
	}
	if b := string(encodeObs(t, rows)); !strings.Contains(b, `"reason":"content not read"`) {
		t.Errorf("encoded %s, want its reason", b)
	}

	snap := Snapshot{Recording: Complete, SpecVerdicts: []RuleVerdict{
		{Rule: "spec:held", Verdict: NoRecordedViolation, trust: spec.Trusted},
		{Rule: "spec:bare", Verdict: RuleUnknown, trust: spec.Trusted},
		{Rule: "spec:broken", Verdict: Violation, Seqs: []int64{3}, trust: spec.Trusted, reason: ReasonContentNotRead},
	}}
	others := specObligations(ScopeSession, snap)
	if len(others) != 3 {
		t.Fatalf("rows %+v, want three", others)
	}
	for _, o := range others {
		if b, err := json.Marshal(o); err != nil || o.Reason != "" || strings.Contains(string(b), "reason") {
			t.Errorf("%s row says reason %q: %s, %v", o.State, o.Reason, b, err)
		}
	}
}

// TestPG7_ProposedCheckRowNeedsRedWriteGreen: a proposed check is met only
// where it was seen red, then written for, then seen green. A pass with no
// red before it, a re-run with no write between, and a write after the green
// are unmet; a check that never ran is open, whatever was written.
func TestPG7_ProposedCheckRowNeedsRedWriteGreen(t *testing.T) {
	for _, c := range []struct {
		name              string
		red, write, green int64
		want              ObligationState
		cites             []int64
	}{
		{"red, write, green", 3, 5, 7, ObligationMet, []int64{3, 5, 7}},
		{"no red", 0, 5, 7, ObligationUnmet, []int64{5, 7}},
		{"no write", 3, 0, 7, ObligationUnmet, []int64{3, 7}},
		{"write before the red", 5, 3, 7, ObligationUnmet, []int64{3, 5, 7}},
		{"write after the green", 3, 9, 7, ObligationUnmet, []int64{3, 7, 9}},
		{"red alone", 3, 0, 0, ObligationUnmet, []int64{3}},
		{"never ran", 0, 0, 0, ObligationOpen, nil},
		{"written, never ran", 0, 5, 0, ObligationOpen, []int64{5}},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := ProposedCheckRow("g:r#a", "tests", "TestA", c.red, c.write, c.green, true)
			obs := producedObligations(ScopeSession, &Snapshot{Recording: Complete}, []ProducedRow{p})
			if len(obs) != 1 {
				t.Fatalf("rows %+v, want one", obs)
			}
			wantRow(t, obs[0], c.want, c.cites...)
			if obs[0].Kind != ProposedCheck || obs[0].Source != "tests" || obs[0].Unit != "g:r#a" ||
				obs[0].ID != ObligationID(ScopeSession, ProposedCheck, ProducedFamily(p)) {
				t.Errorf("row %+v, want a proposed_check of tests about g:r#a under its family's id", obs[0])
			}
		})
	}
}

// TestPG5_ProducedUnknownNeverMet: a row its producer could not decide is
// unknown, whatever else it says (INV-2). Witness: the same row known is met.
func TestPG5_ProducedUnknownNeverMet(t *testing.T) {
	snap := &Snapshot{Recording: Complete}
	for _, known := range []bool{true, false} {
		want := map[bool]ObligationState{true: ObligationMet, false: ObligationUnknown}[known]
		for _, obs := range producedObligations(ScopeSession, snap, []ProducedRow{
			ProposedCheckRow("g:r#a", "tests", "TestA", 3, 5, 7, known),
			{Kind: PlatformImpact, Unit: "g:r#a", Source: "consumers", Subject: "g:r#b", Seqs: []int64{7}, Met: true, Known: known},
		}) {
			if obs.State != want {
				t.Errorf("known %t: %s reads %s, want %s", known, obs.Kind, obs.State, want)
			}
		}
	}
}

// TestPG5_ProducedIncompleteIsUnknown: over a record not Complete every
// produced row is unknown, the ones its producer called met or open among
// them.
func TestPG5_ProducedIncompleteIsUnknown(t *testing.T) {
	obs := producedObligations(ScopeSession, &Snapshot{Recording: "incomplete"}, []ProducedRow{
		ProposedCheckRow("g:r#a", "tests", "TestA", 3, 5, 7, true),
		ProposedCheckRow("g:r#a", "tests", "TestB", 0, 0, 0, true),
	})
	if len(obs) != 2 {
		t.Fatalf("rows %+v, want two", obs)
	}
	for _, o := range obs {
		if o.State != ObligationUnknown {
			t.Errorf("row %+v, want unknown", o)
		}
	}
}

// TestPG5_ProducedRowsJoinTheStopsLedger: a Stop places each produced row once,
// the first of an id, after the session's own rows and before the turn's, and
// carries the rows it was given for a reader to name them by. A kind no
// producer emits is dropped, and two rows that differ in where their source
// and unit part have two ids.
func TestPG5_ProducedRowsJoinTheStopsLedger(t *testing.T) {
	r := inPrompt(runOf(t, edit(1, "pkg/a.go"), gateCall(2, "go-test", store.ExecOK)), "p1")
	first := ProposedCheckRow("g:r#a", "tests", "TestA", 0, 0, 0, true)
	again := ProposedCheckRow("g:r#a", "tests", "TestA", 3, 5, 7, true)
	in := StopInput{PromptID: "p1", Produced: []ProducedRow{first, again, {Kind: GateAfterWrite, Unit: "g:r#a", Known: true, Met: true}}}
	v := stopOf(r, nil, "s1", in)
	at := slices.IndexFunc(v.Obligations, func(o Obligation) bool { return o.Kind == ProposedCheck })
	turn := slices.IndexFunc(v.Obligations, func(o Obligation) bool { return o.Scope == ScopeTurn })
	if at < 1 || turn != at+1 {
		t.Fatalf("proposed_check at %d, the turn's first row at %d of %+v; want it last of the session's rows", at, turn, v.Obligations)
	}
	wantRow(t, v.Obligations[at], ObligationOpen)
	if len(v.Produced) != 3 {
		t.Errorf("the view carries %+v, want the three rows it was given", v.Produced)
	}
	if bare := stopOf(r, nil, "s1", StopInput{PromptID: "p1"}); len(bare.Obligations) != len(v.Obligations)-1 {
		t.Errorf("%d rows with nothing produced and %d with, want one more", len(bare.Obligations), len(v.Obligations))
	}
	if ProducedFamily(ProducedRow{Source: "ab", Unit: "c"}) == ProducedFamily(ProducedRow{Source: "a", Unit: "bc"}) {
		t.Error("two rows share a family")
	}
}

// TestPG8_LedgerAllMet: a ledger is all met only on a green record where every
// one of at least one row is met: an unknown row, an open one, an empty ledger
// and a record not green each hold it back.
func TestPG8_LedgerAllMet(t *testing.T) {
	row := func(s ObligationState) Obligation { return Obligation{State: s} }
	for _, c := range []struct {
		name  string
		green bool
		obs   []Obligation
		want  bool
	}{
		{"every row met", true, []Obligation{row(ObligationMet), row(ObligationMet)}, true},
		{"the record not green", false, []Obligation{row(ObligationMet)}, false},
		{"no rows", true, nil, false},
		{"one unknown", true, []Obligation{row(ObligationMet), row(ObligationUnknown)}, false},
		{"one open", true, []Obligation{row(ObligationOpen), row(ObligationMet)}, false},
		{"one unmet", true, []Obligation{row(ObligationUnmet)}, false},
	} {
		v := StopView{Snap: Snapshot{RecordGreen: c.green}, Obligations: c.obs}
		if got := LedgerAllMet(v.Snap, c.obs); got != c.want || v.AllMet() != got {
			t.Errorf("%s: LedgerAllMet %t, the view's %t, want %t", c.name, got, v.AllMet(), c.want)
		}
	}
}
