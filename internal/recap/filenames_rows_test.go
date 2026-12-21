package recap

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// TestTREENAME1a_FileNamesCountsWhatItDoesNotName (TREENAME1, cA3): up to
// changedAfterNames paths in their order, then "and N more"; a first path
// the path slot's shape rules refuse (here an absolute path and a ".."
// segment) is counted into "and N more" and not named; where every named
// place is refused nothing prints, not even the colon.
func TestTREENAME1a_FileNamesCountsWhatItDoesNotName(t *testing.T) {
	for _, c := range []struct {
		name  string
		paths []string
		want  string
	}{
		{"exactly three", []string{"a.go", "b.go", "c.go"}, ": a.go, b.go, c.go"},
		{"more than three", []string{"a.go", "b.go", "c.go", "d.go", "e.go"}, ": a.go, b.go, c.go and 2 more"},
		{"a refused first name", []string{"/abs.go", "a.go", "b.go"}, ": a.go, b.go and 1 more"},
		{"a refused name past three", []string{"/abs.go", "a.go", "b.go", "c.go"}, ": a.go, b.go and 2 more"},
		{"every first name refused", []string{"/abs.go", "../up.go", "/x/y.go", "d.go"}, ""},
	} {
		if got := fileNames(c.paths); got != c.want {
			t.Errorf("%s: fileNames(%q) = %q, want %q", c.name, c.paths, got, c.want)
		}
	}
}

// TestTREENAME1b_ChangedAfterWords (TREENAME1, cA3): the check by file
// state's clause in each form, in the git-ignored clause's shape: changed
// only, removed only, both, and changed with no name the slot admits.
func TestTREENAME1b_ChangedAfterWords(t *testing.T) {
	for _, c := range []struct {
		name string
		gate verify.GateState
		want string
	}{
		{"changed only", verify.GateState{TreeChanged: []string{"a.go", "b.go"}}, "2 files changed after that: a.go, b.go"},
		{"removed only", verify.GateState{TreeGone: 1}, "1 file removed after that"},
		{"both", verify.GateState{TreeChanged: []string{"a.go"}, TreeGone: 2}, "1 file changed after that: a.go; 2 removed"},
		{"changed, none named", verify.GateState{TreeChanged: []string{"/abs.go"}}, "1 file changed after that"},
	} {
		if got := changedAfter(&c.gate); got != c.want {
			t.Errorf("%s: changedAfter = %q, want %q", c.name, got, c.want)
		}
	}
}
