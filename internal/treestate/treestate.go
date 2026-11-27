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
// Fail closed: a walk past its deadline, over MaxFiles, or that cannot read a
// folder it does not skip is not a table, and the caller reads unknown, which
// is the record's reading alone. A partial table would read the files it
// missed as unchanged.
//
// Known limit: a file rewritten with the same content, or touched, reads as
// changed; two writes of one size inside the file system's time resolution
// read as one.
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
	"path/filepath"
	"slices"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// MaxFiles is the most files a walk lists; over it the walk is no table.
const MaxFiles = 20000

// keyLen is a row's key: the first 16 bytes of an HMAC-SHA256.
const keyLen = 16

// rowLen is a row encoded: its key, its size and its time, 8 bytes each.
const rowLen = keyLen + 16

// magic opens an encoded table; a later layout changes it.
const magic = "rashomon tree-state 1\n"

// headerLen is magic, the family key, the root key and the row count.
const headerLen = len(magic) + 2*keyLen + 4

// preMagic opens a before-call digest (EncodePre).
const preMagic = "rashomon tree-state pre 1\n"

// preLen is a before-call digest encoded: preMagic, the root key and the
// SHA-256 of the rows.
const preLen = len(preMagic) + keyLen + sha256.Size

// MaxEncoded is the largest encoded table, for a reader's limit.
const MaxEncoded = int64(headerLen + MaxFiles*rowLen)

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

// Walked is a walk: its table and, in memory only, each row's path, Rels[i]
// being Table[i]'s.
type Walked struct {
	Table Table
	Rels  []string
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
type Filter struct {
	Listed  func(rel string) bool
	Pruned  func(relDir string) bool
	Markers []string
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
// filter with no Listed, and where a folder could not be read. It follows
// no link: a link is not a regular file, and a linked folder is not entered.
func Walk(root string, key []byte, f Filter, deadline time.Time, now func() time.Time) (Walked, bool) {
	if root == "" || !filepath.IsAbs(root) || f.Listed == nil {
		return Walked{}, false
	}
	if info, err := os.Lstat(root); err != nil || !info.IsDir() {
		return Walked{}, false
	}
	mac := domainMAC(key, pathDomain)
	type entry struct {
		row Row
		rel string
	}
	var entries []entry
	seen, ok := 0, true
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if seen++; seen&255 == 0 && now().After(deadline) {
			ok = false
			return errStop
		}
		if err != nil {
			ok = false
			return errStop
		}
		if path == root {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			ok = false
			return errStop
		}
		rel = filepath.ToSlash(rel)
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
			ok = false
			return errStop
		}
		entries = append(entries, entry{Row{keyed(mac, rel), info.Size(), info.ModTime().UnixNano()}, rel})
		return nil
	})
	if !ok || err != nil || now().After(deadline) {
		return Walked{}, false
	}
	slices.SortFunc(entries, func(a, b entry) int { return bytes.Compare(a.row.Key[:], b.row.Key[:]) })
	w := Walked{Table: make(Table, len(entries)), Rels: make([]string, len(entries))}
	for i := range entries {
		w.Table[i], w.Rels[i] = entries[i].row, entries[i].rel
	}
	return w, true
}

// Encode is t under h, the form a table file holds.
func (t Table) Encode(h Header) []byte {
	b := make([]byte, 0, headerLen+len(t)*rowLen)
	b = append(b, magic...)
	b = append(b, h.Family[:]...)
	b = append(b, h.Root[:]...)
	b = binary.BigEndian.AppendUint32(b, uint32(len(t)))
	for _, r := range t {
		b = append(b, r.Key[:]...)
		b = binary.BigEndian.AppendUint64(b, uint64(r.Size))
		b = binary.BigEndian.AppendUint64(b, uint64(r.Mod))
	}
	return b
}

// Decode reads Encode's form back; false for any other bytes, and for rows
// out of key order.
func Decode(b []byte) (h Header, t Table, ok bool) {
	if len(b) < headerLen || string(b[:len(magic)]) != magic {
		return Header{}, nil, false
	}
	at := len(magic)
	copy(h.Family[:], b[at:])
	copy(h.Root[:], b[at+keyLen:])
	n := int(binary.BigEndian.Uint32(b[at+2*keyLen:]))
	body := b[headerLen:]
	if n > MaxFiles || len(body) != n*rowLen {
		return Header{}, nil, false
	}
	t = make(Table, n)
	for i := range t {
		r := body[i*rowLen:]
		copy(t[i].Key[:], r)
		t[i].Size = int64(binary.BigEndian.Uint64(r[keyLen:]))
		t[i].Mod = int64(binary.BigEndian.Uint64(r[keyLen+8:]))
		if i > 0 && bytes.Compare(t[i-1].Key[:], t[i].Key[:]) >= 0 {
			return Header{}, nil, false
		}
	}
	return h, t, true
}

// Digest is the hex SHA-256 of t's rows as Encode lays them out, the one
// value a gate run's record keeps of its table.
func (t Table) Digest() string { return hex.EncodeToString(t.sum()) }

// EncodePre is the before-call file of a walk of root (RootKey) whose rows
// were t: the rows' SHA-256 alone, which tells the table the call's post
// takes equal or not (rule 9), so no row is kept before a call.
func EncodePre(root Key, t Table) []byte {
	b := make([]byte, 0, preLen)
	b = append(b, preMagic...)
	b = append(b, root[:]...)
	return append(b, t.sum()...)
}

// DecodePre reads EncodePre's form back: the root key and the rows' digest
// in Digest's hex; false for any other bytes.
func DecodePre(b []byte) (root Key, digest string, ok bool) {
	if len(b) != preLen || string(b[:len(preMagic)]) != preMagic {
		return Key{}, "", false
	}
	copy(root[:], b[len(preMagic):])
	return root, hex.EncodeToString(b[len(preMagic)+keyLen:]), true
}

func (t Table) sum() []byte {
	h := sha256.New()
	var row [rowLen]byte
	for _, r := range t {
		copy(row[:], r.Key[:])
		binary.BigEndian.PutUint64(row[keyLen:], uint64(r.Size))
		binary.BigEndian.PutUint64(row[keyLen+8:], uint64(r.Mod))
		h.Write(row[:])
	}
	return h.Sum(nil)
}

// Equal reports whether two tables hold the same rows.
func Equal(a, b Table) bool { return slices.Equal(a, b) }

// Changed compares then, a table taken earlier, with now, a walk: the paths
// now holds that then does not, or with another size or time, in path order;
// and the count of then's rows now does not hold, which are gone and have no
// name.
func Changed(then Table, now Walked) (changed []string, gone int) {
	i, j := 0, 0
	for i < len(then) || j < len(now.Table) {
		switch {
		case j == len(now.Table):
			gone++
			i++
		case i == len(then):
			changed = append(changed, now.Rels[j])
			j++
		default:
			switch c := bytes.Compare(then[i].Key[:], now.Table[j].Key[:]); {
			case c < 0:
				gone++
				i++
			case c > 0:
				changed = append(changed, now.Rels[j])
				j++
			default:
				if then[i] != now.Table[j] {
					changed = append(changed, now.Rels[j])
				}
				i++
				j++
			}
		}
	}
	slices.Sort(changed)
	return changed, gone
}
