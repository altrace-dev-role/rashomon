package verify

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/gateout"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// TestR8485_PlatformFailureInputsKeepTheirValues is the director's guard on
// the commit of rulings 84 and 85 (ruling 98), written from 1975000f before
// that commit's first product line. knownFailed and certainFailure are the
// platform judge's only inputs from a run's outcome (platform.go:315-327,
// :355-359), and the commit maps both onto the shared value. Over no output
// and every gate_output kind (gateout.Kinds), each outcome, wrapped or not,
// backgrounded or not, masked or not, test or build kind, a runner's program
// or a delegate's, a printed status or not, and proven or not, each gives
// what its 1975000f body gives, copied below as want. failed, masked and
// emptyRun are read as they are: the commit does not change them. Kind and
// program do not reach either body at 1975000f; they vary because the
// value's no-run arm reads them. A wrapped run or a printed status with no
// output is skipped: classify never makes one, and failed reads the output.
func TestR8485_PlatformFailureInputsKeepTheirValues(t *testing.T) {
	one := 1
	type outcome struct {
		name string
		exit *int
	}
	outcomes := []outcome{{store.ExecOK, nil}, {store.ExecFailed, &one}, {store.ExecInterrupted, &one}, {store.ExecInterrupted, nil}}
	runs, known, split := 0, 0, 0
	for _, kindWord := range append([]string{""}, gateout.Kinds()...) {
		for _, o := range outcomes {
			for _, wrapped := range []bool{false, true} {
				for _, printed := range []bool{false, true} {
					if kindWord == "" && (wrapped || printed) {
						continue
					}
					for _, background := range []bool{false, true} {
						for _, mask := range []*string{nil, ptr(shape.MaskedTest)} {
							for _, runKind := range []string{kindTest, kindBuild} {
								for _, program := range []string{"go", "make"} {
									r := gateRun{Seq: 1, Kind: runKind, Program: program, Outcome: o.name, ExitCode: o.exit,
										Wrapped: wrapped, FromPrinted: printed, Backgrounded: background, Masked: mask}
									if kindWord != "" {
										r.Output = &store.GateOutput{Kind: kindWord}
									}
									wantKnown := !r.Backgrounded && !masked(&r) && !emptyRun(&r) && failed(&r)
									if got := knownFailed(&r); got != wantKnown {
										t.Errorf("output %q outcome %q exit %v wrapped %t printed %t background %t masked %v kind %q program %q: knownFailed %t, want %t",
											kindWord, o.name, o.exit, wrapped, printed, background, mask, runKind, program, got, wantKnown)
									}
									if wantKnown {
										known++
									}
									for _, proven := range []bool{false, true} {
										wantCertain := wantKnown && (proven || r.Output == nil || r.Output.Kind != outSummaryPass && r.Output.Kind != outPrintedPass)
										if got := certainFailure(&r, proven); got != wantCertain {
											t.Errorf("output %q outcome %q exit %v wrapped %t printed %t background %t masked %v kind %q program %q proven %t: certainFailure %t, want %t",
												kindWord, o.name, o.exit, wrapped, printed, background, mask, runKind, program, proven, got, wantCertain)
										}
										if wantKnown && !wantCertain {
											split++
										}
										runs++
									}
								}
							}
						}
					}
				}
			}
		}
	}
	// 4 outcomes x 2 x 2 x 2 x 2 x 2 proven = 128 with no output; 512 for
	// each of the nine kinds, which also vary wrapped and printed.
	if runs != 4736 {
		t.Fatalf("%d inputs, want 4736", runs)
	}
	// The known positives: the guard reads runs that failed, and runs where
	// the pass word parts knownFailed from certainFailure (ruling 71).
	if known == 0 || split == 0 {
		t.Fatalf("knownFailed held on %d inputs and parted from certainFailure on %d, want both above 0", known, split)
	}
}
