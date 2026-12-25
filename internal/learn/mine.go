package learn

import (
	"bufio"
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// The miner (docs/autosteer/LEARNING.md, section 5.1): the episodes the
// detectors find in transcripts already on the disk, kept in the project's
// episodes.ndjson, and the keys among them that pass the candidate gate,
// added to the ledger at proposed. A person approves one at a terminal, as
// for any other lesson; nothing here reaches an agent.
//
// Each transcript is read from the byte it was read to last time (a mark in
// marks.json: path, size, modification time and offset), up to the last
// complete line, and only until the budget is spent: the rest is left for
// the next run. A file that shrank, or whose modification time went back, was
// rewritten, and is read again from its beginning; that is the only case of
// starting over. Transcripts are only read.

// MineSource is one transcript to mine. Sources are given oldest first, so
// each session's fingerprints are taken against the passing outputs of the
// ones before it.
type MineSource struct {
	Path string
	// Session is the id the episodes carry when the transcript's own lines
	// name none.
	Session string
	// Root is the checkout the session is of, as the session spells it: what
	// the paths of its episodes, and so their keys, are relative to. A session
	// can begin below its checkout, and a run that goes on from a mark sees
	// only the directory it is in by then, so "", which is the first directory
	// the steps read record, gives one mistake a key for each.
	Root string
	// Read is the reader of the agent whose transcript this is, for a run over
	// more than one agent's; nil is MineOptions.Read. It is given the file in
	// parts, from the mark on, so it says of a step what the part itself does
	// not: a session a file names on its first line alone is Read's to supply.
	Read func(r io.Reader, fn func(trace.Step)) (skipped int, err error)
}

// MineOptions is what a run was asked for.
type MineOptions struct {
	// Budget is the longest a run spends reading transcripts, checked before
	// each chunk but never inside a line: 0 is no limit. A run always reads
	// one chunk, and the rest of a line longer than it, so every run makes
	// progress.
	Budget time.Duration
	// Now is the clock; nil is time.Now. A test sets it.
	Now func() time.Time
	// Read turns the bytes of whole transcript lines into steps with their
	// content, calling fn for each and returning how many records were too
	// long to read: the agent adapter's reader, which the command supplies so
	// this package imports no adapter. It is required unless every source
	// brings its own. A transcript is one call, up to the budget's end; the
	// lines before its mark are a call of their own first.
	Read func(r io.Reader, fn func(trace.Step)) (skipped int, err error)
	// Pushback says whether a line the person typed turns the agent back
	// (episode.Options); nil is episode.DefaultPushback.
	Pushback func(text string) bool
	// Mode is the delivery mode proposed lessons get: ModePreventive
	// (default) or ModeCorrective.
	Mode string
}

// ErrNoReader is Mine's refusal of a run that has a source with no reader, or
// no reader at all.
var ErrNoReader = errors.New("learn: the miner needs a transcript reader")

// MineResult is what a run did.
type MineResult struct {
	// Files counts the sources; Read those read from a new byte, Unchanged
	// those with nothing new, Restarted those read again from their
	// beginning, Deferred those the budget left unread or partly read, and
	// Unread those that could not be opened.
	Files, Read, Unchanged, Restarted, Deferred, Unread int
	// Episodes counts the new episodes kept and Known those already kept;
	// Refused counts episodes not kept for being secret-shaped. Resolved
	// counts those kept by an earlier run with no resolution whose row now
	// holds the one a later part of the transcript showed.
	Episodes, Known, Refused, Resolved int
	// RefusedDeltas counts the new episodes kept whose resolution was typed
	// as a refusal: they are kept and make no lesson.
	RefusedDeltas int
	// Skipped counts records too long to read; Unmarked the transcripts
	// whose mark was not kept (writeMarks).
	Skipped, Unmarked int
	// Forgotten counts the transcripts whose mark did not fit marks.json, the
	// oldest ones; LabelsCut the old label rows dropped to bring labels.ndjson
	// back under its cap (boundLabels).
	Forgotten, LabelsCut int
	// OverCap is true when episodes.ndjson or marks.json reached its cap or
	// the learner's: the files that did not fit keep their old marks and are
	// read again.
	OverCap bool
	// Candidates pass the gate over every episode kept; Proposed were added
	// to the ledger, Present were there already, and Barred were refused for
	// being secret-shaped.
	Candidates, Proposed, Present, Barred int
	// ModeKept counts the Present ones that hold another mode than the run
	// was asked for (MineOptions.Mode): each keeps its own, and the run says
	// so. A run asked for no mode counts none.
	ModeKept int
}

// mark is how far one transcript was read. The time is in whole seconds: a
// 13-digit number beside another reads as a card number to secretshape.
type mark struct {
	Path      string `json:"path"`
	Size      int64  `json:"size"`
	MTimeUnix int64  `json:"mtime_unix"`
	Offset    int64  `json:"offset"`
}

type marksFile struct {
	Schema string `json:"schema"`
	Marks  []mark `json:"marks"`
}

const marksSchema = "rashomon.learn.marks/1"

// Mine reads what the sources hold past their marks, keeps the episodes found,
// moves the marks, and adds to l, at proposed, each lesson the episodes kept
// make a candidate of; it saves l when it added any. The ledger must be one
// opened for writing.
func Mine(l *Ledger, sources []MineSource, o MineOptions) (MineResult, error) {
	var m miner
	if l.readOnly {
		return m.res, ErrReadOnly
	}
	bare := func(s MineSource) bool { return s.Read == nil }
	if o.Read == nil && (len(sources) == 0 || slices.ContainsFunc(sources, bare)) {
		return m.res, ErrNoReader
	}
	m.l, m.o, m.now = l, o, o.Now
	if m.now == nil {
		m.now = time.Now
	}
	if m.o.Pushback == nil {
		m.o.Pushback = episode.DefaultPushback
	}
	m.began = m.now()
	var err error
	if m.res.LabelsCut, err = l.boundLabels(); err != nil {
		return m.res, err
	}
	oldMarks, oldBytes := readMarks(filepath.Join(l.root, DirLearn, l.project, FileMarks))
	if err := m.load(); err != nil {
		return m.res, err
	}
	m.res.Files = len(sources)
	seen := make(map[string]struct{}, len(sources))
	for _, src := range sources {
		seen[src.Path] = struct{}{}
	}
	for _, pass := range forgottenLast(sources, oldMarks) {
		m.base = episode.Baseline{}
		for _, src := range pass {
			old, had := oldMarks[src.Path]
			if err := m.source(src, old, had); err != nil {
				return m.res, err
			}
		}
	}
	// A transcript this run was not given, another agent's or one outside its
	// window, keeps its mark: a later run given it goes on from there.
	for path, k := range oldMarks {
		if _, given := seen[path]; !given {
			m.next = append(m.next, k)
		}
	}
	if m.res.Unmarked, m.res.Forgotten, err = writeMarks(l, m.next, oldBytes); err != nil && !errors.Is(err, ErrOverCap) {
		return m.res, err
	}
	// No room for the marks under the learner caps: the old ones stand, what
	// was read is read again and known by its ids, and the run still proposes.
	m.res.OverCap = m.res.OverCap || err != nil
	return m.res, propose(l, m.rows, &m.res, m.now(), m.o.Mode)
}

// forgottenLast is sources in two passes, each in the order given: those with
// a mark or written no earlier than the oldest mark among them, then the rest,
// whose marks did not fit (writeMarks). Read first, as the oldest are, those
// would spend the budget of every run before it reached a new transcript. The
// mark of a transcript not in sources, another agent's, says nothing of which
// of these were forgotten and is not counted.
func forgottenLast(sources []MineSource, marks map[string]mark) [2][]MineSource {
	oldest := int64(math.MaxInt64)
	for _, src := range sources {
		if k, had := marks[src.Path]; had {
			oldest = min(oldest, k.MTimeUnix)
		}
	}
	var passes [2][]MineSource
	for _, src := range sources {
		at := 0
		if _, had := marks[src.Path]; !had && oldest < math.MaxInt64 {
			if info, err := os.Stat(src.Path); err == nil && info.ModTime().Unix() < oldest {
				at = 1
			}
		}
		passes[at] = append(passes[at], src)
	}
	return passes
}

// miner is one run's state.
type miner struct {
	l     *Ledger
	o     MineOptions
	now   func() time.Time
	began time.Time
	res   MineResult
	// rows are the episodes kept, and kept where each one's id is in them;
	// size is episodes.ndjson's as this run read it or last left it (keep).
	kept map[string]int
	rows []episodeRow
	size int64
	base episode.Baseline
	// next are the marks to write. spent is set when the episode file is
	// full, started once a chunk has been read.
	next           []mark
	spent, started bool
}

// overBudget reports the budget spent after the run's first chunk.
func (m *miner) overBudget() bool {
	return m.o.Budget > 0 && m.started && m.now().Sub(m.began) >= m.o.Budget
}

// source mines one transcript, whose mark from the last run is old if had.
func (m *miner) source(src MineSource, old mark, had bool) error {
	late := m.overBudget()
	if late {
		m.res.Deferred++
	}
	if late || m.spent {
		if had {
			m.next = append(m.next, old)
		}
		return nil
	}
	f, err := regfile.Open(src.Path)
	if err != nil {
		m.res.Unread++
		return nil
	}
	defer f.Close() //nolint:errcheck // read-only
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		m.res.Unread++
		return nil
	}
	size := info.Size()
	cur := mark{Path: src.Path, Size: size, MTimeUnix: info.ModTime().Unix()}
	switch {
	case !had:
	case size < old.Size || cur.MTimeUnix < old.MTimeUnix || old.Offset > size:
		m.res.Restarted++
	default:
		cur.Offset = old.Offset
	}
	if cur.Offset >= size {
		m.res.Unchanged++
		cur.Offset = size
		m.next = append(m.next, cur)
		return nil
	}
	if src.Read == nil {
		src.Read = m.o.Read
	}
	steps, pre := m.readTail(f, &cur, src.Read)
	fit, err := m.keep(fileRows(src, steps, pre, episode.Options{Root: src.Root, Baseline: m.base, Pushback: m.o.Pushback}))
	if err != nil {
		return err
	}
	switch {
	case fit:
		m.next = append(m.next, cur)
	case had:
		m.next = append(m.next, old)
	}
	return nil
}

// fileRows is the rows of the episodes found in one transcript's new steps.
//
// The first pre steps are look-back, read before the mark: an episode that
// ends inside them and has no resolution was found, and kept, by the run
// that read them. One that has a resolution may have got it from the new
// steps, so it is offered again; its id says whether it is already kept, and
// the row kept says whether it holds that resolution yet (miner.keep).
//
// Every episode found is counted under its row's id, the look-back's too, so
// that the second of two that come to one id is told from the first (nthID).
func fileRows(src MineSource, steps []trace.Step, pre int, o episode.Options) []episodeRow {
	if len(steps) == pre {
		return nil
	}
	var out []episodeRow
	found := map[string]int{}
	for _, e := range episode.Detect(steps, o) {
		session := e.Session
		if session == "" {
			session = src.Session
		}
		r := newEpisodeRow(session, e)
		found[r.ID]++
		r.ID = nthID(r.ID, found[r.ID])
		if e.To < pre && e.Resolution == nil {
			continue
		}
		out = append(out, r)
	}
	o.Baseline.Learn(steps, o.Root)
	return out
}

// propose adds to the ledger, at proposed, a lesson for each key the episodes
// kept make a candidate of. A lesson's id is a digest of its key, so a key
// proposed before is Present, whatever tier it has reached since: the lesson
// under the id has to hold the key (minedID). A lesson that is Present keeps
// the mode it was proposed with: the mode a run asks for (modeOpt) is that of
// the lessons it adds, and where it is not the mode of one there already the
// run counts it (ModeKept) and Write says so. Counted as present and no more,
// a run with --mode read as if it had set the mode of every lesson it named
// (HD6-7).
func propose(l *Ledger, rows []episodeRow, res *MineResult, now time.Time, modeOpt string) error {
	mode := cmp.Or(modeOpt, ModePreventive)
	shared := sharedTemplates(rows)
	cands := rowCandidates(rows, shared)
	res.Candidates = len(cands)
	for _, c := range cands {
		key, err := json.Marshal(c.Key)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(key)
		id, present := l.minedID(c.Key, sum[:])
		if present {
			res.Present++
			if modeOpt != "" && l.otherMode(id, c.Key, mode) {
				res.ModeKept++
			}
			continue
		}
		// The template is a line a tool printed, so a text made of one is tainted.
		in, err := json.Marshal(lessonsFile{Schema: l.file.Schema, Lessons: []Lesson{{ID: id, Text: c.Text, Key: &c.Key, Mode: mode, Delta: c.Delta,
			Tainted: shared[c.Key] != ""}}})
		if err != nil {
			return err
		}
		added, _, err := l.Import(bytes.NewReader(in), now, "")
		switch {
		case errors.Is(err, slot.ErrSecretShaped):
			res.Barred++
		case err != nil:
			return err
		case added == 1:
			res.Proposed++
		default:
			res.Present++
		}
	}
	if res.Proposed == 0 {
		return nil
	}
	return l.Save()
}

// otherMode reports that the lesson under id holds key k and is delivered in
// another mode than mode. An id held by a lesson of another key (minedID's
// last case) says nothing of this key's mode.
func (l *Ledger) otherMode(id string, k episode.Key, mode string) bool {
	i := l.index(id)
	if i < 0 {
		return false
	}
	held := l.file.Lessons[i].Key
	return held != nil && *held == k && l.file.Lessons[i].Mode != mode
}

// Write prints what a run did, each line within 80 columns.
func (r MineResult) Write(w io.Writer) error {
	bw := bufio.NewWriter(w)
	fmt.Fprintf(bw, "%d transcripts: %d read, %d with nothing new, %d unreadable\n",
		r.Files, r.Read, r.Unchanged, r.Unread)
	if r.Restarted > 0 {
		fmt.Fprintf(bw, "%d were rewritten and read again from the start\n", r.Restarted)
	}
	if r.Deferred > 0 {
		fmt.Fprintf(bw, "%d not read to the end: the budget was spent; the next run goes on\n", r.Deferred)
	}
	fmt.Fprintf(bw, "%d new episodes kept, %d already kept\n", r.Episodes, r.Known)
	if r.Resolved > 0 {
		fmt.Fprintf(bw, "%d kept before were resolved since; their rows now hold the fix\n", r.Resolved)
	}
	if r.RefusedDeltas > 0 {
		fmt.Fprintf(bw, "%d of the new ones were resolved by a change no lesson may carry\n", r.RefusedDeltas)
	}
	if r.Refused > 0 {
		fmt.Fprintf(bw, "%d episodes not kept: their text is secret-shaped\n", r.Refused)
	}
	if r.Skipped > 0 {
		fmt.Fprintf(bw, "%d records were too long to read and are not counted\n", r.Skipped)
	}
	if r.Unmarked > 0 {
		fmt.Fprintf(bw, "%d transcripts have a name that looks like a secret and are\nread from the start each run\n", r.Unmarked)
	}
	if r.Forgotten > 0 {
		fmt.Fprintf(bw, "%d older transcripts do not fit the list of what was read and are\nread from the start each run\n", r.Forgotten)
	}
	if r.LabelsCut > 0 {
		fmt.Fprintf(bw, "%d old label rows dropped: the label file had passed its cap\n", r.LabelsCut)
	}
	if r.OverCap {
		fmt.Fprintln(bw, "the learning files are at a size cap; `rashomon purge` makes room")
	}
	fmt.Fprintf(bw, "%d candidates pass the gate: %d new lessons at proposed, %d there already\n",
		r.Candidates, r.Proposed, r.Present)
	if r.ModeKept > 0 {
		fmt.Fprintf(bw, "%d of those there already keep another mode than --mode asked: the\nmode is set when a lesson is proposed and is not changed after\n", r.ModeKept)
	}
	if r.Barred > 0 {
		fmt.Fprintf(bw, "%d candidates not proposed: their text is secret-shaped\n", r.Barred)
	}
	if r.Proposed > 0 {
		fmt.Fprintln(bw, "`rashomon learn` lists them; `rashomon learn approve ID` approves one")
	}
	return bw.Flush()
}
