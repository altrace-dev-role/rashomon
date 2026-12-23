package join

import (
	"cmp"
	"slices"

	"github.com/altrace-dev-role/rashomon/internal/events"
	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/trace"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// Record is Stream for a session the hooks recorded (store.Run): the acts of
// its calls, and the points where what the agent had been told was lost, from
// cuts, the compactions its session file shows. root is the repository's root.
//
// The record keeps no command, so a forbidden one is known by the verdict on
// its rule (vs) and no other way. Where a call may have done something the
// record does not name, the list of acts is short (Stream.Short): it can show
// that something was done and never that it was not.
func (g *Graph) Record(run *store.Run, root string, vs []verify.RuleVerdict, cuts []trace.Compaction) Stream {
	s := Stream{Short: run.Skipped > 0}
	ran := map[int64][]gad.Touch{}
	for _, v := range vs {
		row, held := g.rule(string(v.Rule))
		if !held || ruleObs(v.Kind) != gad.ObsCommand {
			continue
		}
		s.Short = s.Short || v.Verdict != verify.NoRecordedViolation && v.Verdict != verify.Violation
		for _, seq := range v.Seqs {
			ran[seq] = append(ran[seq], gad.Touch{Row: row, How: gad.Ran})
		}
	}
	landed := map[string]bool{}
	for _, x := range run.Executions {
		landed[x.ToolUseID] = landed[x.ToolUseID] || x.Outcome == store.ExecOK
		if x.Seq != nil {
			s.times = append(s.times, stamp{x.RecordedAtMS, *x.Seq})
		}
	}
	for i := range run.Declarations {
		d := &run.Declarations[i]
		s.times = append(s.times, stamp{d.RecordedAtMS, d.Seq})
		s.Short = s.Short || unnamed(d)
		a := gad.Act{Seq: d.Seq, Actor: deref(d.AgentID), Touches: ran[d.Seq]}
		for _, w := range filesOf(d, landed[d.ToolUseID]) {
			rel, ok := within(root, deref(d.CWD), w.path)
			if !ok {
				// Outside the root, or in it by another name (a link).
				s.Short = true
				continue
			}
			for _, sub := range g.subjects {
				if t := (gad.Touch{Row: sub.row, How: w.how}); sub.covers(rel) && !slices.Contains(a.Touches, t) {
					a.Touches = append(a.Touches, t)
				}
			}
		}
		s.Acts = append(s.Acts, a)
	}
	slices.SortStableFunc(s.Acts, func(a, b gad.Act) int { return cmp.Compare(a.Seq, b.Seq) })
	s.sortTimes()
	for _, c := range cuts {
		if !c.At.IsZero() {
			s.Losses = append(s.Losses, gad.Loss{Seq: s.SeqAt(c.At.UnixMilli()), Form: events.Compact})
		}
	}
	return s
}

// file is a path a call names and what the call did to it.
type file struct {
	path string
	how  gad.How
}

// filesOf is the files d opened, or wrote where it landed. A read counts once
// it is asked for, as in touches.
func filesOf(d *store.Declaration, landed bool) []file {
	var out []file
	if p := deref(d.FilePath); p != "" {
		switch d.Shape.VerbClass {
		case shape.VerbRead:
			out = append(out, file{p, gad.Opened})
		case shape.VerbWrite:
			if landed {
				out = append(out, file{p, gad.Wrote})
			}
		}
	}
	if landed {
		for _, p := range d.WrittenPaths {
			out = append(out, file{p, gad.Wrote})
		}
	}
	return out
}

// unnamed reports a call that may have done something to a file the record
// does not name: a path withheld, a line whose targets were not all read, or a
// tool another program provides.
func unnamed(d *store.Declaration) bool {
	return d.FilePathWithheld != nil || d.WrittenPathsWithheld != nil || d.Shape.VerbClass == shape.VerbMCP ||
		d.WrittenPathsComplete != nil && !*d.WrittenPathsComplete
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
