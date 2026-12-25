package knowledge

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/secretshape"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// Full commit ids of the two lengths git writes, assembled for the scanners.
var (
	fullSHA = "9f2c1d4e5a6b7c8d9e0f" + "1a2b3c4d5e6f70819293"
	longSHA = fullSHA + "0a1b2c3d4e5f" + "60718293a4b5"
)

// TestW10_CutCommitSHAs: a full commit id is cut only directly after a word
// that names a commit, and only where it is the whole run. "commit" and a space
// is the verb too, so it counts only in the words git writes (M1). Break: cut
// every run of 40, and a bare key passes the screen; take "commit " alone, and
// "never commit KEY" does.
func TestW10_CutCommitSHAs(t *testing.T) {
	for in, want := range map[string]string{
		"This reverts commit " + fullSHA + ".":                   "This reverts commit 9f2c1d4.",
		"x, reversing\nchanges made to " + fullSHA + ".":         "x, reversing\nchanges made to 9f2c1d4.",
		"commit:" + fullSHA:                                      "commit:9f2c1d4",
		"https://host/x/y/commit/" + fullSHA + "#L1":             "https://host/x/y/commit/9f2c1d4#L1",
		"(cherry picked from commit " + fullSHA + ")":            "(cherry picked from commit 9f2c1d4)",
		"broken in commit " + longSHA:                            "broken in commit 9f2c1d4",
		"in commit " + fullSHA + ", in commit " + fullSHA:        "in commit 9f2c1d4, in commit 9f2c1d4",
		"in commit " + fullSHA[:7]:                               "in commit " + fullSHA[:7],
		"":                                                       "",
		"in commit ":                                             "in commit ",
		"in commit " + fullSHA + "\ncommit:" + longSHA + "\nend": "in commit 9f2c1d4\ncommit:9f2c1d4\nend",
	} {
		if got := CutCommitSHAs(in); got != want {
			t.Errorf("CutCommitSHAs(%q) = %q, want %q", in, got, want)
		}
	}
	for _, kept := range []string{
		fullSHA, "key " + fullSHA, "token=" + fullSHA, "in commit  " + fullSHA, "in commit\n" + fullSHA, "commit=" + fullSHA,
		"in commit " + fullSHA + "XYZ", "in commit " + fullSHA + "_a", "in commit " + fullSHA + "-a", "in commit " + fullSHA + "a",
		"in commit " + fullSHA[:32], "in commit " + strings.ToUpper(fullSHA), "within commit " + fullSHA, "my_commit:" + fullSHA,
		"commit " + fullSHA, "Never commit " + fullSHA, "Never commit " + longSHA, "do not commit " + fullSHA, "from commit " + fullSHA,
		"changes made to " + fullSHA, "reversing changes made to " + fullSHA, "commit/" + fullSHA,
	} {
		if got := CutCommitSHAs(kept); got != kept {
			t.Errorf("CutCommitSHAs(%q) = %q, want it left as it is", kept, got)
		}
	}
}

// TestW10_TeamPackTakesACitedCommit (L2): a pack whose text or evidence cites a
// full commit id after a word that names one is read; a bare run of that
// length, or a key beside a cited commit, is refused as secret-shaped.
func TestW10_TeamPackTakesACitedCommit(t *testing.T) {
	body := packBody(at(24 * time.Hour))
	for _, old := range []string{"Read it first.", "approved by octocat"} {
		for text, secret := range map[string]bool{
			"Fixed in commit " + fullSHA + ".":                              false,
			"This reverts commit " + fullSHA + ".":                          false,
			"Never commit " + fullSHA:                                       true,
			"Never commit " + longSHA:                                       true,
			"See /commit/" + longSHA:                                        false,
			"Fixed by " + fullSHA:                                           true,
			"in commit " + fullSHA + "_a":                                   true,
			"in commit " + fullSHA + " AK" + "IA" + strings.Repeat("Q", 16): true,
			"to" + "ken=" + fullSHA:                                         true,
		} {
			_, err := ParseTeamPack(sealPack(t, strings.Replace(body, old, text, 1)), packNow)
			if secret != errors.Is(err, slot.ErrSecretShaped) || !secret && err != nil {
				t.Errorf("%q in place of %q: error %v, want secret-shaped %v", text, old, err, secret)
			}
		}
	}
	if !secretshape.Secretish("in commit " + fullSHA) {
		t.Error("premise: the screen takes a cited commit as it is, so the cut proves nothing")
	}
}

// TestW10_TeamPackRepositoryDepth (H2): a repository in nested groups is named
// at its own depth; a name with fewer than three parts, an empty one or one
// that climbs is refused.
func TestW10_TeamPackRepositoryDepth(t *testing.T) {
	for repo, ok := range map[string]bool{
		"github.com/x/y": true, "gitlab.com/org/sub/repo": true, "gitlab.com/org/sub/team/repo": true,
		"y": false, "a/b": false, "a//b/c": false, "host/../x/y": false, "host/./x/y": false, "host/x/y/": false, "/host/x/y": false,
	} {
		want := "host/owner/name"
		if ok {
			want = ""
		}
		body := strings.Replace(packBody(at(24*time.Hour)), "github.com/x/y", repo, 1)
		_, err := ParseTeamPack(sealPack(t, body), packNow)
		refused(t, repo, err, want)
	}
}

// TestW10_TeamPackOfAnotherRepository (L1): a repository's own pack goes into
// that repository alone; an organisation's goes into any, and a repository with
// no remote has no name to compare. A refused import writes nothing.
func TestW10_TeamPackOfAnotherRepository(t *testing.T) {
	body := packBody(time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339))
	org := strings.Replace(body, `"tier":"repository"`, `"tier":"organisation"`, 1)
	none := strings.Replace(body, `"tier":"repository",`, "", 1)
	for name, c := range map[string]struct {
		body, rid string
		ok        bool
	}{
		"its own":                  {body, rid, true},
		"its own in other letters": {body, "github.com/X/y", true},
		"another's":                {body, "github.com/x/z", false},
		"another's, no tier":       {none, "github.com/x/z", false},
		"an organisation's":        {org, "github.com/x/z", true},
		"no remote":                {body, "path:" + strings.Repeat("ab", 32), true},
	} {
		root := t.TempDir()
		src := put(t, filepath.Join(root, "in", TeamPackFile), string(sealPack(t, c.body)))
		_, err := Import(root, []string{src}, indexed(), c.rid, rev)
		rows, rerr := ReadDir(root)
		if rerr != nil {
			t.Fatal(rerr)
		}
		if (err == nil) != c.ok || (len(rows) == 1) != c.ok {
			t.Errorf("%s: %d rows, error %v; want imported %v", name, len(rows), err, c.ok)
		}
	}
}

// TestW10_TeamPackUnknownKind (L3): a kind this build has no node for is
// refused by its row, and not counted as imported and then dropped.
func TestW10_TeamPackUnknownKind(t *testing.T) {
	for _, kind := range []string{"x", ""} {
		body := strings.Replace(packBody(at(24*time.Hour)), `"kind":"lesson"`, `"kind":"`+kind+`"`, 1)
		_, err := ParseTeamPack(sealPack(t, body), packNow)
		refused(t, "kind "+kind, err, "row 1 is of no kind")
	}
}

// padRows writes name.json with one row, padded with white space to size.
func padRows(t *testing.T, root, name string, size int) {
	t.Helper()
	p, err := WriteFile(root, name, []Row{{ID: name, Kind: KindDecision, Title: "t"}})
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, append(b, bytes.Repeat([]byte(" "), size-len(b))...), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestW10_ReadDirCapsTheDirectory (M1): files that fill MaxKnowledgeDirBytes to
// the byte are read, and one byte more is refused before any is decoded: the
// last file is no JSON, and the refusal is the cap's and not the decoder's.
// Break: decode each file as it is read, and the first ones are.
func TestW10_ReadDirCapsTheDirectory(t *testing.T) {
	root := t.TempDir()
	for i := range MaxKnowledgeDirBytes / MaxKnowledgeFileBytes {
		padRows(t, root, fmt.Sprintf("f%d", i), MaxKnowledgeFileBytes)
	}
	rows, err := ReadDir(root)
	if err != nil || len(rows) != MaxKnowledgeDirBytes/MaxKnowledgeFileBytes {
		t.Fatalf("a directory of exactly the cap: %d rows, %v", len(rows), err)
	}
	put(t, filepath.Join(root, filepath.FromSlash(Dir), "a.json"), "{")
	rows, err = ReadDir(root)
	if !errors.Is(err, regfile.ErrOverCap) || rows != nil {
		t.Fatalf("one byte over: %d rows, error %v; want regfile.ErrOverCap and none", len(rows), err)
	}
	if strings.Contains(err.Error(), root) {
		t.Errorf("the refusal %q names a directory of the machine", err)
	}
}

// TestW10_ReadDirCapsTheFiles (M1): the count is capped too, and WriteFile adds
// no file past either cap but still replaces one that is there.
func TestW10_ReadDirCapsTheFiles(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, filepath.FromSlash(Dir))
	for i := range MaxKnowledgeDirFiles {
		put(t, filepath.Join(dir, fmt.Sprintf("f%03d.json", i)), `{"schema":1,"rows":[]}`)
	}
	put(t, filepath.Join(dir, "notes.txt"), "not a row file")
	if _, err := ReadDir(root); err != nil {
		t.Fatalf("%d files: %v", MaxKnowledgeDirFiles, err)
	}
	if _, err := WriteFile(root, "f000", nil); err != nil {
		t.Errorf("a file that is there was not replaced: %v", err)
	}
	if _, err := WriteFile(root, "more", nil); !errors.Is(err, regfile.ErrOverCap) {
		t.Errorf("WriteFile past the count: %v, want regfile.ErrOverCap", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "more.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the refused file is there: %v", err)
	}
	put(t, filepath.Join(dir, "more.json"), "{")
	if rows, err := ReadDir(root); !errors.Is(err, regfile.ErrOverCap) || rows != nil {
		t.Errorf("%d files: %d rows, error %v; want regfile.ErrOverCap and none", MaxKnowledgeDirFiles+1, len(rows), err)
	}
}

// TestW10_ExpiredRows (M2): a row past its invalid_at makes no node and no
// rule; one before it does both, its node saying when it ends; one that names
// no end makes the node it always made.
func TestW10_ExpiredRows(t *testing.T) {
	now := time.Now().UTC()
	for name, c := range map[string]struct {
		invalidAt string
		expired   bool
	}{
		"no end":          {"", false},
		"tomorrow":        {now.Add(24 * time.Hour).Format(time.RFC3339), false},
		"yesterday":       {now.Add(-24 * time.Hour).Format(time.RFC3339), true},
		"not a time":      {"soon", true},
		"a date, no hour": {"2999-01-01", true},
	} {
		r := Row{Schema: Schema, ID: "D1", Kind: KindDecision, Title: "Keep it", Status: StatusApproved, Tier: TierDeclared,
			InvalidAt: c.invalidAt, Predicates: []Predicate{{Kind: "paths_untouched", Arg: "a.go"}}}
		recs, want := Records([]Row{r}, rid, rev), 1
		rules, refusals := Rules([]Row{r})
		if c.expired {
			want = 0
		}
		if Expired(r, now) != c.expired || Indexed(r) == c.expired || len(recs) != want || len(rules)+len(refusals) != want {
			t.Errorf("%s: expired %v, indexed %v, %d records, %d rules and %d refusals; want expired %v", name, Expired(r, now), Indexed(r), len(recs), len(rules), len(refusals), c.expired)
		}
		if want == 0 || len(recs) == 0 {
			continue
		}
		if got, has := recs[0].Node.Attrs["invalid_at"]; got != c.invalidAt || has != (c.invalidAt != "") {
			t.Errorf("%s: the node's invalid_at is %q (there %v), want %q only where the row names one", name, got, has, c.invalidAt)
		}
	}
	r := Row{InvalidAt: packNow.Format(time.RFC3339)}
	if Expired(r, packNow) || !Expired(r, packNow.Add(time.Second)) {
		t.Error("an approval is good to the second it names and no later")
	}
}

// allocated is the bytes f allocates.
func allocated(f func()) uint64 {
	var a, b runtime.MemStats
	runtime.ReadMemStats(&a)
	f()
	runtime.ReadMemStats(&b)
	return b.TotalAlloc - a.TotalAlloc
}

// TestW10_ParsersAllocateInProportion (M8): twice the lines cost about twice
// the bytes. Joined a line at a time, they cost four times.
func TestW10_ParsersAllocateInProportion(t *testing.T) {
	for name, parse := range map[string]func(lines int){
		"decisions": func(n int) {
			rows, _ := ParseDecisions("n.md", []byte("- D1 (now, me): b\n"+strings.Repeat("a\n", n)))
			if len(rows) != 1 || rows[0].Text != "b"+strings.Repeat(" a", n) {
				t.Errorf("%d rows, or a text that is not the lines joined", len(rows))
			}
		},
		"a record": func(n int) {
			_, s := adrSections("# 1. T\n## Decision\n" + strings.Repeat("a\n", n))
			if len(s["decision"]) != 2*n-1 {
				t.Errorf("a section of %d bytes, want %d", len(s["decision"]), 2*n-1)
			}
		},
	} {
		one, two := allocated(func() { parse(16 << 10) }), allocated(func() { parse(32 << 10) })
		if two > 3*one {
			t.Errorf("%s: %d bytes for one size and %d for twice it, over three times as many", name, one, two)
		}
	}
}

// TestW10_ADRSectionsAsBefore: the lines of a section are joined by one space,
// blank ones dropped, and a heading written twice is one section.
func TestW10_ADRSectionsAsBefore(t *testing.T) {
	title, s := adrSections("intro\n# 7. Use it\n\n## Decision\n one \n\ntwo\n## Status\nAccepted\n## decision\nthree\n")
	if title != "Use it" || s[""] != "intro" || s["decision"] != "one two three" || s["status"] != "Accepted" {
		t.Errorf("title %q, sections %q", title, s)
	}
}

// TestW10_ADRsOfOneNumber (L5): two records of one number are two rows of two
// ids, each naming the number as its own row.
func TestW10_ADRsOfOneNumber(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "0001-first.md"), "# 1. First\n## Decision\nA.\n")
	put(t, filepath.Join(dir, "0001-second.md"), "# 1. Second\n## Decision\nB.\n")
	rows, _, err := ParseADR(dir)
	if err != nil || len(rows) != 2 {
		t.Fatalf("%d rows, %v", len(rows), err)
	}
	if rows[0].ID != "ADR-0001" || rows[1].ID != "ADR-0001-2" || rows[1].Source.Row != "ADR-0001" || rows[1].Title != "Second" {
		t.Errorf("rows %+v", rows)
	}
}

// TestW10_ClipIsOnePass (L4): clip cuts at a rune and trims, on a title of any
// size; counted again for each rune dropped, this one takes minutes.
func TestW10_ClipIsOnePass(t *testing.T) {
	if got := clip(strings.Repeat("é", 1<<20), 5); got != "ééééé" {
		t.Errorf("clip of a long title = %q", got)
	}
	for _, c := range []struct {
		s    string
		n    int
		want string
	}{{"abc", 3, "abc"}, {"abc", 9, "abc"}, {"ab cd", 3, "ab"}, {" a ", 9, "a"}, {"abc", 0, ""}, {"", 3, ""}, {"a\xffbc", 3, "a\xffb"}} {
		if got := clip(c.s, c.n); got != c.want {
			t.Errorf("clip(%q, %d) = %q, want %q", c.s, c.n, got, c.want)
		}
	}
}
