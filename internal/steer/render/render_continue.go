package render

import (
	"reflect"

	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// The texts of a Stop that is continued once. Each states what the record
// holds and that the turn was continued, never an order (STR-14). The aside
// is the person's alone: how often this happens and the command that stops
// it.

// ContinueUntestedBinding is claim-vs-record's slots for a gate with an edit
// after its last run, or never run.
type ContinueUntestedBinding struct {
	Gate slot.Gate `slot:"gate"`
	Self slot.Self `slot:"rashomon"`
}

// ContinueFailedBinding is claim-vs-record's slots for a gate whose last run
// exited with a failure.
type ContinueFailedBinding struct {
	Gate slot.Gate `slot:"gate"`
	Exit slot.Exit `slot:"exit"`
	Self slot.Self `slot:"rashomon"`
}

// ContinueFailedOutputBinding is that form for a failure with no exit code
// to name: one read from the run's output.
type ContinueFailedOutputBinding struct {
	Gate slot.Gate `slot:"gate"`
	Self slot.Self `slot:"rashomon"`
}

// ContinueRuleBinding is platform-rule's and ordering-rule's slots for a
// call of the turn that matched a rule, the id without its "spec:" prefix.
type ContinueRuleBinding struct {
	Rule slot.RuleID `slot:"rule_id"`
	Self slot.Self   `slot:"rashomon"`
}

// continueAside is the aside of every row below.
const continueAside = "once per turn; {rashomon} steer off stops every note to the agent"

// templatesContinue is the continued Stop's rows of the table templates
// returns.
func templatesContinue() map[templateKey]template {
	const rule = "rashomon record: this turn holds a call that matches rule {rule_id} of this project's spec. " +
		"This turn was continued once so the match can be addressed before it ends."
	return map[templateKey]template{
		{pattern.ClaimVsRecord, reflect.TypeOf(ContinueUntestedBinding{})}: {
			id: "stop-continue-untested/v1", aside: continueAside,
			format: "rashomon record: no {gate} run is recorded after the last edit. " +
				"This turn was continued once so the run can happen before it ends.",
		},
		{pattern.ClaimVsRecord, reflect.TypeOf(ContinueFailedBinding{})}: {
			id: "stop-continue-failed/v1", aside: continueAside,
			format: "rashomon record: the last {gate} run exited {exit} and no later pass is recorded. " +
				"This turn was continued once so the failure can be addressed before it ends.",
		},
		{pattern.ClaimVsRecord, reflect.TypeOf(ContinueFailedOutputBinding{})}: {
			id: "stop-continue-failed-output/v1", aside: continueAside,
			format: "rashomon record: the last {gate} run failed and no later pass is recorded. " +
				"This turn was continued once so the failure can be addressed before it ends.",
		},
		{pattern.PlatformRule, reflect.TypeOf(ContinueRuleBinding{})}: {id: "stop-continue-rule/v1", aside: continueAside, format: rule},
		{pattern.OrderingRule, reflect.TypeOf(ContinueRuleBinding{})}: {id: "stop-continue-order/v1", aside: continueAside, format: rule},
	}
}
