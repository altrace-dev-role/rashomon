package pgraph

import (
	"bytes"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// LinksFile is where `pgraph link` keeps the links it found, in StateDir
// beside the log. A sync neither writes nor reads it.
const LinksFile = "pgraph.links"

// LinksHeader is the first line of a links file: one line per link, "from
// commit, to commit, from id, to id", tab-separated, in that order and
// without duplicates. A change of line meaning takes a new header.
const LinksHeader = "pgraph-links v0"

// MaxLinksBytes bounds a whole links file, and MaxLinks the links it holds: a
// line of one-letter fields is eight bytes and decodes to over ten times
// that, so the bytes alone do not bound what a reader keeps.
const (
	MaxLinksBytes = MaxLogBytes
	MaxLinks      = 1_000_000
)

const linkFields = 4

// maxLinkBytes bounds one line: four fields at their cap and the tabs between
// them.
const maxLinkBytes = linkFields*MaxFieldBytes + linkFields - 1

// SymbolLink says the symbol with id FromID at FromCommit is the symbol with
// id ToID at ToCommit. The commits are what the caller names the two trees.
type SymbolLink struct{ FromCommit, ToCommit, FromID, ToID string }

func (l SymbolLink) fields() [linkFields]string {
	return [...]string{l.FromCommit, l.ToCommit, l.FromID, l.ToID}
}

func (l SymbolLink) check() error {
	for i, name := range [...]string{"from commit", "to commit", "from id", "to id"} {
		if err := checkField(name, l.fields()[i]); err != nil {
			return err
		}
	}
	return nil
}

func linkLess(a, b SymbolLink) bool {
	x, y := a.fields(), b.fields()
	for i := range x {
		if x[i] != y[i] {
			return x[i] < y[i]
		}
	}
	return false
}

// LinkPrograms is Link over every module of two trees, each tree's programs
// taken as one snapshot, so a function moved from one module to another
// links. An id two modules of a tree share is Link's error.
func LinkPrograms(oldProgs, curProgs []*Program) ([]LinkPair, error) {
	all := func(progs []*Program) []Fingerprint {
		var out []Fingerprint
		for _, p := range progs {
			out = append(out, Fingerprints(p)...)
		}
		return out
	}
	return Link(all(oldProgs), all(curProgs))
}

// EncodeLinks is the links file of links, sorted and without duplicates. It
// refuses a field the format cannot carry, a file over MaxLinksBytes and more
// than MaxLinks links; links itself is left as it was.
func EncodeLinks(links []SymbolLink) ([]byte, error) { return encodeLinks(links, MaxLinks) }

func encodeLinks(links []SymbolLink, most int) ([]byte, error) {
	sorted := append([]SymbolLink(nil), links...)
	sort.Slice(sorted, func(i, j int) bool { return linkLess(sorted[i], sorted[j]) })
	var b strings.Builder
	b.WriteString(LinksHeader + "\n")
	n := 0
	for i, l := range sorted {
		if i > 0 && l == sorted[i-1] {
			continue
		}
		if n++; n > most {
			return nil, fmt.Errorf("pgraph: links are over the cap of %d", most)
		}
		if err := l.check(); err != nil {
			return nil, err
		}
		f := l.fields()
		b.WriteString(strings.Join(f[:], "\t") + "\n")
		if b.Len() > MaxLinksBytes {
			return nil, fmt.Errorf("pgraph: links are over the %d byte cap", MaxLinksBytes)
		}
	}
	return []byte(b.String()), nil
}

// DecodeLinks reads a links file. It is strict: what EncodeLinks would not
// write is refused, so decode-then-encode is the identity. It takes one line
// at a time, bounded before it is split, so a file of nothing but newlines or
// tabs is refused at its first line and never split into a slice of millions.
func DecodeLinks(b []byte) ([]SymbolLink, error) { return decodeLinks(b, MaxLinks) }

func decodeLinks(b []byte, most int) ([]SymbolLink, error) {
	if len(b) > MaxLinksBytes {
		return nil, fmt.Errorf("pgraph: links are %d bytes, cap %d", len(b), MaxLinksBytes)
	}
	if len(b) == 0 || b[len(b)-1] != '\n' {
		return nil, errors.New("pgraph: links are empty or lack a final newline")
	}
	head, b, _ := bytes.Cut(b, []byte("\n"))
	if string(head) != LinksHeader {
		return nil, errors.New("pgraph: bad links header")
	}
	var out []SymbolLink
	for i := 0; len(b) > 0; i++ {
		var line []byte
		line, b, _ = bytes.Cut(b, []byte("\n"))
		if len(out) == most {
			return nil, fmt.Errorf("pgraph: links line %d is past the cap of %d links", i+2, most)
		}
		if len(line) > maxLinkBytes {
			return nil, fmt.Errorf("pgraph: links line %d is over %d bytes", i+2, maxLinkBytes)
		}
		if n := bytes.Count(line, []byte("\t")) + 1; n != linkFields {
			return nil, fmt.Errorf("pgraph: links line %d: %d fields, want %d", i+2, n, linkFields)
		}
		c := strings.Split(string(line), "\t")
		l := SymbolLink{c[0], c[1], c[2], c[3]}
		if err := l.check(); err != nil {
			return nil, fmt.Errorf("pgraph: links line %d: %w", i+2, err)
		}
		if i > 0 && l == out[i-1] {
			return nil, fmt.Errorf("pgraph: links line %d: a link named twice", i+2)
		}
		if i > 0 && linkLess(l, out[i-1]) {
			return nil, fmt.Errorf("pgraph: links line %d: out of order", i+2)
		}
		out = append(out, l)
	}
	return out, nil
}
