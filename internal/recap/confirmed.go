package recap

import (
	"strconv"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// ContinuedAt is the record seq at which a Stop continued promptID's turn in
// sessionID (ClaimContinue), 0 where none did, where a Stop has used the mark
// since, and where the file does not read. The Stop that ends the turn reads
// it before its own claim drops it.
func ContinuedAt(root, sessionID, promptID string) int64 {
	if sessionID == "" || promptID == "" || !storeExists(root) {
		return 0
	}
	s, err := readState(statePath(root))
	if err != nil || s.Continued[sessionID] != promptID {
		return 0
	}
	return s.ContinuedAt[sessionID]
}

// confirmedLine is the line that a turn continued once has since had its
// check pass (S17): under a verified row, the latest check whose passing run
// came after at, the seq the continued Stop stood at. Without it a turn the
// agent went back and checked ends in the same words as one nobody sent
// back. "" with no continue (at 0), on any other row, where the passing run
// ran less than the one that failed (Narrowed), and where no check's own
// words passed since: a missing cause is no proof, since a final message
// that drops its claim has none either.
func confirmedLine(v verify.StopView, at int64) string {
	if at == 0 || v.Summary.Row != verify.RowVerified || v.Summary.Narrowed != nil {
		return ""
	}
	t := turnGates(v)
	var last *verify.GateState
	for i := range t.gates {
		g := &t.gates[i]
		if r := g.LastGreen; g.State == verify.Green && r != nil && r.Seq > at && !r.OtherArgs &&
			(last == nil || r.Seq > last.LastGreen.Seq) {
			last = g
		}
	}
	if last == nil {
		return ""
	}
	line := func(name string) string {
		return continuation() + "Confirmed: continued once, then " + name + " passed (call " + strconv.FormatInt(last.LastGreen.Seq, 10) + ")."
	}
	s := line(t.name(last))
	if columns(s) > lineColumns {
		s = line("the check")
	}
	return s + "\n"
}
