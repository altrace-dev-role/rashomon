package learn

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/secretshape"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// What learning keeps beside the ledger's files, and its caps: LEARNING.md
// section 10 is the table, and the consent screen and the inventory name every
// row of it. DirLearn/<project>/ holds episodes.ndjson, effects.json,
// marks.json, requests/ and responses/; DirSources/<project>/ holds the
// review, ticket and wiki text a person places there, which the source
// readers will read and this package never writes.
const (
	FileEpisodes = "episodes.ndjson"
	FileEffects  = "effects.json"
	FileMarks    = "marks.json"
	DirRequests  = "requests"
	DirResponses = "responses"
	DirSources   = "sources"

	// The caps, in bytes. CapModelStep is the most requests/ holds in all, and
	// the same for responses/. EpisodeDiffMax is the most of a resolution's
	// diff an episode row keeps.
	//
	// CapLabels is no more than the prompt path hashes (StateMaxBytes): a label
	// file past that turned every approved lesson off, and with no lesson given
	// no label was written to bring it back (H-V4). A row that would pass it
	// trims the oldest rows (trimLabels) and is written.
	CapEpisodes    = 16 << 20
	CapLabels      = StateMaxBytes
	CapEffects     = 1 << 20
	CapMarks       = 256 << 10
	CapModelStep   = 4 << 20
	CapSources     = 64 << 20
	EpisodeDiffMax = 8 << 10

	// CapProjectLearn is the most one project's folder under learn/ holds in
	// all, and CapTotalLearn the most every project's does (HD10). Each file's
	// own cap still holds; a write takes the least room of the three
	// (learnRoom). sources/ is the person's and is counted in neither.
	CapProjectLearn = 16 << 20
	CapTotalLearn   = 64 << 20
)

// ErrOverCap is a write's refusal: the file (or the folder) would pass its
// cap. Nothing is written; the old bytes stand.
var ErrOverCap = errors.New("learn: the write would pass the file's cap; nothing was written")

// ErrNotKept is a write's refusal of a name learning does not keep.
var ErrNotKept = errors.New("learn: not a file learning keeps")

// keptCap is the cap of a file learning keeps by its name within a project's
// directory, and whether the name is one: appended is true for a file that
// grows by rows. folder is the model-step folder a name sits in, "" for none.
func keptCap(rel string) (limit int64, appended bool, folder string, ok bool) {
	dir, name := filepath.Split(rel)
	switch {
	case dir == "" && name == FileEpisodes:
		return CapEpisodes, true, "", true
	case dir == "" && name == FileLabels:
		return CapLabels, true, "", true
	case dir == "" && name == FileEffects:
		return CapEffects, false, "", true
	case dir == "" && name == FileMarks:
		return CapMarks, false, "", true
	case (dir == DirRequests+"/" || dir == DirResponses+"/") && strings.HasSuffix(name, ".json") && idForm(strings.TrimSuffix(name, ".json")):
		return CapModelStep, false, strings.TrimSuffix(dir, "/"), true
	}
	return 0, false, "", false
}

// OwnsDir reports whether a folder of this name, directly in a project's
// directory, is one this package writes into.
func OwnsDir(name string) bool { return name == DirRequests || name == DirResponses }

// OwnsModelStep reports whether a regular file of this name, in a project's
// requests/ or responses/, is one this package writes, its replacement in
// flight included.
func OwnsModelStep(name string) bool {
	if rest, ok := strings.CutPrefix(name, "."); ok {
		base, _, cut := strings.Cut(rest, ".json.tmp-")
		return cut && idForm(base)
	}
	return strings.HasSuffix(name, ".json") && idForm(strings.TrimSuffix(name, ".json"))
}

// projectLearnBytes is the size of the regular files kept for project, its
// requests/ and responses/ included.
func projectLearnBytes(root, project string) (int64, error) {
	return treeBytes(filepath.Join(root, DirLearn, project))
}

// totalLearnBytes is the size of the regular files kept under learn/, every
// project's.
func totalLearnBytes(root string) (int64, error) {
	return treeBytes(filepath.Join(root, DirLearn))
}

// treeBytes is the size of the regular files under dir. What is not there, or
// goes while it is walked (a replacement's temporary file), holds none.
func treeBytes(dir string) (int64, error) {
	var n int64
	err := filepath.WalkDir(dir, func(_ string, e fs.DirEntry, err error) error {
		if err == nil && e.Type().IsRegular() {
			var info fs.FileInfo
			if info, err = e.Info(); err == nil {
				n += info.Size()
			}
		}
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	})
	return n, err
}

// learnRoom is the most bytes the file at path, one of project's, may hold
// under CapProjectLearn and CapTotalLearn: what the other files leave. The
// file's own bytes are not counted against it, so a replacement is charged
// once. It is negative where the others alone are past a cap.
func learnRoom(root, project, path string) (int64, error) {
	inProject, err := projectLearnBytes(root, project)
	if err != nil {
		return 0, err
	}
	inAll, err := totalLearnBytes(root)
	if err != nil {
		return 0, err
	}
	room := min(CapProjectLearn-inProject, CapTotalLearn-inAll)
	if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() {
		room += info.Size()
	}
	return room, nil
}

// screen refuses content that is secret-shaped (the check every note runs,
// secretshape), by an error that never holds the value.
func screen(content []byte) error {
	if secretshape.Secretish(string(content)) {
		return fmt.Errorf("%w: the content is secret-shaped; nothing was written", slot.ErrSecretShaped)
	}
	return nil
}

// screenWords is screen for a row whose words its writer knows: each is
// checked by itself, and the error names none. A label row is checked so,
// and not as the line it is written as. A line of JSON has no space in it,
// so screen reads the whole row as one word, and a stamp in milliseconds
// beside the name of the next field scores as a random run: one row of
// learned-fact/1 in three and four of version 3 in five were refused for
// that alone, none for a word of its own. A label row holds ids, seqs, an
// arm and a sentence of this package's, and no word a person typed.
func screenWords(words ...string) error {
	for _, w := range words {
		if secretshape.Secretish(w) {
			return fmt.Errorf("%w: a word of the row is secret-shaped; nothing was written", slot.ErrSecretShaped)
		}
	}
	return nil
}

// screenValues is screen for a row that is one JSON value, which an episode
// row is: every string in it, a value at any depth and a field's name
// alike, is checked by itself (screenWords), so each word a person typed
// (a template, an added or a removed word, a directory) meets the check a
// note's words meet, and the punctuation between two values is no part of
// either. The line check read `"tigerlily"},"scope"` as one run and refused
// the row for it: of 1,520 real episode rows it refused 381 for no typed
// word of theirs (O1). No rule of the check needs two values at once: a
// secret-named key counts with the `=` or `:` after it, and in a line of
// JSON a quote stands between a name and its colon.
//
// One value is not read: the row's own id, where the row opens with it as
// the miner writes it (cutRowID). It is this package's digest, and a digest
// read alone is a random run by the check's own measure, so reading it
// would refuse every row. A number is digits, a sign, a point and an
// exponent, and is not read either. A row that is not one JSON value has
// no values to read and is checked as the line it is.
func screenValues(row []byte) error {
	dec := json.NewDecoder(bytes.NewReader(cutRowID(row)))
	var words []string
	for depth := 0; ; {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) && depth == 0 {
			break
		}
		if err != nil {
			return screen(row)
		}
		switch v := tok.(type) {
		case json.Delim:
			if v == '{' || v == '[' {
				depth++
			} else {
				depth--
			}
		case string:
			words = append(words, v)
		}
		if depth == 0 && dec.More() {
			return screen(row)
		}
	}
	return screenWords(words...)
}

// rowIDHead and rowIDLen are how an episode row opens (episodeRow's first
// field, newEpisodeRow's id): the name, and the hex of 16 bytes of a sha256.
const (
	rowIDHead = `{"id":"`
	rowIDLen  = 32
)

// cutRowID is row with its id emptied, where row opens with an id of the
// miner's form: rowIDHead, rowIDLen lower-case hex digits and the closing
// quote. Any other row is row itself, and an id of any other form, or one
// that is not the row's first field, is read as every value is.
func cutRowID(row []byte) []byte {
	rest, ok := bytes.CutPrefix(row, []byte(rowIDHead))
	if !ok || len(rest) <= rowIDLen || rest[rowIDLen] != '"' {
		return row
	}
	for _, c := range rest[:rowIDLen] {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return row
		}
	}
	return append([]byte(rowIDHead), rest[rowIDLen:]...)
}

// AppendRow appends one line to a file of a project's learning state that
// grows by rows (episodes.ndjson, labels.ndjson), the one way later writers of
// those files write them. The row is one line of text, checked for the shape
// of a secret before it is written, value by value where it is JSON
// (screenValues), and refused with ErrOverCap where the file would pass its
// cap or the learner one of its own (learnRoom); labels.ndjson then drops its
// oldest rows instead (trimLabels), and is refused only where the row alone
// does not fit. The file and its folder are made 0600 and 0700.
func AppendRow(root, project, name string, row []byte) error {
	_, err := appendRow(root, project, name, row, screenValues)
	return err
}

// appendRow is AppendRow with the row's secret check given: screenValues,
// which reads each value of the line, or the check of a writer that knows
// the row's words and reads each one (screenWords). Every row is checked by
// one of the two. trimmed is that the row was written by a trim of
// labels.ndjson, which dropped rows the caller may have read: a ledger that
// holds the file's tallies reads the file again (rereadLabels).
func appendRow(root, project, name string, row []byte, check func([]byte) error) (trimmed bool, err error) {
	if err := projectElement(project); err != nil {
		return false, err
	}
	limit, appended, _, ok := keptCap(name)
	if !ok || !appended {
		return false, fmt.Errorf("%w: %q is not a file that grows by rows", ErrNotKept, name)
	}
	if len(row) == 0 || strings.ContainsAny(string(row), "\r\n") {
		return false, fmt.Errorf("learn: a row is one line of text, not %d bytes with a line break or none", len(row))
	}
	if err := check(row); err != nil {
		return false, err
	}
	dir := filepath.Join(root, DirLearn, project)
	path := filepath.Join(dir, name)
	room, err := learnRoom(root, project, path)
	if err != nil {
		return false, err
	}
	if int64(len(row))+1 > room {
		return false, ErrOverCap // before the open, which would leave an empty file no save signed
	}
	limit = min(limit, room)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return false, err
	}
	f, err := regfile.OpenAppend(path)
	if err != nil {
		return false, err
	}
	info, err := f.Stat()
	if err == nil && info.Size()+int64(len(row))+1 > limit {
		err = ErrOverCap
	}
	if err == nil {
		err = writeRow(f, info.Size(), row)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if name == FileLabels && errors.Is(err, ErrOverCap) {
		_, err = trimLabelFile(path, row, int(min(labelsKept, limit)))
		return err == nil, err
	}
	return false, err
}

// rowTarget is what writeRow writes to, an *os.File but in a test.
type rowTarget interface {
	io.Writer
	Truncate(size int64) error
}

// writeRow writes row and its line break at the end of f, which holds size
// bytes. Where only a part is written the file is cut back to size: a part
// left there has no line break, so the next row would join it and both would
// be lost.
func writeRow(f rowTarget, size int64, row []byte) error {
	line := append(append(make([]byte, 0, len(row)+1), row...), '\n')
	n, err := f.Write(line)
	if err == nil && n < len(line) {
		err = io.ErrShortWrite
	}
	if err != nil && n > 0 {
		err = errors.Join(err, f.Truncate(size))
	}
	return err
}

// labelsKept is the most a trim leaves in labels.ndjson: a quarter under the
// cap, so the next rows are appends and not a trim each.
const labelsKept = CapLabels / 4 * 3

// labelsReadMax bounds the read of a label file to trim: four times the 16 MiB
// a build before CapLabels came down could write.
const labelsReadMax = 64 << 20

// trimLabelFile replaces the label file at path with what trimLabels keeps of
// it and then row, nil for none, in keep bytes, and returns how many rows
// went. keep is labelsKept, or the learner caps' room where that is less: all
// of that room, since a quarter given up there is one the project's episodes
// would take, and the labels would shrink at each trim. The caller holds the
// ledger's lock and signs the state after, as every append does.
func trimLabelFile(path string, row []byte, keep int) (dropped int, err error) {
	if len(row) >= keep {
		return 0, ErrOverCap
	}
	b, err := regfile.ReadCapped(path, labelsReadMax)
	if err != nil {
		return 0, err
	}
	b, dropped = trimLabels(b, keep-len(row)-1)
	if row != nil {
		b = append(append(b, row...), '\n')
	}
	return dropped, putWhole(path, b)
}

// trimLabels is the rows of labels.ndjson that fit in limit bytes, in file
// order, and how many lines it left out. What goes first is what no reader
// reads: a line that is no row, and a pair's version 3 row that a later one
// stands for (latestRow, Observations). Then the oldest rows go, but not the
// newest MinProven of a lesson: of its fires, which its tier is read from
// (tallies), and of its pairs, each counted apart. Those go, oldest first,
// only where nothing else is left.
func trimLabels(b []byte, limit int) (out []byte, dropped int) {
	type pair struct{ lesson, session string }
	type group struct {
		lesson string
		pairs  bool
	}
	var lines [][]byte
	var groups []group
	latest := map[pair]int{}
	ranks := map[pair]int{}
	size := 0
	drop := func(i int) {
		size -= len(lines[i]) + 1
		lines[i] = nil
		dropped++
	}
	for line := range bytes.SplitSeq(b, []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var r LabelV3
		if decode(line, &r) != nil || r.LessonID == "" {
			dropped++
			continue
		}
		at := len(lines)
		lines, groups = append(lines, line), append(groups, group{r.LessonID, r.V == 3})
		size += len(line) + 1
		if r.V != 3 {
			continue
		}
		p := pair{r.LessonID, r.SessionID}
		old, seen := latest[p]
		if seen && rank(r.Label) < ranks[p] {
			drop(at)
			continue
		}
		if seen {
			drop(old)
		}
		latest[p], ranks[p] = at, rank(r.Label)
	}
	newest := map[group]int{}
	held := make([]bool, len(lines))
	for i := len(lines) - 1; i >= 0; i-- {
		if lines[i] != nil {
			held[i] = newest[groups[i]] < MinProven
			newest[groups[i]]++
		}
	}
	for _, spare := range []bool{true, false} {
		for i := 0; i < len(lines) && size > limit; i++ {
			if lines[i] != nil && !(spare && held[i]) {
				drop(i)
			}
		}
	}
	out = make([]byte, 0, size)
	for _, line := range lines {
		if line != nil {
			out = append(append(out, line...), '\n')
		}
	}
	return out, dropped
}

// boundLabels trims a label file a build before this one let past CapLabels,
// and signs it. An append does the same (appendRow), but a file already past
// the cap gives no lesson, so no lesson fires and no append comes: the miner,
// which a person runs, is what brings such a ledger back.
func (l *Ledger) boundLabels() (dropped int, err error) {
	path := filepath.Join(l.dir, FileLabels)
	if info, err := os.Lstat(path); err != nil || info.Size() <= CapLabels {
		return 0, nil // no labels, or none to trim
	}
	release, err := l.lock()
	if err != nil {
		return 0, err
	}
	defer release()
	if err := l.current(); err != nil {
		return 0, err
	}
	if dropped, err = trimLabelFile(path, nil, labelsKept); err != nil {
		return 0, err
	}
	if err := l.rereadLabels(); err != nil {
		return dropped, err
	}
	return dropped, l.write()
}

// rereadLabels makes the ledger's tallies, label index and pair rows those of
// labels.ndjson as it is on disk, and retiers by them: the step after a trim,
// which drops rows the ledger read. The caller holds the lock. A tally kept in
// memory past a trim counts fires the file no longer holds, the save after it
// signs tiers read from that tally, and the next Open reads other ones from
// the file (HD6-6).
func (l *Ledger) rereadLabels() error {
	b, err := regfile.ReadCapped(filepath.Join(l.dir, FileLabels), CapLabels)
	if err != nil {
		return err
	}
	l.tallies, l.labels, l.rows = l.tallySince(b), indexLabels(b), v3Rows(b)
	l.retier()
	return nil
}

// putWhole replaces the file at path, whole or not at all, making its folder.
func putWhole(path string, content []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return store.ReplaceFile(path, content)
}

// ReplaceKept replaces a whole file of a project's learning state that is
// written in one piece (effects.json, marks.json, and a file in requests/ or
// responses/), whole or not at all, after the same secret check and under the
// file's cap; for a model-step file the cap is that of the folder, the other
// files in it counted. The learner caps hold too, the bytes of the file it
// replaces given back (learnRoom). rel is the name within the project's
// directory ("effects.json", "requests/<lesson>.json").
func ReplaceKept(root, project, rel string, content []byte) error {
	if err := projectElement(project); err != nil {
		return err
	}
	limit, appended, folder, ok := keptCap(rel)
	if !ok || appended {
		return fmt.Errorf("%w: %q is not a file written whole", ErrNotKept, rel)
	}
	if err := screen(content); err != nil {
		return err
	}
	path := filepath.Join(root, DirLearn, project, filepath.FromSlash(rel))
	total := int64(len(content))
	if folder != "" {
		held, err := folderBytes(filepath.Dir(path), filepath.Base(path))
		if err != nil {
			return err
		}
		total += held
	}
	if total > limit {
		return ErrOverCap
	}
	room, err := learnRoom(root, project, path)
	if err != nil {
		return err
	}
	if int64(len(content)) > room {
		return ErrOverCap
	}
	return putWhole(path, content)
}

// folderBytes is the size of the regular files in dir but the one named
// except; a folder that is not there holds none.
func folderBytes(dir, except string) (int64, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	var n int64
	for _, e := range entries {
		if e.Name() == except || !e.Type().IsRegular() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return 0, err
		}
		n += info.Size()
	}
	return n, nil
}
