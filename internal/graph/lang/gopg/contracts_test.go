package gopg

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// contractLines is the contracts of the body of one function, as pred name.
func contractLines(t *testing.T, body string) string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "a.go", "package a\nfunc f() {\n"+body+"\n}\n", 0)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, c := range contractsOf(fset, f.Decls[0].(*ast.FuncDecl)) {
		out = append(out, string(c.pred)+" "+c.name)
	}
	return strings.Join(out, ", ")
}

// TestVD3a_WhatALiteralSays: a call that gives a literal path a handler sets
// a route, under the group it is in, and a Publish or a Subscribe names an
// event; a request, a lookup and a computed name are none of these.
func TestVD3a_WhatALiteralSays(t *testing.T) {
	for _, c := range []struct{ why, body, want string }{
		{"HandleFunc", `mux.HandleFunc("/a/{id}", h)`, "exposes GET:/a/{}"},
		{"a pattern with its method", `http.HandleFunc("POST /a", h); mux.Handle("DELETE  /b", h)`, "exposes POST:/a, exposes DELETE:/b"},
		{"each method", `r.Get("/a", h); r.Post("/b", h); r.Put("/c", h); r.Delete("/d", h); r.PATCH("/e", h)`,
			"exposes GET:/a, exposes POST:/b, exposes PUT:/c, exposes DELETE:/d, exposes PATCH:/e"},
		{"a route around others", `r.Route("/v1/", func(r R) { r.Get("/a", h); r.Route("/x", func(r R) { r.Post("/b", h) }) }); r.Get("/c", h)`,
			"exposes GET:/v1/a, exposes POST:/v1/x/b, exposes GET:/c"},
		{"a group by name", `api := r.Group("/api"); v := api.Group("/v1"); v.GET("/a", h); api.GET("/b", h); r.GET("/c", h)`,
			"exposes GET:/api/v1/a, exposes GET:/api/b, exposes GET:/c"},
		{"a request and a lookup set no route", `c.Get("/a"); httpClient.Post("/a", x, y); s.client.Get("/a", h); c.Put("/k", "v")`, ""},
		{"what is no path", `r.Get("a", h); r.Get(p, h); r.Get("/a b", h); r.Get("/a?k=v", h); r.Get("/a"+b, h)`, ""},
		{"events", `b.Publish("order.paid", x); b.Subscribe("order.paid", f)`, "publishes order.paid, subscribes order.paid"},
		{"what is no event", `b.Publish(ctx, "x"); b.Publish("two words"); b.Publish(""); Publish("x")`, ""},
	} {
		if got := contractLines(t, c.body); got != c.want {
			t.Errorf("%s: got %q, want %q", c.why, got, c.want)
		}
	}
}

const contractSrc = `package svc

import "net/http"

type api struct{}

func (a *api) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /a", nil)
	mux.HandleFunc("GET /a", nil)
}

func init() { http.HandleFunc("/top", nil) }

func pay(b bus) { b.Publish("paid", 1) }
`

// contractEdges is the contract edges of recs as src pred dst at their
// lines, each node's status checked against the side it is on.
func contractEdges(t *testing.T, recs []graph.Record) map[string]string {
	t.Helper()
	got := map[string]string{}
	for _, r := range recs {
		if e := r.Edge; e != nil && strings.HasPrefix(string(e.Dst), "contract:") {
			k := string(e.Src) + " " + string(e.Pred) + " " + string(e.Dst)
			if _, twice := got[k]; twice || e.Conf >= graph.CertainConf || e.Prov.Extractor != srcProv.Extractor {
				t.Errorf("%s: twice %v, conf %v, from %+v", k, twice, e.Conf, e.Prov)
			}
			got[k] = e.Attrs["line"]
		}
		if n := r.Node; n != nil && n.Kind == "contract" && (n.Status == graph.Unresolved) != strings.HasPrefix(string(n.ID), "contract:event:?:") {
			t.Errorf("%s has status %q", n.ID, n.Status)
		}
	}
	return got
}

// TestVD3b_TheSourceWritesContracts: with no sync, each contract is of the
// function that holds it, and of the file for an init, which has no symbol.
func TestVD3b_TheSourceWritesContracts(t *testing.T) {
	root := plant(t, map[string]string{"go.mod": "module example.test/m\n", "svc/a.go": contractSrc,
		"svc/a_test.go": "package svc\nfunc h(m mux) { m.HandleFunc(\"/test\", nil) }\n"})
	recs, err := Resolver{}.ExtractInProcess(root, goFiles(t, root), graph.RevCommit("c1"))
	if err != nil {
		t.Fatal(err)
	}
	wantContracts(t, contractEdges(t, recs), map[string]string{
		"sym:go:svc:method:api.routes exposes contract:http:comp:svc:GET:/a": "8",
		"file:svc/a.go exposes contract:http:comp:svc:GET:/top":              "12",
		"sym:go:svc:func:pay publishes contract:event:?:paid":                "14",
	})
}

// TestVD3c_ASyncWritesContractsToo: pgraph records none, so with a sync they
// are read from the kept files, and the first record stays pgraph's.
func TestVD3c_ASyncWritesContractsToo(t *testing.T) {
	root := unsynced(t)
	if err := os.CopyFS(filepath.Join(root, ".pgraph"), os.DirFS(filepath.Join(shapes(t), ".pgraph"))); err != nil {
		t.Fatal(err)
	}
	const rel = "app/app.go"
	b, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	b = append(b, "\nfunc serve(m interface{ HandleFunc(string, any) }) { m.HandleFunc(\"/late\", nil) }\n"...)
	if err := os.WriteFile(filepath.Join(root, rel), b, 0o600); err != nil {
		t.Fatal(err)
	}
	const edge = "sym:go:app:func:serve exposes contract:http:comp:app:GET:/late"
	for _, c := range []struct {
		files []string
		want  bool
	}{{nil, true}, {[]string{rel}, true}, {[]string{"shape/shape.go"}, false}} {
		recs, err := Resolver{}.Extract(root, c.files, graph.RevCommit("c1"))
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := contractEdges(t, recs)[edge]; ok != c.want {
			t.Errorf("of the files %v: the route is written %v, want %v", c.files, ok, c.want)
		}
		if len(recs) > 0 && (recs[0].Node == nil || recs[0].Node.Prov.Extractor != prov.Extractor) {
			t.Errorf("of the files %v: the first record is %+v, not pgraph's", c.files, recs[0])
		}
	}
}

func wantContracts(t *testing.T, got, want map[string]string) {
	t.Helper()
	for k, line := range want {
		if got[k] != line {
			t.Errorf("%s at line %q, want %s", k, got[k], line)
		}
	}
	if len(got) != len(want) {
		t.Errorf("edges %v, want %v", got, want)
	}
}
