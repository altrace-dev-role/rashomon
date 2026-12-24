package gitindex

import (
	"crypto/sha1"
	"encoding/binary"
	"fmt"
	"runtime"
	"strings"
	"testing"
)

// shared is a version 4 index of n names that keep prefix whole and add
// seven bytes each: 71 bytes of file a name, however long prefix is.
func shared(prefix string, n int) []byte {
	out := append([]byte("DIRC"), 0, 0, 0, 4)
	out = binary.BigEndian.AppendUint32(out, uint32(n))
	prev := ""
	for i := range n {
		name := fmt.Sprintf("%s%07d", prefix, i)
		out = append(out, make([]byte, 40+sha1.Size)...)
		binary.BigEndian.PutUint32(out[len(out)-36:], 0o100644)
		out = binary.BigEndian.AppendUint16(out, uint16(min(len(name), 0xFFF)))
		strip, add := 0, name
		if prev != "" {
			strip, add = 7, name[len(prefix):]
		}
		out = append(append(append(out, byte(strip)), add...), 0)
		prev = name
	}
	return seal(out)
}

// TestCRIT2_ANameV4SpellsOutIsBounded: version 4 names each path by what it
// keeps of the one before it, so a small file can spell out terabytes. A
// name over maxPathV4 is refused, and so are names over maxPathsV4 in all;
// one of just that length, and version 2's own name of that length
// (TestParseForms), read. Break: drop either bound.
func TestCRIT2_ANameV4SpellsOutIsBounded(t *testing.T) {
	longest := strings.Repeat("n", maxPathV4-7)
	if ix, err := Parse(shared(longest, 2)); err != nil || !ix.Holds(longest+"0000001") {
		t.Errorf("names of %d bytes: %v", maxPathV4, err)
	}
	wantRefused(t, "a name one byte longer", shared(longest+"n", 1), "name over 4096 bytes")
	fits := maxPathsV4 / maxPathV4
	if _, err := Parse(shared(longest, fits)); err != nil {
		t.Errorf("%d names of %d bytes: %v", fits, maxPathV4, err)
	}
	wantRefused(t, "one name more", shared(longest, fits+1), "names over 67108864 bytes together")
}

// TestW8A4_ANameV2HoldsIsBounded (W8-A4 M1): versions 2 and 3 hold a name
// whole, and MaxSize alone let one entry carry 30 MiB of it. A name of
// slashes that long then cost a slice header for every byte in the segment
// check, about 720 MiB, before its first empty segment was refused. The name
// is refused by its length as version 4's is, a name of just maxPathV4 reads
// (TestParseForms), and the parse allocates nothing near the name's size.
// Break: drop the bound in readEntry's version 2 branch (the reason turns to
// "name is not a clean relative path").
func TestW8A4_ANameV2HoldsIsBounded(t *testing.T) {
	for _, version := range []uint32{2, 3} {
		over := seal(indexBody(version, sha1.Size, regular(strings.Repeat("n", maxPathV4+1))))
		wantRefused(t, fmt.Sprintf("version %d, a name one byte longer", version), over, "name over 4096 bytes")
	}
	bomb := seal(indexBody(2, sha1.Size, regular(strings.Repeat("/", 30<<20))))
	if len(bomb) > MaxSize {
		t.Fatalf("premise: the index is %d bytes, over MaxSize, and is refused for that", len(bomb))
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	wantRefused(t, "30 MiB of slashes", bomb, "name over 4096 bytes")
	runtime.ReadMemStats(&after)
	if grew := after.TotalAlloc - before.TotalAlloc; grew > 64<<20 {
		t.Errorf("refusing 30 MiB of slashes allocated %d bytes, want under %d", grew, 64<<20)
	}
}

// TestW8A4_CleanNameAllocatesNothing (W8-A4 M1): the segment check walks the
// name where it lies, so a name of maxPathV4 bytes costs no slice of its
// segments, and its answers are the split's: an empty name, an empty segment
// at either end or inside, and the three barred components are refused.
// Break: split the name with bytes.Split again.
func TestW8A4_CleanNameAllocatesNothing(t *testing.T) {
	rows := []struct {
		name string
		want bool
	}{
		{"a", true}, {"a/b", true}, {"dir/sub/c.go", true}, {".gitignore", true}, {"a/...", true},
		{"", false}, {"/", false}, {"/a", false}, {"a/", false}, {"a//b", false},
		{".", false}, {"a/./b", false}, {"..", false}, {"a/..", false}, {".git", false}, {"a/.git/b", false},
	}
	for _, row := range rows {
		if got := cleanName([]byte(row.name)); got != row.want {
			t.Errorf("cleanName(%q) = %v, want %v", row.name, got, row.want)
		}
	}
	deep := []byte(strings.Repeat("a/", maxPathV4/2-1) + "ab")
	if !cleanName(deep) {
		t.Fatalf("premise: a name of %d one-byte segments is clean", maxPathV4/2)
	}
	if allocs := testing.AllocsPerRun(20, func() { cleanName(deep) }); allocs != 0 {
		t.Errorf("cleanName on %d bytes made %v allocations, want none", len(deep), allocs)
	}
}
