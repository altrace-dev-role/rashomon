package graphview

import (
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/altrace-ai/rashomon/internal/gad"
	"github.com/altrace-ai/rashomon/internal/graph"
	"github.com/altrace-ai/rashomon/internal/ui/pagetext"
)

// The most of each kind one unit's card holds. What is over is counted.
const (
	maxSymbols   = 4
	maxContracts = 6
	maxNear      = 6
	maxFar       = 4
	maxHotspots  = 3
)

// Around is what the index holds about one unit, for the page's layered view.
type Around struct {
	TopSymbols []Symbol   `json:"topSymbols,omitempty"`
	Contracts  []Contract `json:"contracts,omitempty"`
	// MoreContracts is how many contracts are over what Contracts holds.
	MoreContracts int    `json:"moreContracts,omitempty"`
	Gates         []Gate `json:"gates,omitempty"`
	// FanIn is how many units call this one directly, FanOut how many it
	// calls. Upstream and Downstream name the most called of each, and Far
	// some of the units that depend on it only through others, FarCount of
	// them in all.
	FanIn      int      `json:"fanIn"`
	FanOut     int      `json:"fanOut"`
	Upstream   []string `json:"upstream,omitempty"`
	Downstream []string `json:"downstream,omitempty"`
	Far        []string `json:"far,omitempty"`
	FarCount   int      `json:"farCount,omitempty"`
}

// Symbol is one function, method or type of a unit, how many others call it,
// and how many of those are in other units, whom a change to it reaches.
type Symbol struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Callers int    `json:"callers"`
	Outside int    `json:"outside"`
	Unit    string `json:"unit,omitempty"` // set where symbols of several units are listed
}

// Contract is one thing a unit offers or shares outside its own code.
type Contract struct {
	Kind string `json:"kind"` // "route", "table" or "topic"
	Name string `json:"name"`
	How  string `json:"how"` // "serves", "reads", "writes", "publishes", "subscribes"
}

// Gate is one command that checks the project.
type Gate struct {
	Command string `json:"command"`
	// From is the file that names the command. Declared is whether the
	// project itself does, where a convention is a guess.
	From     string `json:"from"`
	Declared bool   `json:"declared"`
	// Dir is the directory whose units the command checks, "" for all.
	Dir string `json:"-"`
}

// Hotspot is one of the units most others call.
type Hotspot struct {
	Path  string `json:"path"`
	Label string `json:"label"`
	FanIn int    `json:"fanIn"`
	Reach int    `json:"reach"`
}

// Summary is what the code alone shows.
type Summary struct {
	GAD      gad.Kind  `json:"gad"`
	Units    int       `json:"units"` // production units
	Tests    int       `json:"tests"` // units of tests, fixtures and examples
	Calls    int       `json:"calls"` // pairs of production units, one calling the other
	Routes   int       `json:"routes"`
	Tables   int       `json:"tables"`
	Topics   int       `json:"topics"`
	Hotspots []Hotspot `json:"hotspots"`
}

// Facts is what an index holds about its units beyond who calls whom.
type Facts struct {
	deps      Deps
	symbols   map[string][]Symbol
	contracts map[string][]Contract
}

// FactsOf reads the symbols and the contracts of each unit of g at rev.
func FactsOf(g *graph.Store, rev graph.Rev, d Deps) Facts {
	f := Facts{deps: d, symbols: map[string][]Symbol{}, contracts: map[string][]Contract{}}
	if g == nil {
		return f
	}
	holder := fileHolder(g, rev, d)
	calls, outside := map[graph.ID]int{}, map[graph.ID]int{}
	seen := map[string]map[Contract]bool{}
	for _, e := range g.Edges(rev) {
		if e.Pred == graph.Calls && e.Src != e.Dst {
			calls[e.Dst]++
			from, _ := holder(e.Src)
			if to, _ := UnitOfID(e.Dst); from != to {
				outside[e.Dst]++
			}
			continue
		}
		c, ok := contractOf(e)
		u, in := holder(e.Src)
		if !ok || !in {
			continue
		}
		if seen[u] == nil {
			seen[u] = map[Contract]bool{}
		}
		if !seen[u][c] {
			seen[u][c] = true
			f.contracts[u] = append(f.contracts[u], c)
		}
	}
	for _, n := range g.Nodes(rev) {
		parts := strings.SplitN(string(n.ID), ":", 5) // sym:<lang>:<unit>:<kind>:<name>
		if len(parts) == 5 && parts[0] == "sym" {
			f.symbols[parts[2]] = append(f.symbols[parts[2]], Symbol{Name: pagetext.Clean(parts[4], 60), Kind: pagetext.Clean(parts[3], 12), Callers: calls[n.ID], Outside: outside[n.ID]})
		}
	}
	for u := range f.symbols {
		byCallers(f.symbols[u])
	}
	for u := range f.contracts {
		sort.SliceStable(f.contracts[u], func(i, j int) bool {
			a, b := f.contracts[u][i], f.contracts[u][j]
			if a.Kind != b.Kind {
				return a.Kind < b.Kind
			}
			return a.Name+a.How < b.Name+b.How
		})
	}
	return f
}

// byCallers puts first the symbols a change to travels furthest from: those
// called most from other units, then those called most.
func byCallers(ss []Symbol) {
	sort.SliceStable(ss, func(i, j int) bool {
		if ss[i].Outside != ss[j].Outside {
			return ss[i].Outside > ss[j].Outside
		}
		if ss[i].Callers != ss[j].Callers {
			return ss[i].Callers > ss[j].Callers
		}
		return ss[i].Name < ss[j].Name
	})
}

// fileHolder maps a record source to its declared unit (preferring unit:/sym:
// nodes over bare file directories so single-unit repos keep file-level
// contracts and calls on ".").
func fileHolder(g *graph.Store, rev graph.Rev, d Deps) func(graph.ID) (string, bool) {
	declared := map[string]bool{}
	for _, n := range g.Nodes(rev) {
		id := string(n.ID)
		if strings.HasPrefix(id, "unit:") || strings.HasPrefix(id, "sym:") {
			if u, ok := UnitOfID(n.ID); ok {
				declared[u] = true
			}
		}
	}
	return func(id graph.ID) (string, bool) {
		if rel, ok := strings.CutPrefix(string(id), "file:"); ok {
			for dir := path.Dir(rel); dir != "." && dir != "/"; dir = path.Dir(dir) {
				if declared[dir] {
					return dir, true
				}
			}
			if declared["."] {
				return ".", true
			}
			return d.UnitFor(rel), true
		}
		return UnitOfID(id)
	}
}

// contractOf is the contract an edge says its source offers or shares. A route
// only a test or a benchmark serves is none, and a request the code makes of
// another service is not its own.
func contractOf(e graph.Edge) (Contract, bool) {
	how := ""
	switch e.Pred {
	case graph.Exposes:
		how = "serves"
	case graph.Reads:
		how = "reads"
	case graph.Writes:
		how = "writes"
	case graph.Publishes:
		how = "publishes"
	case graph.Subscribes:
		how = "subscribes"
	}
	if how == "" || e.Attrs["scope"] != "" {
		return Contract{}, false
	}
	if name, ok := strings.CutPrefix(string(e.Dst), "tbl:"); ok {
		return Contract{Kind: "table", Name: pagetext.Clean(name, 60), How: how}, name != ""
	}
	parts := strings.SplitN(string(e.Dst), ":", 4) // contract:<kind>:<scope>:<name>
	if len(parts) < 4 || parts[0] != "contract" || e.Pred == graph.Reads || e.Pred == graph.Writes {
		return Contract{}, false
	}
	name := parts[3]
	if parts[2] != graph.UnknownScope { // a scope is an id of two parts, comp:<unit>
		_, name, _ = strings.Cut(name, ":")
	}
	kind := "topic"
	if e.Pred == graph.Exposes {
		kind = "route"
		method, path, _ := strings.Cut(name, ":") // GET:/orders
		name = strings.TrimSpace(method + " " + path)
	}
	return Contract{Kind: kind, Name: pagetext.Clean(name, 60), How: how}, name != ""
}

// around is what the page's layered view shows of u.
func (f Facts) around(u string, gates []Gate) Around {
	d := f.deps
	a := Around{FanIn: len(d.Callers[u]), FanOut: len(d.Callees[u]),
		Upstream: d.near(d.Callers[u], maxNear), Downstream: d.near(d.Callees[u], maxNear)}
	a.TopSymbols = slices.Clone(first(f.symbols[u], maxSymbols))
	a.Contracts = first(f.contracts[u], maxContracts)
	a.MoreContracts = len(f.contracts[u]) - len(a.Contracts)
	far := d.Reach(u)
	for c := range d.Callers[u] {
		delete(far, c)
	}
	a.Far, a.FarCount = d.near(far, maxFar), len(far)
	for _, g := range gates {
		if g.Dir == "" || u == g.Dir || strings.HasPrefix(u, g.Dir+"/") {
			a.Gates = append(a.Gates, g)
		}
	}
	return a
}

// near is n of the units of set: those that are no test's first, and of each
// the ones most units call.
func (d Deps) near(set map[string]bool, n int) []string {
	all := sorted(set)
	sort.SliceStable(all, func(i, j int) bool {
		if a, b := IsTest(all[i]), IsTest(all[j]); a != b {
			return b
		}
		return len(d.Callers[all[i]]) > len(d.Callers[all[j]])
	})
	return first(all, n)
}

func first[T any](s []T, n int) []T { return s[:min(len(s), n)] }

// Summary counts what the index holds, the tests' units apart. Where every
// unit is a test's, they are the project and are counted as it.
func (f Facts) Summary() *Summary {
	d := f.deps
	apart := d.production()
	s := &Summary{GAD: gad.KindG, Hotspots: []Hotspot{}}
	kinds := map[string]map[string]bool{"route": {}, "table": {}, "topic": {}}
	for u := range d.Units {
		if apart && IsTest(u) {
			s.Tests++
			continue
		}
		s.Units++
		for c := range d.Callees[u] {
			if !apart || !IsTest(c) {
				s.Calls++
			}
		}
		for _, c := range f.contracts[u] {
			at := c.Name
			if c.Kind == "route" {
				at = u + " " + at // two services may each serve GET /health
			}
			kinds[c.Kind][at] = true
		}
	}
	s.Routes, s.Tables, s.Topics = len(kinds["route"]), len(kinds["table"]), len(kinds["topic"])
	for _, u := range d.byFanIn() {
		if len(s.Hotspots) == maxHotspots || len(d.Callers[u]) == 0 {
			break
		}
		if !apart || !IsTest(u) {
			s.Hotspots = append(s.Hotspots, Hotspot{Path: u, Label: unitLabel(u), FanIn: len(d.Callers[u]), Reach: len(d.Reach(u))})
		}
	}
	return s
}

// TopSymbols is the n symbols of production units that most others call, each
// with its unit.
func (f Facts) TopSymbols(n int) []Symbol {
	apart := f.deps.production()
	var all []Symbol
	for u, ss := range f.symbols {
		if apart && IsTest(u) {
			continue
		}
		for _, s := range first(ss, n) {
			if s.Callers > 0 {
				s.Unit = unitLabel(u)
				all = append(all, s)
			}
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].Unit+all[i].Name < all[j].Unit+all[j].Name })
	byCallers(all)
	return slices.Clone(first(all, n))
}

// Contracts is every contract of a kind that production units hold, by name,
// each named once.
func (f Facts) Contracts(kind string) []string {
	apart := f.deps.production()
	names := map[string]bool{}
	for u, cs := range f.contracts {
		for _, c := range cs {
			if c.Kind == kind && (!apart || !IsTest(u)) {
				names[c.Name] = true
			}
		}
	}
	return sorted(names)
}
