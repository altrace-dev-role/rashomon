package secretshape

import (
	"strings"
	"testing"
	"time"
)

// TestW11H3_AnEscapedMemberTakesItsValue (W11-A4-H3): a member written inside
// another string, as the body of a curl in a transcript's JSON is, has a
// backslash before each quote. The closing quote's stood between the name and
// its colon, so no rule matched and the value was kept; and a value with a
// blank in it ended at the blank. It goes whole, however deep it is escaped,
// and the members after it stay. Break: look for the name right before the
// quote (memberSpans), or read the escaped quote as a bare value (valueStop).
func TestW11H3_AnEscapedMemberTakesItsValue(t *testing.T) {
	const value = "hunter2"
	for in, want := range map[string]string{
		`{\"password\":\"` + value + `\"}`:                                Redacted,
		`{\"user\": \"x\", \"password\": \"` + value + `\", \"n\": 1}`:    `{\"user\": \"x\", ` + Redacted + ` \"n\": 1}`,
		`{\"password\": \"correct horse ` + value + `\", \"n\": \"b\"}`:   Redacted + ` \"n\": \"b\"}`,
		`{\"password\": \"a\\\" b ` + value + `\", \"n\": \"b\"}`:         Redacted + ` \"n\": \"b\"}`,
		`{\"password\": \"a b\\\\\", \"n\": \"c d\"}`:                     Redacted + ` \"n\": \"c d\"}`,
		`{\\\"password\\\": \\\"a ` + value + `\\\", \\\"n\\\": \\\"b\"}`: Redacted + ` \\\"n\\\": \\\"b\"}`,
		`{\"x-api-key\" : \"a ` + value + `\"} tail`:                      Redacted + ` tail`,
		`{\'password\': \'a ` + value + `\', b}`:                          Redacted + ` b}`,
		`"-d {\"password\": \"a ` + value + `" next`:                      `"-d ` + Redacted + ` next`,
		`password=\"a ` + value + `\" next`:                               Redacted + ` next`,
		`{\"token\": 12345, \"user\": \"x\"}`:                             Redacted + ` \"user\": \"x\"}`,
	} {
		out, n := Redact(in)
		if out != want || n != 1 {
			t.Errorf("Redact(%q) = (%q, %d), want (%q, 1)", in, out, n, want)
		}
		if again, k := Redact(out); again != out || k != 0 {
			t.Errorf("a second Redact of %q changed it: %q (%d)", in, again, k)
		}
	}
	curl := `{"command":"curl -d '{\"password\":\"` + value + `\"}' https://host.example/login"}`
	if out, _ := Redact(curl); strings.Contains(out, value) || !strings.Contains(out, "https://host.example/login") {
		t.Errorf("Redact(%q) = %q, want the value gone and the address kept", curl, out)
	}
	for _, line := range []string{
		`{\"name\": \"a b\", \"path\": \"x/y\"}`, `echo \"password\" is a word`, `C:\new\"x\": y`, `{\"tokens_used\": \"4 of 5\"}`,
	} {
		if out, n := Redact(line); out != line || n != 0 {
			t.Errorf("Redact(%q) = (%q, %d), want it kept", line, out, n)
		}
	}
}

// TestW11H3_RunsOfBackslashesAreReadOnce: a quote is read as escaped only by a
// run nesting makes, so a line whose values open under longer and longer runs,
// none closing the one before, is not read to its end from each. Break: take a
// run of any length.
func TestW11H3_RunsOfBackslashesAreReadOnce(t *testing.T) {
	var b strings.Builder
	for k := 1; k < 2500; k++ {
		b.WriteString("a_key=" + strings.Repeat(`\`, k) + `"x`)
	}
	line := b.String()
	start := time.Now()
	if out, n := Redact(line); out != Redacted || n != 1 {
		t.Errorf("Redact = (%.40q, %d), want the one token replaced", out, n)
	}
	budget := 2 * time.Second
	if raceDetector() {
		budget *= raceFactor
	}
	if took := time.Since(start); took > budget {
		t.Errorf("%d bytes took %v, want at most %v", len(line), took, budget)
	}
	for in, want := range map[string]int{`\"`: 1, `\\\'`: 3, `"`: 0, `\\"`: 0, `\`: 0, `\n`: 0, strings.Repeat(`\`, 16) + `"`: 0} {
		if _, got := escapedQuote(in, 0); got != want {
			t.Errorf("escapedQuote(%q) = %d, want %d", in, got, want)
		}
	}
}
