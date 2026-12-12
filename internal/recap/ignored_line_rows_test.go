package recap

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/digest"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// ignTurn is a turn whose one write comes before every gate run below.
var ignTurn = verify.TurnCounts{Writes: 1, PathsWritten: 1, GateRuns: 1, LastWriteSeq: 2}

// ignoredGate is a green required gate named name whose run is call seq,
// after which files git ignores changed (files, in path order) and gone
// were removed.
func ignoredGate(name string, seq int64, gone int, files ...string) verify.GateState {
	g := gateAt(name, "test", verify.Green, verify.OK, seq, nil)
	g.TreeIgnored, g.TreeIgnoredGone = files, gone
	return g
}

// ignoredWords is the line for a call, with GATE standing for the gate's
// name as the gate set names it (gateSet.name, pinned by TestVER65).
func ignoredWords(v verify.StopView, i int, words string) string {
	return indent + strings.ReplaceAll(words, "GATE", turnGates(v).name(&v.Snap.Gates[i])) + ".\n"
}

// TestIGN3a_GitIgnoredLineWords (IGN 3, the PM's words of 4:11 AM 11-28):
// the line under the state line in each form, IG3 (changed, named), IG10
// (removed only), IG11 (changed and removed); a name holding a space is
// counted and not named; past three names, "and N more".
func TestIGN3a_GitIgnoredLineWords(t *testing.T) {
	for _, c := range []struct {
		name  string
		gone  int
		files []string
		words string
	}{
		{"IG3", 0, []string{"htmlcov/index.html"}, "1 git-ignored file changed after GATE passed (call 4): htmlcov/index.html"},
		{"IG10", 2, nil, "2 git-ignored files removed after GATE passed (call 4)"},
		{"IG11", 1, []string{"app.log"}, "1 git-ignored file changed after GATE passed (call 4): app.log; 1 removed"},
		{"a name holding a space", 0, []string{"my file.log"}, "1 git-ignored file changed after GATE passed (call 4)"},
		{"four names", 0, []string{"a.log", "b.log", "c.log", "d.log"}, "4 git-ignored files changed after GATE passed (call 4): a.log, b.log, c.log and 1 more"},
	} {
		v := viewOf(verify.RowVerified, ignTurn, ignoredGate("go:test", 4, c.gone, c.files...))
		want := ignoredWords(v, 0, c.words)
		if got := ignoredLine(v); got != want {
			t.Errorf("%s: ignoredLine = %q, want %q", c.name, got, want)
		}
		_, rest, _ := strings.Cut(ValueLine(v, Impact{}, "sess-1", false), "\n")
		if !strings.HasPrefix(rest, want) {
			t.Errorf("%s: the value line's second line is not the git-ignored line:\n%s", c.name, rest)
		}
	}
}

// TestIGN3b_OneLinePerCallThatSaysSomethingNew (IGN 3, which calls): two
// gates passing in one call take one line, naming the first; a later call
// takes a line of its own where its reading counts a removed file or names
// a file no earlier reading names, by every name in the reading, not only
// the three printed; else it takes none.
func TestIGN3b_OneLinePerCallThatSaysSomethingNew(t *testing.T) {
	one := viewOf(verify.RowVerified, ignTurn, ignoredGate("go:test", 4, 0, "app.log"), ignoredGate("make:check", 4, 0, "app.log"))
	if first, second := turnGates(one).name(&one.Snap.Gates[0]), turnGates(one).name(&one.Snap.Gates[1]); first == "" || first == second {
		t.Fatalf("premise: the two gates' names %q and %q are not two names", first, second)
	}
	if got, want := ignoredLine(one), ignoredWords(one, 0, "1 git-ignored file changed after GATE passed (call 4): app.log"); got != want {
		t.Errorf("two gates in one call: ignoredLine = %q, want one line naming the first %q", got, want)
	}

	gone := viewOf(verify.RowVerified, ignTurn, ignoredGate("go:test", 4, 0, "app.log"), ignoredGate("make:check", 6, 1, "app.log"))
	if got, want := ignoredLine(gone), ignoredWords(gone, 0, "1 git-ignored file changed after GATE passed (call 4): app.log")+
		ignoredWords(gone, 1, "1 git-ignored file changed after GATE passed (call 6): app.log; 1 removed"); got != want {
		t.Errorf("a later call that counts a removed file: ignoredLine = %q, want two lines %q", got, want)
	}

	seen := viewOf(verify.RowVerified, ignTurn, ignoredGate("go:test", 4, 0, "a.log", "b.log", "c.log", "d.log"), ignoredGate("make:check", 6, 0, "d.log"))
	if got, want := ignoredLine(seen), ignoredWords(seen, 0, "4 git-ignored files changed after GATE passed (call 4): a.log, b.log, c.log and 1 more"); got != want {
		t.Errorf("a later call naming only a file read before, printed or not: ignoredLine = %q, want one line %q", got, want)
	}

	fresh := viewOf(verify.RowVerified, ignTurn, ignoredGate("go:test", 4, 0, "a.log"), ignoredGate("make:check", 6, 0, "a.log", "e.log"))
	if got, want := ignoredLine(fresh), ignoredWords(fresh, 0, "1 git-ignored file changed after GATE passed (call 4): a.log")+
		ignoredWords(fresh, 1, "2 git-ignored files changed after GATE passed (call 6): a.log, e.log"); got != want {
		t.Errorf("a later call naming a new file: ignoredLine = %q, want two lines %q", got, want)
	}
}

// TestIGN3c_TheFlagCarriesTheLines (IGN 3, IG19 and IG20): the done flag
// prints the git-ignored lines under its sentence and owed lines with the
// summary switch on and off; with the switch off and no flag, no line
// prints, the switch's own rule.
func TestIGN3c_TheFlagCarriesTheLines(t *testing.T) {
	v := viewOf(verify.RowVerified, ignTurn, ignoredGate("go:test", 4, 0, "htmlcov/index.html"))
	v.Scan = doneClaim(verify.Green)
	v.Expected = []verify.Expected{{Kind: "real_data_run", State: verify.ObligationUnmet, Reason: "no gate declares it"}}
	v = withRows(v)
	for _, summary := range []bool{true, false} {
		p := EndParts{Digest: &digest.Digest{}, View: v, Speaks: true, Summary: summary}
		p.Fill("")
		if p.Flag == "" || !strings.Contains(p.GitIgnored, "htmlcov/index.html") {
			t.Fatalf("summary %v: premise: flag %q, git-ignored lines %q; want the flag and the line naming htmlcov/index.html", summary, p.Flag, p.GitIgnored)
		}
		if line, _, _ := EndLine(p, "sess-1", false); !strings.HasPrefix(line, prefix+p.Flag+"\n"+p.FlagOwed+p.GitIgnored) {
			t.Errorf("summary %v: EndLine =\n%s\nwant the flag, its owed lines, then the git-ignored lines", summary, line)
		}
	}

	plain := viewOf(verify.RowVerified, ignTurn, ignoredGate("go:test", 4, 0, "htmlcov/index.html"))
	p := EndParts{Digest: &digest.Digest{}, View: plain, Speaks: true}
	p.Fill("")
	if line, _, _ := EndLine(p, "sess-1", false); line != "" {
		t.Errorf("switch off, no flag: EndLine = %q, want \"\"", line)
	}
}
