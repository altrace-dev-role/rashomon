package main

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// The two T91 tests sit in a file of their own so that the rest of
// s1_elsewhere_test.go builds at commit 2a for its red-first reading: both
// read Summary.AlsoUnchecked, which 2a does not have (ruling 206 item 2).

// TestS1E_T91_ARedAtHomeThenAnEditWhereNothingIsKnown is row T91 (ruling 199
// item 4, the owner's items (dd) and (s)) through the real hooks: the turn
// edits a file at home, runs the home tests red, then edits a file in
// sibling-repo, where no test or build is known. The line counts both files,
// leads with the failed check, and names sibling-repo in (dd)'s words; the
// stored flag is false and gives the same answer. Before the fix the line read
// "1 file edited; python -m pytest exited 1 after the last edit (call 4)." and
// never named the sibling (s5-w5b on 2a): a viewer read that the turn touched
// only the repository the line reports on. Logged side by side under both
// histories.
// Break: print the red row's count from PathsWritten again, or drop the
// unchecked root from the red row (verify's TurnSummary).
func TestS1E_T91_ARedAtHomeThenAnEditWhereNothingIsKnown(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArrangedHome(t, h)
		x.edit("s", x.cwd+"/app/core.py")
		x.bashFail("s", "python -m pytest tests -q", vrFail)
		x.edit("s", x.sibling+"/app/core.py")
		v, line := x.stop("s")
		s := v.Summary
		root, has := s.AlsoUnchecked()
		lineGreen := s.Row == verify.RowVerified || s.Row == verify.RowFindings && s.Findings == 0
		t.Logf("MEASURE T91 history=%q stored_flag=%v row=%s also_unchecked=%q (%v) line=%q",
			h, v.Snap.RecordGreen, s.Row, root, has, line)
		for _, want := range []string{"2 files edited; ", " exited 1", "; no test or build is known for '", "sibling-repo"} {
			if !strings.Contains(line, want) {
				t.Errorf("the line lacks %q: %q", want, line)
			}
		}
		if v.Snap.RecordGreen || lineGreen {
			t.Errorf("flag %v, line green %v (row %s); want both false: %q", v.Snap.RecordGreen, lineGreen, s.Row, line)
		}
		if t.Failed() {
			x.show("s", v, line)
		}
	})
}

// TestS1E_T91_EachRowKindBesideAnEditWhereNothingIsKnown is the table case
// of ruling 201 item 2: T91's clause beside every row kind that leads with a
// check of the start repository's own and is not green, one row per kind.
// Each case edits a file at home, leaves the home check red, stale, masked,
// backgrounded or of unknown outcome, then edits a file in sibling-repo,
// where no test or build is known. Each row's line ends with (dd)'s clause
// naming sibling-repo, after every clause about the home check, and the
// stored flag is false: the line and the flag side by side, logged per kind
// under both histories. The premise, the row kind the arrangement gives, is
// asserted first, so a fixture that drifts fails as a premise and never as
// a missing clause. Before the fix every kind dropped the sibling (s1's
// root was kept only on the row whose named writes were all elsewhere).
// Break: drop a kind from carriesAlso (verify), or append the clause before
// the row's own tail (recap sentenceAt).
func TestS1E_T91_EachRowKindBesideAnEditWhereNothingIsKnown(t *testing.T) {
	const home = "python -m pytest tests -q"
	cases := []struct {
		kind    string
		row     verify.Row
		arrange func(x *vrFx)
	}{
		{"red", verify.RowRed, func(x *vrFx) {
			x.bashFail("s", home, vrFail)
		}},
		{"stale", verify.RowUnverified, func(x *vrFx) {
			x.bash("s", home, vrPass)
			x.edit("s", x.cwd+"/app/util.py")
		}},
		{"masked", verify.RowMasked, func(x *vrFx) {
			x.bash("s", home+" | tail -5", "")
		}},
		{"backgrounded", verify.RowBackgrounded, func(x *vrFx) {
			x.run("s", vrCall{tool: "Bash", input: map[string]any{"command": home, "run_in_background": true}, bgTask: "t91bg"})
		}},
		{"unknown", verify.RowUnknown, func(x *vrFx) {
			x.run("s", vrCall{tool: "Bash", input: lwBash(home), fail: "Exit code 127\nbash: python: command not found\n"})
		}},
	}
	vrHistories(t, func(t *testing.T, h vrHistory) {
		for _, c := range cases {
			t.Run(c.kind, func(t *testing.T) {
				x := vrArrangedHome(t, h)
				x.edit("s", x.cwd+"/app/core.py")
				c.arrange(x)
				x.edit("s", x.sibling+"/app/core.py")
				v, line := x.stop("s")
				s := v.Summary
				root, has := s.AlsoUnchecked()
				t.Logf("MEASURE T91-%s history=%q stored_flag=%v row=%s also_unchecked=%q (%v) line=%q",
					c.kind, h, v.Snap.RecordGreen, s.Row, root, has, line)
				if s.Row != c.row {
					x.show("s", v, line)
					t.Fatalf("premise: the arrangement gives row %s, want %s: %q", s.Row, c.row, line)
				}
				// The end line is the block's first line: the block goes on
				// with the report pointer (and, for some rows, a platform
				// line), so "last on the line" is read on the first line.
				first := line
				if n := strings.IndexByte(line, '\n'); n >= 0 {
					first = line[:n]
				}
				const clause = "; no test or build is known for '"
				i := strings.LastIndex(first, clause)
				switch {
				case i < 0:
					t.Errorf("the end line lacks %q: %q", clause, line)
				case !strings.Contains(first[i:], "sibling-repo"):
					t.Errorf("the last clause does not name sibling-repo: %q", first[i:])
				case !strings.HasSuffix(first, "' yet."):
					t.Errorf("the clause is not last on the end line: %q", first)
				}
				if v.Snap.RecordGreen {
					t.Errorf("flag true beside a %s home check and an edit where nothing is known: %q", c.kind, line)
				}
				if t.Failed() {
					x.show("s", v, line)
				}
			})
		}
	})
}
