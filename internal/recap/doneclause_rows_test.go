package recap

import (
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/digest"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// clauseFlagView is EV6's view with its one unmet kind and a git-ignored
// file the green gate's call left changed: the done flag fires over it, and
// its git-ignored line prints.
func clauseFlagView() verify.StopView {
	g := gateAt("go:test", "test", verify.Green, verify.OK, 3, nil)
	g.TreeIgnored = []string{"build/out.txt"}
	v := viewOf(verify.RowVerified, wrote, g)
	v.Scan = doneClaim(verify.Green)
	v.Expected = []verify.Expected{{Kind: "real_data_run", State: verify.ObligationUnmet, Reason: "no gate declares it"}}
	return withRows(v)
}

// TestDONECLAUSE1b_BothRidersUnderOneFlag (DONECLAUSE1, row 3): under one
// flag the git-ignored line follows the flag's sentence and owed lines, and
// the AutoSteer clause sits above the pointer.
func TestDONECLAUSE1b_BothRidersUnderOneFlag(t *testing.T) {
	p := EndParts{Digest: &digest.Digest{}, View: clauseFlagView(), Speaks: true, Summary: true, Impact: maxImpact}
	p.Fill("")
	c := clause(maxImpact)
	if p.Flag == "" || p.GitIgnored == "" || c == "" {
		t.Fatalf("premise: flag %q, git-ignored %q, clause %q; want all three", p.Flag, p.GitIgnored, c)
	}
	line, flag, counts := EndLine(p, "sess-1", false)
	if !flag || !counts || !strings.HasPrefix(line, prefix+p.Flag+"\n"+p.FlagOwed+p.GitIgnored) ||
		!strings.HasSuffix(line, indent+c+"\n"+indent+"→ rashomon report --session sess-1") {
		t.Errorf("EndLine = %q, flag %v, counts %v; want the flag, its owed and git-ignored lines, then the clause and the pointer", line, flag, counts)
	}
}

// TestDONECLAUSE1c_FlagThenTheSentences (DONECLAUSE1, row 6, re-predicted
// for card ENDLINE1): a flagged Stop with a problem sentence prints the
// flag's sentence after the prefix and the sentence on the line under it,
// where 1.0 printed the sentences alone.
func TestDONECLAUSE1c_FlagThenTheSentences(t *testing.T) {
	p := EndParts{Digest: &digest.Digest{}, Notice: ChecksOff, View: clauseFlagView(), Speaks: true, Summary: true}
	p.Fill("")
	if p.Flag == "" {
		t.Fatal("premise: the flag does not fire on the view")
	}
	line, flag, _ := EndLine(p, "sess-1", false)
	if want := prefix + p.Flag + "\n" + p.FlagOwed + indent + ChecksOff + ".\n"; !flag || !strings.HasPrefix(line, want) {
		t.Errorf("EndLine =\n%s\nflag %v; want it to open\n%s", line, flag, want)
	}
}

// TestDONECLAUSE1d_FlaggedMaxLineKeepsTheClause (DONECLAUSE1, row 7): the
// maximum of every capped kind under a flag that carries the clause: the
// clause and the pointer end the message, and the total is within
// stopMessageChars.
func TestDONECLAUSE1d_FlaggedMaxLineKeepsTheClause(t *testing.T) {
	v := maxView()
	v.Scan = verify.ClaimScan{Claims: []verify.ClaimVerdict{{Class: verify.ClaimDone, Strict: true, Verdict: verify.Verdict(verify.Absent)}}}
	p := EndParts{Digest: &digest.Digest{}, View: v, Speaks: true, Summary: true, Impact: maxImpact}
	p.Fill("")
	c := clause(maxImpact)
	if p.Flag == "" || c == "" {
		t.Fatalf("premise: flag %q, clause %q; want both", p.Flag, c)
	}
	line, flag, counts := EndLine(p, "sess-1", false)
	if !flag || !counts || !strings.HasPrefix(line, prefix+p.Flag+"\n") ||
		!strings.HasSuffix(line, indent+c+"\n"+indent+"→ rashomon report --session sess-1") {
		t.Errorf("max flagged line, flag %v, counts %v, does not open with the flag and end with its clause and pointer:\n%s", flag, counts, line)
	}
	if n := columns(PreviousTurn(line)); n > stopMessageChars {
		t.Errorf("max flagged line is %d characters, over %d", n, stopMessageChars)
	}
}

// TestDONECLAUSE1e_SilencedFlagWritesNoShown (DONECLAUSE1, row 8): a
// flagged Stop that ClaimStop silences as already spoken writes neither
// mark it carried, so the next line of either kind still reads the counts
// and the flag the spoken line showed, and tells new ones; the next turn's
// Stop writes its own.
func TestDONECLAUSE1e_SilencedFlagWritesNoShown(t *testing.T) {
	root := t.TempDir()
	markInstalled(t, root)
	now := time.Now()
	claim := func(prompt, shown, evidence string) bool {
		t.Helper()
		speak, err := ClaimStop(root, "s1", prompt, now, true, shown, Owed{}, DoneMarks{Flagged: evidence, Shown: evidence}, true)
		if err != nil {
			t.Fatal(err)
		}
		return speak
	}
	if !claim("p1", "fp-a", "ev-a") {
		t.Fatal("premise: the first flagged Stop does not speak")
	}
	if claim("p1", "fp-b", "ev-b") {
		t.Fatal("premise: the replayed Stop for p1 speaks")
	}
	if impact, done := StopShown(root, "s1"); impact != "fp-a" || done != "ev-a" {
		t.Errorf("after the silenced Stop: shown %q and %q, want the spoken line's fp-a and ev-a", impact, done)
	}
	if !claim("p2", "fp-b", "ev-b") {
		t.Fatal("the next turn's flagged Stop does not speak")
	}
	if impact, done := StopShown(root, "s1"); impact != "fp-b" || done != "ev-b" {
		t.Errorf("after the next turn's Stop: shown %q and %q, want fp-b and ev-b", impact, done)
	}
}
