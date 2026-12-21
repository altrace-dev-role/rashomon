package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/recap"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// F-A, the renderer half of T46 case 1. A write in a repository where no test
// or build is known, beside a home gate that never ran and still owes the turn
// a line, left the end line silent: the row is unverified, the sibling is the
// summary's also-unchecked root, and the sentence the clause is appended to
// (value.go, unverified) was empty because a gate with no run never "ran"
// (INFER-FALSE1, B303), so the true clause went with it.
//
// The arrangement is T46's case 1 itself (vr_placement_test.go), calls and
// all, because the home gate must stay on the turn for the also-clause to be
// the summary's: markTurn (verify/cover.go) takes a gate off the turn that
// owes nothing where the turn wrote, and a turn whose only call is an Edit in
// the sibling touches no call in the home project at all. A shell line run
// from the home folder that writes into the sibling leaves the home gate with
// an unnamed write (unknown_target 1, measured by T46's diagnostic), so the
// gate owes the turn and the row is read through it, not through S1's own row
// (written_unchecked), which names the sibling already. The file count reads
// through T46's placer (FilesEdited), so these rows hold with T46's change and
// are red without it.

// fa1First is the first line of the end line, where the state sentence is: the
// block goes on with the report pointer.
func fa1First(line string) string {
	if n := strings.IndexByte(line, '\n'); n >= 0 {
		return line[:n]
	}
	return line
}

// fa1Arrange lands T46's case 1 in session s: an earlier call keyed to the
// sibling (a shell line run there that only reads), then one shell line run
// from the home folder that appends to a file in the sibling by a relative
// path that climbs out. It asserts the arrangement from the record: a call is
// keyed to the sibling.
func fa1Arrange(t *testing.T, x *vrFx) {
	t.Helper()
	target := x.sibling + "/app/new.py"
	rel, err := filepath.Rel(x.cwd, target)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(rel, "../") {
		t.Fatalf("arrangement: the line writes %q, which does not climb out of the home folder", rel)
	}
	x.bash("s", "cd "+x.sibling+" && ls", "")
	x.run("s", vrCall{tool: "Bash", input: lwBash("echo x >> " + rel), effect: x.appends(target, "x\n")})
	if !x.vrKeyedTo("s", "sibling-repo") {
		t.Fatalf("arrangement: no recorded call is keyed to sibling-repo")
	}
}

// fa1Premise fails the row as a premise, never as a missing clause, when the
// arrangement is not the turn the fix is about: row unverified, no write a
// gate counts, one file edited, the sibling the also-unchecked root, and a
// required gate with no run in the record. It logs what the Stop judged first.
func fa1Premise(t *testing.T, x *vrFx, v verify.StopView, line string) {
	t.Helper()
	var bad []string
	if v.Summary.Row != verify.RowUnverified {
		bad = append(bad, fmt.Sprintf("row %q, want unverified", v.Summary.Row))
	}
	if root, has := v.Summary.AlsoUnchecked(); !has || !strings.HasSuffix(root, "sibling-repo") {
		bad = append(bad, fmt.Sprintf("also-unchecked root %q (%v), want sibling-repo", root, has))
	}
	if v.Turn.Writes != 0 || v.Turn.FilesEdited() != 1 {
		bad = append(bad, fmt.Sprintf("writes %d and files edited %d, want 0 and 1", v.Turn.Writes, v.Turn.FilesEdited()))
	}
	neverRan := false
	for _, g := range v.Snap.Gates {
		if g.Required && g.LastRun == nil {
			neverRan = true
		}
	}
	if !neverRan {
		bad = append(bad, "no required gate without a run in the record")
	}
	if len(bad) > 0 {
		x.show("s", v, line)
		t.Fatalf("premise: the arrangement is not the turn F-A is about: %s", strings.Join(bad, "; "))
	}
}

// TestFA1_AnEditWhereNothingIsKnownBesideAGateThatNeverRanIsNamed: the turn's
// one write is T46's case 1 (a relative write into sibling-repo from the home
// folder, an earlier call keyed there); the home gate (inferred from
// pyproject, never run) has no run in the record. The state line counts the
// file and names the repository in S1's words, and says nothing of the home
// gate: no word that a check ran, passed, exited or verified. The stored flag
// is false. Logged side by side under both histories. Before the fix the end
// line was empty.
// Break: drop the also-unchecked condition's branch from unverified's
// no-run exit, read Unchecked where AlsoUnchecked is meant, or return the
// files lead with its trailing "; " (internal/recap/value.go).
func TestFA1_AnEditWhereNothingIsKnownBesideAGateThatNeverRanIsNamed(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArrangedHome(t, h)
		fa1Arrange(t, x)
		v, line := x.stop("s")
		t.Logf("MEASURE FA1 history=%q stored_flag=%v row=%s line=%q", h, v.Snap.RecordGreen, v.Summary.Row, line)
		fa1Premise(t, x, v, line)
		first := fa1First(line)
		if !strings.Contains(first, "rashomon: 1 file edited; no test or build is known for '") {
			t.Errorf("the state line lacks the file count and S1's clause: %q", line)
		}
		if !strings.HasSuffix(first, "sibling-repo' yet.") {
			t.Errorf("the state line does not end naming sibling-repo: %q", first)
		}
		for _, word := range []string{"verified", " ran", "passed", "exited", "after the last edit"} {
			if strings.Contains(first, word) {
				t.Errorf("the state line says %q of a gate that never ran: %q", word, first)
			}
		}
		if v.Snap.RecordGreen {
			t.Errorf("flag true beside an edit where nothing is known: %q", line)
		}
		if t.Failed() {
			x.show("s", v, line)
		}
	})
}

// TestFA1_TheDoneFlagBesideAGateThatNeverRanNamesTheRepository: the same turn
// ends on a strict claim ("All 9 tests pass."). The gate has no run, so the
// claim's verdict is absent and the flag fires, in the value line's words
// behind the done lead: one file edited, nothing known for sibling-repo, and
// no word that a check ran. Where the line was silent the flag was too.
// Break: as the row above (the flag's sentence is the value line's).
func TestFA1_TheDoneFlagBesideAGateThatNeverRanNamesTheRepository(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArrangedHome(t, h)
		fa1Arrange(t, x)
		v, line := x.stopClaim("s", vrH52Claim, x.cwd)
		t.Logf("MEASURE FA1-done history=%q row=%s line=%q", h, v.Summary.Row, line)
		fa1Premise(t, x, v, line)
		if !slices.ContainsFunc(v.Scan.Claims, recap.ClaimUnbacked) {
			x.show("s", v, line)
			t.Fatalf("premise: the claim %q is no strict claim with a verdict other than green: %+v", vrH52Claim, v.Scan.Claims)
		}
		first := fa1First(line)
		if !strings.HasPrefix(first, vrH52Done+"1 file edited; no test or build is known for '") {
			t.Errorf("the done flag lacks the done lead, the file count and S1's clause: %q", line)
		}
		if !strings.HasSuffix(first, "sibling-repo' yet.") {
			t.Errorf("the done flag does not end naming sibling-repo: %q", first)
		}
		for _, word := range []string{" ran", "passed", "exited", "no test or build run"} {
			if strings.Contains(first, word) {
				t.Errorf("the done flag says %q of a gate that never ran: %q", word, first)
			}
		}
		if t.Failed() {
			x.show("s", v, line)
		}
	})
}
