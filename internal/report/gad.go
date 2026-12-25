package report

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/gad"
)

// writeGAD is the G, A and D section, after the autosteer block: nothing when
// the report did not read it, and one line when there was nothing to judge,
// so that a section with nothing to say is told from one never built.
func writeGAD(b *bytes.Buffer, r *gad.Report) {
	if r == nil {
		return
	}
	writeJudged(b, r)
	if r.LedgerUnchecked {
		fmt.Fprintf(b, "    the lesson ledger did not check, so which lessons were approved is not known; `rashomon learn` says why\n")
	}
}

// writeJudged is the section but for what it could not read.
func writeJudged(b *bytes.Buffer, r *gad.Report) {
	if r.Observations == 0 {
		fmt.Fprintf(b, "  knew, told, seen: nothing to judge; no rule, required gate or conflict was read for this session\n")
		return
	}
	var t bytes.Buffer
	_ = labelGAD(r).Text(&t) // a buffer takes every write
	fmt.Fprintf(b, "  knew, told, seen (what the project knew, what the agent was told, what was seen)\n")
	for _, l := range strings.Split(strings.TrimRight(t.String(), "\n"), "\n") {
		if l != "" {
			l = "    " + l
		}
		b.WriteString(l + "\n")
	}
}

// labelGAD is r as the text prints it: a learned gate under its family's name
// (gateLabel), in each place the text prints its key: a group's name, the
// row's id and claim, and what was seen of it. The two hashes of the key
// depend on where the project sits on this machine, so the same session read
// in two places printed two texts, and the demo's two replays stopped
// agreeing; the JSON keeps the key whole. Every slice and pointer a label
// changes is rebuilt, for the reason redactLinks gives.
func labelGAD(r *gad.Report) *gad.Report {
	row := func(id string) string {
		if rest, ok := strings.CutPrefix(id, "gate:"); ok {
			return "gate:" + gateLabel(rest)
		}
		return id
	}
	know := func(k gad.Knowledge) gad.Knowledge {
		if k.Kind == "gate" {
			k.ID, k.Claim = row(k.ID), gateLabel(k.Claim)
		}
		return k
	}
	out := *r
	out.Groups = make([]gad.Group, 0, len(r.Groups))
	for _, g := range r.Groups {
		g.Key = row(g.Key)
		fs := make([]gad.Finding, 0, len(g.Findings))
		for _, f := range g.Findings {
			if f.G != nil {
				k := know(*f.G)
				f.G = &k
			}
			f.D = slices.Clone(f.D)
			for i := range f.D {
				if f.D[i].Kind == gad.ObsGate {
					f.D[i].Subject = gateLabel(f.D[i].Subject)
				}
			}
			fs = append(fs, f)
		}
		g.Findings = fs
		if g.Bucket.Contradiction() && len(fs) > 0 {
			g.Command = NextCommand(fs[0].Session, &g)
		}
		out.Groups = append(out.Groups, g)
	}
	out.Rows = make([]gad.Row, 0, len(r.Rows))
	for _, x := range r.Rows {
		x.G = know(x.G)
		out.Rows = append(out.Rows, x)
	}
	return &out
}

// NextCommand is the one command that starts on what g's Next asks for, "" for
// a group with no Next. A claim the record does not back is read against the
// calls it was made after. A row whose lines were given and did not do their
// work is asked of the first of them, since why says when it was sent, to whom
// and from which row; diagnose drafts the gate or rule a row can be made into.
func NextCommand(sessionID string, g *gad.Group) string {
	if g.Next == gad.NextNone {
		return ""
	}
	session := " --session " + pasteArg(printable(sessionID))
	if strings.HasPrefix(g.Key, "claim:") {
		return "rashomon report" + session + " --timeline"
	}
	switch g.Next {
	case gad.NextCompileCheck, gad.NextReviewRow, gad.NextAddDelivery:
		return "rashomon diagnose"
	case gad.NextFixCheck, gad.NextRedeliver, gad.NextReviewBudget, gad.NextDeliverSooner, gad.NextFixChannel, gad.NextTellSubagent:
		for _, f := range g.Findings {
			if f.Session == sessionID && len(f.A) > 0 {
				return "rashomon why" + session + " " + pasteArg(printable(f.A[0].SteerID))
			}
		}
		return "rashomon steer log --all"
	case gad.NextLearn:
		return "rashomon learn mine"
	case gad.NextIndex:
		return "rashomon graph index"
	}
	return "rashomon report" + session + " --timeline"
}

// ovGAD is the overview's line on the contradictions, "" where none was seen
// or none was read: the long view names each.
func ovGAD(r *gad.Report) string {
	if r == nil {
		return ""
	}
	n := 0
	var parts []string
	for _, t := range r.Totals {
		if !t.Bucket.Contradiction() || t.Groups == 0 {
			continue
		}
		n += t.Groups
		parts = append(parts, fmt.Sprintf("%d %s", t.Groups, gadWord(t.Bucket)))
	}
	if n == 0 {
		return ""
	}
	return fmt.Sprintf("Broken this session: %s. --full prints what the project knew, what the agent was told and what was seen of each.",
		strings.Join(parts, ", "))
}

// gadWord says a contradiction in the overview, where its name alone would need
// explaining.
func gadWord(b gad.Bucket) string {
	switch b {
	case gad.Defiance:
		return "the agent had been told of"
	case gad.DeliveryGap:
		return "the project knew and the agent had not been told"
	}
	return "the project held no row for"
}

// redactRow digests the owner's word in a row's id. The word before the first
// colon says what the row is (rule, gate, conflict, claim) and stays, as does a
// gate the program named itself (redactGateKey); an id with no such word is
// digested whole.
func redactRow(id string, key []byte) string {
	if kind, rest, ok := strings.Cut(id, ":"); ok && slices.Contains([]string{"rule", "gate", "conflict", "claim"}, kind) {
		return kind + ":" + redactGateKey(rest, key)
	}
	if id == "" {
		return ""
	}
	return redactWord(id, key)
}

// redactGAD digests what a row, a rule or a gate is called and about: an id a
// person chose, a claim, a file's path. The agent's own sentence, which a claim
// row carries, is left out and not digested: the same words elsewhere would
// digest the same. Tiers, buckets, causes, channels, seqs and line ids stay. Every slice and pointer is rebuilt, for the reason
// redactLinks gives.
func redactGAD(r *gad.Report, key []byte) *gad.Report {
	if r == nil {
		return nil
	}
	word := func(s string) string {
		if s == "" {
			return ""
		}
		return redactWord(s, key)
	}
	know := func(k gad.Knowledge) gad.Knowledge {
		k.ID, k.Source, k.Claim = redactRow(k.ID, key), word(k.Source), word(k.Claim)
		if k.Kind == "claim" {
			k.Claim = ""
		}
		k.Paths = slices.Clone(k.Paths)
		for i, p := range k.Paths {
			k.Paths[i] = redactPath(p, key)
		}
		return k
	}
	out := *r
	out.Totals = slices.Clone(r.Totals)
	out.Groups = make([]gad.Group, 0, len(r.Groups))
	for _, g := range r.Groups {
		g.Key = redactRow(g.Key, key)
		g.Causes = slices.Clone(g.Causes)
		fs := make([]gad.Finding, 0, len(g.Findings))
		for _, f := range g.Findings {
			fs = append(fs, redactFinding(f, know, word, key))
		}
		g.Findings = fs
		out.Groups = append(out.Groups, g)
	}
	out.Rows = make([]gad.Row, 0, len(r.Rows))
	for _, x := range r.Rows {
		x.G, x.Used = know(x.G), slices.Clone(x.Used)
		out.Rows = append(out.Rows, x)
	}
	return &out
}

func redactFinding(f gad.Finding, know func(gad.Knowledge) gad.Knowledge, word func(string) string, key []byte) gad.Finding {
	if f.G != nil {
		k := know(*f.G)
		f.G = &k
	}
	a := make([]gad.ExposureRead, 0, len(f.A))
	for _, e := range f.A {
		e.Row = redactRow(e.Row, key)
		a = append(a, e)
	}
	d := make([]gad.Observation, 0, len(f.D))
	for _, o := range f.D {
		o.Row, o.Signature, o.Subject = redactRow(o.Row, key), word(o.Signature), word(o.Subject)
		d = append(d, o)
	}
	f.A, f.D = a, d
	if f.Recovery != nil {
		r := *f.Recovery
		f.Recovery = &r
	}
	return f
}
