package learn

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/episode"
)

// raisedByScan is what RaisedAgain counts, a pull request at a time over every
// record: the first review record of each that names a commit says which commit
// it is asked by.
func raisedByScan(e SourceEpisode, recs []SourceRecord) int {
	n, seen := 0, map[string]bool{}
	for _, r := range recs {
		pr := prOf(r.ID)
		if r.Source != "review" || r.Commit == "" || pr == prOf(e.ID) || seen[pr] {
			continue
		}
		seen[pr] = true
		if SourceRecurrence(e.Key, []string{r.Commit}, recs) == RecurrencePresent {
			n++
		}
	}
	return n
}

// TestW10C_RaisedAgainAnswersAsTheScan (M6): the count is the scan's for every
// finding of a mixed fixture: commits shared, short, absent and no hex, pull
// requests linked from git, words and scopes that differ.
func TestW10C_RaisedAgainAnswersAsTheScan(t *testing.T) {
	words := []string{"Missing null check before dereferencing session", "Rename this variable to match the style guide", "1 2 3",
		"Close the file on the error path", "Quote the shell argument", "Hold the lock across both writes", "Say what the caller must do"}
	commits := []string{shaA, shaA[:9], shaA[:7] + "0000", "", "nothex"}
	for i := range 25 {
		commits = append(commits, fmt.Sprintf("%07x", 0xabc0000+i))
	}
	paths := []string{"svc/auth/a.py", "svc/auth/b.go", "web/x.py", "svc/y.py"}
	var recs []SourceRecord
	for i := range 90 {
		r := finding(fmt.Sprintf("pr-%d#%d", i%41, i), commits[i%len(commits)], words[i%len(words)], paths[i%len(paths)])
		if i%4 == 0 {
			r.Paths = append(r.Paths, paths[(i/4)%len(paths)])
		}
		recs = append(recs, r)
		if i%9 == 0 {
			recs = append(recs, rec("git", fmt.Sprintf("g%d", i), "2026-10-08T00:00:00Z", func(r *SourceRecord) {
				r.Commit, r.Links = commits[(i/9)%len(commits)], []string{fmt.Sprintf("pr:pr-%d", i%47)}
			}))
		}
	}
	x := NewSourceIndex(recs)
	again, counts, asked := x.RaisedAgain(), map[int]bool{}, 0
	for _, e := range x.Episodes() {
		if e.Key.Kind != episode.ReviewFinding {
			continue
		}
		want := raisedByScan(e, recs)
		counts[want] = true
		asked++
		if got := again(e); got != want {
			t.Errorf("%s: %d other pull requests, the scan says %d", e.ID, got, want)
		}
	}
	if asked < 40 || len(counts) < 3 {
		t.Errorf("premise: %d findings and the counts %v, want many and several", asked, counts)
	}
}

// TestW10C_RaisedAgainIsNotCubic (M6): SourceMaxRecords comments on one commit,
// each on a pull request of its own, in one set of words or each in its own. The
// time is held to a bound far over the work, which a cube of the records, or
// the records of a commit for each finding and pull request, does not come near.
func TestW10C_RaisedAgainIsNotCubic(t *testing.T) {
	word := func(i int) string { // letters alone: a fingerprint drops the digits
		var b strings.Builder
		for ; i > 0; i /= 26 {
			b.WriteByte(byte('a' + i%26))
		}
		return "zq" + b.String()
	}
	for name, c := range map[string]struct {
		text func(int) string
		want int
	}{
		"one set of words": {func(int) string { return "Missing null check before dereferencing session" }, SourceMaxRecords - 1},
		"each its own":     {func(i int) string { return "Missing " + word(i) + " check before dereferencing session" }, 0},
	} {
		recs := make([]SourceRecord, SourceMaxRecords)
		for i := range recs {
			recs[i] = finding(fmt.Sprintf("pr-%d#a", i), shaA, c.text(i), "svc/a/x.py")
		}
		start := time.Now()
		x := NewSourceIndex(recs)
		again, eps := x.RaisedAgain(), x.Episodes()
		if len(eps) != len(recs) {
			t.Fatalf("%s: premise: %d findings of %d records", name, len(eps), len(recs))
		}
		for _, e := range eps {
			// Each pull request is asked by the one commit, which every other's
			// comments are on, so a finding raised once is raised on them all.
			if got := again(e); got != c.want && got != SourceMaxRecords-1 {
				t.Fatalf("%s: %s is raised again on %d, want %d", name, e.ID, got, c.want)
			}
		}
		if d := time.Since(start); d > 20*time.Second {
			t.Errorf("%s: %v for %d records", name, d, len(recs))
		}
	}
}

// TestW10C_ThePooledFloorCountsTwoArmedRepositories (L1): the stratified
// estimate reads the repositories with both arms alone, so developers of a
// repository with one do not make up its floor. Break: hold the floor against
// every cluster, and an interval that rests on two people is given.
func TestW10C_ThePooledFloorCountsTwoArmedRepositories(t *testing.T) {
	obs := apart(2, 2)
	for i := range 6 {
		obs = append(obs, plant("L1", ModePreventive, ArmHoldout, fmt.Sprintf("h%d", i), "held", 10, 4)...)
		obs = append(obs, plant("L1", ModePreventive, ArmTreated, fmt.Sprintf("t%d", i), "treated", 10, 1)...)
	}
	if n := armDevelopers(clusters(obs)); n < MinDevelopers {
		t.Fatalf("premise: %d developers in the smaller arm, want the floor met by all of them", n)
	}
	if iv := Bootstrap(obs, true, LookAlpha); iv.OK {
		t.Errorf("two developers in the one repository with both arms gave %+v", iv)
	}
	if iv := Bootstrap(obs, false, LookAlpha); !iv.OK {
		t.Error("the plain difference reads every pair, and gave no interval")
	}
	// Repositories with one arm change nothing of an interval that has its floor.
	both := apart(8, 2)
	if got, want := Bootstrap(append(both, obs[len(apart(2, 2)):]...), true, LookAlpha), Bootstrap(both, true, LookAlpha); !want.OK || got != want {
		t.Errorf("with one-armed repositories beside them %+v, without %+v", got, want)
	}
}

// TestW10C_ALostLessonsFileIsNotWrittenBackEmpty (L4, M5): with lessons.json
// gone, null or holding none, active.json is the last copy of the approved
// lessons, so the ledger is refused and no file is changed, for a reader and a
// verb alike. The refusal names the file and how to go on, as that of one that
// does not parse does. Break: quarantine it as empty, and active.json is
// written over.
func TestW10C_ALostLessonsFileIsNotWrittenBackEmpty(t *testing.T) {
	write := func(text string) func(string) error {
		return func(p string) error { return os.WriteFile(p, []byte(text), 0o600) }
	}
	for name, harm := range map[string]func(string) error{
		"gone": os.Remove, "null": write("null"), "an empty object": write("{}"), "no rows": write(`{"schema":"lessons/1","lessons":[]}`),
		"empty": write(""), "cut short": func(p string) error { return os.Truncate(p, 30) },
	} {
		root := t.TempDir()
		l := open(t, root, t0)
		importText(t, l, twoLessons)
		if err := l.Approve("npm-ci", t1); err != nil {
			t.Fatal(err)
		}
		if err := l.Save(); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(l.dir, FileLessons)
		if err := harm(path); err != nil {
			t.Fatal(err)
		}
		before := snapshotTree(t, root)
		_, werr := Open(root, project, t1)
		_, rerr := OpenReadOnly(root, project)
		for verb, err := range map[string]error{"Open": werr, "OpenReadOnly": rerr} {
			if err == nil {
				t.Errorf("%s: %s took the ledger", name, verb)
				continue
			}
			for _, want := range []string{path, "nothing was written", "backup", "aside", FileActive} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("%s: %s's refusal %q does not say %q", name, verb, err, want)
				}
			}
		}
		if after := snapshotTree(t, root); !strings.Contains(after, FileActive) || dropLock(after) != dropLock(before) {
			t.Errorf("%s: the refused open changed the store:\n--- before\n%s\n--- after\n%s", name, before, after)
		}
		// The way on that the refusal names.
		if err := os.Rename(l.dir, l.dir+".aside"); err != nil {
			t.Fatal(err)
		}
		if ls := open(t, root, t1).Lessons(); len(ls) != 0 {
			t.Errorf("%s: moved aside, the ledger holds %+v", name, ls)
		}
	}
	// A ledger that approved nothing has nothing in active.json to lose.
	root := t.TempDir()
	l := open(t, root, t0)
	importText(t, l, twoLessons)
	if err := l.Save(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(l.dir, FileLessons)); err != nil {
		t.Fatal(err)
	}
	if got, err := Open(root, project, t1); err != nil || !got.Quarantined {
		t.Errorf("nothing approved: %v, want the quarantine", err)
	}
}

// dropLock is a snapshot without the lock file, which an open takes.
func dropLock(tree string) string {
	var out []string
	for _, line := range strings.Split(tree, "\n") {
		if !strings.Contains(line, FileLock+" ") {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}
