package engine

import (
	"slices"
	"sort"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/steer/render"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// The first-write moment (W-M2.3, engine half). The prompt brief reaches
// depth 2 from the prompt's seeds; the first write names the unit, from
// which the consumers are In edges at depth 1. UnitBrief reads only the
// records and the prompt brief's lines: it takes no prompt word, so what
// it returns holds none (Brief.Prompt and Tokens stay empty).

// ruleKind is whether a knowledge kind binds the code it applies to, a
// rule or decision of the unit brief: a decision or a requirement. Of the
// kinds a line names (lineKind) the one left is the lesson; a record of any
// other knowledge kind has no line and is in neither group.
func ruleKind(kind string) bool {
	return kind == slot.KnowledgeDecision || kind == slot.KnowledgeRequirement
}

// UnitBrief is the brief for the first write in unit at rev. Lines, in
// order: the consumers (files of other units with a Calls, MayCall,
// Imports or References edge into the unit's files or symbols, production
// before documentation before tests, then most edges first, then path; cut to leave room for up to three of the lines below), the rules and decisions whose applies_to reach the unit, its
// files or its symbols, the lessons by applies_to (each by id), then the
// prompt brief's reuse line for this unit when it had one. A line whose
// key the prompt brief already delivered is left out of the first three
// groups (Deltas), so the budget is spent on what is new; the reuse line
// is the prompt's own and rides last by design, a caller applying Deltas
// to the result drops it. MaxLines caps the whole. The rules come from
// the graph (knowledge nodes and their applies_to edges, the form
// knowledge.Rules compiles from), so no rules parameter is needed.
func UnitBrief(g Reader, rev graph.Rev, unit graph.ID, prompt Brief, opt Options) Brief {
	b := Brief{Rev: rev, Scorer: "unit"}
	targets := unitTargets(g, rev, unit)
	if len(targets) == 0 {
		return b
	}
	byID := map[graph.ID]Candidate{}
	consumers := Deltas(prompt, Brief{Lines: consumerLines(g, rev, unit, targets)})
	rules, lessons := knowledgeLines(g, rev, unit, targets)
	rules = Deltas(prompt, Brief{Lines: rules})
	lessons = Deltas(prompt, Brief{Lines: lessons})
	var reuse []Line
	for _, l := range prompt.Lines {
		if l.Role == RoleReuse && inUnitFile(g, rev, l.Key, unit) {
			reuse = []Line{{Key: l.Key, Role: RoleReuse, Basis: l.Basis, Band: l.Band, Members: l.Members, Score: l.Score}}
			break
		}
	}
	// The budget floor: consumers lead, but they leave room for up to three
	// of the rules, lessons and the reuse line, so C6's rules are delivered.
	room := min(len(rules)+len(lessons)+len(reuse), 3)
	if keep := MaxLines - room; len(consumers) > keep {
		consumers = consumers[:keep]
	}
	var lines []Line
	for _, group := range [][]Line{consumers, rules, lessons, reuse} {
		lines = append(lines, group...)
	}
	if len(lines) > MaxLines {
		lines = lines[:MaxLines]
	}
	for _, l := range lines {
		for _, m := range l.Members {
			byID[m] = Candidate{ID: m, Kind: kindOfID(m)}
		}
	}
	rel := opt.rel()
	for i := range lines {
		lines[i].Slot = lineFact(g, rev, lines[i], byID, rel)
	}
	b.Lines = lines
	b.bind()
	b.deliver()
	return b
}

// Rebind is the brief at rev over lines read back from where a brief was
// stored: each a key and a slot rebuilt from its bound fact with its counts
// (slot.GraphLine.WithMore), through the same bind and deliver as Build and
// UnitBrief, so the message read back is the one that was stored and no
// caller renders a copy (W-M2.3 hook half, D11). Rebinding a bound line is
// idempotent; a line that no longer binds is refused, as at Build.
func Rebind(rev graph.Rev, lines []Line) Brief {
	b := Brief{Rev: rev, Lines: lines}
	b.bind()
	b.deliver()
	return b
}

// UnitSaid is b's kept lines as the post says them (ruling 04:58 B): under
// the unit brief's head, which names unit where the graph head names the
// request and its counts, stepped down from all kept lines to one as
// deliver steps under the graph head, the first count that renders; and,
// when digest is set, the same lines' record form under the record head.
// The unit head is longer than the graph head when unit is, so a brief
// that filled the cap under the graph head may say fewer lines here. ok is
// false, and both messages empty, when no step renders with a line keyed on
// the graph (a unit path the slot refuses renders at none) or the record
// form of the step that rendered does not.
func (b Brief) UnitSaid(unit slot.RelPath, digest func(string) string) (msg, rec render.Message, ok bool) {
	rev := slot.Revision(b.Rev.String())
	for n := b.Kept; n > 0; n-- {
		if !slices.ContainsFunc(b.Lines[:n], keyed) {
			break
		}
		m, err := render.New(pattern.TaskPreflight, render.NewUnitBriefBinding(unit, rev, b.slots(n, nil)))
		if err != nil {
			continue
		}
		if digest == nil {
			return m, render.Message{}, true
		}
		r, err := render.New(pattern.TaskPreflight, render.NewUnitBriefRecordBinding(rev, b.slots(n, digest)))
		if err != nil {
			break
		}
		return m, r, true
	}
	return render.Message{}, render.Message{}, false
}

// Deltas is the lines of cur whose key is not a key of a line prev
// delivered: the set difference on line keys, in cur's order, so a unit
// brief never repeats a line the prompt brief delivered. What prev delivered
// is its first Kept lines: a line the ladder stepped past (deliver) never
// reached the model, so it dedups nothing and the unit brief may say it. A
// keyless line dedups nothing either: it seeds no key and is always kept.
func Deltas(prev, cur Brief) []Line {
	seen := map[graph.ID]bool{}
	for _, l := range prev.Lines[:min(max(prev.Kept, 0), len(prev.Lines))] {
		if l.Key != "" {
			seen[l.Key] = true
		}
	}
	var out []Line
	for _, l := range cur.Lines {
		if l.Key == "" || !seen[l.Key] {
			out = append(out, l)
		}
	}
	return out
}

// unitTargets is the unit itself, the symbols it declares itself, the files
// it contains and the symbols they declare, in id order within each, each
// target once.
func unitTargets(g Reader, rev graph.Rev, unit graph.ID) []graph.ID {
	if _, ok := g.Node(unit, rev); !ok {
		return nil
	}
	targets := []graph.ID{unit}
	seen := map[graph.ID]bool{unit: true}
	// A symbol with no file (an interface's methods) is declared by the
	// unit itself, not by a file.
	var own []graph.ID
	for _, e := range g.Out(unit, rev, graph.Declares) {
		if !seen[e.Dst] {
			seen[e.Dst] = true
			own = append(own, e.Dst)
		}
	}
	slices.Sort(own)
	targets = append(targets, own...)
	for _, f := range unitFiles(g, rev, unit) {
		targets = append(targets, f)
		seen[f] = true
		var syms []graph.ID
		for _, e := range g.Out(f, rev, graph.Declares) {
			if !seen[e.Dst] {
				seen[e.Dst] = true
				syms = append(syms, e.Dst)
			}
		}
		slices.Sort(syms)
		targets = append(targets, syms...)
	}
	return targets
}

// consumerLines is one consumer line per file outside the unit with an
// edge into it, production before documentation before tests, then most edges
// first; Members are the calling symbols.
func consumerLines(g Reader, rev graph.Rev, unit graph.ID, targets []graph.ID) []Line {
	count := map[graph.ID]int{}
	members := map[graph.ID][]graph.ID{}
	for _, t := range targets {
		for _, e := range g.In(t, rev, graph.Calls, graph.MayCall, graph.Imports, graph.References) {
			file := declaring(g, rev, e.Src)
			if file == "" || inUnitFile(g, rev, file, unit) || inUnitFile(g, rev, e.Src, unit) {
				continue
			}
			count[file]++
			if e.Src != file && !slices.Contains(members[file], e.Src) {
				members[file] = append(members[file], e.Src)
			}
		}
	}
	files := make([]graph.ID, 0, len(count))
	for f := range count {
		files = append(files, f)
	}
	sort.Slice(files, func(i, j int) bool {
		if ri, rj := fileRole(files[i]), fileRole(files[j]); ri != rj {
			return ri < rj
		}
		if count[files[i]] != count[files[j]] {
			return count[files[i]] > count[files[j]]
		}
		return files[i] < files[j]
	})
	lines := make([]Line, len(files))
	for i, f := range files {
		slices.Sort(members[f])
		lines[i] = Line{Key: f, Role: RoleConsumer, Score: float64(count[f]), Members: append([]graph.ID{f}, members[f]...)}
	}
	return lines
}

// lineKind is whether a knowledge kind is one a knowledge line names, as
// the slot that binds the line says (slot.IsKnowledgeKind: lesson, decision,
// requirement), so the two never differ. A record of any other knowledge
// kind applies to code and is counted on its line, but the slot refuses a
// line of its own for it (bind), so it is given none: a line refused after
// the MaxLines cut would have spent a place a line that renders could hold.
func lineKind(kind string) bool { return slot.IsKnowledgeKind(kind) }

// knowledgeLines is the knowledge applying to any target that a line can
// name (lineKind), split into rules and decisions and lessons, each in id
// order, one line per record.
func knowledgeLines(g Reader, rev graph.Rev, unit graph.ID, targets []graph.ID) (rules, lessons []Line) {
	seen := map[graph.ID]bool{}
	var ids []graph.ID
	for _, t := range targets {
		for _, e := range g.In(t, rev, graph.AppliesTo) {
			if !seen[e.Src] {
				seen[e.Src] = true
				ids = append(ids, e.Src)
			}
		}
	}
	slices.Sort(ids)
	for _, id := range ids {
		n, ok := g.Node(id, rev)
		if !ok || !lineKind(n.Kind) {
			continue
		}
		l := Line{Key: id, Role: RoleKnowledge, Members: []graph.ID{id}, Anchor: unit}
		if ruleKind(n.Kind) {
			rules = append(rules, l)
		} else {
			lessons = append(lessons, l)
		}
	}
	return rules, lessons
}

// inUnitFile is whether id is a file or symbol of unit.
func inUnitFile(g Reader, rev graph.Rev, id, unit graph.ID) bool {
	_, holder := unitOf(g, rev, graph.Node{ID: id})
	return holder == unit
}

// kindOfID is the node kind a line member's id prefix names, the two
// kinds codeFact reads.
func kindOfID(id graph.ID) string {
	if len(id) > 4 && id[:4] == "sym:" {
		return "sym"
	}
	return "file"
}
