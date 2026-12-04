package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// TestS1Measure_TheStoredFlagBesideTheLine is ruling 185 item 5's measure:
// cases A to F of ruling 185 item 3, E with and without a row off the turn,
// and a clean control, each through the real hooks and the Stop composition
// (vrFx.stop), under both histories. Each logs the stored flag beside the
// line the person reads, and holds the rule the verify table holds
// (TestS1_TheFlagAndTheLineGiveOneAnswer): the flag and the line give one
// answer, except where the flag is false only for an earlier turn's cause
// that is not a red, in a repository the turn did not write in (C and F),
// whose line names neither other repository. D was such an exception until
// commit 2's S5 and now leads: its line names the repository and is not
// verified (ruling 185 item 3, ruling 183 item 5). The
// sibling repository plays lib where a check is known there; bare-repo, a
// work tree with no manifest, plays it where none is.
func TestS1Measure_TheStoredFlagBesideTheLine(t *testing.T) {
	sibRun := func(x *vrFx, output string) { // pytest in the sibling, its exit status visible
		x.bash("s", "cd "+x.sibling+" && python -m pytest tests -q", output)
	}
	sibFail := func(x *vrFx) {
		x.bashFail("s", "cd "+x.sibling+" && python -m pytest tests -q", vrFail)
	}
	bare := func(x *vrFx) string { return vrRepo(t, filepath.Dir(x.cwd), "bare-repo") }
	homeTurn := func(x *vrFx) { // the turn's own home edit and pass
		x.edit("s", x.cwd+"/app/core.py")
		x.bash("s", vrHomeCmd, vrPass)
	}
	later := func(x *vrFx) { // an earlier turn's Stop, then turn p2 at home
		x.stop("s")
		x.prompt = "p2"
		homeTurn(x)
	}
	type kase struct {
		name      string
		arrange   func(x *vrFx)
		exception bool   // the flag may be false beside a green line
		names     string // a repository the line must name, "" for none
		unchecked bool   // the S1 row: no test or build is known for bare-repo
		files     string // the S1 row's count, every file the turn edited
	}
	cases := []kase{
		{name: "A-counted-row-on-the-turn-in-lib-not-green", names: "sibling-repo",
			arrange: func(x *vrFx) { homeTurn(x); x.siblingRun("s", "") }},
		{name: "B-earlier-turn-counted-red-in-lib", names: "sibling-repo",
			arrange: func(x *vrFx) { x.edit("s", x.sibling+"/app/core.py"); sibFail(x); later(x) }},
		{name: "C-earlier-turn-masked-row-in-lib", exception: true,
			arrange: func(x *vrFx) { x.siblingRun("s", ""); later(x) }},
		{name: "D-earlier-turn-row-in-lib-stale-after-an-edit", names: "sibling-repo",
			arrange: func(x *vrFx) { sibRun(x, vrPass); x.edit("s", x.sibling+"/app/core.py"); later(x) }},
		{name: "E-turn-wrote-where-no-check-is-known-no-row-off-the-turn", names: "bare-repo", unchecked: true, files: "2 files edited; ",
			arrange: func(x *vrFx) { x.edit("s", bare(x)+"/notes.txt"); homeTurn(x) }},
		{name: "E-turn-wrote-where-no-check-is-known-a-row-off-the-turn", names: "bare-repo", unchecked: true, files: "2 files edited; ",
			arrange: func(x *vrFx) {
				sibRun(x, vrPass)
				x.stop("s")
				x.prompt = "p2"
				x.edit("s", bare(x)+"/notes.txt")
				homeTurn(x)
			}},
		{name: "E-S1-only-the-bare-edit-home-pass-this-turn", names: "bare-repo", unchecked: true, files: "1 file edited; ",
			arrange: func(x *vrFx) { x.edit("s", bare(x)+"/notes.txt"); x.bash("s", vrHomeCmd, vrPass) }},
		{name: "E-S1-only-the-bare-edit-home-pass-earlier-turn", names: "bare-repo", unchecked: true, files: "1 file edited; ",
			arrange: func(x *vrFx) {
				homeTurn(x)
				x.stop("s")
				x.prompt = "p2"
				x.edit("s", bare(x)+"/notes.txt")
			}},
		{name: "F-earlier-turn-wrote-where-no-check-is-known", exception: true,
			arrange: func(x *vrFx) { x.edit("s", bare(x)+"/notes.txt"); later(x) }},
		{name: "control-home-edit-and-pass", arrange: homeTurn},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			vrHistories(t, func(t *testing.T, h vrHistory) {
				x := vrArrangedHome(t, h)
				c.arrange(x)
				v, line := x.stop("s")
				s := v.Summary
				root, has := s.Unchecked()
				t.Logf("MEASURE %s history=%q stored_flag=%v row=%s findings=%d unchecked=%q line=%q",
					c.name, h, v.Snap.RecordGreen, s.Row, s.Findings, root, line)
				lineGreen := s.Row == verify.RowVerified || s.Row == verify.RowFindings && s.Findings == 0
				if vrSaysVerified(line) != (s.Row == verify.RowVerified) {
					t.Errorf("row %s, but the line says verified %v: %q", s.Row, vrSaysVerified(line), line)
				}
				switch {
				case c.exception:
					if v.Snap.RecordGreen || !lineGreen {
						t.Errorf("flag %v, line green %v; want a false flag beside a green line", v.Snap.RecordGreen, lineGreen)
					}
					for _, other := range []string{"sibling-repo", "bare-repo"} {
						if strings.Contains(line, other) {
							t.Errorf("the line names %s, a repository the turn did not write in: %q", other, line)
						}
					}
				case v.Snap.RecordGreen != lineGreen:
					t.Errorf("two answers: flag %v, line green %v (row %s): %q", v.Snap.RecordGreen, lineGreen, s.Row, line)
				}
				if c.names != "" && !strings.Contains(line, c.names) {
					t.Errorf("the line does not name %s: %q", c.names, line)
				}
				if has != c.unchecked || c.unchecked && !strings.Contains(line, c.files+"no test or build is known for ") {
					t.Errorf("Unchecked() %q %v, want %v, with S1's words on the line: %q", root, has, c.unchecked, line)
				}
			})
		})
	}
}
