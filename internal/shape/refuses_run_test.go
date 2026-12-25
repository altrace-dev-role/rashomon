package shape

import (
	"strings"
	"testing"
)

// TestW8_RefusesRunIsTheRunnerMatchsRefusal: RefusesRun answers, for words a
// caller already holds, what the runner match answers of the same Bash line:
// refused where a word is on the runner's notARun list or on notARunAny, and
// not where the line is a test run or no row's at all. Each row is checked
// against Derive's reading of the line, so the two cannot drift. Break: match
// the row and skip refusesRun, or name the runner by the word as written
// (./mvnw) and not by its base name.
func TestW8_RefusesRunIsTheRunnerMatchsRefusal(t *testing.T) {
	for _, tc := range []struct {
		line    string
		refused bool
		run     bool // Derive classes the line a test run
	}{
		{"pytest --collect-only", true, false},
		{"python3 -m pytest --co", true, false},
		{"go test -list . ./...", true, false},
		{"go test -c", true, false},
		{"cargo test --no-run", true, false},
		{"npm test -- --listTests", true, false},
		{"npx jest --showConfig", true, false},
		{"./mvnw test -version", true, false},
		{"vendor/bin/pest --init", true, false},
		{"mix test --help", true, false},
		{"jest --watch", true, false},
		{"pytest -q", false, true},
		{"python3 -m pytest -q", false, true},
		{"go test -count=1 ./...", false, true},
		{"go test ./...", false, true},
		{"cargo test --workspace", false, true},
		{"npm test", false, true},
		{"./mvnw test", false, true},
		{"mix test --cover", false, true},
		{"go build ./...", false, false},
		{"flutter test --help", false, false},
		{"echo --collect-only", false, false},
	} {
		if got := RefusesRun(strings.Fields(tc.line)); got != tc.refused {
			t.Errorf("RefusesRun(%q) = %v, want %v", tc.line, got, tc.refused)
		}
		// A line refused is no test run to Derive either, and one of a row's
		// that is not refused is: an accepted row is checked against Derive
		// as a refused one is, so RefusesRun cannot come to accept a line
		// the runner match refuses, nor to pass one no row names as a run.
		class := Derive("Bash", bashInput(t, tc.line), []byte("k")).VerbClass
		if tc.refused && class == VerbTest {
			t.Errorf("%q: RefusesRun refuses a line Derive classes %s", tc.line, class)
		}
		if !tc.refused && tc.run != (class == VerbTest) {
			t.Errorf("%q: RefusesRun accepts a line Derive classes %s, want a test run %v", tc.line, class, tc.run)
		}
	}
	if RefusesRun(nil) {
		t.Error("RefusesRun(nil) = true, want false: no words refuse nothing")
	}
}
