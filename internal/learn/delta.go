package learn

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang"
	"github.com/altrace-dev-role/rashomon/internal/secretshape"
	"github.com/altrace-dev-role/rashomon/internal/shape"
)

// Typed deltas in the learner (PF-HD4): the episode package types what
// resolved a mistake and knows no language and no secret; this file gives it
// the runners' rows (shape), the interpreters (lang) and the secret screen
// (secretshape), and says what a replay does with a refusal.

// runnerRows are the runner rows as a set, built on first use.
var runnerRows = sync.OnceValue(func() map[string]struct{} {
	rows := map[string]struct{}{}
	for _, r := range shape.RunnerNames() {
		rows[r] = struct{}{}
	}
	return rows
})

// deltaHooks answers what the episode package asks. The entropy test is a
// part of the secret screen (secretshape.Redact's second pass), so one
// function answers both questions.
func deltaHooks() episode.DeltaHooks {
	return episode.DeltaHooks{
		IsRunner:    func(words string) bool { _, ok := runnerRows()[words]; return ok },
		IsGeneric:   lang.GenericProgram,
		IsSecret:    secretshape.Secretish,
		HighEntropy: secretshape.Secretish,
	}
}

// ClassifyEpisode is the typed delta of what resolved e, nil where nothing
// did or no command was run. root is what working directories are relative to,
// "" for the first one of the session. A flag whose name replaymask would not
// print whole (-pWORD, a value glued to its flag) is not kept.
func ClassifyEpisode(e episode.Episode, root string) *episode.Delta {
	d := episode.ClassifyDelta(e, root, deltaHooks())
	if d == nil || !strings.HasPrefix(d.Name, "-") {
		return d
	}
	if printed, _ := maskWord(d.Name); printed == d.Name {
		return d
	}
	if d.Refusal != "" {
		return &episode.Delta{Refusal: d.Refusal}
	}
	return &episode.Delta{Refusal: episode.RefusalUnclassified}
}

// typedResolution is e's resolution with its delta: the one it carries (a
// mined row's), else one typed now from the commands still in memory (a
// transcript just read). A rerun that passed with nothing changed is left
// untyped: its statement says only that the act fails, and claims no fix.
func typedResolution(e episode.Episode) *episode.Resolution {
	r := e.Resolution
	if r == nil || r.Delta != nil {
		return r
	}
	d := ClassifyEpisode(e, "")
	if d == nil || d.Kind == episode.DeltaTransient {
		return r
	}
	c := *r
	c.Delta = d
	return &c
}

// resolved is typedResolution's answer and its signature, and notes on the
// group a signature that holds a delta no lesson may carry (LRN-4).
func (g *group) resolved(e episode.Episode) (string, *episode.Resolution) {
	r := typedResolution(e)
	sig := resolutionSig(r)
	if r != nil && r.Delta != nil && !r.Delta.Learnable() && g.barred[sig] == nil {
		if g.barred == nil {
			g.barred = map[string]*episode.Delta{}
		}
		g.barred[sig] = r.Delta
	}
	return sig, r
}

// RefusalCount is how many keys passed the gate and were withheld for one
// reason: a refusal, or a kind that is never learned.
type RefusalCount struct {
	Refusal episode.Refusal
	Count   int
	Hint    string
}

// refuse counts one key withheld for d, the counts in the order of their
// reasons so that one input gives one report.
func (r *ReplayReport) refuse(d *episode.Delta) {
	why := d.Refusal
	if why == "" {
		why = episode.Refusal(d.Kind)
	}
	i, found := slices.BinarySearchFunc(r.Refused, why, func(c RefusalCount, w episode.Refusal) int {
		return strings.Compare(string(c.Refusal), string(w))
	})
	if !found {
		r.Refused = slices.Insert(r.Refused, i, RefusalCount{Refusal: why, Hint: refusalHint(why)})
	}
	r.Refused[i].Count++
}

func refusalHint(why episode.Refusal) string {
	if why == episode.RefusalCredential {
		return "declare it in spec.json by name, never by value"
	}
	return "if it should hold, declare it in spec.json"
}

func (c RefusalCount) String() string {
	return fmt.Sprintf("%d withheld (%s): %s", c.Count, c.Refusal, c.Hint)
}

// deltaOf is the delta a lesson read from a file keeps: one that may be
// learned and whose every word passes the slot check, else none. The file
// may be another person's.
func deltaOf(ls Lesson) *episode.Delta {
	d := ls.Delta
	if d == nil || !d.Learnable() {
		return nil
	}
	for _, w := range strings.Fields(d.Name + " " + d.Value) {
		if !episode.CheckSlot(d.Kind, w, deltaHooks()) {
			return nil
		}
	}
	return d
}

// ErrSharedCache is CheckEnvPathRender's refusal of a variable that names a
// cache every project on the machine shares (LRN-35).
var ErrSharedCache = errors.New("learn: the variable names a cache other projects share")

// errEnvPath is the refusal of a directory that is not safe to name.
var errEnvPath = errors.New("learn: the directory is not one to suggest")

// sharedCache is whether a variable moves a cache that is shared: pointed at
// another directory it fetches everything again, or fills a second copy.
func sharedCache(varName string) bool {
	return strings.EqualFold(strings.TrimSpace(varName), "GOMODCACHE")
}
