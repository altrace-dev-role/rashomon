package diagnose

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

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
	// remote: never the folder's own name.
	repo      string
	graph     bool
	stale     bool // the index is of another commit than HEAD
	workspace bool
	spec      *spec.File // nil for none, or one that does not parse
}

// specFile and workspaceFile are where a repository keeps the two.
const (
	specFile      = ".claude/rashomon/spec.json"
	workspaceFile = ".rashomon/workspace.json"
)

func readProject(root string) (project, error) {
	p := project{root: root}
	p.repo, _ = baseline.RepoID(root)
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
		return p, nil
	}
	if err != nil {
		return p, err
	}
	p.spec, _, err = spec.Parse(b)
	return p, err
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

// exposed marks the sessions a steer note reached, from the store's own log.
// A store with no key is not opened: opening one makes the key, and a question
// makes nothing. Nothing recorded is no exposure, which is what it says.
func exposed(root string, ss []*session) {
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
				State steer.LineState `json:"state"`
			}
			if json.Unmarshal(b, &l) == nil && l.State == steer.LineStateDelivered {
				s.told++
			}
		}
	}
}
