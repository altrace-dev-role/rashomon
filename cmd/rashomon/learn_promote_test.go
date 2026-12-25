package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/learn"
)

// TestLearnImport_ARowTheCLIAddsIsTainted: `rashomon learn import` taints each
// row it adds, whatever the file says of it, and clears none: a row that calls
// itself read by a person (taint_scrubbed) is believed no more than one that
// says nothing. So an imported lesson is promoted only with --scrub and is not
// shared before that. A lesson the ledger held already keeps what it had.
// Break: drop TaintImported from importLessons, and "npm-ci" promotes bare.
func TestLearnImport_ARowTheCLIAddsIsTainted(t *testing.T) {
	bodiesHere(t)
	l, err := openLedger()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := l.Import(strings.NewReader(`{"lessons":[{"id":"held","text":"run the linter before the tests"}]}`), time.Now(), ""); err != nil {
		t.Fatal(err)
	}
	if err := l.Save(); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "shared.json")
	if err := os.WriteFile(file, []byte(`{"lessons":[{"id":"npm-ci","text":"npm ci before npm test"},`+
		`{"id":"cleared","text":"Clear the widget cache first.","tainted":true,"taint_scrubbed":true},`+
		`{"id":"held","text":"another text under an id the ledger holds"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := learnRun(t, "import", file); code != 0 || !strings.Contains(out, "imported 2 lessons at proposed, skipped 1") {
		t.Fatalf("import: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	l, err = openLedgerReadOnly()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"npm-ci", "cleared"} {
		if ls, ok := lessonByID(l, id); !ok || !ls.Tainted || ls.TaintScrubbed || !ls.IsTainted() || ls.Tier != learn.TierProposed {
			t.Errorf("imported %s: %+v, want tainted, not scrubbed, at proposed", id, ls)
		}
	}
	if ls, ok := lessonByID(l, "held"); !ok || ls.Tainted || ls.IsTainted() || ls.Text != "run the linter before the tests" {
		t.Errorf("the lesson held before the import: %+v, want as it was", ls)
	}
	// What the taint is for: the imported lesson, approved, crosses no tier bare.
	atTerminal(t, &person{}, nil)
	if code, _, errOut := learnRun(t, "approve", "npm-ci"); code != 0 {
		t.Fatalf("approve: exit %d, stderr %q", code, errOut)
	}
	p := &person{}
	atTerminal(t, p, nil)
	if code, _, errOut := learnRun(t, "promote", "npm-ci", "--to", "repository"); code != 1 || !strings.Contains(errOut, "--scrub") || p.shown.Len() != 0 {
		t.Errorf("promoting an imported lesson bare: exit %d, stderr %q, asked %q", code, errOut, p.shown.String())
	}
	if code, out, errOut := learnRun(t, "share", "npm-ci", "--out", filepath.Join(t.TempDir(), "x.json")); code != 1 || out != "" || !strings.Contains(errOut, "nothing was written") {
		t.Errorf("sharing an imported lesson: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	atTerminal(t, &person{}, nil)
	if code, _, errOut := learnRun(t, "promote", "npm-ci", "--to", "repository", "--scrub"); code != 0 || scopeHere(t, "npm-ci") != learn.ScopeRepository {
		t.Errorf("with --scrub: exit %d, stderr %q, at %s", code, errOut, scopeHere(t, "npm-ci"))
	}
}

// promoteHome is a store whose ledger holds two approved lessons, one tainted.
// The tainted one comes by `learn import`, which taints every row it adds; the
// other is put in the ledger itself, as a lesson no file brought.
func promoteHome(t *testing.T) {
	t.Helper()
	bodiesHere(t)
	l, err := openLedger()
	if err != nil {
		t.Fatal(err)
	}
	if added, _, err := l.Import(strings.NewReader(`{"lessons":[{"id":"npm-ci","text":"npm ci before npm test"}]}`), time.Now(), ""); err != nil || added != 1 {
		t.Fatalf("the ledger's own lesson: %d added, %v", added, err)
	}
	if err := l.Save(); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "shared.json")
	if err := os.WriteFile(file, []byte(`{"lessons":[{"id":"widget-cache","text":"Widgets fail until the cache is cleared.","tainted":true}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := learnRun(t, "import", file); code != 0 {
		t.Fatalf("import: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	for _, id := range []string{"npm-ci", "widget-cache"} {
		atTerminal(t, &person{}, nil)
		if code, out, errOut := learnRun(t, "approve", id); code != 0 {
			t.Fatalf("approve %s: exit %d, stdout %q, stderr %q", id, code, out, errOut)
		}
	}
}

func scopeHere(t *testing.T, id string) learn.ScopeTier {
	t.Helper()
	l, err := openLedgerReadOnly()
	if err != nil {
		t.Fatal(err)
	}
	ls, ok := lessonByID(l, id)
	if !ok {
		t.Fatalf("no lesson %q", id)
	}
	return ls.EffectiveScope()
}

// TestHD12_PromoteIsTypedAtTheTerminal: a promotion is shown and made only once
// the code is typed back at the terminal, and a tainted lesson's needs --scrub
// and says there what the code clears.
func TestHD12_PromoteIsTypedAtTheTerminal(t *testing.T) {
	promoteHome(t)
	atTerminal(t, nil, errors.New("no tty"))
	if code, _, errOut := learnRun(t, "promote", "npm-ci", "--to", "repository"); code != 1 || !strings.Contains(errOut, "nothing was promoted") {
		t.Errorf("with no terminal: exit %d, stderr %q", code, errOut)
	}
	atTerminal(t, &person{answer: "1234567"}, nil)
	if code, _, errOut := learnRun(t, "promote", "npm-ci", "--to", "repository"); code != 1 || !strings.Contains(errOut, "the code did not match") {
		t.Errorf("with a wrong code: exit %d, stderr %q", code, errOut)
	}
	if got := scopeHere(t, "npm-ci"); got != learn.ScopePersonal {
		t.Fatalf("two refusals left the lesson at %s", got)
	}
	atTerminal(t, &person{}, nil)
	code, out, errOut := learnRun(t, "promote", "npm-ci", "--to", "repository")
	if code != 0 || !strings.Contains(out, "personal to repository") || !strings.Contains(out, "npm ci before npm test") || scopeHere(t, "npm-ci") != learn.ScopeRepository {
		t.Errorf("with the code: exit %d, stdout %q, stderr %q, at %s", code, out, errOut, scopeHere(t, "npm-ci"))
	}

	p := &person{}
	atTerminal(t, p, nil)
	if code, _, errOut := learnRun(t, "promote", "widget-cache", "--to", "repository"); code != 1 || !strings.Contains(errOut, "--scrub") || p.shown.Len() != 0 {
		t.Errorf("a tainted lesson without --scrub: exit %d, stderr %q, asked %q", code, errOut, p.shown.String())
	}
	code, _, errOut = learnRun(t, "promote", "widget-cache", "--to", "repository", "--scrub")
	if code != 0 || !strings.Contains(p.shown.String(), "came from tool output") || scopeHere(t, "widget-cache") != learn.ScopeRepository {
		t.Errorf("with --scrub: exit %d, stderr %q, asked %q", code, errOut, p.shown.String())
	}
	for _, args := range [][]string{{"promote", "npm-ci"}, {"promote", "npm-ci", "--to"}, {"promote", "--to", "organisation"},
		{"promote", "npm-ci", "extra", "--to", "organisation"}, {"share", "npm-ci"}, {"share", "npm-ci", "--out", "x", "--scrub"}} {
		if code, out, _ := learnRun(t, args...); code != 1 || out != "" {
			t.Errorf("learn %q: exit %d, stdout %q; want refused", args, code, out)
		}
	}
}

// TestHD12_ShareWritesWhatItShowed: `learn share` writes the bytes it printed,
// all of them and no other, and the digest beside them is theirs; with no
// terminal or a wrong code it writes no file, and a tainted lesson is not even
// printed.
func TestHD12_ShareWritesWhatItShowed(t *testing.T) {
	promoteHome(t)
	file := filepath.Join(t.TempDir(), "lesson.json")
	absent := func(when string) {
		t.Helper()
		if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s: the file is there (%v)", when, err)
		}
	}
	atTerminal(t, nil, errors.New("no tty"))
	if code, _, errOut := learnRun(t, "share", "npm-ci", "--out", file); code != 1 || !strings.Contains(errOut, "nothing was written") {
		t.Errorf("with no terminal: exit %d, stderr %q", code, errOut)
	}
	absent("no terminal")
	atTerminal(t, &person{answer: "1234567"}, nil)
	if code, _, errOut := learnRun(t, "share", "npm-ci", "--out", file); code != 1 || !strings.Contains(errOut, "the code did not match") {
		t.Errorf("with a wrong code: exit %d, stderr %q", code, errOut)
	}
	absent("a wrong code")
	atTerminal(t, &person{}, nil)
	if code, out, errOut := learnRun(t, "share", "widget-cache", "--out", file); code != 1 || out != "" || !strings.Contains(errOut, "tool output") {
		t.Errorf("a tainted lesson: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	absent("a tainted lesson")
	code, out, errOut := learnRun(t, "share", "npm-ci", "--out", file)
	if code != 0 {
		t.Fatalf("with the code: exit %d, stderr %q", code, errOut)
	}
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if want := fmt.Sprintf("%ssha256 %x\n", b, sha256.Sum256(b)); out != want {
		t.Errorf("printed\n%s\nwant the file's bytes and their digest\n%s", out, want)
	}
}

// TestHD6_APromptGivesAPackLessonAsPack: the prompt path's finding has the
// lesson's own kind.
func TestHD6_APromptGivesAPackLessonAsPack(t *testing.T) {
	for source, want := range map[string]string{learn.SourcePack: "pack", "": "local"} {
		a := learn.Active{Lessons: []learn.Lesson{{ID: "npm-ci", Tier: learn.TierProbation, Text: "npm ci before npm test", ApprovedUnixMS: 1, Source: source}}}
		if f, ok := lessonFinding(a, 1, nil, nil); !ok || string(f.Kind) != want {
			t.Errorf("source %q: found %v, kind %q; want %q", source, ok, f.Kind, want)
		}
	}
}
