package learn

import (
	"errors"
	"strings"
	"testing"
)

// TestTaintImported_MarksOnlyTheRowsAnImportAdded: the rows a ledger did not
// hold before an import are tainted and cleared by no person, whatever the
// file said of them; a row held before keeps what it had, and Import alone
// taints nothing a file does not call tainted. Break: mark every row, and a
// lesson a person promoted here loses its clearance to a later import.
func TestTaintImported_MarksOnlyTheRowsAnImportAdded(t *testing.T) {
	l := open(t, t.TempDir(), t0)
	if _, _, err := l.Import(strings.NewReader(`{"lessons":[{"id":"held","text":"run the linter before the tests"}]}`), t0, ""); err != nil {
		t.Fatal(err)
	}
	had := map[string]bool{}
	for _, ls := range l.Lessons() {
		had[ls.ID] = true
	}
	added, skipped, err := l.Import(strings.NewReader(`{"lessons":[{"id":"plain","text":"npm ci before npm test"},`+
		`{"id":"cleared","text":"Clear the widget cache first.","tainted":true,"taint_scrubbed":true},`+
		`{"id":"held","text":"another text under an id the ledger holds"}]}`), t0, "")
	if err != nil || added != 2 || skipped != 1 {
		t.Fatalf("import: %d added, %d skipped, %v", added, skipped, err)
	}
	// Import as it was: a row is as tainted as its file says, and never cleared.
	if ls := rowOf(t, l, "plain"); ls.Tainted || ls.TaintScrubbed || ls.IsTainted() {
		t.Fatalf("premise: Import alone tainted a plain row: %+v", ls)
	}
	if n := l.TaintImported(had); n != 2 {
		t.Errorf("%d rows marked, want the 2 the import added", n)
	}
	for _, id := range []string{"plain", "cleared"} {
		if ls := rowOf(t, l, id); !ls.Tainted || ls.TaintScrubbed || !ls.IsTainted() || ls.Tier != TierProposed {
			t.Errorf("%s: %+v, want tainted, not scrubbed, at proposed", id, ls)
		}
	}
	if ls := rowOf(t, l, "held"); ls.Tainted || ls.IsTainted() || ls.Text != "run the linter before the tests" {
		t.Errorf("the row held before: %+v, want as it was", ls)
	}
	if err := l.Save(); err != nil {
		t.Fatal(err)
	}
	// The taint is kept: the ledger opened again refuses to promote the row bare.
	again := open(t, l.root, t1)
	if ls := rowOf(t, again, "plain"); again.Quarantined || !ls.Tainted || ls.TaintScrubbed {
		t.Errorf("opened again (quarantined %t): %+v, want tainted still", again.Quarantined, ls)
	}
	if ls := rowOf(t, again, "held"); ls.Tainted {
		t.Errorf("opened again: the row held before is tainted: %+v", ls)
	}
	if err := again.Approve("plain", t1); err != nil {
		t.Fatal(err)
	}
	if _, err := again.Promote("plain", ScopeRepository, false, t1); !errors.Is(err, ErrTaintedLesson) {
		t.Errorf("promoting the imported row bare: %v, want ErrTaintedLesson", err)
	}
	if n := again.TaintImported(map[string]bool{"held": true, "plain": true, "cleared": true}); n != 0 {
		t.Errorf("%d rows marked with every id held, want 0", n)
	}
}

// TestShown_MasksWhatACommandTyped: the verb and the template another reader
// prints (rashomon diagnose) go by the allow list of a statement of fact: a
// leading flag's value read as a verb word is <*>, and so is the template's
// word that repeats it and the word after a secret's name.
func TestShown_MasksWhatACommandTyped(t *testing.T) {
	for verb, want := range map[string]string{"hunter2pass db": "<*>", "run build": "run build", "push hunter2pass": "push <*>", "": ""} {
		if got := ShownVerb(verb); got != want {
			t.Errorf("ShownVerb(%q) = %q, want %q", verb, got, want)
		}
	}
	words := []string{"mysql", "-p", "correcthorse", "db"}
	for template, want := range map[string]string{
		"the login of correcthorse was not taken":   "the login of <*> was not taken",
		"wrong password battery for the login":      "wrong password <*> for the login",
		"the quarter needs a year":                  "the quarter needs a year",
		"access denied for user:correcthorse today": "access denied for <*> today",
	} {
		if got := ShownTemplate(template, words); got != want {
			t.Errorf("ShownTemplate(%q) = %q, want %q", template, got, want)
		}
	}
}
