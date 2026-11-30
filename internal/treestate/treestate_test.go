package treestate

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"
)

// aKey is the install key of every walk here.
var aKey = []byte("treestate test key")

// fixedNow is a clock that never moves, and farDeadline a deadline an hour
// past it, so no walk here is cut by time unless a row moves its own clock.
func fixedNow() time.Time { return time.Unix(1_700_000_000, 0) }

var farDeadline = fixedNow().Add(time.Hour)

// plantFiles writes each rel under root with its own path as its content, so
// a file's size is the length of its path.
func plantFiles(t *testing.T, root string, rels ...string) {
	t.Helper()
	for _, rel := range rels {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(rel), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// listEvery is a Filter.Listed that lists every file.
func listEvery(string) bool { return true }

// asideAsker is a Filter.Aside that sets aside the paths in set and keeps a
// copy of each list of paths it was asked with.
type asideAsker struct {
	set   map[string]bool
	asked [][]string
}

func (a *asideAsker) answer(rels []string) []bool {
	a.asked = append(a.asked, slices.Clone(rels))
	out := make([]bool, len(rels))
	for i, rel := range rels {
		out[i] = a.set[rel]
	}
	return out
}

// checkSection checks one section of a walk of plantFiles' files: one row per
// path, in key order, each keyed by its path and sized by it, and the paths,
// in any order, equal to want.
func checkSection(t *testing.T, label string, rows Table, rels, want []string) {
	t.Helper()
	got := slices.Clone(rels)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("%s paths %q, want %q", label, got, want)
	}
	if len(rows) != len(rels) {
		t.Fatalf("%s: %d rows for %d paths", label, len(rows), len(rels))
	}
	mac := domainMAC(aKey, pathDomain)
	var prev Key
	for i, rel := range rels {
		if rows[i].Key != keyed(mac, rel) {
			t.Errorf("%s row %d is not keyed by %q", label, i, rel)
		}
		if rows[i].Size != int64(len(rel)) {
			t.Errorf("%s row %d: size %d, want %d", label, i, rows[i].Size, len(rel))
		}
		if i > 0 && bytes.Compare(prev[:], rows[i].Key[:]) >= 0 {
			t.Errorf("%s row %d is not above the row before it", label, i)
		}
		prev = rows[i].Key
	}
}

// rowBytes is r as a table lays a row out: its key, then its size and its
// time, 8 bytes each, big-endian.
func rowBytes(r Row) []byte {
	b := append([]byte(nil), r.Key[:]...)
	b = binary.BigEndian.AppendUint64(b, uint64(r.Size))
	return binary.BigEndian.AppendUint64(b, uint64(r.Mod))
}

// rowsBytes is the rows of tab laid out one after another.
func rowsBytes(tab Table) []byte {
	var b []byte
	for _, r := range tab {
		b = append(b, rowBytes(r)...)
	}
	return b
}

// rowWith is a row whose key is first and fifteen zero bytes.
func rowWith(first byte, size int64) Row {
	var k Key
	k[0] = first
	return Row{Key: k, Size: size, Mod: 7}
}

// TestWalkSetsAside checks that Filter.Aside is asked once, with every listed
// path in walk order, and that the paths it marks are the rows of the aside
// section and no others: each section in key order, keyed and sized as the
// deciding rows, no key in both.
func TestWalkSetsAside(t *testing.T) {
	root := t.TempDir()
	plantFiles(t, root, "a.go", "app/b.go", "app/c.go", "d.go")
	asker := &asideAsker{set: map[string]bool{"app/c.go": true, "d.go": true}}
	w, ok := Walk(root, aKey, Filter{Listed: listEvery, Aside: asker.answer}, farDeadline, fixedNow)
	if !ok {
		t.Fatal("the walk is no table")
	}
	wantAsked := [][]string{{"a.go", "app/b.go", "app/c.go", "d.go"}}
	if !reflect.DeepEqual(asker.asked, wantAsked) {
		t.Errorf("Aside asked with %q, want once with %q", asker.asked, wantAsked)
	}
	checkSection(t, "deciding", w.Table, w.Rels, []string{"a.go", "app/b.go"})
	checkSection(t, "aside", w.Aside, w.AsideRels, []string{"app/c.go", "d.go"})
	if !disjoint(w.Table, w.Aside) {
		t.Error("a key is in both sections")
	}
}

// TestWalkAsideSetsNone checks the answers that set no file aside: nil, an
// answer of another length than the paths asked, and all false. Each walk
// equals the walk with no Aside, is encoded in the first form, and has one
// digest.
func TestWalkAsideSetsNone(t *testing.T) {
	root := t.TempDir()
	plantFiles(t, root, "a.go", "app/b.go", "d.go")
	base, ok := Walk(root, aKey, Filter{Listed: listEvery}, farDeadline, fixedNow)
	if !ok {
		t.Fatal("the walk with no Aside is no table")
	}
	rows := []struct {
		name   string
		answer []bool
	}{
		{"nil", nil},
		{"one short", []bool{true, true}},
		{"one long", []bool{true, true, true, true}},
		{"all false", []bool{false, false, false}},
	}
	for _, row := range rows {
		f := Filter{Listed: listEvery, Aside: func([]string) []bool { return row.answer }}
		w, ok := Walk(root, aKey, f, farDeadline, fixedNow)
		if !ok {
			t.Errorf("%s: the walk is no table", row.name)
			continue
		}
		if !reflect.DeepEqual(w, base) {
			t.Errorf("%s: walk %+v, want the walk with no Aside %+v", row.name, w, base)
		}
		if !bytes.HasPrefix(w.Encode(Header{}), []byte(magic)) {
			t.Errorf("%s: not encoded in the first form", row.name)
		}
		if w.Digest() != w.StateDigest() {
			t.Errorf("%s: Digest differs from StateDigest with no row aside", row.name)
		}
	}
}

// TestWalkAsideNotAskedWithoutFiles checks that a walk that lists no file
// never asks Filter.Aside.
func TestWalkAsideNotAskedWithoutFiles(t *testing.T) {
	root := t.TempDir()
	plantFiles(t, root, "a.go")
	asker := &asideAsker{}
	f := Filter{Listed: func(string) bool { return false }, Aside: asker.answer}
	w, ok := Walk(root, aKey, f, farDeadline, fixedNow)
	if !ok || len(w.Table) != 0 || len(w.Aside) != 0 {
		t.Errorf("walk of no listed file: ok %v, %d rows, %d aside; want an empty table", ok, len(w.Table), len(w.Aside))
	}
	if len(asker.asked) != 0 {
		t.Errorf("Aside asked %d times, want never", len(asker.asked))
	}
}

// TestWalkAsideAnswerPastDeadline checks that the walk reads its deadline
// after the answer: an answer given at the deadline keeps the table and its
// aside row, one given a nanosecond past it makes the walk no table.
func TestWalkAsideAnswerPastDeadline(t *testing.T) {
	root := t.TempDir()
	plantFiles(t, root, "a.go", "d.go")
	deadline := fixedNow().Add(time.Second)
	rows := []struct {
		name  string
		at    time.Time
		table bool
	}{
		{"answered at the deadline", deadline, true},
		{"answered a nanosecond past it", deadline.Add(time.Nanosecond), false},
	}
	for _, row := range rows {
		clock := fixedNow()
		now := func() time.Time { return clock }
		aside := func([]string) []bool {
			clock = row.at
			return []bool{false, true}
		}
		w, ok := Walk(root, aKey, Filter{Listed: listEvery, Aside: aside}, deadline, now)
		if ok != row.table {
			t.Errorf("%s: table %v, want %v", row.name, ok, row.table)
		}
		if ok && !slices.Equal(w.AsideRels, []string{"d.go"}) {
			t.Errorf("%s: aside %q, want [d.go]", row.name, w.AsideRels)
		}
	}
}

// TestEncodeForms checks the two layouts a walk of no skipped folder takes:
// with no row aside, magic, the header and the rows, byte for byte the
// layout before the aside section, and Digest the SHA-256 of the rows; with
// a row aside, magic3, the header, the deciding rows, a skipped count of 0,
// the aside count and the aside rows, read back by Decode as the two sections
// with no paths, and Digest over the three counts and both sections.
func TestEncodeForms(t *testing.T) {
	root := t.TempDir()
	plantFiles(t, root, "a.go", "app/b.go", "d.go")
	h := Header{Family: FamilyKey(aKey, "runner", "/p"), Root: RootKey(aKey, "/p")}
	head := append([]byte(nil), h.Family[:]...)
	head = append(head, h.Root[:]...)

	plain, ok := Walk(root, aKey, Filter{Listed: listEvery}, farDeadline, fixedNow)
	if !ok {
		t.Fatal("the walk with no Aside is no table")
	}
	want := append([]byte(magic), head...)
	want = binary.BigEndian.AppendUint32(want, uint32(len(plain.Table)))
	want = append(want, rowsBytes(plain.Table)...)
	if !bytes.Equal(plain.Encode(h), want) {
		t.Error("a walk with no row aside is not encoded as before the aside section")
	}
	sum := sha256.Sum256(rowsBytes(plain.Table))
	if plain.Digest() != hex.EncodeToString(sum[:]) || plain.StateDigest() != plain.Digest() {
		t.Error("a walk with no row aside does not digest its rows alone")
	}

	asker := &asideAsker{set: map[string]bool{"d.go": true}}
	split, ok := Walk(root, aKey, Filter{Listed: listEvery, Aside: asker.answer}, farDeadline, fixedNow)
	if !ok {
		t.Fatal("the walk with an Aside is no table")
	}
	want = append([]byte(magic3), head...)
	want = binary.BigEndian.AppendUint32(want, uint32(len(split.Table)))
	want = append(want, rowsBytes(split.Table)...)
	want = binary.BigEndian.AppendUint32(want, 0)
	want = binary.BigEndian.AppendUint32(want, uint32(len(split.Aside)))
	want = append(want, rowsBytes(split.Aside)...)
	enc := split.Encode(h)
	if !bytes.Equal(enc, want) {
		t.Error("a walk with a row aside is not encoded in the third form")
	}
	gotH, back, ok := Decode(enc)
	if !ok || gotH != h {
		t.Fatalf("Decode of the third form: ok %v, header equal %v", ok, gotH == h)
	}
	if !reflect.DeepEqual(back, Walked{Table: split.Table, Aside: split.Aside}) {
		t.Errorf("Decode gave %+v, want the two sections with no paths", back)
	}
	if back.Digest() != split.Digest() || !bytes.Equal(back.Encode(h), enc) {
		t.Error("a table read back does not digest or encode as its walk")
	}
	pre := binary.BigEndian.AppendUint32(nil, uint32(len(split.Table)))
	pre = binary.BigEndian.AppendUint32(pre, 0)
	pre = binary.BigEndian.AppendUint32(pre, uint32(len(split.Aside)))
	pre = append(pre, rowsBytes(split.Table)...)
	pre = append(pre, rowsBytes(split.Aside)...)
	sum = sha256.Sum256(pre)
	if split.Digest() != hex.EncodeToString(sum[:]) {
		t.Error("Digest of a walk with a row aside is not over the three counts and both sections")
	}
}

// TestStateDigestDecidingRowsAlone checks that StateDigest and the
// before-call file read the deciding rows alone, so a walk that sets a file
// aside digests as a walk that never listed it, and a change to that file
// alone moves Digest and the aside compare, never StateDigest or Changed.
func TestStateDigestDecidingRowsAlone(t *testing.T) {
	root := t.TempDir()
	plantFiles(t, root, "a.go", "app/b.go", "d.go")
	asker := &asideAsker{set: map[string]bool{"d.go": true}}
	f := Filter{Listed: listEvery, Aside: asker.answer}
	split, ok := Walk(root, aKey, f, farDeadline, fixedNow)
	if !ok {
		t.Fatal("the walk with an Aside is no table")
	}
	unlisted, ok := Walk(root, aKey, Filter{Listed: func(rel string) bool { return rel != "d.go" }}, farDeadline, fixedNow)
	if !ok {
		t.Fatal("the walk that does not list d.go is no table")
	}
	rk := RootKey(aKey, root)
	if split.StateDigest() != unlisted.StateDigest() || !bytes.Equal(EncodePre(rk, split), EncodePre(rk, unlisted)) {
		t.Error("the deciding rows' digest reads the row set aside")
	}
	if split.Digest() == unlisted.Digest() {
		t.Error("Digest does not bind the row set aside")
	}
	_, digest, skipped, ok := DecodePre(EncodePre(rk, split))
	if !ok || skipped != 0 || digest != split.StateDigest() {
		t.Errorf("the before-call file: ok %v, skipped %d, digest equal %v", ok, skipped, digest == split.StateDigest())
	}

	if err := os.WriteFile(filepath.Join(root, "d.go"), []byte("a body longer than its path"), 0o644); err != nil {
		t.Fatal(err)
	}
	moved, ok := Walk(root, aKey, f, farDeadline, fixedNow)
	if !ok {
		t.Fatal("the walk after the change is no table")
	}
	if moved.StateDigest() != split.StateDigest() {
		t.Error("a change to the row set aside alone moved StateDigest")
	}
	if moved.Digest() == split.Digest() {
		t.Error("a change to the row set aside alone left Digest as it was")
	}
	if changed, gone := Changed(split, moved, false); len(changed) != 0 || gone != 0 {
		t.Errorf("Changed %q, %d gone; want nothing", changed, gone)
	}
	if changed, gone := AsideChanged(split, moved, false); !slices.Equal(changed, []string{"d.go"}) || gone != 0 {
		t.Errorf("AsideChanged %q, %d gone; want [d.go], 0", changed, gone)
	}
}

// TestDecodeAsideRefusals checks what Decode refuses in the third form: an
// aside section of no rows, a key in both sections, aside rows out of key
// order or repeated, a trailing or a missing byte, skipped folders over
// MaxSkipped and two sections over MaxFiles, each beside the table it
// takes at the limit.
func TestDecodeAsideRefusals(t *testing.T) {
	h := Header{Family: FamilyKey(aKey, "runner", "/p"), Root: RootKey(aKey, "/p")}
	one, two, three := rowWith(1, 1), rowWith(2, 2), rowWith(3, 3)
	valid := Walked{Table: Table{one, three}, Aside: Table{two}}.Encode(h)
	empty := Walked{Table: Table{one, three}}.Encode(h)
	copy(empty, magic3)
	empty = append(empty, 0, 0, 0, 0, 0, 0, 0, 0)
	trailing := append(slices.Clone(valid), 0)
	cut := len(valid) - 1
	short := valid[:cut]

	over := MaxSkipped + 1
	keys := make([]Key, 0, over)
	for i := 1; i <= over; i++ {
		var k Key
		k[0] = 0x80
		k[15] = byte(i)
		keys = append(keys, k)
	}
	overSkipped := Walked{Table: Table{one}, Skipped: keys, Aside: Table{two}}.Encode(h)
	atSkipped := Walked{Table: Table{one}, Skipped: keys[1:], Aside: Table{two}}.Encode(h)

	big := make(Table, 0, MaxFiles)
	for i := 1; i <= MaxFiles; i++ {
		var k Key
		k[0] = 0x40
		binary.BigEndian.PutUint32(k[12:], uint32(i))
		big = append(big, Row{Key: k, Size: 1, Mod: 1})
	}
	lone := Table{rowWith(0xff, 1)}
	overFiles := Walked{Table: lone, Aside: big}.Encode(h)
	atFiles := Walked{Table: lone, Aside: big[1:]}.Encode(h)

	rows := []struct {
		name string
		enc  []byte
		ok   bool
	}{
		{"the third form", valid, true},
		{"an aside section of no rows", empty, false},
		{"a key in both sections", Walked{Table: Table{one, three}, Aside: Table{three}}.Encode(h), false},
		{"aside rows out of key order", Walked{Table: Table{one}, Aside: Table{three, two}}.Encode(h), false},
		{"an aside key twice", Walked{Table: Table{one}, Aside: Table{two, two}}.Encode(h), false},
		{"a trailing byte", trailing, false},
		{"one byte short", short, false},
		{"skipped folders at MaxSkipped", atSkipped, true},
		{"skipped folders over MaxSkipped", overSkipped, false},
		{"two sections at MaxFiles", atFiles, true},
		{"two sections over MaxFiles", overFiles, false},
	}
	for _, row := range rows {
		if _, _, ok := Decode(row.enc); ok != row.ok {
			t.Errorf("%s: Decode ok %v, want %v", row.name, ok, row.ok)
		}
	}
}

// crossRow is one compare of an earlier walk with a later one, by Changed
// and by AsideChanged, and what each reports.
type crossRow struct {
	name       string
	then       Walked
	now        Walked
	bothOnly   bool
	changed    []string
	gone       int
	asideNamed []string
	asideGone  int
}

// TestChangedAcrossSections checks the two compares over the two sections: a
// row set aside at both walks is AsideChanged's alone; a file that crossed
// between the sections reads as gone from or new to the deciding rows
// whatever bothOnly says, and as nothing in the aside compare; with no row
// aside at either walk, bothOnly alone decides a row one side holds.
func TestChangedAcrossSections(t *testing.T) {
	r, resized, s := rowWith(1, 10), rowWith(1, 11), rowWith(2, 20)
	x, y := []string{"x.go"}, []string{"y.go"}
	rows := []crossRow{
		{"an aside row resized", Walked{Aside: Table{r}}, Walked{Aside: Table{resized}, AsideRels: x}, false, nil, 0, x, 0},
		{"an aside row resized, both only", Walked{Aside: Table{r}}, Walked{Aside: Table{resized}, AsideRels: x}, true, nil, 0, x, 0},
		{"a deciding row set aside", Walked{Table: Table{r}}, Walked{Aside: Table{r}, AsideRels: x}, false, nil, 1, nil, 0},
		{"a deciding row set aside, both only", Walked{Table: Table{r}}, Walked{Aside: Table{r}, AsideRels: x}, true, nil, 1, nil, 0},
		{"an aside row deciding again", Walked{Aside: Table{r}}, Walked{Table: Table{r}, Rels: x}, false, x, 0, nil, 0},
		{"an aside row deciding again, both only", Walked{Aside: Table{r}}, Walked{Table: Table{r}, Rels: x}, true, x, 0, nil, 0},
		{"an aside row gone", Walked{Aside: Table{r}}, Walked{}, false, nil, 0, nil, 1},
		{"an aside row gone, both only", Walked{Aside: Table{r}}, Walked{}, true, nil, 0, nil, 0},
		{"a new aside row", Walked{}, Walked{Aside: Table{r}, AsideRels: x}, false, nil, 0, x, 0},
		{"a new aside row, both only", Walked{}, Walked{Aside: Table{r}, AsideRels: x}, true, nil, 0, nil, 0},
		{"a new deciding row, no aside", Walked{}, Walked{Table: Table{s}, Rels: y}, false, y, 0, nil, 0},
		{"a new deciding row, no aside, both only", Walked{}, Walked{Table: Table{s}, Rels: y}, true, nil, 0, nil, 0},
		{"a deciding row gone, no aside, both only", Walked{Table: Table{s}}, Walked{}, true, nil, 0, nil, 0},
		{"equal deciding rows beside a resized aside row", Walked{Table: Table{s}, Aside: Table{r}}, Walked{Table: Table{s}, Rels: y, Aside: Table{resized}, AsideRels: x}, false, nil, 0, x, 0},
	}
	for _, row := range rows {
		changed, gone := Changed(row.then, row.now, row.bothOnly)
		if !slices.Equal(changed, row.changed) || gone != row.gone {
			t.Errorf("%s: Changed %q, %d gone; want %q, %d", row.name, changed, gone, row.changed, row.gone)
		}
		named, asideGone := AsideChanged(row.then, row.now, row.bothOnly)
		if !slices.Equal(named, row.asideNamed) || asideGone != row.asideGone {
			t.Errorf("%s: AsideChanged %q, %d gone; want %q, %d", row.name, named, asideGone, row.asideNamed, row.asideGone)
		}
	}
}
