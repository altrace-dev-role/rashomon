package recap

import (
	"errors"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// TestTREENAME1c_ASecretShapedIgnoredNamePrintsOnThePersonLine (TREENAME1,
// cA3 owe 3): a git-ignored file whose name is clean in shape but
// secret-shaped (AWS's published example key id) is the person's own
// file, so the line under the state line names it where IGN 3 counted it,
// and the value line carries that line. The person's line takes the shape
// rules alone (slot.Path.ValidateShape); the note to the agent never reads
// the name (TestTREENAME1d, cmd/rashomon). Break: put the secret checks
// back on the person's line, or drop the name.
func TestTREENAME1c_ASecretShapedIgnoredNamePrintsOnThePersonLine(t *testing.T) {
	const name = "cache/AKIAIOSFODNN7EXAMPLE.json"
	if err := slot.Path(name).Validate(); !errors.Is(err, slot.ErrSecretShaped) {
		t.Fatalf("slot.Path(%q).Validate() = %v, want ErrSecretShaped: the row needs a secret-shaped name", name, err)
	}
	if err := slot.Path(name).ValidateShape(); err != nil {
		t.Fatalf("slot.Path(%q).ValidateShape() = %v, want nil: the row needs a name clean in shape", name, err)
	}
	v := viewOf(verify.RowVerified, ignTurn, ignoredGate("go:test", 4, 0, name))
	want := ignoredWords(v, 0, "1 git-ignored file changed after GATE passed (call 4): "+name)
	if got := ignoredLine(v); got != want {
		t.Errorf("ignoredLine = %q, want %q", got, want)
	}
	_, rest, _ := strings.Cut(ValueLine(v, Impact{}, "sess-1", false), "\n")
	if !strings.HasPrefix(rest, want) {
		t.Errorf("the value line's second line is not the git-ignored line naming the file:\n%s", rest)
	}
}
