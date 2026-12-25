package learn

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/secretshape"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// Team-history sources (LEARNING.md section 3.2). A program of the person's
// own, outside the binary, writes each source as files under
// DirSources/<project>/<source>/ and this package reads them: it makes no
// network connection, runs no program and writes nothing under DirSources.
// The git source is read from an export of git log, never from .git.
//
// The neutral record is one JSON file per record. Its limits keep a reader
// bounded: SourceFileMax a file, SourceTextMax of text, and CapSources
// (64 MiB) and SourceMaxRecords in all.
const (
	SourceFileMax = 64 << 10
	SourceTextMax = 16 << 10
	// SourceMaxRecords is the most records one read keeps.
	SourceMaxRecords = 10_000

	sourceMaxPaths = 64
	sourceMaxLinks = 32
	sourceMaxField = 512
	// revertWindow is how long after a commit a reverting commit still
	// makes it a history_revert.
	revertWindow = 7 * 24 * time.Hour
)

// ErrSourceRecord is a source file's refusal. Its text never holds a value
// of the record.
var ErrSourceRecord = errors.New("learn: not a source record")

// SourceRecord is one record of a team-history source.
type SourceRecord struct {
	V          int      `json:"v"`
	Source     string   `json:"source"`
	ID         string   `json:"id"`
	At         string   `json:"at"`
	Paths      []string `json:"paths,omitempty"`
	Commit     string   `json:"commit,omitempty"`
	Text       string   `json:"text,omitempty"`
	Links      []string `json:"links,omitempty"`
	AuthorRole string   `json:"author_role,omitempty"`
	// Time is At, parsed.
	Time time.Time `json:"-"`
}

func sourceKind(s string) bool {
	switch s {
	case "git", "review", "ticket", "wiki":
		return true
	}
	return false
}

func refuse(why string) error { return fmt.Errorf("%w: %s", ErrSourceRecord, why) }

// plainField reports whether s is short, not empty when need is set, and
// holds no control character, those above ASCII included: U+009B opens a
// terminal's escape as ESC and '[' do.
func plainField(s string, need bool) bool {
	if len(s) > sourceMaxField || need && s == "" {
		return false
	}
	return !strings.ContainsFunc(s, unicode.IsControl)
}

func hexSHA(s string) bool {
	if len(s) < 7 || len(s) > 64 {
		return false
	}
	return strings.Trim(s, "0123456789abcdef") == ""
}

// ParseSourceRecord reads one source file. It refuses a record of another
// version or source, with no id or time, a path that is absolute or climbs
// out of the repository, a commit that is not hex, a field over its limit,
// and any record whose words have the shape of a secret (screenedWords).
func ParseSourceRecord(b []byte) (SourceRecord, error) {
	var r SourceRecord
	if len(b) > SourceFileMax {
		return r, refuse("the file is over its limit")
	}
	if err := decode(b, &r); err != nil {
		return SourceRecord{}, refuse("the file is not one record of JSON")
	}
	t, err := time.Parse(time.RFC3339, r.At)
	switch {
	case r.V != 1:
		return SourceRecord{}, refuse("version")
	case !sourceKind(r.Source):
		return SourceRecord{}, refuse("source")
	case !plainField(r.ID, true):
		return SourceRecord{}, refuse("id")
	case err != nil:
		return SourceRecord{}, refuse("at")
	case r.Commit != "" && !hexSHA(r.Commit):
		return SourceRecord{}, refuse("commit")
	case len(r.Text) > SourceTextMax || !utf8.ValidString(r.Text):
		return SourceRecord{}, refuse("text")
	case len(r.Paths) > sourceMaxPaths || len(r.Links) > sourceMaxLinks || !plainField(r.AuthorRole, false):
		return SourceRecord{}, refuse("list or role")
	}
	for _, p := range r.Paths {
		if !plainField(p, true) || path.IsAbs(p) || path.Clean(p) != p || p == ".." || strings.HasPrefix(p, "../") {
			return SourceRecord{}, refuse("path")
		}
	}
	for _, l := range r.Links {
		if !plainField(l, true) {
			return SourceRecord{}, refuse("link")
		}
	}
	if secretshape.Secretish(screenedWords(r)) {
		return SourceRecord{}, refuse("the record is secret-shaped")
	}
	r.Time = t
	return r, nil
}

// screenedWords is the record's words as the secret screen reads them. A full
// commit id has the shape of a key, and git writes one in every revert's
// message, so each is cut short or left out where it can only be a commit: a
// git record's whole id; a ticket's id past the "@" its exporter joins the
// record's own commit on with; a link that is one and nothing else; and one
// directly after a word that names a commit (knowledge.CutCommitSHAs). Any
// other run of that length is read as it is, for some keys are 40 bare hex
// digits: one after a ticket's "@" that is not the record's commit among them.
func screenedWords(r SourceRecord) string {
	id := r.ID
	switch {
	case r.Source == "git" && knowledge.IsFullSHA(id):
		id = id[:7]
	case r.Source == "ticket" && knowledge.IsFullSHA(r.Commit):
		id = strings.TrimSuffix(id, "@"+r.Commit)
	}
	words := slices.Concat(r.Paths, []string{id, r.Text})
	for _, l := range r.Links {
		if !knowledge.IsFullSHA(l) {
			words = append(words, l)
		}
	}
	return knowledge.CutCommitSHAs(strings.Join(words, "\n"))
}

// SourceSet is what ReadSources found.
type SourceSet struct {
	Records []SourceRecord
	// Skipped counts files left out: not a record, in the wrong folder, a
	// link, or over the file limit.
	Skipped int
	// OverCap is set when reading stopped because the files passed CapSources
	// or the records SourceMaxRecords.
	OverCap bool
}

// sourceBudget reports whether a file of size more bytes keeps the total of
// the files read within CapSources.
func sourceBudget(used, size int64) bool { return used+size <= CapSources }

// ReadSources reads project's records under root: DirSources/<project>/
// <source>/ at any depth, in path order, one regular file at a time under the
// limits. A missing folder is no records. A link is never followed, the
// project's own folder included, and counts as a file left out.
func ReadSources(root, project string) (SourceSet, error) {
	return readSources(root, project, SourceMaxRecords)
}

func readSources(root, project string, maxRecords int) (SourceSet, error) {
	var set SourceSet
	if err := projectElement(project); err != nil {
		return set, err
	}
	base := filepath.Join(root, DirSources, project)
	var used int64
	err := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == base && errors.Is(err, fs.ErrNotExist) {
				return filepath.SkipAll
			}
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 {
			set.Skipped++
			return nil
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".json") {
			return nil
		}
		rel, _ := filepath.Rel(base, p)
		folder, _, nested := strings.Cut(filepath.ToSlash(rel), "/")
		if !d.Type().IsRegular() || !nested || !sourceKind(folder) {
			set.Skipped++
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Size() > SourceFileMax {
			set.Skipped++
			return nil
		}
		if len(set.Records) >= maxRecords || !sourceBudget(used, info.Size()) {
			set.OverCap = true
			return filepath.SkipAll
		}
		used += info.Size()
		b, err := readBounded(p)
		if err != nil {
			return err
		}
		r, err := ParseSourceRecord(b)
		if err != nil || r.Source != folder {
			set.Skipped++
			return nil
		}
		set.Records = append(set.Records, r)
		return nil
	})
	return set, err
}

func readBounded(p string) ([]byte, error) {
	f, err := regfile.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, SourceFileMax+1))
}

// SourceEpisode is one occurrence a source gives: its record, when, and the
// key that makes two of them the same mistake.
type SourceEpisode struct {
	Source string
	ID     string
	At     time.Time
	Key    episode.Key
	Paths  []string
}

// SourceEpisodes are the episodes of section 3.2's table, in time order:
// git gives a history_revert for a commit that a later commit within 7 days
// names in git's own "This reverts commit" trailer; review a review_finding
// for each comment by a reviewer on paths, keyed by the fingerprint of its
// words; ticket an incident for each that names paths or a commit. A wiki
// page gives none. A git commit that a later commit touches the same lines
// of again is not read: the record carries no lines.
func SourceEpisodes(recs []SourceRecord) []SourceEpisode {
	return NewSourceIndex(recs).Episodes()
}

// Episodes is SourceEpisodes of the records indexed.
func (x *SourceIndex) Episodes() []SourceEpisode {
	var out []SourceEpisode
	for i, r := range x.recs {
		switch r.Source {
		case "git":
			if e, ok := x.revertEpisode(r); ok {
				out = append(out, e)
			}
		case "review":
			if e, ok := x.findings[i]; ok {
				out = append(out, e)
			}
		case "ticket":
			if len(r.Paths) > 0 || r.Commit != "" {
				out = append(out, SourceEpisode{Source: r.Source, ID: r.ID, At: r.Time, Paths: r.Paths,
					Key: episode.Key{V: episode.KeyVersion, Kind: episode.Incident, Scope: episode.ScopeOf(r.Paths)}})
			}
		}
	}
	slices.SortStableFunc(out, func(a, b SourceEpisode) int {
		if c := a.At.Compare(b.At); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

func findingEpisode(r SourceRecord) (SourceEpisode, bool) {
	if r.AuthorRole != "reviewer" || len(r.Paths) == 0 || r.Text == "" {
		return SourceEpisode{}, false
	}
	fp, _ := episode.Fingerprint(episode.ActSig{}, &trace.ResultStep{Output: r.Text}, nil)
	if fp == "" {
		return SourceEpisode{}, false
	}
	return SourceEpisode{Source: r.Source, ID: r.ID, At: r.Time, Paths: r.Paths, Key: episode.Key{
		V: episode.KeyVersion, Kind: episode.ReviewFinding, Scope: episode.ScopeOf(r.Paths),
		FP: fp, FPV: episode.FingerprintVersion}}, true
}

// revertedCommit is the commit a message's "This reverts commit <sha>" line
// names, "" for none.
func revertedCommit(text string) string {
	for _, l := range strings.Split(text, "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(l), "This reverts commit "); ok {
			sha, _, _ := strings.Cut(strings.TrimSpace(rest), " ")
			if sha = strings.TrimRight(sha, ".,;"); hexSHA(sha) {
				return sha
			}
		}
	}
	return ""
}

// sameCommit: two hex names of one commit, either a prefix of the other.
func sameCommit(a, b string) bool {
	return hexSHA(a) && hexSHA(b) && (strings.HasPrefix(a, b) || strings.HasPrefix(b, a))
}

func (x *SourceIndex) revertEpisode(rev SourceRecord) (SourceEpisode, bool) {
	sha := revertedCommit(rev.Text)
	if sha == "" {
		return SourceEpisode{}, false
	}
	for _, i := range x.onCommit(sha) {
		g := x.recs[i]
		if g.Source != "git" || g.ID == rev.ID || sameCommit(g.Commit, rev.Commit) {
			continue
		}
		if d := rev.Time.Sub(g.Time); d < 0 || d > revertWindow {
			continue
		}
		paths := g.Paths
		if len(paths) == 0 {
			paths = rev.Paths
		}
		return SourceEpisode{Source: "git", ID: g.ID, At: rev.Time, Paths: paths,
			Key: episode.Key{V: episode.KeyVersion, Kind: episode.HistoryRevert, Scope: episode.ScopeOf(paths)}}, true
	}
	return SourceEpisode{}, false
}

// SourceKnowledge is a decision or a convention a wiki page states.
type SourceKnowledge struct {
	ID        string
	Kind      string
	Text      string
	AppliesTo []string
}

// SourceKnowledgeRows are the knowledge rows of the wiki records: a page
// whose first line opens with "Decision:" or "Convention:" (any case) gives
// one, its text that line's rest and its applies_to the paths the page names.
// The line is read without its control characters (printable), since a
// terminal prints the text. No other record gives one.
func SourceKnowledgeRows(recs []SourceRecord) []SourceKnowledge {
	var out []SourceKnowledge
	for _, r := range recs {
		if r.Source != "wiki" {
			continue
		}
		first, _, _ := strings.Cut(r.Text, "\n")
		first = printable(first)
		for _, kind := range []string{"decision", "convention"} {
			if len(first) > len(kind) && strings.EqualFold(first[:len(kind)+1], kind+":") {
				if txt := strings.TrimSpace(first[len(kind)+1:]); txt != "" && len(txt) <= sourceMaxField {
					out = append(out, SourceKnowledge{ID: r.ID, Kind: kind, Text: txt, AppliesTo: r.Paths})
				}
			}
		}
	}
	return out
}

// printable is s without its control characters, a tab a space.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t':
			return ' '
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, s)
}

// Recurrence is a source_recurrence test's answer.
type Recurrence uint8

const (
	// RecurrenceUnknown: the test cannot be scored yet, or for this key at
	// all (no review file has arrived for the pull request, or the key is
	// not a review finding this build can compare).
	RecurrenceUnknown Recurrence = iota
	// RecurrenceAbsent: the pull request's review is there and does not
	// raise the key again.
	RecurrenceAbsent
	// RecurrencePresent: the review raises the key again.
	RecurrencePresent
)

// prOf is the pull request a review record belongs to: its id up to "#".
func prOf(id string) string {
	pr, _, _ := strings.Cut(id, "#")
	return pr
}

// SourceRecurrence is the source_recurrence test (LEARNING.md section 3.3):
// whether k, a review finding, shows up in a source on the pull request the
// treated session's commits went into. A pull request is one a review
// comment on one of the commits belongs to, or one a git record of one of
// the commits links as "pr:<id>". The key recurs when a review comment on
// that pull request is a finding of the same fingerprint with a path in
// k's scope. With no such pull request, or no review comment on it yet, the
// answer is RecurrenceUnknown. It reads every record for the one question; a
// caller with many asks a SourceIndex (Recurrence), which answers the same.
func SourceRecurrence(k episode.Key, commits []string, recs []SourceRecord) Recurrence {
	if !comparableKey(k) || len(commits) == 0 {
		return RecurrenceUnknown
	}
	onCommits := func(c string) bool {
		return slices.ContainsFunc(commits, func(s string) bool { return sameCommit(c, s) })
	}
	prs := map[string]bool{}
	for _, r := range recs {
		switch {
		case r.Source == "review" && onCommits(r.Commit):
			prs[prOf(r.ID)] = true
		case r.Source == "git" && onCommits(r.Commit):
			for _, l := range r.Links {
				if pr, ok := strings.CutPrefix(l, "pr:"); ok {
					prs[pr] = true
				}
			}
		}
	}
	seen := false
	for _, r := range recs {
		if r.Source != "review" || !prs[prOf(r.ID)] {
			continue
		}
		seen = true
		if e, ok := findingEpisode(r); ok && raises(e, k) {
			return RecurrencePresent
		}
	}
	if !seen {
		return RecurrenceUnknown
	}
	return RecurrenceAbsent
}

// comparableKey reports whether k is a review finding this build can compare.
func comparableKey(k episode.Key) bool {
	return k.Kind == episode.ReviewFinding && k.FP != "" && k.FPV == episode.FingerprintVersion
}

// raises: the finding e is of k's words, on a path in k's scope.
func raises(e SourceEpisode, k episode.Key) bool {
	return e.Key.FP == k.FP && inScope(e.Paths, k.Scope)
}

// inScope: some path lies under s.Dir and has extension s.Ext, an empty part
// matching any.
func inScope(paths []string, s episode.Scope) bool {
	return slices.ContainsFunc(paths, func(p string) bool {
		under := s.Dir == "" || p == s.Dir || strings.HasPrefix(p, s.Dir+"/")
		return under && (s.Ext == "" || path.Ext(p) == s.Ext)
	})
}
