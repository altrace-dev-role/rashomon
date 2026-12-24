package engine

import (
	"sort"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// KnowledgeBonus is what a candidate gains when a lesson or decision
// applies to it, directly or through one of its own edges.
const KnowledgeBonus = 0.5

// LexWeight is what the best lexical match of a request adds to its node's
// score, and every other match its share of the best. It is under either
// bonus: the request's words order what was reached, they do not outvote a
// record on it or code the agent cannot open.
const LexWeight = 0.35

// Candidate is one neighborhood node with its ranking terms.
type Candidate struct {
	ID       graph.ID
	Kind     string
	Distance int
	Tier     graph.Tier
	Conf     float64
	// Base is w(tier)*conf/(1+distance).
	Base float64
	// Lex is the node's scope score, whether or not it seeded, 0 where no
	// word of the request hit it.
	Lex float64
	// Knowledge is the lessons and decisions that apply to the node.
	Knowledge []graph.ID
	// Reach is whether the node lies outside the hook's working directory
	// (Outside), the code the agent cannot read on demand.
	Reach bool
	// PathRole is what the node's file is for (nodeRole).
	PathRole pathClass
	Score    float64
	// Via is the predicate and nearer node this one was reached through.
	Via string
}

// TierWeight is the rank weight of a record's tier.
func TierWeight(t graph.Tier) float64 {
	switch t {
	case graph.Proven, graph.Declared:
		return 1.0
	case graph.Algorithmic:
		return 0.9
	case graph.Observed:
		return 0.8
	case graph.Inferred:
		return 0.5
	}
	return 0.5
}

// IsKnowledge is whether a node's kind states knowledge, such as a lesson, a
// decision or a requirement: the eight kinds below, the class the consent
// screen names.
func IsKnowledge(kind string) bool {
	switch kind {
	case "lesson", "decision", "incident", "convention", "exception", "flow", "objective", "requirement":
		return true
	}
	return false
}

// Rank scores the neighborhood: score = (w(tier)*conf/(1+distance) +
// LexWeight*lex/best lex + KnowledgeBonus when knowledge applies + ReachBonus
// when outside says the agent cannot read the node on demand) * the weight of
// its path's role; order by score, then role, then lexical score, then id.
// rows is every node the request's words scored and not its seeds alone, so a
// neighbor the words also hit is told from one they did not. weights, when
// set, are the repository's own (.rashomon/rank.json) and score the node in
// the sum's place (rankFeatures). Knowledge nodes rank with the rest but
// attach to lines rather than taking them.
func Rank(g Reader, nb Neighborhood, rows []ScopeRow, outside func(graph.ID) bool, weights *[5]float64) []Candidate {
	lex, best := map[graph.ID]float64{}, 0.0
	for _, r := range rows {
		if _, reached := nb.Distance[r.ID]; reached {
			lex[r.ID] = r.Score
		}
		best = max(best, r.Score)
	}
	var out []Candidate
	for id, d := range nb.Distance {
		n, ok := g.Node(id, nb.Rev)
		if !ok || n.Kind == "unit" || n.Kind == "mod" {
			continue
		}
		c := Candidate{ID: id, Kind: n.Kind, Distance: d, Tier: n.Tier, Conf: n.Conf, Lex: lex[id], PathRole: nodeRole(g, nb.Rev, id)}
		c.Base = TierWeight(n.Tier) * n.Conf / float64(1+d)
		c.Knowledge = knowledgeOf(g, id, nb.Rev)
		c.Reach = outside(id)
		share := 0.0
		if best > 0 {
			share = c.Lex / best
		}
		c.Score = weighRole(c.sum(share, weights), c.PathRole)
		c.Via = via(g, id, d, nb)
		out = append(out, c)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		if a.PathRole != b.PathRole {
			return a.PathRole < b.PathRole
		}
		if a.Lex != b.Lex {
			return a.Lex > b.Lex
		}
		return a.ID < b.ID
	})
	return out
}

// sum is a candidate's score before its role weighs it, share its lexical
// score over the best one: the shipped sum, or the dot product of weights and
// its features where the repository keeps weights.
func (c Candidate) sum(share float64, weights *[5]float64) float64 {
	if weights != nil {
		s := 0.0
		for i, f := range rankFeatures(c, share) {
			s += weights[i] * f
		}
		return s
	}
	s := c.Base + LexWeight*share
	if len(c.Knowledge) > 0 {
		s += KnowledgeBonus
	}
	if c.Reach {
		s += ReachBonus
	}
	return s
}

// rankFeatures is a candidate's five features in the order and the range
// learn.RankRow.Features gives them, each in [0, 1], read off the graph.
// Closeness is 1/(1+distance), as there. Freshness is 1 for every node: the
// graph holds no age, so each is a row of age 0 and the weight tells no two
// apart. Evidence is the share of the best lexical score the node has.
// Authority is the number of the tier's word there: a proven or declared
// record is declared (1), one a reader worked out or saw is earned (0.7), and
// an inferred one is inferred (0.3). Usefulness is half for a record that
// applies to the node and half for code the agent cannot open, the two bonus
// terms of the shipped sum.
func rankFeatures(c Candidate, share float64) [5]float64 {
	authority := 0.3
	switch c.Tier {
	case graph.Proven, graph.Declared:
		authority = 1
	case graph.Algorithmic, graph.Observed:
		authority = 0.7
	}
	useful := 0.0
	if len(c.Knowledge) > 0 {
		useful += 0.5
	}
	if c.Reach {
		useful += 0.5
	}
	return [5]float64{1 / float64(1+c.Distance), 1, min(max(share, 0), 1), authority, useful}
}

// knowledgeOf is the knowledge applying to id: directly, or to a table id
// reads or writes, or to a contract id provides or uses (a lesson on a
// table concerns its writers and readers, one on a contract its providers
// and users; a lesson on a function does not pass to its callers).
func knowledgeOf(g Reader, id graph.ID, rev graph.Rev) []graph.ID {
	seen := map[graph.ID]bool{}
	var out []graph.ID
	add := func(target graph.ID) {
		for _, e := range g.In(target, rev, graph.AppliesTo) {
			if !seen[e.Src] {
				seen[e.Src] = true
				out = append(out, e.Src)
			}
		}
	}
	add(id)
	for _, e := range g.Out(id, rev, append(contractEnds(), graph.Reads, graph.Writes)...) {
		add(e.Dst)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// via names the first edge from a node one step nearer: "<pred> <id>" for
// an in-edge, "<pred> -> <id>" for an out-edge; "seed" at distance 0. A
// node the traversal did not reach (one past MaxNeighborhood, or past the
// depth) is at no distance: read without its ok it would be at 0, and a
// node one step from the seeds would name it as the seed it came from.
func via(g Reader, id graph.ID, d int, nb Neighborhood) string {
	if d == 0 {
		return "seed"
	}
	preds := traversed()
	for _, e := range g.Out(id, nb.Rev, preds...) {
		if at, ok := nb.Distance[e.Dst]; ok && at == d-1 {
			return string(e.Pred) + " -> " + string(e.Dst)
		}
	}
	for _, e := range g.In(id, nb.Rev, preds...) {
		if at, ok := nb.Distance[e.Src]; ok && at == d-1 {
			return string(e.Src) + " " + string(e.Pred)
		}
	}
	return "?"
}
