package verify

import "strings"

// Beside is what the project index requires beside an inferred command
// (RequiredBeside, card REQLINE2): how many required test families are not
// the command's own, and whether one is.
type Beside struct {
	Others int
	Own    bool
}

// owns reports whether family, as the index keys it (runner "@" location),
// is g's own: it ran at g's location, and its runner, the keyed digest of
// the runner's words, is one of g.words, the digests of the words g was
// built from (inferredGate), or one of g.written, the same digests with every
// word kept, as a record before shape.VerdictFlagsRulesVersion and a
// declaration at every version hold them. An entry carries no rules version,
// so both are read: an old digest of one line is a new
// digest of another only where the two differ by verdict flags alone, the
// same work. Nothing else is read: no runner name, which a family's key
// cannot give back, and no runner row. So owns is narrower than matches,
// which also binds a run by its runner's row: a family run with other
// arguments, or under another spelling of the same work whose words neither
// set holds, is another command here. A gate with no location owns no
// family, as it matches no run (G7), and neither does one whose argv names
// no runner, which leaves both sets empty.
func (g *declaredGate) owns(family string) bool {
	runner, location, ok := strings.Cut(family, "@")
	return ok && g.location != "" && location == g.location && (g.words[runner] || g.written[runner])
}

// RequiredBeside reads idx's required test families at nowMS against inf,
// built as the Stop builds its gate (inferredGate, under key at root): Own
// where one is the command's own (owns), Others the count of the rest. ok
// is false where there is no gate: no inf, no argv or no key. A nil idx
// requires nothing here.
func RequiredBeside(inf *InferredGate, key []byte, root string, idx *ProjectIndex, nowMS int64) (Beside, bool) {
	g, _, ok := inferredGate(inf, key, root)
	if !ok {
		return Beside{}, false
	}
	var b Beside
	if idx == nil {
		return b, true
	}
	for _, e := range idx.Entries {
		if e.Kind != kindTest || !idx.Required(e.Family, nowMS) {
			continue
		}
		if g.owns(e.Family) {
			b.Own = true
		} else {
			b.Others++
		}
	}
	return b, true
}
