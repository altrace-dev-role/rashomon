package learn

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/secretshape"
)

const sha64 = shaA + "0a1b2c3d4e5f60718293a4b5"

func recordJSON(t *testing.T, r SourceRecord) []byte {
	t.Helper()
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestW10_SourceRecordsNameFullCommits (H1): a full commit id is read in a git
// record's id and directly after a word that names a commit, and nowhere else.
// A run of that length with no such word is a key's shape and refuses the
// record, and so does a key beside a commit. Break: screen the words as they
// are, and no revert's own message is ever read; exempt every run of 40, and
// the bare ones are.
func TestW10_SourceRecordsNameFullCommits(t *testing.T) {
	const at = "2026-10-02T11:04:00Z"
	text := func(source, s string) SourceRecord {
		return rec(source, "r1", at, func(r *SourceRecord) { r.Text = s })
	}
	merge := "Revert \"Merge x\"\n\nThis reverts commit " + shaA + ", reversing\nchanges made to " + shaB + "."
	for name, r := range map[string]SourceRecord{
		"a git id":         rec("git", shaA, at, nil),
		"a long git id":    rec("git", sha64, at, nil),
		"a revert":         text("git", "Revert \"x\"\n\nThis reverts commit "+shaA+"."),
		"a merge's revert": text("git", merge),
		"a long revert":    text("git", "This reverts commit "+sha64+"."),
		"a ticket":         text("ticket", "Broken in commit "+shaA+", see below"),
		"a cherry-pick":    text("git", "fix x\n\n(cherry picked from commit "+shaA+")"),
		"a link":           rec("ticket", "T-1", at, func(r *SourceRecord) { r.Links = []string{"commit:" + shaA} }),
		"a page":           rec("review", "pr-1#a", at, func(r *SourceRecord) { r.Links = []string{"https://git.example/x/y/commit/" + shaA} }),
	} {
		got, err := ParseSourceRecord(recordJSON(t, r))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got.Text != r.Text || got.ID != r.ID || !reflect.DeepEqual(got.Links, r.Links) {
			t.Errorf("%s: read %+v, want its words whole", name, got)
		}
	}
	key := "AK" + "IA" + strings.Repeat("Q", 16)
	for name, r := range map[string]SourceRecord{
		"a bare run":              text("ticket", "use "+shaA+" here"),
		"a bare run in git":       text("git", shaA),
		"a bare long run":         text("ticket", sha64),
		"a named secret":          text("git", "to"+"ken="+shaA),
		"a run that goes on in _": text("git", "in commit "+shaA+"_a"),
		"a run that goes on in -": text("git", "in commit "+shaA+"-a"),
		"upper case":              text("git", "in commit "+strings.ToUpper(shaA)),
		"32 digits":               text("git", "in commit "+shaA[:32]),
		"a word's end":            text("git", "within commit "+shaA),
		"a key not to commit":     text("wiki", "Decision: never commit "+shaA),
		"a long one":              text("wiki", "Decision: never commit "+sha64),
		"a key":                   text("git", key),
		"a key by a commit":       text("git", "in commit "+shaA+" "+key),
		"a ticket's id":           rec("ticket", shaA, at, nil),
		"a git id and more":       rec("git", shaA+"-a", at, nil),
		"a path":                  rec("git", "c1", at, func(r *SourceRecord) { r.Paths = []string{"a/" + shaA} }),
	} {
		_, err := ParseSourceRecord(recordJSON(t, r))
		if !errors.Is(err, ErrSourceRecord) || !strings.Contains(err.Error(), "secret-shaped") {
			t.Errorf("%s: error %v, want the refusal of a secret's shape", name, err)
			continue
		}
		if strings.Contains(err.Error(), shaA[:12]) || strings.Contains(err.Error(), key) {
			t.Errorf("%s: the refusal %q holds the value", name, err)
		}
	}
	// The screen itself takes a run with letters past hex after it, so what is
	// held here is that no part of one is cut away from it.
	longer := text("git", "in commit "+shaA+"XYZ")
	if got := screenedWords(longer); !strings.Contains(got, longer.Text) {
		t.Errorf("a longer run was cut: the screen reads %q", got)
	}
	if !secretshape.Secretish("in commit " + shaA) {
		t.Error("premise: the screen takes a full commit id as it is")
	}
}

// TestW10_AnExportedRevertIsAnEpisode (H1): a commit and its revert as an
// export writes them, full ids throughout, are read from their files and give
// the one history_revert.
func TestW10_AnExportedRevertIsAnEpisode(t *testing.T) {
	root := t.TempDir()
	put := func(name string, r SourceRecord) { putSource(t, root, "git/"+name, string(recordJSON(t, r))) }
	put("1.json", rec("git", shaA, "2026-10-01T10:00:00Z", func(r *SourceRecord) {
		r.Commit, r.Text, r.Paths = shaA, "add session cache", []string{"svc/auth/sessions.py"}
	}))
	put("2.json", rec("git", shaB, "2026-10-02T10:00:00Z", func(r *SourceRecord) {
		r.Commit, r.Text = shaB, "Revert \"add session cache\"\n\nThis reverts commit "+shaA+"."
	}))
	set, err := ReadSources(root, project)
	if err != nil || set.Skipped != 0 || len(set.Records) != 2 {
		t.Fatalf("read %d records, %d left out, %v; want both", len(set.Records), set.Skipped, err)
	}
	got := SourceEpisodes(set.Records)
	if len(got) != 1 || got[0].Key.Kind != episode.HistoryRevert || got[0].ID != shaA || got[0].Key.Scope.Dir != "svc/auth" {
		t.Errorf("episodes %+v, want the one history_revert of the commit", got)
	}
}

// TestW10_ReadStopsAtTheRecordCap (M9): the record cap stops the read and says
// so, and records that just fill it do not.
func TestW10_ReadStopsAtTheRecordCap(t *testing.T) {
	root := t.TempDir()
	for i := range 3 {
		putSource(t, root, fmt.Sprintf("wiki/%d.json", i), string(recordJSON(t, rec("wiki", fmt.Sprintf("p%d", i), "2026-10-02T11:00:00Z", nil))))
	}
	for limit, over := range map[int]bool{2: true, 3: false, 4: false} {
		set, err := readSources(root, project, limit)
		if err != nil || set.OverCap != over || len(set.Records) != min(limit, 3) {
			t.Errorf("a cap of %d: %d records, over %v, %v; want over %v", limit, len(set.Records), set.OverCap, err, over)
		}
	}
}

// TestW10_ALinkedSourceIsLeftOut (L11): a project's folder, or a source's, that
// is a link is not followed, and counts as left out where it read as empty.
func TestW10_ALinkedSourceIsLeftOut(t *testing.T) {
	real := t.TempDir()
	putSource(t, real, "wiki/w.json", string(recordJSON(t, rec("wiki", "p1", "2026-10-02T11:00:00Z", nil))))
	for name, rel := range map[string]string{"the project's folder": "", "a source's folder": "wiki"} {
		root := t.TempDir()
		link := filepath.Join(root, DirSources, project, rel)
		if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(real, DirSources, project, rel), link); err != nil {
			t.Fatal(err)
		}
		if set, err := ReadSources(root, project); err != nil || len(set.Records) != 0 || set.Skipped != 1 {
			t.Errorf("%s: %+v, %v; want no record and one left out", name, set, err)
		}
	}
}

// TestW10_NoControlReachesATerminal (M10): a control character, C1 included,
// refuses an id, a path, a link or a role and is dropped from the text of a
// knowledge row, which a terminal prints.
func TestW10_NoControlReachesATerminal(t *testing.T) {
	const at = "2026-10-02T11:00:00Z"
	for _, c := range []string{"\u001b", "\u0007", "\u009b", "\u0085", "\u007f"} {
		for field, mod := range map[string]func(*SourceRecord){
			"id":   func(r *SourceRecord) { r.ID = "p" + c },
			"path": func(r *SourceRecord) { r.Paths = []string{"a" + c + "b"} },
			"link": func(r *SourceRecord) { r.Links = []string{"x" + c} },
			"role": func(r *SourceRecord) { r.AuthorRole = "a" + c },
		} {
			if _, err := ParseSourceRecord(recordJSON(t, rec("wiki", "p1", at, mod))); !errors.Is(err, ErrSourceRecord) {
				t.Errorf("%q in the %s: %v, want it refused", c, field, err)
			}
		}
		page := rec("wiki", "p1", at, func(r *SourceRecord) { r.Text = "Decision: " + c + "]0;x" + c + "keep\tit\r\nmore" })
		r, err := ParseSourceRecord(recordJSON(t, page))
		if err != nil {
			t.Fatal(err)
		}
		if got := SourceKnowledgeRows([]SourceRecord{r}); len(got) != 1 || got[0].Text != "]0;xkeep it" {
			t.Errorf("%q in the text: rows %+v, want its text without it", c, got)
		}
	}
	bare := rec("wiki", "p1", at, func(r *SourceRecord) { r.Text = "Decision: \u001b" })
	if got := SourceKnowledgeRows([]SourceRecord{bare}); len(got) != 0 {
		t.Errorf("a page that states nothing but a control character gave %+v", got)
	}
}

// TestW10_TheIndexAnswersAsTheScan (M9): a SourceIndex gives SourceRecurrence's
// answer for every finding and commit of a mixed fixture, short commits,
// links and out-of-scope paths included, and each of the three answers comes up.
func TestW10_TheIndexAnswersAsTheScan(t *testing.T) {
	words := []string{"Missing null check before dereferencing session", "Rename this variable to match the style guide", "1 2 3"}
	commits := []string{shaA, shaB, shaC, shaA[:9], shaA[:7] + "0000", "", "nothex"}
	paths := []string{"svc/auth/a.py", "svc/auth/b.go", "web/x.py"}
	var recs []SourceRecord
	for i := range 60 {
		r := finding(fmt.Sprintf("pr-%d#%d", i%7, i), commits[i%len(commits)], words[i%len(words)], paths[i%2+i%5/4])
		if i%11 == 0 {
			r.AuthorRole = "author"
		}
		recs = append(recs, r)
		if i%4 == 0 {
			recs = append(recs, rec("git", fmt.Sprintf("g%d", i), "2026-10-08T00:00:00Z", func(r *SourceRecord) {
				r.Commit, r.Links = commits[(i/4)%len(commits)], []string{fmt.Sprintf("pr:pr-%d", i%9), "ticket:1"}
			}))
		}
	}
	x := NewSourceIndex(recs)
	keys := []episode.Key{{}, nullKey(t)}
	for _, e := range SourceEpisodes(recs) {
		keys = append(keys, e.Key)
	}
	asked := [][]string{nil, {shaA, shaC}, {"0000000"}}
	for _, c := range commits {
		asked = append(asked, []string{c})
	}
	seen := map[Recurrence]int{}
	for _, k := range keys {
		for _, cs := range asked {
			want := SourceRecurrence(k, cs, recs)
			seen[want]++
			if got := x.Recurrence(k, cs); got != want {
				t.Errorf("key %+v on %q: the index says %v, the scan %v", k, cs, got, want)
			}
		}
	}
	if len(seen) != 3 {
		t.Errorf("premise: the fixture gave the answers %v, want all three", seen)
	}
}
