package engine

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// MaxLines is the delivery budget: the lines the brief holds under its
// header, one slot each (render.GraphLineSlots); the bytes are the briefing
// cap's, which the ladder in Build keeps by dropping lines.
const MaxLines = 5

// Line is one delivered line: the unit, file, table, lesson or decision it
// stands for, the candidates it carries, its score (the best member's), and
// for a lesson or decision the file line it anchors to, the best-scored
// line it applies to. PathRole is what the line's file is for and BestLex the
// best lexical score of its members, which settle a tied score (lineBefore).
// Role is the role the line holds (roles.go) or "" for a related line Select kept; Consumers is the unit line's consumer files.
// Band is a role line's band (bands.go), "" on a related line; Unknown is
// the kinds of role line the unit line names as withheld, and Record the
// unit line's claim by the records the request names (record.go). Slot is its
// facts as the slot holds them and Text the sentence the slot rendered,
// both set by Build.
type Line struct {
	Key       graph.ID
	Score     float64
	Members   []graph.ID
	Anchor    graph.ID
	PathRole  pathClass
	BestLex   float64
	Role      string
	Basis     string
	Band      string
	RunnerUp  graph.ID
	Consumers []graph.ID
	Unknown   []string
	Record    RecordClaim
	Slot      slot.GraphLine
	Text      string
}

// Decision is what Select did with one candidate.
type Decision struct {
	ID   graph.ID
	Line int
	Why  string
}

// Select groups candidates by the file or table that would carry them,
// orders the groups by their best score (lineBefore), and keeps MaxLines. A lesson or
// decision that applies in the neighborhood is a line of its own, scored
// as the best line it applies to, so its words arrive whole beside that
// line; a table line that only repeats what other lines carry is dropped;
// units and modules take none.
func Select(g Reader, rev graph.Rev, cands []Candidate) ([]Line, []Decision) {
	groups := map[graph.ID]*Line{}
	var order []graph.ID
	var decisions []Decision
	member := map[graph.ID]graph.ID{}
	// applies is, by a record's id, the line of each candidate it is on, read
	// below once per record: a search of the candidates for each record is
	// the product of the two, 65,536 candidates (MaxNeighborhood) by as many.
	applies := map[graph.ID][]graph.ID{}
	for _, c := range cands {
		key, ok := lineKey(g, rev, c)
		if !ok {
			continue
		}
		for _, k := range c.Knowledge {
			applies[k] = append(applies[k], key)
		}
		l := groups[key]
		if l == nil {
			l = &Line{Key: key, Score: c.Score, PathRole: c.PathRole}
			groups[key] = l
			order = append(order, key)
		}
		l.Members = append(l.Members, c.ID)
		if c.Score > l.Score {
			l.Score = c.Score
		}
		l.BestLex = max(l.BestLex, c.Lex)
		member[c.ID] = key
	}
	for _, c := range cands {
		// A record of a kind no line names (lineKind) takes no group, so it
		// is skipped below and holds none of the MaxLines places; the lines
		// it applies to still count it.
		if !lineKind(c.Kind) {
			continue
		}
		l := &Line{Key: c.ID, Members: []graph.ID{c.ID}, Score: c.Score}
		anchorScore := 0.0
		for _, key := range applies[c.ID] {
			l.Score = max(l.Score, groups[key].Score)
			l.BestLex = max(l.BestLex, groups[key].BestLex)
			if anchors(key, groups[key].Score, l.Anchor, anchorScore) {
				l.Anchor, anchorScore = key, groups[key].Score
			}
		}
		groups[c.ID] = l
		order = append(order, c.ID)
		member[c.ID] = c.ID
		// A record on this one reads this line as it read a code line's,
		// where it comes after it.
		for _, k := range c.Knowledge {
			applies[k] = append(applies[k], c.ID)
		}
	}
	sort.SliceStable(order, func(i, j int) bool {
		return lineBefore(groups[order[i]], groups[order[j]])
	})
	order = dropRepeatedHubs(g, rev, groups, order)
	// rank is each group's place in order, from 1, read once per candidate
	// below: a search of order per cut candidate is the product of the two.
	rank := make(map[graph.ID]int, len(order))
	var lines []Line
	for i, key := range order {
		rank[key] = i + 1
		if i < MaxLines {
			lines = append(lines, *groups[key])
		}
	}
	of := " of " + strconv.Itoa(len(order)) + ")"
	for _, c := range cands {
		key, ok := member[c.ID]
		if !ok {
			decisions = append(decisions, Decision{ID: c.ID, Why: "skipped: " + c.Kind})
			continue
		}
		if n := rank[key]; n <= MaxLines {
			decisions = append(decisions, Decision{ID: c.ID, Line: n, Why: "selected"})
		} else {
			decisions = append(decisions, Decision{ID: c.ID, Why: "cut: budget (group rank " + strconv.Itoa(n) + of})
		}
	}
	return lines, decisions
}

// lineBefore is whether line a comes before b: the higher score, then
// production before documentation before a test, then the better lexical
// match, then the more members, and the lower key only where nothing the
// request or the graph says tells them apart.
func lineBefore(a, b *Line) bool {
	switch {
	case a.Score != b.Score:
		return a.Score > b.Score
	case a.PathRole != b.PathRole:
		return a.PathRole < b.PathRole
	case a.BestLex != b.BestLex:
		return a.BestLex > b.BestLex
	case len(a.Members) != len(b.Members):
		return len(a.Members) > len(b.Members)
	}
	return a.Key < b.Key
}

// anchors is whether key, at score, is a better anchor than cur at
// curScore: a file line over a table line, then the higher score, then the
// lower id.
func anchors(key graph.ID, score float64, cur graph.ID, curScore float64) bool {
	file, curFile := strings.HasPrefix(string(key), "file:"), strings.HasPrefix(string(cur), "file:")
	switch {
	case cur == "":
		return true
	case file != curFile:
		return file
	case score != curScore:
		return score > curScore
	}
	return key < cur
}

// dropRepeatedHubs gives a table line's slot to the best writer or reader
// line not yet within the budget, when there is one: the table's name is
// on every such line already, and a line names a path the agent can open.
// A contract line keeps its slot: no file line names the contract, so its
// line is the only one that says who else provides or uses it.
func dropRepeatedHubs(g Reader, rev graph.Rev, groups map[graph.ID]*Line, order []graph.ID) []graph.ID {
	out := slices.Clone(order)
	// at is each line's place in out, made when a table line first asks and
	// again after a line is promoted, MaxLines times at most: a search of out
	// for each writer or reader of a table every job reads is the product of
	// the two.
	var at map[graph.ID]int
	for i := 0; i < len(out) && i < MaxLines; i++ {
		key := out[i]
		if !strings.HasPrefix(string(key), "tbl:") {
			continue
		}
		if at == nil {
			at = make(map[graph.ID]int, len(out))
			for p, k := range slices.Backward(out) {
				at[k] = p // the first place of a key, as a search finds it
			}
		}
		pos := -1
		for _, e := range g.In(key, rev, graph.Writes, graph.Reads) {
			if p := slices.Index(out, lineOf(g, rev, e.Src)); p >= MaxLines && (pos < 0 || p < pos) {
				pos = p
			}
		}
		if pos < 0 {
			continue
		}
		promoted := out[pos]
		out = slices.Delete(out, pos, pos+1)
		out[i] = promoted
		out, at = append(out, key), nil
	}
	return out
}

// lineOf is the key of the line id, a writer or a reader of a table, is on:
// its declaring file's, or its own where no file declares it.
func lineOf(g Reader, rev graph.Rev, id graph.ID) graph.ID {
	if key, ok := lineKey(g, rev, Candidate{ID: id, Kind: "sym"}); ok {
		return key
	}
	return id
}

// lineKey is the line a candidate belongs to: a symbol's declaring file
// (declaring: a symbol only its unit declares has no file line to join, so
// it takes none), a file or table itself, a contract itself where the brief
// has a line for its kind (contractLine).
func lineKey(g Reader, rev graph.Rev, c Candidate) (graph.ID, bool) {
	switch c.Kind {
	case "file", "table":
		return c.ID, true
	case "contract":
		return c.ID, contractLine(c.ID)
	case "sym":
		file := declaring(g, rev, c.ID)
		return file, file != ""
	}
	return "", false
}
