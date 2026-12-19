package main

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/learn"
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
