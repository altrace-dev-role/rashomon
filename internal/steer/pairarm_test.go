package steer

import "testing"

// TestPAIR_FindingArmOffSpendsTheBudgetAndPrintsNothing: a finding that
// says its own arm is off is decided and charged as a delivered note, then
// withheld, so the arm that was given the note and the arm that was not get
// the same later notes (LEARNING.md 6.1). The same five calls as arm off's
// test run twice, the second time with the first call's winner withheld by
// its own arm: that call prints nothing and its line is suppressed arm_off,
// the line carries arm off, and every later line is the other run's.
func TestPAIR_FindingArmOffSpendsTheBudgetAndPrintsNothing(t *testing.T) {
	calls := func(withhold bool) [][]Finding {
		first := regressionNote(t, "go test", 5, "a", LevelNudge)
		first.ArmOff = withhold
		return [][]Finding{
			{first, regressionNote(t, "go vet", 6, "b", LevelNudge)},
			{staleNote(t, "make", 7)},
			{maskedNote(t, "d", 8)},
			{regressionNote(t, "cargo test", 9, "e", LevelNudge)},
			{regressionNote(t, "go test", 10, "a", LevelNudge)},
		}
	}
	run := func(withhold bool) ([]Output, []Line) {
		ctx := routerContext(t)
		var outs []Output
		for _, fs := range calls(withhold) {
			outs = append(outs, Route(ctx, fs))
			ctx.NowUnixMS += 1000
		}
		return outs, steerLines(t, ctx)
	}
	givenOut, givenLog := run(false)
	heldOut, heldLog := run(true)

	if givenOut[0] == (Output{}) {
		t.Fatal("premise: the first call prints nothing with no arm")
	}
	if heldOut[0] != (Output{}) {
		t.Errorf("the withheld call printed %+v", heldOut[0])
	}
	if len(givenLog) != len(heldLog) {
		t.Fatalf("the logs differ in length: %d and %d", len(givenLog), len(heldLog))
	}
	wantLine(t, heldLog[0], LineStateSuppressed, SuppressedByArmOff, DeliveryShadow)
	if heldLog[0].Arm != ArmOff || givenLog[0].Arm == ArmOff {
		t.Errorf("arms: withheld %q, given %q", heldLog[0].Arm, givenLog[0].Arm)
	}
	for i := 1; i < len(givenLog); i++ {
		g, h := givenLog[i], heldLog[i]
		if g.State != h.State || byOf(g) != byOf(h) || deliveryOf(g) != deliveryOf(h) || g.Key != h.Key || g.Arm != h.Arm {
			t.Errorf("line %d: given %s %q %q, withheld %s %q %q", i, g.Key, g.State, byOf(g), h.Key, h.State, byOf(h))
		}
	}
	for i := 1; i < len(givenOut); i++ {
		if givenOut[i] != heldOut[i] {
			t.Errorf("call %d printed %+v given and %+v withheld", i, givenOut[i], heldOut[i])
		}
	}
}

// TestPAIR_OnlyANoteIsWithheldByItsArm: a finding whose arm is off but whose
// level is a flag prints as any flag does; the pair's arm is a note's.
func TestPAIR_OnlyANoteIsWithheldByItsArm(t *testing.T) {
	ctx := routerContext(t)
	f := regressionNote(t, "go test", 5, "a", LevelFlag)
	f.ArmOff = true
	if out := Route(ctx, []Finding{f}); out.SystemMessage == "" {
		t.Errorf("a flag was withheld: %+v", out)
	}
}
