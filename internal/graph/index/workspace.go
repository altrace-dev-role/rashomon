package index

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/altrace-ai/rashomon/internal/baseline"
	"github.com/altrace-ai/rashomon/internal/graph"
)

// WorkspaceFile is where a workspace declares the repositories it holds and
// the scopes their contracts meet under (PLAN B2). It lies in the directory
// that holds the checkouts, or in one of them.
const WorkspaceFile = ".rashomon/workspace.json"

// workspaceSchema is the form of the file this package reads.
const workspaceSchema = 1

// Workspace is what the file declares. A key it does not name, as PLAN's
// root_commit and lang of a repository, is read by nothing.
type Workspace struct {
	Schema int             `json:"schema"`
	Repos  []WorkspaceRepo `json:"repos"`
	// ServiceMap is every declared scope by its id: comp:NAME, a component
	// that serves routes; db:NAME, a database; broker:NAME, a broker.
	ServiceMap map[string]Scope `json:"service_map,omitempty"`
	// Aliases maps an id a repository had, as the one from before it had
	// an origin, to the one it has.
	Aliases map[string]string `json:"aliases,omitempty"`
}

// WorkspaceRepo is one repository: its id (baseline.RepoID's form), or the
// origin that gives it, and its checkout's slash path from the directory
// that holds the file's .rashomon, at most one level above it.
type WorkspaceRepo struct {
	RID    string `json:"rid"`
	Path   string `json:"path"`
	Origin string `json:"origin,omitempty"`
}

// Scope is where a declared component, database or broker is in the code: a
// component in the one place that serves it, a database or a broker in
// every place whose code uses it. Bases is the names and hosts a caller of
// a component builds its address from (graph.ConsumerBaseAttr).
type Scope struct {
	In    []Place  `json:"in"`
	Bases []string `json:"bases,omitempty"`
}

// Place is a repository, or the part of it at or below the path Unit.
type Place struct {
	Repo string `json:"repo"`
	Unit string `json:"unit,omitempty"`
}

func (p Place) String() string {
	if p.Unit == "" {
		return p.Repo
	}
	return p.Repo + " at " + p.Unit
}

// ReadWorkspace is the workspace root is in and the directory that declares
// it: the closest at or above root, within graph.MaxIndexDepth as an index
// is found (graph.FindIndex), and "" where there is none. A file that does
// not read, or that could join the wrong ends (check), is an error naming
// it: a join left out in silence would read as no caller.
func ReadWorkspace(root string) (Workspace, string, error) {
	dir := root
	for range graph.MaxIndexDepth + 1 {
		p := filepath.Join(dir, filepath.FromSlash(WorkspaceFile))
		b, err := readCapped(p)
		if err == nil {
			var w Workspace
			if err = json.Unmarshal(b, &w); err == nil {
				err = w.check()
			}
			if err == nil {
				return w, dir, nil
			}
			err = fmt.Errorf("graph: %s: %w", p, err)
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return Workspace{}, "", err
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return Workspace{}, "", nil
}

// check is the first fault of w, after each repository named by its origin
// alone takes the id the origin gives and each place its clean path.
func (w *Workspace) check() error {
	if w.Schema != workspaceSchema {
		return fmt.Errorf("schema %d, want %d", w.Schema, workspaceSchema)
	}
	listed := map[string]bool{}
	for i := range w.Repos {
		r := &w.Repos[i]
		if r.RID == "" {
			r.RID = baseline.NormalizeOrigin(r.Origin)
		}
		switch {
		case r.RID == "":
			return fmt.Errorf("repo %q has no rid and no origin that gives one", r.Path)
		case listed[r.RID]:
			return fmt.Errorf("repo %s is listed twice", r.RID)
		case !beside(r.Path):
			return fmt.Errorf("repo %s: path %q is not a relative path at most one level up", r.RID, r.Path)
		}
		listed[r.RID] = true
	}
	claimed, bases := map[string]string{}, map[string]string{}
	for _, id := range slices.Sorted(maps.Keys(w.ServiceMap)) {
		if err := checkScope(id, w.ServiceMap[id], listed, claimed, bases); err != nil {
			return err
		}
	}
	return nil
}

// checkScope is the first fault of the scope sc called id: claimed is the
// scope of each kind that has each place, bases the component that has each
// base, both of the scopes before it.
func checkScope(id string, sc Scope, listed map[string]bool, claimed, bases map[string]string) error {
	kind, name, _ := strings.Cut(id, ":")
	if (kind != "comp" && kind != "db" && kind != "broker") || name == "" || strings.Contains(name, ":") {
		return fmt.Errorf("scope %q is not comp:NAME, db:NAME or broker:NAME", id)
	}
	if kind == "comp" && len(sc.In) != 1 {
		return fmt.Errorf("%s is in %d places, want 1", id, len(sc.In))
	}
	for i := range sc.In {
		p := &sc.In[i]
		if p.Unit = path.Clean(p.Unit); p.Unit == "." {
			p.Unit = ""
		}
		if !listed[p.Repo] {
			return fmt.Errorf("%s is in %s, which repos does not list", id, p.Repo)
		}
		key := kind + " " + p.String()
		if had, ok := claimed[key]; ok && had != id {
			return fmt.Errorf("%s and %s are both in %s", had, id, p)
		}
		claimed[key] = id
	}
	for _, b := range sc.Bases {
		if had, ok := bases[b]; ok && had != id {
			return fmt.Errorf("%s and %s both have the base %s", had, id, b)
		}
		bases[b] = id
	}
	return nil
}

// beside reports whether p is a path from the workspace's directory to one
// in it, to one beside it, or to the directory above it.
func beside(p string) bool {
	if p == "" || path.IsAbs(p) || filepath.IsAbs(filepath.FromSlash(p)) {
		return false
	}
	rest := strings.TrimPrefix(path.Clean(p), "../")
	return rest != ".." && !strings.HasPrefix(rest, "../") || path.Clean(p) == ".."
}

// held reports whether the checkout a workspace in dir lists at the slash
// path p is where beside lets that path lead once every link on the way is
// followed: in dir, or, for a path one level up, in the directory above it.
// The file is one a commit can write, and so is a link beside it, so a path
// that is a link to another directory, or whose index is one, names a
// repository the workspace does not hold, and no index is read on its word.
// A path that leads nowhere is held: there is nothing there to read. One that
// cannot be followed to its end, for a directory that may not be searched, a
// link that comes back on itself or a file where a directory should be, is not
// held, and the error says which: it is not known to lead out.
func held(dir, p string) (bool, error) {
	at := filepath.Join(dir, filepath.FromSlash(p))
	real, err := filepath.EvalSymlinks(filepath.Join(at, filepath.FromSlash(graph.GraphFile)))
	if errors.Is(err, fs.ErrNotExist) {
		real, err = filepath.EvalSymlinks(at)
	}
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	in := dir
	if c := path.Clean(p); c == ".." || strings.HasPrefix(c, "../") {
		in = filepath.Dir(dir)
	}
	in, err = filepath.EvalSymlinks(in)
	if err != nil {
		return false, err
	}
	rel, err := filepath.Rel(in, real)
	return err == nil && filepath.IsLocal(rel), nil
}

// unresolved is why a listed path that held could not follow is left out: the
// system's own words without the absolute path it gives them for, since the
// path is shown beside them as the workspace spells it.
func unresolved(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		err = pe.Err
	}
	return "its path does not resolve: " + err.Error()
}

// known is the id a repository has now, for one it may have had.
func (w *Workspace) known(rid string) string {
	if now, ok := w.Aliases[rid]; ok {
		return now
	}
	return rid
}

// scopeAt is the declared scope of kind that rel, a path in the repository
// rid, is in: the one with the longest path at or above it.
func (w *Workspace) scopeAt(kind, rid, rel string) (scope string, ok bool) {
	longest := -1
	for id, sc := range w.ServiceMap {
		if !strings.HasPrefix(id, kind+":") {
			continue
		}
		for _, p := range sc.In {
			if p.Repo == rid && len(p.Unit) > longest && under(rel, []string{p.Unit}) {
				scope, longest = id, len(p.Unit)
			}
		}
	}
	return scope, longest >= 0
}

// component is the declared component a caller that builds its address from
// base calls.
func (w *Workspace) component(base string) (scope string, ok bool) {
	if base == "" {
		return "", false
	}
	for id, sc := range w.ServiceMap {
		if slices.Contains(sc.Bases, base) {
			return id, true
		}
	}
	return "", false
}
