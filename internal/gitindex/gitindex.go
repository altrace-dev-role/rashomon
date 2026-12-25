// Package gitindex reads which paths a git index holds (card IGN, draft), so
// an ignore rule is never applied to a tracked file: gitignore(5) says "Files
// already tracked by Git are not affected". It reads bytes only and runs
// nothing; the caller reads the worktree's own index file.
//
// The layout follows gitformat-index(5) of git 2.48.1, read on disk. Parse
// reads the whole file or refuses it: a sparse or split index, a checksum
// that does not match, and any field the format calls invalid are refused. A
// refusal leaves the caller with today's answer, which lists the path.
//
// Cost: one pass over at most MaxSize bytes, plus one SHA-1 and at most one
// SHA-256 sum of the file; two maps of every name. ParseBy asks its stop
// once per hashChunk bytes summed and once per stopEvery entries read.
package gitindex

import (
	"bytes"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"hash"
)

// MaxSize is the largest index Parse reads; a larger one is refused whole.
const MaxSize = 32 << 20

// hashChunk is how many bytes ParseBy sums between two asks of its stop, and
// stopEvery how many entries it reads between two: each a step of about a
// millisecond or less on the index sizes the walk meets (an estimate, not
// measured).
const (
	hashChunk = 1 << 20
	stopEvery = 4096
)

// maxPathV4 and maxPathsV4 bound the names version 4 spells out, one and all
// together. Its entries say how much of the name before they keep, so a file
// under MaxSize can name terabytes: a name of a megabyte, then an entry of 63
// bytes for each copy of it. Versions 2 and 3 hold every byte of a name in
// the file, so MaxSize bounds their names together; one name of theirs is
// held to maxPathV4 as well, since MaxSize alone let a single entry carry 30
// MiB of '/' into the segment check (W8-A4 M1).
const (
	maxPathV4  = 4096
	maxPathsV4 = 64 << 20
)

const modeGitlink = 0o160000

// Refusal says why Parse read none of the index.
type Refusal struct {
	Offset int
	Reason string
}

func (rf *Refusal) Error() string {
	return fmt.Sprintf("gitindex: at byte %d: %s", rf.Offset, rf.Reason)
}

// Index is the set of names one index holds.
type Index struct {
	Version     int    // 2, 3 or 4
	Hash        string // "sha1" or "sha256", from the checksum that matched
	Entries     int
	names       map[string]struct{}
	folded      map[string]struct{}
	links       map[string]struct{}
	linksFolded map[string]struct{}
}

// Holds reports whether git counts rel as tracked: the index holds it at any
// stage, as it is or in ASCII lower case, or holds a gitlink at a folder
// above it, since git does not walk into a submodule's folder. The folded
// look-up is the safe answer while core.ignoreCase is not read: a held path
// is listed. The exact look-up comes first, so a path held as it is costs no
// folded copy.
func (ix *Index) Holds(rel string) bool {
	if hasKey(ix.names, rel) {
		return true
	}
	low := lowerASCII(rel)
	if hasKey(ix.folded, low) {
		return true
	}
	for idx := 0; idx < len(rel); idx++ {
		if rel[idx] == '/' && (hasKey(ix.links, rel[:idx]) || hasKey(ix.linksFolded, low[:idx])) {
			return true
		}
	}
	return false
}

// Parse reads one index file whole or not at all.
func Parse(data []byte) (*Index, error) {
	return ParseBy(data, nil)
}

// ParseBy is Parse for a caller with a deadline: stop, where not nil, is
// asked before each hashChunk bytes of a checksum and before each stopEvery
// entries, and where it says true the index is refused whole ("stopped"), as
// any other refusal. The answer never depends on when stop is asked, only on
// whether it said true.
func ParseBy(data []byte, stop func() bool) (*Index, error) {
	if len(data) > MaxSize {
		return nil, &Refusal{Reason: fmt.Sprintf("file over %d bytes", MaxSize)}
	}
	// "A 12-byte header", then at least SHA-1's 20-byte checksum.
	if len(data) < 12+sha1.Size {
		return nil, &Refusal{Reason: "shorter than a header and a checksum"}
	}
	// "The signature is { 'D', 'I', 'R', 'C' } (stands for "dircache")"
	if string(data[:4]) != "DIRC" {
		return nil, &Refusal{Reason: "signature is not DIRC"}
	}
	// "The current supported versions are 2, 3 and 4."
	version := binary.BigEndian.Uint32(data[4:8])
	if version < 2 || version > 4 {
		return nil, &Refusal{Offset: 4, Reason: fmt.Sprintf("version %d", version)}
	}
	// "32-bit number of index entries."
	count := binary.BigEndian.Uint32(data[8:12])
	rawsz, hashName, stopped := checksum(data, stop)
	if stopped {
		return nil, &Refusal{Offset: len(data), Reason: "stopped"}
	}
	if rawsz == 0 {
		return nil, &Refusal{Offset: len(data), Reason: "checksum matches neither SHA-1 nor SHA-256"}
	}
	end := len(data) - rawsz
	// An entry takes at least its stat data, object name, flags and a
	// one-byte name and terminator, so a larger count cannot fit (added by
	// this draft: it bounds the maps before any entry is read).
	if uint64(count)*uint64(40+rawsz+3) > uint64(end-12) {
		return nil, &Refusal{Offset: 8, Reason: fmt.Sprintf("%d entries cannot fit", count)}
	}
	ix := &Index{
		Version:     int(version),
		Hash:        hashName,
		Entries:     int(count),
		names:       make(map[string]struct{}, count),
		folded:      make(map[string]struct{}, count),
		links:       map[string]struct{}{},
		linksFolded: map[string]struct{}{},
	}
	off := 12
	var prevName []byte
	prevStage := 0
	spelled := 0 // the bytes of every name so far
	for num := uint32(0); num < count; num++ {
		if stop != nil && num%stopEvery == 0 && stop() {
			return nil, &Refusal{Offset: off, Reason: "stopped"}
		}
		ent, why := readEntry(data, off, end, rawsz, ix.Version, prevName)
		if spelled += len(ent.name); why == "" && ix.Version == 4 && spelled > maxPathsV4 {
			why = fmt.Sprintf("names over %d bytes together", maxPathsV4)
		}
		if why != "" {
			return nil, &Refusal{Offset: off, Reason: why}
		}
		// "Index entries are sorted in ascending order on the name field,
		// interpreted as a string of unsigned bytes", memcmp order, and
		// "Entries with the same name are sorted by their stage field."
		if num > 0 {
			order := bytes.Compare(ent.name, prevName)
			if order < 0 || (order == 0 && ent.stage <= prevStage) {
				return nil, &Refusal{Offset: off, Reason: "entries not in ascending order"}
			}
			// Stage 0 is a merged file, stages 1 to 3 are the sides of one that
			// is not, and no name is both: git reads such an index no further
			// ("multiple stage entries for merged file").
			if order == 0 && prevStage == 0 {
				return nil, &Refusal{Offset: off, Reason: "a merged name with stages"}
			}
		}
		name := string(ent.name)
		ix.names[name] = struct{}{}
		ix.folded[lowerASCII(name)] = struct{}{}
		if ent.mode == modeGitlink {
			ix.links[name] = struct{}{}
			ix.linksFolded[lowerASCII(name)] = struct{}{}
		}
		prevName, prevStage = ent.name, ent.stage
		off = ent.next
	}
	// "Extensions are identified by signature. Optional extensions can be
	// ignored if Git does not understand them." and "If the first byte is
	// 'A'..'Z' the extension is optional and can be ignored." Any other is
	// required and this reader knows none, among them the split index
	// { 'l', 'i', 'n', 'k' } and the sparse index { 's', 'd', 'i', 'r' }, of
	// which the page says "tools should avoid interacting with a sparse index
	// unless they understand this extension".
	for off < end {
		if off+8 > end {
			return nil, &Refusal{Offset: off, Reason: "bytes after the entries that are not an extension"}
		}
		sig := data[off : off+4]
		size := uint64(binary.BigEndian.Uint32(data[off+4 : off+8]))
		if size > uint64(end-off-8) {
			return nil, &Refusal{Offset: off, Reason: fmt.Sprintf("extension %q cut short", sig)}
		}
		if sig[0] < 'A' || sig[0] > 'Z' {
			return nil, &Refusal{Offset: off, Reason: fmt.Sprintf("required extension %q", sig)}
		}
		off += 8 + int(size)
	}
	return ix, nil
}

// checksum returns the trailer's size and hash: "Hash checksum over the
// content of the index file before this checksum", and "in SHA-256
// repositories, these values are computed using SHA-256". The object format
// is the one whose sum matches, so no config is read. index.skipHash writes a
// trailer of zeros (git-config(1)), which matches neither and is refused.
// stopped is true, with no size, where stop said true during a sum.
func checksum(data []byte, stop func() bool) (rawsz int, name string, stopped bool) {
	if cut := len(data) - sha1.Size; cut >= 12 {
		sum, ok := sumBy(sha1.New(), data[:cut], stop)
		if !ok {
			return 0, "", true
		}
		if bytes.Equal(sum, data[cut:]) {
			return sha1.Size, "sha1", false
		}
	}
	if cut := len(data) - sha256.Size; cut >= 12 {
		sum, ok := sumBy(sha256.New(), data[:cut], stop)
		if !ok {
			return 0, "", true
		}
		if bytes.Equal(sum, data[cut:]) {
			return sha256.Size, "sha256", false
		}
	}
	return 0, "", false
}

// sumBy is the sum of data by h, written hashChunk bytes at a time with stop,
// where not nil, asked before each; ok is false where stop said true.
func sumBy(h hash.Hash, data []byte, stop func() bool) (sum []byte, ok bool) {
	for len(data) > 0 {
		if stop != nil && stop() {
			return nil, false
		}
		n := min(len(data), hashChunk)
		h.Write(data[:n])
		data = data[n:]
	}
	return h.Sum(nil), true
}

type entry struct {
	name  []byte
	stage int
	mode  uint32
	next  int
}

// readEntry reads the entry at off. Stat data is 40 bytes: ctime and mtime
// seconds and fractions, dev, ino, then "32-bit mode" at 24, uid, gid and
// "32-bit file size"; then the object name of rawsz bytes and the 16-bit
// flags.
func readEntry(data []byte, off, end, rawsz, version int, prev []byte) (entry, string) {
	flagsAt := off + 40 + rawsz
	if flagsAt+2 > end {
		return entry{}, "entry cut short"
	}
	mode := binary.BigEndian.Uint32(data[off+24 : off+28])
	// "valid values in binary are 1000 (regular file), 1010 (symbolic link)
	// and 1110 (gitlink)"; "Only 0755 and 0644 are valid for regular files.
	// Symbolic links and gitlinks have value 0 in this field." A sparse
	// folder entry, "mode `040000`", is refused here too.
	switch mode {
	case 0o100644, 0o100755, 0o120000, modeGitlink:
	default:
		return entry{}, fmt.Sprintf("mode %o", mode)
	}
	flags := binary.BigEndian.Uint16(data[flagsAt : flagsAt+2])
	nameAt := flagsAt + 2
	// "1-bit extended flag (must be zero in version 2)"
	if flags&0x4000 != 0 {
		if version < 3 {
			return entry{}, "extended flag in version 2"
		}
		if nameAt+2 > end {
			return entry{}, "entry cut short"
		}
		ext := binary.BigEndian.Uint16(data[nameAt : nameAt+2])
		// "1-bit skip-worktree flag (used by sparse checkout)": git can read
		// a skipped folder's .gitignore from the index, not the worktree, so
		// the whole index is refused (added by this draft).
		if ext&0x4000 != 0 {
			return entry{}, "skip-worktree entry (sparse checkout)"
		}
		// "1-bit reserved for future", "1-bit intent-to-add flag (used by
		// "git add -N")" and "13-bit unused, must be zero"
		if ext&^0x2000 != 0 {
			return entry{}, "unknown extended flag bits"
		}
		nameAt += 2
	}
	stage := int(flags>>12) & 3
	lenField := int(flags & 0x0FFF)
	var name []byte
	next := 0
	if version == 4 {
		// "At the beginning of an entry, an integer N in the variable width
		// encoding ... is stored, followed by a NUL-terminated string S.
		// Removing N bytes from the end of the path name for the previous
		// entry, and replacing it with the string S yields the path name for
		// this entry." and "the padding after the pathname does not exist."
		strip, after, ok := varint(data, nameAt, end)
		if !ok {
			return entry{}, "bad prefix length"
		}
		if strip > uint64(len(prev)) {
			return entry{}, "prefix length longer than the previous name"
		}
		nul := bytes.IndexByte(data[after:end], 0)
		if nul < 0 {
			return entry{}, "name not terminated"
		}
		keep := len(prev) - int(strip)
		if keep+nul > maxPathV4 {
			return entry{}, fmt.Sprintf("name over %d bytes", maxPathV4)
		}
		name = make([]byte, 0, keep+nul)
		name = append(name, prev[:keep]...)
		name = append(name, data[after:after+nul]...)
		next = after + nul + 1
	} else {
		nul := bytes.IndexByte(data[nameAt:end], 0)
		if nul < 0 {
			return entry{}, "name not terminated"
		}
		// The same bound as version 4's (W8-A4 M1): a name is one path, and
		// MaxSize alone let one entry hold 30 MiB of it.
		if nul > maxPathV4 {
			return entry{}, fmt.Sprintf("name over %d bytes", maxPathV4)
		}
		name = data[nameAt : nameAt+nul]
		// "1-8 nul bytes as necessary to pad the entry to a multiple of eight
		// bytes while keeping the name NUL-terminated."
		next = off + (nameAt-off+nul+8)&^7
		if next > end {
			return entry{}, "entry cut short"
		}
		for _, pad := range data[nameAt+nul : next] {
			if pad != 0 {
				return entry{}, "padding is not NUL"
			}
		}
	}
	// "12-bit name length if the length is less than 0xFFF; otherwise 0xFFF
	// is stored in this field." git reads the name by this field, so a field
	// that disagrees with the terminator is refused (added by this draft).
	if (lenField < 0xFFF && len(name) != lenField) || (lenField == 0xFFF && len(name) < 0xFFF) {
		return entry{}, "name length disagrees with the flags"
	}
	// "(without leading slash)"; "The special path components ".", ".." and
	// ".git" (without quotes) are disallowed. Trailing slash is also
	// disallowed." An empty segment is refused too (added by this draft).
	if !cleanName(name) {
		return entry{}, "name is not a clean relative path"
	}
	return entry{name: name, stage: stage, mode: mode, next: next}, ""
}

// varint decodes N: "the same encoding as the offset is encoded for OFS_DELTA
// pack entries; see gitformat-pack(5)". Each continued byte adds one before
// the shift; a value past 64 bits is refused.
func varint(data []byte, at, end int) (uint64, int, bool) {
	if at >= end {
		return 0, 0, false
	}
	ch := data[at]
	at++
	val := uint64(ch & 127)
	for ch&128 != 0 {
		val++
		if val == 0 || val>>57 != 0 {
			return 0, 0, false
		}
		if at >= end {
			return 0, 0, false
		}
		ch = data[at]
		at++
		val = val<<7 + uint64(ch&127)
	}
	return val, at, true
}

// cleanName walks name a segment at a time and allocates nothing: a split
// made one slice header for every '/' before the first empty segment was
// refused, 24 times the name's bytes for a name of slashes (W8-A4 M1).
func cleanName(name []byte) bool {
	for rest, more := name, true; more; {
		seg := rest
		cut := bytes.IndexByte(rest, '/')
		if more = cut >= 0; more {
			seg, rest = rest[:cut], rest[cut+1:]
		}
		switch string(seg) {
		case "", ".", "..", ".git":
			return false
		}
	}
	return true
}

func hasKey(set map[string]struct{}, key string) bool {
	_, ok := set[key]
	return ok
}

// lowerASCII folds 'A' to 'Z' only, as git's ASCII case folding does.
func lowerASCII(text string) string {
	buf := []byte(text)
	for idx, ch := range buf {
		if 'A' <= ch && ch <= 'Z' {
			buf[idx] = ch + ('a' - 'A')
		}
	}
	return string(buf)
}
