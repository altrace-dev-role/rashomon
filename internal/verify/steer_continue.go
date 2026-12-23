package verify

import (
	"errors"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/steer/render"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// continueKey is the dedupe key of a Stop's continue, with ":" and the
// rule's id after it for a rule's. No per-call note takes it: those key by
// the rule or the claim's class (keyFor), and a note of a rule already sent
// in the prompt would hold the continue as a repeat of it.
const continueKey = "stop"

var errNoCause = errors.New("verify: no cause to continue the turn on")

// Finding is c as the candidate the router reads at a Stop whose point is
// at, the last record seq the Stop read. Its level is its card row's. self
// is the words that run this binary, which the person's aside names; where
// they are a path the finding's Record names it rashomon, so the steer log
// holds no path. A cause with no card row or no text is an error.
func (c ContinueCause) Finding(at int64, self slot.Self) (steer.Finding, error) {
	id, kind, key, binding := c.card()
	if id == "" {
		return steer.Finding{}, errNoCause
	}
	row, ok := cardCeiling(id, kind, string(steer.EventStop), false)
	if !ok {
		return steer.Finding{}, errNoCause
	}
	priority, _ := pattern.Priority(id)
	f := steer.Finding{Pattern: id, Kind: kind, Key: key, Priority: priority, MaxLevel: row.level, StopForm: row.form,
		Evidence: slices.Clone(c.Seqs), AfterSeq: at, OutcomeFrom: c.OutcomeFrom}
	var err error
	if f.Message, err = render.New(id, binding(self)); err != nil {
		return steer.Finding{}, err
	}
	if self.ByPath() {
		if f.Record, err = render.New(id, binding(slot.SelfName)); err != nil {
			return steer.Finding{}, err
		}
	}
	return f, f.Check()
}

// card is c's pattern, kind and dedupe key, and its text's slots for the
// words that run the binary; "" for no cause.
func (c ContinueCause) card() (id pattern.ID, kind steer.Kind, key string, binding func(slot.Self) any) {
	gate := slot.Gate(c.Gate)
	switch {
	case c.Kind == ContinueUntested:
		return pattern.ClaimVsRecord, steer.Kind(c.State), continueKey, func(s slot.Self) any {
			return render.ContinueUntestedBinding{Gate: gate, Self: s}
		}
	case c.Kind == ContinueFailed && c.Exit != nil:
		return pattern.ClaimVsRecord, "red", continueKey, func(s slot.Self) any {
			return render.ContinueFailedBinding{Gate: gate, Exit: slot.Exit(*c.Exit), Self: s}
		}
	case c.Kind == ContinueFailed:
		return pattern.ClaimVsRecord, "red", continueKey, func(s slot.Self) any {
			return render.ContinueFailedOutputBinding{Gate: gate, Self: s}
		}
	case c.Kind == ContinueRule && c.Rule != nil:
		rule := ruleSlot(c.Rule.Rule)
		id, kind = pattern.PlatformRule, "edit"
		switch c.Rule.Kind {
		case spec.ForbidCommand:
			kind = "command"
		case spec.Order:
			id, kind = pattern.OrderingRule, ""
		}
		return id, kind, continueKey + ":" + string(rule), func(s slot.Self) any {
			return render.ContinueRuleBinding{Rule: rule, Self: s}
		}
	}
	return "", "", "", nil
}

// ruleSlot is a declared rule's id without its "spec:" prefix, as a note
// names it.
func ruleSlot(id SlotID) slot.RuleID { return slot.RuleID(strings.TrimPrefix(string(id), "spec:")) }
