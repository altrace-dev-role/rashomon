package platform

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
)

// The links file `pgraph link` writes beside the log (pgraph/linkcodec.go
// LinksFile, LinksHeader): its header, then one line per link, "from commit,
// to commit, from id, to id", tab-separated, sorted and without duplicates.
// The name and the header are the boundary, as LogHeader is. No sync writes
// it and the walk file does not vouch for it, so a link is a hint of where a
// symbol went and never proof that it is there: a reader takes the id a link
// gives only where the vouched log declares it (Figures).
const (
	linksFile = "pgraph.links"
	// LinksHeader is the one links format this package reads.
	LinksHeader = "pgraph-links v0"
	// MaxLinksBytes caps the links file, which a prompt's read takes whole
	// (INV-10). pgraph's own cap is higher: a file between the two is refused
	// here.
	MaxLinksBytes = 16 << 20
	// maxLinks caps the links it holds: a line of one-letter fields is eight
	// bytes and over ten times that decoded. One of a commit's name and two ids
	// is some eighty, so a file that pgraph wrote meets the byte cap first.
	maxLinks = 200_000
	// maxLinkLine bounds one line: four fields at the field cap and the tabs
	// between them.
	maxLinkLine = 4*maxFieldBytes + 3
)

// SymbolLink says the symbol with id FromID at FromCommit is the symbol with
// id ToID at ToCommit.
type SymbolLink struct{ FromCommit, ToCommit, FromID, ToID string }

func (l SymbolLink) fields() []string {
	return []string{l.FromCommit, l.ToCommit, l.FromID, l.ToID}
}

// LinksPath is where pgraph link keeps the links of the repository at root.
func LinksPath(root string) string { return filepath.Join(root, stateDir, linksFile) }

// ReadLinks is the links file under root, nil with no error where there is
// none. It refuses the file whole over MaxLinksBytes or maxLinks, where it is no
// regular file, and wherever pgraph's own decoder would: another header, a torn last
// line, a line that is not four fields that are neither empty nor over the
// field cap, and a line out of order or named twice. Nor does it follow a link
// that leaves the root (readState). It takes one line at a time, bounded
// before it is split, so a file of nothing but newlines or tabs is refused at
// its first line and never split into a slice of millions.
func ReadLinks(root string) ([]SymbolLink, error) {
	b, err := readState(root, linksFile, MaxLinksBytes)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	header, rest, _ := bytes.Cut(b, []byte("\n"))
	if !bytes.HasSuffix(b, []byte("\n")) || string(header) != LinksHeader {
		return nil, errors.New("platform: the links lack a final newline or their header is not " + LinksHeader)
	}
	var out []SymbolLink
	for i := 0; len(rest) > 0; i++ {
		var line []byte
		line, rest, _ = bytes.Cut(rest, []byte("\n"))
		if len(out) == maxLinks {
			return nil, fmt.Errorf("platform: the links are more than %d", maxLinks)
		}
		if len(line) > maxLinkLine || bytes.Count(line, []byte("\t")) != 3 {
			return nil, fmt.Errorf("platform: links line %d is not two commits and two ids", i+2)
		}
		f := strings.Split(string(line), "\t")
		if slices.ContainsFunc(f, func(s string) bool { return s == "" || len(s) > maxFieldBytes }) {
			return nil, fmt.Errorf("platform: links line %d is not two commits and two ids", i+2)
		}
		if i > 0 && slices.Compare(out[i-1].fields(), f) >= 0 {
			return nil, fmt.Errorf("platform: links line %d is out of order or named twice", i+2)
		}
		out = append(out, SymbolLink{FromCommit: f[0], ToCommit: f[1], FromID: f[2], ToID: f[3]})
	}
	return out, nil
}

// ResolveLink is the id the symbol id became, by following links from it to
// one that no link renames. It is id itself, no answer, where no link names
// it, where the way comes back on itself, and where a step links to two ids:
// which of them the symbol became is a guess.
func ResolveLink(links []SymbolLink, id string) string {
	return indexLinks(links).resolve(id)
}

// linkStep is where the links lead from one id: to, the one other id they
// give, or split where they give two.
type linkStep struct {
	to    string
	split bool
}

// linkIndex is the links by the id they rename, built in one pass, so a step
// of ResolveLink's way is one lookup and not a scan of every link (a links
// file may hold as many lines as fit under MaxLinksBytes, and a prompt's read
// resolves each of them). next holds a step for every id a link renames to
// another; done holds what each id met so far resolved to, itself where it
// has no answer, so the ways of two ids that meet are walked once.
type linkIndex struct {
	next map[string]linkStep
	done map[string]string
}

func indexLinks(links []SymbolLink) *linkIndex {
	x := &linkIndex{next: make(map[string]linkStep, len(links)), done: map[string]string{}}
	for _, l := range links {
		if l.ToID == l.FromID {
			continue
		}
		step, ok := x.next[l.FromID]
		switch {
		case !ok:
			x.next[l.FromID] = linkStep{to: l.ToID}
		case step.to != l.ToID && !step.split:
			step.split = true
			x.next[l.FromID] = step
		}
	}
	return x
}

// resolve is ResolveLink over the index. An id on a way that has no answer
// (it comes back on itself, or a step of it has two answers) has none
// either, so each id is marked as its own answer when the way reaches it,
// and a way that meets such a mark, its own or an earlier call's, ends there
// with no answer.
func (x *linkIndex) resolve(id string) string {
	var way []string
	for at := id; ; {
		step, linked := x.next[at]
		if !linked {
			for _, w := range way {
				x.done[w] = at
			}
			return at
		}
		if to, met := x.done[at]; met {
			if to == at {
				return id
			}
			for _, w := range way {
				x.done[w] = to
			}
			return to
		}
		x.done[at] = at
		if step.split {
			return id
		}
		way = append(way, at)
		at = step.to
	}
}

// renamed is, for each of names, the ids that links say symbols it spells
// became, sorted and each once. The index of the links is built when the
// first link spells one of names, so a read that asks after names no link
// spells, as most do, builds none.
func renamed(links []SymbolLink, names []string) map[string][]string {
	out := map[string][]string{}
	if len(links) == 0 || len(names) == 0 {
		return out
	}
	var x *linkIndex
	for _, l := range links {
		for _, name := range names {
			if !named([]byte(l.FromID), name) {
				continue
			}
			if x == nil {
				x = indexLinks(links)
			}
			if to := x.resolve(l.FromID); to != l.FromID {
				out[name] = append(out[name], to)
			}
		}
	}
	for name, ids := range out {
		slices.Sort(ids)
		out[name] = slices.Compact(ids)
	}
	return out
}
