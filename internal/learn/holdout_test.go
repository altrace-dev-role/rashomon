package learn

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/steer"
)

// promoting is a verdict that backs a raise; each refusal below breaks one
// part of it.
var promoting = HoldoutVerdict{Decision: DecisionPromote, Reason: "the lower bound is above 0", Effect: 0.2,
	IntervalLo: 0.1, IntervalHi: 0.3, IntervalOK: true, HoldoutN: 40, TreatedN: 40, HoldoutRec: 16, TreatedRec: 8, Look: 40}

// keyedLedger is a saved ledger of twoLessons in which npm-ci has a key and is
// on probation, and go-test-cwd is still proposed.
func keyedLedger(t *testing.T, root string) *Ledger {
	t.Helper()
	l := open(t, root, t0)
	importText(t, l, twoLessons)
	k := keyOfRun(t, rerunCmd)
	i := l.index("npm-ci")
	l.file.Lessons[i].Key, l.file.Lessons[i].Mode = &k, ModePreventive
	if err := l.Approve("npm-ci", t1); err != nil {
		t.Fatal(err)
	}
	if err := l.Save(); err != nil {
		t.Fatal(err)
	}
	return l
}

// TestP10_TierRaiseRequiresHoldoutComparison (PF-HD14): a lesson with a key
// does not reach proven by its labels, whatever they say, and RaiseTier takes
// it there only on a verdict whose own numbers back it. The raise outlives a
// reopen, though the lesson's pairs move no tally, and its verdict stays in
// lessons.json and out of the file delivery reads.
func TestP10_TierRaiseRequiresHoldoutComparison(t *testing.T) {
	root := t.TempDir()
	l := keyedLedger(t, root)
	writeLabels(t, l, "npm-ci", 30, 0)
	l = open(t, root, t1)
	if got := tiers(l); got != "go-test-cwd=proposed npm-ci=probation" {
		t.Fatalf("a keyed lesson with 30 confirmed labels and no comparison: %q; want it kept on probation", got)
	}

	refused := []struct {
		name  string
		spoil func(*HoldoutVerdict)
	}{
		{"a lower bound of 0", func(v *HoldoutVerdict) { v.IntervalLo = 0 }},
		{"avoidance", func(v *HoldoutVerdict) { v.Avoidance = true }},
		{"no interval", func(v *HoldoutVerdict) { v.IntervalOK = false }},
		{"before the first look", func(v *HoldoutVerdict) { v.Look = 0 }},
		{"a decision that is not to promote", func(v *HoldoutVerdict) { v.Decision = DecisionNone }},
	}
	for _, c := range refused {
		v := promoting
		c.spoil(&v)
		if v.AllowsPromote() {
			t.Errorf("%s: the verdict allows a raise", c.name)
		}
		if err := l.RaiseTier("npm-ci", TierProven, &v, t1); !errors.Is(err, ErrNoHoldoutComparison) {
			t.Errorf("%s: RaiseTier = %v, want ErrNoHoldoutComparison", c.name, err)
		}
	}
	if t.Failed() {
		return // a raise that was taken has changed the tier every check below reads
	}
	if err := l.RaiseTier("npm-ci", TierProven, nil, t1); !errors.Is(err, ErrNoHoldoutComparison) {
		t.Errorf("no verdict: RaiseTier = %v, want ErrNoHoldoutComparison", err)
	}
	if err := l.RaiseTier("go-test-cwd", TierProven, &promoting, t1); !errors.Is(err, ErrNoHoldoutComparison) {
		t.Errorf("a proposed lesson: RaiseTier = %v, want ErrNoHoldoutComparison", err)
	}
	if err := l.RaiseTier("npm-ci", TierDemoted, &promoting, t1); err == nil {
		t.Error("RaiseTier took a lesson to demoted")
	}
	if got := tiers(l); got != "go-test-cwd=proposed npm-ci=probation" {
		t.Fatalf("after the refusals: %q", got)
	}

	if err := l.RaiseTier("npm-ci", TierProven, &promoting, t1); err != nil {
		t.Fatal(err)
	}
	if err := l.Save(); err != nil {
		t.Fatal(err)
	}
	l = open(t, root, t1)
	if ls := lessonOf(t, l, "npm-ci"); ls.Tier != TierProven || ls.Holdout == nil || ls.Holdout.EvaluatedAt != t1.UnixMilli() {
		t.Errorf("reopened after the raise: %s, verdict %+v; want proven with its verdict", ls.Tier, ls.Holdout)
	}
	if a := activeOf(t, root); len(a.Lessons) != 1 || a.Lessons[0].Tier != TierProven || a.Lessons[0].Holdout != nil {
		t.Errorf("active.json %+v, want npm-ci proven with no verdict", a.Lessons)
	}
}

// TestP10_QuarantineReapprovalResetsToProbation (PF-HD14): a lesson proven
// before a quarantine comes back on probation when a person approves it again,
// also after a reopen, and no label or pair from before that approval counts
// for it, whatever approval time the caught write left in its row. Labels
// after it count as they always did.
func TestP10_QuarantineReapprovalResetsToProbation(t *testing.T) {
	stamp := fmt.Sprintf(`"approved_unix_ms":%d`, t1.UnixMilli())
	for name, tamper := range map[string][2]string{
		"the text edited":          {"npm ci before", "npm ci  before"},
		"a later approval written": {stamp, `"approved_unix_ms":9999999999999`},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			l := open(t, root, t0)
			importText(t, l, twoLessons)
			if err := l.Approve("npm-ci", t1); err != nil {
				t.Fatal(err)
			}
			writeLabels(t, l, "npm-ci", 30, 0)
			if err := l.AppendLabelV3(pairRow("before", t1.UnixMilli(), steer.LabelConfirmed, true)); err != nil {
				t.Fatal(err)
			}
			if err := l.RaiseTier("npm-ci", TierProven, &promoting, t1); err != nil {
				t.Fatal(err)
			}
			if err := l.Save(); err != nil {
				t.Fatal(err)
			}
			if err := edit(filepath.Join(l.dir, FileLessons), tamper[0], tamper[1]); err != nil {
				t.Fatal(err)
			}

			l = open(t, root, t1.Add(time.Hour))
			if ls := lessonOf(t, l, "npm-ci"); !l.Quarantined || ls.Tier != TierProposed || ls.Holdout != nil {
				t.Fatalf("after the write: quarantined %v, %s, verdict %+v; want quarantined, proposed, no verdict", l.Quarantined, ls.Tier, ls.Holdout)
			}
			again := t1.Add(2 * time.Hour)
			if err := l.Approve("npm-ci", again); err != nil {
				t.Fatal(err)
			}
			check := func(where string) {
				t.Helper()
				ls := lessonOf(t, l, "npm-ci")
				if ls.Tier != TierProbation || ls.ResetAtUnixMS != again.UnixMilli() || ls.Holdout != nil {
					t.Errorf("%s: %s, reset at %d, verdict %+v; want probation, reset at the approval, no verdict", where, ls.Tier, ls.ResetAtUnixMS, ls.Holdout)
				}
				if tl := l.Tally("npm-ci"); tl != (Tally{}) {
					t.Errorf("%s: tally %+v, want none of the labels from before", where, tl)
				}
				if all, since := len(l.LabelRows()), len(l.EffectRows()); all != 1 || since != 0 {
					t.Errorf("%s: %d pair rows, %d for the effect; want 1 and 0", where, all, since)
				}
			}
			check("approved again")
			if err := l.Save(); err != nil {
				t.Fatal(err)
			}
			l = open(t, root, again)
			check("reopened")

			for i := range 30 {
				if err := l.AppendLabel(Label{LessonID: "npm-ci", SessionID: fmt.Sprint("n", i), AtUnixMS: again.UnixMilli() + int64(i), Label: steer.LabelConfirmed}); err != nil {
					t.Fatal(err)
				}
			}
			if err := l.AppendLabelV3(pairRow("after", again.UnixMilli()+99, steer.LabelConfirmed, true)); err != nil {
				t.Fatal(err)
			}
			l = open(t, root, again)
			if tl := l.Tally("npm-ci"); tl != (Tally{Fires: 30, Confirmed: 30}) || lessonOf(t, l, "npm-ci").Tier != TierProven {
				t.Errorf("after 30 labels of its own: %s with %+v; want proven on those 30", lessonOf(t, l, "npm-ci").Tier, tl)
			}
			if n := len(l.EffectRows()); n != 1 {
				t.Errorf("%d pair rows for the effect, want the one after the approval", n)
			}
		})
	}
}

// TestHD2_ApplyEffectsMovesTiersByDecide (PF-HD2): EvaluateEffects names the
// moves Decide's verdicts make and changes nothing; ApplyEffects makes them,
// keeps the verdicts in effects.json, and the tiers hold over a reopen. A
// proven lesson with no sign of harm stays proven when it is judged again.
func TestHD2_ApplyEffectsMovesTiersByDecide(t *testing.T) {
	root := t.TempDir()
	l := keyedLedger(t, root)
	before := snapshot(t, root)
	helps := devs("npm-ci", "r", 9, 6, 2)

	ro, err := OpenReadOnly(root, project)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyEffects(ro, helps, t1); !errors.Is(err, ErrReadOnly) {
		t.Errorf("ApplyEffects on a read-only ledger: %v, want ErrReadOnly", err)
	}
	_, preview := EvaluateEffects(l, helps, t1)
	want := []EffectMove{{ID: "npm-ci", From: TierProbation, To: TierProven, Decision: DecisionPromote, Reason: "the lower bound is above 0"}}
	if !reflect.DeepEqual(preview, want) {
		t.Fatalf("preview %+v, want %+v", preview, want)
	}
	if _, ok, err := ReadEffects(root, project); ok || err != nil || snapshot(t, root) != before || !strings.Contains(tiers(l), "npm-ci=probation") {
		t.Errorf("a preview or a refusal changed the state: effects.json %v, %v, tiers %q", ok, err, tiers(l))
	}

	apply := func(obs []Obs, want []EffectMove, tier Tier) {
		t.Helper()
		got, err := ApplyEffects(l, obs, t1)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("ApplyEffects = %+v, %v; want %+v", got, err, want)
		}
		l = open(t, root, t1)
		if ls := lessonOf(t, l, "npm-ci"); l.Quarantined || ls.Tier != tier {
			t.Fatalf("reopened: quarantined %v, npm-ci %s; want %s", l.Quarantined, ls.Tier, tier)
		}
	}
	apply(helps, want, TierProven)
	ef, ok, err := ReadEffects(root, project)
	if v := ef.Verdicts["npm-ci"]; !ok || err != nil || ef.UpdatedAtMS != t1.UnixMilli() || !v.AllowsPromote() ||
		v.HoldoutN != 90 || v.TreatedN != 90 || v.HoldoutRec != 63 || v.TreatedRec != 27 || v.Look != 80 {
		t.Errorf("effects.json %+v, %v, %v; want the promoting verdict on 90 pairs an arm", ef, ok, err)
	}
	apply(helps, nil, TierProven)
	harm := []EffectMove{{ID: "npm-ci", From: TierProven, To: TierDemoted, Decision: DecisionDemote, Reason: "the upper bound is below 0"}}
	apply(devs("npm-ci", "r", 9, 2, 6), harm, TierDemoted)
	if a := activeOf(t, root); len(a.Lessons) != 1 || a.Lessons[0].Tier != TierDemoted {
		t.Errorf("active.json %+v, want npm-ci demoted, which delivery does not give", a.Lessons)
	}

	root = t.TempDir()
	l = keyedLedger(t, root)
	park := []EffectMove{{ID: "npm-ci", From: TierProbation, To: TierDemoted, Decision: DecisionPark, Reason: "the interval sits inside the park band"}}
	apply(devs("npm-ci", "r", 9, 4, 4), park, TierDemoted)
}

// TestHD2_ReadEffectsRefusesWhatItDoesNotKnow: an effects.json of another
// schema, or one that does not parse, is an error and not an empty file.
func TestHD2_ReadEffectsRefusesWhatItDoesNotKnow(t *testing.T) {
	root := t.TempDir()
	for _, content := range []string{`{"schema":"other/1"}`, `{`} {
		if err := ReplaceKept(root, project, FileEffects, []byte(content)); err != nil {
			t.Fatal(err)
		}
		if _, ok, err := ReadEffects(root, project); ok || err == nil {
			t.Errorf("effects.json %s: %v, %v; want an error", content, ok, err)
		}
	}
	if err := os.Remove(keptPath(root, FileEffects)); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := ReadEffects(root, project); ok || err != nil {
		t.Errorf("no effects.json: %v, %v; want none and no error", ok, err)
	}
}

func TestP14_HoldoutTaintAndEfficacyRegressions(t *testing.T) {
	// H2/M6: Withdrawing a proven keyed lesson clears Holdout so re-approval starts at probation.
	root := t.TempDir()
	l := keyedLedger(t, root)
	if _, err := ApplyEffects(l, devs("npm-ci", "r", 9, 6, 2), t1); err != nil {
		t.Fatal(err)
	}
	if lessonOf(t, l, "npm-ci").Tier != TierProven {
		t.Fatalf("expected proven before withdraw, got %s", lessonOf(t, l, "npm-ci").Tier)
	}
	if err := l.Withdraw("npm-ci"); err != nil {
		t.Fatal(err)
	}
	if err := l.Approve("npm-ci", t1.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if ls := lessonOf(t, l, "npm-ci"); ls.Tier != TierProbation || ls.Holdout != nil {
		t.Errorf("after withdraw+approve: tier=%s holdout=%+v; want probation and nil", ls.Tier, ls.Holdout)
	}

	// H3/M1: Pack rows and legacy mined- lessons fail closed as tainted until scrubbed,
	// and --scrub clears taint on them so promotion and sharing succeed.
	for _, ls := range []Lesson{
		{ID: "pack-abc", Source: SourcePack},
		{ID: "mined-123"},
	} {
		if !ls.IsTainted() {
			t.Errorf("%+v: IsTainted()=false, want true", ls)
		}
		ls.TaintScrubbed = true
		if ls.IsTainted() {
			t.Errorf("%+v scrubbed: IsTainted()=true, want false", ls)
		}
	}
	legacyRoot := t.TempDir()
	leg := open(t, legacyRoot, t0)
	leg.file.Lessons = append(leg.file.Lessons, Lesson{
		ID: "mined-legacy", Tier: TierProbation, Text: "Widgets fail until cache cleared.", ApprovedUnixMS: t0.UnixMilli(),
	})
	if _, err := leg.Promote("mined-legacy", ScopeRepository, false, t1); !errors.Is(err, ErrTaintedLesson) {
		t.Fatalf("unscrubbed mined-legacy promote: got %v, want ErrTaintedLesson", err)
	}
	promoted, err := leg.Promote("mined-legacy", ScopeRepository, true, t1)
	if err != nil || !promoted.TaintScrubbed || promoted.IsTainted() {
		t.Fatalf("scrubbed mined-legacy promote: %+v, %v", promoted, err)
	}
	if _, _, _, err := BuildShareBundle(leg, "mined-legacy", t1); err != nil {
		t.Fatalf("share after scrub on mined-legacy: %v", err)
	}

	// M7: protect_path rules convert no_recorded_violation to unknown.
	rep := EfficacyReport{Rules: []RuleEfficacy{
		{RuleID: "no-secrets", Verdict: VerdictNone},
		{RuleID: "no-force", Verdict: VerdictNone},
	}}
	MarkUnobservable(&rep, []spec.Rule{
		{ID: "no-secrets", Kind: string(spec.ProtectPath)},
		{ID: "no-force", Kind: string(spec.ForbidCommand)},
	})
	if rep.Rules[0].Verdict != VerdictUnknown || rep.Rules[1].Verdict != VerdictNone {
		t.Errorf("MarkUnobservable got %+v, want [unknown, no_recorded_violation]", rep.Rules)
	}
}
