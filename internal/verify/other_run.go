package verify

import (
	"github.com/altrace-dev-role/rashomon/internal/gateout"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// A failing summary read in any words (rules version 31). A gate whose runner
// has a row of its own binds such a call by its parser, as it binds a
// wrapper's (readBy), and is red. A delegate's gate (npm test, make test)
// cannot: its steps are the project's own, so the record cannot say that the
// failing run was the gate's. It can say that the pass is no longer the last
// word, and the gate is then unknown (doubt).

// readLater sets on c how e's output, a failing summary, may stand against a
// gate it did not bind: other for a call in words no list reads
// (gateout.OtherRun), failedRun for that call or a wrapper's.
func (c *lineRun) readLater(other bool, e *store.Execution) {
	c.other = other
	c.failedRun = c.wrapper && e.RulesVersion >= shape.AnyWordsRulesVersion &&
		gateout.RunnerRead(c.Output) && c.Output.Kind == outSummaryFail
}

// doubtedBy: a test run that failed at the gate's location in a call the gate,
// a delegate's, did not bind. The call is not matched, so no learned row
// is absorbed by it.
func (g *declaredGate) doubtedBy(c *lineRun) bool {
	return g.delegate && c.failedRun && g.location != "" && c.Location == g.location
}

// later is the one of a and c with the higher Seq; a may be nil.
func later(a, c *lineRun) *lineRun {
	if a == nil || c.Seq > a.Seq {
		return c
	}
	return a
}

// doubt is s with its last run the failing run c, where c came after the pass
// that made s Green, or after the last write of a gate that has not run since
// it: unknown, never red, since the failing run may not be the gate's. A red
// or an unknown row stays, and so does a row whose own run came later.
func (s *GateState) doubt(c *lineRun) {
	if c == nil || s.LastRun != nil && s.LastRun.Seq > c.Seq {
		return
	}
	switch s.State {
	case Green:
	case Absent, Stale:
		if s.LastWrite == nil || c.Seq < s.LastWrite.Seq {
			return
		}
	default:
		return
	}
	s.State, s.Reason, s.LastRun = Unknown, OutcomeUnknown, runRef(&c.gateRun)
	s.LastRun.Wrapped = WrapDoubt
}

// markOther sets RunRef.Other on the last run of a gate that read it in one of
// cands' calls in other words.
func (s *GateState) markOther(cands []lineRun) {
	if s.LastRun == nil || s.LastRun.Wrapped != WrapRead {
		return
	}
	for i := range cands {
		if cands[i].other && cands[i].Seq == s.LastRun.Seq {
			s.LastRun.Other = true
			return
		}
	}
}
