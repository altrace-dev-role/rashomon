package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// effectObs plants one lesson over d developers of one repository, ten pairs
// per arm each, holdout recurring h times a developer and treated t times.
func effectObs(lesson, mode string, d, h, t int) []learn.Obs {
	var out []learn.Obs
	for i := range d {
		for _, arm := range []struct {
			name string
			rec  int
		}{{learn.ArmHoldout, h}, {learn.ArmTreated, t}} {
			for j := range 10 {
				out = append(out, learn.Obs{Lesson: lesson, Kind: mode, Mode: mode, Arm: arm.name,
					Developer: fmt.Sprintf("d%d", i), Repo: "r", Recurred: j < arm.rec, Opportunity: true})
			}
		}
	}
	return out
}

func TestLearnEffectsPrintIsEightyColumnsAndNamesTheRules(t *testing.T) {
	obs := effectObs("a-lesson-whose-name-is-far-too-long-to-fit-in-one-line-of-the-report", learn.ModePreventive, 12, 6, 2)
	obs = append(obs, effectObs("L2", learn.ModeCorrective, 3, 5, 5)...)
	var out bytes.Buffer
	tiers := map[string]learn.Tier{"L2": learn.TierProbation}
	for _, o := range obs {
		tiers[o.Lesson] = learn.TierProbation
	}
	if err := printEffects(&out, obs, tiers); err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimRight(out.String(), "\n"), "\n") {
		if len(line) > 80 {
			t.Errorf("line of %d columns: %q", len(line), line)
		}
	}
	for _, want := range []string{"effect +0.400", "holdout 72/120 recurred, treated 24/120", "probation: promote",
		"too few developers for an interval", "pooled preventive: effect +0.400", "pooled corrective", "fit:"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the report lacks %q:\n%s", want, out.String())
		}
	}
	var none bytes.Buffer
	if err := printEffects(&none, nil, nil); err != nil || !strings.Contains(none.String(), "no closed pairs") {
		t.Errorf("an empty report: %q, %v", none.String(), err)
	}
}

// TestLearnReport_OneDeveloperReadsTheirOwnSessions: with too few developers
// the lesson's line counts them and gives the interval over their sessions, and
// a strong lesson past 160 pairs an arm is said not to be parked, as --apply
// decides it. Below 4 pairs an arm the line is what it was. Every line fits 80
// columns.
func TestLearnReport_OneDeveloperReadsTheirOwnSessions(t *testing.T) {
	report := func(obs []learn.Obs) string {
		t.Helper()
		var out bytes.Buffer
		if err := printEffects(&out, obs, map[string]learn.Tier{"L1": learn.TierProbation}); err != nil {
			t.Fatal(err)
		}
		for line := range strings.SplitSeq(out.String(), "\n") {
			if len(line) > 80 {
				t.Errorf("line of %d columns: %q", len(line), line)
			}
		}
		return out.String()
	}
	one := effectObs("L1", learn.ModePreventive, 1, 6, 2)
	iv := learn.SessionBootstrap(one, learn.LookAlpha)
	if want := fmt.Sprintf("\n    1 dev (8 for org); session [%+.3f, %+.3f]\n", iv.Lo, iv.Hi); !iv.OK || !strings.Contains(report(one), want) {
		t.Errorf("one developer: the report lacks %q:\n%s", want, report(one))
	}
	if out := report(effectObs("L1", learn.ModePreventive, 1, 10, 0)); !strings.Contains(out, "\n    1 dev (8 for org); session +1.000 (no spread)\n") {
		t.Errorf("constant arms:\n%s", out)
	}
	if out := report(effectObs("L1", learn.ModePreventive, 3, 6, 2)); !strings.Contains(out, "\n    3 devs (8 for org); session [") {
		t.Errorf("three developers:\n%s", out)
	}
	if out := report(append(one[:3:3], one[10:]...)); !strings.Contains(out, "effect ") || strings.Contains(out, "session [") {
		t.Errorf("three pairs in one arm gave a session interval:\n%s", out)
	}
	var many []learn.Obs
	for range 16 {
		many = append(many, one...)
	}
	if out := report(many); !strings.Contains(out, "probation: no move (too few developers for org interval; not parked)") {
		t.Errorf("160 pairs an arm with a strong effect:\n%s", out)
	}
}

func TestLearnEffectsVerbTakesNoArgumentAndIsNotRefusedInAnAgentSession(t *testing.T) {
	var out bytes.Buffer
	if err := cmdLearn([]string{"report", "x"}, &out); err == nil || !strings.Contains(err.Error(), "no argument") {
		t.Errorf("learn report x: %v", err)
	}
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("RASHOMON_HOME", t.TempDir())
	if err := cmdLearn([]string{"report"}, &out); err != nil && strings.Contains(err.Error(), "agent") {
		t.Errorf("a read-only report was refused in an agent session: %v", err)
	}
}

// TestHD2_LearnReportAppliesOnlyWhatIsTypedAtTheTerminal (PF-HD2): `learn
// report` moves no tier and keeps nothing. With --apply it shows the moves and
// a one-time code on the terminal, makes them once the code is typed back
// there, and asks nothing when there is no move to make. It is refused while
// learning is off. The pairs are one developer's, as a real ledger's are, so
// the move here is the park after 160 pairs an arm.
func TestHD2_LearnReportAppliesOnlyWhatIsTypedAtTheTerminal(t *testing.T) {
	st, _, _ := bodiesHere(t)
	file := filepath.Join(t.TempDir(), "shared.json")
	if err := os.WriteFile(file, []byte(sharedLessons), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := learnRun(t, "import", file); code != 0 {
		t.Fatalf("import: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	atTerminal(t, &person{}, nil)
	if code, out, errOut := learnRun(t, "approve", "npm-ci"); code != 0 {
		t.Fatalf("approve: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	l, err := openLedger()
	if err != nil {
		t.Fatal(err)
	}
	var rows []learn.LabelV3
	for i := range 320 {
		arm := learn.ArmHoldout
		if i%2 == 1 {
			arm = learn.ArmTreated
		}
		rows = append(rows, learn.LabelV3{V: 3, LessonID: "npm-ci", SessionID: fmt.Sprint("s", i), AtUnixMS: time.Now().UnixMilli(),
			Label: "confirmed", Rule: learn.RuleV2, Arm: arm, Mode: learn.ModePreventive, Opportunities: 1, Closed: true})
	}
	if err := l.AppendLabelV3(rows...); err != nil {
		t.Fatal(err)
	}
	unmoved := func(where string) {
		t.Helper()
		if _, out, _ := learnRun(t); !strings.Contains(out, "npm-ci probation:") {
			t.Errorf("%s moved the lesson: %q", where, out)
		}
		if _, ok, err := learn.ReadEffects(st.Root(), l.Project()); ok || err != nil {
			t.Errorf("%s left an effects.json (%v, %v)", where, ok, err)
		}
	}

	atTerminal(t, nil, errors.New("no tty"))
	if code, out, errOut := learnRun(t, "report"); code != 0 || !strings.Contains(out, "probation: park") {
		t.Fatalf("report: exit %d, stdout %q, stderr %q; want the park it would make", code, out, errOut)
	}
	unmoved("a report")
	if code, _, errOut := learnRun(t, "report", "--apply"); code != 1 || !strings.Contains(errOut, "so nothing was applied") {
		t.Errorf("--apply with no terminal: exit %d, stderr %q", code, errOut)
	}
	unmoved("--apply with no terminal")

	const move = "npm-ci: probation to demoted (park: no lower bound above 0 after 160 pairs)"
	p := &person{}
	atTerminal(t, p, nil)
	if code, out, errOut := learnRun(t, "report", "--apply"); code != 0 || out != "applied:\n    "+move+"\n" {
		t.Fatalf("--apply with the code: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if !strings.Contains(p.shown.String(), move) {
		t.Errorf("the terminal showed %q, want the move that was asked about", p.shown.String())
	}
	if _, out, _ := learnRun(t); !strings.Contains(out, "npm-ci demoted:") {
		t.Errorf("after --apply the list says %q; want npm-ci demoted", out)
	}
	if ef, ok, err := learn.ReadEffects(st.Root(), l.Project()); !ok || err != nil || ef.Verdicts["npm-ci"].Decision != learn.DecisionPark {
		t.Errorf("effects.json %+v, %v, %v; want npm-ci parked", ef, ok, err)
	}

	atTerminal(t, nil, errors.New("no tty"))
	if code, out, errOut := learnRun(t, "report", "--apply"); code != 0 || out != "no lesson moves by its effect\n" {
		t.Errorf("--apply with nothing to move: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if _, err := store.UpdateConfig(st.Root(), func(c *store.Config) { c.LearnUser = store.SwitchOff }); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := learnRun(t, "report", "--apply"); code != 1 || !strings.Contains(errOut, "learning is off") {
		t.Errorf("--apply while learning is off: exit %d, stderr %q", code, errOut)
	}
}
