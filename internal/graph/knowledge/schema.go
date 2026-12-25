// Package knowledge is the judgment store's rows: decisions, lessons and
// the other asserted kinds, imported from a repository's own written
// history into .rashomon/knowledge/<source>.json, keyed on the source's
// own ids and applied to code by global ids (docs/autosteer/PLAN.md Part
// B6, row schema v1). The index reads the directory and asserts a node per
// row with an applies_to edge per target in this repository.
package knowledge

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/rootio"
)

const (
	// Dir holds one file per imported source under the repository root.
	Dir = ".rashomon/knowledge"
	// Schema is the row schema this package writes and reads.
	Schema = 1
	// TrustFile is the name, under the store root, of the bindings `rashomon
	// graph knowledge trust` writes (internal/hook, knowtrust.go). It is
	// here, beside the rows it binds, so the inventory and purge name it
	// without importing the hook package, whose tests import the inventory.
	TrustFile = "knowledge-trust.json"
)

// MaxKnowledgeFileBytes caps each knowledge file ReadDir reads. The files
// are an import's output inside a clone, so the clone controls them, and a
// file over the cap is refused before its parse, never read in part: a
// file cut short would decode as a broken one. The cap bounds what one
// read may cost; it is not a size measured from one. A real ledger import
// of 242 rows measured 382,982 bytes, and the cap holds 43.8 times that.
// The same form as baseline.MaxGitFileBytes,
// hook.MaxOverlayContentBytes and hook.MaxHashBytes. WriteFile holds to it
// too (card WRITE-SAFE1), so no import writes a file ReadDir refuses.
const MaxKnowledgeFileBytes = 16 << 20

// The caps of the directory: MaxKnowledgeDirBytes all its files in one read,
// MaxKnowledgeDirFiles how many there are. A prompt hook reads the directory
// whole where the index holds a knowledge row, and a clone fills it, so a cap
// on each file alone bounds nothing: thirty files under it are 480 MiB. WriteFile
// holds to both, as it does to MaxKnowledgeFileBytes.
const (
	MaxKnowledgeDirBytes = 32 << 20
	MaxKnowledgeDirFiles = 256
)

// The row kinds (Part B6).
const (
	KindDecision   = "decision"
	KindLesson     = "lesson"
	KindIncident   = "incident"
	KindConvention = "convention"
	KindException  = "exception"
	KindFlow       = "flow"
	KindObjective  = "objective"
	// KindRequirement is a row of the repository's truth table (W-M1.12):
	// a product requirement with its status and what is missing.
	KindRequirement = "requirement"
)

// The lifecycle statuses: a row is a candidate until a person approves it.
const (
	StatusCandidate  = "candidate"
	StatusApproved   = "approved"
	StatusRetired    = "retired"
	StatusSuperseded = "superseded"
)

// The judgment tiers a row carries (AD4): an imported row is INFERRED
// until approved, an approved source is DECLARED, and EARNED comes from
// tallies under labels (M5).
const (
	TierInferred = "INFERRED"
	TierDeclared = "DECLARED"
	TierEarned   = "EARNED"
)

// Source is where a row came from: the file by its base name (a record
// by its directory and name), the row within it, and the file's sha256.
type Source struct {
	File   string `json:"file"`
	Row    string `json:"row"`
	Digest string `json:"digest"`
}

// Scope narrows a row to paths and languages; empty, applies_to decides.
type Scope struct {
	Paths     []string `json:"paths"`
	Languages []string `json:"languages"`
}

// Tally is the row's record under labels: k honored of n delivered.
type Tally struct {
	K int `json:"k"`
	N int `json:"n"`
}

// Step is one step of a flow row (Part B4), present and empty until M3.
type Step struct {
	Kind      string `json:"kind"`
	Ref       string `json:"ref"`
	Direction string `json:"direction"`
}

// Invariant is one invariant of a flow row (Part B4).
type Invariant struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// Predicate is one deterministic predicate of an objective row (Part B3).
type Predicate struct {
	Kind string `json:"kind"`
	Arg  string `json:"arg"`
}

// Row is one knowledge row, schema v1. Every lifecycle field is present
// from the first import, so M3 flows, M4 objectives and M5 lifecycle
// write into it without a migration. ID is the source's own id (B227,
// D161, ADR-0007); NodeID keys it in the store. Clause is the one sentence
// a brief may carry, under the approved-text rules, or "" for a row that
// is title only. AppliesTo holds global ids.
type Row struct {
	Schema      int         `json:"schema"`
	ID          string      `json:"id"`
	Kind        string      `json:"kind"`
	Title       string      `json:"title"`
	Clause      string      `json:"clause"`
	Text        string      `json:"text"`
	Source      Source      `json:"source"`
	AppliesTo   []string    `json:"applies_to"`
	Scope       Scope       `json:"scope"`
	Status      string      `json:"status"`
	Supersedes  []string    `json:"supersedes"`
	Contradicts []string    `json:"contradicts"`
	Evidence    []string    `json:"evidence"`
	Tier        string      `json:"tier"`
	Tally       Tally       `json:"tally"`
	ValidFrom   string      `json:"valid_from"`
	InvalidAt   string      `json:"invalid_at"`
	Steps       []Step      `json:"steps"`
	Invariants  []Invariant `json:"invariants"`
	Predicates  []Predicate `json:"predicates"`
}

// File is one source's rows as written under Dir. From is the source an
// import read them from, by its path from the root (sourcePath): two sources
// of one base name in two directories are told apart by it, which no row
// says, since a row names its file by the base name. It is "" in a file
// written before it was kept, or by a writer that is no import.
type File struct {
	Schema int    `json:"schema"`
	From   string `json:"from,omitempty"`
	Rows   []Row  `json:"rows"`
}

// prefixes key a node id by kind.
var prefixes = map[string]string{KindDecision: "dec", KindLesson: "les", KindIncident: "inc", KindConvention: "conv", KindException: "exc", KindFlow: "flow", KindObjective: "obj", KindRequirement: "req"}

// NodeID is the store's id for a row: the kind's prefix and the source's
// own id (les:B227, dec:D161).
func NodeID(kind, id string) graph.ID { return graph.ID(prefixes[kind] + ":" + id) }

// ReadDir reads every .json file under root/Dir in name order; a missing
// directory is no rows; a file under another schema is an error. Each file
// is opened without blocking and read only if it is a regular file of at
// most MaxKnowledgeFileBytes, so a named pipe or a link to a device never
// holds the read (READ-SAFE1a R15) and a file over the cap is refused
// before its parse (R21); either refusal names the file by its base name.
// Every file is read before the first is parsed, so a directory over
// MaxKnowledgeDirBytes or MaxKnowledgeDirFiles is refused, by an error matching
// regfile.ErrOverCap, with nothing decoded.
func ReadDir(root string) ([]Row, error) {
	es, err := os.ReadDir(filepath.Join(root, Dir))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	type source struct {
		name string
		text []byte
	}
	var srcs []source
	var total int64
	for _, e := range es {
		if !rowFile(e) {
			continue
		}
		if len(srcs) == MaxKnowledgeDirFiles {
			return nil, errDirFiles(len(srcs) + 1)
		}
		b, err := regfile.ReadCapped(filepath.Join(root, Dir, e.Name()), MaxKnowledgeFileBytes)
		switch {
		case errors.Is(err, regfile.ErrOverCap):
			return nil, fmt.Errorf("knowledge: %s: over the %d byte cap", e.Name(), MaxKnowledgeFileBytes)
		case errors.Is(err, regfile.ErrNotRegular):
			return nil, fmt.Errorf("knowledge: %s: %w", e.Name(), regfile.ErrNotRegular)
		case err != nil:
			return nil, err
		}
		if total += int64(len(b)); total > MaxKnowledgeDirBytes {
			return nil, errDirBytes(total)
		}
		srcs = append(srcs, source{e.Name(), b})
	}
	var out []Row
	for _, s := range srcs {
		var f File
		if err := json.Unmarshal(s.text, &f); err != nil {
			return nil, fmt.Errorf("knowledge: %s: %w", s.name, err)
		}
		if f.Schema != Schema {
			return nil, fmt.Errorf("knowledge: %s: schema %d, want %d; import again", s.name, f.Schema, Schema)
		}
		out = append(out, f.Rows...)
	}
	return out, nil
}

// rowFile is whether e, an entry of Dir, is one ReadDir reads.
func rowFile(e os.DirEntry) bool { return !e.IsDir() && strings.HasSuffix(e.Name(), ".json") }

func errDirFiles(n int) error {
	return fmt.Errorf("knowledge: %s would hold %d files, over the %d file cap: %w", Dir, n, MaxKnowledgeDirFiles, regfile.ErrOverCap)
}

func errDirBytes(n int64) error {
	return fmt.Errorf("knowledge: the files of %s: %w", Dir, &regfile.OverCapError{Size: n, Max: MaxKnowledgeDirBytes})
}

// dirRoom refuses a file name of size bytes that would take root/Dir past the
// caps ReadDir reads it under, the file it replaces not counted. A directory
// that does not list is no refusal: the write says why.
func dirRoom(root, name string, size int64) error {
	es, err := os.ReadDir(filepath.Join(root, Dir))
	if err != nil {
		return nil
	}
	files, total := 1, size
	for _, e := range es {
		if !rowFile(e) || e.Name() == name {
			continue
		}
		files++
		if info, err := os.Stat(filepath.Join(root, Dir, e.Name())); err == nil {
			total += info.Size()
		}
	}
	if files > MaxKnowledgeDirFiles {
		return errDirFiles(files)
	}
	if total > MaxKnowledgeDirBytes {
		return errDirBytes(total)
	}
	return nil
}

// WriteFile writes rows as name.json under root/Dir, every list present,
// and returns the path. The bytes depend on the rows alone. The write goes
// through a root opened at root, so a link on the path cannot carry it out
// of the repository, and a link at the row file itself is replaced, not
// written through. A file over MaxKnowledgeFileBytes is refused with an
// error matching regfile.ErrOverCap, and the file already there is left as
// it was; so is one that takes the directory past its caps (dirRoom). Before the write, .rashomon/.gitignore is created where nothing
// is at that name (graph.EnsureIgnoreBeside); where it cannot be, nothing
// is written.
func WriteFile(root, name string, rows []Row) (string, error) { return writeFile(root, name, "", rows) }

// writeFile is WriteFile for the rows of the source from (File.From).
func writeFile(root, name, from string, rows []Row) (string, error) {
	if rows == nil {
		rows = []Row{}
	}
	for i := range rows {
		fill(&rows[i])
	}
	b, err := json.MarshalIndent(File{Schema: Schema, From: from, Rows: rows}, "", " ")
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
	rel := filepath.Join(filepath.FromSlash(Dir), name+".json")
	b = append(b, '\n')
	if len(b) <= MaxKnowledgeFileBytes {
		if err := dirRoom(root, name+".json", int64(len(b))); err != nil {
			return "", err
		}
	}
	return filepath.Join(root, rel), rootio.ReplaceFile(r, rel, 0o644, MaxKnowledgeFileBytes, func(w io.Writer) error {
		_, err := w.Write(b)
		return err
	})
}

// fill makes every list of r present, so a reader of the file sees the
// whole schema.
func fill(r *Row) {
	r.Schema = Schema
	r.AppliesTo, r.Supersedes, r.Contradicts, r.Evidence = or(r.AppliesTo), or(r.Supersedes), or(r.Contradicts), or(r.Evidence)
	r.Scope.Paths, r.Scope.Languages = or(r.Scope.Paths), or(r.Scope.Languages)
	r.Steps, r.Invariants, r.Predicates = or(r.Steps), or(r.Invariants), or(r.Predicates)
}

func or[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

var prov = graph.Prov{Extractor: "knowledge", Version: "1"}

// Expired reports whether r's approval has ended at now: invalid_at is a time
// before it, a team pack's row being good to the second it names. An
// invalid_at that is no RFC 3339 time has ended, since nothing says it has
// not; a row that names none never ends.
func Expired(r Row, now time.Time) bool {
	if r.InvalidAt == "" {
		return false
	}
	end, err := time.Parse(time.RFC3339, r.InvalidAt)
	return err != nil || now.After(end)
}

// expiredNow is Expired at the clock, read only for a row that names an end.
func expiredNow(r Row) bool { return r.InvalidAt != "" && Expired(r, time.Now()) }

// Indexed reports whether Records makes a node of r: an id, a known kind, a
// status that is neither retired nor superseded, and an approval that has not
// ended (Expired). The knowledge trust (internal/hook, knowtrust.go) binds the
// rows it reports, so the rows a binding covers are the rows the index holds,
// and a row whose approval ends after it was bound is held from then on: its
// id has lost the row its binding covers (HoldKnowledge), whether or not the
// index was built again.
func Indexed(r Row) bool {
	return r.ID != "" && prefixes[r.Kind] != "" && r.Status != StatusRetired && r.Status != StatusSuperseded && !expiredNow(r)
}

// Records is the store's records for rows: a node per row of a known kind
// that Indexed reports, at the row's tier, with its title, text, clause,
// source file, status and tier as attributes, and an
// applies_to edge per target whose global id names this repository (rid).
// Another repository's targets wait for the workspace (M6); an id that is
// not global is ignored. A row that names when its approval ends has that as
// the attribute invalid_at, so the trust screen shows it and a binding, which
// digests a node's attributes, does not outlive a change of it; a row that
// names none has no such attribute, and its digest is what it was.
func Records(rows []Row, rid string, rev graph.Rev) []graph.Record {
	var out []graph.Record
	for _, r := range rows {
		if !Indexed(r) {
			continue
		}
		id := NodeID(r.Kind, r.ID)
		tier := graph.Inferred
		if r.Tier == TierDeclared {
			tier = graph.Declared
		}
		attrs := map[string]string{"title": r.Title, "text": r.Text, "clause": r.Clause, "source": r.Source.File, "status": r.Status, "tier": r.Tier}
		if r.InvalidAt != "" {
			attrs["invalid_at"] = r.InvalidAt
		}
		out = append(out, graph.Record{Node: &graph.Node{ID: id, Kind: r.Kind, Tier: tier, Conf: 1.0, Rev: rev, Prov: prov, Attrs: attrs}})
		for _, t := range r.AppliesTo {
			trid, local, ok := graph.SplitGlobal(graph.ID(t))
			if !ok || trid != rid {
				continue
			}
			out = append(out, graph.Record{Edge: &graph.Edge{Src: id, Pred: graph.AppliesTo, Dst: local, Tier: tier, Conf: 1.0, Rev: rev, Prov: prov}})
		}
	}
	return out
}
