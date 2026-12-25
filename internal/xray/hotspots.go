package xray

import (
	"sort"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/trace"
	"github.com/altrace-dev-role/rashomon/internal/ui/graphview"
	"github.com/altrace-dev-role/rashomon/internal/ui/pagetext"
)

const shownHotspots = 10

// Hotspot is a unit of code, what depends on it and how often the agent
// edited it. The two come from different records and are kept apart.
type Hotspot struct {
	Unit string  `json:"unit"`
	G    Reach   `json:"G"`
	A    Touched `json:"A"`
}

// Reach is what the index knows depends on a unit.
type Reach struct {
	GAD gad.Kind `json:"gad"`
	// Dependents is how many units call into this one, directly or through
	// others; -1 when the index holds no call or import in the unit's
	// language, which is unknown, not zero.
	Dependents int `json:"dependents"`
	Direct     int `json:"direct"`
}

// Touched is what the sessions show the agent doing to a unit.
type Touched struct {
	GAD      gad.Kind `json:"gad"`
	Edits    int      `json:"edits"`
	Sessions int      `json:"sessions"`
}

// edit tells one change of a file from another across files.
type edit struct {
	at time.Time
	trace.Change
}

// edits is how often each unit was edited, in this checkout or another, and in
// how many sessions. A stamped change an earlier session's file holds too is
// that one, repeated in the file of the session resumed or forked from it.
func edits(ss []Session, d graphview.Deps) (map[string]int, map[string]map[string]bool) {
	seen := map[edit]string{} // the path of the first file that holds it
	count := map[string]int{}
	in := map[string]map[string]bool{}
	for i := range ss {
		s := &ss[i]
		for _, st := range s.Steps {
			if st.Call == nil {
				continue
			}
			for _, c := range st.Call.Changes {
				rel, ok := d.Place(s.Root, c.Path)
				if !ok {
					continue
				}
				e := edit{st.At, c}
				first, had := seen[e]
				if had && !st.At.IsZero() && first != s.Path {
					continue
				}
				if !had {
					seen[e] = s.Path
				}
				u := d.UnitFor(rel)
				count[u]++
				if in[u] == nil {
					in[u] = map[string]bool{}
				}
				in[u][s.Path] = true
			}
		}
	}
	return count, in
}

// FindHotspots ranks units by how much depends on them times how often the
// agent edited them. With no index the rank is edits alone.
func FindHotspots(g *graph.Store, rev graph.Rev, ss []Session) []Hotspot {
	d := graphview.DepsOf(g, rev)
	count, in := edits(ss, d)
	all := map[string]bool{}
	for u := range d.Units {
		all[u] = true
	}
	for u := range count {
		all[u] = true
	}
	var out []Hotspot
	for u := range all {
		h := Hotspot{Unit: pagetext.Clean(u, 80),
			G: Reach{GAD: gad.KindG, Dependents: -1},
			A: Touched{GAD: gad.KindA, Edits: count[u], Sessions: len(in[u])}}
		if d.Known(u) {
			h.G.Dependents, h.G.Direct = len(d.Reach(u)), len(d.Callers[u])
		}
		if h.A.Edits > 0 || h.G.Dependents > 0 {
			out = append(out, h)
		}
	}
	score := func(h Hotspot) int { return (max(h.G.Dependents, 0) + 1) * (h.A.Edits + 1) }
	sort.Slice(out, func(i, j int) bool {
		if a, b := score(out[i]), score(out[j]); a != b {
			return a > b
		}
		return out[i].Unit < out[j].Unit
	})
	if len(out) > shownHotspots {
		out = out[:shownHotspots]
	}
	return out
}
