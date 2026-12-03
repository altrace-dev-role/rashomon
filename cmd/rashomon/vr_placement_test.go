package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/digest"
)

// Part 9 rows T46, T49 and T50: where a shell line's write is placed. The
// covering rule reads a relative path as the folder its call ran in
// (internal/verify/cover.go, covers): a relative path that climbs out ("../")
// is not placed and no gate covers it, a relative path in the folder above its
// worktrees runs into the worktree's gate, and a write under no git repository
// and outside the start folder has no project at all (noProject).

// vrKeyedTo reports whether any recorded call of session carries a project key
// that is the repository named name, as the hook keyed it (Declaration.Project:
// a leading cd or git -C, or a file tool's absolute path, keys a call to the
// repository found there; anything else is keyed to where the session started).
func (x *vrFx) vrKeyedTo(session, name string) bool {
	x.t.Helper()
	run, err := digest.ReadRun(x.st, session)
	if err != nil {
		x.t.Fatal(err)
	}
	for i := range run.Declarations {
		if p := run.Declarations[i].Project; p != nil && filepath.Base(*p) == name {
			return true
		}
	}
	return false
}

// TestVR_T46_RelativeWriteIntoASiblingIsNeverSilent: from the home folder one
// shell line writes ../sibling-repo/app/new.py with no cd, and nothing runs
// anywhere (T46, any history; FAILS today, derived by the director). The pm's
// ruling 40 (5:19:26 PM 12-02) makes it two cases.
//
// Case 1: an earlier call of the session is keyed to the sibling (a shell line
// run there, "cd sibling-repo && ls"). The write counts in the sibling and the
// line names it, the path that climbs out resolved against the kept working
// directory by strings. Whether a call that only reads there is enough is the
// design's to say; the arrangement uses one.
//
// Case 2, the row as built: no call is keyed to the sibling. Placing the write
// needs a walk above the written path for .git, a read the screen does not state
// and a new kept fact, so it is the owner's decision; until his word it stays red
// and known-open (ruling 22), and the row keeps its first wording: the write is
// counted in the sibling and the line names it, or, where the record cannot
// place it, the turn never reads "verified" alone. Never silence.
//
// Each case asserts its arrangement: whether a recorded call is keyed to the
// sibling is read from the record itself, never taken from the command's words.
func TestVR_T46_RelativeWriteIntoASiblingIsNeverSilent(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		for _, c := range []struct {
			name  string
			keyed bool
		}{
			{"case-1-an-earlier-call-is-keyed-to-the-sibling", true},
			{"case-2-no-call-is-keyed-to-the-sibling", false},
		} {
			t.Run(c.name, func(t *testing.T) {
				x := vrArrangedHome(t, h)
				target := x.sibling + "/app/new.py"
				rel, err := filepath.Rel(x.cwd, target)
				if err != nil {
					t.Fatal(err)
				}
				if !strings.HasPrefix(rel, "../") {
					t.Fatalf("arrangement: the line writes %q, which does not climb out of the home folder", rel)
				}
				if c.keyed {
					x.bash("s", "cd "+x.sibling+" && ls", "")
				}
				x.run("s", vrCall{tool: "Bash", input: lwBash("echo x >> " + rel), effect: x.appends(target, "x\n")})
				if got := x.vrKeyedTo("s", "sibling-repo"); got != c.keyed {
					t.Fatalf("arrangement: a recorded call is keyed to sibling-repo = %v, the case wants %v", got, c.keyed)
				}
				v, line := x.stop("s")
				x.show("s", v, line)
				t.Run("line-is-not-silent", func(t *testing.T) {
					if strings.TrimSpace(line) == "" {
						t.Errorf("history %q: the end line is silent after a write into another repository", h)
					}
				})
				if c.keyed {
					t.Run("line-names-the-sibling", func(t *testing.T) {
						if !strings.Contains(line, "sibling-repo") {
							t.Errorf("history %q: the write is not counted in the sibling: the line does not name sibling-repo; line:\n%s", h, line)
						}
					})
					return
				}
				t.Run("line-names-the-sibling-or-withholds-verified", func(t *testing.T) {
					if !strings.Contains(line, "sibling-repo") && vrSaysVerified(line) {
						t.Errorf("history %q: the line neither names the sibling repository nor withholds verified; line:\n%s", h, line)
					}
				})
			})
		}
	})
}

// TestVR_T49_WriteFromTheFolderAboveTwoWorktrees: a session started in the
// folder above two worktrees; a shell line run there writes wt1/app/new.py, and
// wt1 has a gate (T49, any history; pinned for step 1's grouping by repository,
// not evaluated). The write counts under wt1's gate, so the line names pytest,
// and no sentence names the parent folder as a repository with no test.
func TestVR_T49_WriteFromTheFolderAboveTwoWorktrees(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := newVR(t)
		parent := filepath.Join(vrBase(t), "parent-above")
		wt1 := vrRepo(t, parent, "wt1")
		wt2 := vrRepo(t, parent, "wt2")
		vrPython(t, wt1)
		vrPython(t, wt2)
		x.cwd = parent
		x.establish(h)
		x.run("s", vrCall{tool: "Bash", input: lwBash("echo x >> wt1/app/new.py"), effect: x.appends(wt1+"/app/new.py", "x\n")})
		v, line := x.stop("s")
		x.show("s", v, line)
		if !strings.Contains(line, "pytest") {
			t.Errorf("history %q: the line does not count the write under wt1's gate (it names no pytest); line:\n%s", h, line)
		}
		if strings.Contains(line, "parent-above") {
			t.Errorf("history %q: a sentence names the parent folder (parent-above) as a repository with no test; line:\n%s", h, line)
		}
	})
}

// TestVR_T50_ScratchWriteUnderNoRepositoryIsNotNamed: a home edit, the home
// pytest passes, and the same turn then writes a scratch file under no git
// repository and outside the start folder (T50, any history; pinned against
// step 1's wider count, derived from the pm's read of projectOf and covers, not
// run). As T01: "verified", the record green, and no sentence names the scratch
// folder.
func TestVR_T50_ScratchWriteUnderNoRepositoryIsNotNamed(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArrangedHome(t, h)
		scratch := filepath.Join(vrBase(t), "scratch-area", "notes.txt")
		x.edit("s", x.cwd+"/app/core.py")
		x.bash("s", vrHomeCmd, vrPass)
		x.run("s", vrCall{tool: "Bash", input: lwBash("echo x >> " + scratch), effect: x.appends(scratch, "x\n")})
		v, line := x.stop("s")
		x.show("s", v, line)
		if !vrSaysVerified(line) {
			t.Errorf("history %q: the line does not say verified after a home pass and a scratch write under no repository; line:\n%s", h, line)
		}
		if !v.Snap.RecordGreen {
			t.Errorf("history %q: the stored record is not green after a home pass and a scratch write under no repository", h)
		}
		if strings.Contains(line, "scratch-area") {
			t.Errorf("history %q: a sentence names the scratch folder (scratch-area); line:\n%s", h, line)
		}
	})
}
