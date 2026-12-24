package index

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang/pylite"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang/treesit"
)

// The two repositories of these tests, by id: api serves a route and
// writes a table, web calls the route and reads the table.
const (
	apiRID = "host.example/org/api"
	webRID = "host.example/org/web"
	// webCommit is the commit web is read at, in a hash's shape: a brief
	// names its commit in a slot that takes nothing else.
	webCommit = "b1b1b1b"
)

// twoRepos is a workspace directory holding the checkouts api and web,
// each with its origin, and the workspace file text beside them where it
// is not empty.
func twoRepos(t *testing.T, text string) (dir string) {
	t.Helper()
	dir = t.TempDir()
	for _, name := range []string{"api", "web"} {
		put(t, filepath.Join(dir, name, ".git", "config"), "[remote \"origin\"]\n\turl = https://host.example/org/"+name+".git\n")
	}
	if text != "" {
		put(t, filepath.Join(dir, filepath.FromSlash(WorkspaceFile)), text)
	}
	return dir
}

// declaring is a workspace file over api and web with a service map.
func declaring(serviceMap string) string {
	return `{"schema": 1, "repos": [{"rid": "` + apiRID + `", "path": "api"}, {"rid": "` + webRID + `", "path": "web"}],
		"service_map": {` + serviceMap + `}}`
}

// The declarations the tests join under.
const (
	compAPI = `"comp:api": {"in": [{"repo": "` + apiRID + `", "unit": "svc"}], "bases": ["API_URL"]}`
	dbMain  = `"db:main": {"in": [{"repo": "` + apiRID + `"}, {"repo": "` + webRID + `"}]}`
)

// The sources of the two repositories, read by treesit, and the contract
// their ends meet at.
const (
	apiTS    = "export function login(req, res) {}\nrouter.post('/v1/login', login)\n"
	webTS    = "export function enter() {\n  return fetch(API_URL + '/v1/login', { method: 'POST' })\n}\n"
	theRoute = graph.ID("contract:http:comp:api:POST:/v1/login")
)

// readTS is the store of one file, rel under dir/name, as treesit reads it
// at commit, in the unit of its first directory. The TypeScript reader is
// not wired into Build, so a route's test reads it here.
func readTS(t *testing.T, dir, name, commit, rel, text string) *graph.Store {
	t.Helper()
	root := filepath.Join(dir, name)
	put(t, filepath.Join(root, filepath.FromSlash(rel)), text)
	unit, _, _ := strings.Cut(rel, "/")
	recs, err := treesit.Resolver{Of: "ts", Units: []string{unit}}.Extract(root, []string{rel}, graph.RevCommit(commit))
	if err != nil {
		t.Fatal(err)
	}
	s := graph.NewStore()
	apply(s, recs)
	return s
}

// saved writes s as dir/name's index at commit under rid.
func saved(t *testing.T, dir, name, rid, commit string, s *graph.Store) {
	t.Helper()
	if err := graph.SaveFile(filepath.Join(dir, name), s, graph.Header{Repo: rid, Rev: graph.HeaderRev{Commit: commit}}); err != nil {
		t.Fatal(err)
	}
}

// joinWeb joins web's store under dir's workspace, at webCommit.
func joinWeb(t *testing.T, dir string, web *graph.Store) graph.Rev {
	t.Helper()
	rev := graph.RevCommit(webCommit)
	if left, err := joinWorkspace(web, filepath.Join(dir, "web"), webRID, rev); err != nil || len(left) != 0 {
		t.Fatalf("left %v, err %v", left, err)
	}
	return rev
}

// ends is the edges of preds into to, each as "src pred".
func ends(s *graph.Store, rev graph.Rev, to graph.ID, preds ...graph.Pred) []string {
	var out []string
	for _, e := range s.In(to, rev, preds...) {
		out = append(out, string(e.Src)+" "+string(e.Pred))
	}
	return out
}

func sameLines(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s:\n got %s\nwant %s", what, strings.Join(got, "\n     "), strings.Join(want, "\n     "))
	}
}

// records is every record of s at rev, one line each, for a comparison of
// two stores.
func records(s *graph.Store, rev graph.Rev) []string {
	var out []string
	for _, n := range s.Nodes(rev) {
		out = append(out, string(n.ID)+" "+n.Kind+" "+string(n.Status)+" "+n.Attrs["repo"]+" "+n.Attrs["name"])
	}
	for _, e := range s.Edges(rev) {
		out = append(out, string(e.Src)+" "+string(e.Pred)+" "+string(e.Dst)+" "+strings.Join(e.Prov.Evidence, ","))
	}
	return out
}

// TestContract_ScopeJoin (AC-M6.3, R16): a caller in web and the route in
// api meet at one contract node under a declared component, from either
// repository's side; the same two repositories with no declaration do not
// meet, whatever their routes are called.
func TestContract_ScopeJoin(t *testing.T) {
	for _, c := range []struct {
		name, workspace  string
		wantWeb, wantAPI []string // the ends each index holds of the route
	}{
		{"declared", declaring(compAPI),
			[]string{"g:" + apiRID + "#file:svc/routes.ts exposes", "sym:ts:app:func:client.enter consumes"},
			[]string{"file:svc/routes.ts exposes", "g:" + webRID + "#sym:ts:app:func:client.enter consumes"}},
		{"listed, no service map", declaring(""), nil, nil},
		{"no workspace", "", nil, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := twoRepos(t, c.workspace)
			api := readTS(t, dir, "api", "a1", "svc/routes.ts", apiTS)
			web := readTS(t, dir, "web", webCommit, "app/client.ts", webTS)
			saved(t, dir, "api", apiRID, "a1", api)
			saved(t, dir, "web", webRID, webCommit, web)
			for _, side := range []struct {
				name, rid, commit string
				s                 *graph.Store
				want              []string
			}{{"web", webRID, webCommit, web, c.wantWeb}, {"api", apiRID, "a1", api, c.wantAPI}} {
				rev := graph.RevCommit(side.commit)
				before := records(side.s, rev)
				left, err := joinWorkspace(side.s, filepath.Join(dir, side.name), side.rid, rev)
				if err != nil || len(left) != 0 {
					t.Fatalf("%s: left %v, err %v", side.name, left, err)
				}
				sameLines(t, side.name+"'s ends", ends(side.s, rev, theRoute), side.want)
				if side.want == nil {
					sameLines(t, side.name+", undeclared, is as it was", records(side.s, rev), before)
				}
			}
		})
	}
}

// TestContract_JoinIsNeverCertain: a joined end is read at this
// repository's revision, names the declaration, the index it came from and
// its commit, and is never certain, so no obligation is written from
// another repository's index, which can be behind its code. The foreign
// node says what it is.
func TestContract_JoinIsNeverCertain(t *testing.T) {
	dir := twoRepos(t, declaring(compAPI))
	saved(t, dir, "api", apiRID, "a1", readTS(t, dir, "api", "a1", "svc/routes.ts", apiTS))
	web := readTS(t, dir, "web", webCommit, "app/client.ts", webTS)
	rev := joinWeb(t, dir, web)
	src := graph.GlobalID(apiRID, "file:svc/routes.ts")
	e, ok := web.Edge(src, graph.Exposes, theRoute, rev)
	if !ok || e.Certain || e.Attrs["line"] != "2" || !slices.Equal(e.Prov.Evidence, []string{WorkspaceFile + "#comp:api", apiRID + "@a1"}) {
		t.Errorf("the exposer's edge = %+v, %v", e, ok)
	}
	n, ok := web.Node(src, rev)
	if !ok || n.Kind != ForeignKind || n.Attrs["repo"] != apiRID || n.Attrs["name"] != "svc/routes.ts" || n.Attrs["file"] != "svc/routes.ts" {
		t.Errorf("the foreign node = %+v, %v", n, ok)
	}
	if n, ok := web.Node(theRoute, rev); !ok || n.Status != graph.Asserted {
		t.Errorf("a contract with a known exposer is asserted: %+v, %v", n, ok)
	}
	if n, ok := web.Node("contract:http:?:POST:/v1/login", rev); ok {
		t.Errorf("the unknown-scope node no edge ends at any more is still there: %+v", n)
	}
}

// TestContract_ABaseBindsOnlyItsOwn: two callers of one route path, one
// through the declared base and one through another, end at two nodes: the
// declared one joins, the other stays under the unknown scope.
func TestContract_ABaseBindsOnlyItsOwn(t *testing.T) {
	dir := twoRepos(t, declaring(compAPI))
	saved(t, dir, "api", apiRID, "a1", readTS(t, dir, "api", "a1", "svc/routes.ts", apiTS))
	web := readTS(t, dir, "web", webCommit, "app/client.ts",
		webTS+"export function other() {\n  return fetch(OTHER_URL + '/v1/login', { method: 'POST' })\n}\n")
	rev := joinWeb(t, dir, web)
	sameLines(t, "callers of the declared component", ends(web, rev, theRoute, graph.Consumes),
		[]string{"sym:ts:app:func:client.enter consumes"})
	sameLines(t, "callers through another base", ends(web, rev, "contract:http:?:POST:/v1/login"),
		[]string{"sym:ts:app:func:client.other consumes"})
}

// TestContract_NoExposerIsUnresolved: a caller bound to a component whose
// index serves no such route names the component and stays unresolved: the
// route is not known to be there.
func TestContract_NoExposerIsUnresolved(t *testing.T) {
	dir := twoRepos(t, declaring(compAPI))
	saved(t, dir, "api", apiRID, "a1", readTS(t, dir, "api", "a1", "svc/routes.ts", "router.get('/v1/me', me)\n"))
	web := readTS(t, dir, "web", webCommit, "app/client.ts", webTS)
	rev := joinWeb(t, dir, web)
	if n, ok := web.Node(theRoute, rev); !ok || n.Status != graph.Unresolved {
		t.Errorf("the contract = %+v, %v; want unresolved", n, ok)
	}
}

// TestContract_Events: a publisher in api and a subscriber in web meet
// under a declared broker, and two subscribers with no publisher do not
// bring each other in: neither is reached by a change in the other.
func TestContract_Events(t *testing.T) {
	broker := `"broker:bus": {"in": [{"repo": "` + apiRID + `"}, {"repo": "` + webRID + `"}]}`
	sub := "export function on() {\n  bus.subscribe('user.created', f)\n}\n"
	for _, c := range []struct {
		name, api string
		want      []string
	}{
		{"publisher", "export function send() {\n  bus.publish('user.created', u)\n}\n",
			[]string{"g:" + apiRID + "#sym:ts:svc:func:ev.send publishes", "sym:ts:app:func:ev.on subscribes"}},
		{"subscriber", sub, []string{"sym:ts:app:func:ev.on subscribes"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := twoRepos(t, declaring(broker))
			saved(t, dir, "api", apiRID, "a1", readTS(t, dir, "api", "a1", "svc/ev.ts", c.api))
			web := readTS(t, dir, "web", webCommit, "app/ev.ts", sub)
			rev := joinWeb(t, dir, web)
			sameLines(t, "ends of the event", ends(web, rev, "contract:event:broker:bus:user.created"), c.want)
		})
	}
}

// pyRepo writes one Python file into dir/name and is its configuration.
func pyRepo(t *testing.T, dir, name, text string) Config {
	t.Helper()
	put(t, filepath.Join(dir, name, "app", "store.py"), text)
	return Config{Units: []Unit{{Path: "app", ModRoot: ".", Modules: []string{"app"}, Lang: pylite.Lang}}}
}

// buildBoth builds api, whose store writes users, and saves its index,
// then builds web, whose store reads users, and is web's.
func buildBoth(t *testing.T, workspace string) Result {
	t.Helper()
	dir := twoRepos(t, workspace)
	api, err := Build(filepath.Join(dir, "api"), "a1",
		pyRepo(t, dir, "api", "def add(db):\n    db.execute(\"INSERT INTO users (id) VALUES (1)\")\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := graph.SaveFile(filepath.Join(dir, "api"), api.Store, api.Header); err != nil {
		t.Fatal(err)
	}
	web, err := Build(filepath.Join(dir, "web"), webCommit,
		pyRepo(t, dir, "web", "def get(db):\n    return db.execute(\"SELECT id FROM users\")\n"))
	if err != nil {
		t.Fatal(err)
	}
	return web
}

// TestBuild_JoinsATableUnderADeclaredDatabase (AC-M6.3, B2): Build runs the
// join. Two repositories that both name a table users share nothing until a
// database they are both in is declared; then the writer in api is an end
// of web's table, and is not certain though api's own index holds it so.
func TestBuild_JoinsATableUnderADeclaredDatabase(t *testing.T) {
	rev := graph.RevCommit(webCommit)
	own := "sym:py:app:func:app.store.get reads"
	joined := buildBoth(t, declaring(dbMain)).Store
	writer := graph.GlobalID(apiRID, "sym:py:app:func:app.store.add")
	sameLines(t, "users, one database declared", ends(joined, rev, "tbl:users", graph.Reads, graph.Writes),
		[]string{string(writer) + " writes", own})
	mine, _ := joined.Edge("sym:py:app:func:app.store.get", graph.Reads, "tbl:users", rev)
	if e, ok := joined.Edge(writer, graph.Writes, "tbl:users", rev); !ok || !mine.Certain || e.Certain || e.Conf >= graph.CertainConf {
		t.Errorf("the writer's edge is certain %v at %v and this repository's own %v; want only the own", e.Certain, e.Conf, mine.Certain)
	}
	sameLines(t, "users, no workspace", ends(buildBoth(t, "").Store, rev, "tbl:users", graph.Reads, graph.Writes), []string{own})
	sameLines(t, "users, no database declared", ends(buildBoth(t, declaring(compAPI)).Store, rev, "tbl:users", graph.Reads, graph.Writes), []string{own})
}

// TestJoin_Twice: joining a joined store changes nothing, and a joined
// sibling hands on none of the ends it took from this repository, so the
// two can be indexed in any order and any number of times. An end the
// sibling no longer has goes at the next join.
func TestJoin_Twice(t *testing.T) {
	dir := twoRepos(t, declaring(compAPI+","+dbMain))
	api := readTS(t, dir, "api", "a1", "svc/routes.ts", apiTS+"export function add() {\n  db.query('INSERT INTO users (id) VALUES (1)')\n}\n")
	web := readTS(t, dir, "web", webCommit, "app/client.ts", webTS+"export function get() {\n  db.query('SELECT id FROM users')\n}\n")
	saved(t, dir, "api", apiRID, "a1", api)
	saved(t, dir, "web", webRID, webCommit, web)
	rev := joinWeb(t, dir, web)
	once := records(web, rev)
	if len(ends(web, rev, theRoute)) != 2 {
		t.Fatalf("the premise: the route has both its ends: %v", once)
	}
	saved(t, dir, "web", webRID, webCommit, web)
	if _, err := joinWorkspace(api, filepath.Join(dir, "api"), apiRID, graph.RevCommit("a1")); err != nil {
		t.Fatal(err)
	}
	sameLines(t, "the table in the sibling, which had none of its own ends back", ends(api, graph.RevCommit("a1"), "tbl:users"),
		[]string{"g:" + webRID + "#sym:ts:app:func:client.get reads", "sym:ts:svc:func:routes.add writes"})
	saved(t, dir, "api", apiRID, "a1", api)
	joinWeb(t, dir, web)
	sameLines(t, "joined again after the sibling was", records(web, rev), once)
	saved(t, dir, "api", apiRID, "a2", readTS(t, dir, "api", "a2", "svc/routes.ts", "router.get('/v1/me', me)\n"))
	joinWeb(t, dir, web)
	sameLines(t, "joined after the sibling stopped serving the route", ends(web, rev, theRoute),
		[]string{"sym:ts:app:func:client.enter consumes"})
	if n, ok := web.Node(theRoute, rev); !ok || n.Status != graph.Unresolved {
		t.Errorf("the route nothing serves any more = %+v, %v; want unresolved", n, ok)
	}
	if n, ok := web.Node(graph.GlobalID(apiRID, "file:svc/routes.ts"), rev); ok {
		t.Errorf("the node of an end that is gone is still there: %+v", n)
	}
}

// TestJoin_ASiblingNotReadIsNamed: a listed repository with no index, or
// one whose index is another repository's, is left out by name, its path
// from the root and why, in the result and in the header, and the build
// goes on without it.
func TestJoin_ASiblingNotReadIsNamed(t *testing.T) {
	for _, c := range []struct {
		name, why string
		sibling   func(t *testing.T, dir string)
	}{
		{"no index", "it has no index; run rashomon graph index there", func(*testing.T, string) {}},
		{"another repository's", "its index is of host.example/x/y, and the workspace says " + apiRID, func(t *testing.T, dir string) {
			saved(t, dir, "api", "host.example/x/y", "a1", graph.NewStore())
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := twoRepos(t, declaring(dbMain))
			c.sibling(t, dir)
			r, err := Build(filepath.Join(dir, "web"), webCommit, pyRepo(t, dir, "web", "def get(db):\n    pass\n"))
			if err != nil {
				t.Fatal(err)
			}
			want := []graph.LeftDir{{Path: "../api", Why: c.why}}
			if !slices.Equal(r.Left, want) || r.Header.LeftOut != 1 || !slices.Equal(r.Header.LeftOutDirs, want) {
				t.Errorf("left %+v, header %d %+v; want %+v", r.Left, r.Header.LeftOut, r.Header.LeftOutDirs, want)
			}
		})
	}
}

// TestJoin_AnAliasNamesARepository: an index written under an id the
// repository had before it had an origin joins under the id the workspace's
// aliases give it.
func TestJoin_AnAliasNamesARepository(t *testing.T) {
	dir := twoRepos(t, strings.TrimSuffix(declaring(compAPI), "}")+`, "aliases": {"path:0a": "`+apiRID+`"}}`)
	saved(t, dir, "api", "path:0a", "a1", readTS(t, dir, "api", "a1", "svc/routes.ts", apiTS))
	web := readTS(t, dir, "web", webCommit, "app/client.ts", webTS)
	rev := joinWeb(t, dir, web)
	sameLines(t, "exposers", ends(web, rev, theRoute, graph.Exposes), []string{"g:" + apiRID + "#file:svc/routes.ts exposes"})
}

// TestJoin_ARootUnderAnotherIDIsRefused: a workspace that lists this
// directory under an id that is not this repository's is an error naming
// both, since a join under either would be another repository's.
func TestJoin_ARootUnderAnotherIDIsRefused(t *testing.T) {
	const old = "host.example/org/old"
	dir := twoRepos(t, strings.ReplaceAll(declaring(compAPI), webRID, old))
	_, err := joinWorkspace(graph.NewStore(), filepath.Join(dir, "web"), webRID, graph.RevCommit(webCommit))
	if err == nil || !strings.Contains(err.Error(), old) || !strings.Contains(err.Error(), webRID) {
		t.Errorf("err = %v; want both ids", err)
	}
}
