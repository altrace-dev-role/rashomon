package gitindex

import (
	"bytes"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/binary"
	"reflect"
	"strings"
	"testing"
)

// FuzzParseSealed: an index of any body, its checksum made again so that the
// body is what is read, is read alike with no stop and with one that never
// says true, refused whole by one that says true, and refused after the body
// is cut short. One that is read holds each name its entries give, and the
// names are clean, bounded and in git's order: a name again only at a later
// stage, and never one that is merged (stage 0).
func FuzzParseSealed(f *testing.F) {
	link := ixEntry{name: "mod", mode: modeGitlink}
	stage := func(n uint16) ixEntry { return ixEntry{name: "c", mode: 0o100644, high: n << 12} }
	for _, version := range []uint32{2, 3, 4} {
		f.Add(indexBody(version, sha1.Size, append(regular("A.txt", "dir/a", "dir/b"), link)), false)
		f.Add(indexBody(version, sha256.Size, regular("a.c", "a/b")), true)
		f.Add(indexBody(version, sha1.Size, []ixEntry{stage(1), stage(2), stage(3)}), false)
		f.Add(indexBody(version, sha1.Size, []ixEntry{stage(0), stage(1)}), false)
	}
	f.Add(indexBody(3, sha1.Size, []ixEntry{{name: "new.go", mode: 0o100644, high: 0x4000, ext: 0x2000}}), false)
	f.Add(append(indexBody(2, sha1.Size, regular("a")), 'T', 'R', 'E', 'E', 0, 0, 0, 1, 7), false)
	one := indexBody(4, sha1.Size, regular("a"))
	f.Add(append(bytes.Clone(one[:74]), 0x80, 0x00, 'a', 0), false) // a strip of two bytes
	f.Add(append(bytes.Clone(one[:74]), 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0x7F, 'a', 0), false)
	f.Fuzz(func(t *testing.T, body []byte, long bool) {
		if len(body) > 64<<10 {
			return
		}
		sealWith, rawsz := seal, sha1.Size
		if long {
			sealWith, rawsz = seal256, sha256.Size
		}
		sealed := sealWith(body)
		ix, err := Parse(sealed)
		never, nerr := ParseBy(sealed, func() bool { return false })
		if !reflect.DeepEqual(ix, never) || !reflect.DeepEqual(err, nerr) {
			t.Fatalf("%x: %+v, %v; and with a stop that never says true %+v, %v", body, ix, err, never, nerr)
		}
		if (ix == nil) == (err == nil) {
			t.Fatalf("%x: index %+v and error %v, want one of them", body, ix, err)
		}
		if ix == nil {
			return
		}
		if stopped, serr := ParseBy(sealed, func() bool { return true }); stopped != nil || serr == nil {
			t.Fatalf("%x: read past a stop", body)
		}
		if got := binary.BigEndian.Uint32(body[8:12]); ix.Entries != int(got) || ix.Version != int(body[7]) {
			t.Fatalf("%x: %d entries of version %d", body, ix.Entries, ix.Version)
		}
		if len(ix.links) > len(ix.names) || len(ix.folded) > len(ix.names) || len(ix.names) > ix.Entries {
			t.Fatalf("%x: %d links and %d folded names of %d names in %d entries", body, len(ix.links), len(ix.folded), len(ix.names), ix.Entries)
		}
		for name := range ix.links {
			if !ix.Holds(name + "/x") {
				t.Fatalf("%x: a path in the submodule %q is not held", body, name)
			}
		}
		var prev []byte
		prevStage, off := 0, 12
		for n := range ix.Entries {
			ent, why := readEntry(body, off, len(body), rawsz, ix.Version, prev)
			name := string(ent.name)
			if why != "" || !ix.Holds(name) || !ix.Holds(strings.ToUpper(name)) && name == strings.ToLower(name) && isASCII(name) {
				t.Fatalf("%x: entry %d, %q (%s), is not held", body, n, name, why)
			}
			if name == "" || len(name) > maxPathV4 || strings.HasPrefix(name, "/") || strings.Contains("/"+name+"/", "/../") || strings.Contains(name, "\x00") {
				t.Fatalf("%x: entry %d is named %q", body, n, name)
			}
			if order := bytes.Compare(prev, ent.name); order > 0 || order == 0 && (prevStage == 0 || ent.stage <= prevStage) {
				t.Fatalf("%x: %q at stage %d after %q at stage %d", body, name, ent.stage, prev, prevStage)
			}
			prev, prevStage, off = ent.name, ent.stage, ent.next
		}
		if ix.Entries == 0 {
			return
		}
		// Cut inside the last entry, the body is no index. It is sealed by its
		// own hash: under the other, the length of an object's name refuses it.
		if cut, cerr := Parse(sealWith(body[:off-1])); cut != nil || cerr == nil {
			t.Fatalf("%x: read after its last entry lost a byte", body)
		}
	})
}

func isASCII(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return r > 127 }) < 0
}
