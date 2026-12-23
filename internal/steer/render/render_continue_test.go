package render

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// TestStopContinue_Texts: the text of each continued Stop, word for word, and
// the person's aside, which says how often it happens and what turns it off.
// The aside names the binary by its path where the person has no rashomon on
// theirs, and the agent's text does not change with it.
func TestStopContinue_Texts(t *testing.T) {
	const (
		tail  = "once per turn; rashomon steer off stops every note to the agent"
		tailP = "once per turn; '/opt/p/rashomon' steer off stops every note to the agent"
	)
	for _, self := range []struct {
		v     slot.Self
		aside string
	}{{slot.SelfName, tail}, {"/opt/p/rashomon", tailP}} {
		for _, c := range []struct {
			p    pattern.ID
			b    any
			want string
		}{
			{pattern.ClaimVsRecord, ContinueUntestedBinding{Gate: "go test", Self: self.v},
				"rashomon record: no 'go test' run is recorded after the last edit. This turn was continued once so the run can happen before it ends."},
			{pattern.ClaimVsRecord, ContinueFailedBinding{Gate: "go test", Exit: 1, Self: self.v},
				"rashomon record: the last 'go test' run exited 1 and no later pass is recorded. This turn was continued once so the failure can be addressed before it ends."},
			{pattern.ClaimVsRecord, ContinueFailedOutputBinding{Gate: "go test", Self: self.v},
				"rashomon record: the last 'go test' run failed and no later pass is recorded. This turn was continued once so the failure can be addressed before it ends."},
			{pattern.PlatformRule, ContinueRuleBinding{Rule: "no-force", Self: self.v},
				"rashomon record: this turn holds a call that matches rule no-force of this project's spec. This turn was continued once so the match can be addressed before it ends."},
			{pattern.OrderingRule, ContinueRuleBinding{Rule: "test-first", Self: self.v},
				"rashomon record: this turn holds a call that matches rule test-first of this project's spec. This turn was continued once so the match can be addressed before it ends."},
		} {
			m, err := New(c.p, c.b)
			if err != nil {
				t.Errorf("%T: %v", c.b, err)
				continue
			}
			if m.Text() != c.want || m.Aside() != self.aside {
				t.Errorf("%T:\n text %q\nwant %q\naside %q\nwant %q", c.b, m.Text(), c.want, m.Aside(), self.aside)
			}
		}
	}
}
