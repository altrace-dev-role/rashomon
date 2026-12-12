package main

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// TestLW1q_TheVerbQuotesAFamilyAndAUnitItFindsByDigest (lwRows, TREENAME1):
// the verb's rows (ledgerText) print the family ledgerFamilies finds by
// digest over the view's gates, and a turn row's Unit, Go-quoted where the
// name holds a space, a double quote or a backslash; a project folder named
// with one is enough, as a runner's family ends in its folder. The quoted
// forms are written out, never computed. ledgerRow given a family is held
// by TestLedgerRowQuotesNames; lwRows, which prints names bare, is not
// compared here. Break: print the family or the Unit bare, or find the
// family by another digest.
func TestLW1q_TheVerbQuotesAFamilyAndAUnitItFindsByDigest(t *testing.T) {
	turn := verify.Window{From: 7}
	for _, c := range []struct{ family, familyQuoted, unit, unitQuoted string }{
		{"r:go-test@d:my repo", `"r:go-test@d:my repo"`, "pkg/my unit", `"pkg/my unit"`},
		{`r:go-test@d:a"b`, `"r:go-test@d:a\"b"`, `pkg/a"b`, `"pkg/a\"b"`},
		{`r:go-test@d:a\b`, `"r:go-test@d:a\\b"`, `pkg\a`, `"pkg\\a"`},
	} {
		var v verify.StopView
		v.Snap.Gates = []verify.GateState{{Gate: "learned:go-test", Family: c.family}}
		session := verify.ObligationID(verify.ScopeSession, verify.GateAfterWrite, c.family)
		turnRow := verify.TurnObligationID(verify.GateAfterWrite, c.family, turn, c.unit)
		v.Obligations = []verify.Obligation{
			{ID: session, Scope: verify.ScopeSession, Kind: verify.GateAfterWrite, Source: "gate", State: verify.ObligationMet},
			{ID: turnRow, Scope: verify.ScopeTurn, Kind: verify.GateAfterWrite, Source: "gate", State: verify.ObligationMet, Unit: c.unit},
		}
		want := session + " session gate_after_write gate met - " + c.familyQuoted + "\n" +
			turnRow + " turn gate_after_write gate met - " + c.familyQuoted + " 7 " + c.unitQuoted + "\n"
		if got := ledgerText(stopReplay{View: v, Turn: turn}); !strings.HasSuffix(got, want) {
			t.Errorf("family %q, Unit %q: the verb printed\n%s\nwant its rows\n%s", c.family, c.unit, got, want)
		}
	}
}
