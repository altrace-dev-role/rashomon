package learn

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// pairRow is a row a pair writer would append for npm-ci.
func pairRow(session string, at int64, label steer.Label, closed bool) LabelV3 {
	return LabelV3{V: 3, LessonID: "npm-ci", SessionID: session, AtUnixMS: at, Seq: 2881, Label: label, Rule: RuleV2,
		EvidenceSeq: 2853, Arm: ArmHoldout, Mode: ModePreventive, TriggerSeq: 2841, Given: []int64{2841, 3741}, Opportunities: 1, Closed: closed}
}

// TestROW8_APairsRowsAreAppendedSigned: AppendLabelV3 is the one way a row of
// a pair reaches labels.ndjson. The rows are signed with the state (a row
// left unsigned quarantines every lesson at the next read), the ledger in
// memory and a reopened one agree on them, and they move no tally and no
// tier. Forty more with stamps of the clock's size are all kept, in one
// save.
func TestROW8_APairsRowsAreAppendedSigned(t *testing.T) {
	root := t.TempDir()
	l := open(t, root, t0)
	importText(t, l, twoLessons)
	if err := l.Approve("npm-ci", t1); err != nil {
		t.Fatal(err)
	}
	rows := []LabelV3{pairRow(realSession, realStamp, steer.LabelUnresolved, false), pairRow(realSession, realStamp+60_000, steer.LabelRefuted, true)}
	if err := l.AppendLabelV3(rows...); err != nil {
		t.Fatal(err)
	}
	more := make([]LabelV3, 40)
	for i := range more {
		more[i] = pairRow(realSession, realStamp+int64(i+2)*7_919_333, steer.LabelRefuted, true)
	}
	if err := l.AppendLabelV3(more...); err != nil {
		t.Fatalf("forty rows with real stamps: %v", err)
	}
	want := append(rows, more...)
	check := func(l *Ledger, where string) {
		t.Helper()
		if got := l.LabelRows(); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %d rows, want the %d appended, in order\n got %+v", where, len(got), len(want), got)
		}
		if tl := l.Tally("npm-ci"); tl != (Tally{}) || tiers(l) != "go-test-cwd=proposed npm-ci=probation" {
			t.Errorf("%s: tally %+v, tiers %q; a pair's row moved one", where, tl, tiers(l))
		}
		if !l.Labeled("npm-ci", realSession) {
			t.Errorf("%s: the index does not hold the pair, as it does once the file is read again", where)
		}
	}
	check(l, "in memory")
	l = open(t, root, t1)
	if l.Quarantined {
		t.Fatal("the rows were left unsigned: the reopened ledger is quarantined")
	}
	check(l, "reopened")
}

// TestROW8_AppendLabelV3Refuses: a read-only ledger, a lesson the ledger does
// not hold, a row Line would not write and a secret-shaped word are each
// refused, and so is a batch that holds one such row: nothing of it is
// written, so the file is as it was.
func TestROW8_AppendLabelV3Refuses(t *testing.T) {
	root := t.TempDir()
	l := open(t, root, t0)
	importText(t, l, twoLessons)
	if err := l.AppendLabelV3(pairRow("s0", 1, steer.LabelUnresolved, false)); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(l.dir, FileLabels)
	before, err := os.ReadFile(path)
	if err != nil || len(before) == 0 {
		t.Fatalf("no row was written to start from (%v)", err)
	}
	ok := pairRow("s1", 2, steer.LabelConfirmed, false)
	edit := func(f func(*LabelV3)) LabelV3 { r := ok; f(&r); return r }
	for name, rows := range map[string][]LabelV3{
		"a lesson the ledger does not hold": {edit(func(r *LabelV3) { r.LessonID = "nope" })},
		"a version that is not 3":           {edit(func(r *LabelV3) { r.V = 2 })},
		"an arm that is none":               {edit(func(r *LabelV3) { r.Arm = "" })},
		"a batch whose second row is bad":   {ok, edit(func(r *LabelV3) { r.Mode = "later" })},
	} {
		if err := l.AppendLabelV3(rows...); err == nil {
			t.Errorf("%s was appended", name)
		}
	}
	if err := l.AppendLabelV3(edit(func(r *LabelV3) { r.SessionID = hexSecret })); !errors.Is(err, slot.ErrSecretShaped) {
		t.Errorf("a secret-shaped session id: %v, want slot.ErrSecretShaped", err)
	}
	ro, err := OpenReadOnly(root, project)
	if err != nil {
		t.Fatal(err)
	}
	if err := ro.AppendLabelV3(ok); !errors.Is(err, ErrReadOnly) {
		t.Errorf("a read-only ledger: %v, want ErrReadOnly", err)
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(after, before) {
		t.Errorf("a refused row changed labels.ndjson:\n was %s\n now %s", before, after)
	}
	if l := open(t, root, t1); l.Quarantined || len(l.LabelRows()) != 1 {
		t.Errorf("after the refusals: quarantined %v, %d rows; want the one row, signed", l.Quarantined, len(l.LabelRows()))
	}
}
