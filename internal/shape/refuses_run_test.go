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
	}{
		{"pytest --collect-only", true},
		{"python3 -m pytest --co", true},
		{"go test -list . ./...", true},
		{"go test -c", true},
		{"cargo test --no-run", true},
		{"npm test -- --listTests", true},
		{"npx jest --showConfig", true},
		{"./mvnw test -version", true},
		{"vendor/bin/pest --init", true},
		{"mix test --help", true},
		{"jest --watch", true},
		{"pytest -q", false},
		{"go test -count=1 ./...", false},
		{"go test ./...", false},
		{"mix test --cover", false},
		{"go build ./...", false},
		{"flutter test --help", false},
		{"echo --collect-only", false},
	} {
		if got := RefusesRun(strings.Fields(tc.line)); got != tc.refused {
			t.Errorf("RefusesRun(%q) = %v, want %v", tc.line, got, tc.refused)
		}
		// A line refused is no test run to Derive either, and one of a row's
		// that is not refused is.
		class := Derive("Bash", bashInput(t, tc.line), []byte("k")).VerbClass
		if tc.refused && class == VerbTest {
			t.Errorf("%q: RefusesRun refuses a line Derive classes %s", tc.line, class)
		}
	}
	if RefusesRun(nil) {
		t.Error("RefusesRun(nil) = true, want false: no words refuse nothing")
	}
}
