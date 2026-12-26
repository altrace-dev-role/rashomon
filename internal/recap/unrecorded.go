package recap

import (
	"slices"

	"github.com/altrace-ai/rashomon/internal/verify"
)

// ranNoPass are the states of a gate that ran after the edit and has no pass
// from it: the run failed, or how it ended is not in the record.
var ranNoPass = [...]verify.State{verify.Red, verify.MaskedInconclusive, verify.Backgrounded, verify.Unknown}

// incomplete is the state sentence of a record that is not complete: what it
// holds of the turn where that can be told (unrecorded), else verify's own.
func incomplete(v verify.StopView, short bool, step int) string {
	if s := unrecorded(v, short, step); s != "" {
		return s
	}
	return v.Summary.Sentence
}

// unrecorded is the state sentence of a turn whose record lacks only the
// session's coverage (verify.StopView.Uncovered): the files it edited, and the
// gate with no run, or no passing one, recorded since. The checks are off there
// and stay so. It is a count of the record's own calls, worded as one: a run no
// hook saw is not denied, no claim is answered, and nothing reads "not run".
// Without it a session the hooks joined late was told once that its checks are
// off and then nothing, however many files its turns edited. "" for any other
// turn, and where every gate known passed since the edit or none is known.
func unrecorded(v verify.StopView, short bool, step int) string {
	if v.Uncovered == nil {
		return ""
	}
	u := *v.Uncovered
	t := turnGates(u)
	t.short, t.step = true, step // the name alone: "no go test run"
	run := " run recorded"
	g := t.notRun(u)
	if g == nil || !g.NotRunSinceEdit() || sinceEarlier(u, g) {
		i := slices.IndexFunc(t.gates, func(g verify.GateState) bool {
			return !g.OffTurn() && slices.Contains(ranNoPass[:], g.State)
		})
		if i < 0 {
			return ""
		}
		g, run = &t.gates[i], " pass recorded"
	}
	where := ""
	if p := t.place(g.Root()); p != "" {
		where = " in " + p
	}
	since := " after the last edit"
	if short {
		since = " since"
	}
	return filesEdited(u.Turn.FilesEdited()) + "; no " + t.name(g) + run + since + where
}
