package session

import (
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// Drift is what a session's record says of where it wrote against where its
// prompts pointed (PLAN.md AD18; the scope signal of Part B3, read within
// one session): counts and record seqs, never a path or a word, so it can
// go where a Frontier goes. It is a pure function of the events (DriftOf).
// No engine or report reads it yet, and the Frontier does not hold it: a
// later fold_version adds it there.
//
// A place is a unit's directory or a file that the graph brief of a prompt
// named: the line under the brief's key (promptBriefKey) stating
// opened_unit or edited_or_verified, in any state, since a brief the agent
// was not given (an arm that held it back, the budget) still says where the
// person pointed. The places add up over the session's prompts. Three lines
// name none: the brief the hook gives after an edit, which names the unit
// the agent itself went to; a decision to leave paths alone; and a symbol
// to reuse, which is a file to call.
//
// An act is a declaration that names a write. It is inside when one of its
// paths is a place or lies under one (the root unit, ".", holds the root's
// own files), and outside when none is, a write outside the project
// included. A run is the acts in a row that are outside. An inside act ends
// it, and so does a new prompt (the person spoke) or a plan that landed (a
// plan_check record): a run is of acts nobody redirected.
//
// What the record cannot place is counted and never guessed. Unjudged are
// the acts before any place was named. Withheld are the acts whose path
// the record withheld (below record scope v5, every one): they neither
// extend a run nor end it, so with Withheld above zero a run is at least
// its length and Inside is at least its count. A prompt that wrote no
// steer line is not seen, as the fold does not see it (intent), and a plan
// is seen only where its check ran (steering on, a prompt, consent).
type Drift struct {
	// Declared is how many places the prompts' briefs named.
	Declared int `json:"declared"`
	// Inside, Outside, Unjudged and Withheld count the session's acts, each
	// act in one of them.
	Inside   int `json:"inside"`
	Outside  int `json:"outside"`
	Unjudged int `json:"unjudged"`
	Withheld int `json:"withheld"`
	// Prompts and Plans count what ends a run: the prompts seen and the
	// plans that landed.
	Prompts int `json:"prompts"`
	Plans   int `json:"plans"`
	// Run is the run the session stands in at its last event, 0 for none,
	// and RunSince the seq of its first act. Longest is the longest run of
	// the session, the first of that length, and LongestSince its first
	// act's seq.
	Run          int   `json:"run"`
	RunSince     int64 `json:"run_since"`
	Longest      int   `json:"longest"`
	LongestSince int64 `json:"longest_since"`
}

// promptBriefKey is the key of the graph brief a prompt is given, among
// the prompt's task-preflight findings (cmd/rashomon's keyGraph, which no
// package exports). The recorded sessions of testdata hold it as the
// writer wrote it, and TestDRIFT1_RecordedSessionsCountEveryWriteOnce
// reads them.
const promptBriefKey = "graph"

// driftFold is DriftOf's state: the counts, the places named so far and
// the prompts seen.
type driftFold struct {
	d       Drift
	places  []string
	prompts map[string]bool
}

// DriftOf counts a session's drift from its events, the ones Fold takes, in
// any order: it reads them in the merged order (Event.Before).
func DriftOf(evs []Event) Drift {
	w := driftFold{prompts: map[string]bool{}}
	for _, ev := range sortedCopy(evs) {
		w.step(ev)
	}
	return w.d
}

// step applies one event: what ends a run first, then the places a
// prompt's brief names, then the act.
func (w *driftFold) step(ev Event) {
	if ev.PromptID != "" && !w.prompts[ev.PromptID] {
		w.prompts[ev.PromptID] = true
		w.d.Prompts++
		w.d.Run, w.d.RunSince = 0, 0
	}
	if ev.Type == store.TypePlanCheck {
		w.d.Plans++
		w.d.Run, w.d.RunSince = 0, 0
	}
	if ev.Key == promptBriefKey {
		for _, r := range ev.Stated {
			if (r.Pred == steer.PredOpenedUnit || r.Pred == steer.PredEditedOrVerified) && !slices.Contains(w.places, r.Arg) {
				w.places = append(w.places, r.Arg)
			}
		}
		w.d.Declared = len(w.places)
	}
	if ev.Type != store.TypeDeclaration || len(ev.Wrote) == 0 && !ev.WroteWithheld && !ev.WroteOutside {
		return
	}
	switch {
	case ev.WroteWithheld:
		w.d.Withheld++
	case len(w.places) == 0:
		w.d.Unjudged++
	case slices.ContainsFunc(ev.Wrote, w.placed):
		w.d.Inside++
		w.d.Run, w.d.RunSince = 0, 0
	default:
		w.d.Outside++
		if w.d.Run++; w.d.Run == 1 {
			w.d.RunSince = ev.Seq
		}
		if w.d.Run > w.d.Longest {
			w.d.Longest, w.d.LongestSince = w.d.Run, w.d.RunSince
		}
	}
}

// placed reports whether the written path p is a named place or lies under
// one. The root unit's place is ".": it holds the files of the root
// directory, not the tree under it, as a unit holds its own directory's.
func (w *driftFold) placed(p string) bool {
	return slices.ContainsFunc(w.places, func(a string) bool {
		if a == "." {
			return !strings.Contains(p, "/")
		}
		return p == a || strings.HasPrefix(p, a+"/")
	})
}
