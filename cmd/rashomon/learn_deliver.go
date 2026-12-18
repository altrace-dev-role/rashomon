package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/directive"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/trace"
	"github.com/altrace-dev-role/rashomon/internal/trace/claudecode"
)

// Delivery of an approved lesson at its trigger (learning PR 7, LEARNING.md
// sections 6.1 and 7.1): the post's call is matched against the lessons a
// project's active.json holds, and the first that fires and is armed joins
// the call's findings, to be decided by steer.Route as any other note. The
// hook links no learner (TestP6_HookAndStoreImportNoLearner), so the match
// is made here and handed in as env.Join, as the unit brief is.
//
// Only an approved lesson is read at all: active.json holds the rows a person
// approved, is read against the ledger's manifest (learn.ReadActive, the one
// signed reader of the prompt path), and a state that does not check gives
// no lesson here (its flag is the prompt path's).

// maxLearnCommand is the longest command line the trigger reads, the
// hook's own cap for a line it matches in memory.
const maxLearnCommand = 8 << 10

// epochCap is the largest transcript the compaction mark is read from. A
// longer one gives no mark, so a lesson given before is not given again: a
// delivery missed, never a second one.
const epochCap = 8 << 20

// learnJoin is the post's learned-lesson finding, nil for none. The checks
// run cheapest first: no learner directory (one Lstat, all an install with
// no lessons pays), a note that would reach no one, a project with no
// active.json, then the match in memory over at most learn.MaxProbation
// probation rows and the proven ones. Only a call that fires a lesson reads
// the session's steer log and the transcript's compaction mark. One lesson
// at most is given for a call, proven before probation, the order OnTrial
// gives; a lesson that fires and was given in this epoch (learn.Armed) is
// passed over for the next.
func learnJoin(st *store.Store, p *hook.Post, env hook.SteerEnv, transcript string) []steer.Finding {
	c, ok := p.Call()
	if !ok || c.AgentID != "" {
		return nil
	}
	root := st.Root()
	if _, err := os.Lstat(filepath.Join(root, learn.DirLearn)); err != nil {
		return nil
	}
	if p.Unheard(env) {
		return nil
	}
	proj := baseline.KeyOf(baseline.Resolve(c.Cwd))
	if proj == "" {
		return nil
	}
	a, err := learn.ReadActive(root, strings.TrimSuffix(baseline.FileName(proj), baseline.FileExt))
	if err != nil || a.Unchecked != "" {
		return nil
	}
	trial := learn.OnTrial(a)
	if len(trial) == 0 {
		return nil
	}
	ev := learn.NewEvent(learnSteps(c, proj), proj)
	var fired []learn.Lesson
	for _, ls := range trial {
		if learn.Trigger(ls, ev) {
			fired = append(fired, ls)
		}
	}
	if len(fired) == 0 {
		return nil
	}
	lines, _, _ := st.ReadSteer(c.Session)
	given := learn.Delivered(lines)
	epoch := compactEpoch(transcript)
	for _, ls := range fired {
		if !learn.Armed(given, ls.ID, epoch) {
			continue
		}
		if f, ok := learn.Delivery(ls, epoch, c.Session, c.Seq); ok {
			return []steer.Finding{f}
		}
	}
	return nil
}

// learnSteps is the landed call as the detectors' agent-neutral steps: the
// call, and its result when the event says it ended badly. Only what the
// payload names is set: the class from the tool, a command's line and a
// file tool's path from the input as the shape reader reads them (no new
// decode of the payload), and a failure's error text for its fingerprint.
// The window is the one call, so a command's unanchored words are admitted
// by that call alone.
func learnSteps(c hook.CallFacts, root string) []trace.Step {
	cwd := baseline.Resolve(c.Cwd)
	call := &trace.CallStep{ID: c.Session, Tool: c.Tool, Class: claudecode.ActClass(c.Tool), Input: c.Input}
	switch call.Class {
	case trace.ActExec:
		call.Command, _ = shape.CommandLine(c.Tool, c.Input, maxLearnCommand)
	case trace.ActEdit, trace.ActWrite:
		if path := shape.DeclaredPath(c.Tool, c.Input); path != nil {
			call.Changes = []trace.Change{{Path: *path}}
		}
	case trace.ActRead:
		if path := shape.DeclaredPath(c.Tool, c.Input); path != nil {
			call.Paths = []string{*path}
		}
	}
	steps := []trace.Step{{Kind: trace.Call, Session: c.Session, Cwd: cwd, Call: call}}
	res := &trace.ResultStep{CallID: call.ID}
	if c.Failed {
		res.Failed, res.Text, res.Output = true, c.ErrorHead, c.ErrorHead
		res.Error = claudecode.ToolError(c.ErrorHead)
		if c.Interrupted {
			res.Denied = trace.DeniedByPerson
		}
	}
	return append(steps, trace.Step{Kind: trace.Result, Session: c.Session, Cwd: cwd, Result: res})
}

// compactEpoch is the mark of the session's last compaction, "" for none:
// the first twelve characters of its compact_boundary's uuid, read from the
// transcript the payload names. A compaction (events.Boundary, form compact)
// re-arms every lesson given before it (learn.Armed), and a lesson given
// again carries the mark in its key (learn.DeliveryKey). A transcript that
// is missing, too large (epochCap) or holds no boundary gives "".
func compactEpoch(transcript string) string {
	if transcript == "" {
		return ""
	}
	b, ok, err := directive.LastBoundary(transcript, epochCap)
	if err != nil || !ok {
		return ""
	}
	return b.UUID[:min(len(b.UUID), 12)]
}
