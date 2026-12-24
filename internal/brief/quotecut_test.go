package brief

import (
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/altrace-dev-role/rashomon/internal/gateinfer"
	"github.com/altrace-dev-role/rashomon/internal/graph/index"
	"github.com/altrace-dev-role/rashomon/internal/spec"
)

// TestW7C_M3_QuotedTextKeepsItsClosingQuoteAndItsTail: a spec's gate, an
// inferred command and a task's goal are a clone's words, quoted on their
// line. They were cut raw to the line's room and then quoted, and a quote, a
// backslash or a rune that does not print is longer quoted than raw: the
// line ran past Width, and Render cut its end, the closing quote and the
// words after it. On a spec gate's line those words are its trust. Each line
// is now at most Width columns, whole to its tail, and a text of no such
// rune is cut where it was. Break: cut the raw text and quote it after, and
// each row of quotes loses its tail.
func TestW7C_M3_QuotedTextKeepsItsClosingQuoteAndItsTail(t *testing.T) {
	root := project(t, map[string]string{"go.mod": "module m\n"})
	line := func(b Brief, kind string) string {
		t.Helper()
		for _, l := range strings.Split(Render(b), "\n") {
			if strings.HasPrefix(l, "  "+kind+": ") {
				return l
			}
		}
		t.Fatalf("no %s line in\n%s", kind, Render(b))
		return ""
	}
	for name, raw := range map[string]string{
		"quotes":          strings.Repeat(`"`, 40),
		"backslashes":     strings.Repeat(`\`, 200),
		"an escape byte":  strings.Repeat("\x1b", 60),
		"not utf-8":       strings.Repeat("\xff", 60),
		"quotes at a cut": strings.Repeat("a", 30) + strings.Repeat(`"`, 60),
		"plain and long":  strings.Repeat("a", 200),
		"wide and long":   strings.Repeat("é", 200),
	} {
		sp := specAt(root, spec.Untrusted, "sh", "-c", raw)
		sp.Task = &spec.Task{ID: "t1", Goal: raw, Decision: "d"}
		b := Build(root, "", Pointer{}, sp, index.Wire())
		for kind, tail := range map[string]string{KindTests: `..." (spec, untrusted)`, KindTask: `..." (task/current.json)`} {
			got := line(b, kind)
			if n := utf8.RuneCountInString(got); n > Width || !strings.HasSuffix(got, tail) {
				t.Errorf("%s, the %s line: %d columns, %q; want at most %d, ending in %q", name, kind, n, got, Width, tail)
			}
		}
		in := gateinfer.Inferred{Argv: []string{"sh", "-c", raw}, From: "Makefile"}
		if got := inferredText(in, false, 2); utf8.RuneCountInString(got) > room(KindTests) || !strings.HasSuffix(got, `..." (inferred from Makefile; required) +2 more`) {
			t.Errorf("%s, the inferred command: %d columns of %d, %q; want it cut inside its quotes and its tail whole",
				name, utf8.RuneCountInString(got), room(KindTests), got)
		}
	}

	// What the quoting does not lengthen is cut as it was, to the last
	// column; what it does lengthen is whole while its quoted form fits.
	for _, c := range []struct {
		s    string
		n    int
		want string
	}{
		{"go test ./...", 15, `"go test ./..."`},
		{"go test ./...", 14, `"go test ...."`},
		{strings.Repeat("a", 30), 12, `"aaaaaaa..."`},
		{`say "hi"`, 12, `"say \"hi\""`},
		{`say "hi"`, 11, `"say \"..."`},
		{`say "hi"`, 10, `"say ..."`},
		{`a\`, 6, `"a\\"`},
		{`ab\\\\`, 9, `"ab\\..."`},
		{"", 2, `""`},
	} {
		got := quoteCut(c.s, c.n)
		if _, err := strconv.Unquote(got); got != c.want || err != nil || utf8.RuneCountInString(got) > c.n {
			t.Errorf("quoteCut(%q, %d) = %s (unquotes: %v); want %s", c.s, c.n, got, err, c.want)
		}
	}
}
