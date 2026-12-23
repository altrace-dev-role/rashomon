package learn

import (
	"errors"
	"fmt"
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
	CapEpisodes    = 16 << 20
	CapLabels      = 16 << 20
	CapEffects     = 1 << 20
	CapMarks       = 256 << 10
	CapModelStep   = 4 << 20
	CapSources     = 64 << 20
	EpisodeDiffMax = 8 << 10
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

// AppendRow appends one line to a file of a project's learning state that
// grows by rows (episodes.ndjson, labels.ndjson), the one way later writers of
// those files write them. The row is one line of text, checked for the shape
// of a secret before it is written, and refused with ErrOverCap where the file
// would pass its cap. The file and its folder are made 0600 and 0700.
func AppendRow(root, project, name string, row []byte) error {
	return appendRow(root, project, name, row, screen)
}

// appendRow is AppendRow with the row's secret check given: screen, which
// reads the line as it is written, or the check of a writer that knows the
// row's words and reads each one (screenWords). Every row is checked by one
// of the two.
func appendRow(root, project, name string, row []byte, check func([]byte) error) error {
	if err := projectElement(project); err != nil {
		return err
	}
	limit, appended, _, ok := keptCap(name)
	if !ok || !appended {
		return fmt.Errorf("%w: %q is not a file that grows by rows", ErrNotKept, name)
	}
	if len(row) == 0 || strings.ContainsAny(string(row), "\r\n") {
		return fmt.Errorf("learn: a row is one line of text, not %d bytes with a line break or none", len(row))
	}
	if err := check(row); err != nil {
		return err
	}
	dir := filepath.Join(root, DirLearn, project)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := regfile.OpenAppend(filepath.Join(dir, name))
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err == nil && info.Size()+int64(len(row))+1 > limit {
		err = ErrOverCap
	}
	if err == nil {
		_, err = f.Write(append(append(make([]byte, 0, len(row)+1), row...), '\n'))
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// ReplaceKept replaces a whole file of a project's learning state that is
// written in one piece (effects.json, marks.json, and a file in requests/ or
// responses/), whole or not at all, after the same secret check and under the
// file's cap; for a model-step file the cap is that of the folder, the other
// files in it counted. rel is the name within the project's directory
// ("effects.json", "requests/<lesson>.json").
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
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return store.ReplaceFile(path, content)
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
