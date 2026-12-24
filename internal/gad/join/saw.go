package join

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/trace"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// Rules is the hook record's verdict on each rule that binds, read at seq at:
// a break at each violation's seq, or one reading at at. The record is written
// by the hooks and not by the agent. A verdict this build does not know is
// unknown.
func (g *Graph) Rules(vs []verify.RuleVerdict, at int64) []gad.Observation {
	var out []gad.Observation
	for _, v := range vs {
		row, _ := g.rule(string(v.Rule))
		if g.withheld[row] {
			continue
		}
		o := gad.Observation{Row: row, Kind: ruleObs(v.Kind), Verdict: gad.Unknown, Seq: at, Rev: g.rev,
			Predicate: string(v.Kind), By: gad.ByRecord, Reason: string(v.Verdict)}
		switch v.Verdict {
		case verify.NoRecordedViolation:
			o.Verdict = gad.Held
		case verify.Violation:
			o.Verdict = gad.Broken
			for _, seq := range v.Seqs {
				o.Seq = seq
				out = append(out, o)
			}
			if len(v.Seqs) > 0 {
				continue
			}
		}
		out = append(out, o)
	}
	return out
}

// ruleObs is what a verdict on a rule of kind is a reading of.
func ruleObs(kind spec.RuleKind) gad.ObsKind {
	switch kind {
	case spec.ForbidCommand, spec.RequireEvidence, spec.Order:
		return gad.ObsCommand
	case spec.Boundary, spec.Decision, spec.Reuse:
		return gad.ObsConflict
	}
	return gad.ObsDiff
}

// Gates is each required gate's state at the stop. A gate that ran red broke
// at its run; one that never ran, or not since the last write, is broken at
// the stop, since what the row asks is that it be run. A gate that never ran
// in a session that wrote nothing it reads owes nothing. A gate the graph has
// no row for is one the product learned or inferred, so its row is added: read
// Known after this.
func (g *Graph) Gates(gs []verify.GateState, stop int64) []gad.Observation {
	var out []gad.Observation
	for _, s := range gs {
		row := gad.GateRow(s.Gate)
		if !s.Required || s.Trust == string(spec.Untrusted) || g.withheld[row] ||
			s.State == verify.Absent && s.LastWrite == nil {
			continue
		}
		o := gad.Observation{Row: row, Kind: gad.ObsGate, Verdict: gad.Unknown, Seq: stop, Rev: g.rev, Subject: s.Gate,
			Predicate: "gate_green", By: gad.ByRecord, Reason: string(s.State)}
		switch s.State {
		case verify.Green, verify.Red:
			o.Verdict = gad.Held
			if s.State == verify.Red {
				o.Verdict = gad.Broken
			}
			if s.LastRun != nil {
				o.Seq = s.LastRun.Seq
			}
		case verify.Stale, verify.Absent:
			o.Verdict = gad.Broken
		}
		if _, held := g.at[row]; !held {
			g.Add(gad.Knowledge{ID: row, Kind: "gate", Tier: gateTier(s.Source), Source: "gate index (" + s.Source + ")", Rev: g.rev,
				Claim: s.Gate, Follow: gad.FollowRun})
		}
		g.nameGate(s, row)
		out = append(out, o)
	}
	return out
}

// nameGate gives row the names a steer line may call the gate s by: its whole
// id, the runner its last run named, and that runner's program alone. Two
// gates of one program make the program nobody's (name), one the spec
// declares and that never ran among them (AddSpec).
func (g *Graph) nameGate(s verify.GateState, row string) {
	name(g.gates, s.Gate, row)
	if s.LastRun == nil {
		return
	}
	runner := s.LastRun.RunnerName.String()
	program, _, _ := strings.Cut(runner, " ")
	name(g.gates, runner, row)
	name(g.gates, program, row)
}

// gateTier is how a gate of source came to be known.
func gateTier(source string) gad.Tier {
	switch source {
	case "declared", "ci_commands":
		return gad.Declared
	case "learned":
		return gad.Observed
	}
	return gad.Inferred
}

// Conflicts is the graph's conflicts a session's edits made: a break at each
// seq one was seen, then a hold where the edit that removed it landed, or a
// second break at the stop while it is still there. The kinds withheld from
// every surface are left out. A conflict no rule raised is a mismatch with the
// graph's own edges, so the graph knew, and the row it knew it by is added:
// read Known after this.
func (g *Graph) Conflicts(cs []verify.ConflictSeen, stop int64) []gad.Observation {
	var out []gad.Observation
	for _, c := range cs {
		if !slices.Contains(verify.ConflictRowKinds, c.Row.Kind) {
			continue
		}
		where := c.Row.UnitPath
		if where == "" {
			where = c.Row.Unit
		}
		row, _ := g.rule(c.Row.RuleID)
		if c.Row.RuleID == "" {
			row = "conflict:" + c.Row.Kind + ":" + c.Row.Unit
			g.Add(gad.Knowledge{ID: row, Kind: "conflict", Tier: gad.Algorithmic, Source: "graph index", Rev: g.rev,
				Claim: c.Row.Kind, Paths: []string{where}, Follow: gad.FollowAvoid})
		}
		if g.withheld[row] {
			continue
		}
		o := gad.Observation{Row: row, Kind: gad.ObsConflict, Verdict: gad.Broken, Rev: g.rev, Subject: where,
			Predicate: c.Row.Kind, By: gad.ByGraph}
		for _, seq := range c.Seqs {
			o.Seq = seq
			out = append(out, o)
		}
		o.Seq = stop
		if c.ResolvedSeq != 0 {
			o.Seq, o.Verdict = c.ResolvedSeq, gad.Held
		}
		out = append(out, o)
	}
	return out
}

// Episodes is the mistakes read from a session's own log: a break at each step
// that shows one and, where the session resolved it, a hold at its last step.
// The signature is the episode's key, so the same mistake in two sessions is
// one finding; where a row was learned from that key (Add's names) it is that
// row's. steps are the ones Detect read and seqAt places a time in the hook
// record (Stream.SeqAt): the lines a session was given are placed by its seqs.
func (g *Graph) Episodes(eps []episode.Episode, steps []trace.Step, seqAt func(ms int64) int64) []gad.Observation {
	at := func(i int) int64 {
		if i < 0 || i >= len(steps) || steps[i].At.IsZero() {
			return 0
		}
		return seqAt(steps[i].At.UnixMilli())
	}
	var out []gad.Observation
	for _, e := range eps {
		sig, err := json.Marshal(e.Key)
		if err != nil {
			continue
		}
		o := gad.Observation{Signature: string(sig), Kind: gad.ObsRecurrence, Verdict: gad.Broken, Rev: g.rev,
			Subject: e.Key.Scope.Dir, Predicate: string(e.Key.Kind), By: gad.ByTrace}
		if row, ok := g.Resolve(o.Signature); ok {
			o.Row = row
		}
		if e.Key.Kind == episode.Correction {
			o.Kind, o.By = gad.ObsCorrection, gad.ByPerson
		}
		for _, i := range e.Evidence {
			o.Seq = at(i)
			out = append(out, o)
		}
		if e.Resolution != nil {
			o.Seq, o.Verdict = at(e.To), gad.Held
			out = append(out, o)
		}
	}
	return out
}
