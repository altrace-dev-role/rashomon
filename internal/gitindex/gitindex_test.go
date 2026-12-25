package gitindex

import (
	"crypto/sha1"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"strings"
	"testing"
)

// ixEntry is one entry for indexBody. high holds the flag bits above the
// 12-bit name length (extended, stage); ext is the second flag word, written
// only when high holds the extended bit 0x4000.
type ixEntry struct {
	name string
	mode uint32
	high uint16
	ext  uint16
}

// regular lists entries of mode 100644 for names, in the order given.
func regular(names ...string) []ixEntry {
	out := make([]ixEntry, 0, len(names))
	for _, name := range names {
		out = append(out, ixEntry{name: name, mode: 0o100644})
	}
	return out
}

// indexBody writes the header and entries of a version 2, 3 or 4 index whose
// object names are oid bytes long, without the trailing checksum.
func indexBody(version uint32, oid int, entries []ixEntry) []byte {
	out := []byte("DIRC")
	out = binary.BigEndian.AppendUint32(out, version)
	count := uint32(len(entries))
	out = binary.BigEndian.AppendUint32(out, count)
	prev := ""
	for _, ent := range entries {
		out = appendEntry(out, version, oid, ent, prev)
		prev = ent.name
	}
	return out
}

// appendEntry writes one entry as gitformat-index(5) lays it out: 40 bytes
// of stat data with the mode at 24, the object name (zeros), the flags, the
// second flag word when extended, then the name padded with 1 to 8 NULs to a
// multiple of 8 bytes, or in version 4 the strip count and the NUL-ended
// suffix. Every strip in these tests is under 128, a one-byte varint.
func appendEntry(out []byte, version uint32, oid int, ent ixEntry, prev string) []byte {
	start := len(out)
	stat := make([]byte, 40)
	binary.BigEndian.PutUint32(stat[24:28], ent.mode)
	out = append(out, stat...)
	out = append(out, make([]byte, oid)...)
	nameLen := uint16(0xFFF)
	if len(ent.name) < 0xFFF {
		nameLen = uint16(len(ent.name))
	}
	flags := ent.high | nameLen
	out = binary.BigEndian.AppendUint16(out, flags)
	if ent.high&0x4000 != 0 {
		out = binary.BigEndian.AppendUint16(out, ent.ext)
	}
	if version == 4 {
		common := 0
		for common < len(prev) && common < len(ent.name) && prev[common] == ent.name[common] {
			common++
		}
		strip := len(prev) - common
		out = append(out, byte(strip))
		out = append(out, ent.name[common:]...)
		return append(out, 0)
	}
	out = append(out, ent.name...)
	size := len(out) - start
	rem := size % 8
	padLen := 8 - rem
	return append(out, make([]byte, padLen)...)
}

// seal appends the SHA-1 of body, as a SHA-1 repository writes the index.
func seal(body []byte) []byte {
	sum := sha1.Sum(body)
	out := append([]byte(nil), body...)
	return append(out, sum[:]...)
}

// seal256 appends the SHA-256 of body, as a SHA-256 repository writes it.
func seal256(body []byte) []byte {
	sum := sha256.Sum256(body)
	out := append([]byte(nil), body...)
	return append(out, sum[:]...)
}

// patched returns a copy of data with the bytes at off replaced by repl.
func patched(data []byte, off int, repl ...byte) []byte {
	out := append([]byte(nil), data...)
	copy(out[off:], repl)
	return out
}

// wantRefused parses data and fails unless the index is refused whole with
// reason. It returns the refusal, nil when there was none.
func wantRefused(t *testing.T, label string, data []byte, reason string) *Refusal {
	t.Helper()
	ix, err := Parse(data)
	if ix != nil {
		t.Errorf("%s: got an index of %d entries, want none", label, ix.Entries)
	}
	var rf *Refusal
	if !errors.As(err, &rf) {
		t.Errorf("%s: error %v, want a *Refusal", label, err)
		return nil
	}
	if rf.Reason != reason {
		t.Errorf("%s: reason %q, want %q", label, rf.Reason, reason)
	}
	return rf
}

// TestParseHolds checks Holds: a name the index holds as it is or in ASCII
// lower case, and any path under a gitlink, "since git does not walk into a
// submodule's folder"; a symbolic link is not a folder.
func TestParseHolds(t *testing.T) {
	entries := []ixEntry{
		{name: "a.txt", mode: 0o100644},
		{name: "dir/b.go", mode: 0o100755},
		{name: "link", mode: 0o120000},
		{name: "mod", mode: 0o160000},
		{name: "sub/mod", mode: 0o160000},
	}
	ix, err := Parse(seal(indexBody(2, sha1.Size, entries)))
	if err != nil {
		t.Fatal(err)
	}
	if ix.Version != 2 || ix.Hash != "sha1" || ix.Entries != 5 {
		t.Errorf("version %d hash %s entries %d, want 2 sha1 5", ix.Version, ix.Hash, ix.Entries)
	}
	rows := []struct {
		rel  string
		want bool
	}{
		{"a.txt", true},
		{"A.TXT", true},
		{"dir/b.go", true},
		{"Dir/B.go", true},
		{"dir", false},
		{"b.go", false},
		{"link", true},
		{"link/x", false},
		{"mod", true},
		{"mod/x/y", true},
		{"MOD/x", true},
		{"module/x", false},
		{"sub/mod/x", true},
		{"sub/x", false},
		{"other", false},
	}
	for _, row := range rows {
		if got := ix.Holds(row.rel); got != row.want {
			t.Errorf("Holds(%q) = %v, want %v", row.rel, got, row.want)
		}
	}
}

// TestParseForms reads each accepted form, with and without a stop that
// never says true: versions 2, 3 and 4, a SHA-256 trailer, conflict stages,
// a name of 0xFFF bytes or more, an optional extension and no entries.
func TestParseForms(t *testing.T) {
	never := func() bool { return false }
	staged := []ixEntry{
		{name: "c.txt", mode: 0o100644, high: 0x1000},
		{name: "c.txt", mode: 0o100644, high: 0x2000},
		{name: "c.txt", mode: 0o100644, high: 0x3000},
	}
	intent := []ixEntry{{name: "new.go", mode: 0o100644, high: 0x4000, ext: 0x2000}}
	// maxPathV4 bytes: over the 0xFFF the length field can say, and the
	// longest name versions 2 and 3 may hold (TestW8A4_ANameV2HoldsIsBounded).
	long := strings.Repeat("n", maxPathV4)
	withTree := indexBody(2, sha1.Size, regular("a"))
	withTree = append(withTree, "TREE"...)
	withTree = binary.BigEndian.AppendUint32(withTree, 4)
	withTree = append(withTree, 0, 0, 0, 0)
	rows := []struct {
		label   string
		data    []byte
		version int
		hash    string
		entries int
		held    []string
	}{
		{"version 2, byte order", seal(indexBody(2, sha1.Size, regular("a.c", "a/b"))), 2, "sha1", 2, []string{"a.c", "a/b"}},
		{"version 3 intent-to-add", seal(indexBody(3, sha1.Size, intent)), 3, "sha1", 1, []string{"new.go"}},
		{"version 4 prefixes", seal(indexBody(4, sha1.Size, regular("dir/a", "dir/b", "dir/sub/c", "e"))), 4, "sha1", 4, []string{"dir/a", "dir/b", "dir/sub/c", "e"}},
		{"sha256", seal256(indexBody(2, sha256.Size, regular("a", "b"))), 2, "sha256", 2, []string{"a", "b"}},
		{"stages 1 to 3", seal(indexBody(2, sha1.Size, staged)), 2, "sha1", 3, []string{"c.txt"}},
		{"name of 4096 bytes", seal(indexBody(2, sha1.Size, regular(long))), 2, "sha1", 1, []string{long}},
		{"optional extension", seal(withTree), 2, "sha1", 1, []string{"a"}},
		{"no entries", seal(indexBody(2, sha1.Size, nil)), 2, "sha1", 0, nil},
	}
	for _, row := range rows {
		for _, stop := range []func() bool{nil, never} {
			ix, err := ParseBy(row.data, stop)
			if err != nil {
				t.Errorf("%s: %v", row.label, err)
				continue
			}
			if ix.Version != row.version || ix.Hash != row.hash || ix.Entries != row.entries {
				t.Errorf("%s: version %d hash %s entries %d, want %d %s %d", row.label, ix.Version, ix.Hash, ix.Entries, row.version, row.hash, row.entries)
			}
			for _, name := range row.held {
				if !ix.Holds(name) {
					t.Errorf("%s: does not hold %q", row.label, name)
				}
			}
		}
	}
	empty, err := Parse(seal(indexBody(2, sha1.Size, nil)))
	if err != nil || empty.Holds("a") {
		t.Errorf("empty index: error %v", err)
	}
}

// TestParseRefusals holds one row for each reason Parse refuses an index.
// The base index is one version 2 entry "abc": its flags sit at bytes 72 and
// 73, its name at 74 to 76 and its padding at 77 to 83.
func TestParseRefusals(t *testing.T) {
	one := indexBody(2, sha1.Size, regular("abc"))
	good := seal(one)
	if _, err := Parse(good); err != nil {
		t.Fatalf("base index: %v", err)
	}
	const sumFails = "checksum matches neither SHA-1 nor SHA-256"
	const disagrees = "name length disagrees with the flags"

	over := MaxSize + 1
	wantRefused(t, "over MaxSize", make([]byte, over), "file over 33554432 bytes")
	wantRefused(t, "header only", []byte("DIRC"), "shorter than a header and a checksum")
	wantRefused(t, "31 bytes", good[:31], "shorter than a header and a checksum")
	wantRefused(t, "signature", patched(good, 0, 'd'), "signature is not DIRC")
	if rf := wantRefused(t, "version 1", patched(good, 7, 1), "version 1"); rf != nil && rf.Error() != "gitindex: at byte 4: version 1" {
		t.Errorf("version 1: %q", rf.Error())
	}
	wantRefused(t, "version 5", patched(good, 7, 5), "version 5")

	// "Hash checksum over the content of the index file before this
	// checksum"; the zeros index.skipHash writes match neither sum.
	wantRefused(t, "a changed name byte", patched(good, 75, 'x'), sumFails)
	wantRefused(t, "SHA-1 sized zeros", patched(good, len(one), make([]byte, sha1.Size)...), sumFails)
	zeros256 := append([]byte(nil), one...)
	zeros256 = append(zeros256, make([]byte, sha256.Size)...)
	wantRefused(t, "SHA-256 sized zeros", zeros256, sumFails)

	// A stop that says true refuses the index whole, during a checksum or
	// during the entries.
	always := func() bool { return true }
	asks := 0
	second := func() bool {
		asks++
		return asks > 1
	}
	stops := []struct {
		label  string
		stop   func() bool
		offset int
	}{
		{"stop at the first ask", always, len(good)},
		{"stop at the entries", second, 12},
	}
	for _, row := range stops {
		ix, err := ParseBy(good, row.stop)
		var rf *Refusal
		if ix != nil || !errors.As(err, &rf) || rf.Reason != "stopped" || rf.Offset != row.offset {
			t.Errorf("%s: index %v, error %v", row.label, ix, err)
		}
	}

	// The entry count is bounded before any entry is read; a count that
	// fits the bound but not the entries runs out of bytes.
	if rf := wantRefused(t, "count of 1000", seal(patched(one, 10, 0x03, 0xE8)), "1000 entries cannot fit"); rf != nil && rf.Offset != 8 {
		t.Errorf("count of 1000: offset %d, want 8", rf.Offset)
	}
	short := patched(indexBody(2, sha1.Size, regular(strings.Repeat("a", 64))), 11, 2)
	if rf := wantRefused(t, "count past the entries", seal(short), "entry cut short"); rf != nil && rf.Offset != 140 {
		t.Errorf("count past the entries: offset %d, want 140", rf.Offset)
	}

	// "valid values in binary are 1000 (regular file), 1010 (symbolic
	// link) and 1110 (gitlink)"; a sparse folder is mode 040000.
	modes := []struct {
		mode   uint32
		reason string
	}{
		{0o40000, "mode 40000"},
		{0o100664, "mode 100664"},
		{0, "mode 0"},
	}
	for _, row := range modes {
		body := indexBody(2, sha1.Size, []ixEntry{{name: "abc", mode: row.mode}})
		wantRefused(t, row.reason, seal(body), row.reason)
	}

	// "1-bit extended flag (must be zero in version 2)", the skip-worktree
	// bit of sparse checkout, and the reserved and unused bits.
	extRows := []struct {
		label   string
		version uint32
		ext     uint16
		reason  string
	}{
		{"extended flag in version 2", 2, 0, "extended flag in version 2"},
		{"skip-worktree", 3, 0x4000, "skip-worktree entry (sparse checkout)"},
		{"reserved bit", 3, 0x8000, "unknown extended flag bits"},
		{"unused bit", 3, 0x0001, "unknown extended flag bits"},
	}
	for _, row := range extRows {
		ent := ixEntry{name: "abc", mode: 0o100644, high: 0x4000, ext: row.ext}
		body := indexBody(row.version, sha1.Size, []ixEntry{ent})
		wantRefused(t, row.label, seal(body), row.reason)
	}

	// Names: the terminator, the padding and the 12-bit length field.
	wantRefused(t, "name not terminated", seal(one[:77]), "name not terminated")
	wantRefused(t, "padding", seal(patched(one, 78, 'x')), "padding is not NUL")
	wantRefused(t, "length field 2", seal(patched(one, 73, 2)), disagrees)
	wantRefused(t, "length field 0xFFF", seal(patched(one, 72, 0x0F, 0xFF)), disagrees)

	// Version 4: the strip count, a varint at byte 74 for the one entry
	// "a", then the suffix and its NUL.
	v4 := indexBody(4, sha1.Size, regular("a"))
	wantRefused(t, "strip past the previous name", seal(patched(v4, 74, 1)), "prefix length longer than the previous name")
	wantRefused(t, "strip cut short", seal(patched(v4[:75], 74, 0x80)), "bad prefix length")
	huge := append([]byte(nil), v4[:74]...)
	huge = append(huge, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 'a', 0)
	wantRefused(t, "strip past 64 bits", seal(huge), "bad prefix length")
	wantRefused(t, "version 4 name not terminated", seal(v4[:76]), "name not terminated")

	// "The special path components ".", ".." and ".git" (without quotes)
	// are disallowed. Trailing slash is also disallowed."
	for _, name := range []string{"", ".", "..", ".git", "a/.git/b", "/a", "a/", "a//b", "a/./b", "a/../b"} {
		label := "name " + name
		wantRefused(t, label, seal(indexBody(2, sha1.Size, regular(name))), "name is not a clean relative path")
	}

	// "Index entries are sorted in ascending order on the name field,
	// interpreted as a string of unsigned bytes" and "Entries with the
	// same name are sorted by their stage field."
	orderRows := []struct {
		label   string
		entries []ixEntry
	}{
		{"descending", regular("b", "a")},
		{"repeated", regular("a", "a")},
		{"byte order, not path order", regular("a/b", "a.c")},
		{"upper case sorts first", regular("a", "B")},
		{"stage down", []ixEntry{{name: "c", mode: 0o100644, high: 0x2000}, {name: "c", mode: 0o100644, high: 0x1000}}},
	}
	for _, row := range orderRows {
		wantRefused(t, row.label, seal(indexBody(2, sha1.Size, row.entries)), "entries not in ascending order")
	}

	// A merged file is at stage 0 and no other: git refuses an index that
	// holds the same name at both.
	for _, high := range []uint16{0x1000, 0x2000, 0x3000} {
		both := append(regular("c"), ixEntry{name: "c", mode: 0o100644, high: high})
		if rf := wantRefused(t, "stage 0 and another", seal(indexBody(2, sha1.Size, both)), "a merged name with stages"); rf != nil && rf.Offset != 76 {
			t.Errorf("stage 0 and another: offset %d, want 76", rf.Offset)
		}
	}

	// Extensions: "If the first byte is 'A'..'Z' the extension is optional
	// and can be ignored"; any other is required, among them the split
	// index (link) and the sparse index (sdir).
	tail := func(extra ...byte) []byte {
		body := append([]byte(nil), one...)
		return seal(append(body, extra...))
	}
	wantRefused(t, "three stray bytes", tail(1, 2, 3), "bytes after the entries that are not an extension")
	wantRefused(t, "TREE cut short", tail('T', 'R', 'E', 'E', 0, 0, 0, 100, 1, 2, 3, 4), "extension \"TREE\" cut short")
	wantRefused(t, "split index", tail('l', 'i', 'n', 'k', 0, 0, 0, 0), "required extension \"link\"")
	wantRefused(t, "sparse index", tail('s', 'd', 'i', 'r', 0, 0, 0, 0), "required extension \"sdir\"")
}

// TestParseTruncated cuts a valid version 2 and version 4 index, of each hash,
// at every length and expects a refusal each time, never part of an index:
// first as cut, where the checksum fails, then with the cut body sealed again
// by the same hash, where the entries themselves must refuse it.
func TestParseTruncated(t *testing.T) {
	v2, v4 := regular("a.txt", "dir/b.go", "e"), regular("dir/a", "dir/b", "e")
	for _, row := range []struct {
		label string
		body  []byte
		seal  func([]byte) []byte
	}{
		{"version 2, sha1", indexBody(2, sha1.Size, v2), seal},
		{"version 4, sha1", indexBody(4, sha1.Size, v4), seal},
		{"version 2, sha256", indexBody(2, sha256.Size, v2), seal256},
		{"version 4, sha256", indexBody(4, sha256.Size, v4), seal256},
	} {
		whole := row.seal(row.body)
		if _, err := Parse(whole); err != nil {
			t.Fatalf("%s: whole index: %v", row.label, err)
		}
		for cut := 0; cut < len(whole); cut++ {
			if ix, err := Parse(whole[:cut]); ix != nil || err == nil {
				t.Errorf("%s: cut at %d of %d bytes: index %v, error %v", row.label, cut, len(whole), ix, err)
			}
		}
		for cut := 12; cut < len(row.body); cut++ {
			if ix, err := Parse(row.seal(row.body[:cut])); ix != nil || err == nil {
				t.Errorf("%s: body cut at %d of %d bytes, sealed again: index %v, error %v", row.label, cut, len(row.body), ix, err)
			}
		}
	}
}
