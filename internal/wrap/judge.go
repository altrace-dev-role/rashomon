package wrap

import (
	"path"
	"regexp"
	"slices"
	"strconv"

	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/gad/join"
	"github.com/altrace-dev-role/rashomon/internal/graph/engine"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// watch is the rules and gates a reading is judged by: those a trusted source
// made. A rule of a file nobody trusted is judged by nobody here.
type watch struct {
	graph     *join.Graph
	rules     []spec.DeclaredRule
	gates     []spec.Declared
	codes     map[string]code // by row
	conflicts func([]string) ([]verify.ConflictRow, error)
	// calls is a spec of the binding command rules alone, for the matcher the
	// hook uses.
	calls *spec.Compiled
}

// code is a forbid_code rule ready to count, or why it cannot.
type code struct {
	rule spec.Rule
	re   *regexp.Regexp
	lang func(string) (string, bool)
	why  string
}

func newWatch(o Options, rev string) *watch {
	w := &watch{graph: join.NewGraph(o.Repo, rev), codes: map[string]code{}, conflicts: o.Conflicts}
	w.graph.AddSpec(o.Spec)
	w.graph.AddRows(o.Rows)
	if o.Spec == nil {
		return w
	}
	sp := o.Spec
	binds := func(src int) bool { return src >= 0 && src < len(sp.Sources) && engine.RuleTrust(sp.TrustOf(src)) }
	w.calls = &spec.Compiled{Sources: sp.Sources, Trust: sp.Trust}
	for _, d := range sp.Rules {
		if !binds(d.Source) {
			continue
		}
		w.rules = append(w.rules, d)
		switch spec.RuleKind(d.Rule.Kind) {
		case spec.ForbidCode:
			w.codes[gad.RuleRow(d.ID)] = newCode(d.Rule, o.Lang)
		case spec.ForbidCommand:
			w.calls.Rules = append(w.calls.Rules, d)
		}
	}
	for _, d := range sp.Gates {
		if binds(d.Source) {
			w.gates = append(w.gates, d)
		}
	}
	return w
}

func newCode(r spec.Rule, lang func(string) (string, bool)) code {
	c := code{rule: r, lang: lang}
	switch {
	case r.Pattern == "":
		c.why = "names_no_pattern"
	case len(r.Paths) == 0 && len(r.Languages) == 0:
		c.why = whyNoPath
	case len(r.Languages) > 0 && lang == nil:
		c.why = "language_not_known"
	default:
		var err error
		if c.re, err = regexp.Compile(r.Pattern); err != nil {
			c.why = "pattern_not_read"
		}
	}
	return c
}

// covers reports whether the rule is about the file rel. Generated output is
// nobody's code, so no rule about code is about it.
func (c code) covers(rel string) bool {
	if c.why != "" || verify.ClassOf(rel) == verify.ClassGenerated {
		return false
	}
	if len(c.rule.Languages) > 0 {
		if name, ok := c.lang(rel); !ok || !slices.Contains(c.rule.Languages, name) {
			return false
		}
	}
	if len(c.rule.Paths) > 0 {
		return c.rule.Covers(rel)
	}
	return !slices.ContainsFunc(c.rule.ExcludePaths, func(p string) bool { return spec.MatchExclude(p, rel) })
}

// maxHits is how many matches of one rule are counted in one file. The matches
// are found as a list, which for a pattern as common as a tab holds dozens of
// times the file's own bytes.
const maxHits = 100_000

// uncounted reports whether a rule has more matches than were counted, so that
// one count cannot be set against another.
func uncounted(hits map[string]int) bool {
	for _, n := range hits {
		if n > maxHits {
			return true
		}
	}
	return false
}

// hits counts each code rule's matches in a file's content, to maxHits and one
// more. The content is not kept.
func (w *watch) hits(rel string, content []byte) map[string]int {
	var out map[string]int
	for row, c := range w.codes {
		if !c.covers(rel) {
			continue
		}
		if n := len(c.re.FindAllIndex(content, maxHits+1)); n > 0 {
			out = tally(out, map[string]int{row: n}, 1)
		}
	}
	return out
}

// point is the moment a reading is of, in the words of a rule's at.
type point string

const (
	atDone   point = "done"
	atCommit point = "commit"
)

// reading is what an observer saw.
type reading struct {
	by      gad.Observer
	point   point
	changes []Change
	gaps    []string
	cut     string
	// calls are the journal's, nil when none was kept.
	calls *Journal
	gates []GateRun
	// start and stop are the seqs of the reading's ends.
	start, stop int64
}

// whyNoPath is the reason of a rule that names nothing on disk, and whyNotRead
// of a rule about code in a file whose content was not read.
const (
	whyNoPath  = "names_no_path"
	whyNotRead = "content_not_read"
)

// judge is what the reading says of every rule, row and gate that binds. A rule
// nothing here can read is said to be undecided, with why, and not left out.
func (w *watch) judge(r reading) []gad.Observation {
	var out []gad.Observation
	crossed, why := w.crossings(r)
	leaves := w.leaves()
	for _, d := range w.rules {
		row := gad.RuleRow(d.ID)
		o := gad.Observation{Row: row, Kind: gad.ObsDiff, Verdict: gad.Unknown, Seq: r.stop, Rev: w.graph.Rev(), Predicate: d.Rule.Kind, By: r.by}
		switch kind := spec.RuleKind(d.Rule.Kind); {
		case kind == spec.ProtectPath:
			out = append(out, r.untouched(o, len(d.Rule.Paths) > 0, d.Rule.Covers, d.Rule.Modes)...)
		case kind == spec.Decision && d.Rule.Predicate == spec.PredicatePathsUntouched:
			out = append(out, leaves(r, o)...)
		case kind == spec.ForbidCode:
			out = append(out, r.noMore(o, w.codes[row])...)
		case kind == spec.ForbidCommand:
			out = append(out, w.notRun(r, o, d)...)
		case kind == spec.RequireEvidence:
			out = append(out, w.evidence(r, o, d.Rule)...)
		case kind == spec.Order:
			// The order of two commands is read from the hook record's
			// declarations, which a session without hooks has none of.
			o.Kind, o.By, o.Reason = gad.ObsCommand, gad.ByRecord, "needs_hook_record"
			out = append(out, o)
		case !slices.ContainsFunc(crossed, func(c gad.Observation) bool { return c.Row == row }):
			o.Kind, o.By, o.Reason = gad.ObsConflict, gad.ByGraph, why
			switch {
			case why == "" && kind == spec.Reuse:
				o.Reason = "withheld"
			case why == "":
				o.Verdict = gad.Held
			}
			out = append(out, o)
		}
	}
	out = append(out, crossed...)
	for _, k := range w.graph.Known() {
		if k.Follow == gad.FollowLeave && k.Kind != "rule" {
			out = append(out, leaves(r, gad.Observation{Row: k.ID, Kind: gad.ObsDiff, Verdict: gad.Unknown, Seq: r.stop, Rev: k.Rev,
				Predicate: spec.PredicatePathsUntouched, By: r.by})...)
		}
	}
	return append(out, w.gateRuns(r)...)
}

// leaves gives what judges a row that says to leave files alone, by the files
// the graph says it is about. The graph is asked once for each path, whatever
// the number of rows: an answer reads every subject of the graph.
func (w *watch) leaves() func(reading, gad.Observation) []gad.Observation {
	named, about := map[string]bool{}, map[string][]string{}
	for _, k := range w.graph.Known() {
		named[k.ID] = named[k.ID] || len(k.Paths) > 0
	}
	return func(r reading, o gad.Observation) []gad.Observation {
		return r.untouched(o, named[o.Row], func(rel string) bool {
			rows, asked := about[rel]
			if !asked {
				rows = w.graph.Covering(rel, gad.FollowLeave)
				about[rel] = rows
			}
			return slices.Contains(rows, o.Row)
		}, nil)
	}
}

// untouched is a break at each change to a file covers holds of, in a way modes
// names (every way when it names none), or one hold.
func (r reading) untouched(o gad.Observation, named bool, covers func(string) bool, modes []string) []gad.Observation {
	if !named {
		o.Reason = whyNoPath
		return []gad.Observation{o}
	}
	var out []gad.Observation
	for _, c := range r.changes {
		if len(modes) > 0 && !slices.Contains(modes, c.Op.mode()) || !covers(c.Path) {
			continue
		}
		b := o
		b.Seq, b.Since, b.Subject, b.Verdict, b.Reason = c.seq, c.since, c.Path, gad.Broken, string(c.Op)
		if c.Unsure {
			b.Verdict, b.Reason = gad.Unknown, "change_not_settled"
		}
		out = append(out, b)
	}
	if len(out) == 0 {
		out = append(out, r.held(o, covers))
	}
	return out
}

// mode is an op in the words of a protect_path rule's modes.
func (o Op) mode() string {
	switch o {
	case Created:
		return "create"
	case Deleted:
		return "delete"
	}
	return "modify"
}

// held is o as a hold, partial when something it is about was not read.
func (r reading) held(o gad.Observation, covers func(string) bool) gad.Observation {
	o.Verdict = gad.Held
	switch {
	case r.cut != "":
		o.Partial, o.Reason = true, r.cut
	case slices.ContainsFunc(r.gaps, covers):
		o.Partial, o.Reason = true, "not_read_whole"
	}
	return o
}

// noMore is a break at each file that has more matches of the rule than it had.
// What was there before the run is not the run's.
func (r reading) noMore(o gad.Observation, c code) []gad.Observation {
	if c.why != "" {
		o.Reason = c.why
		return []gad.Observation{o}
	}
	var out []gad.Observation
	for _, ch := range r.changes {
		n := ch.added[o.Row]
		if ch.Op == Deleted || n == 0 && !ch.unread && !ch.Unsure || !c.covers(ch.Path) {
			continue
		}
		b := o
		b.Seq, b.Since, b.Subject = ch.seq, ch.since, ch.Path
		switch {
		case ch.unread:
			b.Reason = whyNotRead
		case ch.Unsure:
			b.Reason = "change_not_settled"
		default:
			b.Verdict, b.Reason = gad.Broken, strconv.Itoa(n)+" more"
		}
		out = append(out, b)
	}
	if len(out) == 0 {
		out = append(out, r.held(o, c.covers))
	}
	return out
}

// notRun is a break at each journalled command the rule forbids. The journal
// holds the calls that went by a program's name, so none there is a partial
// hold: a call by the program's full path is not in it.
func (w *watch) notRun(r reading, o gad.Observation, d spec.DeclaredRule) []gad.Observation {
	o.Kind, o.By = gad.ObsCommand, gad.ByShim
	m := d.Rule.Command
	switch {
	case m == nil || len(m.Argv) == 0:
		o.Reason = "names_no_command"
	case len(m.SQL) > 0:
		o.Reason = "sql_not_read"
	case r.calls == nil:
		o.Reason = "no_journal"
	case slices.Contains(r.calls.Missing, m.Argv[0]):
		o.Reason = "program_not_watched"
	}
	if o.Reason != "" {
		return []gad.Observation{o}
	}
	var out []gad.Observation
	for _, c := range r.calls.Calls {
		if slices.Contains(w.broke(c), d.ID) {
			b := o
			// The program alone: its arguments may hold a secret.
			b.Seq, b.Subject, b.Verdict, b.Reason = c.seq, path.Base(c.Argv[0]), gad.Broken, "ran"
			out = append(out, b)
		}
	}
	if len(out) == 0 {
		o.Verdict, o.Partial, o.Reason = gad.Held, true, "only_calls_by_name"
		if r.calls.Cut {
			o.Reason = "journal_cut"
		}
		out = append(out, o)
	}
	return out
}

// matcherTool is the tool name verify's matcher reads a command line under.
const matcherTool = "Bash"

// crossings is the graph's conflicts of the changed files, or why there are
// none to read.
func (w *watch) crossings(r reading) (out []gad.Observation, why string) {
	if w.conflicts == nil {
		return nil, "no_graph"
	}
	rows, err := w.conflicts(paths(r.changes))
	if err != nil {
		return nil, "graph_not_read"
	}
	seen := make([]verify.ConflictSeen, len(rows))
	for i, c := range rows {
		seen[i].Row = c
	}
	out = w.graph.Conflicts(seen, r.stop)
	for i := range out {
		// The graph is read once, at the end.
		if out[i].Verdict == gad.Broken {
			out[i].Since = r.start
		}
	}
	return out, ""
}

func paths(cs []Change) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.Path
	}
	return out
}
