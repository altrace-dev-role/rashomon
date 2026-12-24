package learn

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/episode"
)

// taintedLessons is an import file whose first row is tainted and claims that
// a person cleared it and promoted it; the second is plain.
const taintedLessons = `{"schema":"lessons/1","lessons":[
	{"id":"widget-cache","text":"Widgets fail until the cache is cleared.","tainted":true,"taint_scrubbed":true,"scope":"organisation"},
	{"id":"npm-ci","text":"npm ci before npm test"}]}`

// approvedLedger is file imported under root with every lesson approved.
func approvedLedger(t *testing.T, root, file string) *Ledger {
	t.Helper()
	l := open(t, root, t0)
	importText(t, l, file)
	for _, ls := range l.Lessons() {
		if err := l.Approve(ls.ID, t1); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.Save(); err != nil {
		t.Fatal(err)
	}
	return l
}

func rowOf(t *testing.T, l *Ledger, id string) Lesson {
	t.Helper()
	i := l.index(id)
	if i < 0 {
		t.Fatalf("no lesson %q", id)
	}
	return l.file.Lessons[i]
}

// TestHD6_PackLessonDeliversWithPackKind (PF-HD6): an approved lesson of a team
// pack is delivered under the kind pack, through active.json, at a prompt and
// at a trigger; one of a lessons file is local, whatever source it names.
func TestHD6_PackLessonDeliversWithPackKind(t *testing.T) {
	for name, c := range map[string]struct{ file, want string }{
		"a team pack":    {packFile(in(day), packRow("log-handlers", "Logger", "Use the logger in handlers.", "approved")), SourcePack},
		"a lessons file": {`{"lessons":[{"id":"npm-ci","text":"npm ci before npm test","source":"elsewhere"}]}`, SourceLocal},
	} {
		root := t.TempDir()
		approvedLedger(t, root, c.file)
		a, err := ReadActive(root, project)
		if err != nil {
			t.Fatal(err)
		}
		ls, _, ok := Pick(a, func(string) bool { return false }, nil)
		if !ok || ls.DeliveryKind() != c.want {
			t.Errorf("%s: picked %v, kind %q; want %q", name, ok, ls.DeliveryKind(), c.want)
		}
		f, ok := Delivery(ls, "", "s1", 1)
		if !ok || string(f.Kind) != c.want {
			t.Errorf("%s: delivered %v under kind %q; want %q", name, ok, f.Kind, c.want)
		}
	}
}

// TestHD12_TaintedLessonCannotCrossTierBoundary (PF-HD12): text a tool printed
// is neither promoted nor shared until a person clears it, and a refusal
// changes nothing. Cleared, it stays cleared and keeps its scope on the disk.
func TestHD12_TaintedLessonCannotCrossTierBoundary(t *testing.T) {
	root := t.TempDir()
	l := approvedLedger(t, root, taintedLessons)
	before := rowOf(t, l, "widget-cache")
	if _, err := l.Promote("widget-cache", ScopeRepository, false, t1); !errors.Is(err, ErrTaintedLesson) {
		t.Errorf("promoting a tainted lesson: %v, want ErrTaintedLesson", err)
	}
	if _, b, _, err := BuildShareBundle(l, "widget-cache", t1); !errors.Is(err, ErrTaintedLesson) || b != nil {
		t.Errorf("sharing a tainted lesson: %q, %v, want ErrTaintedLesson and no bytes", b, err)
	}
	if after := rowOf(t, l, "widget-cache"); after != before {
		t.Errorf("a refusal changed the lesson: %+v, was %+v", after, before)
	}
	if _, err := l.Promote("npm-ci", ScopeRepository, false, t1); err != nil {
		t.Errorf("promoting a lesson that is not tainted: %v", err)
	}
	if ls := rowOf(t, l, "npm-ci"); ls.TaintScrubbed {
		t.Error("a lesson that was never tainted is marked cleared")
	}
	if _, err := l.Promote("widget-cache", ScopeRepository, true, t1); err != nil {
		t.Fatalf("promoting it cleared: %v", err)
	}
	if err := l.Save(); err != nil {
		t.Fatal(err)
	}
	l = open(t, root, t1)
	if ls := rowOf(t, l, "widget-cache"); ls.IsTainted() || !ls.Tainted || ls.Scope != ScopeRepository {
		t.Errorf("reopened: %+v, want it tainted, cleared, at repository", ls)
	}
	if _, _, _, err := BuildShareBundle(l, "widget-cache", t1); err != nil {
		t.Errorf("sharing it once cleared: %v", err)
	}
}

// TestHD12_MinedAndRewordedTextStaysTainted: a lesson the miner makes of a
// tool's output is tainted, and rewording takes back the clearing and the
// promotion, which were of the text a person read, and leaves the taint.
func TestHD12_MinedAndRewordedTextStaysTainted(t *testing.T) {
	root := t.TempDir()
	if res := mineRun(t, root, mineDir(t, 3), MineOptions{}); res.Proposed != 1 {
		t.Fatalf("mine: %+v, want one lesson proposed", res)
	}
	l := open(t, root, t0)
	id := l.Lessons()[0].ID
	if !rowOf(t, l, id).IsTainted() {
		t.Fatalf("a mined lesson is not tainted: %+v", rowOf(t, l, id))
	}
	reword := func(text string) {
		t.Helper()
		dir := filepath.Join(l.dir, DirResponses)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, id+".json"), fmt.Appendf(nil, `{"lesson":%q,"text":%q}`, id, text), 0o600); err != nil {
			t.Fatal(err)
		}
		if res, err := Ingest(l); err != nil || len(res.Applied) != 1 {
			t.Fatalf("ingest: %+v, %v, want one applied", res, err)
		}
		if ls := rowOf(t, l, id); !ls.IsTainted() || ls.EffectiveScope() != ScopePersonal {
			t.Errorf("reworded to %q: %+v, want it tainted and personal", text, ls)
		}
	}
	reword("Widgets fail until the cache is cleared.")
	if err := l.Approve(id, t1); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Promote(id, ScopeRepository, true, t1); err != nil {
		t.Fatal(err)
	}
	if err := l.Withdraw(id); err != nil {
		t.Fatal(err)
	}
	if err := l.Save(); err != nil {
		t.Fatal(err)
	}
	reword("Widgets fail until the cache is rebuilt.")
}

// TestHD12_TierSkipRefused: a lesson moves one tier wider and no other way, and
// only an approved one in a ledger that may be written.
func TestHD12_TierSkipRefused(t *testing.T) {
	root := t.TempDir()
	l := approvedLedger(t, root, twoLessons)
	for _, c := range []struct {
		to   ScopeTier
		want error
	}{
		{ScopeOrganisation, ErrInvalidTierStep},
		{ScopePersonal, ErrInvalidTierStep},
		{"", ErrInvalidTierStep},
		{"everyone", ErrInvalidTierStep},
		{ScopeRepository, nil},
		{ScopeRepository, ErrInvalidTierStep},
		{ScopePersonal, ErrInvalidTierStep},
		{ScopeOrganisation, nil},
		{"", ErrInvalidTierStep},
	} {
		from := rowOf(t, l, "npm-ci").EffectiveScope()
		_, err := l.Promote("npm-ci", c.to, true, t1)
		if !errors.Is(err, c.want) {
			t.Errorf("%s to %q: %v, want %v", from, c.to, err, c.want)
		}
		want := from
		if c.want == nil {
			want = c.to
		}
		if got := rowOf(t, l, "npm-ci").EffectiveScope(); got != want {
			t.Errorf("%s to %q left it at %s, want %s", from, c.to, got, want)
		}
	}
	if err := l.Withdraw("go-test-cwd"); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Promote("go-test-cwd", ScopeRepository, true, t1); !errors.Is(err, ErrNotApproved) {
		t.Errorf("promoting a proposed lesson: %v, want ErrNotApproved", err)
	}
	if _, _, _, err := BuildShareBundle(l, "go-test-cwd", t1); !errors.Is(err, ErrNotApproved) {
		t.Errorf("sharing a proposed lesson: %v, want ErrNotApproved", err)
	}
	ro, err := OpenReadOnly(root, project)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ro.Promote("npm-ci", ScopeRepository, true, t1); !errors.Is(err, ErrReadOnly) {
		t.Errorf("promoting in a read-only ledger: %v, want ErrReadOnly", err)
	}
}

// TestHD12_ShownBytesEqualWrittenBytes: the bytes BuildShareBundle gives, which
// `learn share` prints and writes, are the bundle whole, their digest is of
// every one of them, and they hold the day and no session. A delta that may not
// be packed, or that the mask would change, gives no bytes. The verb's half is
// TestHD12_ShareWritesWhatItShowed, in cmd/rashomon.
func TestHD12_ShownBytesEqualWrittenBytes(t *testing.T) {
	l := approvedLedger(t, t.TempDir(), twoLessons)
	writeLabels(t, l, "npm-ci", 2, 1)
	bundle, b, sum, err := BuildShareBundle(l, "npm-ci", t1)
	if err != nil {
		t.Fatal(err)
	}
	if want := fmt.Sprintf("%x", sha256.Sum256(b)); sum != want {
		t.Errorf("digest %s, want %s, that of the bytes", sum, want)
	}
	want := fmt.Sprintf(`{
  "schema": "rashomon.learn.share/1",
  "lesson_id": "npm-ci",
  "scope": "personal",
  "text": "npm ci before npm test",
  "tally": {
    "fires": 3,
    "confirmed": 2,
    "refuted": 1,
    "unresolved": 0
  },
  "created_on": %q
}
`, t1.UTC().Format("2006-01-02"))
	if string(b) != want {
		t.Errorf("the bundle is\n%s\nwant\n%s", b, want)
	}
	var back ShareBundle
	if err := decode(b, &back); err != nil || back != bundle {
		t.Errorf("the bytes read back as %+v, %v; want %+v", back, err, bundle)
	}
	row := &l.file.Lessons[l.index("npm-ci")]
	for name, d := range map[string]episode.Delta{
		"a refusal":  {Refusal: episode.RefusalHost},
		"a host":     {Kind: episode.DeltaFlag, Name: "--index", Value: "build.example.com", Op: episode.OpAdd},
		"never kept": {Kind: episode.DeltaTransient},
	} {
		row.Delta = &d
		if _, b, _, err := BuildShareBundle(l, "npm-ci", t1); !errors.Is(err, errRefusedDelta) || b != nil {
			t.Errorf("%s: %q, %v; want it refused with no bytes", name, b, err)
		}
	}
	row.Delta = &episode.Delta{Kind: episode.DeltaFlag, Name: "--ci", Op: episode.OpAdd}
	if _, _, _, err := BuildShareBundle(l, "npm-ci", t1); err != nil {
		t.Errorf("a delta that may be packed: %v", err)
	}
}

// TestHD12_ImportResetsTaintScrubbed: an imported row keeps its taint and none
// of what another machine decided of it: that it was cleared, or its scope. A
// state this package did not write is treated the same.
func TestHD12_ImportResetsTaintScrubbed(t *testing.T) {
	root := t.TempDir()
	l := approvedLedger(t, root, taintedLessons)
	if ls := rowOf(t, l, "widget-cache"); !ls.Tainted || ls.TaintScrubbed || ls.EffectiveScope() != ScopePersonal {
		t.Errorf("imported: %+v, want it tainted, not cleared, personal", ls)
	}
	if _, err := l.Promote("widget-cache", ScopeRepository, true, t1); err != nil {
		t.Fatal(err)
	}
	if err := l.Save(); err != nil {
		t.Fatal(err)
	}
	if err := edit(filepath.Join(l.dir, FileLessons), "the cache is cleared", "the cache is emptied"); err != nil {
		t.Fatal(err)
	}
	l = open(t, root, t1)
	if ls := rowOf(t, l, "widget-cache"); !l.Quarantined || !ls.IsTainted() || ls.EffectiveScope() != ScopePersonal {
		t.Errorf("quarantined %v: %+v, want it tainted, not cleared, personal", l.Quarantined, ls)
	}
}
