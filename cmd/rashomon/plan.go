package main

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/engine"
	"github.com/altrace-dev-role/rashomon/internal/graph/index"
	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang/gopg"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/intent"
	"github.com/altrace-dev-role/rashomon/internal/spec"
)

// planNames is what a plan's text names in the index under cwd: the index
// (store, header repository, root) and the diff the names make. The plan's
// text is not kept; only ids the index or the project holds are.
type planNames struct {
	Store *graph.Store
	Repo  string
	Root  string
	Diff  engine.Diff
	// Planned is the root-relative paths the plan names that the project
	// does not hold and whose parent directory it does (intent.ResolvePlan):
	// files the plan may add. They are not in Diff.
	Planned []string
	// Rows is the trusted rows under .rashomon/knowledge (hook.KnowHold),
	// the only rows the plan's rules compile from; Held is how many ids were
	// held for want of trust.
	Rows []knowledge.Row
	Held int
	// Unread is the listed files that are neither on disk nor in a directory
	// that is. For a plan's text it is empty, and planUnread fills it.
	Unread []string
}

// planSymbolMatches is how many symbols of one name a plan's text is read as
// naming; maxPlanPath is the longest path a note can carry (slot.Path).
const (
	planSymbolMatches = 4
	maxPlanPath       = 256
)

// planUnread is what planNamesOf passed over in n's plan text: each path it
// kept in neither list, each symbol the index holds past the first
// intent.MaxSymbolNames identifiers, and how many more symbols there are of a
// name with over planSymbolMatches. An identifier the index does not hold is
// no symbol here, first or fifth, and is not said. It is apart from
// planNamesOf because the hook, which says nothing of what it did not read,
// would pay its lookups.
func planUnread(plan []byte, cwd string, n planNames) []string {
	var out []string
	at := intent.Project{Root: n.Root, Cwd: cwd}
	seen := map[string]bool{}
	for _, p := range intent.NamedPaths(plan) {
		if seen[p] || len(seen) == maxPlanLookups {
			continue
		}
		seen[p] = true
		existing, planned := intent.ResolvePlan([]string{p}, at)
		if !slices.ContainsFunc(existing, func(rel string) bool { return slices.Contains(n.Diff.Files, graph.FileID(rel)) }) &&
			!slices.ContainsFunc(planned, func(rel string) bool { return slices.Contains(n.Planned, rel) }) {
			out = append(out, p)
		}
	}
	idents := planIdents(plan)
	held := make(map[string]int, len(idents))
	for _, id := range idents {
		held[id] = 0
	}
	for _, node := range n.Store.Nodes(n.Diff.Rev) {
		if node.Kind != "sym" {
			continue
		}
		// The whole name and what follows each dot in it, as planSymbols matches.
		for name, more := node.Attrs["name"], true; more; _, name, more = strings.Cut(name, ".") {
			if c, named := held[name]; named {
				held[name] = c + 1
			}
		}
	}
	for i, id := range idents {
		switch more := held[id] - planSymbolMatches; {
		case i >= intent.MaxSymbolNames && held[id] > 0:
			out = append(out, id)
		case i < intent.MaxSymbolNames && more > 0:
			out = append(out, fmt.Sprintf("%d more of the symbols named %s", more, id))
		}
	}
	return out
}

// maxPlanLookups bounds the paths planUnread looks up one by one. A plan that
// names more is past intent.MaxPaths, which the answer says of the whole text.
const maxPlanLookups = 256

// planIdents is every distinct identifier plan's text names, in order: the
// words intent reads (its token bytes) that it calls a name and no path.
func planIdents(plan []byte) []string {
	words := strings.FieldsFunc(string(plan[:min(len(plan), intent.MaxPromptBytes)]), func(r rune) bool {
		return r < utf8.RuneSelf && !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("._@+-/", r)
	})
	var out []string
	seen := map[string]bool{}
	for _, w := range words {
		w = strings.TrimRight(w, ".")
		if tok := []byte(w); !seen[w] && intent.Names(tok, false) && len(intent.NamedPaths(tok)) == 0 {
			seen[w] = true
			out = append(out, w)
		}
	}
	return out
}

// planNamesOf resolves the plan's named paths and symbols against the index
// found from cwd (graphBrief's lookup). false when there is no index or it
// cannot be read. A named path the index holds is a file with its unit; one
// it lacks (a file on disk the index has not read) is still a file, with
// the unit its claiming resolver gives: the Go resolver's, read from the
// path alone, else the unit configuredUnit reads. A named path not on disk
// is in Planned, never here. A named symbol adds its unit. The diff has a
// Rev, Touched and Files alone. The index is read with every knowledge row
// trust does not trust held (hook.HoldKnowledge), before any name resolves.
//
// With listed, plan is not read: listed is the files themselves, each
// resolved on its own as a plan's named path is, so none is lost to the cap
// on a text's paths.
func planNamesOf(plan []byte, cwd string, trust func() *hook.KnowBindings, listed ...string) (planNames, bool) {
	if len(plan) == 0 && len(listed) == 0 {
		return planNames{}, false
	}
	n, h, ok := planIndex(cwd, trust)
	if !ok {
		return planNames{}, false
	}
	var here []string
	var symUnits []graph.ID
	at := intent.Project{Root: n.Root, Cwd: cwd}
	if len(listed) == 0 {
		_, n.Planned = intent.ResolvePlan(intent.NamedPaths(plan), at)
		at.Symbols = planSymbols(n.Store, n.Diff.Rev, &symUnits)
		here = intent.Resolve(plan, false, at).Paths
	}
	for _, p := range listed {
		existing, planned := intent.ResolvePlan([]string{p}, at)
		here, n.Planned = append(here, existing...), append(n.Planned, planned...)
		if len(existing)+len(planned) == 0 {
			n.Unread = append(n.Unread, p)
		}
	}
	var reg lang.Registry
	reg.Register(gopg.Resolver{})
	wired := index.Wire()
	var files, units []graph.ID
	for _, rel := range here {
		fid := graph.FileID(rel)
		files = append(files, fid)
		if _, held := n.Store.Node(fid, n.Diff.Rev); held {
			if u := unitOf(n.Store, n.Diff.Rev, fid); u != "" {
				units = append(units, u)
			}
		} else if r, ok := reg.For(n.Root, rel); ok {
			if u, ok := r.Unit(n.Root, rel); ok {
				units = append(units, u)
			}
		} else if u, ok := configuredUnit(wired, n.Root, rel, h.Producers); ok {
			units = append(units, u)
		}
	}
	units = append(units, symUnits...)
	n.Diff.Touched = slices.Compact(slices.Sorted(slices.Values(units)))
	n.Diff.Files = slices.Compact(slices.Sorted(slices.Values(files)))
	return n, true
}

// planIndex is the index found from cwd as a plan's names resolve against
// it, with nothing named yet: every knowledge row trust does not trust is
// held (hook.HoldKnowledge). false when there is none or it cannot be read.
func planIndex(cwd string, trust func() *hook.KnowBindings) (planNames, graph.Header, bool) {
	if cwd == "" {
		return planNames{}, graph.Header{}, false
	}
	root := graph.FindIndex(cwd)
	if root == "" {
		return planNames{}, graph.Header{}, false
	}
	s, h, err := graph.LoadFile(root)
	if err != nil {
		return planNames{}, graph.Header{}, false
	}
	rev := graph.RevCommit(h.Rev.Commit)
	kh := hook.HoldKnowledge(s, rev, func() string { return baseline.Key(root) }, knowRowsAt(root), trust)
	return planNames{Store: s, Repo: h.Repo, Root: root, Rows: kh.Rows, Held: len(kh.Held) + len(kh.Changed),
		Diff: engine.Diff{Rev: rev}}, h, true
}

// configuredUnit is the unit of rel, a file on disk the index has not read
// and the Go resolver does not claim, from the resolver a hook reads rel
// through (index.Wire), configured for root. It is none where no resolver
// claims rel; where producers, the index header's, name no producer of
// rel's language or another version of it (lang.Registry.Unindexed, the
// check a hook makes before it reads a file); and where the configuration
// under root is refused. So the plan names no unit a hook would not read. A
// .go path never comes here: Wire's Go step reads go.mod and refuses one
// that is not a regular file, where the Go resolver answers from the path.
func configuredUnit(reg *lang.Registry, root, rel string, producers map[string]string) (graph.ID, bool) {
	if _, un := reg.Unindexed(root, rel, producers); un {
		return "", false
	}
	r, ok, err := reg.Claim(root, rel)
	if !ok || err != nil {
		return "", false
	}
	return r.Unit(root, rel)
}

// planSymbols answers intent's symbol lookup from the index's sym nodes at
// rev: a node whose name attr is the identifier or ends in "."+identifier.
// Every unit of a match is appended to units. At most planSymbolMatches
// matches an identifier.
func planSymbols(s *graph.Store, rev graph.Rev, units *[]graph.ID) func([]string) []intent.Symbol {
	return func(names []string) []intent.Symbol {
		var out []intent.Symbol
		seen := map[string]int{}
		for _, n := range s.Nodes(rev) {
			if n.Kind != "sym" {
				continue
			}
			for _, name := range names {
				got := n.Attrs["name"]
				if got != name && !strings.HasSuffix(got, "."+name) || seen[name] == planSymbolMatches {
					continue
				}
				seen[name]++
				u := unitOf(s, rev, n.ID)
				if u == "" {
					continue
				}
				*units = append(*units, u)
				out = append(out, intent.Symbol{Name: name, Dir: strings.TrimPrefix(string(u), "unit:"), Callers: len(s.In(n.ID, rev, graph.Calls))})
			}
		}
		return out
	}
}

// The kinds of a PlanFact, from the engine's rows: the three conflicts the
// plan check reads and the boundary caution.
const (
	PlanKindProtect   = "protect_path"
	PlanKindUntouched = "paths_untouched"
	PlanKindDecision  = "decision"
	PlanKindBoundary  = "boundary"
)

// PlanFact is one (path, rule) the plan check found: a path as the plan
// named it and a rule that covers it. Planned says the path is one the
// project does not hold yet (intent.ResolvePlan), which reaches path rules
// alone (a planned file has no unit, symbols or imports). Subject is the
// conflict's subject as the lines print it (the path, or a unit or symbol
// for a decision), which planWord may cut short. Path is the whole path when
// the subject is a file, never cut, since it is what a note names and keys by,
// and "" otherwise; Over says the subject is a file whose path is past
// maxPlanPath, which no note can carry: Path is "" and it is counted, not
// named. A boundary caution is From in Subject and To in To. Source is the knowledge
// row a decision was compiled from and Trust the trust of the spec source
// that declared the rule ("trusted" for a rule of an approved row).
type PlanFact struct {
	Path, Subject, To string
	Planned, Over     bool
	RuleID, Kind      string
	Source, Trust     string
}

// PlanFacts is the plan-time check over the index under cwd, one fact per
// (path, rule), in the order PlanLines prints them: the conflicts in the
// engine's order, then the boundary cautions, then the planned files' path
// rules. The spec is the caller's (hook.DiscoverSpec, as brief.go reads it),
// never discovered here. It writes nothing and returns nil, false when there
// is no index or nothing to say. It reads no knowledge binding, so every row
// of the repository's .rashomon folder is held (planFacts).
func PlanFacts(plan []byte, cwd string, sp *spec.Compiled) ([]PlanFact, bool) {
	return planFacts(plan, cwd, sp, nil)
}

// planFacts is PlanFacts under the knowledge bindings trust gives, read on
// first use: the index the plan's names resolve against holds every row
// they do not trust (hook.HoldKnowledge, in planNamesOf), and only the
// trusted rows under .rashomon/knowledge compile rules; nil trusts nothing.
func planFacts(plan []byte, cwd string, sp *spec.Compiled, trust func() *hook.KnowBindings) ([]PlanFact, bool) {
	n, ok := planNamesOf(plan, cwd, trust)
	if !ok {
		return nil, false
	}
	facts, _ := factsOf(n, sp)
	return facts, len(facts) > 0
}

// factsOf is the facts over what a plan named, nil for none, and how many
// rules they were read against (engine.RulesFor), which tells a plan no rule
// covers from a project with no rule to cover one.
func factsOf(n planNames, sp *spec.Compiled) ([]PlanFact, int) {
	rules := engine.RulesFor(sp, n.Rows, n.Store, n.Repo, n.Diff.Rev)
	byID := map[string]engine.Rule{}
	for _, r := range rules {
		byID[r.ID] = r
	}
	var facts []PlanFact
	for _, c := range engine.Conflicts(n.Store, n.Diff, rules) {
		r := byID[c.RuleID]
		subject, file := strings.CutPrefix(string(c.Subject), "file:")
		f := PlanFact{Subject: planWord(subject), RuleID: r.ID, Source: r.Source, Trust: planTrust(sp, r.ID)}
		if file {
			f.Path, f.Over = planPath(subject)
		}
		switch {
		case c.Kind == engine.ConflictProtectedPath:
			f.Kind = PlanKindProtect
		case c.Kind == engine.ConflictDecisionContradicted && r.Predicate == spec.PredicatePathsUntouched:
			f.Kind = PlanKindUntouched
		case c.Kind == engine.ConflictDecisionContradicted:
			f.Kind = PlanKindDecision
		default:
			continue
		}
		facts = append(facts, f)
	}
	for _, c := range engine.BoundaryCautions(n.Diff.Touched, rules) {
		facts = append(facts, PlanFact{Subject: string(c.From), To: string(c.To), RuleID: planWord(c.RuleID),
			Kind: PlanKindBoundary, Trust: planTrust(sp, c.RuleID)})
	}
	return append(facts, plannedFacts(n, rules, sp)...), len(rules)
}

// plannedFacts is the path rules the planned files fall under: a protect_path
// rule matching on its Paths (ruling 5: no boundary, decision or duplicate
// rule reads a file that has no unit yet). One fact a (file, rule).
func plannedFacts(n planNames, rules []engine.Rule, sp *spec.Compiled) []PlanFact {
	if len(n.Planned) == 0 {
		return nil
	}
	var paths []engine.Rule
	for _, r := range rules {
		if r.Kind == string(spec.ProtectPath) && len(r.Paths) > 0 {
			paths = append(paths, r)
		}
	}
	files := make([]graph.ID, len(n.Planned))
	for i, rel := range n.Planned {
		files[i] = graph.FileID(rel)
	}
	var out []PlanFact
	for _, c := range engine.Conflicts(n.Store, engine.Diff{Rev: n.Diff.Rev, Files: files}, paths) {
		if c.Kind != engine.ConflictProtectedPath {
			continue
		}
		subject := strings.TrimPrefix(string(c.Subject), "file:")
		path, over := planPath(subject)
		out = append(out, PlanFact{Path: path, Over: over, Subject: planWord(subject), Planned: true, RuleID: c.RuleID,
			Kind: PlanKindProtect, Trust: planTrust(sp, c.RuleID)})
	}
	return out
}

// planPath is p as a fact's Path: whole, or "" and over for one no note can
// carry, where one such path would cost the note every other.
func planPath(p string) (path string, over bool) {
	if len(p) > maxPlanPath {
		return "", true
	}
	return p, false
}

// planTrust is the trust word of the spec source that declared rule id, and
// "trusted" for a rule that is no spec's (one compiled from an approved
// knowledge row).
func planTrust(sp *spec.Compiled, id string) string {
	if sp != nil {
		for _, d := range sp.Rules {
			if d.Rule.ID == id {
				return string(sp.TrustOf(d.Source))
			}
		}
	}
	return string(spec.Trusted)
}

// PlanLines is the plan-time check over the index under cwd: at most two
// lines, one finding, rendered over PlanFacts (the spec is the caller's, as
// there). Path-rule lines lead (protect_path, then paths_untouched), then
// another decision's, then a boundary caution. A planned file has no line
// here; the hook's note names it. It writes nothing and returns nil, false
// when there is no index or nothing to say. As PlanFacts, it trusts no
// knowledge row.
func PlanLines(plan []byte, cwd string, sp *spec.Compiled) ([]string, bool) {
	return planLines(plan, cwd, sp, nil)
}

// planLines is PlanLines over planFacts under the knowledge bindings trust
// gives; nil trusts nothing.
func planLines(plan []byte, cwd string, sp *spec.Compiled, trust func() *hook.KnowBindings) ([]string, bool) {
	facts, ok := planFacts(plan, cwd, sp, trust)
	if !ok {
		return nil, false
	}
	var protect, untouched, decision, caution []string
	for _, f := range facts {
		switch {
		case f.Planned:
		case f.Kind == PlanKindProtect:
			protect = append(protect, planFactText(f))
		case f.Kind == PlanKindUntouched:
			untouched = append(untouched, planFactText(f))
		case f.Kind == PlanKindDecision:
			decision = append(decision, planFactText(f))
		case f.Kind == PlanKindBoundary:
			caution = append(caution, planFactText(f))
		}
	}
	var lines []string
	for _, group := range [][]string{protect, untouched, decision, caution} {
		lines = append(lines, group...)
	}
	if len(lines) == 0 {
		return nil, false
	}
	return lines[:min(len(lines), 2)], true
}

// planFactText is one fact in words. Every word is a repository's, a path's or a
// rule's, and planWord leaves in it a character that reorders what is read, so
// each is quoted where it holds one (shown).
func planFactText(f PlanFact) string {
	r := engine.Rule{ID: f.RuleID, Source: f.Source}
	switch {
	case f.Planned:
		return fmt.Sprintf("the plan adds %s; rule %s protects that path", shown(f.Subject), shown(planWord(f.RuleID)))
	case f.Kind == PlanKindProtect:
		return fmt.Sprintf("the plan names %s; rule %s protects that path", shown(f.Subject), shown(planWord(f.RuleID)))
	case f.Kind == PlanKindUntouched:
		return fmt.Sprintf("the plan names %s; %s says it stays untouched", shown(f.Subject), planDecision(r))
	case f.Kind == PlanKindDecision:
		return fmt.Sprintf("the plan touches %s; %s applies", shown(f.Subject), planDecision(r))
	}
	from, to := shown(f.Subject), shown(f.To)
	return fmt.Sprintf("the plan names %s and %s; rule %s forbids edges from %s into %s", from, to, shown(f.RuleID), from, to)
}

// planDecision names a decision rule, with the knowledge row it was
// compiled from when it has one.
func planDecision(r engine.Rule) string {
	if r.Source == "" {
		return "decision " + shown(planWord(r.ID))
	}
	return fmt.Sprintf("decision %s (%s)", shown(planWord(r.ID)), shown(planWord(r.Source)))
}

// planWord is s as one printable token: control characters dropped, and one
// over 60 runes cut there and ended with "…", so a cut path is never taken for
// a file's.
func planWord(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	n := 0
	for i := range s {
		if n == 60 {
			return s[:i] + "…"
		}
		n++
	}
	return s
}
