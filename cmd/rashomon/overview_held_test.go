package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// ovHeldWords are ruling 238 item 6's words for the overview's Lessons row,
// with N = 2. The row wraps at the overview's width, so the test reads the
// words with their whitespace collapsed.
const ovHeldWords = "held: 2 row(s) of .rashomon not trusted, so not sent; rashomon graph knowledge trust lists them"

// ovHeldOverview is session "s"'s overview through the verb, whitespace
// collapsed so a wrapped row reads as one line.
func ovHeldOverview(t *testing.T) string {
	t.Helper()
	var o, e bytes.Buffer
	if code := run([]string{"report", "--overview", "--session", "s"}, strings.NewReader(""), &o, &e); code != 0 {
		t.Fatalf("report --overview: exit %d: %s", code, e.String())
	}
	return strings.Join(strings.Fields(o.String()), " ")
}

// TestOvHeld_TheVerbCountsTheSessionsHeldMarkers: the overview's Lessons row
// says how many knowledge rows of the repository's .rashomon folder the
// prompt held from the agent, counted from the session's held markers
// (store.IsHeldNoticeFile) and nothing else. Ruling 238 item 6. Break: count
// every file of the run directory, count only one form, print "held: 0" with
// no marker, read the marker's content, or count the one-per-session "wrote
// under the store" marker.
func TestOvHeld_TheVerbCountsTheSessionsHeldMarkers(t *testing.T) {
	f := newLW(t)
	f.bind(lwSpec("unit"))
	f.land("toolu_e", "Edit", lwEdit(f.file("a.go", "package a\n")), nil)
	f.land("toolu_g", "Bash", lwBash("go test ./..."), nil)
	f.stop()

	// No marker: no held text at all, and never "held: 0".
	if out := ovHeldOverview(t); strings.Contains(out, "held:") {
		t.Errorf("no marker was taken, but the overview prints held text:\n%s", out)
	}

	// One marker of each form, as the prompt step takes them.
	held := store.HeldNoticeName("held", f.cwd, "les:A")
	changed := store.HeldNoticeName("changed", f.cwd, "les:B")
	for _, name := range []string{held, changed} {
		if !f.st.TakeNotice("s", name) {
			t.Fatalf("could not take marker %s", name)
		}
	}
	// Files that are not held markers, in the same directory: a name one hex
	// digit short, a name in upper-case hex, a kind marker, and the marker of
	// the session that wrote under the store (ruling 61, ruling 81: that
	// session is silent, so it is not a held row).
	runDir := f.st.RunDir("s")
	for _, name := range []string{
		"notice-held-0123456789abcde",
		"notice-held-0123456789ABCDEF",
		store.KindNoticeName("ovheld-x"),
		store.FileNoticeKnowWrote,
		"notes.txt",
	} {
		if err := os.WriteFile(filepath.Join(runDir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	out := ovHeldOverview(t)
	if !strings.Contains(out, ovHeldWords) {
		t.Errorf("the Lessons row does not carry the ruled words with N = 2:\n%s\nwant it to contain: %s", out, ovHeldWords)
	}
	if strings.Count(out, "held:") != 1 {
		t.Errorf("the overview prints held text %d times, want once:\n%s", strings.Count(out, "held:"), out)
	}

	// Eviction or purge removes the markers: silence, never a false 0.
	f.st.ReturnNotice("s", held)
	f.st.ReturnNotice("s", changed)
	if out := ovHeldOverview(t); strings.Contains(out, "held:") {
		t.Errorf("the markers are gone, but the overview prints held text:\n%s", out)
	}
}
