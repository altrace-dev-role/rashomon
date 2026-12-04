package engine

import (
	"slices"
	"strconv"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// Units by id: a unit is its id, and one path can hold several
// (unit:go:tools and unit:py:tools in one directory). A lookup that starts
// from a node takes the unit of that node's own language; one that starts
// from a path alone names a unit only when the path holds one, and is
// otherwise disclosed as an identifier several units declare is.

// addUnit records id as a unit at path p, the ids at a path kept sorted.
func (c *corpus) addUnit(p string, id graph.ID) {
	ids := c.unitsAt[p]
	if i, found := slices.BinarySearch(ids, id); !found {
		c.unitsAt[p] = slices.Insert(ids, i, id)
	}
}

// unitIDAt is the id of the unit at path p: the one unit there, else the
// unit of the first of nodes (a file or a symbol) that lies in p, else
// none, never a guess between languages.
func (c corpus) unitIDAt(p string, nodes ...graph.ID) graph.ID {
	if ids := c.unitsAt[p]; len(ids) == 1 {
		return ids[0]
	}
	for _, n := range nodes {
		if i, ok := c.index[n]; ok && c.units[i] == p {
			return c.unitIDs[i]
		}
	}
	return ""
}

// inUnit is a name read inside the unit at path unit: the unit and the
// symbol it declares, whose language settles the unit where the path
// holds several; else the unit alone when the path holds one, with why
// the name is not in it; else no unit, with why.
func (c corpus) inUnit(name, unit string) (string, graph.ID, string) {
	if sym, ok := c.symIn(name, unit); ok {
		return unit, sym, ""
	}
	if why := c.ambiguousAt(unit); why != "" {
		return "", "", why
	}
	return unit, "", name + " is not declared in " + unit
}

// ambiguousFirst is picks with the claims on path u first, in the
// ladder's order, the first refused as ambiguous for why: a name that is
// the path of several units names none of them.
func ambiguousFirst(picks []UnitPick, u, why string) []UnitPick {
	var at, rest []UnitPick
	for _, p := range picks {
		p.Refused, p.Tied = "", 0
		if p.Path == u {
			at = append(at, p)
		} else {
			rest = append(rest, p)
		}
	}
	at[0].Refused, at[0].Tied = "ambiguous: "+why, len(at)
	return append(at, rest...)
}

// refuseUnsettled refuses a claim on a path that holds several units when
// nothing the claim holds says which: the claim names no unit rather than
// one of another language.
func (r *Roles) refuseUnsettled(c corpus) {
	if len(r.Picks) == 0 || r.Picks[0].Refused != "" || r.Picks[0].ID != "" {
		return
	}
	if why := c.ambiguousAt(r.Picks[0].Path); why != "" {
		r.refuse("ambiguous: " + why)
	}
}

// ambiguousAt is why a word that names path p alone names no unit: p
// holds several; "" when it holds one or none.
func (c corpus) ambiguousAt(p string) string {
	if n := len(c.unitsAt[p]); n > 1 {
		return strconv.Itoa(n) + " units have the path " + p
	}
	return ""
}
