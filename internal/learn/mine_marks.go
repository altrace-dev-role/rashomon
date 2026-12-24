package learn

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"slices"
	"sort"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/secretshape"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// The marks file, marks.json: how far the miner read each transcript (mine.go).

// marksCap bounds the marks file a run reads back.
const marksCap = 4 << 20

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
