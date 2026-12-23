package report

import (
	"fmt"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// knowledge is PROJECT KNOWLEDGE & LEARNING. It hedges where today's
// knowledge block hedges (text_knowledge.go): a baseline walk that stopped at
// its limit, an unsigned spec-trust.json, a lesson ledger that did not check.
func (v *ovView) knowledge(s *Session) {
	v.section("PROJECT KNOWLEDGE & LEARNING")
	k := s.Knowledge
	v.krow("Known now", ovKnown(s))
	newly := "Not read here."
	if k != nil {
		newly = "Nothing was discovered in this session."
		if len(k.Discovered) > 0 {
			newly = ovCap(printable(changesText(k.Discovered))) + "."
		}
	}
	v.krow("Newly observed", newly)
	v.krow("Lessons", ovLessons(s.Autosteer))
	v.krow("Spec", ovSpec(k))
}

// ovKnown is what the project holds when the report runs: the gate families
// the index requires and the hosts in the network baseline, both as read
// now, so a family or a host first seen in this session may be counted here
// and listed under Newly observed as well. When Novelty is not available,
// whatever the Reason (the baseline may have been read and its update
// refused), one fixed sentence says the host count is not known; it never
// prints the Reason and never reads as zero hosts. Then the earlier
// checkpoint and what this session invalidated.
func ovKnown(s *Session) string {
	k := s.Knowledge
	if k == nil {
		return "Not read here."
	}
	nv := s.Destinations.Novelty
	n, f := nv.KnownHosts, k.Retained.RequiredFamilies
	var b strings.Builder
	switch {
	case k.Retained.Prior && nv.Available:
		fmt.Fprintf(&b, "No gate family established, so every gate is required (index). %d host%s %s in this project's network baseline.",
			n, plural(n), isAre(n))
	case k.Retained.Prior:
		b.WriteString("No gate family established, so every gate is required (index). The host count of the network baseline is not known.")
	case nv.Available:
		fmt.Fprintf(&b, "%d gate famil%s required (index) and %d host%s in this project's network baseline.", f, yIes(f), n, plural(n))
	default:
		fmt.Fprintf(&b, "%d gate famil%s required (index). The host count of the network baseline is not known.", f, yIes(f))
	}
	b.WriteString(" " + ovBaseline(k))
	if len(k.Invalidated) == 0 {
		b.WriteString(" Nothing known was invalidated.")
	} else {
		b.WriteString(" Invalidated in this session: " + printable(changesText(k.Invalidated)) + ".")
	}
	return b.String()
}

// ovBaseline is the earlier checkpoint, hedged when the walk stopped at its
// limit.
func ovBaseline(k *Knowledge) string {
	bl := k.Baseline
	switch {
	case bl == nil && k.BaselineWalkCap > 0:
		return fmt.Sprintf("No earlier checkpoint was found in the first %d session directories walked.", k.BaselineWalkCap)
	case bl == nil:
		return "No earlier checkpoint of this project."
	case k.BaselineWalkCap > 0:
		return fmt.Sprintf("Newest earlier checkpoint among the first %d session directories walked: session %s, %s; a newer one may exist.",
			k.BaselineWalkCap, ovShort(bl.SessionID), knowledgeTime(bl.RecordedAtUnixMS))
	}
	return fmt.Sprintf("Newest earlier checkpoint: session %s, %s.", ovShort(bl.SessionID), knowledgeTime(bl.RecordedAtUnixMS))
}

// ovLessons is the lesson ledger's counts, how many learned lessons were
// sent, and the lessons declared in the repository's .rashomon folder that
// were sent, counted apart (RC-9, ruling 20). A learned lesson reaches the
// agent as a learned-fact note or on a task-preflight note it rode; a
// declared one as a lesson line of the graph brief. The declared part does
// not hang on the ledger, so a ledger not read hides none of it. The rows the
// prompt step held back as not trusted close the row (ovHeld), on a read
// session only: where a is nil no session was read, so no count is said.
func ovLessons(a *Autosteer) string {
	if a == nil {
		return "Not read here."
	}
	learned, notes, unnamed, declared := lessonsSent(a)
	l := a.Lessons
	if l == nil {
		return "Not read here." + ovDeclared(declared) + ovHeld(a.HeldRows)
	}
	var s string
	switch {
	case l.Unchecked:
		s = fmt.Sprintf("The ledger did not check, so all %d read proposed (this project).", l.Proposed)
	case l.Approved == 0 && l.Proposed == 0 && l.Demoted == 0:
		s = "None proposed, approved or demoted."
	default:
		s = fmt.Sprintf("%d approved, %d proposed, %d demoted (this project).", l.Approved, l.Proposed, l.Demoted)
	}
	switch {
	case unnamed:
		s += fmt.Sprintf(" %d note%s with a learned lesson %s sent to the agent this session.", notes, plural(notes), wasWere(notes))
	case learned > 0:
		s += fmt.Sprintf(" %d learned lesson%s %s sent to the agent this session.", learned, plural(learned), wasWere(learned))
	case l.Approved == 0 && !l.Unchecked:
		s += " No learned lesson was sent to the agent, because none is approved for this project."
	default:
		s += " No learned lesson was sent to the agent this session."
	}
	return s + ovDeclared(declared) + ovHeld(a.HeldRows)
}

// ovHeld is the Lessons row's held part (ruling 238 item 6, in the words of
// 6(g)): how many held markers the session kept, the rows of the repository's
// .rashomon folder the prompt step did not send because they were not
// trusted, and the verb that lists them. It is joined to the row by one space
// after the row's last full stop and, as ruled, ends without one. "" at 0
// and below: a session that held nothing, and one whose markers could not be
// read or were evicted, say nothing, and never "held: 0".
func ovHeld(n int) string {
	if n <= 0 {
		return ""
	}
	return fmt.Sprintf(" held: %d row(s) of .rashomon not trusted, so not sent; rashomon graph knowledge trust lists them", n)
}

// ovDeclared is the Lessons row's declared part (ruling 20): how many
// lessons declared in the repository's .rashomon folder were sent and their
// ids, three at most and then how many more; "" when none was sent.
func ovDeclared(ids []string) string {
	n := len(ids)
	if n == 0 {
		return ""
	}
	var shown []string
	for i, id := range ids {
		if i == 3 {
			shown = append(shown, fmt.Sprintf("%d more", n-3))
			break
		}
		shown = append(shown, printable(id))
	}
	return fmt.Sprintf(" %d lesson%s declared in the repository's .rashomon folder %s sent to the agent this session: %s.",
		n, plural(n), wasWere(n), ovAnd(shown))
}

// lessonsSent is the lessons a's notes carried to the agent, counted as the
// report states them (rulings 20 and 31): learned, the distinct learned
// lessons the notes name; notes, the notes that carried a learned lesson;
// unnamed, whether one of those names no lesson, when the report counts notes
// and never lessons; declared, the distinct declared ids in first-seen order.
// The overview and the text form both take it, so they cannot disagree.
func lessonsSent(a *Autosteer) (learned, notes int, unnamed bool, declared []string) {
	seenLearned, seenDeclared := map[string]bool{}, map[string]bool{}
	for _, d := range a.Delivered {
		if len(d.Learned) > 0 || d.LearnedUnnamed {
			notes++
		}
		unnamed = unnamed || d.LearnedUnnamed
		for _, id := range d.Learned {
			if !seenLearned[id] {
				seenLearned[id] = true
				learned++
			}
		}
		for _, id := range d.Declared {
			if !seenDeclared[id] {
				seenDeclared[id] = true
				declared = append(declared, id)
			}
		}
	}
	return learned, notes, unnamed, declared
}

// ovSpec is the spec bindings, or why none was read.
func ovSpec(k *Knowledge) string {
	if k == nil {
		return "Not read here."
	}
	r := k.Retained
	var s string
	switch {
	case r.BindingsUnsigned:
		s = "spec-trust.json does not carry this store's MAC, so no binding was read and no spec's rules were checked against the work."
	case len(r.Specs) == 0:
		s = "No spec is bound in spec-trust.json, so no spec's rules were checked against the work."
	default:
		parts := make([]string, len(r.Specs))
		for i, sp := range r.Specs {
			parts[i] = fmt.Sprintf("Spec %s is bound in spec-trust.json (bound %s).", printable(sp.Path), knowledgeTime(sp.BoundAtMS))
		}
		s = strings.Join(parts, " ")
	}
	if st := r.SpecAtLastStop; st != nil {
		s += " The spec read " + printable(st.Trust) + " at the last Stop."
	}
	return s
}

// ovVerb is a verb class in words: the two classes whose code is not a word a
// reader knows get one, any other is its code with spaces. A switch and not a
// package-level map: a map is built at start in every process of the binary,
// hooks included, and only a report reads these names.
func ovVerb(c string) string {
	switch c {
	case "vcs":
		return "version control"
	case "unknown":
		return "unclassified"
	}
	return printable(strings.ReplaceAll(c, "_", " "))
}

// activity is SESSION ACTIVITY: the calls by verb class, the tools, the
// known program families that ran, the hosts and what the last Stop printed.
func (v *ovView) activity(s *Session) {
	v.section("SESSION ACTIVITY")
	d := s.Declarations
	v.krows(fmt.Sprintf("%d call%s", d.Recorded, plural(d.Recorded)), ovNameCounts(ovSorted(d.ByVerbClass, ovVerb)))
	v.krows("Tools", ovNameCounts(ovSorted(d.ByTool, printable)))
	v.krows("Programs", ovPrograms(s.Families))
	v.krow("Hosts", ovHosts(s.Destinations))
	v.krow("Observed", ovObserved(s.Autosteer))
}

// ovPrograms is the known families that ran with their calls; a program in
// no known family is not counted here, so the row says so.
func ovPrograms(fc FamilyCoverage) []string {
	m := map[string]int{}
	for _, f := range fc.Families {
		if f.Calls > 0 {
			m[f.Name] += f.Calls
		}
	}
	items := ovNameCounts(ovSorted(m, printable))
	if len(items) == 0 {
		return []string{"none of the known families ran"}
	}
	items[0] = "known families only: " + items[0]
	return items
}

// ovHosts is how many distinct hosts the calls named, https and ssh alike.
func ovHosts(d Destinations) string {
	set := map[string]bool{}
	for _, h := range d.DeclaredHosts {
		set[h] = true
	}
	for _, h := range d.SSHHosts {
		set[h] = true
	}
	if len(set) == 0 {
		return "none named by any call"
	}
	return fmt.Sprintf("%d named by the calls", len(set))
}

// ovObserved is the state line the last Stop printed, or why there is none.
func ovObserved(a *Autosteer) string {
	switch {
	case a == nil:
		return "The last Stop was not read here."
	case a.Stop == nil:
		return "No Stop was recorded for this session."
	}
	switch a.Stop.From {
	case StopFromUnrebuilt, StopFromOlder:
		// Not the Stop's line, so not "printed".
		return ovStopAt(a.Stop)
	}
	s := ovStopLine(a.Stop)
	if s == "" {
		return fmt.Sprintf("The last Stop (call %d) printed no state line. Its significance is not established.", a.Stop.Seq)
	}
	if (a.Stop.From == "" || a.Stop.From == StopFromStop) && !a.Stop.lineNotKept() {
		return fmt.Sprintf("The last Stop (call %d) printed: %s.%s", a.Stop.Seq, s, ovReadNow(a.Stop))
	}
	// Rebuilt by a newer build, carrying a clause that stands for names the
	// Stop printed, or from a word this build does not know: not the words
	// that Stop printed, so the box's lead and the same tail (ruling 214 3(a)).
	return ovStopAt(a.Stop) + ovReadNow(a.Stop)
}

// evidence is DETAILED EVIDENCE: the commands that print the long view, the
// recording's integrity in one line and, when redacted, what was withheld.
func (v *ovView) evidence(rep *Report, s *Session) {
	v.blank()
	v.line(strings.Repeat("─", ovWidth))
	v.line(v.paint(ovDim, "DETAILED EVIDENCE"))
	v.blank()
	cmd := "rashomon report --session " + pasteArg(printable(s.SessionID))
	for _, e := range [...][2]string{
		{"--full", "Every table of this session's record."},
		{"--chain", "Every call, grouped under the prompt that led to it."},
		{"--json", "The full structured record, for scripts and audits."},
	} {
		v.line(v.paint(ovBlue, cmd+" "+e[0]))
		v.line("    " + e[1])
	}
	if g := ovGAD(s.GAD); g != "" {
		v.blank()
		v.para(g)
	}
	v.blank()
	v.para("Recording integrity: " + strings.Join(ovIntegrity(s), " · ") + ".")
	if rep.Redacted {
		v.para("Privacy: the agent's own summary is withheld, and hostnames are redacted under this install's key.")
	}
}

// ovIntegrity is the hook entries, the transcripts read, and each count of
// calls the record holds incompletely, or that there is none.
func ovIntegrity(s *Session) []string {
	c, d := s.Coverage, s.Declarations
	parts := []string{ovHooks(c.HookEntryAtStart, c.HookEntryAtEnd), ovTranscriptsRead(s.Transcripts)}
	denied := 0
	for _, t := range s.Transcripts {
		denied += len(t.DeniedByUser)
	}
	var faults []string
	if n := len(d.Dropped); n > 0 {
		faults = append(faults, fmt.Sprintf("%d dropped", n))
	}
	if denied > 0 {
		faults = append(faults, fmt.Sprintf("%d denied by the user", denied))
	}
	if n := len(d.Unterminated); n > 0 {
		faults = append(faults, fmt.Sprintf("%d unterminated (%s)", n, ovIDs(d.Unterminated)))
	}
	if n := len(d.NotDurable); n > 0 {
		faults = append(faults, fmt.Sprintf("%d possibly not durable", n))
	}
	if n := s.SkippedRecords; n > 0 {
		faults = append(faults, fmt.Sprintf("%d record%s skipped", n, plural(n)))
	}
	if len(faults) == 0 {
		faults = []string{"nothing dropped, denied, unterminated or skipped"}
	}
	return append(parts, faults...)
}

func ovHooks(start, end string) string {
	if ovHookPresent(start) && ovHookPresent(end) {
		return "hooks present at start and end"
	}
	return "hook entry at start " + ovEntry(start) + ", at end " + ovEntry(end)
}

func ovHookPresent(e string) bool {
	return e == store.EntryPresentSettings || e == store.EntryPresentPlugin || e == store.EntryPresent
}

func ovEntry(e string) string {
	if e == "" {
		return "not recorded"
	}
	return printable(strings.ReplaceAll(e, "_", " "))
}

func ovTranscriptsRead(ts []Transcript) string {
	read := 0
	for _, t := range ts {
		if t.Status == TranscriptRead {
			read++
		}
	}
	switch {
	case len(ts) == 0:
		return "no transcript read"
	case read == len(ts) && read == 1:
		return "transcript readable"
	case read == len(ts):
		return fmt.Sprintf("%d transcripts readable", read)
	}
	return fmt.Sprintf("%d of %d transcripts readable", read, len(ts))
}
