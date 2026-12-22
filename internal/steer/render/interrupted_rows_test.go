package render

import (
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// TestT88_InterruptedRowsSayTheCallWasInterrupted: the two rows of a run
// whose call was interrupted and whose output reports the failure (T88)
// render under the whole-string check, carry their own template ids and slots
// in the binding's order, say the run was interrupted, and name neither a
// pipe nor an exit status: the call's exit status is the stop's. Break: reuse
// the pipe's row text for them, or give a row an exit slot.
func TestT88_InterruptedRowsSayTheCallWasInterrupted(t *testing.T) {
	paths := slot.NewPathList([]slot.Path{"internal/a.go"}, 0)
	const lead = "rashomon record: the check 'go' passed earlier in this session (6 min ago) and its output reports a failure on this run, which was interrupted. "
	for _, c := range []struct {
		name    string
		binding any
		id      string
		slots   []string
		want    string
	}{
		{"regression with paths",
			RegressionLocationInterruptedBinding{Gate: "go", Minutes: 6, Paths: paths},
			"regression-location-interrupted/v2", []string{"gate", "minutes", "paths"},
			lead + "Files written between the two runs: 'internal/a.go'."},
		{"regression degraded",
			RegressionLocationInterruptedDegradedBinding{Gate: "go", Minutes: 6, Count: 2},
			"regression-location-interrupted-degraded/v2", []string{"gate", "minutes", "count"},
			lead + "2 file writes were recorded between the two runs."},
	} {
		m, err := New(pattern.RegressionLocation, c.binding)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if m.Text() != c.want || m.Template() != c.id {
			t.Errorf("%s: text %q template %q, want %q %q", c.name, m.Text(), m.Template(), c.want, c.id)
		}
		var names []string
		for _, s := range m.Slots() {
			names = append(names, s.Name)
		}
		if !slices.Equal(names, c.slots) {
			t.Errorf("%s: slots %q, want %q", c.name, names, c.slots)
		}
		if !strings.Contains(m.Text(), "which was interrupted") || strings.Contains(m.Text(), "pipe") || strings.Contains(m.Text(), "exited") {
			t.Errorf("%s: text %q must say the run was interrupted and name no pipe and no exit", c.name, m.Text())
		}
	}
}
