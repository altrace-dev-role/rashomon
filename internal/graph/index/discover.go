package index

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/altrace-ai/rashomon/internal/baseline"
	"github.com/altrace-ai/rashomon/internal/graph"
	"github.com/altrace-ai/rashomon/internal/graph/lang"
	"github.com/altrace-ai/rashomon/internal/rootio"
)

// MaxWorkspaceRepos is how many repositories beside root DiscoverWorkspace
// reads, the first by name: each may cost the read of a whole index.
const MaxWorkspaceRepos = 32

// maxWorkspaceEntries caps the listing of root's parent. A longer one is
// refused and not cut, since which entries a cut listing holds is the file
// system's to say, and two runs would find two workspaces.
const maxWorkspaceEntries = 4096

// The kinds of a Shared: what two repositories meet at.
const (
	SharedRoute   = "route"
	SharedTable   = "table"
	SharedEvent   = "event"
	SharedPackage = "package"
)

// Discovery is what DiscoverWorkspace found: the workspace WriteWorkspace
// would write for root, what the repositories share, and what was left out
// of the workspace, with why.
type Discovery struct {
	Workspace Workspace
	Repos     []Found
	Shared    []Shared
	Left      []graph.LeftDir
}

// Found is one repository of the workspace: its directory's name, the path
// the workspace lists it at, and whether its index was read; one with no
// index is known by its manifests alone.
type Found struct {
	Name, Path string
	Indexed    bool
}

// Shared is one route, table, event or package that a repository provides
// and another uses, each side by its directory's name, sorted. Scope is the
// scope the workspace declares for it, "" where it declares none, and then
// Why says why: rashomon joins nothing there.
type Shared struct {
	Kind, Name       string
	Providers, Users []string
	Scope, Why       string
}

// member is a repository while it is read.
type member struct {
	Found
	rid      string
	ends     []end
	packages lang.Packages
}

// DiscoverWorkspace finds the git repositories in the directories beside
// root and what they share with it and with each other. It starts no
// process and writes nothing: a repository is a directory that holds .git,
// a directory or a worktree's file; a link and a hidden directory are
// passed over. Of each it reads the index `rashomon graph index` wrote, for
// its routes, tables and events, and the manifests at its root, for the
// packages it is and needs. One with neither is left out, and so is a
// second checkout of a repository already found, since a workspace lists an
// id once; root's own is read first, so it is the one kept.
//
// The scopes it declares are read from names, which prove nothing: two
// repositories may each have a table called users in databases of their
// own. So a scope is declared only where one side provides what the other
// uses, only where the choice of the provider is not in doubt, and the file
// is for a person to review before it is indexed under.
func DiscoverWorkspace(root string) (Discovery, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return Discovery{}, err
	}
	if _, err := os.Lstat(filepath.Join(root, ".git")); err != nil {
		return Discovery{}, fmt.Errorf("graph: %s is not the root of a git repository: it holds no .git", root)
	}
	names, over, err := besideRoot(root)
	if err != nil {
		return Discovery{}, err
	}
	d := Discovery{Workspace: Workspace{Schema: workspaceSchema}}
	if over > 0 {
		d.Left = append(d.Left, graph.LeftDir{Path: "..", Why: fmt.Sprintf("%d more git repositories there were not read: at most %d are", over, MaxWorkspaceRepos)})
	}
	var ms []member
	byID := map[string]string{}
	for _, p := range append([]string{"."}, names...) {
		m, why := readMember(root, p)
		if first, ok := byID[m.rid]; ok && why == "" {
			why = "a second checkout of the repository at " + first
		}
		if why != "" && p == "." {
			return Discovery{}, fmt.Errorf("graph: %s: %s", root, why)
		}
		if why != "" {
			d.Left = append(d.Left, graph.LeftDir{Path: p, Why: why})
			continue
		}
		byID[m.rid] = p
		ms = append(ms, m)
		d.Repos = append(d.Repos, m.Found)
		d.Workspace.Repos = append(d.Workspace.Repos, WorkspaceRepo{RID: m.rid, Path: p})
	}
	d.Shared, d.Workspace.ServiceMap = scopesOf(ms)
	return d, nil
}

// besideRoot is the path, "../NAME", of each git repository beside root, by
// name, the first MaxWorkspaceRepos of them, and how many more there are.
func besideRoot(root string) (paths []string, over int, err error) {
	parent := filepath.Dir(root)
	if parent == root {
		return nil, 0, nil
	}
	f, err := os.Open(parent)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close() //nolint:errcheck // a listing holds no write
	es, err := f.ReadDir(maxWorkspaceEntries + 1)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, 0, err
	}
	if len(es) > maxWorkspaceEntries {
		return nil, 0, fmt.Errorf("graph: %s holds more than %d entries; the repositories beside this one were not looked for", parent, maxWorkspaceEntries)
	}
	self := filepath.Base(root)
	for _, e := range es {
		if !e.IsDir() || e.Name() == self || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if fi, err := os.Lstat(filepath.Join(parent, e.Name(), ".git")); err == nil && (fi.IsDir() || fi.Mode().IsRegular()) {
			paths = append(paths, "../"+e.Name())
		}
	}
	slices.Sort(paths)
	if over = len(paths) - MaxWorkspaceRepos; over > 0 {
		return paths[:MaxWorkspaceRepos], over, nil
	}
	return paths, 0, nil
}

// readMember reads the repository at p from root, or says why it is left
// out. The index is read only where the join would read it (held): one
// reached through a link that leads out is another directory's.
func readMember(root, p string) (member, string) {
	at := filepath.Join(root, filepath.FromSlash(p))
	m := member{Found: Found{Name: filepath.Base(at), Path: p}}
	rid, _, err := baseline.RepoIDErr(at)
	if err != nil {
		return m, "its git configuration does not read: " + err.Error()
	}
	m.rid = rid
	if in, err := held(root, p); err != nil {
		return m, unresolved(err)
	} else if !in {
		return m, "its index leads out of the directory through a link"
	}
	m.packages = lang.ReadPackages(at, MaxConfigBytes)
	s, h, err := graph.LoadFile(at)
	switch {
	case errors.Is(err, graph.ErrNoGraph):
		if p != "." && !m.packages.Any {
			return m, "it has no index and no go.mod, package.json, pyproject.toml or requirements.txt"
		}
	case err != nil:
		return m, "its index does not read: " + err.Error()
	default:
		m.Indexed = true
		m.ends = endsOf(s, graph.RevCommit(h.Rev.Commit), &Workspace{}, rid)
	}
	return m, ""
}

// WriteWorkspace writes w as root's workspace file, and only where nothing
// is at that name: a workspace is a person's to edit, so one already there
// is an error matching fs.ErrExist and stays as it is, and nothing is
// written through a link (rootio.CreateFile). What ReadWorkspace would
// refuse is refused before the write.
func WriteWorkspace(root string, w Workspace) error {
	if err := w.check(); err != nil {
		return fmt.Errorf("graph: %s not written: %w", WorkspaceFile, err)
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(w); err != nil {
		return err
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer r.Close() //nolint:errcheck // the root holds no write of its own
	return rootio.CreateFile(r, filepath.FromSlash(WorkspaceFile), 0o644, MaxConfigBytes, func(f io.Writer) error {
		_, err := f.Write(b.Bytes())
		return err
	})
}

// scopesOf is what ms share, by kind and name, and the scopes to declare
// for it.
func scopesOf(ms []member) ([]Shared, map[string]Scope) {
	sm := map[string]Scope{}
	out := slices.Concat(routesOf(ms, sm), storesOf(ms, SharedTable, "db", sm), storesOf(ms, SharedEvent, "broker", sm), packagesOf(ms))
	if len(sm) == 0 {
		sm = nil
	}
	return out, sm
}

// sides is who provides and who uses one name, by index in the members.
type sides struct{ providers, users map[int]bool }

// meet gathers the sides of each name kind has: the ends of a route, an
// event or a table, by the name name gives an end, "" for one of another
// kind.
func meet(ms []member, name func(end) string) map[string]sides {
	at := map[string]sides{}
	for i, m := range ms {
		for _, e := range m.ends {
			n := name(e)
			if n == "" {
				continue
			}
			s, ok := at[n]
			if !ok {
				s = sides{map[int]bool{}, map[int]bool{}}
				at[n] = s
			}
			if e.provides() {
				s.providers[i] = true
			} else {
				s.users[i] = true
			}
		}
	}
	return at
}

// crosses is whether a member provides what another uses. Two members that
// both only use a name are not joined (end.provides), so they share nothing
// here.
func (s sides) crosses() bool {
	for p := range s.providers {
		for u := range s.users {
			if p != u {
				return true
			}
		}
	}
	return false
}

func namesAt(ms []member, at map[int]bool) []string {
	var out []string
	for i := range at {
		out = append(out, ms[i].Name)
	}
	slices.Sort(out)
	return out
}

// nameIn is a contract's canonical name when e is an end of preds.
func nameIn(e end, preds ...graph.Pred) string {
	if !slices.Contains(preds, e.Pred) {
		return ""
	}
	_, canonical := contractParts(e.Dst)
	return canonical
}

// routesOf is the routes one member serves and another calls. A caller is
// joined to a component by the base it builds its address from, so a base
// is declared for the one member that serves every shared route called
// through it; where that is no member, or more than one, no name can say
// which is meant, and the route is shown with no scope.
func routesOf(ms []member, sm map[string]Scope) []Shared {
	at := meet(ms, func(e end) string { return nameIn(e, graph.Exposes, graph.Consumes) })
	basesOf, servers := map[string][]string{}, map[string]map[int]bool{}
	for i, m := range ms {
		for _, e := range m.ends {
			n := nameIn(e, graph.Consumes)
			if n == "" || !(sides{at[n].providers, map[int]bool{i: true}}).crosses() {
				continue
			}
			b := e.Attrs[graph.ConsumerBaseAttr]
			if b == "" {
				continue
			}
			if !slices.Contains(basesOf[n], b) {
				basesOf[n] = append(basesOf[n], b)
			}
			if servers[b] == nil {
				servers[b] = maps.Clone(at[n].providers)
			}
			maps.DeleteFunc(servers[b], func(p int, _ bool) bool { return !at[n].providers[p] })
		}
	}
	scopeOf := map[string]string{}
	for _, b := range slices.Sorted(maps.Keys(servers)) {
		for p := range servers[b] {
			if len(servers[b]) == 1 {
				id := "comp:" + scopeName(ms[p].Name)
				sc := sm[id]
				sc.In, sc.Bases = []Place{{Repo: ms[p].rid}}, append(sc.Bases, b)
				sm[id], scopeOf[b] = sc, id
			}
		}
	}
	var out []Shared
	for _, n := range slices.Sorted(maps.Keys(at)) {
		if !at[n].crosses() {
			continue
		}
		sh := Shared{Kind: SharedRoute, Name: n, Providers: namesAt(ms, at[n].providers), Users: namesAt(ms, at[n].users)}
		for _, b := range basesOf[n] {
			if sh.Scope == "" {
				sh.Scope = scopeOf[b]
			}
		}
		switch {
		case sh.Scope != "":
		case len(basesOf[n]) == 0:
			sh.Why = "its caller names no base address"
		default:
			sh.Why = "more than one repository could serve its caller's base address, or none serves all it calls"
		}
		out = append(out, sh)
	}
	return out
}

// storesOf is the tables or the events members share. A member can be in
// one database, or one broker, of a workspace, so members that share a name
// are in one scope with whoever shares another name with them.
func storesOf(ms []member, kind, scope string, sm map[string]Scope) []Shared {
	at := meet(ms, func(e end) string {
		if kind == SharedEvent {
			return nameIn(e, graph.Publishes, graph.Subscribes)
		}
		n, ok := strings.CutPrefix(string(e.Dst), "tbl:")
		if !ok || e.Pred != graph.Reads && e.Pred != graph.Writes {
			return ""
		}
		return n
	})
	names := slices.DeleteFunc(slices.Sorted(maps.Keys(at)), func(n string) bool { return !at[n].crosses() })
	// in is the members at a name, in order, and group the first member of
	// the set each is in: a name puts all at it in one set.
	in := map[string][]int{}
	group := make([]int, len(ms))
	for i := range group {
		group[i] = i
	}
	for _, n := range names {
		for i := range ms {
			if at[n].providers[i] || at[n].users[i] {
				in[n] = append(in[n], i)
			}
		}
		to := group[in[n][0]]
		for _, i := range in[n][1:] {
			from := group[i]
			for j := range group {
				if group[j] == from {
					group[j] = to
				}
			}
		}
	}
	ids := map[int]string{}
	var out []Shared
	for _, n := range names {
		g := group[in[n][0]]
		if ids[g] == "" {
			id := scope + ":shared"
			if len(ids) > 0 {
				id = fmt.Sprintf("%s:shared-%d", scope, len(ids)+1)
			}
			var sc Scope
			for i := range ms {
				if group[i] == g {
					sc.In = append(sc.In, Place{Repo: ms[i].rid})
				}
			}
			ids[g], sm[id] = id, sc
		}
		out = append(out, Shared{Kind: kind, Name: n, Providers: namesAt(ms, at[n].providers), Users: namesAt(ms, at[n].users), Scope: ids[g]})
	}
	return out
}

// scopeName is a directory's name as a scope's, which holds no colon.
func scopeName(name string) string { return strings.ReplaceAll(name, ":", "-") }

// packagesOf is the packages one member is and another needs. No scope is
// declared for a package: the join has none for it, so it is shown alone.
func packagesOf(ms []member) []Shared {
	at := map[string]sides{}
	for i, m := range ms {
		for n := range m.packages.Is {
			if at[n].providers == nil {
				at[n] = sides{map[int]bool{}, map[int]bool{}}
			}
			at[n].providers[i] = true
		}
	}
	for i, m := range ms {
		for n := range at {
			if m.packages.Requires(n) {
				at[n].users[i] = true
			}
		}
	}
	var out []Shared
	for _, n := range slices.Sorted(maps.Keys(at)) {
		if at[n].crosses() {
			out = append(out, Shared{Kind: SharedPackage, Name: n, Providers: namesAt(ms, at[n].providers), Users: namesAt(ms, at[n].users),
				Why: "a package needs no scope"})
		}
	}
	return out
}
