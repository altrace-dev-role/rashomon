package learn

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/rootio"
)

// Where the ranker's five numbers are kept. They are the repository's, not
// this machine's: FileRank under the repository's root, as the graph's
// configuration and the lexicon are, or a file at a path the person names.
// Nothing is written under the store, so the store's inventory has no row
// for them, purge has nothing of theirs to remove, and no consent screen
// names them. A weights file holds a version and five numbers in range and
// no text, so there is no word in it to check for the shape of a secret.

// LoadRankWeights is the weights of the repository at root, and whether a
// file there gave them. FileRank is read through a root opened at root, so
// a link that leaves the repository is refused, as is anything but a
// regular file and a file over RankReadCap. A repository without the file
// gets DefaultRankWeights and kept false; a file that does not read is an
// error, never the default in silence.
func LoadRankWeights(root string) (w RankWeights, kept bool, err error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return RankWeights{}, false, err
	}
	defer r.Close() //nolint:errcheck // the root holds only a directory handle
	b, err := rootio.ReadRegular(r, filepath.FromSlash(FileRank), RankReadCap)
	if errors.Is(err, fs.ErrNotExist) {
		return DefaultRankWeights(), false, nil
	}
	if err != nil {
		return RankWeights{}, false, err
	}
	if w, err = ParseRankWeights(b); err != nil {
		return RankWeights{}, false, fmt.Errorf("%s: %w", filepath.Join(root, filepath.FromSlash(FileRank)), err)
	}
	return w, true, nil
}

// ReadRankWeights is the weights in the file at path, one the person
// names: a regular file of at most RankReadCap. A missing file is an error
// here, since the person named it.
func ReadRankWeights(path string) (RankWeights, error) {
	b, err := regfile.ReadCapped(path, RankReadCap)
	if err != nil {
		return RankWeights{}, err
	}
	w, err := ParseRankWeights(b)
	if err != nil {
		return RankWeights{}, fmt.Errorf("%s: %w", path, err)
	}
	return w, nil
}

// WriteRankWeights replaces the weights file of the repository at root and
// returns its path. The write goes through a root opened at root, so a link
// on the path cannot carry it out of the repository, and the file is
// written whole or not at all. .rashomon/.gitignore is made first where
// there is none (graph.EnsureIgnoreBeside); it does not name the weights,
// which a person reads and commits.
func WriteRankWeights(root string, w RankWeights) (string, error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return "", err
	}
	defer r.Close() //nolint:errcheck // the root holds only a directory handle
	if err := graph.EnsureIgnoreBeside(r); err != nil {
		return "", err
	}
	rel := filepath.FromSlash(FileRank)
	return filepath.Join(root, rel), replaceRank(r, rel, w)
}

// WriteRankWeightsTo replaces the file at path, one the person names, with
// the weights: through a root opened at the file's directory, which must
// exist, so a link at the name is replaced and not written through.
func WriteRankWeightsTo(path string, w RankWeights) error {
	r, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer r.Close() //nolint:errcheck // the root holds only a directory handle
	return replaceRank(r, filepath.Base(path), w)
}

// replaceRank writes w as a weights file at name under r, at most CapRank
// bytes. Weights ParseRankWeights would refuse are refused here, so no file
// is written that the next read turns away.
func replaceRank(r *os.Root, name string, w RankWeights) error {
	b, err := json.Marshal(rankFile{V: 1, W: w[:]})
	if err != nil {
		return fmt.Errorf("learn: the weights do not write: %w", err)
	}
	if _, err := ParseRankWeights(b); err != nil {
		return err
	}
	return rootio.ReplaceFile(r, name, 0o644, CapRank, func(out io.Writer) error {
		_, err := out.Write(append(b, '\n'))
		return err
	})
}
