package main

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/gateout"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// TestVR_T60_Case2b_GoTestThenDiffExitsOneOutputOverTheScanCap: the twin of
// T60 case 2 (the manager's item 3 of 7:32:48 PM, wanted by the pm ruling 105 as
// a pin of a stated limit and not as a landing condition). It is the same line
// and the same arrangement as case 2, with an output the hook cannot read whole:
// the call fails with the error text "Exit code 1", a newline and
// gateout.MaxScanBytes+1 bytes, which is under the payload cap (hookio
// MaxPayloadBytes, 8 MiB) and over the scan cap (1 MiB). By readOutputStated in
// internal/hook (a read of the code, not a run) its gate_output reads unread,
// reason too_large. The engineer states the limit of the commit of rulings 84
// and 85 as: a line whose output passes the scan cap stays red by its exit. The
// row pins it: the gate row whose last run holds the unread output reads red and
// its reason is the exit (verify.FailedExit), not the output.
//
// The arrangement is held: where no gate row's last run holds an unread output,
// the output was read some other way (or the hook ran out of its budget on a
// slow machine) and the row would pin nothing, so it stops as an arrangement
// failure and is not a FAILS row. vrLogOutputKinds prints each row's kind and
// reason either way. The text is the same bytes in both histories and is built
// once.
func TestVR_T60_Case2b_GoTestThenDiffExitsOneOutputOverTheScanCap(t *testing.T) {
	const what = "go test then git diff --exit-code exits 1, output over gateout.MaxScanBytes"
	output := strings.Repeat("x", gateout.MaxScanBytes+1)
	vrHistories(t, func(t *testing.T, h vrHistory) {
		v, line := vrT60Go(t, h, vrGoDiffLine, output)
		vrLogOutputKinds(t, v)
		t.Logf("the next prompt's note names packages %v; the end line says verified: %v", owedNote(v, nil).Packages, vrSaysVerified(line))
		var unread []verify.GateState
		for _, g := range v.Snap.Gates {
			if g.LastRun != nil && g.LastRun.GateOutput != nil && g.LastRun.GateOutput.Kind == "unread" {
				unread = append(unread, g)
			}
		}
		if len(unread) == 0 {
			t.Fatalf("arrangement: no gate row's last run holds an unread output, so the output over the scan cap was not read as one and the row would pin nothing; the gate_output lines above say what it read as")
		}
		t.Run("gate-row-reads-red-by-its-exit", func(t *testing.T) {
			for _, g := range unread {
				if g.State != verify.Red || g.Reason != verify.FailedExit {
					t.Errorf("%s: gate %s reads %s with reason %s; want %s with reason %s; line:\n%s", what, g.Gate, g.State, g.Reason, verify.Red, verify.FailedExit, line)
				}
			}
		})
	})
}
