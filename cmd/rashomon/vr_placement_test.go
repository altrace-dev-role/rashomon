package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// Part 9 rows T46, T49 and T50: where a shell line's write is placed. The
// covering rule reads a relative path as the folder its call ran in
// (internal/verify/cover.go, covers): a relative path that climbs out ("../")
// is not placed and no gate covers it, a relative path in the folder above its
// worktrees runs into the worktree's gate, and a write under no git repository
// and outside the start folder has no project at all (noProject).

// TestVR_T46_RelativeWriteIntoASiblingIsNeverSilent: from the home folder one
// shell line writes ../sibling-repo/app/new.py with no cd, and nothing runs
// anywhere (T46, any history; FAILS today, derived by the director). The write
// is counted in the sibling and the line names it, or, where the record cannot
// place it, the turn never reads "verified" alone. Never silence.
func TestVR_T46_RelativeWriteIntoASiblingIsNeverSilent(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArrangedHome(t, h)
		target := x.sibling + "/app/new.py"
		rel, err := filepath.Rel(x.cwd, target)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(rel, "../") {
			t.Fatalf("arrangement: the line writes %q, which does not climb out of the home folder", rel)
		}
		x.run("s", vrCall{tool: "Bash", input: lwBash("echo x >> " + rel), effect: x.appends(target, "x\n")})
		v, line := x.stop("s")
		x.show("s", v, line)
		if strings.TrimSpace(line) == "" {
			t.Errorf("history %q: the end line is silent after a write into another repository", h)
		}
		if !strings.Contains(line, "sibling-repo") && vrSaysVerified(line) {
			t.Errorf("history %q: the line neither names the sibling repository nor withholds verified; line:\n%s", h, line)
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
