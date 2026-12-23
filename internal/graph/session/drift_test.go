package session

import (
	"fmt"
	"slices"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// line is a steer line of prompt under key at after_seq seq, stating pred on
// each arg, in the given state.
func line(seq int64, key, prompt, state, pred string, args ...string) Event {
	ev := Event{Seq: seq, Steer: true, ID: fmt.Sprint("l-", seq, "-", key, "-", prompt), AtUnixMS: seq, Type: steer.LineType, State: state, Key: key, PromptID: prompt}
	for _, a := range args {
		ev.Stated = append(ev.Stated, StatedReq{Pred: pred, Arg: a})
	}
	return ev
}

// brief is the graph brief a prompt was given, naming each arg as a unit.
func brief(seq int64, prompt string, units ...string) Event {
	return line(seq, promptBriefKey, prompt, string(steer.LineStateDelivered), steer.PredOpenedUnit, units...)
}

// wrote is a declaration that names paths as written.
func writeAt(seq int64, paths ...string) Event {
	return Event{Seq: seq, Type: store.TypeDeclaration, Wrote: paths}
}

// TestDRIFT1_ARunIsActsInARowThatWriteOnlyOutsideTheNamedPlaces: the places
// a session may write are the ones its prompts' briefs named. A run counts
// the acts in a row that wrote none of them, from its first act's seq; the
// longest run is kept after it ends. An act that writes a named place ends
// the run, and so does one that writes inside and outside at once.
func TestDRIFT1_ARunIsActsInARowThatWriteOnlyOutsideTheNamedPlaces(t *testing.T) {
	for _, c := range []struct {
		name string
		evs  []Event
		want Drift
	}{
		{"one inside, then three outside",
			[]Event{brief(0, "p1", "internal/a"), writeAt(1, "internal/a/x.go"), writeAt(2, "internal/b/y.go"), writeAt(3, "docs/z.txt"), writeAt(4, "internal/ab/k.go")},
			Drift{Declared: 1, Inside: 1, Outside: 3, Prompts: 1, Run: 3, RunSince: 2, Longest: 3, LongestSince: 2}},
		{"an inside write ends the run, and the longest is kept",
			[]Event{brief(0, "p1", "internal/a"), writeAt(1, "x/1.go"), writeAt(2, "x/2.go"), writeAt(3, "internal/a"), writeAt(4, "x/3.go")},
			Drift{Declared: 1, Inside: 1, Outside: 3, Prompts: 1, Run: 1, RunSince: 4, Longest: 2, LongestSince: 1}},
		{"an act that writes inside and outside is inside",
			[]Event{brief(0, "p1", "internal/a"), writeAt(1, "x/1.go"), writeAt(2, "docs/z.txt", "internal/a/sub/x.go")},
			Drift{Declared: 1, Inside: 1, Outside: 1, Prompts: 1, Longest: 1, LongestSince: 1}},
		{"a file a brief names to edit or verify is a place; the file beside it is not",
			[]Event{line(0, promptBriefKey, "p1", string(steer.LineStateDelivered), steer.PredEditedOrVerified, "cmd/x/main.go"), writeAt(1, "cmd/x/main.go"), writeAt(2, "cmd/x/other.go")},
			Drift{Declared: 1, Inside: 1, Outside: 1, Prompts: 1, Run: 1, RunSince: 2, Longest: 1, LongestSince: 2}},
		{"the root unit holds the root's own files, not the tree",
			[]Event{brief(0, "p1", "."), writeAt(1, "main.go"), writeAt(2, "internal/a/x.go")},
			Drift{Declared: 1, Inside: 1, Outside: 1, Prompts: 1, Run: 1, RunSince: 2, Longest: 1, LongestSince: 2}},
		{"of two runs of one length the first is the longest",
			[]Event{brief(0, "p1", "internal/a"), writeAt(1, "x/1.go"), writeAt(2, "x/2.go"), writeAt(3, "internal/a/x.go"), writeAt(4, "x/3.go"), writeAt(5, "x/4.go")},
			Drift{Declared: 1, Inside: 1, Outside: 4, Prompts: 1, Run: 2, RunSince: 4, Longest: 2, LongestSince: 1}},
		{"a brief the agent was not given still names the person's places",
			[]Event{line(0, promptBriefKey, "p1", string(steer.LineStateSuppressed), steer.PredOpenedUnit, "internal/a"), writeAt(1, "x/1.go")},
			Drift{Declared: 1, Outside: 1, Prompts: 1, Run: 1, RunSince: 1, Longest: 1, LongestSince: 1}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := DriftOf(c.evs); got != c.want {
				t.Errorf("drift\n got %+v\nwant %+v", got, c.want)
			}
			back := slices.Clone(c.evs)
			slices.Reverse(back)
			if got := DriftOf(back); got != c.want {
				t.Errorf("the same events in another order\n got %+v\nwant %+v", got, c.want)
			}
		})
	}
}

// TestDRIFT1_APromptOrAPlanEndsTheRun: a run is of acts nobody redirected.
// A new prompt ends it (the person spoke) and its brief's places are added
// to the ones named before; a plan that landed ends it (the plan_check
// record). A later line of the same prompt does not, and the brief the hook
// gives after an edit, of the unit the agent itself went to, names no place:
// an agent cannot declare its own way.
func TestDRIFT1_APromptOrAPlanEndsTheRun(t *testing.T) {
	delivered := string(steer.LineStateDelivered)
	for _, c := range []struct {
		name string
		evs  []Event
		want Drift
	}{
		{"a new prompt ends the run and adds its places",
			[]Event{brief(0, "p1", "internal/a"), writeAt(1, "internal/b/1.go"), writeAt(2, "internal/b/2.go"), brief(2, "p2", "internal/b"), writeAt(3, "internal/b/3.go"), writeAt(4, "internal/a/1.go")},
			Drift{Declared: 2, Inside: 2, Outside: 2, Prompts: 2, Longest: 2, LongestSince: 1}},
		{"a place two prompts name is one place",
			[]Event{brief(0, "p1", "internal/a"), brief(1, "p2", "internal/a"), writeAt(2, "internal/a/x.go")},
			Drift{Declared: 1, Inside: 1, Prompts: 2}},
		{"a prompt that names no place ends the run too",
			[]Event{brief(0, "p1", "internal/a"), writeAt(1, "x/1.go"), line(1, "note", "p2", delivered, ""), writeAt(2, "x/2.go")},
			Drift{Declared: 1, Outside: 2, Prompts: 2, Run: 1, RunSince: 2, Longest: 1, LongestSince: 1}},
		{"a plan that landed ends the run",
			[]Event{brief(0, "p1", "internal/a"), writeAt(1, "x/1.go"), writeAt(2, "x/2.go"), {Seq: 3, Type: store.TypePlanCheck}, writeAt(4, "x/3.go")},
			Drift{Declared: 1, Outside: 3, Prompts: 1, Plans: 1, Run: 1, RunSince: 4, Longest: 2, LongestSince: 1}},
		{"the brief after an edit names no place and ends no run",
			[]Event{brief(0, "p1", "internal/a"), writeAt(1, "internal/b/1.go"),
				line(1, "unitbrief:internal/b@0a1b", "p1", delivered, steer.PredOpenedUnit, "internal/b"), writeAt(2, "internal/b/2.go")},
			Drift{Declared: 1, Outside: 2, Prompts: 1, Run: 2, RunSince: 1, Longest: 2, LongestSince: 1}},
		{"a decision to leave paths alone and a symbol to reuse name no place to write",
			[]Event{line(0, promptBriefKey, "p1", delivered, steer.PredPathsUntouched, "dec:d1"), line(0, promptBriefKey, "p1", delivered, steer.PredCalledSymbol, "internal/r/r.go"),
				writeAt(1, "internal/r/r.go")},
			Drift{Unjudged: 1, Prompts: 1}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := DriftOf(c.evs); got != c.want {
				t.Errorf("drift\n got %+v\nwant %+v", got, c.want)
			}
		})
	}
}

// TestDRIFT1_AWriteTheRecordCannotPlaceIsCountedApart: a count never stands
// on a guess. Before any place is named a write is not judged. A write
// whose path the record withheld is counted as withheld and neither extends
// a run nor ends one, so a reader with a count above zero says the run is
// at least its length. A write outside the project is outside. A
// declaration that names no write is no act.
func TestDRIFT1_AWriteTheRecordCannotPlaceIsCountedApart(t *testing.T) {
	withheld := Event{Seq: 3, Type: store.TypeDeclaration, WroteWithheld: true}
	half := Event{Seq: 5, Type: store.TypeDeclaration, Wrote: []string{"internal/a/x.go"}, WroteWithheld: true}
	evs := []Event{
		writeAt(1, "x/0.go"),
		brief(1, "p1", "internal/a"),
		writeAt(2, "x/1.go"),
		withheld,
		{Seq: 4, Type: store.TypeDeclaration, WroteOutside: true},
		half,
		{Seq: 6, Type: store.TypeDeclaration},
		{Seq: 7, Type: store.TypeExecution, Wrote: []string{"internal/a/x.go"}},
	}
	want := Drift{Declared: 1, Outside: 2, Unjudged: 1, Withheld: 2, Prompts: 1, Run: 2, RunSince: 2, Longest: 2, LongestSince: 2}
	if got := DriftOf(evs); got != want {
		t.Errorf("drift\n got %+v\nwant %+v", got, want)
	}
	if got := DriftOf(nil); got != (Drift{}) {
		t.Errorf("no events: %+v", got)
	}
}

// TestDRIFT1_RecordedSessionsCountEveryWriteOnce: over the recorded
// sessions of testdata/sessions, whose lines the real hook and router
// wrote, every write a declaration names is in exactly one count, a run is
// never longer than the longest or than the acts outside, and a session
// whose log holds a prompt's brief naming a unit has a place declared: the
// key the counter reads is the one the writer writes.
func TestDRIFT1_RecordedSessionsCountEveryWriteOnce(t *testing.T) {
	briefs := 0
	for _, run := range loadFixtures(t) {
		d := DriftOf(run.Events)
		acts, named := 0, false
		for _, ev := range run.Events {
			if ev.Type == store.TypeDeclaration && (len(ev.Wrote) > 0 || ev.WroteWithheld || ev.WroteOutside) {
				acts++
			}
			if ev.Key == "graph" && slices.ContainsFunc(ev.Stated, func(r StatedReq) bool { return r.Pred == steer.PredOpenedUnit }) {
				named = true
			}
		}
		if got := d.Inside + d.Outside + d.Unjudged + d.Withheld; got != acts {
			t.Errorf("%s: the counts hold %d writes, the record names %d: %+v", run.Name, got, acts, d)
		}
		if d.Run > d.Longest || d.Longest > d.Outside || (d.Run == 0) != (d.RunSince == 0) || (d.Longest == 0) != (d.LongestSince == 0) {
			t.Errorf("%s: the runs do not agree with the counts: %+v", run.Name, d)
		}
		if named {
			briefs++
			if d.Declared == 0 {
				t.Errorf("%s: a prompt's brief names a unit and no place is declared: %+v", run.Name, d)
			}
		}
	}
	if briefs == 0 {
		t.Fatal("premise: no recorded session holds a prompt's brief that names a unit")
	}
}
