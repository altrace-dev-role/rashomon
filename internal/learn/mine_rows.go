package learn

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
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
// a lesson's text of. The id is of the template as it was read, so one episode
// has one id whatever the lists mask. The resolution is no part of the id
// either: the episode is the same one before its fix and after (supersedes).
func newEpisodeRow(session string, e episode.Episode) episodeRow {
	r := episodeRow{Session: session, Key: e.Key, Template: hideCommand(e.Template, e.Words)}
	if !e.At.IsZero() {
		r.AtUnix = e.At.Unix()
	}
	if e.Resolution != nil {
		r.Added, r.Removed = e.Resolution.Added, e.Resolution.Removed
		r.Delta = ClassifyEpisode(e, "")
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
	// A rerun that passed with nothing changed resolved nothing to state.
	typed := r.Delta != nil && r.Delta.Kind != episode.DeltaTransient
	if len(r.Added) > 0 || len(r.Removed) > 0 || typed {
		e.Resolution = &episode.Resolution{Added: r.Added, Removed: r.Removed, Delta: r.Delta}
	}
	return e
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
func (r episodeRow) supersedes(old episodeRow) bool {
	return r.ID == old.ID && r.resolved() && !old.resolved()
}

// keep appends the new rows to episodes.ndjson. fit is false when the file
// reached its cap: the transcript keeps its old mark and no later one is read.
//
// A row whose id is kept is known and dropped, but for one that supersedes the
// row kept: it is appended under the same id, and takes the first's place in
// m.rows now and in every later read (readEpisodeRows). Dropped as a duplicate,
// the episode would stay unresolved for good, and no lesson states a fix its
// episodes do not hold. The file only ever grows by rows (AppendRow).
func (m *miner) keep(fresh []episodeRow) (fit bool, err error) {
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

// readEpisodeRows reads episodes.ndjson; a line that is not a row is skipped.
// A row written again under its id with the resolution the first lacked
// (supersedes) stands where the first did, so an episode is read once and as
// it ended.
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
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		var r episodeRow
		if decode(sc.Bytes(), &r) != nil || r.ID == "" {
			continue
		}
		if i, seen := at[r.ID]; seen && r.supersedes(rows[i]) {
			rows[i] = r
			continue
		}
		at[r.ID] = len(rows)
		rows = append(rows, r)
	}
	return rows, sc.Err()
}
