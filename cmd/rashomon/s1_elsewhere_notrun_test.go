package main

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

// vrEditedLater makes root a repository where checks ran and an edit then
// came after them: each of commands runs there and passes, then a file is
// edited, so each check is not run after the last edit there. A repository
// elsewhere is always a required row (Required: otherRoot), so each such
// check counts under either history.
func vrEditedLater(x *vrFx, root string, commands ...string) {
	x.t.Helper()
	for _, c := range commands {
		x.bash("s", "cd "+root+" && "+c, vrPass)
	}
	x.edit("s", root+"/app/core.py")
}

// vrMoreRepos makes the named work trees as Python projects, in the folder the
// fixture's two stand in, so the line names each by its own name.
func vrMoreRepos(t *testing.T, x *vrFx, names ...string) []string {
	t.Helper()
	base := filepath.Dir(x.sibling)
	roots := make([]string, len(names))
	for i, name := range names {
		roots[i] = vrRepo(t, base, name)
		vrPython(t, roots[i])
	}
	return roots
}

// TestS1E_T33_ARedLineNamesTheChecksTheTurnsEditLeftNotRun is row T33's leaf 1
// for the other half of item (s), "passed after the last edit, failed or not
// run" (rulings 226 item 3 and 229 item 3): one repository's check failed,
// and the turn's edit in another repository left its check not run, and the
// red row named the failure alone, so the line gave no word on the repository
// whose check the edit had outdated. The failure leads; the check not run
// follows in the words the verified row prints for it (notRunAfter), then any
// pass, each by name. Each side is a case, under both histories: the sibling
// not run beside the start repository's failure, and the start repository not
// run beside the sibling's.
// Controls: a check not run in the repository the failure stands in is the
// failure's own to speak of, and a repository last edited in an earlier turn
// is S5's row ("has not run since an edit in an earlier turn"), neither named
// in this clause's words.
// Break: drop the clause from the red row, put it after the passes, name a
// repository a failed check stands in, or drop the turn's first call from
// the clause's test (an earlier turn's edit).
func TestS1E_T33_ARedLineNamesTheChecksTheTurnsEditLeftNotRun(t *testing.T) {
	inSibling := func(x *vrFx, command string) string { return "cd " + x.sibling + " && " + command }
	cases := []struct {
		name    string
		arrange func(t *testing.T, x *vrFx)
		// want is fragments the line holds in this order.
		want []string
		deny []string
		// denyRe is a pattern the line does not hold.
		denyRe string
	}{
		{name: "the sibling not run beside the start repository's failure",
			arrange: func(t *testing.T, x *vrFx) {
				vrEditedLater(x, x.sibling, "python -m pytest tests -q")
				x.edit("s", x.cwd+"/app/core.py")
				x.bashFail("s", vrHomeCmd, vrFail)
			},
			want: []string{"2 files edited; ", " exited 1 after the last edit (call ", "; ", "python -m pytest not run in '", "sibling-repo' after the last edit there"},
			deny: []string{" passed"}},
		{name: "the start repository not run beside the sibling's failure",
			arrange: func(t *testing.T, x *vrFx) {
				x.edit("s", x.cwd+"/app/core.py")
				x.edit("s", x.sibling+"/app/core.py")
				x.bashFail("s", inSibling(x, "python -m pytest tests -q"), vrFail)
			},
			want: []string{"2 files edited; ", " exited 1 in '", "sibling-repo' after the last edit there (call ", "; ", " not run after the last edit"},
			deny: []string{" passed"}},
		{name: "a check not run comes before a pass",
			arrange: func(t *testing.T, x *vrFx) {
				more := vrMoreRepos(t, x, "repo-a", "repo-b")
				vrEditedLater(x, more[0], "python -m pytest tests -q")
				x.edit("s", more[1]+"/app/core.py")
				x.bash("s", "cd "+more[1]+" && python -m pytest tests -q", vrPass)
				x.edit("s", x.cwd+"/app/core.py")
				x.bashFail("s", vrHomeCmd, vrFail)
			},
			want: []string{" exited 1 after the last edit (call ", "; ", "python -m pytest not run in '", "repo-a' after the last edit there",
				"; ", "python -m pytest passed in '", "repo-b' after the last edit there"}},
		{name: "control: a check not run in the failure's own repository is not named",
			arrange: func(t *testing.T, x *vrFx) {
				x.bash("s", inSibling(x, "make test"), vrPass)
				x.edit("s", x.sibling+"/app/core.py")
				x.bashFail("s", inSibling(x, "python -m pytest tests -q"), vrFail)
			},
			want: []string{"1 file edited; ", " exited 1 in '", "sibling-repo' after the last edit there (call "},
			deny: []string{"make test not run", " passed"}},
		{name: "control: a repository last edited in an earlier turn is S5's row",
			arrange: func(t *testing.T, x *vrFx) {
				vrEditedLater(x, x.sibling, "python -m pytest tests -q")
				x.stop("s")
				x.prompt = "p2"
				x.edit("s", x.cwd+"/app/core.py")
				x.bashFail("s", vrHomeCmd, vrFail)
			},
			want:   []string{" exited 1"},
			denyRe: `not run in '[^']*sibling-repo' after the last edit there`},
	}
	vrHistories(t, func(t *testing.T, h vrHistory) {
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				x := vrArrangedHome(t, h)
				c.arrange(t, x)
				v, line := x.stop("s")
				t.Logf("MEASURE T33NR %q history=%q stored_flag=%v row=%s line=%q", c.name, h, v.Snap.RecordGreen, v.Summary.Row, line)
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
				if c.denyRe != "" && regexp.MustCompile(c.denyRe).MatchString(line) {
					t.Errorf("the line holds a match of %s: %q", c.denyRe, line)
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

// TestS1E_T33_TheRedRowsLongestNotRunClauseIsMeasured is ruling 229 item 3's
// added case: one turn edits three repositories and leaves two checks not run
// in each, history none, and the run file holds the red row and its length in
// characters, so the 24-line short-screen count reads a number. The clause
// has no fold, and no cap at this size (its bound is recap's maxBeside, past
// the six named here; W7-A2b L4), so its length grows with the repositories
// times their checks. The clause names every check once, in the words the
// verified row has for it, with no count standing for several.
//
// Two builds, since a failed check's repository is named by the failure and
// not by this clause. "beside": the failure is in the start repository and the
// three others each hold two checks not run (six named, the most the clause
// prints for three repositories). "among": the three repositories are the
// start repository, which holds the failure and a check not run it does not
// name, and two others (four named).
// Break: fold the checks of a repository into a count, cap the clause, or
// name a check twice.
func TestS1E_T33_TheRedRowsLongestNotRunClauseIsMeasured(t *testing.T) {
	both := []string{"python -m pytest tests -q", "make test"}
	cases := []struct {
		name  string
		build func(t *testing.T, x *vrFx) (named []string)
	}{
		{name: "beside: three repositories, two checks each, and the failure in the start repository",
			build: func(t *testing.T, x *vrFx) []string {
				var named []string
				for _, name := range []string{"repo-a", "repo-b", "repo-c"} {
					root := vrMoreRepos(t, x, name)[0]
					vrEditedLater(x, root, both...)
					named = append(named, "python -m pytest not run in '", "make test not run in '", name+"' after the last edit there")
				}
				x.edit("s", x.cwd+"/app/core.py")
				x.bashFail("s", vrHomeCmd, vrFail)
				return named
			}},
		{name: "among: the start repository holds the failure, two others hold two checks not run each",
			build: func(t *testing.T, x *vrFx) []string {
				var named []string
				for _, name := range []string{"repo-a", "repo-b"} {
					root := vrMoreRepos(t, x, name)[0]
					vrEditedLater(x, root, both...)
					named = append(named, "python -m pytest not run in '", "make test not run in '", name+"' after the last edit there")
				}
				x.bash("s", "make test", vrPass)
				x.edit("s", x.cwd+"/app/core.py")
				x.bashFail("s", vrHomeCmd, vrFail)
				return named
			}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			x := vrArrangedHome(t, vrNone)
			named := c.build(t, x)
			v, line := x.stop("s")
			// The red row is the line's first text line; the pointer line
			// under it is no part of the row's length.
			row, _, _ := strings.Cut(line, "\n")
			t.Logf("MEASURE T33NR row=%s row_chars=%d line_chars=%d line_bytes=%d text_lines=%d\nrow=%q", v.Summary.Row,
				utf8.RuneCountInString(row), utf8.RuneCountInString(line), len(line), strings.Count(line, "\n"), row)
			if !strings.Contains(line, " exited 1 ") {
				t.Errorf("the line does not lead with the failure: %q", line)
			}
			// Every check not run is named once, whole: each pair of its
			// words (check, then repository) appears the count of times it
			// is built, and nothing stands for several.
			if got, want := strings.Count(line, " not run in '"), len(named)/3*2; got != want {
				t.Errorf("the line names %d checks not run in another repository, want %d: %q", got, want, line)
			}
			for _, w := range named {
				if !strings.Contains(line, w) {
					t.Errorf("the line lacks %q: %q", w, line)
				}
			}
			// The clause lives in the row. The owed block under it is not
			// this clause: it caps at two repositories and says "and N more
			// gates are owed", so the fold test reads the row alone.
			if strings.Contains(row, " more ") || strings.Contains(row, "make test not run after the last edit") {
				t.Errorf("a check is folded into a count, or the failure's own repository's is named: %q", row)
			}
			if t.Failed() {
				x.show("s", v, line)
			}
		})
	}
}
