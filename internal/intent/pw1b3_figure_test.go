package intent_test

// PL7 render pair: the platform graph's fan-in for a symbol, its callers by
// PROVEN or possible calls, reaches the symbols line of the task-preflight
// note where the reader gave it, and the line reads as it did where the
// reader did not.

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/figure"
	"github.com/altrace-dev-role/rashomon/internal/intent"
)

// fanClause is what a known fan-in of five adds to the symbols line.
const fanClause = ", 5 proven or possible callers"

// readFanIn is a fan-in read and not cut: two PROVEN callers, five by any call.
var readFanIn = figure.Figure{Proven: 2, Inclusive: 5, ProvenKnown: true, InclusiveKnown: true}

// fanIntent is symIntent with its one symbol's fan-in set to fan.
func fanIntent(fan figure.Figure) intent.Intent {
	in := symIntent()
	in.Symbols[0].FanIn = fan
	return in
}

// TestPL7r_TheNoteSaysTheFanInOnItsSymbolsLine: a symbol whose fan-in the
// reader gave has it said at the end of its line, in a later prompt's note,
// in the first prompt's and in the note a lesson rides on. Break: leave the
// figure out of the symbol facts the note binds, copy the proven count for
// the inclusive one, or drop its known flag, and this fails.
func TestPL7r_TheNoteSaysTheFanInOnItsSymbolsLine(t *testing.T) {
	in := fanIntent(readFanIn)
	want := symLine + fanClause

	f, ok := intent.FindingKeyed(in, intent.Delivered{}, nil, 0, nil)
	got := lines(f.Message.Text())
	if !ok || len(got) != 3 || got[2] != want {
		t.Errorf("later note:\n%s\nwant the symbols line third, as %q", f.Message.Text(), want)
	}

	b := &intent.Brief{Manifests: []string{"go.mod"}, Module: "example.com/m", GoDirs: 1}
	f, ok = intent.FindingKeyed(in, intent.Delivered{}, b, 0, nil)
	got = lines(f.Message.Text())
	if !ok || len(got) != 3 || got[2] != want {
		t.Errorf("first note:\n%s\nwant the symbols line last, as %q", f.Message.Text(), want)
	}

	ride := &intent.Ride{ID: "a-gen", Text: "internal/a.go is generated from gen/a.tmpl"}
	f, ok, rode := intent.FindingRiding(in, intent.Delivered{}, nil, 0, nil, ride)
	got = lines(f.Message.Text())
	if !ok || !rode || len(got) != 4 || got[2] != want || !strings.HasPrefix(got[3], "lesson a-gen,") {
		t.Errorf("with a lesson (rode %v):\n%s\nwant the symbols line third, as %q, then the lesson", rode, f.Message.Text(), want)
	}
}

// TestPL7r_AFigureThatIsNotAFactAddsNothing: a symbol with no figure, a count
// whose known flag is clear, a figure whose inclusive count was not read, or
// a walk that stopped early has its line as it was before the figure: the
// note never says a 0 for a reading that was not made, and never a count
// that stopped short as if it were the whole. Break: say the figure whatever
// its flags, and this fails.
func TestPL7r_AFigureThatIsNotAFactAddsNothing(t *testing.T) {
	for _, tc := range []struct {
		name string
		fan  figure.Figure
	}{
		{"no figure", figure.Figure{}},
		{"a count with no known flag", figure.Figure{Proven: 2, Inclusive: 5}},
		{"only the proven count known", figure.Figure{Proven: 2, ProvenKnown: true}},
		{"a walk that stopped early", figure.Figure{Proven: 2, Inclusive: 5, ProvenKnown: true, InclusiveKnown: true, Truncated: true}},
	} {
		f, ok := intent.FindingKeyed(fanIntent(tc.fan), intent.Delivered{}, nil, 0, nil)
		got := lines(f.Message.Text())
		if !ok || len(got) != 3 || got[2] != symLine {
			t.Errorf("%s: note:\n%s\nwant the symbols line as it was, %q", tc.name, f.Message.Text(), symLine)
		}
	}
}

// TestPL7r_TheV4RecordStillCountsTheSymbolsOnly: at record scope v4 the
// steer line holds the symbols as their count, with no name, no directory
// and no figure, while the note that prints holds the figure. Break: record
// the figure, and this fails.
func TestPL7r_TheV4RecordStillCountsTheSymbolsOnly(t *testing.T) {
	f, _ := intent.FindingKeyed(fanIntent(readFanIn), intent.Delivered{}, nil, 0, keyedWith([]byte("k")))
	rec := f.Record.Text()
	if !strings.HasSuffix(rec, "\nsymbols named: 1 from the platform graph") || strings.Contains(rec, "proven or possible") {
		t.Errorf("v4 record:\n%s\nwant the symbols as their count and no figure", rec)
	}
	if want := symLine + fanClause; !strings.Contains(f.Message.Text(), want) {
		t.Errorf("the note that prints:\n%s\nwant %q", f.Message.Text(), want)
	}
}
