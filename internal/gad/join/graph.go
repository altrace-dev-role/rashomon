// Package join fills a gad.Session from the records the product already
// writes: the spec and the knowledge rows (G), the steer log (A), and the
// hook record's verdicts, the graph's conflicts and the session's episodes
// (D). It converts and decides nothing: which reading wins, and what a break
// means beside a line, is internal/gad's.
//
// It reads values its caller has already read. It opens no file.
package join

import (
	"path"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/engine"
	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/spec"
)

// Graph is the rows a session's graph held, and every name a record may give
// one of them.
type Graph struct {
	repo, rev string
	rows      []gad.Knowledge
	at        map[string]int // a row's id to its place in rows
	// names and gates are what a record may call a row, folded, "" for a name
	// two rows share. A gate's words are a command's, so they have a table of
	// their own and never meet a lesson's id.
	names, gates map[string]string
	// withheld are the rows of declarations that do not bind: an untrusted
	// source's, and the rule a task file implies, which another check judges.
	withheld map[string]bool
	subjects []subject
	spec     *spec.Compiled
}

// NewGraph is an empty graph of the repository repo (its graph id, "" when it
// has none) read at rev.
func NewGraph(repo, rev string) *Graph {
	return &Graph{repo: repo, rev: rev, at: map[string]int{}, names: map[string]string{}, gates: map[string]string{},
		withheld: map[string]bool{}}
}

// subject is the files a row is about.
type subject struct {
	row  string
	rule spec.Rule // Paths and ExcludePaths are its patterns
	// files and dirs are exact: a file a row applies to, and a unit's folder.
	files, dirs []string
}

func (s subject) covers(rel string) bool {
	return s.rule.Covers(rel) || slices.Contains(s.files, rel) || slices.Contains(s.dirs, path.Dir(rel))
}

// Add puts k in the graph, with the names records give it beside its id. A row
// already there keeps what it was first added as.
func (g *Graph) Add(k gad.Knowledge, names ...string) {
	if _, ok := g.at[k.ID]; !ok {
		g.at[k.ID] = len(g.rows)
		g.rows = append(g.rows, k)
	}
	name(g.names, k.ID, k.ID)
	for _, n := range names {
		name(g.names, n, k.ID)
	}
}

// name gives n to row in t, or to no row when another already has it.
func name(t map[string]string, n, row string) {
	n = learn.FoldID(n)
	if have, ok := t[n]; ok && have != row {
		row = ""
	}
	if n != "" {
		t[n] = row
	}
}

// Covering is the rows followed as f says that cover the file rel, in the order
// they were added.
func (g *Graph) Covering(rel string, f gad.Follow) []string {
	var out []string
	for _, s := range g.subjects {
		if g.rows[g.at[s.row]].Follow == f && s.covers(rel) {
			out = append(out, s.row)
		}
	}
	return out
}

// Rev is the revision the graph was read at.
func (g *Graph) Rev() string { return g.rev }

// Known is the rows, in the order they were added.
func (g *Graph) Known() []gad.Knowledge { return slices.Clone(g.rows) }

// Resolve is the row a record means by name. A name two rows share is neither:
// a row joined wrongly makes a confident finding of something that did not
// happen, and one not joined is counted (Lines.Unplaced).
func (g *Graph) Resolve(name string) (string, bool) {
	row := g.names[learn.FoldID(name)]
	return row, row != ""
}

// rule is the row of a rule by the name a record gives it: a spec rule's id
// with or without the spec's prefix, or the id of a rule compiled from a
// knowledge row. A rule the graph does not hold keeps the row id it would have.
func (g *Graph) rule(name string) (row string, held bool) {
	id := gad.RuleRow(name)
	if _, ok := g.at[id]; ok {
		return id, true
	}
	if row, ok := g.Resolve(strings.TrimPrefix(name, "spec:")); ok {
		return row, true
	}
	return id, false
}

// AddSpec adds the rules and gates of sp whose source binds (engine.RuleTrust).
func (g *Graph) AddSpec(sp *spec.Compiled) {
	if sp == nil {
		return
	}
	g.spec = sp
	binds := func(src int) (string, bool) {
		if src < 0 || src >= len(sp.Sources) || !engine.RuleTrust(sp.TrustOf(src)) {
			return "", false
		}
		return "spec " + sp.Sources[src].Path, true
	}
	for _, d := range sp.Rules {
		id := gad.RuleRow(d.ID)
		src, ok := binds(d.Source)
		if !ok {
			g.withheld[id] = true
			continue
		}
		s := subject{row: id, rule: d.Rule}
		for _, a := range d.Rule.AppliesTo {
			s.apply(g.repo, graph.ID(a))
		}
		g.Add(gad.Knowledge{ID: id, Kind: "rule", Tier: gad.Declared, Source: src, Rev: g.rev, Claim: d.Rule.Why,
			Paths: slices.Concat(d.Rule.Paths, s.files, s.dirs), Follow: follows(spec.RuleKind(d.Rule.Kind), d.Rule.Predicate)})
		g.subjects = append(g.subjects, s)
	}
	for _, d := range sp.Gates {
		id := gad.GateRow(d.ID)
		src, ok := binds(d.Source)
		if !ok {
			g.withheld[id] = true
			continue
		}
		g.Add(gad.Knowledge{ID: id, Kind: "gate", Tier: gad.Declared, Source: src, Rev: g.rev,
			Claim: strings.Join(d.Gate.Argv, " "), Follow: gad.FollowRun})
		// The words a line shows a gate by: its id, or its command's first two.
		name(g.gates, d.Gate.ID, id)
		name(g.gates, strings.Join(d.Gate.Argv[:min(2, len(d.Gate.Argv))], " "), id)
		// Its program is claimed here, before any run: two gates of one program
		// share the word whichever of them ran (nameGate).
		if len(d.Gate.Argv) > 0 {
			name(g.gates, d.Gate.Argv[0], id)
		}
	}
}

// follows is what following a rule of kind looks like, "" for a kind that does
// not say. A decision says so by its predicate.
func follows(kind spec.RuleKind, predicate string) gad.Follow {
	switch kind {
	case spec.ProtectPath:
		return gad.FollowLeave
	case spec.ForbidCode, spec.ForbidCommand, spec.Boundary:
		return gad.FollowAvoid
	case spec.RequireEvidence, spec.Order:
		return gad.FollowRun
	case spec.Decision:
		if predicate == spec.PredicatePathsUntouched {
			return gad.FollowLeave
		}
	}
	return ""
}

// AddRows adds the knowledge rows the index holds (knowledge.Indexed), each at
// its own tier. A row no person approved is INFERRED whatever tier it claims,
// as the compiler treats it (knowledge.Rules): no check may come from it.
func (g *Graph) AddRows(rows []knowledge.Row) {
	for _, r := range rows {
		if !knowledge.Indexed(r) {
			continue
		}
		k := gad.Knowledge{ID: string(knowledge.NodeID(r.Kind, r.ID)), Kind: r.Kind, Tier: gad.Inferred, Rev: g.rev,
			Source: strings.TrimSpace(r.Source.File + " " + r.Source.Row), Claim: r.Clause}
		if t, ok := gad.ParseTier(r.Tier); ok && r.Status == knowledge.StatusApproved {
			k.Tier = t
		}
		if k.Claim == "" {
			k.Claim = r.Title
		}
		s := subject{row: k.ID, rule: spec.Rule{Paths: slices.Clone(r.Scope.Paths)}}
		for _, p := range r.Predicates {
			if f := follows(spec.Decision, p.Kind); f != "" {
				k.Follow = f
				if p.Arg != "" {
					s.rule.Paths = append(s.rule.Paths, p.Arg)
				}
			}
		}
		for _, a := range r.AppliesTo {
			s.apply(g.repo, graph.ID(a))
		}
		k.Paths = slices.Concat(s.rule.Paths, s.files, s.dirs)
		g.Add(k)
		g.subjects = append(g.subjects, s)
	}
	compiled, _ := knowledge.Rules(rows)
	for _, r := range compiled {
		if row, ok := g.Resolve(string(knowledge.NodeID(knowledge.KindDecision, r.Source))); ok {
			name(g.names, r.ID, row)
		}
	}
}

// apply adds the file or unit id names. An id of another repository, and one
// of a symbol, which no path stands for, add nothing.
func (s *subject) apply(repo string, id graph.ID) {
	if rid, local, ok := graph.SplitGlobal(id); ok {
		if rid != repo {
			return
		}
		id = local
	}
	if p, ok := strings.CutPrefix(string(id), "file:"); ok {
		s.files = append(s.files, p)
	} else if rest, ok := strings.CutPrefix(string(id), "unit:"); ok {
		if _, p, ok := strings.Cut(rest, ":"); ok {
			s.dirs = append(s.dirs, p)
		}
	}
}

// AddLessons adds the ledger's lessons a person approved and that are in
// force. seqAt is the last record seq at a time (Stream.SeqAt), so a lesson
// approved during the session is held from there on; nil holds each from the
// start. A lesson imported from a row the graph holds is that row.
func (g *Graph) AddLessons(ls []learn.Lesson, seqAt func(ms int64) int64) {
	for _, l := range ls {
		tier := gad.Inferred
		switch {
		case l.ApprovedUnixMS == 0:
			continue
		case l.Tier == learn.TierProven:
			tier = gad.Earned
		case l.Tier != learn.TierProbation:
			continue
		}
		if _, held := g.Resolve(l.ID); held {
			continue
		}
		k := gad.Knowledge{ID: l.ID, Kind: "lesson", Tier: tier, Source: "lesson ledger", Rev: g.rev, Claim: l.Text}
		if seqAt != nil {
			k.Since = seqAt(l.ApprovedUnixMS)
		}
		g.Add(k)
	}
}
