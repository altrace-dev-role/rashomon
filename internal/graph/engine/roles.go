package engine

import (
	"slices"
	"sort"
	"strings"

	"github.com/altrace-ai/rashomon/internal/graph"
	"github.com/altrace-ai/rashomon/internal/steer/render/slot"
)

// The roles stage (PLAN 5.2, W-M1.12): from the prompt's frame the brief
// names the unit that owns the task, the file the task enters it by, the
// abstractions to reuse, the consumers outside the unit, and the
// knowledge that applies, each read from the graph around the unit the
// phrase resolved to. A role the graph cannot prove is left out.

// MaxReuse and MaxConsumers cap the files a role names.
const (
	MaxReuse     = 3
	MaxConsumers = 3
)

// The role words a line carries, for the decisions and the record;
// RoleNotKnown is the line that stands in the unit line's place when the
// unit is withheld (bands.go).
const (
	RoleUnit      = "unit"
	RoleTarget    = "target"
	RoleReuse     = "reuse"
	RoleConsumer  = "consumer"
	RoleKnowledge = "knowledge"
	RoleNotKnown  = "not-known"
)

// The basis words of a unit claim, the slot's (graph_unit.go): Named for
// a claim by a path or a declared name the request held, UnitName for the
// unit's own name in the request, Coverage for a claim the ladder settled
// by word coverage (full, partial, qualified, single), Record for a claim
// by the records the request names (W-M1.41b, record.go), whose unit line
// names the records and never reads as one the request named itself.
const (
	BasisNamed    = slot.BasisNamed
	BasisUnitName = slot.BasisUnitName
	BasisCoverage = slot.BasisCoverage
	BasisRecord   = slot.BasisRecord
)

// BasisNone is the basis of no unit claim: the roles stage settled on no
// unit, so every line of the brief is a related one (roleLines), and a
// reader takes the first line's unit for the brief's.
const BasisNone = ""

// RoleFile is a file in a role with the symbols of it the role rests on;
// a reuse file carries the basis word its line states.
type RoleFile struct {
	File    graph.ID
	Members []graph.ID
	Basis   string
}

// Roles is what the stage found: the frame, the phrase it resolved (the
// whole prompt when the frame named no target), every unit's claim on it,
// and the roles around the settled unit; KnowledgeVia is the file each
// knowledge id was found through, the file its line names. Why names the
// claim's class or the refusal; Basis is the claim's basis word and
// RunnerUp the ladder's next unrefused pick on another unit, both on the
// unit line (S3); Record is the claim by the records the request names
// when they settled the unit (record.go). Unnamed is the unit rule's
// reading that the request names no unit, so the unit line is withheld
// (unnamed.go). OneUnit is whether the index holds at most one unit, as a
// repository with one manifest does: every file is then in the unit, so the
// unit tells no caller from the code called, and it is never in doubt.
type Roles struct {
	Frame         Frame
	Named         Named
	Target        []string
	Derived       map[string]string
	Fallback      bool
	Picks         []UnitPick
	Unit          graph.ID
	Path          string
	File          graph.ID
	Targets       []graph.ID
	Reuse         []RoleFile
	ReuseClaims   []ReuseClaim
	Consumers     []RoleFile
	UnitConsumers []graph.ID
	Knowledge     []graph.ID
	KnowledgeVia  map[graph.ID]graph.ID
	Why           string
	Basis         string
	RunnerUp      graph.ID
	Record        RecordClaim
	Unnamed       bool
	OneUnit       bool
}

// basisOf is the basis word of a claim of class c.
func basisOf(c string) string {
	switch c {
	case ClassNamed:
		return BasisNamed
	case ClassUnit:
		return BasisUnitName
	}
	return BasisCoverage
}

// runnerUp is the ladder's second pick when it is unrefused and on
// another unit than the first, else none.
func runnerUp(picks []UnitPick) graph.ID {
	if len(picks) > 1 && picks[1].Refused == "" && picks[1].ID != "" && picks[1].ID != picks[0].ID {
		return picks[1].ID
	}
	return ""
}

// Found is whether a unit was settled on.
func (r Roles) Found() bool { return r.Unit != "" }

// FindRoles resolves the frame's targets in order to the first unit a
// claim settles on, then reads the other roles from the graph around it.
func FindRoles(g Reader, c corpus, rows []ScopeRow, weights map[string]float64, frame Frame, named Named, prompt []string, outside func(graph.ID) bool) Roles {
	r := Roles{Frame: frame, Named: named, OneUnit: len(c.unitsAt) <= 1}
	r.resolve(g, c, prompt, weights)
	r.refuseUnsettled(c)
	if len(r.Picks) == 0 || r.Picks[0].Refused != "" {
		r.Knowledge, r.KnowledgeVia = leadKnowledge(named.Knowledge, nil, nil, "")
		return r
	}
	pick := r.Picks[0]
	r.Unit, r.Path = pick.ID, pick.Path
	r.Basis, r.RunnerUp = r.claimBasis(pick)
	r.File, r.Targets = targetFile(g, c, pick)
	r.Consumers, r.UnitConsumers = consumers(g, c, r, rows, outside)
	r.Reuse, r.ReuseClaims = reuse(g, c, rows, r, weights)
	r.Knowledge, r.KnowledgeVia = roleKnowledge(g, c, r)
	r.Knowledge, r.KnowledgeVia = leadKnowledge(named.Knowledge, r.Knowledge, r.KnowledgeVia, r.File)
	return r
}

// resolve settles the unit: the named claim (R0) unless an anchor phrase
// resolves elsewhere; a named place the index lacks refuses; else the
// frame's targets in order, each by the unit it names or by the ladder,
// the whole prompt when it named none; else the evidence of a named
// record, which also outranks a claim by word coverage on a phrase
// (overRecord), and the ladder's pick on the unit a named record applies
// in is a record claim on it, unless the records apply to none of its
// evidence: then their own evidence claims the unit (ladderStands). When
// the records apply in several units and the ladder ranks none of them,
// they claim the one the request names by its own name, ranked first by
// it (recordUnitNamed, W-M1.49). A first phrase that failed keeps its
// reason, and an owner phrase that claims nothing ends the search: the
// owned part is in it.
func (r *Roles) resolve(g Reader, c corpus, prompt []string, weights map[string]float64) {
	named := r.Named
	if named.Unit != "" {
		r.Target, r.Picks, r.Why = Tokens(namedWord(named).Word), []UnitPick{namedPick(c, named)}, ClassNamed
		if a, ok := r.anchor(g, c, prompt, weights); ok && a.Path != named.Unit {
			r.Picks = append([]UnitPick{a}, r.Picks...)
			r.Why = "anchor " + a.Class + " over named '" + namedWord(named).Word + "' (unit " + named.Unit + ")"
		}
		return
	}
	for _, w := range named.Unknown {
		if w.Refuses {
			r.refuse("named '" + w.Word + "': " + w.Why)
			return
		}
	}
	phrases := r.Frame.Targets
	if len(phrases) == 0 {
		phrases, r.Fallback = []Phrase{{Tokens: r.things(prompt)}}, true
	}
	var first []UnitPick
	firstWhy, over, pronoun := "", "", ""
	for _, p := range phrases {
		if p.Pronoun != "" && !c.holdsAny(p.Tokens) {
			pronoun = "'" + p.Pronoun + "' stands for a thing no clause names, and no name holds '" + strings.Join(p.Tokens, " ") + "'"
			continue
		}
		r.Target, r.Derived = c.derive(c.bare(p), r.Derived)
		weights = c.weighDerived(weights, r.Derived)
		r.Picks, r.Why = r.claim(g, c, p, prompt, weights)
		if len(r.Picks) > 0 && r.Picks[0].Refused == "" {
			if over = r.overRecord(c, r.Picks[0]); over != "" || !r.ladderStands(g, c) {
				break
			}
			return
		}
		if first == nil && firstWhy == "" {
			first, firstWhy = r.Picks, r.Why
		}
		if p.Owner {
			break
		}
	}
	var ladder []UnitPick
	if over != "" {
		ladder = r.Picks
	}
	u, byName := r.recordUnit(c, ladder), false
	if u == "" {
		u, byName = r.recordUnitNamed(c, prompt), true
	}
	if u != "" {
		pick := UnitPick{Path: u, Class: ClassNamed, Covered: 1, Of: 1, Callable: true, Precision: 1}
		by := ""
		for _, k := range named.Knowledge {
			if by == "" && slices.Contains(c.evidenceUnits(g, k), u) {
				by = short(k)
			}
			pick.Nodes = append(pick.Nodes, c.evidenceIn(g, k, u)...)
		}
		pick.ID = c.unitIDAt(u, pick.Nodes...)
		r.Picks, r.Why = []UnitPick{pick}, "named '"+by+"' applies to "+u
		if over != "" {
			r.Why += " over " + over
		}
		r.Record = r.recordClaim(g, c, ladder, u)
		if byName {
			r.Record.First, r.Record.RunnerUp = BasisUnitName, ""
			r.Why += ", which the request names by its name"
		}
		return
	}
	r.Picks, r.Why = first, firstWhy
	if len(r.Picks) == 0 && pronoun != "" {
		r.refuse(pronoun)
	}
	if r.Fallback && len(r.Picks) == 0 {
		for _, u := range keys(r.barred(c)) {
			r.refuse(leftAlone(u))
			break
		}
	}
	if len(named.Unknown) > 0 {
		r.refuse("named '" + named.Unknown[0].Word + "': " + named.Unknown[0].Why)
	}
}

// things is the prompt's tokens less what it does and what it leaves
// alone: its verbs, the aside and every constraint that names a thing
// ("without touching the store"); a constraint that names a property of
// a thing ("the spec file format") keeps its words, the property's owner
// being where the work is. For the fallback claim by a unit's name
// ("report the line of a duplicate id" names no report, whatever unit is
// called that) (W-M1.34, O3). A constraint is on a change: when the
// frame names none, no target and no addition, a kept thing ("leave the
// settings file byte for byte as found") is the work and keeps its
// words; an excluded thing is left alone whatever the frame names
// (W-M1.35).
func (r Roles) things(prompt []string) []string {
	drop := append([]string{}, r.Frame.Verbs...)
	drop = append(drop, r.Frame.Aside...)
	alone := len(r.Frame.Targets) == 0 && len(r.Frame.Additions) == 0
	for _, p := range r.Frame.Constraints {
		if p.property() || (alone && !p.Excluded) {
			continue
		}
		drop = append(drop, p.Tokens...)
	}
	return except(prompt, drop)
}

// holdsAny is whether an index name holds one of the tokens.
func (c corpus) holdsAny(tokens []string) bool {
	for _, t := range tokens {
		if c.nameDF[t] > 0 {
			return true
		}
	}
	return false
}

// bare is the phrase's tokens less a trailing word in an adverb's form
// that no name holds ("resolve the prompt root lazily" is about the
// prompt root): the verb's manner weighs nothing in what the phrase is
// of. A name that holds the word keeps it as the head ("the message
// assembly" where assembly is a name).
func (c corpus) bare(p Phrase) []string {
	if p.Adverb == "" || c.nameDF[p.Adverb] > 0 || len(p.Tokens) < 2 {
		return p.Tokens
	}
	return p.Tokens[:len(p.Tokens)-1]
}

// refuse marks the resolution refused for why.
func (r *Roles) refuse(why string) {
	if len(r.Picks) == 0 {
		r.Picks = []UnitPick{{Class: ClassPartial}}
	}
	r.Picks[0].Refused, r.Why = why, "refused: "+why
}

// anchor is the claim the frame's anchor phrase settles on, when it has one.
func (r Roles) anchor(g Reader, c corpus, prompt []string, weights map[string]float64) (UnitPick, bool) {
	for _, p := range r.Frame.Targets {
		if !p.Anchor {
			continue
		}
		if picks := Units(g, c.without(r.barred(c)), p.Tokens, except(prompt, p.Tokens), weights); len(picks) > 0 && picks[0].Refused == "" {
			return picks[0], true
		}
	}
	return UnitPick{}, false
}

// namedPick is the claim a named word makes: whole, callable, on the
// word's node.
func namedPick(c corpus, n Named) UnitPick {
	p := UnitPick{ID: c.unitIDAt(n.Unit, n.Node), Path: n.Unit, Class: ClassNamed, Covered: 1, Of: 1, Callable: true, Precision: 1, Tokens: Tokens(namedWord(n).Word)}
	if n.Node != "" {
		p.Nodes = []graph.ID{n.Node}
	}
	return p
}

// namedWord is the word that resolved to the named unit.
func namedWord(n Named) NamedWord {
	for _, w := range n.Words {
		if w.Unit == n.Unit && w.Kind != NamedKnowledge {
			return w
		}
	}
	return NamedWord{}
}

// leadKnowledge puts the records the prompt named by id first (W-M1.15:
// knowledge as an entry point), found through the target file.
func leadKnowledge(lead, found []graph.ID, via map[graph.ID]graph.ID, file graph.ID) ([]graph.ID, map[graph.ID]graph.ID) {
	if len(lead) == 0 {
		return found, via
	}
	if via == nil {
		via = map[graph.ID]graph.ID{}
	}
	out := append([]graph.ID{}, lead...)
	seen := map[graph.ID]bool{}
	for _, k := range lead {
		seen[k] = true
		if _, ok := via[k]; !ok {
			via[k] = file
		}
	}
	for _, k := range found {
		if !seen[k] {
			out = append(out, k)
		}
	}
	return out, via
}

// except is the tokens of all not in drop.
func except(all, drop []string) []string {
	skip := map[string]bool{}
	for _, t := range drop {
		skip[t] = true
	}
	var out []string
	for _, t := range all {
		if !skip[t] {
			out = append(out, t)
		}
	}
	return out
}

// targetFile is the file the request enters the unit by: the file
// declaring the pick's best node (that node when it is a file), with the
// covering symbols it declares.
func targetFile(g Reader, c corpus, pick UnitPick) (graph.ID, []graph.ID) {
	if len(pick.Nodes) == 0 {
		return "", nil
	}
	file := declaring(g, c.rev, pick.Nodes[0])
	if file == "" {
		return "", nil
	}
	var syms []graph.ID
	for _, id := range pick.Nodes {
		if strings.HasPrefix(string(id), "sym:") && declaring(g, c.rev, id) == file {
			syms = append(syms, id)
		}
	}
	return file, syms
}

// declaring is a file itself, a symbol's declaring file, "" for the rest.
// The file is the first Declares source that is one: a unit declares a
// symbol no file holds (an interface's methods, unitTargets), and a unit is
// no file to key a line on, give a path role or call a consumer.
func declaring(g Reader, rev graph.Rev, id graph.ID) graph.ID {
	if strings.HasPrefix(string(id), "file:") {
		return id
	}
	for _, e := range g.In(id, rev, graph.Declares) {
		if strings.HasPrefix(string(e.Src), "file:") {
			return e.Src
		}
	}
	return ""
}

// named is the target tokens a name or path holds.
func (c corpus) named(target []string) map[string]bool {
	out := map[string]bool{}
	for _, t := range target {
		if c.nameDF[t] > 0 {
			out[t] = true
		}
	}
	return out
}

// consumers is the files outside the unit that call, may call or
// reference the target symbols, reaching through a wrapper whose name
// covers the phrase to the wrapper's callers (the consumer role, at most
// MaxConsumers), and the files outside the unit that call or reference
// any symbol of it (the unit line's list: a possible call through an
// interface is no "consumed by"), the consumer role's first within each path
// role. When no file reaches a target symbol the first file calling the unit
// takes the role: the non-local consumer is the unit's caller, the target's
// when there is one. Within each, production comes before documentation and
// that before tests, whatever else is known of them (pathRole); then a file
// with knowledge on it, then one outside the working directory (card GRAPH-REACH1: what the
// agent cannot open by name), then the one the prompt's words reach by
// its scope score, then more consuming symbols, then the path.
//
// In an index of one unit no file is outside it, so the boundary is the
// target file (byFile): the role is the production files that use a target
// symbol, or, where none does, any symbol of that file or the file itself,
// imports counted, and the unit line names no consumer, since nothing
// outside the unit is there to consume it.
func consumers(g Reader, c corpus, r Roles, rows []ScopeRow, outside func(graph.ID) bool) ([]RoleFile, []graph.ID) {
	found := map[graph.ID]*RoleFile{}
	var order []graph.ID
	score := wordScore(rows)
	add := func(src graph.ID) *RoleFile {
		file := declaring(g, c.rev, src)
		i, ok := c.index[src]
		if file == "" || !ok || !r.outsideTarget(file, c.units[i]) {
			return nil
		}
		rf := found[file]
		if rf == nil {
			rf = &RoleFile{File: file}
			found[file] = rf
			order = append(order, file)
		}
		if src != file && !contains(rf.Members, src) {
			rf.Members = append(rf.Members, src)
		}
		return rf
	}
	T := c.named(r.Target)
	for _, t := range r.Targets {
		for _, e := range g.In(t, c.rev, graph.Calls, graph.MayCall, graph.References) {
			if add(e.Src) == nil || !wraps(c, e.Src, T) {
				continue
			}
			for _, e2 := range g.In(e.Src, c.rev, graph.Calls, graph.MayCall) {
				add(e2.Src)
			}
		}
	}
	if r.byFile() && len(order) == 0 {
		for _, src := range fileUses(g, c.rev, r.File) {
			add(src)
		}
	}
	// rank reads each file's terms off the graph once, before the sort: the
	// comparison runs n log n times, and hasKnowledge and outside each walk
	// edges.
	rank := func(ids []graph.ID) {
		type terms struct {
			role       pathClass
			know, away bool
			score      float64
		}
		of := make(map[graph.ID]terms, len(ids))
		for _, id := range ids {
			rf := found[id]
			of[id] = terms{fileRole(rf.File), hasKnowledge(g, c.rev, rf), outside(rf.File), score(rf)}
		}
		sort.SliceStable(ids, func(i, j int) bool {
			a, b := found[ids[i]], found[ids[j]]
			ta, tb := of[ids[i]], of[ids[j]]
			switch {
			case ta.role != tb.role:
				return ta.role < tb.role
			case ta.know != tb.know:
				return ta.know
			case ta.away != tb.away:
				return ta.away
			case ta.score != tb.score:
				return ta.score > tb.score
			case len(a.Members) != len(b.Members):
				return len(a.Members) > len(b.Members)
			}
			return a.File < b.File
		})
	}
	rank(order)
	role := make([]RoleFile, 0, len(order))
	for _, f := range order {
		role = append(role, *found[f])
	}
	if len(role) > MaxConsumers {
		role = role[:MaxConsumers]
	}
	if r.byFile() {
		return role, nil
	}
	var rest []graph.ID
	for i, n := range c.nodes {
		if c.units[i] != r.Path || !strings.HasPrefix(string(n.ID), "sym:") {
			continue
		}
		for _, e := range g.In(n.ID, c.rev, graph.Calls, graph.References) {
			if found[declaring(g, c.rev, e.Src)] == nil && add(e.Src) != nil {
				rest = append(rest, declaring(g, c.rev, e.Src))
			}
		}
	}
	rank(rest)
	if len(role) == 0 && len(rest) > 0 {
		role, rest = []RoleFile{*found[rest[0]]}, rest[1:]
	}
	unit := make([]graph.ID, 0, len(order))
	for _, rf := range role {
		unit = append(unit, rf.File)
	}
	unit = append(unit, rest...)
	sort.SliceStable(unit, func(i, j int) bool { return fileRole(unit[i]) < fileRole(unit[j]) })
	return role, unit
}

// wraps is whether a symbol's name covers every named target token: a
// wrapper named after the thing it wraps.
func wraps(c corpus, id graph.ID, T map[string]bool) bool {
	i, ok := c.index[id]
	if !ok || len(T) == 0 || !strings.HasPrefix(string(id), "sym:") {
		return false
	}
	name := map[string]bool{}
	for _, t := range c.fields[i].Name {
		name[t] = true
	}
	return covers(name, T)
}

func hasKnowledge(g Reader, rev graph.Rev, rf *RoleFile) bool {
	if len(knowledgeOf(g, rf.File, rev)) > 0 {
		return true
	}
	for _, m := range rf.Members {
		if len(knowledgeOf(g, m, rev)) > 0 {
			return true
		}
	}
	return false
}

func contains(ids []graph.ID, id graph.ID) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

// roleKnowledge is the unit's own knowledge, the most specific first: on
// the target symbols and file, then on the unit's other files and the
// symbols they declare (each through its file), then on the unit node;
// within a step a requirement before a lesson before a decision, then by
// id. A record on a reuse or consumer file is that line's to show ("X
// applies" on the code line) and never a knowledge line (W-M1.23,
// AC-M1.5): a unit with no record of its own gets none, and a
// neighbour's record is not the unit's. On the W-M1.19 set 25 of 160
// knowledge lines stood on a unit with no record and 36 on a neighbour's.
// Each id maps to the file it was found through (the target file for the
// unit's own), so its line names that file and not another the record
// applies to.
func roleKnowledge(g Reader, c corpus, r Roles) ([]graph.ID, map[graph.ID]graph.ID) {
	seen := map[graph.ID]bool{}
	via := map[graph.ID]graph.ID{}
	var out []graph.ID
	step := func(pairs ...[2]graph.ID) {
		var found []graph.ID
		for _, p := range pairs {
			for _, k := range knowledgeOf(g, p[0], c.rev) {
				if !seen[k] {
					seen[k] = true
					via[k] = p[1]
					found = append(found, k)
				}
			}
		}
		sort.SliceStable(found, func(i, j int) bool {
			if a, b := kindRank(g, c.rev, found[i]), kindRank(g, c.rev, found[j]); a != b {
				return a < b
			}
			return found[i] < found[j]
		})
		out = append(out, found...)
	}
	var first, own [][2]graph.ID
	for _, id := range append(append([]graph.ID{}, r.Targets...), r.File) {
		first = append(first, [2]graph.ID{id, r.File})
	}
	step(first...)
	for _, f := range unitFiles(g, c.rev, r.Unit) {
		if f == r.File {
			continue
		}
		own = append(own, [2]graph.ID{f, f})
		for _, e := range g.Out(f, c.rev, graph.Declares) {
			own = append(own, [2]graph.ID{e.Dst, f})
		}
	}
	step(own...)
	step([2]graph.ID{r.Unit, r.File})
	return out, via
}

// unitFiles is the files a unit contains, by id, so a record two of them
// carry is found through the same one on every run.
func unitFiles(g Reader, rev graph.Rev, unit graph.ID) []graph.ID {
	var files []graph.ID
	for _, e := range g.Out(unit, rev, graph.Contains) {
		files = append(files, e.Dst)
	}
	sort.Slice(files, func(i, j int) bool { return files[i] < files[j] })
	return files
}

// kindRank orders knowledge kinds for one step: requirement, lesson,
// decision, then the rest.
func kindRank(g Reader, rev graph.Rev, id graph.ID) int {
	n, _ := g.Node(id, rev)
	switch n.Kind {
	case "requirement":
		return 0
	case "lesson":
		return 1
	case "decision":
		return 2
	}
	return 3
}
