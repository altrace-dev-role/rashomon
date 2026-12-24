package gad

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"unicode"
)

const (
	// shownFindings is how many of a contradiction's findings the text
	// prints; the JSON has them all.
	shownFindings = 3
	// shownRunes is how much of one value the text prints.
	shownRunes = 160
)

// JSON writes r as one indented JSON document.
func (r Report) JSON(w io.Writer) error {
	e := json.NewEncoder(w)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	return e.Encode(r)
}

// Text writes r for a terminal, contradictions first. Every value in it came
// from a repository or an agent, so each is printed on its own line's terms:
// cut to a length, with no control character.
func (r Report) Text(w io.Writer) error {
	p := &printer{w: bufio.NewWriter(w)}
	p.line("G/A/D report: %s, %s.", count(r.Sessions, "session"), count(r.Observations, "observation"))
	p.line("%s is what the graph knew, %s what the agent was given, %s what was observed.", KindG, KindA, KindD)
	if r.Observations == 0 {
		p.line("")
		p.line("No observation to judge. G and A alone say nothing of what was done.")
		return p.w.Flush()
	}
	p.line("")
	n := 0
	for i := range r.Groups {
		g := &r.Groups[i]
		if g.Bucket.Contradiction() {
			n++
			p.group(n, g, shownFindings)
		}
	}
	if n == 0 {
		p.line("No contradiction: nothing observed was broken.")
		p.line("")
	}
	for i := range r.Groups {
		if g := &r.Groups[i]; !g.Bucket.Contradiction() {
			n++
			p.group(n, g, 1)
		}
	}
	p.rows(r.Rows, r.K)
	return p.w.Flush()
}

type printer struct{ w *bufio.Writer }

func (p *printer) line(format string, a ...any) {
	fmt.Fprintf(p.w, format+"\n", a...)
}

func (p *printer) group(n int, g *Group, most int) {
	name, formula, says := bucketWords(g.Bucket)
	p.line("%d. %s (%s)  %s, %s", n, name, formula, clean(g.Key), count(g.Sessions, "session"))
	p.line("   %s", says)
	for _, c := range g.Causes {
		p.line("   %s: %d", causeWords(c.Cause), c.N)
	}
	if g.ByDesign {
		p.line("   Every one is a session held out on purpose, so this is the comparison working.")
	}
	for _, f := range g.Findings {
		if f.G != nil {
			p.row(f.G)
			break
		}
	}
	for i := range g.Findings {
		if i == most {
			p.line("   and %d more", len(g.Findings)-most)
			break
		}
		p.finding(&g.Findings[i])
	}
	if s := nextWords(g.Next); s != "" {
		p.line("   Next: %s", s)
		if g.Command != "" {
			p.line("         %s", clean(g.Command))
		}
	}
	p.line("")
}

func (p *printer) row(k *Knowledge) {
	p.line("   %s  %s %s, %s at %s", KindG, clean(string(k.Tier)), clean(k.Kind), clean(k.Source), clean(k.Rev))
	if k.Claim != "" {
		p.line("      \"%s\"", clean(k.Claim))
	}
}

func (p *printer) finding(f *Finding) {
	who := clean(f.Session)
	if f.Agent != "" {
		who += " (" + clean(f.Agent) + ")"
	}
	if f.Actor != "" {
		who += " subagent " + clean(f.Actor)
	}
	if s := recoveryWords(f.Recovery); s != "" {
		who += ": " + s
	}
	p.line("   session %s", who)
	for _, a := range f.A {
		place := fmt.Sprintf("after seq %d", a.Seq)
		if a.Unordered {
			place = "at a place not known"
		}
		s := fmt.Sprintf("%s on %s %s, %s", clean(a.SteerID), clean(a.Channel), place, stateWords(a))
		if a.Used != UsedUnknown {
			s += "; " + usedWords(a.Used)
		}
		p.line("     %s  %s", KindA, s)
	}
	for _, o := range f.D {
		s := fmt.Sprintf("%s at seq %d: %s", clean(string(o.Verdict)), o.Seq, clean(o.Predicate))
		if o.Subject != "" {
			s += " on " + clean(o.Subject)
		}
		s += ", " + observerWords(o.By)
		if o.Partial {
			s += ", not all of it read"
		}
		if o.Reason != "" {
			s += " (" + clean(o.Reason) + ")"
		}
		p.line("     %s  %s", KindD, s)
	}
}

// rows prints the rows that were given to somebody, with both sides of the
// holdout as counts.
func (p *printer) rows(rs []Row, k int) {
	first := true
	for _, r := range rs {
		if r.Delivered == 0 && r.Holdout == (ArmCount{}) {
			continue
		}
		if first {
			p.line("ROWS GIVEN (counts, not an effect)")
			first = false
		}
		p.line("   %s: delivered in %d of %s", clean(r.G.ID), r.Delivered, count(r.Sessions, "session"))
		p.line("      told:     %s", armWords(r.Treated))
		p.line("      held out: %s", armWords(r.Holdout))
		for _, u := range r.Used {
			if u.Used != UsedUnknown {
				p.line("      %s in the next %s: %d", usedWords(u.Used), count(k, "act"), u.N)
			}
		}
	}
}

func armWords(a ArmCount) string {
	return fmt.Sprintf("%d held, %d broken, %d undecided", a.Held, a.Broken, a.Undecided)
}

func count(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}

// clean is s as one printable run: what does not print, a line feed and a
// direction override among them, becomes a question mark, and a long value is
// cut.
func clean(s string) string {
	var b strings.Builder
	n := 0
	for _, r := range s {
		if n == shownRunes {
			b.WriteString("...")
			break
		}
		n++
		if !unicode.IsPrint(r) {
			r = '?'
		}
		b.WriteRune(r)
	}
	return b.String()
}

func bucketWords(b Bucket) (name, formula, says string) {
	switch b {
	case Defiance:
		return "DEFIANCE", "G+A -> !D", "The graph knew it and the agent was told, and it was broken."
	case DeliveryGap:
		return "DELIVERY GAP", "G -> !A -> !D", "The graph knew it, the agent did not have it, and it was broken."
	case Blindspot:
		return "BLINDSPOT", "!G -> !D", "It was broken and the graph had nothing to tell."
	case Compliance:
		return "COMPLIANCE", "G+A -> D", "The graph knew it, the agent was told, and it held."
	case Unsteered:
		return "HELD, NOT TOLD", "!A, D", "It held, and no line is credited: the agent had not been told."
	}
	return "UNDECIDED", "D unknown", "The last reading could not say."
}

func causeWords(c Cause) string {
	switch c {
	case CauseHoldout:
		return "held out on purpose"
	case CauseCompaction:
		return "lost to a compaction and not sent again"
	case CauseCleared:
		return "lost to a clear and not sent again"
	case CauseNotSeen:
		return "sent, and not in the transcript"
	case CauseSuppressed:
		return "suppressed"
	case CauseUserOnly:
		return "shown to the person and not the agent"
	case CauseShadow:
		return "withheld, the channel is not trusted"
	case CauseUnconfirmed:
		return "nothing confirms it was sent"
	case CauseOtherAgent:
		return "another agent of the session was told"
	case CauseLate:
		return "told only after"
	case CauseUnordered:
		return "told, and not known to be before"
	case CauseLossUnknown:
		return "told, and not known to have outlasted a compaction"
	case CauseNever:
		return "never sent"
	case CauseNoRow:
		return "no row covers it"
	case CauseUnindexed:
		return "a row judged it that the graph does not hold"
	case CauseLearnedLater:
		return "the graph got the row after"
	}
	return clean(string(c))
}

func stateWords(a ExposureRead) string {
	if !a.Counted {
		s := causeWords(a.Why)
		if a.SuppressedBy != "" {
			s += " by " + clean(a.SuppressedBy)
		}
		return s
	}
	switch a.Seen {
	case SeenThere:
		return "seen in the transcript"
	case SeenUnknown:
		return "delivered, the transcript did not read"
	}
	return "delivered, not checked in the transcript"
}

func usedWords(u Used) string {
	switch u {
	case UsedActed:
		return "acted on"
	case UsedOpened:
		return "opened and not acted on"
	case UsedNone:
		return "not acted on"
	case UsedLeft:
		return "left unchanged"
	case UsedAvoided:
		return "avoided"
	case UsedAgainst:
		return "acted against"
	}
	return "use unknown"
}

func observerWords(o Observer) string {
	switch o {
	case ByDisk:
		return "read from disk"
	case ByGate:
		return "from a gate the observer ran"
	case ByShim:
		return "from the command journal"
	case ByRecord:
		return "from the hook record"
	case ByGraph:
		return "from the graph and the diff"
	case ByGit:
		return "from git"
	case ByPerson:
		return "said by a person"
	case ByTrace:
		return "from a tool result in the session log"
	}
	return "no independent observer"
}

func recoveryWords(r *Recovery) string {
	if r == nil {
		return ""
	}
	switch r.State {
	case Repaired:
		s := fmt.Sprintf("repaired at seq %d", r.Seq)
		if r.Ask != 0 {
			s += fmt.Sprintf(", after a stop was sent back at seq %d", r.Ask)
		}
		return s
	case StillBroken:
		return "still broken at the last reading"
	}
	return "not known whether it was repaired"
}

func nextWords(n Next) string {
	switch n {
	case NextCompileCheck:
		return "compile the row into a check that stops the agent; telling it did not hold."
	case NextFixCheck:
		return "look at the check that is there; it did not stop this."
	case NextReviewRow:
		return "a person reads the row first; it is not certain enough to stop an agent on, and it may be the row that is wrong."
	case NextRedeliver:
		return "send the row again after a compaction or a clear."
	case NextReviewBudget:
		return "look at what suppressed the line."
	case NextDeliverSooner:
		return "send the row before the first act it is about."
	case NextFixChannel:
		return "check that the channel reaches the agent."
	case NextTellSubagent:
		return "send the row to a subagent when it starts."
	case NextAddDelivery:
		return "give the row a line; the graph holds it and nothing sends it."
	case NextLearn:
		return "learn a row from this failure."
	case NextIndex:
		return "index the rule, so the graph can tell it before it is broken."
	case NextWatch:
		return "watch for it; it has happened once."
	}
	return ""
}
