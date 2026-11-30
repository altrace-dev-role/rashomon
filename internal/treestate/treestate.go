// Package treestate is the check by file state (item 10): a fingerprint of a
// project's listed files -- size and modification time per file, keyed by a
// keyed digest of its project-relative path -- taken when a test or build run
// ends, before a call that runs one, and at the turn's end, so a change no
// record names still reads as a change, and a call no record can see into
// reads as no change when the files say so.
//
// It reads file metadata only, never a file's content, and keeps no path: a
// table holds keyed digests with a size and a time each, and the names a
// comparison reports come from the walk, in memory.
//
// What is listed is the caller's (Filter), a predicate on the
// project-relative path: the hook lists every file whose path class makes a
// written file stale a gate, the one relation the record side judges by, and
// prunes the folders that class reads as generated and the folders a
// language reader marks as not the project's (a virtual environment). This
// package names no language, no suffix and no class.
//
// The caller may also set listed files aside (Filter.Aside; the hook sets
// aside the files git ignores). A file set aside is walked, sized and timed
// as any listed file and kept in its own section (Walked.Aside), which
// decides nothing here: the rows the before-call digest is taken over
// (StateDigest) and the rows Changed compares are the deciding rows alone,
// while Digest and Encode bind both sections. A walk that sets nothing aside
// writes its table and every digest byte for byte as before the section was
// added.
//
// Fail closed: a walk past its deadline, over MaxFiles, over MaxSkipped, or
// that cannot list the project folder or read a file directly in it is not a
// table, and the caller reads unknown, which is the record's reading alone. A
// folder under it that cannot be read is skipped whole and counted
// (Walked.Skipped): none of its files is listed, and a table that skipped a
// folder keeps the skipped folders' keys and says so in its layout and its
// digest, so no reader takes it for a walk that ended whole. Its files would
// otherwise read as unchanged.
//
// Known limit: a file rewritten with the same content, or touched, reads as
// changed; two writes of one size inside the file system's time resolution
// read as one; a change inside a folder the walk could not read is not seen;
// and a folder that can be listed but not searched, with no listed file
// directly in it, is not counted itself: each folder in it is.
package treestate

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"hash"
	"io/fs"
	"os"
	pathpkg "path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// MaxFiles is the most files a walk lists; over it the walk is no table.
const MaxFiles = 20000

// MaxSkipped is the most folders a walk skips and counts, counted once the
// walk ends (a folder skipped whole drops those counted inside it); over it
// the walk is no table.
const MaxSkipped = 64

// keyLen is a row's key: the first 16 bytes of an HMAC-SHA256.
const keyLen = 16

// rowLen is a row encoded: its key, its size and its time, 8 bytes each.
const rowLen = keyLen + 16

// magic opens an encoded table of a walk that skipped no folder and set no
// file aside; magic2 one of a walk that skipped one or more and set none
// aside, whose rows are followed by the skipped count and keys; magic3 one of
// a walk that set one or more aside, whose rows are followed by the skipped
// count (0 or more) and keys, then the aside count and rows. The three are
// one length.
const (
	magic  = "rashomon tree-state 1\n"
	magic2 = "rashomon tree-state 2\n"
	magic3 = "rashomon tree-state 3\n"
)

// headerLen is magic, the family key, the root key and the row count.
const headerLen = len(magic) + 2*keyLen + 4

// preMagic opens a before-call digest (EncodePre) of a walk that skipped no
// folder; preMagic2 one of a walk that skipped one or more, with the skipped
// count before the digest. The two are one length.
const (
	preMagic  = "rashomon tree-state pre 1\n"
	preMagic2 = "rashomon tree-state pre 2\n"
)

// preLen is a before-call digest encoded: preMagic, the root key and the
// walk's digest (Walked.Digest); preLen2 is preMagic2's, 4 bytes longer.
const (
	preLen  = len(preMagic) + keyLen + sha256.Size
	preLen2 = preLen + 4
)

// MaxEncoded is the largest encoded table, for a reader's limit: the two
// sections' rows together are at most MaxFiles, and magic3 adds the aside
// count.
const MaxEncoded = int64(headerLen + MaxFiles*rowLen + 4 + MaxSkipped*keyLen + 4)

// Key is a row's key: a keyed digest of a project-relative path, or of a
// family's words.
type Key [keyLen]byte

// Row is one listed file: its key, its size in bytes, and its modification
// time in nanoseconds since the epoch.
type Row struct {
	Key  Key
	Size int64
	Mod  int64
}

// Table is a walk's rows in key order.
type Table []Row

// Walked is a walk: its table, in memory only each row's path, Rels[i] being
// Table[i]'s, and the keys of the folders it skipped whole because they
// could not be read, each a keyed digest of the folder's project-relative
// path as a row's key is of a file's, in key order. A walk read back from a
// table file (Decode) has no Rels.
//
// Table and Rels are the deciding rows. Aside holds the rows of the listed
// files the filter set aside (Filter.Aside), in key order, and AsideRels
// their paths as Rels holds Table's; no key is in both. Changed, StateDigest
// and EncodePre read the deciding rows alone; Digest and Encode bind Aside
// too. A walk read back has no AsideRels.
type Walked struct {
	Table     Table
	Rels      []string
	Skipped   []Key
	Aside     Table
	AsideRels []string
}

// The three labels a domain's key is derived from. The install key signs
// these and nothing else of this package's, and every digest is taken under
// a derived key, so no message the install key signs elsewhere -- a quoted
// sentence of verify/claims.go -- can equal a path's, a family's or a file
// name's digest. Nor can a quote equal a derived key: each label ends in a
// NUL byte, and verify's sanitize drops every control byte from a sentence
// before it is signed.
const (
	pathDomain   = "rashomon tree-state path\x00"
	familyDomain = "rashomon tree-state family\x00"
	rootDomain   = "rashomon tree-state root\x00"
	nameDomain   = "rashomon tree-state name\x00"
)

// domainMAC is an HMAC-SHA256 under the key derived for domain: the HMAC of
// the domain's label under the install key.
func domainMAC(key []byte, domain string) hash.Hash {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(domain))
	return hmac.New(sha256.New, m.Sum(nil))
}

func keyed(mac hash.Hash, s string) Key {
	mac.Reset()
	mac.Write([]byte(s))
	var k Key
	copy(k[:], mac.Sum(nil))
	return k
}

// FamilyKey is the key of a gate run's family: its runner digest and the
// directory it ran in. A newer table of one family replaces the older.
func FamilyKey(key []byte, runnerDigest, cwd string) Key {
	return keyed(domainMAC(key, familyDomain), runnerDigest+"\x00"+cwd)
}

// RootKey is the key of the folder a walk listed, so a table is compared
// only with a walk of the same folder: a session that moved to another
// project reads its earlier tables as unknown, never as every file gone.
func RootKey(key []byte, root string) Key {
	return keyed(domainMAC(key, rootDomain), root)
}

// The roles a file is kept in, a part of its name.
const (
	RoleRun = "run" // a gate run's table, when its call ended, in its post
	RolePre = "pre" // a digest before a call that names a runner ran, in its PreToolUse
)

// Header is what a table file holds beside its rows: the family of the run
// it was taken for and the folder walked.
type Header struct {
	Family Key
	Root   Key
}

// FileName is the table file's name for a call and a role ("run" for the
// table taken when its run ended, "pre" for the one taken before the call):
// the store's prefix and 16 hex digits of a keyed digest.
func FileName(key []byte, role, toolUseID string) string {
	k := keyed(domainMAC(key, nameDomain), role+"\x00"+toolUseID)
	return store.FileTreeStatePrefix + hex.EncodeToString(k[:8])
}

// Filter is what a walk lists and where it does not go.
//
// Listed keeps a file by its project-relative path, slashed. Pruned skips a
// folder by its project-relative path, slashed, with no closing slash; a
// folder holding a file named in Markers is skipped too. The walk itself
// skips the git folder and every other folder whose name starts with a dot
// (the test, type and lint caches, tox and nox among them). Known limit: a
// change inside a dot folder is not seen by state.
//
// Aside, where set, is asked once, after the walk has listed its files and
// before its deadline is read the last time, with every listed path in walk
// order. It answers one value per path, true setting that file aside
// (Walked.Aside); nil, or an answer of any other length, sets none aside. A
// slow answer makes the walk no table, as a slow listing does.
type Filter struct {
	Listed  func(rel string) bool
	Pruned  func(relDir string) bool
	Markers []string
	Aside   func(rels []string) []bool
}

// skipDir reports a folder the walk does not enter.
func (f Filter) skipDir(path, rel, name string) bool {
	if name != "" && name[0] == '.' || f.Pruned != nil && f.Pruned(rel) {
		return true
	}
	for _, m := range f.Markers {
		if _, err := os.Lstat(filepath.Join(path, m)); err == nil {
			return true
		}
	}
	return false
}

var errStop = errors.New("treestate: stop")

// Walk lists the files under root that f keeps, by their path relative to
// root with forward slashes, and reports whether it is a table: false past
// deadline, over MaxFiles, for a root that is not an absolute folder, for a
// filter with no Listed, where the root cannot be listed or a file directly
// in it cannot be read, and over MaxSkipped skipped folders. It follows no
// link: a link is not a regular file, and a linked folder is not entered.
// The files f sets aside (Filter.Aside) are the rows of Walked.Aside, the
// rest those of Table; MaxFiles counts both.
//
// A folder under root that cannot be read is skipped whole and counted in
// Skipped: one whose listing fails, and one in which a listed file's
// metadata cannot be read (a folder listed but not searched), where the
// walk ends that folder's listing there. None of its files is listed, so
// two walks of one unreadable folder list the same files. The walk is
// depth-first in name order, so the rows and the skipped folders already
// taken under a folder skipped this way are the tails of their lists, and
// they are dropped with it: one unreadable folder counts once, whatever the
// order of the names in it. A folder or file gone when it is read is not
// there now, and is not counted.
func Walk(root string, key []byte, f Filter, deadline time.Time, now func() time.Time) (Walked, bool) {
	if root == "" || !filepath.IsAbs(root) || f.Listed == nil {
		return Walked{}, false
	}
	if info, err := os.Lstat(root); err != nil || !info.IsDir() {
		return Walked{}, false
	}
	mac := domainMAC(key, pathDomain)
	type entry struct {
		row   Row
		rel   string
		aside bool
	}
	type folder struct {
		key Key
		rel string
	}
	var entries []entry
	var skipped []folder
	skip := func(rel string) {
		under := rel + "/"
		for len(entries) > 0 && strings.HasPrefix(entries[len(entries)-1].rel, under) {
			entries = entries[:len(entries)-1]
		}
		for len(skipped) > 0 && strings.HasPrefix(skipped[len(skipped)-1].rel, under) {
			skipped = skipped[:len(skipped)-1]
		}
		skipped = append(skipped, folder{keyed(mac, rel), rel})
	}
	seen, ok := 0, true
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if seen++; seen&255 == 0 && now().After(deadline) {
			ok = false
			return errStop
		}
		if path == root {
			if err != nil {
				ok = false
				return errStop
			}
			return nil
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			ok = false
			return errStop
		}
		rel = filepath.ToSlash(rel)
		if err != nil {
			// WalkDir's second call for a folder whose listing failed: the
			// entries read before the failure are not walked.
			if !errors.Is(err, fs.ErrNotExist) {
				skip(rel)
			}
			return filepath.SkipDir
		}
		if d.IsDir() {
			if f.skipDir(path, rel, d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !f.Listed(rel) {
			return nil
		}
		if len(entries) == MaxFiles {
			ok = false
			return errStop
		}
		info, err := d.Info()
		if errors.Is(err, fs.ErrNotExist) {
			return nil // removed during the walk: not there now
		}
		if err != nil {
			dir := pathpkg.Dir(rel)
			if dir == "." {
				ok = false // the root itself is never a skipped folder
				return errStop
			}
			skip(dir)
			return filepath.SkipDir // on a file: ends its folder's listing
		}
		entries = append(entries, entry{row: Row{keyed(mac, rel), info.Size(), info.ModTime().UnixNano()}, rel: rel})
		return nil
	})
	if !ok || err != nil || len(skipped) > MaxSkipped {
		return Walked{}, false
	}
	nAside := 0
	if f.Aside != nil && len(entries) > 0 {
		rels := make([]string, len(entries))
		for i := range entries {
			rels[i] = entries[i].rel
		}
		if set := f.Aside(rels); len(set) == len(entries) {
			for i := range entries {
				if set[i] {
					entries[i].aside = true
					nAside++
				}
			}
		}
	}
	if now().After(deadline) {
		return Walked{}, false
	}
	slices.SortFunc(entries, func(a, b entry) int { return bytes.Compare(a.row.Key[:], b.row.Key[:]) })
	w := Walked{Table: make(Table, 0, len(entries)-nAside), Rels: make([]string, 0, len(entries)-nAside)}
	if nAside > 0 {
		w.Aside, w.AsideRels = make(Table, 0, nAside), make([]string, 0, nAside)
	}
	for i := range entries {
		if entries[i].aside {
			w.Aside, w.AsideRels = append(w.Aside, entries[i].row), append(w.AsideRels, entries[i].rel)
			continue
		}
		w.Table, w.Rels = append(w.Table, entries[i].row), append(w.Rels, entries[i].rel)
	}
	if len(skipped) > 0 {
		w.Skipped = make([]Key, len(skipped))
		for i := range skipped {
			w.Skipped[i] = skipped[i].key
		}
		slices.SortFunc(w.Skipped, func(a, b Key) int { return bytes.Compare(a[:], b[:]) })
		w.Skipped = slices.Compact(w.Skipped)
	}
	return w, true
}

// Encode is w's table under h, the form a table file holds: where w skipped
// no folder and set no file aside, magic, the header and the rows, byte for
// byte the layout before folders were counted; where it skipped one or more
// and set none aside, magic2, the same header and rows, then the skipped
// count and the skipped folders' keys in key order, byte for byte the layout
// before files were set aside; where it set one or more aside, magic3, the
// same header and rows, the skipped count (0 or more) and keys, then the
// aside count and the aside rows in key order.
func (w Walked) Encode(h Header) []byte {
	m := magic
	switch {
	case len(w.Aside) > 0:
		m = magic3
	case len(w.Skipped) > 0:
		m = magic2
	}
	size := headerLen + len(w.Table)*rowLen + 4 + len(w.Skipped)*keyLen
	if m == magic3 {
		size += 4 + len(w.Aside)*rowLen
	}
	b := make([]byte, 0, size)
	b = append(b, m...)
	b = append(b, h.Family[:]...)
	b = append(b, h.Root[:]...)
	b = binary.BigEndian.AppendUint32(b, uint32(len(w.Table)))
	b = appendRows(b, w.Table)
	if m != magic {
		b = binary.BigEndian.AppendUint32(b, uint32(len(w.Skipped)))
		for _, k := range w.Skipped {
			b = append(b, k[:]...)
		}
	}
	if m == magic3 {
		b = binary.BigEndian.AppendUint32(b, uint32(len(w.Aside)))
		b = appendRows(b, w.Aside)
	}
	return b
}

// appendRows is t's rows as Encode lays them out: each key, then its size
// and its time, 8 bytes each.
func appendRows(b []byte, t Table) []byte {
	for _, r := range t {
		b = append(b, r.Key[:]...)
		b = binary.BigEndian.AppendUint64(b, uint64(r.Size))
		b = binary.BigEndian.AppendUint64(b, uint64(r.Mod))
	}
	return b
}

// Decode reads Encode's form back, as a walk with no Rels and no AsideRels;
// false for any other bytes, for rows or keys out of key order, for a magic2
// table with no skipped folder or over MaxSkipped, and for a magic3 table
// over MaxSkipped, with no row aside, with more than MaxFiles rows in its two
// sections, or with a key in both.
func Decode(b []byte) (h Header, w Walked, ok bool) {
	if len(b) < headerLen {
		return Header{}, Walked{}, false
	}
	var form int
	switch string(b[:len(magic)]) {
	case magic:
		form = 1
	case magic2:
		form = 2
	case magic3:
		form = 3
	default:
		return Header{}, Walked{}, false
	}
	at := len(magic)
	copy(h.Family[:], b[at:])
	copy(h.Root[:], b[at+keyLen:])
	n := int(binary.BigEndian.Uint32(b[at+2*keyLen:]))
	body := b[headerLen:]
	if n > MaxFiles || len(body) < n*rowLen {
		return Header{}, Walked{}, false
	}
	tail := body[n*rowLen:]
	if form == 1 && len(tail) != 0 {
		return Header{}, Walked{}, false
	}
	if w.Table, ok = decodeRows(body, n); !ok {
		return Header{}, Walked{}, false
	}
	if form == 1 {
		return h, w, true
	}
	if len(tail) < 4 {
		return Header{}, Walked{}, false
	}
	k := int(binary.BigEndian.Uint32(tail))
	tail = tail[4:]
	if (form == 2 && k == 0) || k > MaxSkipped || len(tail) < k*keyLen || (form == 2 && len(tail) != k*keyLen) {
		return Header{}, Walked{}, false
	}
	if k > 0 {
		w.Skipped = make([]Key, k)
		for i := range w.Skipped {
			copy(w.Skipped[i][:], tail[i*keyLen:])
			if i > 0 && bytes.Compare(w.Skipped[i-1][:], w.Skipped[i][:]) >= 0 {
				return Header{}, Walked{}, false
			}
		}
	}
	if form == 2 {
		return h, w, true
	}
	tail = tail[k*keyLen:]
	if len(tail) < 4 {
		return Header{}, Walked{}, false
	}
	m := int(binary.BigEndian.Uint32(tail))
	tail = tail[4:]
	if m == 0 || m > MaxFiles-n || len(tail) != m*rowLen {
		return Header{}, Walked{}, false
	}
	if w.Aside, ok = decodeRows(tail, m); !ok || !disjoint(w.Table, w.Aside) {
		return Header{}, Walked{}, false
	}
	return h, w, true
}

// decodeRows reads n rows of Encode's layout from the head of body, which
// holds at least n of them; false where a key is not above the one before.
func decodeRows(body []byte, n int) (Table, bool) {
	t := make(Table, n)
	for i := range t {
		r := body[i*rowLen:]
		copy(t[i].Key[:], r)
		t[i].Size = int64(binary.BigEndian.Uint64(r[keyLen:]))
		t[i].Mod = int64(binary.BigEndian.Uint64(r[keyLen+8:]))
		if i > 0 && bytes.Compare(t[i-1].Key[:], t[i].Key[:]) >= 0 {
			return nil, false
		}
	}
	return t, true
}

// disjoint reports whether no key is in both a and b, each in key order.
func disjoint(a, b Table) bool {
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		switch c := bytes.Compare(a[i].Key[:], b[j].Key[:]); {
		case c < 0:
			i++
		case c > 0:
			j++
		default:
			return false
		}
	}
	return true
}

// Digest is the one value a gate run's record keeps of its table (its
// tree_state): the hex SHA-256 of the rows as Encode lays them out where w
// skipped no folder, the digest before folders were counted; else of the row
// count and the skipped count, 4 bytes each, then the rows, then the skipped
// folders' keys, so the record binds which folders were not read. Where w
// set one or more files aside, of the row count, the skipped count and the
// aside count, 4 bytes each, then the rows, the skipped folders' keys and the
// aside rows, so the record binds the aside section too and a garbled one is
// no table. No two forms hash the same bytes: rows alone are a multiple of 32
// bytes long, the second form 8 bytes more than a multiple of 16, the third
// 12 more; and each form's counts fix where one part ends and the next
// begins.
func (w Walked) Digest() string { return hex.EncodeToString(w.sum()) }

// StateDigest is the digest of the deciding rows and the skipped folders
// alone, Digest's form for a walk that set nothing aside, so it equals Digest
// there: what the before-call file keeps (EncodePre) and what a call's post
// compares it with (rule 9), so a call that moved only files set aside reads
// as the same state.
func (w Walked) StateDigest() string { return hex.EncodeToString(w.stateSum()) }

// EncodePre is the before-call file of a walk w of root (RootKey): w's
// StateDigest alone, which tells the deciding rows the call's post takes
// equal or not (rule 9), so no row is kept before a call; where w skipped a
// folder, preMagic2 and the skipped count before the digest.
func EncodePre(root Key, w Walked) []byte {
	if len(w.Skipped) == 0 {
		b := make([]byte, 0, preLen)
		b = append(b, preMagic...)
		b = append(b, root[:]...)
		return append(b, w.stateSum()...)
	}
	b := make([]byte, 0, preLen2)
	b = append(b, preMagic2...)
	b = append(b, root[:]...)
	b = binary.BigEndian.AppendUint32(b, uint32(len(w.Skipped)))
	return append(b, w.stateSum()...)
}

// DecodePre reads EncodePre's form back: the root key, the walk's digest in
// Digest's hex and its skipped count; false for any other bytes, and for a
// preMagic2 file with no skipped folder or over MaxSkipped.
func DecodePre(b []byte) (root Key, digest string, skipped int, ok bool) {
	switch {
	case len(b) == preLen && string(b[:len(preMagic)]) == preMagic:
		copy(root[:], b[len(preMagic):])
		return root, hex.EncodeToString(b[len(preMagic)+keyLen:]), 0, true
	case len(b) == preLen2 && string(b[:len(preMagic2)]) == preMagic2:
		at := len(preMagic2)
		copy(root[:], b[at:])
		k := int(binary.BigEndian.Uint32(b[at+keyLen:]))
		if k == 0 || k > MaxSkipped {
			return Key{}, "", 0, false
		}
		return root, hex.EncodeToString(b[at+keyLen+4:]), k, true
	}
	return Key{}, "", 0, false
}

// sum is Digest's bytes: stateSum where nothing is set aside, else the
// third form.
func (w Walked) sum() []byte {
	if len(w.Aside) == 0 {
		return w.stateSum()
	}
	h := sha256.New()
	var counts [12]byte
	binary.BigEndian.PutUint32(counts[:4], uint32(len(w.Table)))
	binary.BigEndian.PutUint32(counts[4:8], uint32(len(w.Skipped)))
	binary.BigEndian.PutUint32(counts[8:], uint32(len(w.Aside)))
	h.Write(counts[:])
	writeRows(h, w.Table)
	for _, k := range w.Skipped {
		h.Write(k[:])
	}
	writeRows(h, w.Aside)
	return h.Sum(nil)
}

// stateSum is StateDigest's bytes, the digest of the first two forms, over
// the deciding rows and the skipped keys only.
func (w Walked) stateSum() []byte {
	h := sha256.New()
	if len(w.Skipped) > 0 {
		var counts [8]byte
		binary.BigEndian.PutUint32(counts[:4], uint32(len(w.Table)))
		binary.BigEndian.PutUint32(counts[4:], uint32(len(w.Skipped)))
		h.Write(counts[:])
	}
	writeRows(h, w.Table)
	for _, k := range w.Skipped {
		h.Write(k[:])
	}
	return h.Sum(nil)
}

// writeRows writes t's rows to h as Encode lays them out.
func writeRows(h hash.Hash, t Table) {
	var row [rowLen]byte
	for _, r := range t {
		copy(row[:], r.Key[:])
		binary.BigEndian.PutUint64(row[keyLen:], uint64(r.Size))
		binary.BigEndian.PutUint64(row[keyLen+8:], uint64(r.Mod))
		h.Write(row[:])
	}
}

// Equal reports whether two tables hold the same rows.
func Equal(a, b Table) bool { return slices.Equal(a, b) }

// Changed compares then, a table taken earlier, with now, a walk: the paths
// now holds that then does not, or with another size or time, in path order;
// and the count of then's rows now does not hold, which are gone and have no
// name. With bothOnly, only the paths both hold with another size or time,
// and no count: where the two walks skipped other folders, a row one holds
// and the other does not may be a file in a folder the other did not read,
// so it decides nothing, while a file read at both walks is named truly
// whatever was skipped. It compares the deciding rows (then.Table and
// now.Table); a file both walks set aside is AsideChanged's. A file one
// walk set aside and the other holds deciding was read at both walks, so
// it reads as gone from or new to the deciding rows whatever bothOnly says.
// With no row set aside at either walk, bothOnly alone decides a row one
// side holds.
func Changed(then, now Walked, bothOnly bool) (changed []string, gone int) {
	return rowsChanged(then.Table, now.Table, now.Rels,
		func(k Key) bool { return !bothOnly || holds(now.Aside, k) },
		func(k Key) bool { return !bothOnly || holds(then.Aside, k) })
}

// AsideChanged is Changed over the rows set aside (Walked.Aside): then's,
// read back from a table, against now's, named by now.AsideRels, in path
// order and with the same bothOnly. A row only one side holds whose key the
// other walk's deciding rows hold is a file that crossed between the
// sections (a rule added or dropped, or the decision refused at one walk
// only): Changed reads it as gone from or new to the deciding rows, and here
// it reads as nothing, so no file is said to change or go where only its
// section did. The answer decides nothing
// (verify.StateVerdict.IgnoredChanged).
func AsideChanged(then, now Walked, bothOnly bool) (changed []string, gone int) {
	return rowsChanged(then.Aside, now.Aside, now.AsideRels,
		func(k Key) bool { return !bothOnly && !holds(now.Table, k) },
		func(k Key) bool { return !bothOnly && !holds(then.Table, k) })
}

// rowsChanged is the merge of then against now, now's rows named by rels:
// a row only then holds counts as gone where goneRow reports its key, one
// only now holds is named where newRow reports its key, and a row both
// hold is named where its size or time differs.
func rowsChanged(then, now Table, rels []string, goneRow, newRow func(Key) bool) (changed []string, gone int) {
	i, j := 0, 0
	for i < len(then) || j < len(now) {
		switch {
		case j == len(now):
			if goneRow(then[i].Key) {
				gone++
			}
			i++
		case i == len(then):
			if newRow(now[j].Key) {
				changed = append(changed, rels[j])
			}
			j++
		default:
			switch c := bytes.Compare(then[i].Key[:], now[j].Key[:]); {
			case c < 0:
				if goneRow(then[i].Key) {
					gone++
				}
				i++
			case c > 0:
				if newRow(now[j].Key) {
					changed = append(changed, rels[j])
				}
				j++
			default:
				if then[i] != now[j] {
					changed = append(changed, rels[j])
				}
				i++
				j++
			}
		}
	}
	slices.Sort(changed)
	return changed, gone
}

// holds reports whether t, in key order, has a row whose key is k.
func holds(t Table, k Key) bool {
	_, found := slices.BinarySearchFunc(t, k, func(r Row, want Key) int { return bytes.Compare(r.Key[:], want[:]) })
	return found
}

// Unread counts the folders a or b skipped, each once: two walks' Skipped,
// each in key order.
func Unread(a, b []Key) int {
	n, i, j := 0, 0, 0
	for i < len(a) || j < len(b) {
		n++
		switch {
		case j == len(b):
			i++
		case i == len(a):
			j++
		default:
			switch c := bytes.Compare(a[i][:], b[j][:]); {
			case c < 0:
				i++
			case c > 0:
				j++
			default:
				i++
				j++
			}
		}
	}
	return n
}
