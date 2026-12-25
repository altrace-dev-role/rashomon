package knowledge

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/rootio"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// Report is what an import kept and dropped, one entry per source.
type Report struct {
	Sources []SourceReport
}

// SourceReport counts one source's rows: those with a clause under the
// approved-text rules, those title only (no clause written, or one refused,
// with a note naming the refusal), the titles under the same rules, the
// lines that started as a row and did not parse, the applies_to ids
// resolved against the index and the path-like words it did not hold.
type SourceReport struct {
	File, Written                                                 string
	Rows, Clauses, TitleOnly, Titles, Unparsed, Resolved, Dropped int
	Notes                                                         []string
}

// String is the report as the verb prints it.
func (r Report) String() string {
	var b strings.Builder
	for _, s := range r.Sources {
		fmt.Fprintf(&b, "%s: %d row(s), %d with a clause, %d title only, %d unparsed; %d title(s) a brief can carry; applies_to %d resolved, %d path(s) not in the index -> %s\n",
			s.File, s.Rows, s.Clauses, s.TitleOnly, s.Unparsed, s.Titles, s.Resolved, s.Dropped, s.Written)
		for _, n := range s.Notes {
			fmt.Fprintf(&b, "  %s\n", n)
		}
	}
	return b.String()
}

// Import reads each source (a ledger file, a notes file with decision
// lines, or a directory of decision records), writes its rows under
// root/Dir as <name>.json and reports what it kept: each row's clause
// under the approved-text rules or title only, and the paths the row
// names that the index g holds, as global ids under rid, or does not. The
// bytes written depend on the sources and the index alone, so a second
// import changes nothing.
//
// Two sources that would be written under one name (notes/LEDGER.txt and
// old/ledger.md are both ledger.json) are refused before either is read:
// the second's rows would replace the first's, and the report would count
// both as kept. The name is made once for each source and is the one its
// rows are written under; a source whose name holds no letter or digit has
// none and is refused, since its file would be the bare extension. Every
// source is read, and held against the file its rows would replace (kept),
// and every file is held to the caps ReadDir reads them under, all of them
// together (dirRoom), before any is written, so an import that is refused for
// one source has written nothing for another.
func Import(root string, sources []string, g *graph.Store, rid string, rev graph.Rev) (Report, error) {
	names, written := make([]string, len(sources)), map[string]string{}
	for i, src := range sources {
		name := fileName(src)
		if name == "" {
			return Report{}, fmt.Errorf("knowledge: %s has no letter or digit to name the file of its rows by; nothing was written, rename it", src)
		}
		if first, ok := written[name]; ok {
			return Report{}, fmt.Errorf("knowledge: %s and %s would both be written as %s.json; nothing was written, rename one", first, src, name)
		}
		names[i], written[name] = name, src
	}
	idx := newResolver(g, rev)
	read, reports, paths := make([][]Row, len(sources)), make([]SourceReport, len(sources)), make([]string, len(sources))
	for i, src := range sources {
		var err error
		paths[i] = sourcePath(root, src)
		if read[i], reports[i], err = importOne(root, names[i], src, paths[i], idx, rid); err != nil {
			return Report{}, err
		}
	}
	texts, room := make([][]byte, len(sources)), make(map[string][]byte, len(sources))
	for i := range sources {
		var err error
		if texts[i], err = encodeRows(paths[i], read[i]); err != nil {
			return Report{}, err
		}
		if len(texts[i]) > MaxKnowledgeFileBytes {
			return Report{}, fmt.Errorf("knowledge: the rows of %s; nothing was written: %w", sources[i], &regfile.OverCapError{Size: int64(len(texts[i])), Max: MaxKnowledgeFileBytes})
		}
		room[names[i]+".json"] = texts[i]
	}
	if err := dirRoom(root, room); err != nil {
		return Report{}, err
	}
	var rep Report
	for i, sr := range reports {
		var err error
		if sr.Written, err = putRows(root, names[i], texts[i]); err != nil {
			return Report{}, err
		}
		rep.Sources = append(rep.Sources, sr)
	}
	return rep, nil
}

// importOne reads src, whose rows are to be written as name.json under
// root/Dir, and is its rows as they are written with the report of them. It
// writes nothing. at is src's path from the root (sourcePath).
func importOne(root, name, src, at string, idx *resolver, rid string) ([]Row, SourceReport, error) {
	p, err := parse(src, rid)
	if err == nil {
		err = kept(root, name, src, p.from, at)
	}
	if err != nil {
		return nil, SourceReport{}, err
	}
	rows := p.rows
	sr := SourceReport{File: src, Rows: len(rows), Unparsed: p.unparsed}
	for i := range rows {
		r := &rows[i]
		c, err := clause(r.Clause)
		switch {
		case r.Clause == "":
			sr.TitleOnly++
		case err != nil:
			sr.TitleOnly++
			sr.Notes = append(sr.Notes, fmt.Sprintf("%s: clause refused, title only: %v", r.ID, err))
			c = ""
		default:
			sr.Clauses++
		}
		r.Clause = c
		named, dropped := idx.resolve(r.Title+" "+r.Text, rid)
		refs, missed := idx.resolveRefs(r.Evidence, rid)
		// A team pack's row comes with the targets its approver saw.
		r.AppliesTo = union(r.AppliesTo, union(named, refs))
		sr.Resolved += len(r.AppliesTo)
		sr.Dropped += dropped + missed
		// The title is a lesson's failure and any row's fallback line, so it
		// passes the clause's rules too, after applies_to is read from the
		// raw words; a title they refuse stays as written and no brief
		// carries it.
		if t, err := clause(r.Title); err == nil {
			r.Title = t
			sr.Titles++
		}
	}
	return rows, sr, nil
}

// kept refuses a source whose rows would replace, in name.json under
// root/Dir, the rows of another: a row there whose source is not from, what
// the rows of src name as theirs (parsed.from). The names of two sources are
// held apart within one import (Import); this holds them apart from one
// import to the next, where notes/LEDGER.txt imported today would otherwise
// take the place of the rows old/ledger.md gave yesterday with no word of
// it. A file that is not there, or does not read as rows of this schema,
// says nothing of where it came from and is replaced as before; so is any
// file where src is a team pack, whose rows each name a source of their own.
//
// A row names its file by the base name, which notes/LEDGER.md and
// old/LEDGER.md share: held by the rows alone, the second took the place of
// the first with no word of it. So the file says the path from the root of
// the source an import read it from (File.From), and one that says it is
// held to at, src's own, or to another spelling of it the volume opens as
// the same file (sameSource): the rows are looked at only in a file written
// before it was kept, which is replaced as it was then.
func kept(root, name, src, from, at string) error {
	if from == "" {
		return nil
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return nil // nothing is there to replace, and the write says why
	}
	defer r.Close() //nolint:errcheck // the root holds only a directory handle
	b, err := rootio.ReadRegular(r, filepath.Join(filepath.FromSlash(Dir), name+".json"), MaxKnowledgeFileBytes)
	var f File
	if err != nil || json.Unmarshal(b, &f) != nil || f.Schema != Schema {
		return nil
	}
	if f.From != "" {
		if f.From != at && !sameSource(root, f.From, at) {
			return fmt.Errorf("knowledge: %s.json holds the rows of %q, and %s would replace them; nothing was written, rename the source or remove the file", name, f.From, src)
		}
		return nil
	}
	for _, row := range f.Rows {
		if was := row.Source.File; was != from && !(strings.HasSuffix(from, "/") && strings.HasPrefix(was, from)) {
			return fmt.Errorf("knowledge: %s.json holds the rows of %q, and %s would replace them; nothing was written, rename the source or remove the file", name, was, src)
		}
	}
	return nil
}

// sourcePath is src as the file of its rows names it (File.From): its path
// from root, in slashes, a directory's with a slash after it. Both are made
// whole and their links followed first, so one source is one path however
// it is spelled or reached; where either does not resolve, it is taken as
// written. A source outside root is the way to it from root, and one no
// way leads to from there (another volume) its whole path.
func sourcePath(root, src string) string {
	at := wholePath(src)
	if rel, err := filepath.Rel(wholePath(root), at); err == nil {
		at = rel
	}
	if at = filepath.ToSlash(at); isDir(src) {
		at = strings.TrimSuffix(at, "/") + "/"
	}
	return at
}

// wholePath is p made whole and its links followed; where either fails, p as
// far as it got.
func wholePath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	if real, err := filepath.EvalSymlinks(p); err == nil {
		p = real
	}
	return p
}

// sameSource is whether was and at, two source paths as sourcePath spells
// them from root, that differ as strings, are one file or directory still.
// A volume that folds case, or one that holds a name in more than one
// normal form, opens notes/LEDGER.md as Notes/ledger.md too, and following
// links does not make the two spellings one: held by the string alone, the
// source that wrote a file was refused as another's when it was named again
// in other letters. The volume is asked (os.SameFile). A path that is not
// there is the same as none, so a source that has moved is held apart as
// before; two names of one file (a hard link) are one source, since the
// rows read from either are the same.
func sameSource(root, was, at string) bool {
	root = wholePath(root)
	stat := func(p string) os.FileInfo {
		if p = filepath.FromSlash(p); !filepath.IsAbs(p) {
			p = filepath.Join(root, p)
		}
		info, err := os.Stat(p)
		if err != nil {
			return nil
		}
		return info
	}
	a, b := stat(was), stat(at)
	return a != nil && b != nil && os.SameFile(a, b)
}

// parsed is one source as read: its rows, the count of its lines that
// started as a row and did not parse, and from, what the source of each of
// its rows names as its file: the source's base name, a directory's with a
// slash after it, which the name of each record follows, and "" for a team
// pack, whose rows each name their own.
type parsed struct {
	rows     []Row
	unparsed int
	from     string
}

// parse reads src by its shape: a directory is decision records; a file
// named or shaped as a team pack is one, or an error, and keeps the source
// each of its rows names; a JSON object with a rows list is a truth table; a
// file with at least one ledger row is a ledger; any other file holds
// decision lines (a prose line that starts with a row id does not make a
// ledger). rid is the repository's id, which a team pack is held to.
func parse(src, rid string) (parsed, error) {
	info, err := os.Stat(src)
	if err != nil {
		return parsed{}, err
	}
	if info.IsDir() {
		rows, unparsed, err := ParseADR(src)
		return parsed{rows: rows, unparsed: unparsed, from: filepath.Base(src) + "/"}, err
	}
	b, err := regfile.ReadCapped(src, MaxKnowledgeFileBytes)
	if err != nil {
		return parsed{}, err
	}
	file := filepath.Base(src)
	if file == TeamPackFile || IsTeamPack(b) {
		rows, err := ParsePackFor(b, time.Now(), rid)
		return parsed{rows: rows}, err
	}
	sum := sha256.Sum256(b)
	rows, unparsed := ParseLedger(file, b)
	if len(rows) == 0 {
		if tt, ok := ParseTruthTable(file, b); ok {
			rows = tt
		} else {
			rows, unparsed = ParseDecisions(file, b)
		}
	}
	for i := range rows {
		rows[i].Source.Digest = hex.EncodeToString(sum[:])
	}
	return parsed{rows: rows, unparsed: unparsed, from: file}, nil
}

// fileName is the source's base name without its extension, lower case,
// any run of other characters one hyphen.
func fileName(src string) string {
	base := filepath.Base(src)
	if !isDir(src) {
		base = strings.TrimSuffix(base, filepath.Ext(base))
	}
	var b strings.Builder
	dash := false
	for _, c := range strings.ToLower(base) {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
			b.WriteRune(c)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimRight(b.String(), "-")
}

func isDir(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

// clauseCharset is the approved-text alphabet (slot.Approved).
const clauseCharset = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789 ,.;:()_/+='-"

// Clause is raw as a brief may carry it: bytes outside the approved-text
// alphabet become spaces, double quotes, backticks and non-ASCII bytes
// are dropped, a quote that is no apostrophe is dropped, spaces collapse,
// and the result is cut at a sentence or word boundary within 160 bytes;
// "" when the rules still refuse it (a banned word, a URL scheme, a
// secret-shaped word).
func Clause(raw string) string {
	c, err := clause(raw)
	if err != nil {
		return ""
	}
	return c
}

func clause(raw string) (string, error) {
	b := make([]byte, 0, len(raw))
	for i := 0; i < len(raw); i++ {
		switch c := raw[i]; {
		case strings.IndexByte(clauseCharset, c) >= 0:
			b = append(b, c)
		case c < 0x80 && c != '"' && c != '`':
			b = append(b, ' ')
		}
	}
	keep := make([]byte, 0, len(b))
	for i, c := range b {
		if c == '\'' && (i == 0 || i == len(b)-1 || !alnum(b[i-1]) || !alnum(b[i+1])) {
			continue
		}
		keep = append(keep, c)
	}
	s := cut(strings.Join(strings.Fields(string(keep)), " "), 160)
	if s == "" {
		return "", errors.New("no text")
	}
	return s, slot.Approved(s).Validate()
}

func alnum(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// cut is s within max bytes: at its last sentence end past 40 bytes, else
// its last clause end ("; ") past 40 bytes, else its last space, with
// trailing punctuation dropped, so a cut rule or failure reads whole.
func cut(s string, max int) string {
	if len(s) <= max {
		return s
	}
	if i := strings.LastIndex(s[:max], ". "); i >= 40 {
		return s[:i+1]
	}
	if i := strings.LastIndex(s[:max], "; "); i >= 40 {
		return s[:i]
	}
	if j := strings.LastIndexByte(s[:max], ' '); j > 0 {
		s = s[:j]
	} else {
		s = s[:max]
	}
	return strings.TrimRight(s, " ,;:-(")
}

// resolver is the index's files by relative path and by base name, its
// units by path, and its symbols by declaring file and short name
// ("internal/platform/read.go#Read"): the targets a row's words and a
// truth table's evidence can name.
type resolver struct {
	files map[string]graph.ID
	bases map[string][]graph.ID
	units map[string]graph.ID
	syms  map[string][]graph.ID
}

func newResolver(g *graph.Store, rev graph.Rev) *resolver {
	r := &resolver{files: map[string]graph.ID{}, bases: map[string][]graph.ID{}, units: map[string]graph.ID{}, syms: map[string][]graph.ID{}}
	for _, n := range g.Nodes(rev) {
		switch n.Kind {
		case "file":
			rel := strings.TrimPrefix(string(n.ID), "file:")
			r.files[rel] = n.ID
			r.bases[path.Base(rel)] = append(r.bases[path.Base(rel)], n.ID)
		case "unit":
			if _, p, ok := strings.Cut(strings.TrimPrefix(string(n.ID), "unit:"), ":"); ok {
				r.units[p] = n.ID
			}
		case "sym":
			for _, e := range g.In(n.ID, rev, graph.Declares) {
				key := strings.TrimPrefix(string(e.Src), "file:") + "#" + shortName(n.ID)
				r.syms[key] = append(r.syms[key], n.ID)
			}
		}
	}
	return r
}

// shortName is a symbol's own name: the last dotted segment of its id's
// last field (auth.sessions.is_expired is is_expired; Read is Read).
func shortName(id graph.ID) string {
	s := string(id)
	s = s[strings.LastIndexByte(s, ':')+1:]
	return s[strings.LastIndexByte(s, '.')+1:]
}

// resolveRefs is the global ids of evidence references, "file" or
// "file#symbol", that the index holds, sorted and unique, and the count
// it does not: a symbol reference applies to the symbol and to its file,
// so a reader keyed by either finds the row.
func (r *resolver) resolveRefs(refs []string, rid string) ([]string, int) {
	ids := map[graph.ID]bool{}
	missed := 0
	for _, ref := range refs {
		file, sym, hasSym := strings.Cut(ref, "#")
		found := false
		if id, ok := r.files[file]; ok {
			ids[id], found = true, true
		}
		for _, id := range r.syms[file+"#"+sym] {
			ids[id], found = true, true
		}
		if !found || hasSym && len(r.syms[file+"#"+sym]) == 0 {
			missed++
		}
	}
	out := make([]string, 0, len(ids))
	for id := range ids {
		out = append(out, string(graph.GlobalID(rid, id)))
	}
	sort.Strings(out)
	return out, missed
}

// union is a and b sorted and unique.
func union(a, b []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range append(append([]string{}, a...), b...) {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

// resolve is the global ids, sorted and unique, of the paths text names
// that the index holds: a file by its relative path, a unit by its path,
// or a file by a base name that only one file carries; and the count of
// distinct path-like words the index does not hold.
func (r *resolver) resolve(text, rid string) ([]string, int) {
	ids := map[graph.ID]bool{}
	dropped := map[string]bool{}
	for _, w := range strings.FieldsFunc(text, isDelim) {
		p, ok := pathWord(w)
		if !ok {
			continue
		}
		if id, ok := r.lookup(p); ok {
			ids[id] = true
		} else {
			dropped[p] = true
		}
	}
	out := make([]string, 0, len(ids))
	for id := range ids {
		out = append(out, string(graph.GlobalID(rid, id)))
	}
	sort.Strings(out)
	return out, len(dropped)
}

func (r *resolver) lookup(p string) (graph.ID, bool) {
	if id, ok := r.files[p]; ok {
		return id, true
	}
	if id, ok := r.units[p]; ok {
		return id, true
	}
	if ids := r.bases[p]; len(ids) == 1 && !strings.Contains(p, "/") {
		return ids[0], true
	}
	return "", false
}

func isDelim(c rune) bool { return unicode.IsSpace(c) || strings.ContainsRune(",;()[]{}<>\"'`|", c) }

// pathWord is w as a path: a :line suffix and trailing punctuation
// dropped, a leading ./ dropped; it holds a letter and either a slash or
// an extension of one to five letters.
func pathWord(w string) (string, bool) {
	w = strings.TrimRight(w, ".,;:")
	if i := strings.LastIndexByte(w, ':'); i > 0 && strings.Trim(w[i+1:], "0123456789-") == "" {
		w = w[:i]
	}
	w = strings.TrimPrefix(w, "./")
	letter := false
	for i := 0; i < len(w); i++ {
		if unicode.IsLetter(rune(w[i])) {
			letter = true
			break
		}
	}
	if !letter {
		return "", false
	}
	if strings.Contains(w, "/") {
		return w, true
	}
	ext := path.Ext(w)
	if len(ext) < 2 || len(ext) > 6 || strings.Trim(ext[1:], "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" {
		return "", false
	}
	return w, true
}
