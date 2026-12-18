package learn

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/episode"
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
	// this package imports no adapter. It is required.
	Read func(r io.Reader, fn func(trace.Step)) (skipped int, err error)
}

// ErrNoReader is Mine's refusal of options with no Read.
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

func newEpisodeRow(session string, e episode.Episode) episodeRow {
	r := episodeRow{Session: session, Key: e.Key, Template: e.Template}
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
	var res MineResult
	if l.readOnly {
		return res, ErrReadOnly
	}
	if o.Read == nil {
		return res, ErrNoReader
	}
	now := o.Now
	if now == nil {
		now = time.Now
	}
	began := now()
	marksPath := filepath.Join(l.root, DirLearn, l.project, FileMarks)
	oldMarks, oldBytes := readMarks(marksPath)
	rows, err := readEpisodeRows(filepath.Join(l.root, DirLearn, l.project, FileEpisodes))
	if err != nil {
		return res, err
	}
	kept := make(map[string]struct{}, len(rows))
	for _, r := range rows {
		kept[r.ID] = struct{}{}
	}
	res.Files = len(sources)
	base := episode.Baseline{}
	var next []mark
	spent := false
	started := false
	for _, src := range sources {
		old, had := oldMarks[src.Path]
		if o.Budget > 0 && started && now().Sub(began) >= o.Budget {
			res.Deferred++
			if had {
				next = append(next, old)
			}
			continue
		}
		if spent {
			if had {
				next = append(next, old)
			}
			continue
		}
		f, err := os.Open(src.Path)
		if err != nil {
			res.Unread++
			continue
		}
		info, err := f.Stat()
		if err != nil || !info.Mode().IsRegular() {
			f.Close() //nolint:errcheck // read-only
			res.Unread++
			continue
		}
		size, mtime := info.Size(), info.ModTime().Unix()
		start := int64(0)
		switch {
		case !had:
		case size < old.Size || mtime < old.MTimeUnix || old.Offset > size:
			res.Restarted++
		default:
			start = old.Offset
		}
		cur := mark{Path: src.Path, Size: size, MTimeUnix: mtime, Offset: start}
		if start >= size {
			f.Close() //nolint:errcheck // read-only
			res.Unchanged++
			cur.Offset = size
			next = append(next, cur)
			continue
		}
		var steps []trace.Step
		if start > 0 {
			// A mistake may begin before the mark and be fixed after it: the
			// steps of the lines just before it come first, and only episodes
			// that reach past them are kept (fileRows).
			steps = lookbackSteps(f, start, o.Read)
		}
		pre := len(steps)
		buf := make([]byte, mineChunk)
		cut := false
		for start < size {
			if o.Budget > 0 && started && now().Sub(began) >= o.Budget {
				cut = true
				break
			}
			started = true
			n := int64(len(buf))
			if size-start < n {
				n = size - start
			}
			got, err := f.ReadAt(buf[:n], start)
			if err != nil && !errors.Is(err, io.EOF) {
				break
			}
			chunk := buf[:got]
			if i := bytes.LastIndexByte(chunk, '\n'); i >= 0 {
				chunk = chunk[:i+1]
			} else if start+int64(got) >= size {
				break // a last line still being written
			}
			skipped, _ := o.Read(bytes.NewReader(chunk), func(s trace.Step) { steps = append(steps, s) })
			res.Skipped += skipped
			start += int64(len(chunk))
		}
		f.Close() //nolint:errcheck // read-only
		if cut {
			res.Deferred++
		}
		res.Read++
		cur.Offset = start
		fresh := fileRows(src, steps, pre, base)
		fit := true
		for _, r := range fresh {
			if _, dup := kept[r.ID]; dup {
				res.Known++
				continue
			}
			b, err := json.Marshal(r)
			if err != nil {
				return res, err
			}
			err = AppendRow(l.root, l.project, FileEpisodes, b)
			switch {
			case errors.Is(err, slot.ErrSecretShaped):
				res.Refused++
				continue
			case errors.Is(err, ErrOverCap):
				res.OverCap, spent, fit = true, true, false
			case err != nil:
				return res, err
			}
			if !fit {
				break
			}
			kept[r.ID] = struct{}{}
			rows = append(rows, r)
			res.Episodes++
		}
		if fit {
			next = append(next, cur)
		} else if had {
			next = append(next, old)
		}
	}
	var err2 error
	if res.Unmarked, err2 = writeMarks(l, next, oldBytes); err2 != nil {
		return res, err2
	}
	return res, propose(l, rows, &res, now())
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
	b, err := os.ReadFile(path)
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

// writeMarks keeps exactly the marks of the sources this run was given, in
// path order, and writes nothing when they are the bytes already there. A
// mark whose path is secret-shaped (a name with a long run of letters and
// digits) is not kept, as nothing kept may be: that transcript is read from
// its beginning each run, which costs time and no episode, and is counted.
func writeMarks(l *Ledger, marks []mark, old []byte) (dropped int, err error) {
	sort.Slice(marks, func(i, j int) bool { return marks[i].Path < marks[j].Path })
	kept := []mark{}
	for _, m := range marks {
		if b, err := json.MarshalIndent(m, " ", " "); err != nil || secretshape.Secretish(string(b)) {
			dropped++
			continue
		}
		kept = append(kept, m)
	}
	// One member to a line: the screen reads a line at a time, so the marks
	// pass together if they pass one by one.
	b, err := json.MarshalIndent(marksFile{Schema: marksSchema, Marks: kept}, "", " ")
	if err != nil {
		return dropped, err
	}
	b = append(b, '\n')
	if bytes.Equal(b, old) {
		return dropped, nil
	}
	err = ReplaceKept(l.root, l.project, FileMarks, b)
	if errors.Is(err, slot.ErrSecretShaped) {
		// Marks that pass one by one can still read as a secret together: keep
		// none, which only costs the next run its reading again.
		b, _ = json.Marshal(marksFile{Schema: marksSchema, Marks: []mark{}})
		return dropped + len(kept), ReplaceKept(l.root, l.project, FileMarks, append(b, '\n'))
	}
	return dropped, err
}

// readEpisodeRows reads episodes.ndjson; a line that is not a row is skipped.
func readEpisodeRows(path string) ([]episodeRow, error) {
	f, err := os.Open(path)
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
	for _, r := range rows {
		s := byID[r.Session]
		if s == nil {
			s = &ReplaySession{ID: r.Session}
			byID[r.Session] = s
			order = append(order, r.Session)
		}
		e := r.episode()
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

// lessonID names a mined lesson by what its key says and five letters of the
// key's digest: letters, because a lesson id is checked for the shape of a
// secret and a run of hex digits fails that check.
func lessonID(k episode.Key, sum []byte) string {
	words := strings.FieldsFunc(strings.ToLower(k.Act.Program+" "+k.Act.Verb), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	})
	if len(words) == 0 {
		words = []string{string(k.Kind)}
	}
	name := strings.Join(words, "-")
	if len(name) > 40 {
		name = name[:40]
	}
	letters := make([]byte, 5)
	for i := range letters {
		letters[i] = 'a' + sum[i]%26
	}
	return "mined-" + name + "-" + string(letters)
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
