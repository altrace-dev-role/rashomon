package learn

import (
	"bufio"
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/secretshape"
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

// mineChunk is the most of a transcript read at once.
const mineChunk = 4 << 20

// MineSource is one transcript to mine. Sources are given oldest first, so
// each session's fingerprints are taken against the passing outputs of the
// ones before it.
type MineSource struct {
	Path string
	// Session is the id the episodes carry when the transcript's own lines
	// name none.
	Session string
	// Read is the reader of the agent whose transcript this is, for a run over
	// more than one agent's; nil is MineOptions.Read. It is given the file in
	// parts, from the mark on, so it says of a step what the part itself does
	// not: a session a file names on its first line alone is Read's to supply.
	Read func(r io.Reader, fn func(trace.Step)) (skipped int, err error)
}

// MineOptions is what a run was asked for.
type MineOptions struct {
	// Budget is the longest a run spends reading transcripts, checked before
	// each chunk: 0 is no limit. A run always reads one chunk, so every run
	// makes progress.
	Budget time.Duration
	// Now is the clock; nil is time.Now. A test sets it.
	Now func() time.Time
	// Read turns the bytes of whole transcript lines into steps with their
	// content, calling fn for each and returning how many records were too
	// long to read: the agent adapter's reader, which the command supplies so
	// this package imports no adapter. It is required unless every source
	// brings its own.
	Read func(r io.Reader, fn func(trace.Step)) (skipped int, err error)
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
	// Refused counts episodes not kept for being secret-shaped.
	Episodes, Known, Refused int
	// Skipped counts records too long to read; Unmarked the transcripts
	// whose mark was not kept (writeMarks).
	Skipped, Unmarked int
	// Forgotten counts the transcripts whose mark did not fit marks.json, the
	// oldest ones; LabelsCut the old label rows dropped to bring labels.ndjson
	// back under its cap (boundLabels).
	Forgotten, LabelsCut int
	// OverCap is true when episodes.ndjson reached its cap: the files that
	// did not fit keep their old marks and are read again.
	OverCap bool
	// Candidates pass the gate over every episode kept; Proposed were added
	// to the ledger, Present were there already, and Barred were refused for
	// being secret-shaped.
	Candidates, Proposed, Present, Barred int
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

// episodeRow is one line of episodes.ndjson. ID is a digest of what the row
// holds, so a transcript read again does not keep an episode twice.
type episodeRow struct {
	ID       string      `json:"id"`
	Session  string      `json:"session"`
	AtUnix   int64       `json:"at_unix,omitempty"`
	Key      episode.Key `json:"key"`
	Template string      `json:"template,omitempty"`
	Added    []string    `json:"added,omitempty"`
	Removed  []string    `json:"removed,omitempty"`
}

// newEpisodeRow is the row kept for e. The template is kept with what e's
// command typed masked in it (hideCommand): the command's words are in memory
// only while the transcript is read, and a row is all a later run has to make
// a lesson's text of. The id is of the template as it was read, so one episode
// has one id whatever the lists mask.
func newEpisodeRow(session string, e episode.Episode) episodeRow {
	r := episodeRow{Session: session, Key: e.Key, Template: hideCommand(e.Template, e.Words)}
	if !e.At.IsZero() {
		r.AtUnix = e.At.Unix()
	}
	if e.Resolution != nil {
		r.Added, r.Removed = e.Resolution.Added, e.Resolution.Removed
	}
	key, _ := json.Marshal(e.Key)
	sum := sha256.Sum256([]byte(session + "\x00" + fmt.Sprint(r.AtUnix) + "\x00" + string(key) + "\x00" + e.Template))
	r.ID = hex.EncodeToString(sum[:16])
	return r
}

func (r episodeRow) episode() episode.Episode {
	e := episode.Episode{Key: r.Key, Session: r.Session, Template: r.Template}
	if r.AtUnix != 0 {
		e.At = time.Unix(r.AtUnix, 0).UTC()
	}
	if len(r.Added) > 0 || len(r.Removed) > 0 {
		e.Resolution = &episode.Resolution{Added: r.Added, Removed: r.Removed}
	}
	return e
}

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
	m.began = m.now()
	var err error
	if m.res.LabelsCut, err = l.boundLabels(); err != nil {
		return m.res, err
	}
	oldMarks, oldBytes := readMarks(filepath.Join(l.root, DirLearn, l.project, FileMarks))
	rows, err := readEpisodeRows(filepath.Join(l.root, DirLearn, l.project, FileEpisodes))
	if err != nil {
		return m.res, err
	}
	m.rows, m.kept = rows, make(map[string]struct{}, len(rows))
	for _, r := range rows {
		m.kept[r.ID] = struct{}{}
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
	if m.res.Unmarked, m.res.Forgotten, err = writeMarks(l, m.next, oldBytes); err != nil {
		return m.res, err
	}
	return m.res, propose(l, m.rows, &m.res, m.now())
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
	// kept holds the ids of the episodes kept, rows the rows themselves.
	kept map[string]struct{}
	rows []episodeRow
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
	fit, err := m.keep(fileRows(src, steps, pre, m.base))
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

// readTail reads the steps of the complete lines of f past cur.Offset, in
// chunks and only while the budget lasts, and moves cur.Offset to the byte it
// reached. The first pre steps are the look-back before the mark: a mistake
// may begin before it and be fixed after it, and only episodes that reach
// past the look-back are kept (fileRows).
func (m *miner) readTail(f *os.File, cur *mark, read func(io.Reader, func(trace.Step)) (int, error)) (steps []trace.Step, pre int) {
	if cur.Offset > 0 {
		steps = lookbackSteps(f, cur.Offset, read)
	}
	pre = len(steps)
	buf := make([]byte, mineChunk)
	for cur.Offset < cur.Size {
		if m.overBudget() {
			m.res.Deferred++
			break
		}
		m.started = true
		n := min(int64(len(buf)), cur.Size-cur.Offset)
		got, err := f.ReadAt(buf[:n], cur.Offset)
		if err != nil && !errors.Is(err, io.EOF) {
			break
		}
		chunk := buf[:got]
		if i := bytes.LastIndexByte(chunk, '\n'); i >= 0 {
			chunk = chunk[:i+1]
		} else if cur.Offset+int64(got) >= cur.Size {
			break // a last line still being written
		}
		skipped, _ := read(bytes.NewReader(chunk), func(s trace.Step) { steps = append(steps, s) })
		m.res.Skipped += skipped
		cur.Offset += int64(len(chunk))
	}
	m.res.Read++
	return steps, pre
}

// keep appends the new rows to episodes.ndjson. fit is false when the file
// reached its cap: the transcript keeps its old mark and no later one is read.
func (m *miner) keep(fresh []episodeRow) (fit bool, err error) {
	for _, r := range fresh {
		if _, dup := m.kept[r.ID]; dup {
			m.res.Known++
			continue
		}
		b, err := json.Marshal(r)
		if err != nil {
			return false, err
		}
		err = AppendRow(m.l.root, m.l.project, FileEpisodes, b)
		switch {
		case errors.Is(err, slot.ErrSecretShaped):
			m.res.Refused++
			continue
		case errors.Is(err, ErrOverCap):
			m.res.OverCap, m.spent = true, true
			return false, nil
		case err != nil:
			return false, err
		}
		m.kept[r.ID] = struct{}{}
		m.rows = append(m.rows, r)
		m.res.Episodes++
	}
	return true, nil
}

// fileRows is the rows of the episodes found in one transcript's new steps.
//
// The first pre steps are look-back, read before the mark: an episode that
// ends inside them and has no resolution was found, and kept, by the run
// that read them. One that has a resolution may have got it from the new
// steps, so it is offered again; its id says whether it is already kept.
func fileRows(src MineSource, steps []trace.Step, pre int, base episode.Baseline) []episodeRow {
	if len(steps) == pre {
		return nil
	}
	var out []episodeRow
	for _, e := range episode.Detect(steps, episode.Options{Baseline: base}) {
		if e.To < pre && e.Resolution == nil {
			continue
		}
		session := e.Session
		if session == "" {
			session = src.Session
		}
		out = append(out, newEpisodeRow(session, e))
	}
	base.Learn(steps, "")
	return out
}

// The look-back before a mark: at most this many complete lines, and at most
// mineLookbackBytes of them.
const (
	mineLookbackLines = 200
	mineLookbackBytes = 256 << 10
)

// lookbackSteps reads the steps of the complete lines just before offset (a
// line boundary), cut at a newline: up to mineLookbackLines lines within
// mineLookbackBytes, whichever is smaller. A file that cannot be read gives
// none.
func lookbackSteps(f *os.File, offset int64, read func(io.Reader, func(trace.Step)) (int, error)) []trace.Step {
	from := max(offset-mineLookbackBytes, 0)
	buf := make([]byte, offset-from)
	if n, err := f.ReadAt(buf, from); err != nil && !errors.Is(err, io.EOF) || int64(n) != offset-from {
		return nil
	}
	if from > 0 {
		i := bytes.IndexByte(buf, '\n')
		if i < 0 {
			return nil
		}
		buf = buf[i+1:]
	}
	// Keep the last mineLookbackLines lines.
	cut := len(buf)
	for n := 0; n < mineLookbackLines && cut > 0; n++ {
		i := bytes.LastIndexByte(buf[:cut-1], '\n')
		if i < 0 {
			cut = 0
			break
		}
		cut = i + 1
	}
	var steps []trace.Step
	read(bytes.NewReader(buf[cut:]), func(s trace.Step) { steps = append(steps, s) }) //nolint:errcheck // a bad line is skipped
	return steps
}

// readMarks reads marks.json: a file that is not there, or not marks, holds
// none, and every transcript is then read from its beginning (the rows it
// gives are known by their ids). The bytes are returned to see a change.
func readMarks(path string) (map[string]mark, []byte) {
	b, err := regfile.ReadCapped(path, marksCap)
	if err != nil {
		return nil, nil
	}
	var f marksFile
	if decode(b, &f) != nil {
		return nil, b
	}
	m := make(map[string]mark, len(f.Marks))
	for _, k := range f.Marks {
		m[k.Path] = k
	}
	return m, b
}

// writeMarks keeps the marks it is given, those of this run's sources and those
// kept before of transcripts the run was not given (Mine), in path order, and
// writes nothing when they are the bytes already there. A mark whose path is
// secret-shaped (a name with a long run of letters and digits) is not kept, as
// nothing kept may be: that transcript is read from its beginning each run,
// which costs time and no episode, and is counted.
//
// Marks past the file's cap are not kept either, the oldest transcripts'
// first: a refusal here ended every run before it proposed a lesson (H-V4).
// forgotten counts them; such a transcript is read again from its beginning,
// and its episodes are known by their ids.
func writeMarks(l *Ledger, marks []mark, old []byte) (dropped, forgotten int, err error) {
	sort.Slice(marks, func(i, j int) bool { return marks[i].Path < marks[j].Path })
	kept := []mark{}
	for _, m := range marks {
		if b, err := json.MarshalIndent(m, " ", " "); err != nil || secretshape.Secretish(string(b)) {
			dropped++
			continue
		}
		kept = append(kept, m)
	}
	fit, b, err := fitMarks(kept)
	if err != nil {
		return dropped, 0, err
	}
	forgotten = len(kept) - fit
	if bytes.Equal(b, old) {
		return dropped, forgotten, nil
	}
	err = ReplaceKept(l.root, l.project, FileMarks, b)
	if errors.Is(err, slot.ErrSecretShaped) {
		// Marks that pass one by one can still read as a secret together: keep
		// none, which only costs the next run its reading again.
		b, _ = json.Marshal(marksFile{Schema: marksSchema, Marks: []mark{}})
		return dropped + fit, forgotten, ReplaceKept(l.root, l.project, FileMarks, append(b, '\n'))
	}
	return dropped, forgotten, err
}

// fitMarks is marks.json holding as many of marks as fit CapMarks, the most
// recently written transcripts' first, in path order, and how many that is.
func fitMarks(marks []mark) (fit int, b []byte, err error) {
	encode := func(ms []mark) ([]byte, error) {
		// One member to a line: the screen reads a line at a time, so the marks
		// pass together if they pass one by one.
		b, err := json.MarshalIndent(marksFile{Schema: marksSchema, Marks: ms}, "", " ")
		return append(b, '\n'), err
	}
	if b, err = encode(marks); err != nil || len(b) <= CapMarks {
		return len(marks), b, err
	}
	newest := slices.Clone(marks)
	slices.SortStableFunc(newest, func(a, b mark) int { return cmp.Compare(b.MTimeUnix, a.MTimeUnix) })
	fit = sort.Search(len(newest), func(n int) bool {
		b, err := encode(newest[:n+1])
		return err != nil || len(b) > CapMarks
	})
	newest = newest[:fit]
	slices.SortFunc(newest, func(a, b mark) int { return cmp.Compare(a.Path, b.Path) })
	b, err = encode(newest)
	return fit, b, err
}

// readEpisodeRows reads episodes.ndjson; a line that is not a row is skipped.
func readEpisodeRows(path string) ([]episodeRow, error) {
	f, err := regfile.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // read-only
	var rows []episodeRow
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		var r episodeRow
		if decode(sc.Bytes(), &r) == nil && r.ID != "" {
			rows = append(rows, r)
		}
	}
	return rows, sc.Err()
}

// propose adds to the ledger, at proposed, a lesson for each key the episodes
// kept make a candidate of. A lesson's id is a digest of its key, so a key
// proposed before is Present, whatever tier it has reached since.
func propose(l *Ledger, rows []episodeRow, res *MineResult, now time.Time) error {
	byID := map[string]*ReplaySession{}
	var order []string
	shared := sharedTemplates(rows)
	for _, r := range rows {
		s := byID[r.Session]
		if s == nil {
			s = &ReplaySession{ID: r.Session}
			byID[r.Session] = s
			order = append(order, r.Session)
		}
		e := r.episode()
		e.Template = shared[r.Key]
		if !e.At.IsZero() && (s.Start.IsZero() || e.At.Before(s.Start)) {
			s.Start = e.At
		}
		s.Episodes = append(s.Episodes, e)
	}
	sessions := make([]ReplaySession, 0, len(order))
	for _, id := range order {
		sessions = append(sessions, *byID[id])
	}
	cands := Replay(sessions).Candidates
	res.Candidates = len(cands)
	for _, c := range cands {
		key, err := json.Marshal(c.Key)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(key)
		in, err := json.Marshal(lessonsFile{Schema: l.file.Schema, Lessons: []Lesson{{ID: lessonID(c.Key, sum[:]), Text: c.Text, Key: &c.Key, Mode: ModePreventive}}})
		if err != nil {
			return err
		}
		added, _, err := l.Import(bytes.NewReader(in), now)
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
		fmt.Fprintln(bw, "the episode file is full; `rashomon purge` makes room")
	}
	fmt.Fprintf(bw, "%d candidates pass the gate: %d new lessons at proposed, %d there already\n",
		r.Candidates, r.Proposed, r.Present)
	if r.Barred > 0 {
		fmt.Fprintf(bw, "%d candidates not proposed: their text is secret-shaped\n", r.Barred)
	}
	if r.Proposed > 0 {
		fmt.Fprintln(bw, "`rashomon learn` lists them; `rashomon learn approve ID` approves one")
	}
	return bw.Flush()
}

// marksCap bounds the marks file a run reads back.
const marksCap = 4 << 20
