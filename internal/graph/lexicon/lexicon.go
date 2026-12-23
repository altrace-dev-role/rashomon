// Package lexicon is .rashomon/lexicon.json: terms a request may use for
// the code, and the code's own words for each (docs/autosteer/PLAN.md Part
// B1, AD16). A proposer writes it when a person asks for it (graph/enrich);
// everything after that reads it as data, and nothing here calls a model.
// Every row is a guess that names the code it was made from, and it stands
// only while that code reads as it did.
package lexicon

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/engine"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/rootio"
)

const (
	// File holds the rows, under the repository root.
	File = ".rashomon/lexicon.json"
	// Schema is the form of the file this package writes and reads.
	Schema = 1
	// MaxEntries is the most rows a file holds (AD16).
	MaxEntries = 2000
	// MaxFileBytes caps the file: it lies inside a clone, so the clone
	// controls it. Write refuses rows that come to more, as Read does.
	MaxFileBytes = 4 << 20
	// MaxTermBytes is the longest a term or a word is.
	MaxTermBytes = 64
	// MaxEvidence is the most items one row is made from.
	MaxEvidence = 8
)

// file is the form of File.
type file struct {
	Schema  int     `json:"schema"`
	Entries []Entry `json:"entries"`
}

// Entry is one term and the code's words for it, the best first, how sure
// the proposer was, and where the row came from.
type Entry struct {
	Term      string   `json:"term"`
	ExpandsTo []string `json:"expands_to"`
	Conf      float64  `json:"conf"`
	Prov      Prov     `json:"prov"`
}

// Prov is an entry's provenance in the graph's terms (graph.Prov): the
// extractor is the proposer, the version its model and the digest of what
// it was asked, and the evidence each item it read (Item.Evidence).
type Prov struct {
	Extractor string   `json:"extractor"`
	Version   string   `json:"version"`
	Evidence  []string `json:"evidence"`
}

// Item is what a proposer may be told of one node: its id, which holds a
// symbol's name or a file's path, a symbol's signature and doc comment, and
// a knowledge row's own words. No value of a constant is in it.
type Item struct {
	ID   graph.ID `json:"id"`
	Sig  string   `json:"sig,omitempty"`
	Doc  string   `json:"doc,omitempty"`
	Text string   `json:"text,omitempty"`
}

// ItemOf is what a proposer may be told of n; false for a node it is told
// nothing of: a unit, a module, a table, a session's, or another
// repository's.
func ItemOf(n graph.Node) (Item, bool) {
	if _, _, foreign := graph.SplitGlobal(n.ID); foreign {
		return Item{}, false
	}
	switch {
	case n.Kind == "sym":
		return Item{ID: n.ID, Sig: n.Attrs["sig"], Doc: n.Attrs["doc"]}, true
	case n.Kind == "file":
		return Item{ID: n.ID}, true
	case engine.IsKnowledge(n.Kind):
		return Item{ID: n.ID, Text: strings.TrimSpace(n.Attrs["title"] + " " + n.Attrs["text"])}, true
	}
	return Item{}, false
}

// Evidence is the item as a row cites it: a digest of all of it, a space
// and its id. It is the same as long as the item reads the same, so a line
// moved or a body changed leaves it as it was.
func (it Item) Evidence() string {
	b, _ := json.Marshal(it) // four strings always marshal
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8]) + " " + string(it.ID)
}

// Holds reports whether word is one word as the scorer reads it
// (engine.Tokens) and the item has it: in its name, its path, its
// signature, its doc comment or its text.
func (it Item) Holds(word string) bool {
	w := engine.Tokens(word)
	if len(w) != 1 {
		return false
	}
	f := engine.FieldsOf(graph.Node{ID: it.ID, Attrs: map[string]string{"sig": it.Sig, "doc": it.Doc}})
	return slices.Contains(f.Name, w[0]) || slices.Contains(f.Path, w[0]) || slices.Contains(f.Summary, w[0]) ||
		slices.Contains(engine.Tokens(it.Text), w[0])
}

// Check is why e is no row, in words that hold none of e's: a row may come
// from a model or a clone, and the reason is printed. A term is lower-case
// letters, digits, spaces, hyphens and underscores with a word the scorer
// reads; what it expands to is one to engine.MaxExpansions such words of
// letters and digits.
func (e Entry) Check() error {
	switch {
	case !plain(e.Term, " -_") || len(engine.Tokens(e.Term)) == 0:
		return fmt.Errorf("the term is not lower-case words in at most %d bytes", MaxTermBytes)
	case len(e.ExpandsTo) == 0 || len(e.ExpandsTo) > engine.MaxExpansions:
		return fmt.Errorf("it expands to %d words, not 1 to %d", len(e.ExpandsTo), engine.MaxExpansions)
	case !(e.Conf > 0 && e.Conf <= 1):
		return errors.New("its conf is not above 0 and at most 1")
	case len(e.Prov.Evidence) == 0 || len(e.Prov.Evidence) > MaxEvidence:
		return fmt.Errorf("it is from %d items, not 1 to %d", len(e.Prov.Evidence), MaxEvidence)
	}
	for i, w := range e.ExpandsTo {
		if !plain(w, "") || len(engine.Tokens(w)) != 1 {
			return fmt.Errorf("word %d it expands to is not one lower-case word in at most %d bytes", i+1, MaxTermBytes)
		}
	}
	return nil
}

// plain reports whether s is at most MaxTermBytes of lower-case letters,
// digits and the characters of also.
func plain(s, also string) bool {
	return len(s) <= MaxTermBytes && !strings.ContainsFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || strings.ContainsRune(also, r))
	})
}

// check is the first of entries that is no row, or that there are more
// than MaxEntries.
func check(entries []Entry) error {
	if len(entries) > MaxEntries {
		return fmt.Errorf("%s: %d rows, over the %d a lexicon holds", File, len(entries), MaxEntries)
	}
	for i, e := range entries {
		if err := e.Check(); err != nil {
			return fmt.Errorf("%s: row %d: %w", File, i+1, err)
		}
	}
	return nil
}

// Read is the rows of root's lexicon as they are written, none where there
// is no file. A file that is not a regular one, is over MaxFileBytes, is
// under another schema or holds a row that is none is an error naming it,
// and no row of it is returned.
func Read(root string) ([]Entry, error) {
	b, err := regfile.ReadCapped(filepath.Join(root, filepath.FromSlash(File)), MaxFileBytes)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var f file
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", File, err)
	}
	if f.Schema != Schema {
		return nil, fmt.Errorf("%s: schema %d, want %d", File, f.Schema, Schema)
	}
	if err := check(f.Entries); err != nil {
		return nil, err
	}
	return f.Entries, nil
}

// Current is the entries whose every item reads at rev as it did when the
// row was made, in their order, and how many do not. An item gone, or one
// ItemOf says nothing of, is not as it was.
func Current(entries []Entry, g *graph.Store, rev graph.Rev) ([]Entry, int) {
	stands := func(evidence string) bool {
		_, id, _ := strings.Cut(evidence, " ")
		n, ok := g.Node(graph.ID(id), rev)
		if !ok {
			return false
		}
		it, ok := ItemOf(n)
		return ok && it.Evidence() == evidence
	}
	var out []Entry
	for _, e := range entries {
		if !slices.ContainsFunc(e.Prov.Evidence, func(ev string) bool { return !stands(ev) }) {
			out = append(out, e)
		}
	}
	return out, len(entries) - len(out)
}

// Load is root's lexicon as engine.Options.Lexicon takes it: the words of
// each term in the rows that are current at rev, those of the surer row
// first, and how many rows are not current. No file is no terms.
func Load(root string, g *graph.Store, rev graph.Rev) (terms map[string][]string, stale int, err error) {
	entries, err := Read(root)
	if err != nil || len(entries) == 0 {
		return nil, 0, err
	}
	entries, stale = Current(entries, g, rev)
	slices.SortStableFunc(entries, func(a, b Entry) int { return cmp.Compare(b.Conf, a.Conf) })
	terms = make(map[string][]string, len(entries))
	for _, e := range entries {
		terms[e.Term] = append(terms[e.Term], e.ExpandsTo...)
	}
	return terms, stale, nil
}

// Write replaces root's lexicon with entries and returns its path. Rows
// Read would refuse are refused here, and then the file already there is
// left as it was. The write goes through a root opened at root, so a link
// on the path cannot carry it out of the repository. .rashomon/.gitignore
// is made first where there is none (graph.EnsureIgnoreBeside); it does not
// name the lexicon, which a person reads and commits.
func Write(root string, entries []Entry) (string, error) {
	if err := check(entries); err != nil {
		return "", err
	}
	b, err := json.MarshalIndent(file{Schema: Schema, Entries: append([]Entry{}, entries...)}, "", " ")
	if err != nil {
		return "", err
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return "", err
	}
	defer r.Close() //nolint:errcheck // the root holds only a directory handle
	if err := graph.EnsureIgnoreBeside(r); err != nil {
		return "", err
	}
	rel := filepath.FromSlash(File)
	return filepath.Join(root, rel), rootio.ReplaceFile(r, rel, 0o644, MaxFileBytes, func(w io.Writer) error {
		_, err := w.Write(append(b, '\n'))
		return err
	})
}
