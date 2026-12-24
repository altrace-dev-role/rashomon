package treesit

import (
	"path"
	"strconv"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// contractID is the id of the node a contract of a file at at is one end
// of. A route is under the component that serves it, which until a
// workspace names one is the unit by its path; a request names no service
// and an event no broker, so each is under graph.UnknownScope, and only a
// declared map joins it to another repository's.
func contractID(at place, c Contract) graph.ID {
	switch {
	case c.Kind == kindTable:
		return graph.TableID(c.Name)
	case c.Kind == kindEvent:
		return graph.ContractID(kindEvent, graph.UnknownScope, c.Name)
	case c.Pred == graph.Exposes:
		return graph.ContractID(kindHTTP, string(graph.CompID(at.unit)), graph.HTTPCanonical(c.Method, c.Name))
	}
	return graph.ContractID(kindHTTP, graph.UnknownScope, graph.HTTPCanonical(c.Method, c.Name))
}

// consumerBases is what the requests of each route the files consume are
// built from (graph.ConsumerBaseAttr), "" where two are built from
// different ones: one node stands for them all, and a service map would
// bind them all by either.
func consumerBases(files []scanned) map[graph.ID]string {
	out := map[graph.ID]string{}
	for _, s := range files {
		for _, c := range s.f.Contracts {
			if c.Pred != graph.Consumes {
				continue
			}
			id := contractID(s.at, c)
			if was, ok := out[id]; ok && was != c.Base {
				c.Base = ""
			}
			out[id] = c.Base
		}
	}
	return out
}

// confScoped is the confidence of a route served or requested by a test or a
// benchmark: it is written, and is no sign that the program itself does.
const confScoped = 0.3

// routeScope is what the file rel is run for, by the marks tools find such
// files by: "test", "benchmark", or "" for the program's own. The file's
// name says it before a directory does, and the nearest directory before
// one further out.
func routeScope(rel string) string {
	dir, name := path.Split(rel)
	for _, m := range [...]struct{ mark, scope string }{
		{"_test.", "test"}, {".test.", "test"}, {"_spec.", "test"}, {".spec.", "test"},
		{"_bench.", "benchmark"}, {".bench.", "benchmark"},
	} {
		if strings.Contains(name, m.mark) {
			return m.scope
		}
	}
	dirs := strings.Split(dir, "/")
	for k := len(dirs) - 1; k >= 0; k-- {
		switch dirs[k] {
		case "test", "tests", "__tests__":
			return "test"
		case "bench", "benchmarks":
			return "benchmark"
		}
	}
	return ""
}

// contracts writes the contracts and tables of a file, each from the
// function or the method around it, or from the file, at the line of the
// first. A request's edge holds what it is built from, which its node holds
// only where every request of that route is built from the same. A route's
// edge from a test or a benchmark says so, at confScoped.
func (w *writer) contracts(s scanned, bases map[graph.ID]string) {
	around := File{Decls: s.all}
	seen := map[string]bool{}
	scope := routeScope(s.rel)
	for _, c := range s.f.Contracts {
		id, src := contractID(s.at, c), graph.FileID(s.rel)
		if d := around.innermost(c.At, "func", "method"); d >= 0 {
			src = w.r.symbol(w.sp, s.at, s.all[d])
		}
		if key := (graph.Edge{Src: src, Pred: c.Pred, Dst: id}).Key(); seen[key] {
			continue
		} else {
			seen[key] = true
		}
		line := map[string]string{"line": strconv.Itoa(c.Line)}
		if c.Kind == kindTable {
			w.node(id, "table", w.conf, "", map[string]string{"name": c.Name})
			w.edge(src, c.Pred, id, w.conf, line)
			continue
		}
		node, status := map[string]string{"ckind": c.Kind, "name": c.Name}, graph.Status("")
		if c.Pred != graph.Exposes {
			status = graph.Unresolved
		}
		if b := bases[id]; b != "" {
			node[graph.ConsumerBaseAttr] = b
		}
		if c.Pred == graph.Consumes && c.Base != "" {
			line[graph.ConsumerBaseAttr] = c.Base
		}
		conf := confContract
		if scope != "" && (c.Pred == graph.Exposes || c.Pred == graph.Consumes) {
			line["scope"], conf = scope, confScoped
		}
		w.node(id, "contract", confContract, status, node)
		w.edge(src, c.Pred, id, conf, line)
	}
}
