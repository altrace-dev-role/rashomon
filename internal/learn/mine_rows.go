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
	"strconv"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// The rows of episodes.ndjson: what the miner keeps of each episode, how it
// knows one it has kept, and how a row kept while its mistake was still open
// comes to hold the fix a later run read.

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
	// Delta is what resolved the episode, typed (ClassifyEpisode): absent on a
	// row kept before it was, and no part of ID.
	Delta *episode.Delta `json:"delta,omitempty"`
}

// newEpisodeRow is the row kept for e. The template is kept with what e's
// command typed masked in it (hideCommand): the command's words are in memory
// only while the transcript is read, and a row is all a later run has to make
// a lesson's text of. The words a passing run changed are kept as they may
// print too, and no more of them than EpisodeDiffMax (keptDiff). The id is of
// the template as it was read, so one episode has one id whatever the lists
// mask. The resolution is no part of the id either: the episode is the same
// one before its fix and after (supersedes).
func newEpisodeRow(session string, e episode.Episode) episodeRow {
	r := episodeRow{Session: session, Key: e.Key, Template: hideCommand(e.Template, e.Words)}
	if !e.At.IsZero() {
		r.AtUnix = e.At.Unix()
	}
	if e.Resolution != nil {
		r.Added, r.Removed = keptDiff(e.Resolution.Added, e.Resolution.Removed)
		r.Delta = ClassifyEpisode(e, "")
	}
	key, _ := json.Marshal(e.Key)
	sum := sha256.Sum256([]byte(session + "\x00" + fmt.Sprint(r.AtUnix) + "\x00" + string(key) + "\x00" + e.Template))
	r.ID = hex.EncodeToString(sum[:16])
	return r
}

// keptDiff is the words a passing run added and removed as a row keeps them:
// as they may print (maskAdded), so a word a person typed into the command
// that passed is in no file, and at most EpisodeDiffMax bytes of them in all,
// the added ones first. Every reader of a row prints these words through the
// same mask, which changes nothing it has already masked; kept as typed, the
// row itself was the one place that held them. A word past the cap is left
// out whole with every word after it: half a word states another fix.
func keptDiff(added, removed []string) ([]string, []string) {
	room := EpisodeDiffMax
	fit := func(words []string) []string {
		words = maskAdded(words)
		for i, w := range words {
			if room -= len(w) + 1; room < 0 {
				words = words[:i]
				break
			}
		}
		if len(words) == 0 {
			return nil
		}
		return words
	}
	return fit(added), fit(removed)
}

// nthID is the id of the nth episode that one read of a transcript found
// under id, counted from 1: the first keeps id, so every row kept before this
// was written is known by the id it has, and each one after it has an id of
// its own. Two episodes of one key in one second of one session, with one
// template, come to one digest (a transcript with no stamps gives every
// episode second 0), and the second was passed over as known and never
// counted. The count is of the episodes in the order the transcript holds
// them, which a later read of the same lines gives again.
func nthID(id string, n int) string {
	if n < 2 {
		return id
	}
	sum := sha256.Sum256([]byte(id + "\x00" + strconv.Itoa(n)))
	return hex.EncodeToString(sum[:16])
}

func (r episodeRow) episode() episode.Episode {
	e := episode.Episode{Key: r.Key, Session: r.Session, Template: r.Template}
	if r.AtUnix != 0 {
		e.At = time.Unix(r.AtUnix, 0).UTC()
	}
	// A rerun that passed with nothing changed resolved nothing to state.
	typed := r.Delta != nil && r.Delta.Kind != episode.DeltaTransient
	if len(r.Added) > 0 || len(r.Removed) > 0 || typed {
		e.Resolution = &episode.Resolution{Added: r.Added, Removed: r.Removed, Delta: r.Delta}
	}
	return e
}

// rowCandidates is the candidates the rows kept make (Replay): each session's
// episodes as its rows hold them, with the template their key may print
// (sharedTemplates).
func rowCandidates(rows []episodeRow, shared map[episode.Key]string) []Proposal {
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
	return Replay(sessions).Candidates
}

// resolved is whether the row holds what resolved its episode: the words the
// passing run changed, or the resolution's type.
func (r episodeRow) resolved() bool {
	return len(r.Added) > 0 || len(r.Removed) > 0 || r.Delta != nil
}

// supersedes is whether r is old's episode seen again with the resolution old
// was kept without: the transcript ended, or the run's budget did, between
// the failure and its fix, and a later run read the fix (fileRows). Such a
// row is no duplicate. A row that adds nothing to the one kept is.
//
// The id alone does not make it the same episode: an id is a field of a line
// in a file, and a line that carries another row's id with another session,
// time, key or template would otherwise take that row's place and put its own
// resolution on it. What the id is a digest of has to be the same too.
func (r episodeRow) supersedes(old episodeRow) bool {
	same := r.ID == old.ID && r.Session == old.Session && r.AtUnix == old.AtUnix && r.Key == old.Key && r.Template == old.Template
	return same && r.resolved() && !old.resolved()
}

// episodeLineMax is the longest line of episodes.ndjson that is read as a row.
// A longer one is no row of this miner's (keep writes none), and is read past.
const episodeLineMax = 1 << 20

// episodesFile is where the rows are kept and how many bytes are there now, 0
// for no file.
func (m *miner) episodesFile() (path string, size int64) {
	path = filepath.Join(m.l.root, DirLearn, m.l.project, FileEpisodes)
	if info, err := os.Lstat(path); err == nil {
		size = info.Size()
	}
	return path, size
}

// load reads the rows kept. The file's size is taken before the read, so a
// row another run appends between the two shows as a change the next time
// the size is asked (keep).
func (m *miner) load() error {
	path, size := m.episodesFile()
	rows, err := readEpisodeRows(path)
	if err != nil {
		return err
	}
	m.rows, m.kept, m.size = rows, make(map[string]int, len(rows)), size
	for i, r := range rows {
		m.kept[r.ID] = i
	}
	return nil
}

// keep appends the new rows to episodes.ndjson. fit is false when the file
// reached its cap: the transcript keeps its old mark and no later one is read.
//
// A row whose id is kept is known and dropped, but for one that supersedes the
// row kept: it is appended under the same id, and takes the first's place in
// m.rows now and in every later read (readEpisodeRows). Dropped as a duplicate,
// the episode would stay unresolved for good, and no lesson states a fix its
// episodes do not hold. The file only ever grows by rows (AppendRow).
//
// The rows are appended under the ledger's lock, held from the read that
// says which ids are kept to the last append: two runs at two terminals each
// read the file before either wrote, and each then kept the episodes the
// other had. Under the lock a file that is not the size this run left it at
// is read again first (load), so the lock is held for the appends alone and
// never while a transcript is read.
func (m *miner) keep(fresh []episodeRow) (fit bool, err error) {
	if len(fresh) == 0 {
		return true, nil
	}
	release, err := m.l.lock()
	if err != nil {
		return false, err
	}
	defer release()
	if _, size := m.episodesFile(); size != m.size {
		if err := m.load(); err != nil {
			return false, err
		}
	}
	for _, r := range fresh {
		at, dup := m.kept[r.ID]
		late := dup && r.supersedes(m.rows[at])
		if dup && !late {
			m.res.Known++
			continue
		}
		b, err := json.Marshal(r)
		if err != nil {
			return false, err
		}
		if len(b) > episodeLineMax {
			m.res.Skipped++ // no later run would read it back
			continue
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
		m.size += int64(len(b)) + 1
		if late {
			m.rows[at] = r
			m.res.Resolved++
			continue
		}
		m.kept[r.ID] = len(m.rows)
		m.rows = append(m.rows, r)
		m.res.Episodes++
		if r.Delta != nil && r.Delta.Refusal != "" {
			m.res.RefusedDeltas++
		}
	}
	return true, nil
}

// readEpisodeRows reads episodes.ndjson; a line that is not a row is skipped,
// and so is one past episodeLineMax, which ended the read with an error and
// with it every later run of the miner and of Propose. A row written again
// under its id with the resolution the first lacked (supersedes) stands where
// the first did, so an episode is read once and as it ended. Any other row
// under an id already read is the same episode a second time and is left out:
// counted again, one mistake was two toward the gate a candidate passes.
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
	at := map[string]int{}
	err = eachRowLine(f, episodeLineMax, func(line []byte) {
		var r episodeRow
		if decode(line, &r) != nil || r.ID == "" {
			return
		}
		i, seen := at[r.ID]
		switch {
		case !seen:
			at[r.ID] = len(rows)
			rows = append(rows, r)
		case r.supersedes(rows[i]):
			rows[i] = r
		}
	})
	return rows, err
}

// eachRowLine calls fn with each line of r that is at most limit bytes long,
// without its line break; a longer line is read to its end and given to no
// one. line is fn's only until it returns.
func eachRowLine(r io.Reader, limit int, fn func(line []byte)) error {
	br := bufio.NewReaderSize(r, 64<<10)
	var line []byte
	long := false
	for {
		part, err := br.ReadSlice('\n')
		if long = long || len(line)+len(part) > limit+1; !long {
			line = append(line, part...)
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue // the line goes on
		}
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		if row := bytes.TrimRight(line, "\r\n"); !long && len(row) > 0 {
			fn(row)
		}
		line, long = line[:0], false
		if err != nil {
			return nil
		}
	}
}
