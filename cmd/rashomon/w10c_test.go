package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/report"
)

// TestReportW10C_ALedgerThatDoesNotOpenIsSaid (M5): where the lesson ledger does
// not open, the G, A and D section says so, in the JSON and in the text, and does
// not read as a project that approved nothing. With no ledger at all, or one that
// checks, neither says a word of it. Break: pass over OpenReadOnly's error.
func TestReportW10C_ALedgerThatDoesNotOpenIsSaid(t *testing.T) {
	const said = "the lesson ledger did not check"
	f := newLW(t)
	f.bind(gadSpec)
	f.land("toolu_e", "Edit", lwEdit(f.file("a.go", "package a\n")), nil)
	f.stop()
	unchecked := func() bool {
		t.Helper()
		doc := f.reported("--json")
		var rep report.Report
		if err := json.Unmarshal([]byte(doc), &rep); err != nil {
			t.Fatal(err)
		}
		g := rep.Sessions[0].GAD
		if g == nil {
			t.Fatal("premise: the report has no G, A and D")
		}
		if g.LedgerUnchecked != strings.Contains(f.reported("--full"), "    "+said) {
			t.Errorf("the JSON says unchecked %v and the text does not agree", g.LedgerUnchecked)
		}
		return g.LedgerUnchecked
	}
	if unchecked() {
		t.Error("no ledger reads as one that did not check")
	}
	project := learn.ProjectDir(f.st.Root(), f.cwd)
	l, err := learn.Open(f.st.Root(), project, f.now)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := l.Import(strings.NewReader(sharedLessons), f.now, ""); err != nil {
		t.Fatal(err)
	}
	if err := l.Save(); err != nil {
		t.Fatal(err)
	}
	if unchecked() {
		t.Error("a ledger that checks reads as one that did not")
	}
	if err := os.Truncate(filepath.Join(f.st.Root(), learn.DirLearn, project, learn.FileLessons), 20); err != nil {
		t.Fatal(err)
	}
	if !unchecked() {
		t.Error("a ledger that does not open is passed over")
	}
}

// TestLearnW10C_ImportHoldsAPackToItsRepository (M2): `rashomon learn import`
// refuses another repository's team pack, as `rashomon graph knowledge import`
// does, and takes this one's. Break: pass no repository id to Import.
func TestLearnW10C_ImportHoldsAPackToItsRepository(t *testing.T) {
	bodiesHere(t)
	if err := os.Mkdir(".git", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(".git", "config"), []byte("[remote \"origin\"]\n\turl = https://github.com/x/y.git\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	pack := func(repo string) string {
		end := time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339)
		row := `{"schema":1,"id":"no-print","kind":"lesson","title":"No print","clause":"Use the logger.","text":"",` +
			`"source":{"file":"pr-7","row":"","digest":""},"applies_to":[],"scope":{"paths":[],"languages":[]},"status":"approved",` +
			`"supersedes":[],"contradicts":[],"evidence":[],"tier":"DECLARED","tally":{"k":0,"n":0},"valid_from":"","invalid_at":"` + end + `",` +
			`"steps":[],"invariants":[],"predicates":[]}`
		head, tail := `{"schema":1,"repo":"`+repo+`","tier":"repository","expires_at":"`+end+`","digest":"`, `","rows":[`+row+`],"artifacts":[]}`
		path := filepath.Join(t.TempDir(), "team-pack.json")
		if err := os.WriteFile(path, fmt.Appendf(nil, "%ssha256:%x%s", head, sha256.Sum256([]byte(head+tail)), tail), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	if code, out, errOut := learnRun(t, "import", pack("github.com/x/z")); code == 0 || out != "" || !strings.Contains(errOut, "another repository's") {
		t.Errorf("another repository's pack: exit %d, stdout %q, stderr %q; want it refused", code, out, errOut)
	}
	if code, out, errOut := learnRun(t, "import", pack("github.com/x/y")); code != 0 || !strings.HasPrefix(out, "imported 1 lessons at proposed") {
		t.Errorf("this repository's pack: exit %d, stdout %q, stderr %q; want it imported", code, out, errOut)
	}
}
