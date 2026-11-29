package main

import (
	"errors"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/digest"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/report/gather"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// A replay evaluates a session's Stop view again at its last Stop point,
// from the record (card LEDGER-WIRE1): the ledger verb prints it, and the
// session report's checks read it. The point is the last checkpoint's, its
// point_seq, prompt and recorded time, with each gate's Required pinned to
// what the checkpoint recorded, the Stop-time truth the project index may
// since have moved past; with no readable checkpoint it is the record's last
// seq, the clock now and the index on disk.
//
// The conflicts the session was shown are in the record: the replay folds
// the run's conflict_check records at the point's seq through conflictsSeen,
// the reader the live Stop uses, so with a checkpoint its unmet conflict rows
// are the Stop's.
//
// The record does not hold everything the Stop read, so a replay reads each
// missing input the way that can make a row stricter than the Stop's, never
// more favourable, and carries what it read for the caller to name:
//   - the spec is discovered from the record's project root, as the Stop
//     discovers it from its cwd (hook.DiscoverSpec), and trusted by the
//     store's bindings as the Stop's is, so a trusted spec's declared gates
//     stay; the task file it carries is outside the checkpoint's spec_digest;
//   - the tree is the files' content now (hook.TreeShas, as the Stop reads
//     it), so a file changed since the Stop reads stale;
//   - the file state is the project's listed files now against the session's
//     own run tables (hook.TreeStates, as the Stop reads them), so a file
//     changed since the Stop reads stale, and a table gone since (the
//     family's next run replaced it) reads no state, never equal; as with
//     the tree, a Stop whose walk failed (its deadline, a race) read no
//     state where the replay's walk may read one;
//   - the inferred test gate (GATE-INFER1) is read from the project's files
//     now, and only where the checkpoint names it, so a CI file changed
//     since names the command it holds now, and with no index read its line
//     keeps the "(inferred)" label the Stop may have dropped;
//   - where the caller passes a platform reader (the ledger verb passes
//     platformRead; the session report passes none), the pgraph log, its
//     digests, the go.mod files and the written Go files are read now, so a
//     sync or an edit since the Stop moves the platform rows' families;
//   - the final message is not in the record, so what is read from it is
//     unknown (StopInput.MessageUnread);
//   - a gate the checkpoint's cut omitted (GatesOmitted, greens first) has no
//     recorded Required and keeps the fail-closed prior, required.
//
// A replay writes nothing: no checkpoint, no index, no tree-state table, and
// no before-call file is written or removed (the live Stop removes those).

// errNoRecords is a replay of a session the store holds no record of.
var errNoRecords = errors.New("the session has no records here")

// stopReplay is a replayed Stop view and what it was read from. Checkpoint
// is nil when none was readable; Spec is the spec discovered now, nil for
// none.
type stopReplay struct {
	View       verify.StopView
	Checkpoint *verify.Checkpoint
	Spec       *spec.Compiled

	// Turn is the window the replay's turn rows were read over:
	// verify.TurnWindow at the point for the prompt id the replay passed (the
	// checkpoint's, "" with none), so the verb can name a turn row's family.
	Turn verify.Window

	// Unpassed is the inferred gate's argv where the checkpoint lists it
	// required, it was read from the names of the project's files
	// (replayInferred's named), and the project's passed file names no pass
	// now: no pass of the exact command is recorded (F-614-3 (b), the PM's
	// ledger line). The checkpoint does not say why its Stop listed it, a
	// bound run or the index (card ROW7-A), so the line states only what the
	// record holds. nil otherwise.
	Unpassed []string
}

// replayLastStop replays sessionID's last Stop from st, reading the platform
// graph through platform, nil for none. A session with no records in st is
// errNoRecords, never an empty view.
func replayLastStop(st *store.Store, sessionID string, platform func(string, []string) verify.PlatformRead) (stopReplay, error) {
	run, err := digest.ReadRun(st, sessionID)
	if err != nil {
		return stopReplay{}, err
	}
	if run.LastSeq() == 0 {
		return stopReplay{}, errNoRecords
	}
	cp, err := gather.LastStop(st, sessionID)
	if err != nil {
		return stopReplay{}, err
	}
	pt := verify.Point{Kind: verify.PointStop, Seq: run.LastSeq(), SessionID: sessionID}
	now := time.Now()
	in := verify.StopInput{Key: st.Key(), MessageUnread: true}
	in.Platform = platform
	if platform != nil {
		in.PyPlatform = pyPlatformRead
	}
	if cp != nil {
		pt.Seq, pt.PromptID, now = cp.PointSeq, cp.PromptID, time.UnixMilli(cp.RecordedAtUnixMS)
		if cp.PromptID != nil {
			in.PromptID = *cp.PromptID
		}
		in.Required = make(map[string]bool, len(cp.Gates))
		for _, g := range cp.Gates {
			in.Required[g.Gate] = g.Required
		}
	}
	in.Conflicts = conflictsSeen(run, pt.Seq)
	pt.Tree = hook.TreeShas(verify.TreeTargets(run))
	r := stopReplay{Checkpoint: cp}
	var idx *verify.ProjectIndex
	// The root the live Stop judged under, from its checkpoint; with none,
	// the latest declaration's (PROJECT-RESOLVE1).
	root := verify.ProjectRoot(run, pt.Seq)
	if cp != nil {
		root = cp.ProjectRoot
	}
	in.Root = root
	// The check by file state (item 10) walks the project's listed files now
	// and reads them against the table the post kept for this session's own
	// green run, bound to that run's recorded digest and the walk's root, as
	// the Stop reads it: a change since reads stale, and no table for that
	// run, or one under another root, reads no state, as before.
	if root != "" {
		pt.State, pt.Listed = hook.TreeStates(st, sessionID, run, root, time.Now)
	}
	in.UnitOf = stopUnitOf(root)
	if root != "" {
		if key := baseline.Key(root); cp == nil && key != "" {
			idx, _ = verify.ReadIndex(verify.IndexPath(st.Root(), key))
		}
		projectDir, managedDir := specDirs()
		r.Spec = hook.DiscoverSpec(root, projectDir, managedDir, hook.TrustRoot(run, st.Root(), pt.Seq))
		inf, named := replayInferred(root, r.Spec, idx, in.Required)
		in.Inferred = inf
		if in.Required == nil {
			// A checkpoint fixes what its Stop judged (replayInferred): a
			// passed file a later Stop wrote must not make a gate that Stop
			// left pending required here. With none, the gate is cleared by
			// the live Stop's two rules, in its order: a recorded pass, then
			// a test family of the command's own that the index requires
			// (clearBeside, card ROW7-A). Both are read now, as the files and
			// the index are, so where the index still requires the command
			// the replay shows a required row, as the live Stop did, and not
			// a pending line.
			clearPassed(in.Inferred, st.Root(), baseline.Key(root))
			clearBeside(in.Inferred, in.Key, in.Root, idx, now.UnixMilli())
		}
		if key := baseline.Key(root); named && in.Required[verify.InferredGateID] && key != "" && !verify.HasPassed(verify.PassedPath(st.Root(), key)) {
			r.Unpassed = inf.Argv
		}
	}
	r.View = verify.EvaluateStop(run, idx, r.Spec, pt, now, in)
	r.Turn = verify.TurnWindow(run, in.PromptID, pt.Seq)
	return r, nil
}
