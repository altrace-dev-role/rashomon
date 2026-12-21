package report

import (
	"strings"
	"testing"
)

// heldWords is the ruled sentence for n rows (ruling 238 item 6, in the
// words of 6(g)), written out here and not built by ovHeld: a test that reads
// its expectation from the function under test moves with it.
func heldWords(n string) string {
	return "held: " + n + " row(s) of .rashomon not trusted, so not sent; rashomon graph knowledge trust lists them"
}

// TestOvLessons_TheHeldWordsCloseTheRowOnlyWhereMarkersWereKept: the Lessons
// row ends with the ruled words after one space where the session kept held
// markers, and is byte for byte what it was where it kept none. Break: print
// at 0 ("held: 0"), print at a count below 0, join without the space, put the
// words before the declared part, or drop them from the return that has no
// ledger.
func TestOvLessons_TheHeldWordsCloseTheRowOnlyWhereMarkersWereKept(t *testing.T) {
	const noHeld = "None proposed, approved or demoted. No learned lesson was sent to the agent, because none is approved for this project."
	read := func(held int) *Autosteer {
		return &Autosteer{Lessons: &AutosteerLessons{}, HeldRows: held}
	}
	for _, c := range []struct {
		name string
		held int
		want string
	}{
		{"none held: the row is as it was", 0, noHeld},
		{"a count below 0 is none", -3, noHeld},
		{"one row", 1, noHeld + " " + heldWords("1")},
		{"two rows", 2, noHeld + " " + heldWords("2")},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := ovLessons(read(c.held)); got != c.want {
				t.Errorf("ovLessons(HeldRows %d) = %q, want %q", c.held, got, c.want)
			}
		})
	}
	if got := ovLessons(read(0)); strings.Contains(got, "held") {
		t.Errorf("a row that held nothing says %q, want no held words", got)
	}

	t.Run("a ledger not read still says what was held", func(t *testing.T) {
		a := &Autosteer{HeldRows: 2}
		if got, want := ovLessons(a), "Not read here. "+heldWords("2"); got != want {
			t.Errorf("ovLessons(no ledger, HeldRows 2) = %q, want %q", got, want)
		}
		if got := ovLessons(&Autosteer{}); got != "Not read here." {
			t.Errorf("ovLessons(no ledger, HeldRows 0) = %q, want the row as it was", got)
		}
	})

	t.Run("a session that was not read says nothing of what was held", func(t *testing.T) {
		if got := ovLessons(nil); got != "Not read here." {
			t.Errorf("ovLessons(nil) = %q, want %q", got, "Not read here.")
		}
	})

	t.Run("the declared part comes first and the held words last", func(t *testing.T) {
		a := read(2)
		a.Delivered = []AutosteerNote{{Declared: []string{"d1"}}}
		got := ovLessons(a)
		before := read(0)
		before.Delivered = a.Delivered
		if want := ovLessons(before) + " " + heldWords("2"); got != want {
			t.Errorf("ovLessons = %q, want the row with no held count followed by %q", got, " "+heldWords("2"))
		}
		if i, j := strings.Index(got, "declared in the repository"), strings.Index(got, "held:"); i < 0 || j < i {
			t.Errorf("declared at %d, held at %d: the held words must follow the declared part", i, j)
		}
	})
}

// TestOvHeld_IsTheRuledWordsAndEndsWithoutAFullStop: ovHeld alone, as the
// ruling states it: a leading space, the count in place of N and no full stop
// at the end, since the ruled words carry none.
func TestOvHeld_IsTheRuledWordsAndEndsWithoutAFullStop(t *testing.T) {
	if got, want := ovHeld(7), " "+heldWords("7"); got != want {
		t.Errorf("ovHeld(7) = %q, want %q", got, want)
	}
	if got := ovHeld(7); strings.HasSuffix(got, ".") {
		t.Errorf("ovHeld(7) = %q ends with a full stop, which the ruled words do not carry", got)
	}
	for _, n := range []int{0, -1} {
		if got := ovHeld(n); got != "" {
			t.Errorf("ovHeld(%d) = %q, want none", n, got)
		}
	}
}
