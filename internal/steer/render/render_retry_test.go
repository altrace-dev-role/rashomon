package render

import (
	"errors"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// textRow is one binding and the whole text it renders to.
type textRow struct {
	binding any
	id      string
	want    string
}

func checkTexts(t *testing.T, p pattern.ID, rows []textRow) {
	t.Helper()
	for _, r := range rows {
		m, err := New(p, r.binding)
		if err != nil {
			t.Errorf("%s: %v", r.id, err)
			continue
		}
		if m.Text() != r.want || m.Template() != r.id {
			t.Errorf("text %q template %q, want %q %q", m.Text(), m.Template(), r.want, r.id)
		}
	}
}

// TestIR1d_RetryTextsWhole: identical-retry's six texts, whole. The unnamed
// form never says that no edit was recorded. Break: change a word of one, or
// give a program row the script's name.
func TestIR1d_RetryTextsWhole(t *testing.T) {
	paths := slot.NewPathList([]slot.Path{"a.go", "b/c.go"}, 0)
	const (
		script  = "rashomon record: 'scripts/check.py' failed 3 times in this session with no passing run"
		program = "rashomon record: 'python3' failed 3 times in this session with no passing run"
		writes  = "; files written since its previous failure: 'a.go', 'b/c.go'."
		none    = " and no recorded file edits between the runs."
		unnamed = "; calls that may have written files since its previous failure: 2."
	)
	checkTexts(t, pattern.IdenticalRetry, []textRow{
		{IdenticalRetryScriptWritesBinding{Script: "scripts/check.py", Count: 3, Paths: paths}, "identical-retry-script-writes/v1", script + writes},
		{IdenticalRetryScriptBinding{Script: "scripts/check.py", Count: 3}, "identical-retry-script/v1", script + none},
		{IdenticalRetryScriptUnnamedBinding{Script: "scripts/check.py", Count: 3, Calls: 2}, "identical-retry-script-unnamed/v1", script + unnamed},
		{IdenticalRetryProgramWritesBinding{Program: "python3", Count: 3, Paths: paths}, "identical-retry-program-writes/v1", program + writes},
		{IdenticalRetryProgramBinding{Program: "python3", Count: 3}, "identical-retry-program/v1", program + none},
		{IdenticalRetryProgramUnnamedBinding{Program: "python3", Count: 3, Calls: 2}, "identical-retry-program-unnamed/v1", program + unnamed},
	})
	if _, err := New(pattern.IdenticalRetry, IdenticalRetryScriptWritesBinding{Script: "s.py", Count: 2, Paths: slot.NewPathList(nil, 1)}); !errors.Is(err, slot.ErrNoPathsLeft) {
		t.Errorf("a writes row with no path: %v, want ErrNoPathsLeft, which the producer answers with the counted form", err)
	}
}

// TestSG1d_SubtaskTextsWhole: subtask-gate's six texts, whole. Break: say
// push in a pull request row.
func TestSG1d_SubtaskTextsWhole(t *testing.T) {
	const (
		pr     = "rashomon record: before this pull request command, "
		push   = "rashomon record: before this push command, "
		failed = " failed 2 times in this session with no passing run recorded."
		gate   = "gate 'go test' is failing or unverified after the last edit."
	)
	checkTexts(t, pattern.SubtaskGate, []textRow{
		{SubtaskGatePRScriptBinding{Script: "scripts/check.py", Count: 2}, "subtask-gate-pr-script/v1", pr + "'scripts/check.py'" + failed},
		{SubtaskGatePRProgramBinding{Program: "python3", Count: 2}, "subtask-gate-pr-program/v1", pr + "'python3'" + failed},
		{SubtaskGatePRGateBinding{Gate: "go test"}, "subtask-gate-pr-gate/v1", pr + gate},
		{SubtaskGatePushScriptBinding{Script: "scripts/check.py", Count: 2}, "subtask-gate-push-script/v1", push + "'scripts/check.py'" + failed},
		{SubtaskGatePushProgramBinding{Program: "python3", Count: 2}, "subtask-gate-push-program/v1", push + "'python3'" + failed},
		{SubtaskGatePushGateBinding{Gate: "go test"}, "subtask-gate-push-gate/v1", push + gate},
	})
}
