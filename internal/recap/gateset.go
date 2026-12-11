package recap

import (
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// The turn gates of a view and the words that name them, moved here from
// value.go unchanged (Law 10): which gates passed, by name, by set and by
// call, where a green run's outcome was read from, and the unnamed-write
// row's clauses. TestFUN15b scans this file as it scans value.go.

// gateSet is the turn gates of a view and the programs that name them.
// short names a gate whose last run had other arguments without its id
// (fitted's last step). own is the snapshot's ProjectRoot, the repository a
// clause naming none speaks of (ruling 131 (a)); step is the rung of the path
// ladder (pathForms) another repository is named at (place, fitted).
type gateSet struct {
	gates    []verify.GateState
	programs map[string]string
	short    bool
	own      string
	step     int
}

// turnGates is the rows the end line reads (verify.LineGates, ruling 185 item
// 2): the turn gates, each row that counts and is not green on the turn, and
// each counted red wherever it stands; the stored flag's reader names the
// same rows, so every lead picker reads them.
func turnGates(v verify.StopView) gateSet {
	return gateSet{gates: verify.LineGates(v.Snap.Gates), programs: v.Programs, own: v.Snap.ProjectRoot}
}

// place is root as the line names it where it is a repository other than the
// snapshot's (own): the path at the ladder's rung t.step (pathForms), its
// shortest past the last rung, unshown where the path slot admits no tail;
// "" where root is own, or either is not known, so the clause names none
// (ruling 183 (c)).
func (t gateSet) place(root string) string {
	if root == "" || t.own == "" || root == t.own {
		return ""
	}
	home, _ := os.UserHomeDir() // "" where it is not known: no "~/"
	forms := pathForms(root, home)
	if len(forms) == 0 {
		return unshown
	}
	return forms[min(t.step, len(forms)-1)]
}

// subject is g's name as the subject of a sentence that places no run, with
// " in " and its repository where that is not the snapshot's (place): the
// unknown row's wrapped and questioned lines, which name no time.
func (t gateSet) subject(g *verify.GateState) string {
	if p := t.place(g.Root()); p != "" {
		return t.name(g) + " in " + p
	}
	return t.name(g)
}

// first is the first turn gate in state s, nil with none.
func (t gateSet) first(s verify.State) *verify.GateState {
	for i := range t.gates {
		if t.gates[i].State == s {
			return &t.gates[i]
		}
	}
	return nil
}

// kindRank is a gate kind's place in the red row (ruling 137, row T85):
// tests first, then type checks, builds (a make, ninja, Maven, Gradle or npm,
// yarn or pnpm run target is a build), lints, scans and custom gates, then
// any other kind.
func kindRank(kind string) int {
	switch kind {
	case "test":
		return 0
	case "typecheck":
		return 1
	case "build":
		return 2
	case "lint":
		return 3
	case "scan":
		return 4
	case "custom":
		return 5
	}
	return 6
}

// leadRed is the red turn gate the red row leads with: the first of the best
// kind (kindRank), in the snapshot's order inside a kind, so the lead never
// follows the spelling of a gate's id (row T85); nil with none. red and
// leadGate both read it, so the owed blocks put the line's lead first.
func (t gateSet) leadRed() *verify.GateState {
	var lead *verify.GateState
	for i := range t.gates {
		if g := &t.gates[i]; g.State == verify.Red && (lead == nil || kindRank(g.Kind) < kindRank(lead.Kind)) {
			lead = g
		}
	}
	return lead
}

// otherReds is the red gates of the projects the turn ran in (OnTurn), and
// each counted red the line reads wherever it stands (verify.LineRows, ruling
// 183 (b)), other than lead, required or not, by kindRank and in the
// snapshot's order inside a kind (rulings 146 and 149): the failed checks the
// red row names after its lead. Where the owed lines print (owedPrints), a
// gate they name is left out, so no failed check is named twice.
func otherReds(v verify.StopView, lead *verify.GateState) []*verify.GateState {
	owed := owedPrints(v)
	line := verify.LineRows(v.Snap.Gates)
	var others []*verify.GateState
	for i := range v.Snap.Gates {
		g := &v.Snap.Gates[i]
		if g.State != verify.Red || !g.OnTurn() && !line[i] || (g.Gate == lead.Gate && g.Family == lead.Family) {
			continue
		}
		if owed && slices.ContainsFunc(v.Owed, func(row verify.OwedGate) bool { return row.Gate == g.Gate }) {
			continue
		}
		others = append(others, g)
	}
	slices.SortStableFunc(others, func(left, right *verify.GateState) int {
		return kindRank(left.Kind) - kindRank(right.Kind)
	})
	return others
}

// alsoFailed is the red row's clause after its lead (way R of ruling 149):
// the other failed checks (otherReds), each named, where there are at most k
// of them, else their count; "" with none. k is the fit loop's (fitted), never
// below 1, so a lone other is always named; the short form changes no word.
func (t gateSet) alsoFailed(v verify.StopView, lead *verify.GateState, k int) string {
	others := otherReds(v, lead)
	switch {
	case len(others) == 0:
		return ""
	case len(others) > k:
		return "; also " + strconv.Itoa(len(others)) + " more failed checks"
	}
	names := make([]string, len(others))
	for pos, g := range others {
		names[pos] = t.otherFailed(g)
	}
	last := len(names) - 1
	if last == 0 {
		return "; also " + names[0]
	}
	return "; also " + strings.Join(names[:last], ", ") + " and " + names[last]
}

// otherFailed names a failed check after the red row's lead: its name, how
// it ended and its call, never when its run was, since its call number dates
// it (ruling 149 item 3), and its repository where that is not the
// snapshot's (place, ruling 183 (c)). A run read from a wrapper's output
// failed in that wrapper, and a run whose outcome was read from its output
// failed, as the lead's words have them.
func (t gateSet) otherFailed(g *verify.GateState) string {
	in := ""
	if p := t.place(g.Root()); p != "" {
		in = " in " + p
	}
	if wrap(g) == verify.WrapRead {
		return t.name(g) + " failed in " + ranIn(g) + in + " (call " + seqOf(g) + ")"
	}
	verb := exitWords(g.LastRun)
	if g.LastRun != nil && g.LastRun.OutcomeFrom == verify.SourceOutput {
		verb = "failed"
	}
	return t.name(g) + " " + verb + in + " (call " + seqOf(g) + ")"
}

// name is the id of a gate a trusted spec declares, in the slot's quote;
// else g's program word, else its kind: with no program word, or with a
// prefix word in its place. With short, a gate whose last run had other
// arguments skips the id. The inferred gate's name is labelled while its
// trust says the index has not seen a test run (GATE-INFER1, W3', W4); with
// short, only where it is green with a pass that counts (not PassNotCounted),
// a pass line (F-614-4 (b), the PM's bounded word): a not-run, failed or
// required-after-a-pass line keeps the shipped drop.
func (t gateSet) name(g *verify.GateState) string {
	if id, ok := strings.CutPrefix(g.Gate, specPrefix); ok && len(id) <= maxIDName && !(t.short && otherArgs(g)) {
		if p := slot.Program(id); p.Validate() == nil {
			return p.Text()
		}
	}
	n := g.Kind
	if p := t.programs[g.Gate]; p != "" && !slices.Contains(prefixWords, p) {
		n = p
	}
	if g.Source == verify.SourceInferred && g.Trust == verify.SourceInferred && (!t.short || g.State == verify.Green && !g.PassNotCounted()) {
		n += inferredLabel
	}
	return n
}

// inferredLabel follows the name of a gate read from the project's files
// that the index has not yet seen run (GATE-INFER1).
const inferredLabel = " (inferred)"

// fromOutput is the provenance clause where a green turn gate's last run had
// its outcome read from its output, else "". The sentence before it lists the
// green programs, so with every one of them read from output the clause stands
// alone (readFromOutput); with only some, it names them, and the others read
// as the exit status they had.
func (t gateSet) fromOutput() string {
	var read, all []string
	for i := range t.gates {
		g := &t.gates[i]
		if g.State != verify.Green || wrap(g) != verify.WrapNone {
			// A wrapped green says where it was read in its own words.
			continue
		}
		n := t.name(g)
		if !contains(all, n) {
			all = append(all, n)
		}
		if g.LastRun != nil && g.LastRun.OutcomeFrom == verify.SourceOutput && !contains(read, n) {
			read = append(read, n)
		}
	}
	switch {
	case len(read) == 0:
		return ""
	case len(read) == len(all):
		return readFromOutput
	}
	return " (" + joinNames(read) + " " + strings.TrimPrefix(readFromOutput, " (")
}

// fromOutput is readFromOutput for a run that had its outcome from its output.
func fromOutput(r *verify.RunRef) string {
	if r != nil && r.OutcomeFrom == verify.SourceOutput {
		return readFromOutput
	}
	return ""
}

// droppingStage is the words that say which stage of a pipe hid a masked
// run's result, "the pipe to head" for a stage that drops the summary (head,
// grep, wc, sort, cut) and "a pipe" for one no list names; "" where the run
// names no stage (a record before schema 8, or a status hidden by something
// that is not a pipe) or the stage keeps the summary, whose output simply did
// not say.
func droppingStage(r *verify.RunRef) string {
	if r == nil || r.MaskedBy == 0 || shape.MaskedByKeeps(r.MaskedBy.String()) {
		return ""
	}
	if r.MaskedBy.String() == "other" {
		return "a pipe"
	}
	return "the pipe to " + r.MaskedBy.String()
}

// passed is the green turn gates as the sentence says they passed, in
// order: the distinct names of those whose last run was their own words, at
// most k named and then `and <n> more`, with "passed"; then those bound at
// their runner with other words (RunRef.OtherArgs) with "ran with other
// arguments and passed", each named and never folded into the count, so no
// line says the gate passed of a run that was not its own (GATE-BIND1, D-c);
// then each read from a wrapper's output (RunRef.Wrapped) with "ran in a
// wrapper (call N) and passed", "ran in tox" for a tox or nox call (ranIn;
// WRAPPER-RUN1), where a green whose pass is that call's is said once
// (inGreenCall). other reports a gate of the
// second or third kind, whose words place its run in place of "after the
// last edit"; "" with no green gate.
func (t gateSet) passed(k int) (s string, other bool) {
	return t.greens(k, true)
}

// passedFramed is passed for a frame that puts the green run's call after
// the phrase (the ran-only and unnamed-write rows): a wrapped run reads "ran
// in a wrapper and passed" ("ran in tox and passed"), and the frame's index
// is the line's one.
func (t gateSet) passedFramed(k int) (s string, other bool) {
	return t.greens(k, false)
}

// passedWhere is passed with every green of a repository other than the
// snapshot's named (9(g), the owner's item (mm), ruling 197 item 7): the
// start repository's greens first in the usual words, then tail (" after the
// last edit"), where they are all in their own words or always is set; then
// each other repository's, "; "-joined, own words with elsewhere's phrase
// ("in '<repo>' after the last edit there", "in '<repo>' in this turn"),
// other arguments and wrappers with "in '<repo>'". With no green elsewhere
// it is passed's line with tail, letter for letter.
func (t gateSet) passedWhere(v verify.StopView, k int, tail string, always bool) string {
	s, _ := t.greensBy(k, greenWords{indexed: true, named: true, v: &v, tail: tail, always: always})
	return s
}

// passedBeside is the red row's clause for the repositories no failed check
// stands in (the owner's item (s); row T33, ruling 219 item 3): "; " and
// passedWhere's words for the green line gates there, the start repository's
// in the usual words and another's by name (item (mm)), then the clause that
// says which were read from their output; "" with none. A repository a failed
// check stands in, named or counted after the lead (otherReds' rows), has the
// failure for its outcome, so a pass there is not named and a line about one
// repository keeps its words. Only on a turn that wrote: with no edit, "after
// the last edit" would name none of this turn's, and the line keeps 1.0's
// words. A gate's repository is its root, the snapshot's where it has none;
// a snapshot with no root of its own names nothing here.
func (t gateSet) passedBeside(v verify.StopView, k int) string {
	failed, ok := t.besideFailed(v)
	if !ok {
		return ""
	}
	u := t
	u.gates = nil
	for i := range t.gates {
		if g := &t.gates[i]; g.State == verify.Green && !failed[t.repoOf(g)] {
			u.gates = append(u.gates, *g)
		}
	}
	if len(u.gates) == 0 {
		return ""
	}
	return "; " + u.passedWhere(v, k, " after the last edit", true) + u.fromOutput()
}

// repoOf is g's repository: its root, the snapshot's where it has none.
func (t gateSet) repoOf(g *verify.GateState) string {
	if r := g.Root(); r != "" {
		return r
	}
	return t.own
}

// besideFailed is what the red row's two clauses about the other repositories
// share, passedBeside's and notRunBeside's (ruling 229 item 3: the guards and
// the failed set from one helper): the repositories a failed check stands in,
// by repoOf, and whether the clauses speak at all. They do not on a snapshot
// with no root of its own, which names no repository, nor on a turn that
// wrote nothing, where "after the last edit" would name none of this turn's.
// A failed check is a red gate the turn ran in (OnTurn) or a red the end line
// reads wherever it stands (verify.LineRows), the rows the lead and the
// "also failed" clause name.
func (t gateSet) besideFailed(v verify.StopView) (failed map[string]bool, ok bool) {
	if t.own == "" || v.Turn.Writes == 0 {
		return nil, false
	}
	line := verify.LineRows(v.Snap.Gates)
	failed = map[string]bool{}
	for i := range v.Snap.Gates {
		if g := &v.Snap.Gates[i]; g.State == verify.Red && (g.OnTurn() || line[i]) {
			failed[t.repoOf(g)] = true
		}
	}
	return failed, true
}

// notRunBeside is the red row's clause for the checks the turn's own edit left
// not run, in the repositories no failed check stands in (the owner's item
// (s), "failed or not run"; row T33, ruling 226 item 3): "; " and
// notRunAfter's words, the ones the verified row prints for the same gate
// (value.go), for each line gate whose last run an edit of this turn at its
// root came after (verify's NotRunSinceEdit, that write at or after the
// turn's first call). A repository last edited in an earlier turn keeps S5's
// row (sinceEarlier), which speaks of the edit and not of this turn; one a
// failed check stands in has the failure for its outcome, as passedBeside has
// it. Each gate is named whole and k does not cap them: the product prints no
// counted words for checks not run, so a fold would be the first, and the row
// grows with the repositories times their gates (ruling 229 item 3, which asks
// the longest row be measured). The same words twice name one gate once.
func (t gateSet) notRunBeside(v verify.StopView) string {
	failed, ok := t.besideFailed(v)
	if !ok {
		return ""
	}
	first := thisTurn(v)
	var clause []string
	for i := range t.gates {
		g := &t.gates[i]
		if !g.NotRunSinceEdit() || g.LastWrite.Seq < first || failed[t.repoOf(g)] {
			continue
		}
		if words := t.notRunAfter(g); !slices.Contains(clause, words) {
			clause = append(clause, words)
		}
	}
	if len(clause) == 0 {
		return ""
	}
	return "; " + strings.Join(clause, "; ")
}

// framedWhere is passedFramed with every green of another repository named
// "in '<repo>'": the frame's call places the run, so no edit phrase follows.
func (t gateSet) framedWhere(k int) string {
	s, _ := t.greensBy(k, greenWords{named: true})
	return s
}

// greenElsewhere reports a green turn gate of a repository other than the
// snapshot's, one passedWhere names.
func (t gateSet) greenElsewhere() bool {
	for i := range t.gates {
		if g := &t.gates[i]; g.State == verify.Green && t.place(g.Root()) != "" {
			return true
		}
	}
	return false
}

// notRunAfter is a gate not run after the last edit at its own repository:
// "<gate> not run after the last edit" at the snapshot's, "<gate> not run in
// <place> after the last edit there" at another's.
func (t gateSet) notRunAfter(g *verify.GateState) string {
	if p := t.place(g.Root()); p != "" {
		return t.name(g) + " not run in " + p + " after the last edit there"
	}
	return t.name(g) + " not run after the last edit"
}

// greens is passed's sentence; indexed puts each wrapped run's call in its
// own phrase. It names no repository.
func (t gateSet) greens(k int, indexed bool) (s string, other bool) {
	return t.greensBy(k, greenWords{indexed: indexed})
}

// greenWords is how greensBy words the green turn gates.
type greenWords struct {
	indexed bool // each wrapped run's call in its own phrase
	// named groups the greens by repository, the snapshot's first, and names
	// each other one; v, where set, gives own-word greens there elsewhere's
	// phrase, else they read "in '<repo>'".
	named bool
	v     *verify.StopView
	// tail follows the snapshot's own greens where they are all in their own
	// words, or always.
	tail   string
	always bool
}

// greensBy is greens grouped by repository where w.named (each a place's
// own-word greens, by phrase; its other-argument greens; its wrapped ones),
// the start repository's group first and capped at k as passed caps it, each
// other repository's printed whole (the owner's item (dd)); groups "; "-
// joined. Without w.named there is one group and the line is passed's.
func (t gateSet) greensBy(k int, w greenWords) (s string, other bool) {
	type ownAt struct {
		phrase string
		names  []string
	}
	type group struct {
		in              string // " in <place>", "" at the snapshot's root
		own             []ownAt
		others, wrapped []string
	}
	groups := []*group{{}}
	at := func(in string) *group {
		for _, gr := range groups {
			if gr.in == in {
				return gr
			}
		}
		gr := &group{in: in}
		groups = append(groups, gr)
		return gr
	}
	for i := range t.gates {
		g := &t.gates[i]
		if g.State != verify.Green {
			continue
		}
		in, phrase := "", ""
		if w.named {
			if p := t.place(g.Root()); p != "" {
				in, phrase = " in "+p, " in "+p
				if w.v != nil {
					var seq int64
					if g.LastRun != nil {
						seq = g.LastRun.Seq
					}
					phrase, _ = elsewhere(*w.v, g, seq, p)
				}
			}
		}
		gr := at(in)
		switch n := t.name(g); {
		case wrap(g) == verify.WrapRead:
			call := ""
			if w.indexed {
				call = " (call " + seqOf(g) + ")"
			}
			if ran := n + " ran in " + ranIn(g) + call + " and passed" + in; !contains(gr.wrapped, ran) {
				gr.wrapped = append(gr.wrapped, ran)
			}
		case t.inGreenCall(g, n):
			// Its pass is the wrapped green's call's, named in that phrase.
		case otherArgs(g):
			if !contains(gr.others, n) {
				gr.others = append(gr.others, n)
			}
		default:
			j := slices.IndexFunc(gr.own, func(o ownAt) bool { return o.phrase == phrase })
			if j < 0 {
				gr.own, j = append(gr.own, ownAt{phrase: phrase}), len(gr.own)
			}
			if !contains(gr.own[j].names, n) {
				gr.own[j].names = append(gr.own[j].names, n)
			}
		}
	}
	var lines []string
	for i, gr := range groups {
		var parts []string
		capAt := max(k-len(gr.others)-len(gr.wrapped), 1)
		for _, o := range gr.own {
			if i == 0 && len(o.names) > capAt {
				parts = append(parts, strings.Join(o.names[:capAt], ", ")+" and "+strconv.Itoa(len(o.names)-capAt)+" more passed"+o.phrase)
			} else {
				parts = append(parts, joinNames(o.names)+" passed"+o.phrase)
			}
		}
		if len(gr.others) > 0 {
			parts = append(parts, joinNames(gr.others)+" ran with other arguments and passed"+gr.in)
		}
		parts = append(parts, gr.wrapped...)
		other = other || len(gr.others) > 0 || len(gr.wrapped) > 0
		if len(parts) == 0 {
			continue
		}
		line := strings.Join(parts, ", ")
		if i == 0 && w.tail != "" && (w.always || len(gr.others)+len(gr.wrapped) == 0) {
			line += w.tail
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "; "), other
}

// inGreenCall reports a green gate named n whose last run is the call a
// wrapped green was read in, and whose name is that call's (a plain tox's
// learned gate beside pytest read in it): "tox passed, pytest ran in tox and
// passed" would say the call twice, so the wrapped phrase says it once (item
// 11b words, the PM's point 2).
func (t gateSet) inGreenCall(g *verify.GateState, n string) bool {
	if g.LastRun == nil || wrap(g) != verify.WrapNone {
		return false
	}
	for i := range t.gates {
		w := &t.gates[i]
		if w.State == verify.Green && wrap(w) == verify.WrapRead && w.LastRun.Seq == g.LastRun.Seq &&
			w.LastRun.Wrapper != 0 && w.LastRun.Wrapper.String() == n {
			return true
		}
	}
	return false
}

// otherArgs reports g's last run as bound with other arguments.
func otherArgs(g *verify.GateState) bool {
	return g.LastRun != nil && g.LastRun.OtherArgs
}

// joinNames is names as a list in words: "a", "a and b", "a, b and c".
func joinNames(names []string) string {
	if len(names) == 1 {
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

func contains(names []string, n string) bool {
	for _, m := range names {
		if m == n {
			return true
		}
	}
	return false
}

// earlierWrite is the unnamed-write row's sentence where only a write no
// call of the turn made holds the point (verify's turnRowHeld, G11): the
// turn gates that write does not hold, then those it holds
// (UnnamedAfterGreen), each set with the call of its latest green run, and
// last the write's call, which is after every held gate's green run. The
// line holds two green calls, so a reader can take "that" for either: the
// last clause names the held set's call, "after call H", never "after that"
// (G11, the PM's words). A write in that call itself keeps the same-call
// words, and call 0, a write the view does not map, reads "an earlier call".
func (t gateSet) earlierWrite(k int, call int64) string {
	parts, held := t.bySet(k)
	last := "an earlier call may have written files after call " + held.greenSeq()
	if call > 0 {
		last = writtenAfterCall(call, held.greenAt())
	}
	return strings.Join(append(parts, last), "; ")
}

// bySet is the two-set form of the unnamed-write row: the turn gates the
// write does not hold, then those it holds (UnnamedAfterGreen), each set that
// lists a green with the call of its latest green run, as earlierWrite and
// the plain arm print them; and the held set, whose call the last clause
// names.
func (t gateSet) bySet(k int) ([]string, gateSet) {
	held, rest := t, t
	held.gates, rest.gates = nil, nil
	for i := range t.gates {
		if t.gates[i].UnnamedAfterGreen() {
			held.gates = append(held.gates, t.gates[i])
		} else {
			rest.gates = append(rest.gates, t.gates[i])
		}
	}
	var parts []string
	for _, set := range []gateSet{rest, held} {
		if greens := set.framedWhere(k); greens != "" {
			parts = append(parts, greens+" (call "+set.greenSeq()+")"+set.fromOutput())
		}
	}
	return parts, held
}

// writtenAfter is the unnamed-write row's last clause. Where the call that
// may have written is the green run's own call, "after that" points back to
// nothing, so it reads "the same call ... after the run"; a later call is
// named, as before.
func writtenAfter(call, green int64) string {
	if call == green {
		return "the same call may have written files after the run"
	}
	return "call " + strconv.FormatInt(call, 10) + " may have written files after that"
}

// writtenAfterCall is the last clause of a line that holds two green calls:
// it names the held set's call, "after call H", never "after that"; a write
// in that call itself keeps the same-call words.
func writtenAfterCall(call, held int64) string {
	if call == held {
		return writtenAfter(call, call)
	}
	return "call " + strconv.FormatInt(call, 10) + " may have written files after call " + strconv.FormatInt(held, 10)
}

// byCall is the green turn gates grouped by the seq of their last run (the
// call greenSeq and seqOf print), the latest call first; each group keeps t's
// programs and short. A green gate with no last run has no call to group by,
// so with one byCall is nil and the line keeps its one-call words.
func (t gateSet) byCall() []gateSet {
	var seqs []int64
	for _, g := range t.gates {
		if g.State != verify.Green {
			continue
		}
		if g.LastRun == nil {
			return nil
		}
		if !slices.Contains(seqs, g.LastRun.Seq) {
			seqs = append(seqs, g.LastRun.Seq)
		}
	}
	slices.Sort(seqs)
	slices.Reverse(seqs)
	groups := make([]gateSet, 0, len(seqs))
	for _, seq := range seqs {
		group := t
		group.gates = nil
		for _, g := range t.gates {
			if g.State == verify.Green && g.LastRun.Seq == seq {
				group.gates = append(group.gates, g)
			}
		}
		groups = append(groups, group)
	}
	return groups
}

// framedByCall is each group as bySet prints a set: its greens, then its
// call, then its own output clause. Each group keeps the name cap k.
func framedByCall(groups []gateSet, k int) []string {
	parts := make([]string, 0, len(groups))
	for _, group := range groups {
		if greens := group.framedWhere(k); greens != "" {
			parts = append(parts, greens+" (call "+group.greenSeq()+")"+group.fromOutput())
		}
	}
	return parts
}

// greenAt is the latest last run among the green turn gates.
func (t gateSet) greenAt() int64 {
	var at int64
	for _, g := range t.gates {
		if g.State == verify.Green && g.LastRun != nil {
			at = max(at, g.LastRun.Seq)
		}
	}
	return at
}

// greenSeq is greenAt in words.
func (t gateSet) greenSeq() string {
	return strconv.FormatInt(t.greenAt(), 10)
}

func seqOf(g *verify.GateState) string {
	if g.LastRun == nil {
		return "0"
	}
	return strconv.FormatInt(g.LastRun.Seq, 10)
}
