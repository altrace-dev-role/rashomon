package main

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// TestS1E_ARunAfterAnEditInAnotherRepositorySaysSo is S4-c of ruling 183 (c)
// (send-41 item 7) through the real hooks and the Stop composition: where a
// turn edits a file in the sibling repository and then runs its tests there,
// the end line names the sibling and says the run came after the last edit
// there, and where the turn ran them there with no edit, it says only "in
// this turn". The gate's LastWrite counts only writes after its green or last
// run, so an edit and then a red left it nil and the line said "in this turn"
// beside an edit it had just made (found by TestMFL1 at test-37, 12-03).
// A red that ran after the last edit there is not owed: no owed line names
// the sibling, and the red's own clause says it failed (send-43 item 7, taken
// into commit 2 by ruling 189 item 5); an edit after that red leaves the row
// stale, and the owed line names the sibling, the control that the owed line
// can name it at all.
// Break: read S4-c from LastWrite again, or owe a red (owedGates).
func TestS1E_ARunAfterAnEditInAnotherRepositorySaysSo(t *testing.T) {
	sibFail := func(x *vrFx) {
		x.bashFail("s", "cd "+x.sibling+" && python -m pytest tests -q", vrFail)
	}
	cases := []struct {
		name    string
		arrange func(x *vrFx)
		want    string // "" reads no S4-c clause
		not     string
		owed    bool // an owed line names the sibling
	}{
		{name: "edit-then-red-there",
			arrange: func(x *vrFx) { x.edit("s", x.sibling+"/app/core.py"); sibFail(x) },
			want:    " after the last edit there", not: " in this turn"},
		{name: "red-there-no-edit",
			arrange: sibFail,
			want:    " in this turn", not: " after the last edit there"},
		{name: "edit-red-edit-there",
			arrange: func(x *vrFx) {
				x.edit("s", x.sibling+"/app/core.py")
				sibFail(x)
				x.edit("s", x.sibling+"/app/core.py")
			},
			owed: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			vrHistories(t, func(t *testing.T, h vrHistory) {
				x := vrArrangedHome(t, h)
				c.arrange(x)
				_, line := x.stop("s")
				t.Logf("LINE %s history=%q line=%q", c.name, h, line)
				if !strings.Contains(line, "sibling-repo") {
					t.Errorf("the line does not name sibling-repo: %q", line)
				}
				if c.want != "" && (!strings.Contains(line, c.want) || strings.Contains(line, c.not)) {
					t.Errorf("want %q and not %q: %q", c.want, c.not, line)
				}
				owed := false
				for _, row := range strings.Split(line, "\n") {
					owed = owed || strings.Contains(row, " is owed in '") && strings.Contains(row, "sibling-repo")
				}
				if owed != c.owed {
					t.Errorf("an owed line names sibling-repo: %v, want %v: %q", owed, c.owed, line)
				}
				if !c.owed && !strings.Contains(line, " exited 1 in ") {
					t.Errorf("the red's clause does not say it failed: %q", line)
				}
			})
		})
	}
}

// TestS1E_ARedAtHomeThenAnEditOnlyInTheSibling is ruling 193 item 5's case
// through the real hooks (ruling 194 item 3): the turn edits a file at home,
// runs the sibling's tests green, runs the home tests red, then edits a file
// only in the sibling. The sibling's green comes first because a write enters
// the turn's last edit only where some gate covers it (countIn,
// STALE-COVER1); with no gate in the sibling its edit stays outside and the
// home row read after the last edit already. The home red ran after the last
// edit the home gate counts, so the owed block owes nothing at home
// (failedAfterEdit), and the line must not say the home run came before the
// last edit: read from the turn's last edit in any repository, it did, beside
// an owed block that owed nothing there. The line and the owed block are
// printed side by side under both histories.
// Break: read "before the last edit" from the turn's last edit again, or owe
// a red that ran after the gate's last counted write.
func TestS1E_ARedAtHomeThenAnEditOnlyInTheSibling(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArrangedHome(t, h)
		x.edit("s", x.cwd+"/app/core.py")
		x.bash("s", "cd "+x.sibling+" && python -m pytest tests -q", vrPass)
		x.bashFail("s", "python -m pytest tests -q", vrFail)
		x.edit("s", x.sibling+"/app/core.py")
		_, line := x.stop("s")
		var owedRows []string
		for _, row := range strings.Split(line, "\n") {
			if strings.Contains(row, " is owed") || strings.Contains(row, " are owed") {
				owedRows = append(owedRows, row)
			}
		}
		t.Logf("LINE history=%q line=%q owed=%q", h, line, owedRows)
		if strings.Contains(line, "before the last edit") {
			t.Errorf("the home red ran after the last edit at home; the line says before the last edit: %q", line)
		}
		if !strings.Contains(line, " exited 1") {
			t.Errorf("the home red's clause does not say it failed: %q", line)
		}
		for _, row := range owedRows {
			if !strings.Contains(row, "sibling-repo") {
				t.Errorf("an owed line names the start repository, whose red ran after its last edit: %q", row)
			}
		}
		if !strings.Contains(line, "sibling-repo") {
			t.Errorf("the line does not speak of the edit in sibling-repo: %q", line)
		}
	})
}

// TestS1E_T89_AHomeCheckThatOwesNothingBesideAnEditElsewhere is row T89
// (ruling 197 item 5, the owner's item (mm)) through the real hooks: the turn
// runs git status at home, which puts home on the turn, then edits a file in
// sibling-repo and runs the sibling's tests green after it. The home check
// never ran and nothing was written at its root, so it owes nothing: the line
// must not say it was "not run after" an edit that is not at its root, and
// the line and the stored flag give one answer, T13's verified with the flag
// true. Before the fix both said otherwise in agreement ("..., pytest not run
// after it" beside a false flag), so no one-answer test caught it. The
// premise, a home row that owes nothing, is asserted first: if git status
// counted as a call that may have written at home, the row would owe a run.
// Logged side by side under both histories.
// Break: hold a row that owes nothing in the flag or the line wherever its
// project is on the turn (quietOff, markTurn).
func TestS1E_T89_AHomeCheckThatOwesNothingBesideAnEditElsewhere(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArrangedHome(t, h)
		x.bash("s", "git status --short", "")
		x.edit("s", x.sibling+"/app/core.py")
		x.bash("s", "cd "+x.sibling+" && python -m pytest tests -q", vrPass)
		v, line := x.stop("s")
		s := v.Summary
		lineGreen := s.Row == verify.RowVerified || s.Row == verify.RowFindings && s.Findings == 0
		t.Logf("MEASURE T89 history=%q stored_flag=%v row=%s line=%q", h, v.Snap.RecordGreen, s.Row, line)
		premise := false
		for i := range v.Snap.Gates {
			g := &v.Snap.Gates[i]
			if !strings.Contains(g.Root(), "sibling-repo") && g.State == verify.Absent && g.LastRun == nil &&
				g.WritesSinceGreen == 0 && g.UnknownTarget == 0 {
				premise = true
			}
		}
		if !premise {
			x.show("s", v, line)
			t.Fatalf("premise: no home row that owes nothing (absent, never run, no write at its root): %q", line)
		}
		if strings.Contains(line, " not run after") {
			t.Errorf("a home check that owes nothing reads not run after an edit elsewhere: %q", line)
		}
		if !strings.Contains(line, "sibling-repo") || !strings.Contains(line, " after the last edit there") {
			t.Errorf("want the sibling's pass after the last edit there: %q", line)
		}
		if !v.Snap.RecordGreen || !lineGreen || !vrSaysVerified(line) {
			t.Errorf("flag %v, line green %v, says verified %v (row %s); want T13's verified with the flag true: %q",
				v.Snap.RecordGreen, lineGreen, vrSaysVerified(line), s.Row, line)
		}
		if t.Failed() {
			x.show("s", v, line)
		}
	})
}

// TestS1E_T89_Controls are T89's control rows (9(f), ruling 201 item 4):
// the same home row that owes nothing, on a turn with no edit elsewhere. A
// read-only turn at home (git status alone) wrote nothing, so the row stays
// on the turn and on the flag as before 9(f); a turn whose only write is a
// file at home no check is owed for (README.md, class docs) wrote, so 9(f)
// leaves the row out (ruling 202: the predicate, form A). Each row's stored
// flag, line and every gate's mark are logged side by side under both
// histories, against the same rows run on 2a (red-first). The premise, a
// home row that owes nothing, is asserted first: the README edit must not
// count against it. The read-only row's flag and line are measured, never
// predicted here. The docs-only row leaves every row of the turn out, and its
// line and flag were derived by reading before the run (ruling 202 item
// 4(a)) and are asserted: no line, since TurnSummary's row is none before
// any gate is read (countIn counts no docs write and git status is no gate
// run, so TurnSummary's first test holds), and the flag false, since with no
// row left allGreen finds no check the point reads (D36), on 2a and 2a-ii
// alike.
// Break: read wrote alone (no owesNothing), or turnWrote true on a read.
func TestS1E_T89_Controls(t *testing.T) {
	for _, c := range []struct {
		name string
		act  func(x *vrFx)
		// leftOut: 9(f) leaves every row of the turn out, and the line and
		// flag are the ones derived by reading (ruling 202 item 4(a)).
		leftOut bool
	}{
		{"read-only at home", func(x *vrFx) { x.bash("s", "git status --short", "") }, false},
		{"docs-only edit at home", func(x *vrFx) {
			x.bash("s", "git status --short", "")
			x.edit("s", x.cwd+"/README.md")
		}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			vrHistories(t, func(t *testing.T, h vrHistory) {
				x := vrArrangedHome(t, h)
				c.act(x)
				v, line := x.stop("s")
				s := v.Summary
				t.Logf("MEASURE T89c case=%q history=%q stored_flag=%v row=%s line=%q", c.name, h, v.Snap.RecordGreen, s.Row, line)
				premise := false
				for i := range v.Snap.Gates {
					g := &v.Snap.Gates[i]
					t.Logf("MEASURE T89c case=%q history=%q gate=%q root=%q state=%s on_turn=%v", c.name, h, g.Gate, g.Root(), g.State, g.OnTurn())
					if !strings.Contains(g.Root(), "sibling-repo") && g.State == verify.Absent && g.LastRun == nil &&
						g.WritesSinceGreen == 0 && g.UnknownTarget == 0 {
						premise = true
					}
				}
				if !premise {
					x.show("s", v, line)
					t.Fatalf("premise: no home row that owes nothing (absent, never run, no write at its root): %q", line)
				}
				if !c.leftOut {
					return
				}
				for i := range v.Snap.Gates {
					if g := &v.Snap.Gates[i]; g.OnTurn() {
						t.Errorf("9(f): gate %q at %q is on the turn; a turn whose only write is one no check is owed for leaves every row that owes nothing out", g.Gate, g.Root())
					}
				}
				if line != "" || v.Snap.RecordGreen {
					x.show("s", v, line)
					t.Errorf("docs-only: want no line and the flag false (by reading, ruling 202 item 4(a)), got flag %v, line %q", v.Snap.RecordGreen, line)
				}
			})
		})
	}
}

// TestS1E_9g_EveryGreenElsewhereNamesItsRepository is 9(g) (ruling 197 item
// 7, the owner's item (mm)) through the real hooks: every pass in a
// repository other than the start one names its repository, whatever its
// runner, arguments or wrapper; where passes stand in both, the start
// repository's come first in the usual words. Each case's line and stored
// flag are logged side by side under both histories, and the wrapper and
// other-argument lines are printed for the pm (ruling 197 item 7: the pm
// rules on the printed text). A wrapped read ("<gate> ran in <wrapper>") and
// a run bound with other arguments ("ran with other arguments") arise only
// for a declared or inferred gate, whose row is the start repository's
// (Snapshot.ProjectRoot), so in another repository a launcher target is a
// learned check of its own (make test), a runner with other arguments is a
// learned exact check (pytest), and a script no reader classes as a check
// (bash scripts/test.sh) is none: the cases arrange those, and deny the two
// forms, so a change that makes either reachable elsewhere (RC-8 reading the
// other repository's files) fails here and is read again. Before the fix a
// green elsewhere beside a home green read "verified - pytest (inferred) and
// pytest passed after the last edit", naming neither repository, and the
// ran-only form never named one.
// Break: drop named from passedWhere or framedWhere, or put the start
// repository's greens after another's.
func TestS1E_9g_EveryGreenElsewhereNamesItsRepository(t *testing.T) {
	sib := func(x *vrFx, command string) {
		x.bash("s", "cd "+x.sibling+" && "+command, vrPass)
	}
	homePass := func(x *vrFx) {
		x.edit("s", x.cwd+"/app/core.py")
		x.bash("s", vrHomeCmd, vrPass)
	}
	cases := []struct {
		name    string
		arrange func(x *vrFx)
		want    []string
		deny    []string
		// homeFirst: the start repository's greens lead, their tail before
		// the first "; ", and the sibling is named after it.
		homeFirst bool
		// flag is the stored flag and "verified" both, "true" or "false";
		// "" where the case asserts neither (logged).
		flag string
	}{
		{name: "mixed: a pass at home and one after an edit there",
			arrange: func(x *vrFx) {
				homePass(x)
				x.edit("s", x.sibling+"/app/core.py")
				sib(x, "python -m pytest tests -q")
			},
			want:      []string{"verified - ", " after the last edit; ", " in '", "sibling-repo' after the last edit there"},
			homeFirst: true, flag: "true"},
		{name: "inferred elsewhere with no edit of its own",
			arrange: func(x *vrFx) {
				homePass(x)
				sib(x, "python -m pytest tests -q")
			},
			want:      []string{"verified - ", " after the last edit; ", "sibling-repo' in this turn"},
			homeFirst: true, flag: "true"},
		{name: "a launcher target's pass elsewhere",
			arrange: func(x *vrFx) {
				homePass(x)
				x.edit("s", x.sibling+"/app/core.py")
				sib(x, "make test")
			},
			want:      []string{"verified - ", " after the last edit; ", "make test passed in '", "sibling-repo' after the last edit there"},
			deny:      []string{" ran in ", " ran with other arguments"},
			homeFirst: true, flag: "true"},
		{name: "a script elsewhere is no check",
			arrange: func(x *vrFx) {
				homePass(x)
				x.edit("s", x.sibling+"/app/core.py")
				sib(x, "bash scripts/test.sh")
			},
			want: []string{"2 files edited; ", "no test or build is known for '", "sibling-repo' yet."},
			deny: []string{" passed in '", " ran in "}, flag: "false"},
		{name: "a pass with other arguments elsewhere",
			arrange: func(x *vrFx) {
				homePass(x)
				x.edit("s", x.sibling+"/app/core.py")
				sib(x, "pytest -q -p no:cacheprovider tests/test_core.py")
			},
			want:      []string{"verified - ", " after the last edit; ", "pytest passed in '", "sibling-repo' after the last edit there"},
			deny:      []string{" ran in ", " ran with other arguments"},
			homeFirst: true, flag: "true"},
		{name: "ran only, elsewhere",
			arrange: func(x *vrFx) {
				sib(x, "python -m pytest tests -q")
			},
			want: []string{"no edits; ", " passed in '", "sibling-repo' (call "}},
		{name: "a home check not run beside a pass elsewhere",
			arrange: func(x *vrFx) {
				x.edit("s", x.cwd+"/app/core.py")
				x.edit("s", x.sibling+"/app/core.py")
				sib(x, "python -m pytest tests -q")
			},
			want: []string{"2 files edited; ", " not run after the last edit; ", "sibling-repo' after the last edit there"},
			deny: []string{"not run after it"}, flag: "false"},
	}
	vrHistories(t, func(t *testing.T, h vrHistory) {
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				x := vrArrangedHome(t, h)
				c.arrange(x)
				v, line := x.stop("s")
				s := v.Summary
				t.Logf("MEASURE 9g %q history=%q stored_flag=%v row=%s line=%q", c.name, h, v.Snap.RecordGreen, s.Row, line)
				for _, w := range c.want {
					if !strings.Contains(line, w) {
						t.Errorf("the line lacks %q: %q", w, line)
					}
				}
				for _, d := range c.deny {
					if strings.Contains(line, d) {
						t.Errorf("the line holds %q: %q", d, line)
					}
				}
				if c.homeFirst {
					tail, named := strings.Index(line, " after the last edit; "), strings.Index(line, "sibling-repo")
					if tail < 0 || named < tail {
						t.Errorf("the start repository's greens do not lead (tail at %d, sibling at %d): %q", tail, named, line)
					}
				}
				if want := c.flag == "true"; c.flag != "" && (want != v.Snap.RecordGreen || want != vrSaysVerified(line)) {
					t.Errorf("flag %v, says verified %v; want both %v: %q", v.Snap.RecordGreen, vrSaysVerified(line), want, line)
				}
				if t.Failed() {
					x.show("s", v, line)
				}
			})
		}
	})
}

// TestS1E_T33_ARedLineGivesEachRepositoryItsOutcome is row T33's leaf 1 at
// the line (the owner's item (s); ruling 219 item 3): one repository's run
// failed and the other's passed, and the red row named the failure alone, so
// from either start folder the line gave no outcome for the repository that
// passed. Each side is a case: T33's own calls (an edit, then a pytest run
// whose exit a pipe hides, in each repository; history none, as T33's row),
// and the same with the exit shown, under both histories. The failure leads;
// the pass follows in the words of (mm): the start repository's in the usual
// words, another's by name, and a pass in the repository that holds the
// failure is not named. Controls: two failures, and one repository, whose
// lines name no pass.
// Break: drop the pass clause from the red row, put it before the failure, or
// let it name a green of a repository where a red stands.
func TestS1E_T33_ARedLineGivesEachRepositoryItsOutcome(t *testing.T) {
	piped := func(root string) string { return "cd " + root + " && python -m pytest tests -q | tail -5" }
	inSibling := func(x *vrFx, command string) string { return "cd " + x.sibling + " && " + command }
	cases := []struct {
		name    string
		arrange func(x *vrFx)
		// want is fragments the line holds in this order.
		want []string
		deny []string
		// noneOnly: T33's own calls, judged as T33's row is, under history
		// none; with the home command established the home run is another
		// gate's.
		noneOnly bool
	}{
		{name: "started in the repository that passed, as T33",
			arrange: func(x *vrFx) {
				x.edit("s", x.cwd+"/app/core.py")
				x.bash("s", piped(x.cwd), vrPass)
				x.edit("s", x.sibling+"/app/core.py")
				x.bash("s", piped(x.sibling), vrFail)
			},
			want:     []string{"2 files edited; ", " failed in '", "sibling-repo' after the last edit there (call ", "; ", " passed after the last edit"},
			noneOnly: true},
		{name: "started in the repository that failed, as T33",
			arrange: func(x *vrFx) {
				x.edit("s", x.sibling+"/app/core.py")
				x.bash("s", piped(x.sibling), vrPass)
				x.edit("s", x.cwd+"/app/core.py")
				x.bash("s", piped(x.cwd), vrFail)
			},
			want:     []string{"2 files edited; ", " failed after the last edit (call ", "; ", " passed in '", "sibling-repo' after the last edit there"},
			noneOnly: true},
		{name: "the start repository exited 1 and the sibling passed",
			arrange: func(x *vrFx) {
				x.edit("s", x.cwd+"/app/core.py")
				x.bashFail("s", vrHomeCmd, vrFail)
				x.edit("s", x.sibling+"/app/core.py")
				x.bash("s", inSibling(x, "python -m pytest tests -q"), vrPass)
			},
			want: []string{"2 files edited; ", " exited 1 after the last edit (call ", "; ", " passed in '", "sibling-repo' after the last edit there"}},
		{name: "the sibling exited 1 and the start repository passed",
			arrange: func(x *vrFx) {
				x.edit("s", x.cwd+"/app/core.py")
				x.bash("s", vrHomeCmd, vrPass)
				x.edit("s", x.sibling+"/app/core.py")
				x.bashFail("s", inSibling(x, "python -m pytest tests -q"), vrFail)
			},
			want: []string{"2 files edited; ", " exited 1 in '", "sibling-repo' after the last edit there (call ", "; ", " passed after the last edit"}},
		{name: "control: both repositories failed",
			arrange: func(x *vrFx) {
				x.edit("s", x.cwd+"/app/core.py")
				x.bashFail("s", vrHomeCmd, vrFail)
				x.edit("s", x.sibling+"/app/core.py")
				x.bashFail("s", inSibling(x, "python -m pytest tests -q"), vrFail)
			},
			// Which failure leads is the snapshot's order; both are named.
			want: []string{"2 files edited; ", " exited 1", "; also ", " exited 1"},
			deny: []string{" passed"}},
		{name: "control: one repository, its run failed",
			arrange: func(x *vrFx) {
				x.edit("s", x.cwd+"/app/core.py")
				x.bashFail("s", vrHomeCmd, vrFail)
			},
			want: []string{"1 file edited; ", " exited 1 after the last edit (call "},
			deny: []string{" passed", "sibling-repo"}},
		{name: "a pass beside the failure in its own repository is not named",
			arrange: func(x *vrFx) {
				x.edit("s", x.cwd+"/app/core.py")
				x.bash("s", vrHomeCmd, vrPass)
				x.edit("s", x.sibling+"/app/core.py")
				x.bash("s", inSibling(x, "make test"), vrPass)
				x.bashFail("s", inSibling(x, "python -m pytest tests -q"), vrFail)
			},
			want: []string{"2 files edited; ", " exited 1 in '", "sibling-repo' after the last edit there (call ", "; ", " passed after the last edit"},
			deny: []string{"make test passed"}},
	}
	vrHistories(t, func(t *testing.T, h vrHistory) {
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				if c.noneOnly && h != vrNone {
					t.Skip("T33's own calls are judged under history none, as its row is")
				}
				x := vrArrangedHome(t, h)
				c.arrange(x)
				v, line := x.stop("s")
				t.Logf("MEASURE T33L1 %q history=%q stored_flag=%v row=%s line=%q", c.name, h, v.Snap.RecordGreen, v.Summary.Row, line)
				at := 0
				for _, w := range c.want {
					j := strings.Index(line[at:], w)
					if j < 0 {
						t.Errorf("the line lacks %q after byte %d: %q", w, at, line)
						break
					}
					at += j + len(w)
				}
				for _, d := range c.deny {
					if strings.Contains(line, d) {
						t.Errorf("the line holds %q: %q", d, line)
					}
				}
				if v.Snap.RecordGreen || vrSaysVerified(line) {
					t.Errorf("a failed run: flag %v, says verified %v; want both false: %q", v.Snap.RecordGreen, vrSaysVerified(line), line)
				}
				if t.Failed() {
					x.show("s", v, line)
				}
			})
		}
	})
}
