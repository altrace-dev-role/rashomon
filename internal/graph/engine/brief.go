package engine

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/steer/render"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// Depth is how many hops the neighborhood reaches from the seeds.
const Depth = 2

// Brief is the pipeline's whole result for one prompt: what seeded, what
// was reached, how it ranked, what was kept, and the message delivered.
type Brief struct {
	Rev          graph.Rev
	Prompt       string
	Tokens       []string
	Weights      map[string]float64
	Scorer       string
	Seeds        []Seed
	Rows         []ScopeRow
	Roles        Roles
	Neighborhood int
	Candidates   []Candidate
	Lines        []Line
	Decisions    []Decision
	// Message is the brief as the model receives it: the task-preflight
	// graph template over the lines' slots (GRAPH-SLOT1), rendered under
	// the briefing cap; the zero Message when no line rendered.
	Message render.Message
	// Kept is how many lines Message carries, in Lines' order.
	Kept    int
	Elapsed time.Duration
	// Refused is Options.Refused, the files the index refused.
	Refused int
	// Expanded is the words Options.Lexicon added to the request's own for
	// Seeds and Rows; Tokens, Weights and Roles hold none of them.
	Expanded []Expansion
}

// Options selects the scorer and the path form. IDF weights each prompt
// token by ln((N+1)/df), N the nodes scored and df the nodes holding the
// token, so a word on half the graph counts for little; off, every token
// weighs 1. Rel maps a path as the graph holds it, relative to the index
// root, to the form the brief prints, relative to the hook's cwd; nil
// prints the graph's form.
type Options struct {
	IDF bool
	Rel func(string) string
	// Lessons is the ablation arm (buildLessons): knowledge nodes matched
	// by the prompt's words alone, no traversal, no rank.
	Lessons bool
	// Lexicon is words of the code by a term a request may use for them
	// (AD16): what a proposer said, read here as data (graph/lexicon). It
	// widens which related code Build looks at (corpus.expand) and says
	// nothing of what the request names; nil adds nothing.
	Lexicon map[string][]string
	// bands is the band of each cell (bands.go), calibration's when nil; a
	// test of how the roles become lines sets one that states every cell.
	bands bandFunc
	// unitRule is the rule that finds the request names no unit
	// (unnamed.go), the shipped one when nil; the measurement of the
	// registered rules sets each in turn.
	unitRule unitRule
	// PromptCut is whether the prompt is only the head the hook's reader
	// took (intent.MaxPromptBytes), so a harness frame whose close was cut
	// off is still read as one (harness.Cut).
	PromptCut bool
	// Refused is how many files the index refused (its header's
	// Refused): above 0, a reason that says the index holds no such
	// thing is not proven, since a refused file may declare it.
	Refused int
	// RankWeights is the repository's own weights of the five features a
	// candidate is ranked by (rankFeatures), .rashomon/rank.json as the
	// caller read it; nil ranks by the shipped sum. They order the related
	// lines and settle no role.
	RankWeights *[5]float64
}

func (o Options) band() bandFunc {
	if o.bands == nil {
		return calibrated
	}
	return o.bands
}

func (o Options) unit() unitRule {
	if o.unitRule == nil {
		return shippedUnitRule
	}
	return o.unitRule
}

func (o Options) rel() func(string) string {
	if o.Rel == nil {
		return func(p string) string { return p }
	}
	return o.Rel
}

// Build runs Scope, the roles stage (Parse, FindRoles, the unit rule),
// Traverse, Rank and Select over g at rev for prompt, puts the role lines
// before the related lines Select kept, bands them and takes out the
// withheld ones, binds each line's facts into its slot, and renders the
// brief, dropping the last line until the message fits the briefing cap.
// A harness notice is read off the prompt first, and a request that
// carries no task (notask.go) is sent no brief.
func Build(g *graph.Store, rev graph.Rev, prompt string, opt Options) Brief {
	if opt.Lessons {
		return buildLessons(g, rev, prompt, opt)
	}
	start := time.Now()
	req, held := notice(prompt, opt.PromptCut)
	b := Brief{Rev: rev, Prompt: prompt, Tokens: uniq(Tokens(req)), Scorer: "tf", Refused: opt.Refused}
	if opt.IDF {
		b.Scorer = "idf"
	}
	if held && strings.TrimSpace(req) == "" {
		return b.unsent(ruleNotice, "a harness notice, no request after it", start)
	}
	c := scan(g, rev)
	c.idf = opt.IDF
	b.Seeds, b.Rows, b.Weights = c.scope(req, opt)
	rel := opt.rel()
	outside := Outside(g, rev, rel)
	b.Roles = FindRoles(g, c, b.Rows, b.Weights, Parse(req), Names(g, c, req, b.Tokens, b.Weights), b.Tokens, outside)
	b.Roles.Unnamed = opt.unit()(c, b.Roles, req)
	if rule, why := noTask(b.Roles, b.Tokens); rule != "" {
		return b.unsent(rule, why, start)
	}
	// After the roles: what the lexicon adds says nothing of them.
	if b.Expanded = c.expand(b.Tokens, opt.Lexicon); len(b.Expanded) > 0 {
		b.Seeds, b.Rows = c.widen(b.Tokens, b.Weights, b.Expanded)
	}
	ids := make([]graph.ID, len(b.Seeds))
	for i, s := range b.Seeds {
		ids[i] = s.ID
	}
	nb := Traverse(g, ids, Depth, rev)
	b.Neighborhood = len(nb.Distance)
	b.Candidates = Rank(g, nb, b.Rows, outside, opt.RankWeights)
	related, decisions := Select(g, rev, b.Candidates)
	byID := map[graph.ID]Candidate{}
	for _, c := range b.Candidates {
		byID[c.ID] = c
	}
	b.Lines, b.Decisions = merge(g, rev, b.Roles, related, decisions, byID, opt.band())
	if held {
		b.Decisions = append([]Decision{{Why: noticeRead}}, b.Decisions...)
	}
	for i := range b.Lines {
		b.Lines[i].Slot = lineFact(g, rev, b.Lines[i], byID, rel)
	}
	b.bind()
	b.deliver()
	b.Elapsed = time.Since(start)
	return b
}

// bind binds each line's slot; a line the slot refuses is dropped with a
// decision naming the refusal, and the lines that bound close up.
func (b *Brief) bind() {
	kept := b.Lines[:0]
	for i, l := range b.Lines {
		v, err := slot.Bind(l.Slot)
		if err != nil {
			b.Decisions = append(b.Decisions, Decision{ID: l.Key, Line: i + 1, Why: "refused: " + err.Error()})
			continue
		}
		l.Slot = v.(slot.GraphLine)
		l.Text = v.Text()
		kept = append(kept, l)
	}
	b.Lines = kept
}

// deliver renders the bound lines through the task-preflight graph
// template, from all of them down to one, and keeps the first that
// renders; a line the ladder stepped past is dropped with a decision that
// says why the brief did not render with it: over the cap where the
// renderer refused the size alone (render.ErrOverCap), else the check that
// refused, so a line a check took out is not read as one the budget cut. A
// brief none of whose kept lines is keyed on the graph is empty.
func (b *Brief) deliver() {
	why := make([]string, len(b.Lines))
	for n := len(b.Lines); n > 0; n-- {
		m, err := render.New(pattern.TaskPreflight, b.binding(n, nil))
		if err == nil {
			b.Message, b.Kept = m, n
			break
		}
		why[n-1] = "dropped: over the brief's cap"
		if !errors.Is(err, render.ErrOverCap) {
			why[n-1] = "refused: " + err.Error()
		}
	}
	for i := b.Kept; i < len(b.Lines); i++ {
		b.Decisions = append(b.Decisions, Decision{ID: b.Lines[i].Key, Line: i + 1, Why: why[i]})
	}
	if !slices.ContainsFunc(b.Lines[:b.Kept], keyed) {
		b.Message, b.Kept = render.Message{}, 0
	}
}

// keyed is whether a line is keyed on a node of the graph: every line but
// the not-known line, so a brief that would say only what is not known is
// not sent.
func keyed(l Line) bool { return l.Key != "" }

// FirstKey is the key of the brief's first line keyed on a node, the row
// its finding names as its source (AD19); the not-known line is keyed on
// none. "" when no line is.
func (b Brief) FirstKey() graph.ID {
	if i := slices.IndexFunc(b.Lines, keyed); i >= 0 {
		return b.Lines[i].Key
	}
	return ""
}

// binding is the graph template's binding over the first n lines, in their
// record form when digest is set.
func (b Brief) binding(n int, digest func(string) string) render.TaskPreflightGraphBinding {
	return render.NewGraphBinding(slot.Revision(b.Rev.String()), slot.Count(len(b.Seeds)), slot.Count(b.Neighborhood), b.slots(n, digest))
}

// slots is the first n lines' slots, in their record form when digest is
// set.
func (b Brief) slots(n int, digest func(string) string) []slot.GraphLine {
	lines := make([]slot.GraphLine, 0, n)
	for _, l := range b.Lines[:n] {
		if digest != nil {
			lines = append(lines, l.Slot.Record(digest))
		} else {
			lines = append(lines, l.Slot)
		}
	}
	return lines
}

// Record is the message the steer line records at record scope v4: the
// kept lines in their record form, paths and sources as keyed digests and
// lists as counts, rendered through the same template.
func (b Brief) Record(digest func(string) string) (render.Message, error) {
	if b.Empty() {
		return render.Message{}, render.ErrNothing
	}
	return render.New(pattern.TaskPreflight, b.binding(b.Kept, digest))
}

// Empty is whether nothing rendered.
func (b Brief) Empty() bool { return b.Kept == 0 }

// Text is what the model receives.
func (b Brief) Text() string { return b.Message.Text() }

// Explain is the evidence tables for the person who typed the prompt: the
// prompt, its tokens with their weights, the scope rows with the words
// each matched, the candidates with every term, the budget decisions and
// each line's sentence. The typed verb prints it; the hook path writes
// Evidence.
func (b Brief) Explain() string {
	var toks []string
	for _, t := range b.Tokens {
		toks = append(toks, fmt.Sprintf("%s(%.2f)", t, b.Weights[t]))
	}
	return fmt.Sprintf("prompt: %q\nscorer: %s  tokens: %s\n", b.Prompt, b.Scorer, strings.Join(toks, " ")) + b.tables(true)
}

// roles is the frame and the unit claims, with the phrases' words when
// hits is set and their counts otherwise, then the roles by id.
func (b Brief) roles(hits bool) string {
	r := b.Roles
	var sb strings.Builder
	if hits {
		fmt.Fprintf(&sb, "\nnames: %s\n", namedWords(r.Named, b.Refused))
		if len(r.Derived) > 0 {
			fmt.Fprintf(&sb, "derived: %s\n", derivedWords(r.Derived))
		}
		fmt.Fprintf(&sb, "frame: targets %s; additions %s; constraints %s; uses %s; verbs %s\n", phrases(r.Frame.Targets), phrases(r.Frame.Additions), phrases(r.Frame.Constraints), phrases(r.Frame.Uses), r.Frame.Verbs)
		fmt.Fprintf(&sb, "units (phrase [%s], fallback %v; floor %.2f):\n", strings.Join(r.Target, " "), r.Fallback, UnitFloor)
	} else {
		fmt.Fprintf(&sb, "\nframe: targets %d; additions %d; constraints %d; uses %d; verbs %d\n", len(r.Frame.Targets), len(r.Frame.Additions), len(r.Frame.Constraints), len(r.Frame.Uses), len(r.Frame.Verbs))
		fmt.Fprintf(&sb, "units (phrase of %d tokens, fallback %v; floor %.2f):\n", len(r.Target), r.Fallback, UnitFloor)
	}
	for _, p := range r.Picks {
		kind := "label"
		if p.Callable {
			kind = "callable"
		}
		refused := b.why(p.Refused, hits)
		fmt.Fprintf(&sb, "  %-10s %5.2f of %5.2f  %-32s nodes %-3d %-8s prec %.2f mass %5.2f  %s\n", p.Class, p.Covered, p.Of, p.Path, len(p.Nodes), kind, p.Precision, p.Mass, refused)
	}
	if n := len(r.ReuseClaims); n > 0 {
		fmt.Fprintf(&sb, "reuse claims (%d; use, add, mass; via the addition's code; in unit; called outside):\n", n)
	}
	for i, cl := range r.ReuseClaims {
		if i == 8 {
			fmt.Fprintf(&sb, "  ... %d more\n", len(r.ReuseClaims)-i)
			break
		}
		fmt.Fprintf(&sb, "  use %6.2f add %6.2f mass %6.2f  via %-5v in %-5v out %-5v nodes %-3d %s\n", cl.Use, cl.Add, cl.Mass, cl.ViaAdd, cl.In, cl.Reused, cl.Nodes, cl.File)
	}
	why := b.why(r.Why, hits)
	fmt.Fprintf(&sb, "roles (%s): unit %s; basis %s; runner-up %s; file %s; targets %d; reuse %s; consumers %s; knowledge %s\n",
		why, r.Unit, r.Basis, r.RunnerUp, r.File, len(r.Targets), roleFiles(r.Reuse), roleFiles(r.Consumers), joinIDs(r.Knowledge))
	return sb.String()
}

// namedWords is R0's reading for Explain: each word, its kind and what
// it resolved to or why not; a why that is an absence over an index that
// refused files (refused above 0) is withheld.
func namedWords(n Named, refused int) string {
	if len(n.Words) == 0 {
		return "none"
	}
	out := make([]string, len(n.Words))
	for i, w := range n.Words {
		s := w.Word + " (" + w.Kind + ")"
		if w.Unit != "" {
			s += " -> " + w.Unit
		}
		if w.Node != "" {
			s += " " + string(w.Node)
		}
		if why := w.Why; why != "" {
			if refused > 0 && absent(why) {
				why = withheld(refused)
			}
			s += ": " + why
		}
		out[i] = s
	}
	return strings.Join(out, "; ")
}

// absentWhys is the closed table of the fragments by which a reason says
// the index holds no such thing: a named word that resolves to nothing,
// a target or head no unit names, a pronoun no clause names. Over an index
// that refused a file such a reason is not proven, since the refused file
// may hold the thing, so the tables print withheld in its place. A
// fragment is matched anywhere in the reason, so a refusal that wraps a
// named word's reason ("named 'w': ...") is caught too. Limit: the table
// fails open; an absence reason the engine builds later is printed as
// before until its fragment is added here.
var absentWhys = []string{
	" is not in the index", " is in no unit", " is not declared in ", " is declared in none of the ",
	"no one unit has the segment ", "no unit is named", "' names no unit", "no unit names the target",
	"no unit names the head '", "' stands for a thing no clause names",
}

// absent is whether reason s holds a fragment of absentWhys.
func absent(s string) bool {
	for _, f := range absentWhys {
		if strings.Contains(s, f) {
			return true
		}
	}
	return false
}

// withheld is what the tables print in place of an absence over an index
// that refused n files: a count, and no word of the request or the index,
// so the evidence file may keep it.
func withheld(n int) string { return fmt.Sprintf("withheld: the index refused %d file(s)", n) }

// why is a reason as the tables print it: withheld when it is an absence
// and the index refused files, its class when hits is unset (whyClass),
// and the reason itself otherwise.
func (b Brief) why(s string, hits bool) string {
	switch {
	case b.Refused > 0 && absent(s):
		return withheld(b.Refused)
	case !hits:
		return whyClass(s)
	}
	return s
}

// derivedWords is the S2 readings for Explain, token>name, in order.
func derivedWords(d map[string]string) string {
	keys := make([]string, 0, len(d))
	for k := range d {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for i, k := range keys {
		keys[i] = k + ">" + d[k]
	}
	return strings.Join(keys, " ")
}

func phrases(ps []Phrase) string {
	if len(ps) == 0 {
		return "none"
	}
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.String()
	}
	return strings.Join(out, " ")
}

func roleFiles(rfs []RoleFile) string {
	ids := make([]graph.ID, len(rfs))
	for i, rf := range rfs {
		ids[i] = rf.File
	}
	return joinIDs(ids)
}

func joinIDs(ids []graph.ID) string {
	if len(ids) == 0 {
		return "none"
	}
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = string(id)
	}
	return strings.Join(out, ", ")
}

// Evidence is Explain with nothing of the prompt: no prompt line, no
// token and no matched word on a scope row, only their counts. D160 reads
// the prompt in memory and stores it nowhere, so what the hook path writes
// under the store is the selection alone: the ids scored, reached, chosen
// and rendered, which the steer line carries too.
func (b Brief) Evidence() string {
	return fmt.Sprintf("scorer: %s  tokens: %d\n", b.Scorer, len(b.Tokens)) + b.tables(false)
}

// tables is the rev line and the scope, rank, select and render tables;
// hits says whether a scope row names the prompt words it matched or
// counts them.
func (b Brief) tables(hits bool) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "rev: %s  elapsed: %s\n", b.Rev, b.Elapsed)
	sb.WriteString(b.lexicon(hits))
	fmt.Fprintf(&sb, "\nscope (%d scored, %d seeds; floor %.2f, max %d):\n", len(b.Rows), len(b.Seeds), SeedFloor, MaxSeeds)
	for _, r := range b.Rows {
		mark := " "
		if r.Seed {
			mark = "*"
		}
		if hits {
			fmt.Fprintf(&sb, "%s %6.2f  %-8s %s  [%s]\n", mark, r.Score, r.Kind, r.ID, strings.Join(r.Hits, " "))
		} else {
			fmt.Fprintf(&sb, "%s %6.2f  %-8s %s  %d\n", mark, r.Score, r.Kind, r.ID, len(r.Hits))
		}
	}
	sb.WriteString(b.roles(hits))
	fmt.Fprintf(&sb, "\nrank (%d reached at depth %d):\n", b.Neighborhood, Depth)
	for _, c := range b.Candidates {
		reach := 0
		if c.Reach {
			reach = 1
		}
		fmt.Fprintf(&sb, "%6.2f  d=%d base=%.2f lex=%.2f know=%d reach=%d role=%s  %-8s %s  via %s\n", c.Score, c.Distance, c.Base, c.Lex, len(c.Knowledge), reach, c.PathRole, c.Kind, c.ID, c.Via)
	}
	fmt.Fprintf(&sb, "\nselect (budget %d lines):\n", MaxLines)
	for _, d := range b.Decisions {
		fmt.Fprintf(&sb, "line %d  %-22s %s\n", d.Line, d.Why, d.ID)
	}
	fmt.Fprintf(&sb, "\nrender (%d of %d lines kept, %d bytes, template %s):\n", b.Kept, len(b.Lines), len(b.Text()), b.Message.Template())
	for i, l := range b.Lines {
		mark := " "
		if i >= b.Kept {
			mark = "-"
		}
		fmt.Fprintf(&sb, "%s line %d  %s  (%s)\n", mark, i+1, l.Text, l.Key)
	}
	return sb.String()
}
