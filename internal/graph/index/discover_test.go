package index

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-ai/rashomon/internal/graph"
)

func discovered(t *testing.T, root string) Discovery {
	t.Helper()
	d, err := DiscoverWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func pathsOf(d Discovery) []string {
	var out []string
	for _, r := range d.Workspace.Repos {
		out = append(out, r.Path)
	}
	return out
}

// sharedLines is what d says is shared, one line each.
func sharedLines(d Discovery) []string {
	var out []string
	for _, s := range d.Shared {
		out = append(out, fmt.Sprintf("%s %s: %s -> %s [%s]", s.Kind, s.Name, strings.Join(s.Providers, "+"), strings.Join(s.Users, "+"), s.Scope))
	}
	return out
}

// gitRepo makes the repository name under dir with its own origin and files.
func gitRepo(t *testing.T, dir, name string, files map[string]string) string {
	t.Helper()
	at := filepath.Join(dir, name)
	put(t, filepath.Join(at, ".git", "config"), "[remote \"origin\"]\n\turl = https://host.example/org/"+name+".git\n")
	for p, text := range files {
		put(t, filepath.Join(at, filepath.FromSlash(p)), text)
	}
	return at
}

// The workspace discovery writes is one the index joins under: the two
// repositories shared a route and a table and joined nothing, and after the
// write, with no edit, web's route has the server in api and its table the
// writer. Break: write the repositories and no service_map, and the file
// reads well and joins nothing.
func TestDiscover_WhatItWritesIsWhatTheIndexJoins(t *testing.T) {
	dir := twoRepos(t, "")
	api := readTS(t, dir, "api", "a1", "svc/routes.ts", apiTS+"export function add() {\n  db.query('INSERT INTO users (id) VALUES (1)')\n}\n")
	web := readTS(t, dir, "web", webCommit, "app/client.ts", webTS+"export function get() {\n  db.query('SELECT id FROM users')\n}\n")
	saved(t, dir, "api", apiRID, "a1", api)
	saved(t, dir, "web", webRID, webCommit, web)
	root, rev := filepath.Join(dir, "web"), graph.RevCommit(webCommit)

	d := discovered(t, root)
	sameLines(t, "shared", sharedLines(d), []string{"route POST:/v1/login: api -> web [comp:api]", "table users: api -> web [db:shared]"})
	if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(WorkspaceFile))); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("discovery wrote the file: %v", err)
	}
	if err := WriteWorkspace(root, d.Workspace); err != nil {
		t.Fatal(err)
	}
	joinWeb(t, dir, web)
	sameLines(t, "the route's ends", ends(web, rev, theRoute),
		[]string{"g:" + apiRID + "#file:svc/routes.ts exposes", "sym:ts:app:func:client.enter consumes"})
	sameLines(t, "the table's ends", ends(web, rev, "tbl:users"),
		[]string{"g:" + apiRID + "#sym:ts:svc:func:routes.add writes", "sym:ts:app:func:client.get reads"})
}

// Which directories are repositories of the workspace: one beside root that
// holds .git and an index or a manifest. A link, a hidden directory, one
// with no .git and a file are passed over in silence; a second checkout and
// one with nothing to read are left out by name.
func TestDiscover_TheRepositoriesBesideRoot(t *testing.T) {
	dir := t.TempDir()
	mod := map[string]string{"go.mod": "module m\n"}
	root := gitRepo(t, dir, "self", nil)
	gitRepo(t, dir, "lib", mod)
	gitRepo(t, dir, "bare", nil)
	gitRepo(t, dir, ".hidden", mod)
	put(t, filepath.Join(dir, "plain", "go.mod"), "module p\n")
	put(t, filepath.Join(dir, "notes.txt"), "none\n")
	put(t, filepath.Join(dir, "lib-again", ".git", "config"), "[remote \"origin\"]\n\turl = git@host.example:org/lib.git\n")
	put(t, filepath.Join(dir, "lib-again", "go.mod"), "module m\n")
	if err := os.Symlink(filepath.Join(dir, "lib"), filepath.Join(dir, "linked")); err != nil {
		t.Fatal(err)
	}
	d := discovered(t, root)
	if got, want := pathsOf(d), []string{".", "../lib"}; !slices.Equal(got, want) {
		t.Errorf("repositories %v, want %v", got, want)
	}
	var left []string
	for _, l := range d.Left {
		left = append(left, l.Path+": "+l.Why)
	}
	sameLines(t, "left out", left, []string{
		"../bare: it has no index and no go.mod, package.json, pyproject.toml or requirements.txt",
		"../lib-again: a second checkout of the repository at ../lib",
	})
}

// No more than MaxWorkspaceRepos are read, the first by name, and the rest
// are counted; a directory that is no repository's root is refused.
func TestDiscover_IsBounded(t *testing.T) {
	dir := t.TempDir()
	root := gitRepo(t, dir, "self", nil)
	for i := range MaxWorkspaceRepos + 3 {
		gitRepo(t, dir, fmt.Sprintf("r%02d", i), map[string]string{"go.mod": "module m\n"})
	}
	d := discovered(t, root)
	if got := pathsOf(d); len(got) != MaxWorkspaceRepos+1 || got[1] != "../r00" || got[MaxWorkspaceRepos] != "../r31" {
		t.Errorf("read %d repositories: %v", len(got), got)
	}
	if len(d.Left) != 1 || !strings.HasPrefix(d.Left[0].Why, "3 more git repositories") {
		t.Errorf("left out %+v, want 3 counted", d.Left)
	}
	if _, err := DiscoverWorkspace(dir); err == nil || !strings.Contains(err.Error(), "not the root of a git repository") {
		t.Errorf("a directory with no .git: %v", err)
	}
}

// A base address two repositories could serve is declared for neither: the
// name does not say which is meant, and a wrong scope would join the wrong
// ends. The route is still shown, with why.
func TestDiscover_AProviderInDoubtIsNotDeclared(t *testing.T) {
	dir := twoRepos(t, "")
	gitRepo(t, dir, "api2", nil)
	saved(t, dir, "api", apiRID, "a1", readTS(t, dir, "api", "a1", "svc/routes.ts", apiTS))
	saved(t, dir, "api2", "host.example/org/api2", "a2", readTS(t, dir, "api2", "a2", "svc/routes.ts", apiTS))
	saved(t, dir, "web", webRID, webCommit, readTS(t, dir, "web", webCommit, "app/client.ts", webTS))
	d := discovered(t, filepath.Join(dir, "web"))
	sameLines(t, "shared", sharedLines(d), []string{"route POST:/v1/login: api+api2 -> web []"})
	if len(d.Workspace.ServiceMap) != 0 || !strings.HasPrefix(d.Shared[0].Why, "more than one repository could serve") {
		t.Errorf("declared %v, why %q", d.Workspace.ServiceMap, d.Shared[0].Why)
	}
}

// Two repositories that both only read a table share nothing here, as the
// join has it: a change in one does not reach the other.
func TestDiscover_TwoReadersShareNothing(t *testing.T) {
	dir := twoRepos(t, "")
	reads := "export function get() {\n  db.query('SELECT id FROM users')\n}\n"
	saved(t, dir, "api", apiRID, "a1", readTS(t, dir, "api", "a1", "svc/a.ts", reads))
	saved(t, dir, "web", webRID, webCommit, readTS(t, dir, "web", webCommit, "app/b.ts", reads))
	if d := discovered(t, filepath.Join(dir, "web")); len(d.Shared) != 0 || d.Workspace.ServiceMap != nil {
		t.Errorf("shared %v, declared %v; want neither", sharedLines(d), d.Workspace.ServiceMap)
	}
}

// Members that share a name are in one scope with whoever shares another
// with them, and members that share none are in another: a repository in
// two databases is a file ReadWorkspace refuses.
func TestDiscover_OneScopeToEachSetThatMeets(t *testing.T) {
	at := func(name string, w, r []string) member {
		m := member{Found: Found{Name: name}, rid: name}
		for _, n := range w {
			m.ends = append(m.ends, end{Edge: graph.Edge{Pred: graph.Writes, Dst: graph.TableID(n)}})
		}
		for _, n := range r {
			m.ends = append(m.ends, end{Edge: graph.Edge{Pred: graph.Reads, Dst: graph.TableID(n)}})
		}
		return m
	}
	sm := map[string]Scope{}
	storesOf([]member{
		at("a", []string{"t1"}, nil), at("x", []string{"t9"}, nil), at("b", []string{"t3"}, []string{"t2"}),
		at("c", []string{"t2"}, []string{"t1"}), at("y", nil, []string{"t9"}), at("d", nil, []string{"t3"}),
	}, SharedTable, "db", sm)
	want := map[string][]string{"db:shared": {"a", "b", "c", "d"}, "db:shared-2": {"x", "y"}}
	for id, repos := range want {
		var got []string
		for _, p := range sm[id].In {
			got = append(got, p.Repo)
		}
		if !slices.Equal(got, repos) {
			t.Errorf("%s is in %v, want %v", id, got, repos)
		}
	}
	if len(sm) != len(want) {
		t.Errorf("declared %v, want %d scopes", sm, len(want))
	}
}

// A package one repository is and another needs is shared, in each of the
// three ecosystems and by no index, and a name alike in two is not.
func TestDiscover_PackagesByManifest(t *testing.T) {
	dir := t.TempDir()
	root := gitRepo(t, dir, "app", map[string]string{
		"go.mod":           "module host.example/org/app\n\nrequire host.example/org/one v1.0.0 // indirect\n\nrequire (\n\thost.example/org/lib v1.2.3\n\t// host.example/org/commented v1.0.0\n)\n",
		"package.json":     `{"name": "app", "devDependencies": {"@org/ui": "^1.0.0", "commented": "1"}}`,
		"requirements.txt": "# commented\n-r other.txt\nOrg_Core[fast]>=1.0 ; python_version > '3.8'\n",
	})
	gitRepo(t, dir, "one", map[string]string{"go.mod": "module host.example/org/one\n"})
	gitRepo(t, dir, "lib", map[string]string{"go.mod": "module host.example/org/lib\n"})
	gitRepo(t, dir, "ui", map[string]string{"package.json": `{"name": "@org/ui"}`})
	gitRepo(t, dir, "core", map[string]string{"pyproject.toml": "[project]\nname = \"org.core\"\ndependencies = [\n  \"ui-kit[extra]>=2\",  # a bracket in a name\n  \"org-util\",\n]\n"})
	gitRepo(t, dir, "util", map[string]string{"pyproject.toml": "[tool.poetry]\nname = \"org-util\"\n\n[tool.poetry.dependencies]\npython = \"^3.11\"\norg-core = \"*\"\n"})
	gitRepo(t, dir, "z-commented", map[string]string{"go.mod": "module host.example/org/commented\n", "pyproject.toml": "[project]\nname = \"commented\"\n"})
	sameLines(t, "shared", sharedLines(discovered(t, root)), []string{
		"package go host.example/org/lib: lib -> app []",
		"package go host.example/org/one: one -> app []",
		"package npm @org/ui: ui -> app []",
		"package py org-core: core -> app+util []",
		"package py org-util: util -> core []",
	})
}

// WriteWorkspace never replaces a workspace, writes through no link, and
// refuses what ReadWorkspace would refuse before it makes anything.
func TestWriteWorkspace_NeverReplaces(t *testing.T) {
	good := Workspace{Schema: 1, Repos: []WorkspaceRepo{{RID: "r1", Path: "."}}}
	theirs := atRoot(t, `{"schema": 1}`)
	file := filepath.FromSlash(WorkspaceFile)
	if err := WriteWorkspace(theirs, good); !errors.Is(err, fs.ErrExist) {
		t.Errorf("over a file: %v, want fs.ErrExist", err)
	}
	if b, err := os.ReadFile(filepath.Join(theirs, file)); err != nil || string(b) != `{"schema": 1}` {
		t.Errorf("the file now holds %q, %v", b, err)
	}
	linked, away := t.TempDir(), t.TempDir()
	if err := os.Symlink(away, filepath.Join(linked, ".rashomon")); err != nil {
		t.Fatal(err)
	}
	if err := WriteWorkspace(linked, good); err == nil {
		t.Error("written through a link")
	}
	if es, err := os.ReadDir(away); err != nil || len(es) != 0 {
		t.Errorf("the link's directory holds %v, %v", es, err)
	}
	fresh := t.TempDir()
	bad := good
	bad.Repos = append(slices.Clone(good.Repos), good.Repos...)
	if err := WriteWorkspace(fresh, bad); err == nil || !strings.Contains(err.Error(), "listed twice") {
		t.Errorf("a workspace that does not read: %v", err)
	}
	if es, err := os.ReadDir(fresh); err != nil || len(es) != 0 {
		t.Errorf("a refused write left %v, %v", es, err)
	}
	if err := WriteWorkspace(fresh, good); err != nil {
		t.Fatal(err)
	}
	if w, dir, err := ReadWorkspace(fresh); err != nil || dir != fresh || len(w.Repos) != 1 {
		t.Errorf("read back %+v at %q, %v", w, dir, err)
	}
}
