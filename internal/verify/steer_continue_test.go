package verify

import (
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// TestStopContinue_FindingOfACause: each cause becomes a finding the router
// admits, at the stop level its card row gives, under a key no per-call note
// of the prompt uses, so a rule's note already sent does not hold the Stop's
// continue as a repeat of it.
func TestStopContinue_FindingOfACause(t *testing.T) {
	one := 1
	rule := func(id SlotID, k spec.RuleKind) *RuleVerdict {
		return &RuleVerdict{Rule: id, Kind: k, Verdict: Violation, Seqs: []int64{3, 5}}
	}
	for _, c := range []struct {
		name string
		in   ContinueCause
		id   pattern.ID
		kind steer.Kind
		key  string
		tmpl string
	}{
		{"never run", ContinueCause{Kind: ContinueUntested, Gate: "go test", State: Absent, Seqs: []int64{3}}, pattern.ClaimVsRecord, "absent", "stop", "stop-continue-untested/v1"},
		{"edited since", ContinueCause{Kind: ContinueUntested, Gate: "go test", State: Stale, Seqs: []int64{3}}, pattern.ClaimVsRecord, "stale", "stop", "stop-continue-untested/v1"},
		{"failed", ContinueCause{Kind: ContinueFailed, Gate: "go test", State: Red, Exit: &one, Seqs: []int64{3}}, pattern.ClaimVsRecord, "red", "stop", "stop-continue-failed/v1"},
		{"failed by its output", ContinueCause{Kind: ContinueFailed, Gate: "go test", State: Red, OutcomeFrom: OutcomeFromOutput, Seqs: []int64{3}}, pattern.ClaimVsRecord, "red", "stop", "stop-continue-failed-output/v1"},
		{"a forbidden command", ContinueCause{Kind: ContinueRule, Rule: rule("spec:no-force", spec.ForbidCommand), Seqs: []int64{3, 5}}, pattern.PlatformRule, "command", "stop:no-force", "stop-continue-rule/v1"},
		{"a protected path", ContinueCause{Kind: ContinueRule, Rule: rule("spec:keep-ci", spec.ProtectPath), Seqs: []int64{3, 5}}, pattern.PlatformRule, "edit", "stop:keep-ci", "stop-continue-rule/v1"},
		{"an order", ContinueCause{Kind: ContinueRule, Rule: rule("spec:test-first", spec.Order), Seqs: []int64{3, 5}}, pattern.OrderingRule, "", "stop:test-first", "stop-continue-order/v1"},
	} {
		f, err := c.in.Finding(9, "/opt/p/rashomon")
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if err := f.Check(); err != nil {
			t.Errorf("%s: the router refuses it: %v", c.name, err)
		}
		if f.Pattern != c.id || f.Kind != c.kind || f.Key != c.key || f.MaxLevel != steer.LevelStop || f.StopForm != steer.StopFormStopContinue {
			t.Errorf("%s: %s/%q key %q level %d form %q, want %s/%q key %q at stop_continue", c.name, f.Pattern, f.Kind, f.Key, f.MaxLevel, f.StopForm, c.id, c.kind, c.key)
		}
		if f.AfterSeq != 9 || !slices.Equal(f.Evidence, c.in.Seqs) || f.OutcomeFrom != c.in.OutcomeFrom {
			t.Errorf("%s: after %d evidence %v outcome from %q", c.name, f.AfterSeq, f.Evidence, f.OutcomeFrom)
		}
		if f.Message.Template() != c.tmpl || !strings.Contains(f.Message.Aside(), "'/opt/p/rashomon' steer off") {
			t.Errorf("%s: template %q aside %q", c.name, f.Message.Template(), f.Message.Aside())
		}
		// The steer log keeps no path of the person's machine.
		if f.Record.Text() != f.Message.Text() || !strings.Contains(f.Record.Aside(), "; rashomon steer off") {
			t.Errorf("%s: record %q aside %q, want the agent's text and the command by name", c.name, f.Record.Text(), f.Record.Aside())
		}
	}
	byName, err := ContinueCause{Kind: ContinueUntested, Gate: "go test", State: Absent, Seqs: []int64{3}}.Finding(9, slot.SelfName)
	if err != nil || byName.Record.Template() != "" || !strings.Contains(byName.Message.Aside(), "; rashomon steer off") {
		t.Errorf("by name: %v, record %q, aside %q; want no record form of its own", err, byName.Record.Template(), byName.Message.Aside())
	}
	if _, err := (ContinueCause{}).Finding(9, slot.SelfName); err == nil {
		t.Error("no cause gave a finding")
	}
}

// TestStopContinue_ARuleTheNoteCannotNameIsPassedOver: the text names the
// rule, so a violation whose id the slot refuses yields to the next.
func TestStopContinue_ARuleTheNoteCannotNameIsPassedOver(t *testing.T) {
	v := StopView{Snap: Snapshot{Recording: Complete}}
	v.Violations = []RuleVerdict{{Rule: "spec:Not_An_Id", Seqs: []int64{1}}, {Rule: "spec:no-force", Seqs: []int64{2}}}
	if got := v.ContinueCause(false); got.Rule == nil || got.Rule.Rule != "spec:no-force" {
		t.Errorf("cause %+v, want the rule the note can name", got)
	}
}
