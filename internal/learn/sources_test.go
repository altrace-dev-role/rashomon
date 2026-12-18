package learn

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/episode"
)

const (
	shaA = "9f2c1d4e5a6b7c8d9e0f1a2b3c4d5e6f70819293"
	shaB = "1a2b3c4d5e6f708192a3b4c5d6e7f8091a2b3c4d"
	shaC = "aaaaaaaabbbbbbbbccccccccddddddddeeeeeeee"
)

func rec(source, id, at string, mod func(*SourceRecord)) SourceRecord {
	r := SourceRecord{V: 1, Source: source, ID: id, At: at}
	if mod != nil {
		mod(&r)
	}
	r.Time, _ = time.Parse(time.RFC3339, at)
	return r
}

func putSource(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, DirSources, project, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestSources_ParseKnownRecord: the spec's example record reads, field for
// field.
func TestSources_ParseKnownRecord(t *testing.T) {
	b := `{"v":1,"source":"review","id":"pr-412#c9","at":"2026-10-02T11:04:00Z",` +
		`"paths":["services/auth/auth/sessions.py"],"commit":"` + shaA + `",` +
		`"text":"missing null check","links":["ticket:AUTH-88"],"author_role":"reviewer"}`
	r, err := ParseSourceRecord([]byte(b))
	if err != nil {
		t.Fatal(err)
	}
	if r.Source != "review" || r.ID != "pr-412#c9" || r.Commit != shaA || r.AuthorRole != "reviewer" ||
		len(r.Paths) != 1 || r.Links[0] != "ticket:AUTH-88" || !r.Time.Equal(time.Date(2026, 10, 2, 11, 4, 0, 0, time.UTC)) {
		t.Fatalf("read %+v", r)
	}
}

// TestSources_ParseRefusals: each malformed record is refused by an error
// that never holds the value, and a secret-shaped one is refused.
func TestSources_ParseRefusals(t *testing.T) {
	ok := `"v":1,"source":"wiki","id":"p1","at":"2026-10-02T11:04:00Z"`
	cases := map[string]string{
		"version":  `{"v":2,"source":"wiki","id":"p1","at":"2026-10-02T11:04:00Z"}`,
		"source":   `{"v":1,"source":"chat","id":"p1","at":"2026-10-02T11:04:00Z"}`,
		"no id":    `{"v":1,"source":"wiki","at":"2026-10-02T11:04:00Z"}`,
		"time":     `{"v":1,"source":"wiki","id":"p1","at":"yesterday"}`,
		"abs path": `{` + ok + `,"paths":["/etc/passwd"]}`,
		"climbing": `{` + ok + `,"paths":["a/../../b"]}`,
		"commit":   `{` + ok + `,"commit":"not-hex"}`,
		"not json": `{`,
		"secret":   `{` + ok + `,"text":"use AKIAIOSFODNN7EXAMPLE here"}`,
		"huge":     `{` + ok + `,"text":"` + strings.Repeat("a", SourceTextMax+1) + `"}`,
	}
	for name, b := range cases {
		_, err := ParseSourceRecord([]byte(b))
		if !errors.Is(err, ErrSourceRecord) {
			t.Errorf("%s: err %v, want ErrSourceRecord", name, err)
			continue
		}
		if strings.Contains(err.Error(), "AKIAIOSFODNN7EXAMPLE") {
			t.Errorf("%s: the refusal holds the value", name)
		}
	}
}

// TestSources_ReadWalksTheFoldersByKind: records read from sources/<project>
// at any depth, in path order, the folder naming the source; a record whose
// source differs from its folder, a file that is not one record, a link and
// a file outside a source folder are counted and left out.
func TestSources_ReadWalksTheFoldersByKind(t *testing.T) {
	root := t.TempDir()
	head := func(src, id string) string {
		return `{"v":1,"source":"` + src + `","id":"` + id + `","at":"2026-10-02T11:04:00Z"}`
	}
	putSource(t, root, "review/b.json", head("review", "pr-1#b"))
	putSource(t, root, "review/deep/er/a.json", head("review", "pr-1#a"))
	putSource(t, root, "wiki/w.json", head("wiki", "p1"))
	putSource(t, root, "ticket/t.json", head("wiki", "p2")) // wrong folder
	putSource(t, root, "git/g.json", "{")                   // not a record
	putSource(t, root, "loose.json", head("git", "x"))      // no source folder
	putSource(t, root, "review/note.txt", "ignored")        // not .json
	if err := os.Symlink(filepath.Join(root, DirSources, project, "wiki", "w.json"),
		filepath.Join(root, DirSources, project, "wiki", "link.json")); err != nil {
		t.Fatal(err)
	}
	set, err := ReadSources(root, project)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, r := range set.Records {
		ids = append(ids, r.ID)
	}
	if got := strings.Join(ids, ","); got != "pr-1#b,pr-1#a,p1" {
		// path order: review/b.json < review/deep/er/a.json < wiki/w.json
		t.Errorf("records %s", got)
	}
	if set.Skipped != 4 || set.OverCap {
		t.Errorf("skipped %d overcap %v, want 4 false", set.Skipped, set.OverCap)
	}
}

// TestSources_ReadWithNothingThere: no folder is no records and no error.
func TestSources_ReadWithNothingThere(t *testing.T) {
	set, err := ReadSources(t.TempDir(), project)
	if err != nil || len(set.Records) != 0 || set.Skipped != 0 {
		t.Fatalf("%+v, %v", set, err)
	}
	if _, err := ReadSources(t.TempDir(), "../x"); err == nil {
		t.Error("a project that is not one path element was read")
	}
}

// TestSources_ReadStopsAtTheCap: a file over the per-file cap is skipped,
// and reading stops with OverCap when the total would pass CapSources.
func TestSources_ReadStopsAtTheCap(t *testing.T) {
	root := t.TempDir()
	putSource(t, root, "wiki/big.json", strings.Repeat(" ", SourceFileMax+1))
	set, err := ReadSources(root, project)
	if err != nil || len(set.Records) != 0 || set.Skipped != 1 {
		t.Fatalf("%+v, %v", set, err)
	}
	if sourceBudget(CapSources-5, 10) {
		t.Error("a file that would pass the cap was taken")
	}
	if !sourceBudget(CapSources-10, 10) {
		t.Error("a file that reaches the cap exactly was refused")
	}
}

// TestSources_GitRevertWithinSevenDays: a commit and a later commit within 7
// days whose Revert trailer names it is one history_revert, scoped by the
// reverted commit's paths; at 8 days, before it, or with no trailer there is
// none.
func TestSources_GitRevertWithinSevenDays(t *testing.T) {
	orig := rec("git", "c1", "2026-10-01T10:00:00Z", func(r *SourceRecord) {
		r.Commit = shaA
		r.Paths = []string{"svc/auth/sessions.py", "svc/auth/tokens.py"}
		r.Text = "add session cache"
	})
	revert := func(id, at, sha string) SourceRecord {
		return rec("git", id, at, func(r *SourceRecord) {
			r.Commit = shaB
			r.Text = "Revert \"add session cache\"\n\nThis reverts commit " + sha + "."
		})
	}
	got := SourceEpisodes([]SourceRecord{orig, revert("c2", "2026-10-08T10:00:00Z", shaA)})
	if len(got) != 1 {
		t.Fatalf("within 7 days: %d episodes", len(got))
	}
	e := got[0]
	if e.Source != "git" || e.ID != "c1" || e.Key.Kind != episode.HistoryRevert ||
		e.Key.Scope != (episode.Scope{Dir: "svc/auth", Ext: ".py"}) || !e.At.Equal(time.Date(2026, 10, 8, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("episode %+v", e)
	}
	for name, recs := range map[string][]SourceRecord{
		"eight days": {orig, revert("c2", "2026-10-09T10:00:01Z", shaA)},
		"before":     {orig, revert("c2", "2026-09-30T10:00:00Z", shaA)},
		"other sha":  {orig, revert("c2", "2026-10-02T10:00:00Z", shaC)},
		"short sha":  {orig, revert("c2", "2026-10-02T10:00:00Z", "9f2c")},
		"no trailer": {orig, rec("git", "c2", "2026-10-02T10:00:00Z", func(r *SourceRecord) { r.Text = "fix typo" })},
		"just orig":  {orig},
		"itself":     {rec("git", "c3", "2026-10-02T10:00:00Z", func(r *SourceRecord) { r.Commit = shaA; r.Text = "This reverts commit " + shaA })},
	} {
		if got := SourceEpisodes(recs); len(got) != 0 {
			t.Errorf("%s: %d episodes, want 0", name, len(got))
		}
	}
	if got := SourceEpisodes([]SourceRecord{orig, revert("c2", "2026-10-02T10:00:00Z", shaA[:7])}); len(got) != 1 {
		t.Errorf("a 7-character trailer sha: %d episodes, want 1", len(got))
	}
}

// TestSources_ReviewFindingNeedsAReviewerOnPaths: a reviewer's comment on
// paths becomes one review_finding keyed by the fingerprint of its words, so
// two comments that differ only in a number or a name share a key.
func TestSources_ReviewFindingNeedsAReviewerOnPaths(t *testing.T) {
	c := func(id, text string, paths ...string) SourceRecord {
		return rec("review", id, "2026-10-02T11:00:00Z", func(r *SourceRecord) {
			r.Paths, r.Text, r.AuthorRole = paths, text, "reviewer"
		})
	}
	a := c("pr-1#a", "Missing null check before dereferencing session on line 41", "svc/auth/sessions.py")
	b := c("pr-2#a", "Missing null check before dereferencing session on line 7", "svc/auth/tokens.py")
	got := SourceEpisodes([]SourceRecord{a, b})
	if len(got) != 2 || got[0].Key.Kind != episode.ReviewFinding || got[0].Key.FP == "" ||
		got[0].Key != got[1].Key || got[0].Key.FPV != episode.FingerprintVersion {
		t.Fatalf("episodes %+v", got)
	}
	none := []SourceRecord{
		c("pr-1#b", "Missing null check before dereferencing session"), // no paths
		c("pr-1#c", "", "a.py"),      // no words
		c("pr-1#d", "1 2 3", "a.py"), // no fixed words
		rec("review", "pr-1#e", "2026-10-02T11:00:00Z", func(r *SourceRecord) {
			r.Paths, r.Text, r.AuthorRole = []string{"a.py"}, "Missing null check before use", "author"
		}),
	}
	if got := SourceEpisodes(none); len(got) != 0 {
		t.Errorf("%d episodes from comments that asked for nothing", len(got))
	}
}

// TestSources_TicketIncidentNeedsAPathOrACommit: a ticket that names paths or
// a commit is an incident; one that names neither is not.
func TestSources_TicketIncidentNeedsAPathOrACommit(t *testing.T) {
	at := "2026-10-02T11:00:00Z"
	withPath := rec("ticket", "AUTH-88", at, func(r *SourceRecord) { r.Paths = []string{"svc/auth/sessions.py"}; r.Text = "login fails" })
	withSHA := rec("ticket", "AUTH-89", at, func(r *SourceRecord) { r.Commit = shaA; r.Text = "login fails" })
	neither := rec("ticket", "AUTH-90", at, func(r *SourceRecord) { r.Text = "login fails" })
	got := SourceEpisodes([]SourceRecord{withPath, withSHA, neither})
	if len(got) != 2 || got[0].ID != "AUTH-88" || got[1].ID != "AUTH-89" || got[0].Key.Kind != episode.Incident ||
		got[0].Key.Scope != (episode.Scope{Dir: "svc/auth", Ext: ".py"}) {
		t.Fatalf("episodes %+v", got)
	}
}

// TestSources_WikiGivesKnowledgeAndNoEpisodes: a page whose first line opens
// with Decision: or Convention: is a knowledge row applying to the paths it
// names; no other page is, and a wiki page is never an episode.
func TestSources_WikiGivesKnowledgeAndNoEpisodes(t *testing.T) {
	at := "2026-10-02T11:00:00Z"
	page := func(id, text string, paths ...string) SourceRecord {
		return rec("wiki", id, at, func(r *SourceRecord) { r.Text, r.Paths = text, paths })
	}
	recs := []SourceRecord{
		page("p1", "Decision: sessions expire after 30 minutes\nwhy: audit", "svc/auth/sessions.py"),
		page("p2", "convention:  tests live beside the code", "svc/auth"),
		page("p3", "How to deploy"),
		page("p4", "Notes\nDecision: not on the first line"),
		rec("review", "pr-1#x", at, func(r *SourceRecord) { r.Text = "Decision: not a wiki page" }),
	}
	if eps := SourceEpisodes(recs[:4]); len(eps) != 0 {
		t.Errorf("%d episodes from wiki pages", len(eps))
	}
	got := SourceKnowledgeRows(recs)
	if len(got) != 2 || got[0].ID != "p1" || got[0].Kind != "decision" || got[0].Text != "sessions expire after 30 minutes" ||
		got[0].AppliesTo[0] != "svc/auth/sessions.py" || got[1].Kind != "convention" || got[1].Text != "tests live beside the code" {
		t.Fatalf("rows %+v", got)
	}
}

func finding(id, commit, text string, paths ...string) SourceRecord {
	return rec("review", id, "2026-10-09T11:00:00Z", func(r *SourceRecord) {
		r.Commit, r.Text, r.Paths, r.AuthorRole = commit, text, paths, "reviewer"
	})
}

func nullKey(t *testing.T) episode.Key {
	t.Helper()
	got := SourceEpisodes([]SourceRecord{finding("pr-1#a", shaA, "Missing null check before dereferencing session", "svc/auth/sessions.py")})
	if len(got) != 1 {
		t.Fatal("no key")
	}
	return got[0].Key
}

// TestSources_RecurrenceKnownAnswers: the key recurs when a finding with the
// same fingerprint, in scope, is on the pull request the session's commits
// went into; it does not when the review file is there and holds none; it is
// unknown while no review file for that pull request has arrived.
func TestSources_RecurrenceKnownAnswers(t *testing.T) {
	k := nullKey(t)
	same := "Missing null check before dereferencing session"
	other := "Rename this variable to match the style guide"
	scoped := "svc/auth/tokens.py"
	cases := []struct {
		name    string
		commits []string
		recs    []SourceRecord
		want    Recurrence
	}{
		{"same finding in scope", []string{shaB}, []SourceRecord{finding("pr-7#a", shaB, same, scoped)}, RecurrencePresent},
		{"on a later comment of the pr", []string{shaB}, []SourceRecord{finding("pr-7#a", shaB, other, scoped), finding("pr-7#b", shaC, same, scoped)}, RecurrencePresent},
		{"short commit matches", []string{shaB[:9]}, []SourceRecord{finding("pr-7#a", shaB, same, scoped)}, RecurrencePresent},
		{"review file holds none", []string{shaB}, []SourceRecord{finding("pr-7#a", shaB, other, scoped)}, RecurrenceAbsent},
		{"same words out of scope dir", []string{shaB}, []SourceRecord{finding("pr-7#a", shaB, same, "web/app/x.py")}, RecurrenceAbsent},
		{"same words out of scope ext", []string{shaB}, []SourceRecord{finding("pr-7#a", shaB, same, "svc/auth/x.go")}, RecurrenceAbsent},
		{"same words on another pr", []string{shaB}, []SourceRecord{finding("pr-7#a", shaB, other, scoped), finding("pr-8#a", shaC, same, scoped)}, RecurrenceAbsent},
		{"no review file yet", []string{shaB}, nil, RecurrenceUnknown},
		{"commit in no review", []string{shaC}, []SourceRecord{finding("pr-7#a", shaB, same, scoped)}, RecurrenceUnknown},
		{"no commits", nil, []SourceRecord{finding("pr-7#a", shaB, same, scoped)}, RecurrenceUnknown},
		{"a git record links the pr", []string{shaC}, []SourceRecord{
			rec("git", "c9", "2026-10-08T00:00:00Z", func(r *SourceRecord) { r.Commit = shaC; r.Links = []string{"pr:pr-7"} }),
			finding("pr-7#a", shaB, same, scoped)}, RecurrencePresent},
	}
	for _, c := range cases {
		if got := SourceRecurrence(k, c.commits, c.recs); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	wrongKind := k
	wrongKind.Kind = episode.ActFailure
	noFP := k
	noFP.FP = ""
	oldFP := k
	oldFP.FPV = episode.FingerprintVersion + 1
	rs := []SourceRecord{finding("pr-7#a", shaB, same, scoped)}
	for name, key := range map[string]episode.Key{"kind": wrongKind, "no fp": noFP, "fp version": oldFP} {
		if got := SourceRecurrence(key, []string{shaB}, rs); got != RecurrenceUnknown {
			t.Errorf("%s: %v, want unknown", name, got)
		}
	}
	whole := k
	whole.Scope = episode.Scope{}
	if got := SourceRecurrence(whole, []string{shaB}, []SourceRecord{finding("pr-7#a", shaB, same, "web/x.rb")}); got != RecurrencePresent {
		t.Errorf("whole-repository scope: %v, want present", got)
	}
}
