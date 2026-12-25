package learn

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// packRow is one row of a pack in the producer's compact encoding.
func packRow(id, title, clause, status string) string {
	return `{"schema":1,"id":"` + id + `","kind":"lesson","title":"` + title + `","clause":"` + clause + `","text":"",` +
		`"source":{"file":"pr-7","row":"","digest":""},"applies_to":[],"scope":{"paths":[],"languages":[]},"status":"` + status + `",` +
		`"supersedes":[],"contradicts":[],"evidence":[],"tier":"DECLARED","tally":{"k":0,"n":0},"valid_from":"","invalid_at":"",` +
		`"steps":[],"invariants":[],"predicates":[]}`
}

// packFile is a sealed pack whose rows all end at expires; "" leaves
// expires_at out.
func packFile(expires string, rows ...string) string {
	all := strings.ReplaceAll(strings.Join(rows, ","), `"invalid_at":""`, `"invalid_at":"`+expires+`"`)
	if expires != "" {
		expires = `"expires_at":"` + expires + `",`
	}
	head, tail := `{"schema":1,"repo":"github.com/x/y",`+expires+`"digest":"`, `","rows":[`+all+`],"artifacts":[]}`
	return fmt.Sprintf("%ssha256:%x%s", head, sha256.Sum256([]byte(head+tail)), tail)
}

func in(d time.Duration) string { return t0.Add(d).UTC().Format(time.RFC3339) }

const day = 24 * time.Hour

// TestTeamPack_ImportsAtProposed (PF-HD7): a pack's rows come in as lessons
// at proposed though the pack calls them approved, each with its clause or,
// where it has none, its title, under an id that can reach the agent; an id
// that is not a lesson's is skipped.
func TestTeamPack_ImportsAtProposed(t *testing.T) {
	root := t.TempDir()
	pack := packFile(in(30*day),
		packRow("B9", "An id with a capital", "Not a lesson id.", "approved"),
		packRow("altrace-no-print-0a1b2c3d", "No print", "Use the logger in handlers.", "approved"),
		packRow("diagnose-0a1b2c3d4e5f", "Keep owners on the list", "", "approved"))
	l := open(t, root, t0)
	if added, skipped := importText(t, l, pack); added != 2 || skipped != 1 {
		t.Fatalf("import = %d added, %d skipped; want 2, 1", added, skipped)
	}
	if got := tiers(l); got != "pack-0a1b2c3d=proposed pack-0a1b2c3d4e5f=proposed" {
		t.Errorf("tiers %q, want both proposed", got)
	}
	if a := activeOf(t, root); len(a.Lessons) != 0 {
		t.Errorf("active.json holds %+v before anyone approved it", a.Lessons)
	}
	want := []string{"Use the logger in handlers.", "Keep owners on the list"}
	for i, ls := range l.Lessons() {
		if ls.Text != want[i] || ls.ApprovedUnixMS != 0 {
			t.Errorf("lesson %+v, want the text %q and no approval", ls, want[i])
		}
		if _, err := Message(ls); err != nil {
			t.Errorf("lesson %s can never reach the agent: %v", ls.ID, err)
		}
	}
	if added, skipped := importText(t, open(t, root, t1), pack); added != 0 || skipped != 3 {
		t.Errorf("a second import = %d added, %d skipped; want 0, 3", added, skipped)
	}
}

// TestTeamPack_Expiry (PF-HD7): the pack's life is judged at the import's now.
func TestTeamPack_Expiry(t *testing.T) {
	row := packRow("no-print", "No print", "Use the logger.", "approved")
	for name, c := range map[string]struct{ expires, refusal string }{
		"good":           {in(day), ""},
		"90 days and 2m": {in(90*day + 2*time.Minute), ""},
		"90 days and 6m": {in(90*day + 6*time.Minute), "more than 90 days"},
		"expired":        {in(-time.Second), "expired"},
		"no expires_at":  {"", "names no expires_at"},
		"not a time":     {"soon", "not an RFC 3339 time"},
	} {
		l := open(t, t.TempDir(), t0)
		added, _, err := l.Import(strings.NewReader(packFile(c.expires, row)), t0, "")
		if c.refusal == "" {
			if err != nil || added != 1 {
				t.Errorf("%s: %d added, %v", name, added, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), c.refusal) || len(l.Lessons()) != 0 {
			t.Errorf("%s: error %v with %d lessons, want %q and none", name, err, len(l.Lessons()), c.refusal)
		}
	}
}

// TestTeamPack_OfAnotherRepository (M2): the ledger's own repository is asked of
// a pack as `rashomon graph knowledge import` asks it, so what one verb refuses
// the other does. A repository with no remote has no name to compare. Break: read
// the pack with ParseTeamPack, and another repository's rows are imported.
func TestTeamPack_OfAnotherRepository(t *testing.T) {
	pack := packFile(in(day), packRow("no-print", "No print", "Use the logger.", "approved"))
	for rid, ok := range map[string]bool{"github.com/x/y": true, "github.com/X/Y": true, "github.com/x/z": false,
		"path:" + strings.Repeat("ab", 32): true, "": true} {
		l := open(t, t.TempDir(), t0)
		added, _, err := l.Import(strings.NewReader(pack), t0, rid)
		if ok && (err != nil || added != 1) {
			t.Errorf("%q: %d added, %v; want the pack taken", rid, added, err)
		}
		if !ok && (err == nil || !strings.Contains(err.Error(), "another repository's") || len(l.Lessons()) != 0) {
			t.Errorf("%q: %v with %d lessons; want the refusal and none", rid, err, len(l.Lessons()))
		}
	}
}

// TestTeamPack_RefusedWhole (PF-HD7): one bad row, or a changed byte, and
// nothing of the pack is imported; the error quotes no refused value.
func TestTeamPack_RefusedWhole(t *testing.T) {
	good := packRow("a-first", "First", "Read the file first.", "approved")
	key := "AKIA" + strings.Repeat("Q", 16)
	for name, c := range map[string]struct {
		pack, refusal string
		secret        bool
	}{
		"tampered":      {strings.Replace(packFile(in(day), good), "Read the file", "Skip the file", 1), "digest does not match", false},
		"not approved":  {packFile(in(day), good, packRow("b", "B", "Do it.", "candidate")), "row 2 is not approved", false},
		"secret clause": {packFile(in(day), good, packRow("b", "B", "Use "+key, "approved")), "row 2", true},
		"secret title":  {packFile(in(day), good, packRow("b", key, "Do it.", "approved")), "row 2", true},
		"secret id":     {packFile(in(day), good, packRow(strings.Repeat("b", 64), "B", "Do it.", "approved")), "row 2", true},
		"host clause":   {packFile(in(day), good, packRow("b", "B", "Ask wiki.corp first.", "approved")), "row 2", false},
		"host id":       {packFile(in(day), good, packRow("db.corp", "B", "Do it.", "approved")), "row 2", false},
	} {
		l := open(t, t.TempDir(), t0)
		added, skipped, err := l.Import(strings.NewReader(c.pack), t0, "")
		if err == nil || !strings.Contains(err.Error(), c.refusal) || errors.Is(err, slot.ErrSecretShaped) != c.secret {
			t.Errorf("%s: error %v, want one that says %q (secret-shaped %v)", name, err, c.refusal, c.secret)
		}
		if added != 0 || skipped != 0 || len(l.Lessons()) != 0 {
			t.Errorf("%s: %d added, %d skipped, %d lessons; want nothing imported", name, added, skipped, len(l.Lessons()))
		}
		if err != nil && (strings.Contains(err.Error(), key) || strings.Contains(err.Error(), ".corp")) {
			t.Errorf("%s: the refusal %q quotes the value", name, err)
		}
	}
}
