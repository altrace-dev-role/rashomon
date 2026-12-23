// Package source writes team-history source records, the files rashomon reads
// under .rashomon/sources/<project>/<source>/ (LEARNING.md section 3.2). The
// binary makes no network connection; whatever fetches history does it out
// here and leaves files.
package source

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/altrace-dev-role/rashomon/internal/secretshape"
)

// The limits of the reader. A record over one is refused there, so it is not
// written here.
const (
	maxFile  = 64 << 10
	maxText  = 16 << 10
	maxPaths = 64
	maxLinks = 32
	maxField = 512
)

// The sources.
const (
	Git    = "git"
	Review = "review"
	Ticket = "ticket"
)

// Record is one history event.
type Record struct {
	V          int      `json:"v"`
	Source     string   `json:"source"`
	ID         string   `json:"id"`
	At         string   `json:"at"`
	Paths      []string `json:"paths,omitempty"`
	Commit     string   `json:"commit,omitempty"`
	Text       string   `json:"text,omitempty"`
	Links      []string `json:"links,omitempty"`
	AuthorRole string   `json:"author_role,omitempty"`
}

// ErrRefused is a record the reader would not accept.
var ErrRefused = errors.New("source: record refused")

func refuse(why string) error { return fmt.Errorf("%w: %s", ErrRefused, why) }

func field(s string) bool {
	return s != "" && len(s) <= maxField && !strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f })
}

// RepoPath reports whether p is a clean path inside a repository.
func RepoPath(p string) bool {
	return field(p) && p != "." && p != ".." && !path.IsAbs(p) && path.Clean(p) == p && !strings.HasPrefix(p, "../")
}

func commitID(s string) bool {
	return len(s) >= 7 && len(s) <= 64 && strings.Trim(s, "0123456789abcdef") == ""
}

// Check refuses r for the reasons the reader would. A secret-shaped record is
// refused whole: a redacted one would still say where the secret sat.
func (r Record) Check() error {
	_, terr := time.Parse(time.RFC3339, r.At)
	switch {
	case r.V != 1:
		return refuse("version")
	case r.Source != Git && r.Source != Review && r.Source != Ticket:
		return refuse("source")
	case !field(r.ID):
		return refuse("id")
	case terr != nil:
		return refuse("time")
	case r.Commit != "" && !commitID(r.Commit):
		return refuse("commit")
	case len(r.Text) > maxText || !utf8.ValidString(r.Text):
		return refuse("text")
	case len(r.Paths) > maxPaths || len(r.Links) > maxLinks:
		return refuse("too many paths or links")
	}
	for _, p := range r.Paths {
		if !RepoPath(p) {
			return refuse("path")
		}
	}
	for _, l := range r.Links {
		if !field(l) {
			return refuse("link")
		}
	}
	words := append([]string{r.ID, r.Text}, append(r.Paths, r.Links...)...)
	if secretshape.Secretish(strings.Join(words, "\n")) {
		return refuse("secret-shaped")
	}
	return nil
}

// Write puts r under base/sources/project/<source>/. The file name is a digest
// of the id, so an id from outside never names a path, and writing the same
// event twice leaves one file.
func Write(base, project string, r Record) (string, error) {
	if !field(project) || project == "." || project == ".." || strings.ContainsAny(project, `/\`) {
		return "", refuse("project")
	}
	if err := r.Check(); err != nil {
		return "", err
	}
	b, err := json.MarshalIndent(r, "", " ")
	if err != nil {
		return "", err
	}
	if len(b) > maxFile {
		return "", refuse("over the file limit")
	}
	dir := filepath.Join(base, "sources", project, r.Source)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(r.ID))
	name := filepath.Join(dir, hex.EncodeToString(sum[:12])+".json")
	return name, os.WriteFile(name, append(b, '\n'), 0o600)
}
