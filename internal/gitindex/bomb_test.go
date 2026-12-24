package gitindex

import (
	"crypto/sha1"
	"encoding/binary"
	"fmt"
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
// one of just that length, and version 2's own long name (TestParseForms),
// read. Break: drop either bound.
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
