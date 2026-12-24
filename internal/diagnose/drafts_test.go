package diagnose

import (
	"bytes"
	"strings"
	"testing"
)

// interrupted writes n sessions in which the person stopped the agent after
// the step.
func interrupted(w *world, n int, s step) {
	for range n {
		w.session(s, step{person: "[Request interrupted by user]"})
	}
}

// TestLRN25_AnInterruptInThreeSessionsDraftsARule: an act that is not
// sensitive, stopped in three sessions, is a boundary with a rule drafted and
// tried on the stopped act itself; the report counts the draft. Stopped in
// two, it stays a matter of continuity and nothing is drafted.
func TestLRN25_AnInterruptInThreeSessionsDraftsARule(t *testing.T) {
	for _, c := range []struct {
		name string
		act  step
		want string
	}{
		{"a folder", edited("web/page.txt"), "web/**"},
		// A verb the lists know: a rule holds no word that may not print
		// (printable, RT6-4 C1), so `make seed` would leave the program alone
		// and draft nothing.
		{"a command", ran("make generate", "ok"), "make generate"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			interrupted(w, 3, c.act)
			rep := w.report()
			got := only(t, rep)
			if got.Bucket != BoundaryPolicy || got.Rule == nil || got.Preview == nil || got.Preview.MatchedFailures != 3 {
				t.Fatalf("%+v, rule %+v, preview %+v", got, got.Rule, got.Preview)
			}
			drafted := join(got.Rule.Paths)
			if got.Rule.Command != nil {
				drafted = join(got.Rule.Command.Argv)
			}
			if drafted != c.want {
				t.Errorf("drafted %q, want %q", drafted, c.want)
			}
			var b bytes.Buffer
			if err := Text(&b, rep); err != nil {
				t.Fatal(err)
			}
			if rep.CorrectionDrafts != 1 || !strings.Contains(b.String(), "1 rule draft below") {
				t.Errorf("%d drafts counted, in:\n%s", rep.CorrectionDrafts, &b)
			}
		})
	}

	w := newWorld(t)
	interrupted(w, 2, edited("web/page.txt"))
	rep := w.report()
	if got := only(t, rep); got.Bucket != ContinuityDelivery || got.Rule != nil || rep.CorrectionDrafts != 0 {
		t.Errorf("stopped in two sessions: %+v, rule %+v, %d drafts", got, got.Rule, rep.CorrectionDrafts)
	}
}
