package gopg

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/rootio"
)

const (
	// contractConf is the confidence of a route or an event: the shape of a
	// call says it and no type confirms it, so none is certain
	// (graph.CertainConf).
	contractConf = 0.7
	// maxContractName is the most bytes a path or a topic kept may hold.
	maxContractName = 256
)

// srcContract is one end of a contract a function holds: a route it sets, by
// its canonical name, or an event it publishes or takes, by its topic.
type srcContract struct {
	kind, name string
	pred       graph.Pred
	line       int
}

// contractWalk reads one function's body for its contracts. under is the
// path the routes set on each name start with.
type contractWalk struct {
	fset  *token.FileSet
	under map[string]string
	found []srcContract
}

// contractsOf is the contracts the string literals in d's body name: the
// path of a call that sets a route with a handler, and the topic of a
// Publish or a Subscribe. A path or a topic that is no literal is left out.
func contractsOf(fset *token.FileSet, d *ast.FuncDecl) []srcContract {
	if d.Body == nil {
		return nil
	}
	w := &contractWalk{fset: fset, under: map[string]string{}}
	w.walk(d.Body, "")
	return w.found
}

// walk reads n under the path within. The body a Route call is given is read
// under that route's path, and not again under this one.
func (w *contractWalk) walk(n ast.Node, within string) {
	ast.Inspect(n, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			w.group(x, within)
		case *ast.CallExpr:
			sel, ok := x.Fun.(*ast.SelectorExpr)
			if !ok || len(x.Args) == 0 {
				return true
			}
			text, ok := literal(x.Args[0])
			if !ok {
				return true
			}
			if body, ok := x.Args[len(x.Args)-1].(*ast.FuncLit); ok && sel.Sel.Name == "Route" && len(x.Args) == 2 {
				w.walk(sel.X, within)
				w.walk(body.Body, within+w.prefix(sel.X)+strings.TrimSuffix(text, "/"))
				return false
			}
			w.call(x, sel, text, within)
		}
		return true
	})
}

// group enters the path of a group of routes a name is given, as api in
// api := r.Group("/api").
func (w *contractWalk) group(a *ast.AssignStmt, within string) {
	if len(a.Lhs) != 1 || len(a.Rhs) != 1 {
		return
	}
	id, ok := a.Lhs[0].(*ast.Ident)
	if !ok {
		return
	}
	delete(w.under, id.Name)
	c, ok := a.Rhs[0].(*ast.CallExpr)
	if !ok || len(c.Args) == 0 {
		return
	}
	if sel, ok := c.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Group" {
		if text, ok := literal(c.Args[0]); ok {
			w.under[id.Name] = w.prefix(sel.X) + strings.TrimSuffix(text, "/")
		}
	}
}

// prefix is the path the routes set on e start with, "" for one no group
// gave.
func (w *contractWalk) prefix(e ast.Expr) string {
	if id, ok := e.(*ast.Ident); ok {
		return w.under[id.Name]
	}
	return ""
}

// call reads one call of a method on sel's value whose first argument is the
// literal text. A route is one only with a handler after its path, no string
// and not on a client, whose Get and Post are requests. HandleFunc and Handle
// serve the method their pattern starts with (net/http), and with none every
// method, of which GET is the one written.
func (w *contractWalk) call(c *ast.CallExpr, sel *ast.SelectorExpr, text, within string) {
	name := sel.Sel.Name
	line := w.fset.Position(c.Args[0].Pos()).Line
	switch name {
	case "Publish", "Subscribe":
		if topicName(text) {
			pred := graph.Publishes
			if name == "Subscribe" {
				pred = graph.Subscribes
			}
			w.found = append(w.found, srcContract{"event", text, pred, line})
		}
		return
	}
	verb := routeVerb(name)
	if verb == "" || len(c.Args) < 2 || isText(c.Args[1]) || onClient(sel.X) {
		return
	}
	if name == "HandleFunc" || name == "Handle" {
		if m, rest, ok := strings.Cut(text, " "); ok && m != "" && strings.ToUpper(m) == m {
			verb, text = m, strings.TrimLeft(rest, " \t")
		}
	}
	if route := within + w.prefix(sel.X) + text; strings.HasPrefix(text, "/") && len(route) <= maxContractName && !strings.ContainsAny(route, " \t\r\n?#\\") {
		w.found = append(w.found, srcContract{"http", graph.HTTPCanonical(verb, route), graph.Exposes, line})
	}
}

// routeVerb is the method a call of that name sets a route for, "" for a
// name that sets none.
func routeVerb(name string) string {
	switch name {
	case "HandleFunc", "Handle":
		return "GET"
	case "Get", "Post", "Put", "Patch", "Delete", "GET", "POST", "PUT", "PATCH", "DELETE":
		return strings.ToUpper(name)
	}
	return ""
}

// onClient reports whether e's last name is a client's.
func onClient(e ast.Expr) bool {
	name := ""
	switch x := e.(type) {
	case *ast.Ident:
		name = x.Name
	case *ast.SelectorExpr:
		name = x.Sel.Name
	}
	return strings.HasSuffix(strings.ToLower(name), "client")
}

// literal is the text of e where e is a string literal.
func literal(e ast.Expr) (string, bool) {
	l, ok := e.(*ast.BasicLit)
	if !ok || l.Kind != token.STRING {
		return "", false
	}
	text, err := strconv.Unquote(l.Value)
	return text, err == nil
}

func isText(e ast.Expr) bool { _, ok := literal(e); return ok }

// topicName reports whether s may be an event's name: one ASCII word of
// letters, digits and marks.
func topicName(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c == '_' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || strings.IndexByte(".:/-", c) >= 0) {
			return false
		}
	}
	return s != "" && len(s) <= maxContractName
}

// contractRecs is the records of the contracts the functions of the file f at
// rel hold, each once from each function: a contract node and an edge at the
// literal's line. A route is under the package that sets it; an event names
// no broker, so it is under graph.UnknownScope, unresolved until a declared
// map joins it.
func contractRecs(fset *token.FileSet, f *ast.File, rel string, rev graph.Rev) []graph.Record {
	dir := path.Dir(rel)
	var out []graph.Record
	seen := map[string]bool{}
	for _, d := range f.Decls {
		d, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		src := graph.FileID(rel) // an init function has no symbol
		if d.Recv != nil && len(d.Recv.List) > 0 {
			if of := recvName(d.Recv.List[0].Type); of != "" {
				src = graph.SymID(Lang, dir, "method", of+"."+d.Name.Name)
			}
		} else if d.Name.Name != "init" && d.Name.Name != "_" {
			src = graph.SymID(Lang, dir, "func", d.Name.Name)
		}
		for _, c := range contractsOf(fset, d) {
			scope, status := graph.UnknownScope, graph.Unresolved
			if c.pred == graph.Exposes {
				scope, status = string(graph.CompID(dir)), ""
			}
			e := graph.Edge{Src: src, Pred: c.pred, Dst: graph.ContractID(c.kind, scope, c.name), Tier: graph.Algorithmic,
				Conf: contractConf, Rev: rev, Prov: srcProv, Attrs: map[string]string{"line": strconv.Itoa(c.line)}}
			if seen[e.Key()] {
				continue
			}
			seen[e.Key()] = true
			out = append(out,
				graph.Record{Node: &graph.Node{ID: e.Dst, Kind: "contract", Tier: graph.Algorithmic, Conf: contractConf, Status: status,
					Rev: rev, Prov: srcProv, Attrs: map[string]string{"ckind": c.kind, "name": c.name}}},
				graph.Record{Edge: &e})
		}
	}
	return out
}

// mayHoldContract reports whether b holds the start of a call contractsOf
// reads, so a file with none is not parsed for it.
func mayHoldContract(b []byte) bool {
	for _, call := range []string{".Handle", ".Get(", ".Post(", ".Put(", ".Patch(", ".Delete(",
		".GET(", ".POST(", ".PUT(", ".PATCH(", ".DELETE(", ".Publish(", ".Subscribe("} {
		if bytes.Contains(b, []byte(call)) {
			return true
		}
	}
	return false
}

// contracts is the contracts of every kept file the sync holds, read from
// the file under root now as its imports are: pgraph records none. A file
// that does not read or parse gives none, and a test's are no service's.
func (m *mapper) contracts(root string) []graph.Record {
	rt, err := os.OpenRoot(root)
	if err != nil {
		return nil
	}
	defer rt.Close() //nolint:errcheck // the root holds only a directory handle
	var files []string
	for _, rels := range m.s.Files {
		for _, rel := range rels {
			if m.keepFile(rel) && !strings.HasSuffix(rel, "_test.go") {
				files = append(files, rel)
			}
		}
	}
	slices.Sort(files)
	var out []graph.Record
	for _, rel := range slices.Compact(files) {
		b, err := rootio.ReadRegular(rt, filepath.FromSlash(rel), maxSourceBytes)
		if err != nil || !mayHoldContract(b) {
			continue
		}
		fset := token.NewFileSet()
		if f, err := parser.ParseFile(fset, rel, b, parser.SkipObjectResolution); err == nil {
			out = append(out, contractRecs(fset, f, rel, m.rev)...)
		}
	}
	return out
}
