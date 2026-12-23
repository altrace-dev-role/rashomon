package engine

import (
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// A contract in the brief: an event or a route is a hub as a table is, the
// code that provides it on one side and the code that uses it on the
// other, and across a workspace it is the only road from this repository
// to a subscriber or a caller in another (index's join). The traversal
// walks through it, its line names both ends, it is outside this directory
// when one of its ends is, and a record that applies to it reaches its
// ends.

// contractEnds is the predicates that join code to a contract: its
// providers' (exposes, publishes) and its users' (consumes, subscribes).
func contractEnds() []graph.Pred {
	return []graph.Pred{graph.Exposes, graph.Publishes, graph.Consumes, graph.Subscribes}
}

// providerEnd is whether an end's predicate is a provider's.
func providerEnd(p graph.Pred) bool { return p == graph.Exposes || p == graph.Publishes }

// contractLine is whether id is a contract the brief has a line for: one
// of a kind the slot renders (slot.ContractKind). A contract of any other
// kind takes no line, as a unit takes none.
func contractLine(id graph.ID) bool {
	return slot.ContractKind(contractKind(id))
}

// contractFact is a contract line's facts: its kind and its name as its id
// holds them under whatever scope, who provides it, who uses it, each in
// orderEndpoints' order, and the knowledge that applies to it.
func contractFact(g Reader, rev graph.Rev, l Line, byID map[graph.ID]Candidate) slot.ContractFact {
	name, _ := nodeName(l.Key, "")
	f := slot.ContractFact{Kind: contractKind(l.Key), Name: slot.ContractName(name)}
	for _, e := range g.In(l.Key, rev, contractEnds()...) {
		if providerEnd(e.Pred) {
			f.Providers = appendIdent(f.Providers, user(e.Src))
		} else {
			f.Users = appendIdent(f.Users, user(e.Src))
		}
	}
	f.Providers, f.Users = orderEndpoints(f.Providers), orderEndpoints(f.Users)
	for _, m := range l.Members {
		f.Lessons = appendKnowledge(f.Lessons, byID[m].Knowledge)
	}
	return f
}

// isContract is whether id is a contract's.
func isContract(id graph.ID) bool { return strings.HasPrefix(string(id), "contract:") }
