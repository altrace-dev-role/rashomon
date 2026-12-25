package main

import (
	"os"
	"path/filepath"
	"unicode/utf8"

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

// learnJoin is the post's learned-lesson finding, nil for none. The checks
// run cheapest first: no learner directory (one Lstat, all an install with
// no lessons pays), a note that would reach no one, a project with no
// active.json, then the match in memory over at most learn.MaxProbation
// probation rows and the proven ones. Only a call that fires a lesson reads
// config.json, whose learn switch off gives none (learnOff), then the
// session's steer log and the transcript's compaction mark. One lesson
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
	a, err := learn.ReadActive(root, learn.ProjectDirForKey(root, proj))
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
	if len(fired) == 0 || learnOff(root, proj) {
		return nil
	}
	lines, _, err := st.ReadSteer(c.Session)
	if err != nil {
		// The log says what was given. Unread, it would say nothing was, and
		// each call that fires a lesson would be given it again (HD6-4).
		return nil
	}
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
// the first twelve bytes of its compact_boundary's uuid (epochOf), read from the
// transcript the payload names, from its tail only (a bounded read, whatever the
// transcript's size). A compaction (events.Boundary, form compact)
// re-arms every lesson given before it (learn.Armed), and a lesson given
// again carries the mark in its key (learn.DeliveryKey). A transcript that
// is missing or holds no boundary in its last directive.TailBytes gives "".
func compactEpoch(transcript string) string {
	if transcript == "" {
		return ""
	}
	b, ok, err := directive.LastBoundaryTail(transcript)
	if err != nil || !ok {
		return ""
	}
	return epochOf(b.UUID)
}

// epochOf is the mark a boundary's uuid gives: its first twelve bytes, cut
// back to the end of a whole character. The uuid is the transcript's text and
// not always a UUID: cut inside a character, the mark would be written to the
// steer log as another string than the one asked of it (the encoder replaces
// a broken character), no line would ever say the lesson was given in the
// epoch, and each trigger would give it again (HD6-9). A uuid that is not
// text at all gives no mark, for the same reason.
func epochOf(uuid string) string {
	n := min(len(uuid), 12)
	for n > 0 && n < len(uuid) && !utf8.RuneStart(uuid[n]) {
		n--
	}
	if !utf8.ValidString(uuid[:n]) {
		return ""
	}
	return uuid[:n]
}
