package verify

import (
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// StopContinueKind says which fact of a Stop continues the turn once.
type StopContinueKind string

// The three facts, in the order ContinueCause reads them.
const (
	ContinueFailed   StopContinueKind = "failed"   // a claim beside a gate whose last run failed
	ContinueUntested StopContinueKind = "untested" // a claim beside a gate with a write no run followed
	ContinueRule     StopContinueKind = "rule"     // a call that matched a trusted rule of the spec
)

// ContinueCause is the one fact a Stop continues the turn on; the zero value
// is none.
type ContinueCause struct {
	Kind StopContinueKind
	// Gate is the gate's name, in the slot's charset; "" for a rule.
	Gate string
	// State is the gate's state: Red, Stale or Absent.
	State State
	// Exit is the failed run's exit code; nil where the failure was read from
	// the run's output or the record holds no code.
	Exit *int
	// OutcomeFrom is OutcomeFromOutput where the failure was read from the
	// run's output, else "" (steer.Finding.OutcomeFrom).
	OutcomeFrom string
	// Rule is the violated rule; nil for a gate.
	Rule *RuleVerdict
	// Seqs are the record seqs the fact stands on, ascending.
	Seqs []int64
}

// untestedReasons are the reasons under which a gate has a covered write
// after its last run, or has one and never ran. Every other reason leaves
// the turn as it is: a run in the background, one whose status was hidden or
// not known, a tree another program moved, and an empty run, which stands
// over a write after it (gateTable), so that a test command that finds no
// test never holds the agent.
var untestedReasons = [...]Reason{NeverRunAfterWrite, WritesAfterGreen, RedThenWrites, MaskedThenWrites}

// ContinueCause is the fact v's turn is continued once on. A claim's gates
// come first, a failed one before an untested one, then the first violated
// rule a note can name. The claim is a strict one, so it stands beside no disclosure, in a
// message that does not end by asking the person something; the rule needs
// none. An incomplete record gives no cause. inferredNamed is whether the
// project names its inferred test command itself (InferredGate.Declared):
// one read by convention alone counts once the index has seen it run.
func (v *StopView) ContinueCause(inferredNamed bool) ContinueCause {
	if v.Snap.Recording != Complete {
		return ContinueCause{}
	}
	if !v.Scan.LastIsQuestion {
		claimed := v.strictlyClaimed()
		for _, read := range [...]func(*GateState) (ContinueCause, bool){v.failedCause, v.untestedCause} {
			for i := range v.Snap.Gates {
				g := &v.Snap.Gates[i]
				if !slices.Contains(claimed, SlotID(g.Gate)) || g.Gate == InferredGateID && !inferredNamed && g.Trust != trustBuiltin {
					continue
				}
				c, ok := read(g)
				if c.Gate = v.gateName(g); ok && c.Gate != "" {
					return c
				}
			}
		}
	}
	for _, r := range v.Violations {
		if ruleSlot(r.Rule).Validate() == nil && len(r.Seqs) > 0 {
			return ContinueCause{Kind: ContinueRule, Rule: &r, Seqs: slices.Clone(r.Seqs)}
		}
	}
	return ContinueCause{}
}

// strictlyClaimed is each gate a strict claim of the final message answers
// to: the turn's required gates of the claim's kind (mapGates).
func (v *StopView) strictlyClaimed() []SlotID {
	var ids []SlotID
	for _, c := range v.Scan.Claims {
		if c.Strict {
			ids = append(ids, c.Gates...)
		}
	}
	return ids
}

// failedCause is g's last run failed, with no covered write after it, in a
// turn that ran it or wrote: a turn that did neither left the failure as an
// earlier one had it.
func (v *StopView) failedCause(g *GateState) (ContinueCause, bool) {
	if g.State != Red || g.LastRun == nil || g.Reason != FailedExit && g.Reason != FailedOutput ||
		v.Turn.Writes == 0 && g.LastRun.Seq < v.Turn.FirstSeq {
		return ContinueCause{}, false
	}
	c := ContinueCause{Kind: ContinueFailed, State: g.State, Seqs: []int64{g.LastRun.Seq}}
	if g.Reason == FailedExit {
		c.Exit = g.LastRun.ExitCode
	}
	if g.LastRun.OutcomeFrom == SourceOutput {
		c.OutcomeFrom = OutcomeFromOutput
	}
	return c, true
}

// untestedCause is g holding a covered write with no run after it, whole or
// partial, in a turn that wrote.
func (v *StopView) untestedCause(g *GateState) (ContinueCause, bool) {
	if v.Turn.Writes == 0 || g.WritesSinceGreen == 0 || g.PartialRunsSince != 0 || g.LastWrite == nil ||
		!slices.Contains(untestedReasons[:], g.Reason) {
		return ContinueCause{}, false
	}
	state := g.State
	if state == Red { // red_then_writes: the failure is of files since changed
		state = Stale
	}
	return ContinueCause{Kind: ContinueUntested, State: state, Seqs: []int64{g.LastWrite.Seq}}, true
}

// gateName is the name the agent is told g by: a declared gate's id, as the
// end line names it, else its last run's runner or program. "" where the
// record gives neither, or the slot refuses it: the kind's word is no
// command, so a gate with no name continues nothing.
func (v *StopView) gateName(g *GateState) string {
	name, declared := strings.CutPrefix(g.Gate, "spec:")
	if !declared {
		name = v.Programs[g.Gate]
	}
	if slot.Gate(name).Validate() != nil {
		return ""
	}
	return name
}
