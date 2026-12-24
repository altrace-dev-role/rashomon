package main

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// TestReportLedger_PrintsForbidCodeReason: the header says the ledger is open
// and names each row left undecided for a stated reason, before the rows; the
// row itself keeps its seven columns.
func TestReportLedger_PrintsForbidCodeReason(t *testing.T) {
	const rule = "spec:no-todo"
	id := verify.ObligationID(verify.ScopeSession, verify.SpecRule, rule)
	var v verify.StopView
	v.Snap.RecordGreen = true
	v.Snap.SpecVerdicts = []verify.RuleVerdict{{Rule: rule, Kind: spec.ForbidCode, Verdict: verify.RuleUnknown}}
	v.Obligations = []verify.Obligation{{ID: id, Scope: verify.ScopeSession, Kind: verify.SpecRule, Source: "spec",
		State: verify.ObligationUnknown, Reason: verify.ReasonContentNotRead}}
	want := "ledger: open\nundecided: spec:no-todo (content not read)\n" + id + " session spec_rule spec unknown - spec:no-todo\n"
	if got := ledgerText(stopReplay{View: v}); !strings.HasSuffix(got, want) {
		t.Errorf("the verb printed\n%s\nwant it to end\n%s", got, want)
	}

	v.Obligations[0].State, v.Obligations[0].Reason = verify.ObligationMet, ""
	want = "ledger: all-met\n" + id + " session spec_rule spec met - spec:no-todo\n"
	if got := ledgerText(stopReplay{View: v}); !strings.HasSuffix(got, want) || strings.Contains(got, "undecided:") {
		t.Errorf("all met: the verb printed\n%s\nwant it to end\n%s", got, want)
	}

	v.Obligations = nil
	if got := ledgerText(stopReplay{View: v}); !strings.HasSuffix(got, "ledger: open\nno obligation rows at seq 0\n") {
		t.Errorf("an empty ledger printed\n%s\nwant it open", got)
	}
}

// TestReportLedger_NamesProducedAndWindowRows: a produced row is named by its
// source, unit and subject in seven columns, and a subtask's or commit's row
// by its gate, with its window's From and its unit after it, as a turn's.
func TestReportLedger_NamesProducedAndWindowRows(t *testing.T) {
	const family = "r:go-test@d:repo"
	for _, scope := range []string{verify.ScopeSubtask, verify.ScopeCommit} {
		w := verify.Window{Scope: scope, From: 7, To: 9}
		p := verify.ProposedCheckRow("g:r#a", "tests", "TestA", 0, 0, 0, true)
		var v verify.StopView
		v.Snap.Gates = []verify.GateState{{Gate: "learned:go-test", Family: family}}
		v.Produced = []verify.ProducedRow{p}
		check := verify.ObligationID(verify.ScopeSession, verify.ProposedCheck, verify.ProducedFamily(p))
		window := verify.WindowObligationID(scope, verify.GateAfterWrite, family, w, "")
		v.Obligations = []verify.Obligation{
			{ID: check, Scope: verify.ScopeSession, Kind: verify.ProposedCheck, Source: "tests", State: verify.ObligationOpen, Unit: "g:r#a"},
			{ID: window, Scope: scope, Kind: verify.GateAfterWrite, Source: "learned", State: verify.ObligationMet, Evidence: []int64{8}},
		}
		want := check + " session proposed_check tests open - prod:5:tests:5:g:r#a:TestA\n" +
			window + " " + scope + " gate_after_write learned met 8 " + family + " 7 -\n"
		if got := ledgerText(stopReplay{View: v, Turn: w}); !strings.HasSuffix(got, want) {
			t.Errorf("%s: the verb printed\n%s\nwant its rows\n%s", scope, got, want)
		}
	}
}
