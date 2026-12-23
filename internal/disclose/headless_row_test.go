package disclose

import (
	"strings"
	"testing"
)

// TestHeadless_TheConfigRowNamesTheSwitch: the row that lists what a person
// can set in config.json names steer_headless, says who it gives notes to,
// and says it ships off. Break: add the key to the file and not to the row.
func TestHeadless_TheConfigRowNamesTheSwitch(t *testing.T) {
	row := configRow(t)
	for _, want := range []string{
		"steer_headless, which you set by hand to true and no command writes",
		"claude -p, an Agent SDK program you record, or a run under CI",
		"notes in a session nobody watches are off",
	} {
		if !strings.Contains(row.Purpose, want) {
			t.Errorf("config.json's Purpose does not say %q:\n%s", want, row.Purpose)
		}
	}
}
