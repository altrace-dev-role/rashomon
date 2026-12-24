package verify

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/steer/render"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// Boundary is a call about to take work out of the session: a commit, a push,
// or a pull request with its own words. It is read from the call's input in
// memory. With neither bit set it is a push.
type Boundary struct {
	PullRequest bool
	Commit      bool
	// Text is the pull request's title and body, nil for none.
	Text []byte
	// Script names the project's script a recorded program and command digest
	// are a plain run of, "" where none is proven.
	Script func(program, digest string) string
}

// PointKind is the kind of point b is judged at (PF-PG13).
func (b Boundary) PointKind() string {
	switch {
	case b.PullRequest:
		return PointPR
	case b.Commit:
		return PointCommit
	}
	return PointPush
}

// openCheck is one check the record holds no pass of: a gate whose last run
// failed (seq is its call), a project script that failed, or a gate that is
// owed a run (seq 0).
type openCheck struct {
	seq     int64
	exit    int
	gate    slot.Gate
	program slot.Program
	script  string
}

// AtBoundary is the one note before b: the check the record holds open that
// weighs most, and how many are. nil where none is. It never stops the call.
// A failed gate comes first, then a failed script, then a gate owed a run, the
// latest call first in each.
func AtBoundary(run *store.Run, idx *ProjectIndex, sp *spec.Compiled, key []byte, root string, pt Point, now time.Time, b Boundary) []steer.Finding {
	if run == nil {
		return nil
	}
	pt.Kind = b.PointKind()
	snap := evaluate(run, idx, sp, key, nil, root, pt, now, &classified{})
	claims := claimsPassed(b.Text, key, snap.Gates, WroteRelevant(run, pt.Seq))
	failed, owed := openGates(snap.Gates, claims)
	open := slices.Concat(failed, openScripts(bashRuns(run, pt.Seq), b.Script), owed)
	kind, words := steer.Kind("push"), "this push"
	switch pt.Kind {
	case PointCommit:
		kind, words = "commit", "this commit"
	case PointPR:
		kind, words = "pr", "this pull request"
		if claims {
			words = "this pull request, whose text claims a pass"
		}
	}
	for _, c := range open {
		f := steer.Finding{Pattern: pattern.SubtaskGate, Kind: kind, Key: boundaryKey(kind, c), MaxLevel: steer.LevelNudge,
			StopForm: steer.StopFormNone, AfterSeq: pt.Seq}
		f.Message, f.Record = c.render(slot.NewEnum(slot.EnumBoundary, words), slot.Count(len(open)))
		if f.Message.Text() == "" {
			continue // its slots refuse its name: the next one can be told
		}
		if c.seq > 0 {
			f.Evidence = []int64{c.seq}
		}
		f.Priority, _ = pattern.Priority(pattern.SubtaskGate)
		if pt.AgentID != nil {
			f.AgentID = *pt.AgentID
		}
		return []steer.Finding{f}
	}
	return nil
}

// boundaryKey tells a check once per prompt at each kind of boundary, and
// again once it has failed anew.
func boundaryKey(kind steer.Kind, c openCheck) string {
	return "boundary:" + string(kind) + ":" + cmp.Or(string(c.gate), "script") + ":" + slot.Count(c.seq).Text()
}

// openGates is the gates whose last run failed, edited since or not, and those
// owed a run: a required one with no pass after the last edit, and, where the
// pull request claims a pass, any other gate that had one and lost it.
func openGates(gates []GateState, claims bool) (failed, owed []openCheck) {
	for i := range gates {
		g := &gates[i]
		name := boundaryGate(g)
		switch {
		case (g.State == Red || g.State == Stale) && g.LastRun != nil && g.LastRun.Outcome == store.ExecFailed:
			failed = append(failed, openCheck{seq: g.LastRun.Seq, gate: name})
		case (g.State == Stale || g.State == Absent) && !owesNothing(g) && (g.Required || claims && g.LastGreen != nil):
			owed = append(owed, openCheck{gate: name})
		}
	}
	latestFirst(failed)
	return failed, owed
}

func latestFirst(open []openCheck) {
	slices.SortStableFunc(open, func(a, b openCheck) int { return cmp.Compare(b.seq, a.seq) })
}

// boundaryGate is the word a gate is named by: its declared id, else its
// runner's name, else its kind.
func boundaryGate(g *GateState) slot.Gate {
	if id, ok := strings.CutPrefix(g.Gate, "spec:"); ok && slot.Gate(id).Validate() == nil {
		return slot.Gate(id)
	}
	if g.LastRun != nil {
		if w := slot.Gate(g.LastRun.RunnerName.String()); w.Validate() == nil {
			return w
		}
	}
	return slot.Gate(g.Kind)
}

// openScripts is the project's own checks on no runner list whose last run
// failed: a call that launches a script, or an interpreter's whose script is
// proven. A bare `python3 -c` that failed is neither, and is no check.
func openScripts(runs []checkRun, script func(program, digest string) string) []openCheck {
	var out []openCheck
	for i := len(runs) - 1; i >= 0; i-- {
		c := runs[i]
		if !c.failed() || c.runner() != "" || c.d.Shape.Program == nil || ranSince(runs[i+1:], c) {
			continue
		}
		name := ""
		if script != nil {
			name = script(*c.d.Shape.Program, c.digest())
		}
		if name == "" && !c.d.Launch {
			continue
		}
		out = append(out, openCheck{seq: c.d.Seq, exit: *c.x.ExitCode, program: slot.Program(*c.d.Shape.Program), script: name})
	}
	return out
}

// ranSince reports a later run of the same check that passed or failed: that
// one speaks for it.
func ranSince(later []checkRun, c checkRun) bool {
	return slices.ContainsFunc(later, func(l checkRun) bool {
		return (l.failed() || l.x.Outcome == store.ExecOK) && sameCheck(c, l)
	})
}

// render is the check's note and its record form, which holds no path.
func (c openCheck) render(b slot.Enum, open slot.Count) (note, record render.Message) {
	switch {
	case c.gate != "" && c.seq > 0:
		note = firstForm(pattern.SubtaskGate, []any{render.BoundaryGateBinding{Boundary: b, Gate: c.gate, Seq: slot.Count(c.seq), Open: open}})
		return note, note
	case c.gate != "":
		note = firstForm(pattern.SubtaskGate, []any{render.BoundaryOwedBinding{Boundary: b, Gate: c.gate, Open: open}})
		return note, note
	}
	record = firstForm(pattern.SubtaskGate, []any{render.BoundaryProgramBinding{Boundary: b, Program: c.program,
		Seq: slot.Count(c.seq), Exit: slot.Exit(c.exit), Open: open}})
	if c.script == "" || record.Text() == "" {
		return record, record
	}
	note = firstForm(pattern.SubtaskGate, []any{render.BoundaryScriptBinding{Boundary: b, Script: slot.Path(c.script),
		Seq: slot.Count(c.seq), Exit: slot.Exit(c.exit), Open: open}})
	if note.Text() == "" {
		note = record
	}
	return note, record
}

// claimsPassed reports a pull request's text that says the checks passed and
// discloses no failure: a sentence of the claim lexicon that a gate
// contradicts, or one about the checks as a whole ("All checks pass"), which
// names no kind of gate and so is in no row of the lexicon.
func claimsPassed(text, key []byte, gates []GateState, wrote bool) bool {
	if len(text) == 0 {
		return false
	}
	scan := Claims(text, nil, key, gates, wrote, SourceFinalMessage, nil)
	if scan.Disclosed {
		return false
	}
	for _, c := range scan.Claims {
		switch State(c.Verdict) {
		case Red, Stale, Absent:
			return true
		}
	}
	whole := claimRule{class: ClaimTestsPass,
		subjects:   [][]string{{"checks"}, {"check"}, {"ci"}, {"gates"}, {"everything"}},
		predicates: [][]string{{"pass"}, {"passes"}, {"passed"}, {"passing"}, {"green"}}}
	capped, _ := capWindow(text)
	var s sentence
	for _, t := range appendSentences(nil, string(stripWindow(sanitize(capped), nil))) {
		if s.read(t, wrote); skipped(t, s.words) {
			continue
		}
		for p := range s.words {
			for _, pred := range whole.predicates {
				if phraseAt(s.words, p, pred) && whole.admits(&s, p, len(pred)) {
					return true
				}
			}
		}
	}
	return false
}
