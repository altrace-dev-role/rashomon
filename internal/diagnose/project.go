package diagnose

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// project is what the repository holds that could have prevented a mistake.
type project struct {
	root string
	// repo is host/owner/name, or a digest of the folder where it has no
	// remote, or of the remote where that is a folder: never a folder's own
	// name.
	repo      string
	graph     bool
	stale     bool // the index is of another commit than HEAD
	workspace bool
	spec      *spec.File // nil for none, or one that does not parse
	warnings  []string   // what is there and could not be read
}

// specFile and workspaceFile are where a repository keeps the two.
const (
	specFile      = ".claude/rashomon/spec.json"
	workspaceFile = ".rashomon/workspace.json"
)

func readProject(root string) project {
	p := project{root: root}
	p.repo, _ = baseline.RepoID(root)
	if isLocalOrigin(p.repo) || baseline.OriginIsLocal(root) {
		// The origin is a path, as a clone of a folder, a file:// url, or a
		// drive-letter path give, and the report's name for the repository
		// passes no redaction.
		sum := sha256.Sum256([]byte(p.repo))
		p.repo = "path:" + hex.EncodeToString(sum[:])
	}
	if h, err := graph.ReadIndexHeader(filepath.Join(root, filepath.FromSlash(graph.GraphFile))); err == nil {
		p.graph = true
		head := headCommit(root)
		p.stale = head != "" && h.Rev.Commit != "" && !strings.HasPrefix(head, h.Rev.Commit)
	}
	for _, dir := range []string{root, filepath.Dir(root)} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(workspaceFile))); err == nil {
			p.workspace = true
		}
	}
	b, err := regfile.ReadCapped(filepath.Join(root, filepath.FromSlash(specFile)), spec.MaxBytes)
	if errors.Is(err, fs.ErrNotExist) {
		return p
	}
	var f *spec.File
	if err == nil {
		f, _, err = spec.Parse(b)
	}
	if err != nil {
		p.warnings = append(p.warnings, "The report is made as if there were no "+specFile+", which could not be read: "+err.Error())
		return p
	}
	p.spec = f
	return p
}

// headCommit is the commit the checkout is at, read from git's own files, ""
// where they do not say.
func headCommit(root string) string {
	gitDir, common, ok := baseline.GitDirs(root)
	if !ok {
		return ""
	}
	read := func(p string) string {
		b, err := regfile.ReadCapped(p, 16<<20)
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(b))
	}
	head := read(filepath.Join(gitDir, "HEAD"))
	ref, ok := strings.CutPrefix(head, "ref: ")
	if !ok {
		return head
	}
	if h := read(filepath.Join(common, filepath.FromSlash(ref))); h != "" {
		return h
	}
	for line := range strings.SplitSeq(read(filepath.Join(common, "packed-refs")), "\n") {
		if h, name, ok := strings.Cut(line, " "); ok && name == ref {
			return h
		}
	}
	return ""
}

// gates is whether the spec holds a gate this command line's words satisfy.
func (p project) gates(argv []string) bool {
	if p.spec == nil || len(argv) == 0 {
		return false
	}
	for _, g := range p.spec.Gates {
		if prefixOf(g.Argv, argv) || prefixOf(argv, g.Argv) {
			return true
		}
	}
	return false
}

// prefixOf is whether a, not empty, begins b.
func prefixOf(a, b []string) bool {
	if len(a) == 0 || len(a) > len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// exposed marks the sessions a steer note reached in the window, from the
// store's own log; a line with no stamp is in it, as a step with none is.
// A store with no key is not opened: opening one makes the key, and a question
// makes nothing. Nothing recorded is no exposure, which is what it says.
func exposed(root string, ss []*session, w window) {
	if root == "" {
		return
	}
	if _, err := os.Stat(filepath.Join(root, store.FileInstallKey)); err != nil {
		return
	}
	st, err := store.OpenExisting(root)
	if err != nil {
		return
	}
	for _, s := range ss {
		if s.id == "" {
			continue
		}
		lines, _, err := st.ReadSteer(s.id)
		if err != nil {
			continue
		}
		for _, b := range lines {
			var l struct {
				State    steer.LineState `json:"state"`
				AtUnixMS int64           `json:"at_unix_ms"`
			}
			if json.Unmarshal(b, &l) != nil || l.State != steer.LineStateDelivered {
				continue
			}
			if l.AtUnixMS == 0 || w.holds(time.UnixMilli(l.AtUnixMS)) {
				s.told++
			}
		}
	}
}

// isLocalOrigin reports whether a normalized origin points to a local path
// (absolute POSIX path, file:// URL, or Windows drive-letter path).
func isLocalOrigin(repo string) bool {
	if strings.HasPrefix(repo, "/") || strings.HasPrefix(strings.ToLower(repo), "file://") {
		return true
	}
	return len(repo) >= 3 && (repo[0] >= 'A' && repo[0] <= 'Z' || repo[0] >= 'a' && repo[0] <= 'z') && repo[1] == ':' && (repo[2] == '/' || repo[2] == '\\')
}
