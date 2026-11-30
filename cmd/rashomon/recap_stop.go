package main

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/digest"
	"github.com/altrace-dev-role/rashomon/internal/fault"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/install"
	"github.com/altrace-dev-role/rashomon/internal/recap"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// The Stop view in recap (card 2.4 R1, R12). recapTurn reads the run once,
// and the digest and this view read that one run. Stop and StopFailure write
// what the view saw: the checkpoint on the record and the project index. The
// catch-up at the next prompt evaluates the same view and writes nothing, so a
// turn no Stop reached still gets its value line. Stop and the catch-up print
// it; StopFailure does not (tech 2.2.11 condition 4).

// stopTurn is the Stop view as recapTurn's line reads it: the view, the
// prompt's delivered notes (the claim scan strips them), the session's impact
// and the fingerprint of the counts the last printed clause carried, whether
// the summary switch is on (tech 2.2.11 condition 3: config.json's summary,
// absent means on, D71), and whether the value line and the done flag may
// print.
type stopTurn struct {
	view    verify.StopView
	notes   []recap.Note
	impact  recap.Impact
	shown   string
	summary bool
	speaks  bool
	// stops is the view of a Stop event itself, the one that records the
	// done verdict for the next prompt.
	stops bool
	// owed is what the turn end leaves the session's next prompt (card
	// GATE-INFER1, W5).
	owed recap.Owed
	// notice is the Stop's coverage notice, and marker the run-directory
	// marker that says it was said (coverageNotice); both are empty except
	// at a Stop event.
	notice, marker string
	// stands is whether the coverage notice stands (noticeStands), read at
	// the Stop and at the catch-up alike: line then drops the bare
	// incomplete line, which says nothing the notice did not.
	stands bool
	// doneShown is the digest of the done flag the person's line last
	// printed for the session (recap.StopShown): line prints the flag again
	// only over other evidence.
	doneShown string
}

// stopView evaluates the turn at the Stop point (card 2.4 R3) over run, the
// read recapTurn made, for the prompt the digest chose. A Stop-family event
// or the catch-up has a view; any other payload, a payload naming no
// session, and a run with no seq have none. The turn is judged against the
// spec discovered from the payload's cwd as the steer step discovers it
// (hook.DiscoverSpec, card 3.1 (c)), and with the content now of each file
// the session wrote (hook.TreeShas, card P5A). On Stop and StopFailure it
// appends the checkpoint and, with a cwd, writes the observed index.
//
// A checkpoint append that times out on the lock is dropped and the turn
// still speaks (D76): the record is derivable from the run. Any other append
// error is returned, and recapTurn prints nothing. An index read or write
// error is not: the index is bookkeeping, and the prior a missing one falls
// back to, every learned gate required, is the safe side (D74).
func stopView(st *store.Store, run *store.Run, d *digest.Digest, p recapPayload, pending bool, now time.Time) (stopTurn, error) {
	event := p.Harness.HookEventName
	writes := event == install.EventStop || event == install.EventStopFailure
	if run == nil || !writes && !pending {
		return stopTurn{}, nil
	}
	seq := run.LastSeq()
	if seq == 0 {
		return stopTurn{}, nil
	}
	if err := fault.Fail(fault.PointRecapStopView); err != nil {
		return stopTurn{}, err
	}
	pt := verify.Point{Kind: verify.PointStop, Seq: seq, SessionID: p.SessionID, StoreRoot: st.Root()}
	if d.PromptID != "" {
		pt.PromptID = &d.PromptID
	}
	// The files the session's tree names, as they are now: the claim
	// point's side of the binding (card P5A, D140).
	pt.Tree = hook.TreeShas(verify.TreeTargets(run))
	// The check by file state (item 10), on the turn's own Stop alone: the
	// catch-up runs at a later prompt, when the files may have moved since
	// the turn ended. The before-call tables a refused or interrupted call
	// left are removed there too.
	if writes {
		pt.State, pt.Listed = hook.TreeStates(st, p.SessionID, run, p.CWD, time.Now)
		hook.RemovePreTables(st, p.SessionID)
	}

	var path string
	var idx *verify.ProjectIndex
	key := baseline.Key(p.CWD)
	if key != "" {
		path = verify.IndexPath(st.Root(), key)
		idx, _ = verify.ReadIndex(path)
	}
	lines, _, _ := st.ReadSteer(p.SessionID)
	notes := recap.DeliveredNotes(lines, d.PromptID)
	in := verify.StopInput{
		PromptID: d.PromptID, Key: st.Key(), Delivered: modelTexts(notes),
		Head: []byte(p.LastAssistantMessage), Tail: []byte(p.LastMessageTail), Root: key,
	}
	if writes {
		in.ProjectKey = key
	}
	if event == install.EventStop {
		// The Stop alone reads the platform graph, for the line it prints:
		// StopFailure prints none, and the catch-up runs at the next prompt.
		in.Platform = stopPlatformRead
		in.PyPlatform = pyPlatformRead
	}
	projectDir, managedDir := specDirs()
	sp := hook.DiscoverSpec(p.CWD, projectDir, managedDir, hook.TrustRoot(run, st.Root(), seq))
	in.Inferred = inferredGate(key, sp, idx)
	clearPassed(in.Inferred, st.Root(), key)
	// Read before clearBeside: a gate read from the names of the project's
	// files with no pass recorded. Its first pass writes the passed file
	// whether it stays pending or the index makes it required (card ROW7-A).
	firstOpen := in.Inferred != nil && in.Inferred.Pending
	clearBeside(in.Inferred, in.Key, in.Root, idx, now.UnixMilli())
	in.Conflicts = conflictsSeen(run, seq)
	in.UnitOf = stopUnitOf(key)
	v := verify.EvaluateStop(run, idx, sp, pt, now, in)
	v.Unbound = unboundSpecs(run, &v.Snap, sp, st.Root(), seq)
	v.Untrusted = untrustedGates(run, sp, st.Root(), seq)
	// The steer lines are already read; no ledger opens at Stop (learn.Open
	// can write), so the lessons are not read here.
	impact := recap.ImpactOf(v, lines, nil)

	if writes {
		cp := verify.Cut(v.Snap, now)
		err := st.AppendRecord(p.SessionID, &cp)
		if err != nil && !errors.Is(err, store.ErrLockTimeout) {
			return stopTurn{}, err
		}
		if err == nil && key != "" {
			// After the append, so the pointer never names a record that was
			// dropped.
			noteCheckpoint(st.Root(), key, p.SessionID, cp.PointSeq, cp.RecordedAtUnixMS)
		}
		if path != "" {
			_, _ = verify.WriteIndex(path, v.Index)
		}
		if g := in.Inferred; g != nil && firstOpen && ((g.Pending && v.FirstPass) || (!g.Pending && joinedPass(&v.Snap))) && key != "" {
			// The first pass of a command read from the names of the
			// project's files (card PYGATE1), pending or made required by
			// the index (clearBeside, card ROW7-A): the next Stop requires
			// it. A write that fails records no pass.
			_ = verify.WritePassed(verify.PassedPath(st.Root(), key), &verify.Passed{FirstMS: now.UnixMilli()})
		}
	}
	stands := noticeStands(st, p.SessionID, &v.Snap)
	var notice, marker string
	if event == install.EventStop {
		notice, marker = coverageNotice(st, run, p.SessionID, &v.Snap)
	}
	shown, doneShown := recap.StopShown(st.Root(), p.SessionID)
	return stopTurn{view: v, notes: notes, impact: impact, shown: shown, doneShown: doneShown,
		stops: event == install.EventStop, summary: summaryOn(st.Root(), key), speaks: event == install.EventStop || pending,
		notice: notice, marker: marker, stands: stands, owed: owedNote(v, in.Inferred)}, nil
}

// coverageNotice is the Stop's coverage notice and the marker that says it
// was said, read from the claim gate's record reading, snap, and never from
// the digest's coverage: the two can differ, and the notice says what the
// claim checks do. While the gate reads the session's coverage as keeping
// them off, the notice is said once per session: ChecksOffRest when no later
// coverage record can clear it (verify.CoverageStuck), ChecksOff otherwise.
// At the first complete Stop after that notice, ChecksOn is said once. Every
// other Stop gets "", "". The markers are only looked at here; noticeSaid
// takes one once the line has been claimed, so a line that never printed
// leaves its notice for a later Stop.
func coverageNotice(st *store.Store, run *store.Run, sessionID string, snap *verify.Snapshot) (string, string) {
	switch {
	case verify.CoverageOff(snap.Notes):
		if st.NoticeTaken(sessionID, store.FileNoticeCoverage) {
			return "", ""
		}
		if verify.CoverageStuck(run) {
			return recap.ChecksOffRest, store.FileNoticeCoverage
		}
		return recap.ChecksOff, store.FileNoticeCoverage
	case snap.Recording == verify.Complete && st.NoticeTaken(sessionID, store.FileNoticeCoverage) &&
		!st.NoticeTaken(sessionID, store.FileNoticeCoverageClear):
		return recap.ChecksOn, store.FileNoticeCoverageClear
	}
	return "", ""
}

// noticeStands is whether the coverage notice stands: the claim gate's
// record reading, snap, keeps the checks off, the notice was said (its
// marker taken), and no line has said since that they are back on (the
// clear marker absent). The markers are only looked at, and with the
// checks on none is.
func noticeStands(st *store.Store, sessionID string, snap *verify.Snapshot) bool {
	return verify.CoverageOff(snap.Notes) && st.NoticeTaken(sessionID, store.FileNoticeCoverage) &&
		!st.NoticeTaken(sessionID, store.FileNoticeCoverageClear)
}

// noticeSaid takes the Stop's coverage marker once recapTurn has claimed the
// turn's line (speak), so the notice is not said again. A Stop that did not
// speak takes nothing, and a later Stop says the notice.
func (s stopTurn) noticeSaid(st *store.Store, sessionID string, speak bool) {
	if speak && s.marker != "" {
		_ = st.TakeNotice(sessionID, s.marker)
	}
}

// unboundSpecs is each repository spec in sp, project-relative, that the
// session wrote (a store_touched entry names it), that reads untrusted, and
// that a binding names: the binding is at another digest, or discovery would
// have read it trusted, so the user trusted it and an edit dropped the
// trust, which `rashomon spec trust` gives back (SPEC-TRUST-DROP1, d4). A
// spec never trusted is the brief's to name. After a session write under
// the store root no binding holds for the rest of the session
// (hook.TrustRoot, D173), so a trust would not give it back, and nothing is
// named. The bindings and the store-write pass are read only for an
// untrusted spec the session wrote.
func unboundSpecs(run *store.Run, snap *verify.Snapshot, sp *spec.Compiled, root string, seq int64) []string {
	if sp == nil {
		return nil
	}
	var out []string
	var b *spec.Bindings
	for _, s := range sp.Sources {
		if s.Trust != spec.Untrusted || !specWritten(snap, s.Path) {
			continue
		}
		if b == nil {
			var err error
			if b, err = spec.ReadBindings(spec.OSFS{}, root); err != nil || verify.StoreWritten(run, root, seq) {
				return nil
			}
		}
		project := hook.SpecProject(s.Path)
		if _, ok := b.Of(project, s.Path); ok {
			if r, err := filepath.Rel(project, s.Path); err == nil {
				out = append(out, filepath.ToSlash(r))
			}
		}
	}
	return out
}

// untrustedGates is each gate sp declares from a source that reads
// untrusted, with the source project-relative as unboundSpecs names it
// (STOP-UNBOUND-FIRST). After a session write under the store root it is
// nil: no trust holds for the rest of the session then (D173), so the Stop
// could name no step that makes the gate count. The store-write pass is
// read only when an untrusted spec declares a gate.
func untrustedGates(run *store.Run, sp *spec.Compiled, root string, seq int64) []verify.UntrustedGate {
	if sp == nil {
		return nil
	}
	var out []verify.UntrustedGate
	for _, d := range sp.Gates {
		s := sp.Sources[d.Source]
		if s.Trust != spec.Untrusted {
			continue
		}
		if r, err := filepath.Rel(hook.SpecProject(s.Path), s.Path); err == nil {
			out = append(out, verify.UntrustedGate{ID: d.ID, Spec: filepath.ToSlash(r)})
		}
	}
	if out != nil && verify.StoreWritten(run, root, seq) {
		return nil
	}
	return out
}

// specWritten reports whether a store_touched entry in snap names path. The
// entry's path is relativised to the call's project or cwd, so it names
// path when it is path or ends it after a separator.
func specWritten(snap *verify.Snapshot, path string) bool {
	slashed := filepath.ToSlash(path)
	return slices.ContainsFunc(snap.Integrity.Unresolved, func(e verify.IntegrityEntry) bool {
		return e.Check == verify.StoreTouched && e.Path != "" && (e.Path == slashed || strings.HasSuffix(slashed, "/"+e.Path))
	})
}

// noteCheckpoint makes the checkpoint at seq the project's Last in its own
// file, never the index, which alpha.1 cannot read with a key it does not name
// (INDEX-POINTER-FILE1): read, noted and written back. A file that does not
// read starts over from this checkpoint, and a write that fails is dropped:
// the pointer is a hint, and receipt.Pointed validates what it names. Two
// Stops at once race on it (read, note, write, no lock), and the last writer
// wins.
func noteCheckpoint(root, key, sessionID string, seq, atMS int64) {
	path := verify.CheckpointsPath(root, key)
	c, _ := verify.ReadCheckpoints(path)
	if c == nil {
		c = &verify.Checkpoints{}
	}
	c.NoteCheckpoint(sessionID, seq, atMS)
	_ = verify.WriteCheckpoints(path, c)
}

// summaryOn is the summary switch for the project key (baseline.Key of the
// turn's cwd): on unless config.json says off for the user or the project. A file
// that does not read leaves it on, which is the default: a switch that cannot
// be read is not one a person was heard to set.
func summaryOn(root, project string) bool {
	c, err := store.ReadConfig(root)
	return err != nil || c.SummaryOnFor(project)
}

// line is what speaks when recap.Line has no sentence (card 2.4 R12): the
// done flag (flag, from doneFlag) where the line has not printed it over the
// same evidence (digest, against doneShown), returning that digest as done,
// "" for every other line; else the value line while the summary switch is
// on, else the
// line naming the spec rules the turn matched (recap.RuleLine, RECALL-15),
// which, like the done flag, speaks with the switch off: the person declared
// the rule. clause is the fingerprint of the AutoSteer clause the line
// carries, "" with none (clauseImpact): the value line and the done flag
// both carry it, only while the switch is on and only when the counts
// differ from the last one printed (DONECLAUSE1). Under a standing coverage
// notice the value line is dropped when it is the bare incomplete line
// (recap.BareIncomplete), and the rule line gets its turn as for an empty
// value line; a line carrying anything more prints.
func (s stopTurn) line(sessionID string, fromPlugin bool, flag, digest string) (line string, ok bool, clause, done string) {
	if !s.speaks {
		return "", false, "", ""
	}
	if flag != "" && digest != s.doneShown {
		_, fp := s.clauseImpact()
		return flag, true, fp, digest
	}
	if !s.summary {
		l := recap.RuleLine(s.view, sessionID, fromPlugin)
		return l, l != "", "", ""
	}
	im, fp := s.clauseImpact()
	clause = fp
	l := recap.ValueLine(s.view, im, sessionID, fromPlugin)
	if s.stands && recap.BareIncomplete(s.view, l, sessionID, fromPlugin) {
		l = ""
	}
	if l == "" {
		l, clause = recap.RuleLine(s.view, sessionID, fromPlugin), ""
	}
	return l, l != "", clause, ""
}

// doneFlag is the turn's done flag and the digest of its evidence
// (verify.DoneEvidence), both "" where the turn does not speak or the flag
// does not fire. The digest is built only where the flag fires. The flag
// carries the AutoSteer clause by clauseImpact (DONECLAUSE1).
func (s stopTurn) doneFlag(sessionID string, fromPlugin bool) (flag, digest string) {
	if !s.speaks {
		return "", ""
	}
	im, _ := s.clauseImpact()
	flag, ok := recap.DoneFlagWith(s.view, im, sessionID, fromPlugin)
	if !ok {
		return "", ""
	}
	return flag, verify.DoneEvidence(s.view)
}

// clauseImpact is the AutoSteer clause's counts a turn's line carries, by
// the value line's own rule, and their fingerprint: s.impact while the
// summary switch is on and the counts are not empty and differ from the
// last printed (s.shown); else Impact{} and "". The done flag and the
// value line both read it, so a flagged line writes Shown as the value line
// does, and the next line of either kind prints the clause only on new
// counts (DONECLAUSE1).
func (s stopTurn) clauseImpact() (recap.Impact, string) {
	if !s.summary {
		return recap.Impact{}, ""
	}
	fp := s.impact.Fingerprint()
	if fp == s.shown || s.impact.Empty() {
		return recap.Impact{}, ""
	}
	return s.impact, fp
}

// backed is whether the turn speaks and its done claim was read and backed
// (recap.DoneBacked).
func (s stopTurn) backed() bool {
	return s.speaks && recap.DoneBacked(s.view)
}

// stopMarks is the done marks a Stop keeps: shown, the digest of the flag
// its line printed, and digest as the next prompt's and backed only on a
// Stop (the catch-up's turn was not one a Stop reached), whichever line
// printed.
func stopMarks(shown, digest string, stops, backed bool) recap.DoneMarks {
	m := recap.DoneMarks{Shown: shown}
	if stops {
		m.Flagged = digest
		m.Backed = backed
	}
	return m
}

// rules is the turn's rule lines for recap.Line's sentences to carry, where
// the turn speaks: StopFailure names no rule, as it prints no value line
// (tech 2.2.11 condition 4).
func (s stopTurn) rules() string {
	if !s.speaks {
		return ""
	}
	return recap.RuleLines(s.view)
}

// modelTexts is each note's model text, the lines the claim scan strips
// (card 2.4 R8b).
func modelTexts(notes []recap.Note) [][]byte {
	texts := make([][]byte, 0, len(notes))
	for _, n := range notes {
		texts = append(texts, n.ModelText)
	}
	return texts
}
