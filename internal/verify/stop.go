package verify

import (
	"cmp"
	"slices"
	"time"

	"github.com/altrace-ai/rashomon/internal/shape"
	"github.com/altrace-ai/rashomon/internal/spec"
	"github.com/altrace-ai/rashomon/internal/store"
)

// The Stop view (card 2.4) is a view over evaluate's one classification,
// beside the steer view: at the turn's end it gives recap the value line's
// row and counts, the claim scan the done flag reads, the gate programs the
// sentences name, the project index observed for this session, and the
// obligation ledger (card LEDGER-WIRE1). It is pure, as Evaluate is: the
// caller reads the index and the steer log before and writes the index and
// the checkpoint after.

// StopInput is what the Stop hook read beside the record: the prompt the
// digest chose, the project key of the payload's cwd ("" when it named none),
// the final message's head and tail windows, the install key the quotes are
// HMACed under and the declared gates' lines digested under, and the model
// texts of the notes delivered in the prompt. A replay of a Stop from the
// record sets the last two: MessageUnread says no final message is held, so
// what is read from it is unknown, never absent (INV-2); Required pins each
// gate it names, by gate name, to the Required the Stop's checkpoint
// recorded, the Stop-time truth the index on disk may since have moved past
// (nil pins nothing).
type StopInput struct {
	PromptID      string
	ProjectKey    string
	Head, Tail    []byte
	Key           []byte
	Delivered     [][]byte
	MessageUnread bool
	Required      map[string]bool
	// Inferred is the project's test command as gateinfer read it from the
	// project's own files, judged as one more gate (card GATE-INFER1); nil
	// for none. The Stop's caller sets it only while no spec declares a test
	// gate.
	Inferred *InferredGate
	// Root is the project the Stop read its spec and inferred gate from,
	// baseline.Key of the payload's cwd (card PROJECT-RESOLVE1), under
	// which evaluate places every gate; "" for none (evaluate).
	Root string
	// Platform reads the pgraph log under root, the snapshot's project root,
	// for written, the session's relevant .go writes, project-relative (card
	// PL-WIRE1): the ledger verb's replay and the Stop hook (PW1b-ON-230
	// step 2) set it to internal/platform's Read, which imports this
	// package; StopFailure and the catch-up leave it nil. EvaluateStop
	// calls it once, after classifying, only where the session wrote a Go
	// file; nil reads no log and owes no platform row.
	Platform func(root string, written []string) PlatformRead
	// PyPlatform is Platform's Python half (platform_py.go, parity row 6):
	// the Python unit of each of written, the session's relevant .py writes,
	// project-relative, from the graph index's configuration at or above
	// root, one family each. The Stop hook and the ledger's replay set it
	// where they set Platform; nil owes no Python platform row.
	PyPlatform func(root string, written []string) []PlatformFamily
	// Conflicts is each conflict the session was shown, with the seqs that
	// named it and the edit that resolved it (ConflictSeen, W-M2.4): the
	// Stop's caller fills it, as it fills StopView.Unbound, and EvaluateStop
	// reads no graph. nil for none, and then the ledger and the view are what
	// they were without it.
	Conflicts []ConflictSeen
	// UnitOf maps a written path to its unit's global id (W-M3.1), for the
	// turn rows about one unit; the Stop's caller fills it from the graph
	// index. nil adds no unit row.
	UnitOf UnitOf
	// Reqs is each requirement the caller checked (W-M3.4), an
	// expected_evidence row each, appended after the whole ledger
	// (reqObligations); nil for none, and then the ledger and the view are
	// what they were without it. No caller fills it yet.
	Reqs []ReqRow
	// Produced is each row the graph's producers derived (W-M3.3), placed after
	// the platform rows (producedObligations); nil for none, and then the
	// ledger is what it was without it. No caller fills it yet.
	Produced []ProducedRow
	// SinceSeq is the boundary before a subtask, commit, push or pull request
	// point, whose window starts after it (scopeWindow); 0 reads it from the
	// record. A Stop and a subagent's stop do not read it.
	SinceSeq int64
}

// InferredGate is a test command read from the project's own files: its
// words and the directory, relative to the project root, it runs in. The
// Stop judges it as the gate InferredGateID, required, since it stands for
// the project's own declaration (card GATE-INFER1, W2'). Learned is whether
// the index has seen a test run in the project: the row's trust is then the
// learned gates' word, builtin, and else SourceInferred, which the Stop's
// line labels. Its words never reach the record: the row's id is closed.
// From, the file it was read from, and Declared, whether the project names
// the command there rather than by convention, are the next prompt's note's
// (W5); EvaluateStop reads neither. Pending is a command read from the
// names of the project's files alone with no pass recorded for the project
// yet (PassedPath, card PYGATE1). The Stop judges it as the inferred gate
// only where its row holds a pass or states a run it bound (pendingJoins,
// card HANDOVER1); elsewhere its rows and claims are as with no inferred
// gate, and the line names it where it never ran (StopView.PendingCheck)
// or, where its row states a run, prints that row's line as if required,
// marked required after a pass (StopView.PendingView). StopView.FirstPass
// reports whether a run bound to it passed. Replayed marks a pending gate
// in the replay of a Stop whose checkpoint judged no inferred gate
// (replayInferred, cmd/rashomon): its row never joins, so the replay judges
// the gates that Stop judged, and it gives only the lines above. It is
// never kept.
type InferredGate struct {
	Argv     []string
	Dir      string
	Learned  bool
	From     string
	Declared bool
	Pending  bool
	Replayed bool
}

// StopView is EvaluateStop's result. Summary is TurnSummary over Snap and
// Turn; Programs maps each gate of Snap to its last run's program word or runner's name ("" when
// the record names none); Index is the index EvaluateStop was given, or a new
// one under the project key, observed in place when the key is set; Scan is
// the final message's claims against Snap's gates. Snap.Claims is the
// scan's claims as Claims gave them, before unowed withholds a done claim,
// when the recording is complete, so the checkpoint keeps the verdicts the
// next prompt reads (D90) and keeps a done claim on a complete Stop whether
// the gates or the expected evidence route read it; an incomplete record
// speaks no verdict (2.2.5, Silence).
type StopView struct {
	Snap    Snapshot
	Summary Summary
	Turn    TurnCounts
	// Done is the window the done flag reads where it is more than the turn
	// (doneWindow, BG-OUTCOME phase 2a): the turns since the last edit in the
	// gates' projects; nil where the turn holds that edit, or the session
	// made none.
	Done     *DoneWindow
	Programs map[string]string
	Index    *ProjectIndex
	Scan     ClaimScan
	// Expected is the task's expected evidence rows at Stop (card 3.3), in
	// spec.EvidenceKinds order, never nil.
	Expected []Expected
	// Obligations is the ledger at the Stop point (PF-PG5): the gates' rows
	// over the classification Snap came from, then Expected's rows, then the
	// turn's rows (turnObligations, W-M3.1) or the point's window rows
	// (scopeObligations, PF-PG13), never nil.
	Obligations []Obligation
	// Produced is StopInput.Produced, so a reader of Obligations can name a
	// produced row by its family (ProducedFamily).
	Produced []ProducedRow
	// Unbound is each repository spec, project-relative, the session edited
	// after the user trusted it (SPEC-TRUST-DROP1): its binding names
	// another digest, so what it declares flags to the user only until
	// `rashomon spec trust`. EvaluateStop reads no bindings, so the Stop's
	// caller fills it; nil for none.
	Unbound []string
	// Untrusted is each gate a spec declares from a source that reads
	// untrusted, in the spec's order (STOP-UNBOUND-FIRST): the brief names
	// it "(spec, untrusted)" and no run binds it (declaredGates), so the
	// Stop says it does not count rather than that no test or build is
	// known. The Stop's caller fills it beside Unbound; nil for none, and
	// nil after a session write under the store root, when no trust holds
	// for the rest of the session (hook.TrustRoot, D173).
	Untrusted []UntrustedGate
	// Platform is what StopInput.Platform read, the families Obligations'
	// platform_impact rows were built from, in their order; its Families nil
	// where nothing was read.
	Platform PlatformRead
	// Violations is each trusted or managed rule's violation in this turn,
	// its Seqs cut to the turn's (turnViolations), in spec order: the Stop
	// names them, where Summary's k counts the session's and names none
	// (D40; 1.8 Gate B F1; card RECALL-15). Nil for none.
	Violations []RuleVerdict
	// Conflicts is each unmet conflict group's row, in the ledger's order,
	// paired one to one with the unmet conflict rows of Obligations as
	// Platform pairs with platform rows (W-M2.4): recap names them. Nil for
	// none; a resolved or withheld conflict has no entry.
	Conflicts []ConflictRow
	// UnitRowsCut is how many unit rows past MaxTurnUnitRows the ledger left
	// out at this Stop (W-M3.1); 0 for none.
	UnitRowsCut int
	// FirstPass is whether, with the inferred gate Pending, a run bound to
	// it as its row would bind one passed at or before the point (card
	// PYGATE1): the Stop's caller then writes the project's passed file, so
	// the next Stop requires it. False with no pending gate.
	FirstPass bool
	// PendingCheck is the pending inferred gate's command name where its row
	// did not join and names no run at the point (card HANDOVER1, row 7):
	// the no-gate row's line says it was not run and is required after a
	// pass. "" otherwise, and with no pending gate.
	PendingCheck string
	// PendingView is, where the pending inferred gate's row did not join
	// and states a run (a wrapper call it did not bind, an empty run, or a
	// masked run with an edit after it; card HANDOVER1) and the turn's row
	// is the no-gate row, the view with that gate required over the same
	// record and point (pendingView), whose row is a gate's: recap prints
	// its line, marked required after a pass (the PM's rule of 3:22:54 PM
	// 11-28). Nil otherwise: on a turn that wrote nothing the view is read
	// over the done window instead, as Done.PendingView (DoneWindow). Only
	// its Snap, Summary, Turn, Programs and Index are set, and Done in the
	// window's. Index is the pointer EvaluateStop was given, which
	// EvaluateStop observes in place after building this view: read after
	// EvaluateStop returns it is the Stop's observed index, and nil where
	// EvaluateStop was given none. Recap reads Index on the no-gate row
	// alone, which this view's row never is.
	PendingView *StopView
	// Uncovered is, on a turn that edited a file while the session's coverage
	// alone keeps the record incomplete, the view of the same record with that
	// gap closed (uncoveredView), set as PendingView is. recap reads one thing
	// from it, a gate with no run, or no passing one, recorded since the last
	// edit, and says it as what the record holds. Nil otherwise.
	Uncovered *StopView
	// DoneExpected is whether the final message makes a strict done claim
	// only the expected evidence route reads (unowed): the window the flag
	// reads owes no gate a claim, but the session wrote and the main agent
	// acted, where a done claim was read before card STOP-PROJECT1 C2 (the
	// PM's word of 5:29 PM 11-28). Recap's unmetExpected and DoneEvidence
	// read it beside the scan; no gate reading does. The checkpoint keeps
	// the claim all the same (Snap.Claims).
	DoneExpected bool
	// Owed is each gate of the turn a claim reads other than green, with
	// the files and calls in its project over the turn (owedGates, card
	// STOP-PROJECT1 R1), in snapshot order: recap names the project each
	// is owed in where one is not the session's own. Nil on an incomplete
	// recording, and where no gate of the turn is owed; pendingView sets
	// none, as recap reads the Stop's own view for it.
	Owed []OwedGate
	// Indexed is, on a replay of a Stop whose checkpoint keeps its pins
	// (StopPins.Indexed, card RC-8), whether the index that Stop read held an
	// entry once it observed the session's runs: the no-gate row's sentence
	// reads it beside Index, which such a replay does not read. The replay
	// sets it; false everywhere else.
	Indexed bool
	// Launched is the call of the last script or shell launched after the
	// session's last relevant edit, where the turn's row, or its done
	// window's, is the no-gate row (lastLaunch): no gate can count what ran
	// in it, so recap names how to declare it. 0 for none, and on any other
	// row, whose gate names the call it may have run in (RunRef.Wrapped).
	Launched int64
}

// AllMet is LedgerAllMet over the view's own snapshot and ledger.
func (v *StopView) AllMet() bool { return LedgerAllMet(v.Snap, v.Obligations) }

// UntrustedGate is a gate a spec declares while the spec reads untrusted:
// its id, and the spec's path, project-relative as Unbound names it.
type UntrustedGate struct{ ID, Spec string }

// EvaluateStop is the Stop hook's view at pt. One classification feeds the
// snapshot, the programs, the index and the ledger, whose expected rows are
// the at-Stop ones the done flag reads. An incomplete record classifies
// nothing in evaluate, a contract the obligation view relies on, so here the
// run is classified once more for that case only, and that classification
// feeds the turn's counts and nothing else: an incomplete turn that wrote
// reads unknown, never none (D80).
func EvaluateStop(run *store.Run, idx *ProjectIndex, sp *spec.Compiled, pt Point, now time.Time, in StopInput) StopView {
	if run == nil {
		run = &store.Run{}
	}
	var c classified
	snap := evaluate(run, idx, sp, in.Key, in.Inferred, in.Root, pt, now, &c)
	pinRequired(&snap, in.Required)
	counted := c
	projects, wroteTurn := turnProjects(run, in.PromptID, pt.Seq), turnWrote(run, in.PromptID, pt.Seq)
	if resettle(&snap, in.Required != nil, projects, wroteTurn) {
		// The pins moved Required, which role reads, or a row owes nothing
		// off the turn or beside its write: the field and the flag are set
		// again, before markTurn as evaluate sets them.
		settle(&snap, run, &c, projects, wroteTurn)
	}
	if snap.Recording != Complete {
		counted.runs, counted.writes, counted.unnamed, counted.rewritten, _ = classifyWith(run, c.picks(run))
	}
	if snap.Recording == Complete {
		markTurn(snap.Gates, projects, wroteTurn)
	}
	roots := gateRoots(&snap)
	turn, turnSpan := countTurnSpan(run, counted, in.PromptID, pt.Seq, roots)
	turn.earlierCall = earlierCall(run, &counted, snap.Gates, pt.Seq)
	v := StopView{Snap: snap, Summary: TurnSummary(snap, turn), Turn: turn, Programs: programs(snap.Gates, c.runs), Produced: in.Produced, Index: idx,
		Violations: turnViolations(snap.SpecVerdicts, turn.FirstSeq)}
	v.Uncovered = uncoveredView(run, idx, sp, pt, now, in, &v)
	v.Owed = owedGates(run, counted, &snap, turnSpan)
	w, doneSpan, ok, owed := doneWindow(run, counted, turn, pt.Seq, onTurnRoots(&snap, roots, projects))
	if ok {
		w.earlierCall = turn.earlierCall
		v.Done = &DoneWindow{Turn: w, Summary: TurnSummary(snap, w), TurnFirstSeq: turn.FirstSeq,
			Owed: owedGates(run, counted, &snap, doneSpan)}
	}
	if snap.Recording == Complete && (v.Summary.Row == RowNoGate || v.Done != nil && v.Done.Summary.Row == RowNoGate) {
		v.Launched = lastLaunch(run, c.picks(run), counted.writes, pt.Seq)
	}
	inferredProgram(v.Programs, c.inferred)
	v.FirstPass = c.pendingPassed
	v.PendingCheck = c.pendingCheck
	if c.pendingAsIf && snap.Recording == Complete && in.Inferred != nil {
		// One evaluate at most: the turn's row is the no-gate row only on a
		// turn that wrote (TurnSummary), and a done window is read only on a
		// turn that wrote nothing (doneWindow), so the cases never meet.
		switch {
		case v.Summary.Row == RowNoGate:
			if p := pendingView(run, idx, sp, pt, now, in); p.Summary.Row != RowNone && p.Summary.Row != RowNoGate {
				v.PendingView = &p
			}
		case v.Done != nil && v.Done.Summary.Row == RowNoGate:
			// The same view read over the window the flag reads, its first
			// seq and its last edit, so its line names a run inside that
			// window; earlierCall is the view's gates', as the window's is
			// the Stop's.
			p := pendingView(run, idx, sp, pt, now, in)
			pw := v.Done.Turn
			pw.earlierCall = p.Turn.earlierCall
			if s := TurnSummary(p.Snap, pw); s.Row != RowNone && s.Row != RowNoGate {
				p.Turn, p.Summary = pw, s
				p.Done = &DoneWindow{Turn: pw, Summary: s, TurnFirstSeq: turn.FirstSeq}
				v.Done.PendingView = &p
			}
		}
	}
	if v.Index == nil {
		v.Index = &ProjectIndex{ProjectKey: in.ProjectKey}
	}
	if in.ProjectKey != "" {
		// Every run of the session is observed, so its aliases are read over
		// all of them, past the point too.
		v.Index.Observe(c.runs, aliasesOfAll(run, c.runs), pt.SessionID, now.UnixMilli())
	}
	// Done is read where the window the flag reads holds a write a gate of
	// its projects covers, or, on a turn with no gate of its own, one in a
	// project of the turn, named or not (doneWindow's owed, onTurnRoots, card
	// STOP-PROJECT1 C2 and its follow-up), and the main agent acted in this
	// turn; for the expected evidence route alone, also where the session
	// wrote a relevant file and the main agent acted (unowed); expected's
	// rows read the session's relevant write alone.
	wrote := WroteRelevant(run, pt.Seq)
	read := (owed || wrote) && turnActed(run, in.PromptID, pt.Seq)
	v.Scan = Claims(in.Head, in.Tail, in.Key, snap.Gates, read, claimSourceFor(pt.Kind), in.Delivered)
	// The record keeps every claim the scan read. unowed filters Scan in
	// place, so where it may withhold one the record takes a copy first.
	recorded := v.Scan.Claims
	if !owed {
		recorded = slices.Clone(recorded)
	}
	v.DoneExpected = unowed(&v.Scan, owed)
	v.Expected = expected(snap, evidenceIn{sp: sp, atStop: true, unread: in.MessageUnread, disclosed: v.Scan.Disclosed, wrote: wrote})
	groups := conflictGroups(in.Conflicts)
	v.Obligations = ledgerOf(snap, &c, v.Expected, groups...)
	v.Conflicts = unmetConflictRows(groups)
	evaluateStopPlatform(&v, snap, &c, run, in, pt.Seq)
	v.Obligations = append(v.Obligations, producedObligations(pointScope(snap), &snap, in.Produced)...)
	turnRows, cut := turnObligations(snap, &c, run, in.PromptID, in.Root, in.UnitOf)
	v.Obligations, v.UnitRowsCut = append(v.Obligations, turnRows...), cut
	v.Obligations = append(v.Obligations, scopeObligations(snap, &c, run, in)...)
	if len(in.Reqs) > 0 {
		v.Obligations = append(v.Obligations, reqObligations(pointScope(snap), &snap, in.Reqs)...)
	}
	if snap.Recording == Complete {
		v.Snap.Claims = recorded
	}
	// What the line rests on besides the record, for the checkpoint (card
	// RC-8): after Observe, as the no-gate row's sentence reads the index.
	v.Snap.stop = &StopPins{Row: string(v.Summary.Row), Inferred: inferredPin(in.Key, in.Inferred),
		Indexed: len(v.Index.Entries) > 0}
	return v
}

// Unpinned is whether a snapshot whose line the view prints, its own or a
// pending view's, holds a gate that read no pin on a replay from a Stop's
// pins (Snapshot.Unpinned): such a replay rebuilds no line.
func (v *StopView) Unpinned() bool {
	if v.Snap.Unpinned() || v.PendingView != nil && v.PendingView.Snap.Unpinned() {
		return true
	}
	return v.Done != nil && v.Done.PendingView != nil && v.Done.PendingView.Snap.Unpinned()
}

// unowed withholds the done claims of scan from every gate reading where the
// window the flag reads owes none (owed false, doneWindow), and reports
// whether one of them was strict: C2's owed narrows only what a claim answers
// to a gate, and the expected evidence route reads a strict done claim
// wherever the session wrote and the main agent acted, as it did before card
// STOP-PROJECT1 C2 (the PM's word of 5:29 PM 11-28). The rest of the scan,
// its Disclosed among it, is the wider read's. The claims are withheld after
// the cut to MaxClaims, so a message over that many keeps fewer than a scan
// that never read done would. One pass over the kept verdicts. It filters
// scan.Claims in place, over the same array, so EvaluateStop copies the
// claims first where owed is false: the record keeps what this withholds.
func unowed(scan *ClaimScan, owed bool) bool {
	if owed {
		return false
	}
	kept, strict := scan.Claims[:0], false
	for _, claim := range scan.Claims {
		if claim.Class != ClaimDone {
			kept = append(kept, claim)
		}
		strict = strict || claim.Class == ClaimDone && claim.Strict
	}
	scan.Claims = kept
	return strict
}

// pendingView is the view EvaluateStop builds over the same record and
// point with the pending inferred gate required: in.Inferred is copied with
// Pending cleared, and nothing else moves (StopView.PendingView, card
// HANDOVER1). It builds the snapshot, the turn and the programs alone: it
// observes no index, reads no platform log and scans no claim, so the
// Stop's own view keeps each of those, once. EvaluateStop calls it with a
// complete recording and a pending gate, and uncoveredView with the coverage
// closed, pending gate or none; one more evaluate runs.
func pendingView(run *store.Run, idx *ProjectIndex, sp *spec.Compiled, pt Point, now time.Time, in StopInput) StopView {
	inferred := in.Inferred
	if inferred != nil {
		inf := *inferred
		inf.Pending, inferred = false, &inf
	}
	var c classified
	snap := evaluate(run, idx, sp, in.Key, inferred, in.Root, pt, now, &c)
	pinRequired(&snap, in.Required)
	projects, wrote := turnProjects(run, in.PromptID, pt.Seq), turnWrote(run, in.PromptID, pt.Seq)
	if resettle(&snap, in.Required != nil, projects, wrote) {
		settle(&snap, run, &c, projects, wrote)
	}
	markTurn(snap.Gates, projects, wrote)
	turn := countTurn(run, c, in.PromptID, pt.Seq, gateRoots(&snap))
	turn.earlierCall = earlierCall(run, &c, snap.Gates, pt.Seq)
	v := StopView{Snap: snap, Summary: TurnSummary(snap, turn), Turn: turn, Programs: programs(snap.Gates, c.runs), Index: idx}
	inferredProgram(v.Programs, c.inferred)
	return v
}

// pinRequired sets each gate pins names to the Required it names; a gate
// pins does not name keeps evaluate's. Nil pins nothing. The caller then
// settles the snapshot again, since role reads Required.
func pinRequired(snap *Snapshot, pins map[string]bool) {
	if pins == nil {
		return
	}
	for i := range snap.Gates {
		if r, ok := pins[snap.Gates[i].Gate]; ok {
			snap.Gates[i].Required = r
		}
	}
}

// settle sets the snapshot's written field and then the record green that
// follows (D36), read over the gates as they stand, binding rule violations
// included (recordGreenOf): the one place both are set (step 1, my 7:03 PM
// 12-02 item 5), by evaluate and again by EvaluateStop and pendingView after
// pinRequired. It runs before markTurn, so the flag reads every gate,
// whichever turn ran it, but one that owes nothing in a project no call of
// the turn ran in (quietOff over projects, the turn's; evaluate passes nil,
// which leaves none out): the flag stays where it was set and is repaired in
// what it reads (the pm's 4:29 PM 12-02 item 6, on the director's review of
// A5; ruling 190 item 4). An incomplete recording classified nothing: its
// field holds the word incomplete and its flag is false, before any row is
// read, so a write the record lost holds it.
func settle(snap *Snapshot, run *store.Run, c *classified, projects []string, wrote bool) {
	if snap.Recording != Complete {
		snap.written = writtenSet{unknown: WrittenIncomplete}
		snap.RecordGreen, snap.RecordGreenAtSeq = false, nil
		return
	}
	unnamed := edits(run, c.unnamed)
	var owners map[int64]int64
	if len(unnamed) > 0 {
		owners = c.callOwners(run, snap.Point.Seq)
	}
	snap.written = writtenOf(run, snap.Gates, c.writes, unnamed, owners, snap.Point.Seq)
	snap.RecordGreen, snap.RecordGreenAtSeq = recordGreenOf(snap, projects, wrote)
}

// resettle reports whether the Stop sets the field and the flag again over
// projects, the turn's: where the pins moved Required, which role reads, or
// where a row quietOff leaves out stands, which evaluate's nil read.
func resettle(snap *Snapshot, pinned bool, projects []string, wrote bool) bool {
	return pinned || slices.ContainsFunc(snap.Gates, func(g GateState) bool { return quietOff(&g, projects, wrote) })
}

// programs maps each gate to the program of the run its LastRun names, found
// by seq among runs (seq order, so a binary search would do; a gate list is
// short and a map over runs is one pass). A run that records the runner it
// launched (call schema 8) is named by it, in the binary's own words --
// `python3 -m pytest`, not the interpreter `python3` the line starts with
// (D229); an older record's is the line's program word. The inferred gate
// with no run, or a wrapped one, is named by inferredProgram.
func programs(gates []GateState, runs []gateRun) map[string]string {
	bySeq := make(map[int64]string, len(runs))
	for _, r := range runs {
		bySeq[r.Seq] = cmp.Or(shape.RunnerNameOf(r.RunnerID), r.Program)
	}
	out := make(map[string]string, len(gates))
	for _, g := range gates {
		// A wrapped last run's line is the wrapper's (make, bash), never the
		// gate's runner, so it names no gate (WRAPPER-RUN1).
		if g.LastRun != nil && g.LastRun.Wrapped == WrapNone {
			out[g.Gate] = bySeq[g.LastRun.Seq]
		}
	}
	return out
}

// inferredProgram names the inferred gate, where programs left it unnamed
// (no run bound it), by its command's runner row, name, which evaluate took
// from the derivation that keyed the row (inferredGate; INFER-BUDGET1): a
// word of the binary's own lists, never of the project's file (GATE-INFER1,
// W4). None where the command names no runner.
func inferredProgram(programs map[string]string, name string) {
	if name != "" && programs[InferredGateID] == "" {
		programs[InferredGateID] = name
	}
}

// countTurn counts the prompt's turn up to seq at (2.2.11 TurnCounts). The
// window is the seq set of the prompt's declarations: gate runs and writes
// carry no prompt id, so membership is by their declaration's seq. A
// declaration whose prompt id is nil or "" is in no window. promptID ""
// selects the turn current at at, the prompt whose first declaration at or
// before at is latest (latestPrompt; D72, bounded at the point by card
// W-M3.1, Q4); a run with no prompt id has an empty window, never the whole
// run. Writes are the relevant named writes, as gateStates counts them: those
// a gate of roots covers (gateRoots; nil counts every one), so a turn that
// wrote only outside its project edited nothing a gate checks (card
// STALE-COVER1). Cost: one pass over the declarations, then one over each
// classified slice, O(D + R + W x G + U).
func countTurn(run *store.Run, c classified, promptID string, at int64, roots []string) TurnCounts {
	n, _ := countTurnSpan(run, c, promptID, at, roots)
	return n
}

// countTurnSpan is countTurn with the span it counted over, which the turn's
// owed gates read (owedGates), so a block names the files the counts count.
func countTurnSpan(run *store.Run, c classified, promptID string, at int64, roots []string) (TurnCounts, callSpan) {
	window, first := promptWindow(run, promptID, at)
	if len(window) == 0 {
		return TurnCounts{}, callSpan{}
	}
	sp := spanOf(run, window, at)
	n := countIn(run, c, sp.window, roots, sp.owner, at)
	n.FirstSeq = first
	return n, sp
}

// promptWindow is countTurn's window: the seq set of promptID's
// declarations at or before at, and the least of them, 0 for none.
// promptID "" selects the turn current at at (latestPrompt). One pass over the
// declarations.
func promptWindow(run *store.Run, promptID string, at int64) (map[int64]bool, int64) {
	if promptID == "" {
		promptID = latestPrompt(run.Declarations, at)
	}
	window := map[int64]bool{}
	var first int64
	for _, d := range run.Declarations {
		if d.PromptID != nil && *d.PromptID != "" && *d.PromptID == promptID && d.Seq <= at {
			window[d.Seq] = true
			if first == 0 || d.Seq < first {
				first = d.Seq
			}
		}
	}
	return window, first
}

// spanWindow is the seq set of every declaration from from through at:
// doneWindow's window. One pass over the declarations.
func spanWindow(run *store.Run, from, at int64) map[int64]bool {
	window := map[int64]bool{}
	for i := range run.Declarations {
		if s := run.Declarations[i].Seq; s >= from && s <= at {
			window[s] = true
		}
	}
	return window
}

// callOf is the call of the seq s, by its declaration's seq: owner's where
// withCalls added s, a call's part past its runner (rule 9); else s, a
// declaration's own.
func callOf(s int64, owner map[int64]int64) int64 {
	if call, ok := owner[s]; ok {
		return call
	}
	return s
}

// withCalls adds to window the seq of each execution at or before the point
// whose declaration's seq is in it, and returns each added seq's call: its
// declaration's seq. Rule 9 places a call's parts past its runner at its
// execution's seq (appendWrites), and they are the call's parts, so in its
// turn: membership stays by declaration, order moves, and a line names the
// call by its declaration (TurnCounts.UnnamedWriteCall). Seqs are one
// counter over every record kind, so no declaration holds an execution's.
func withCalls(run *store.Run, window map[int64]bool, point int64) map[int64]int64 {
	calls := map[string]int64{}
	for i := range run.Declarations {
		if d := &run.Declarations[i]; window[d.Seq] && d.ToolUseID != "" {
			calls[d.ToolUseID] = d.Seq
		}
	}
	owner := map[int64]int64{}
	for i := range run.Executions {
		x := &run.Executions[i]
		if x.Seq == nil || *x.Seq > point {
			continue
		}
		if s, ok := calls[x.ToolUseID]; ok {
			window[*x.Seq] = true
			owner[*x.Seq] = s
		}
	}
	return owner
}

// earlierCall is the call, by its declaration's seq, of the latest unnamed
// write a gate that holds the point counted (earlierSeq), 0 for none: the
// write the turn's row names where no call of the turn made it (G11). The
// seq is its order's, so an execution's maps to its call (callOwners), as
// UnnamedWriteCall's does, and a seq that is no execution's is a declaration's
// own, or a call whose declaration has no id, as countIn names it.
func earlierCall(run *store.Run, c *classified, gates []GateState, point int64) int64 {
	seq := earlierSeq(gates)
	if seq == 0 {
		return 0
	}
	return callOf(seq, c.callOwners(run, point))
}

// countIn counts c's records whose seq is in window, as countTurn counts a
// turn; FirstSeq is the caller's. owner is the call of each seq withCalls
// added, which UnnamedWriteCall, PossibleWrites and LastPossibleCall read.
// PathsWritten keys each write by its file (fileKey), so one path in two
// projects is two files. PossibleWrites places each call by its declaration
// in run, one
// more pass over the declarations only where roots are known and the window
// holds one; a call the pass does not find stays counted (fail closed). The
// named writes no gate of roots covers are keyed apart (outside), so the
// line can count every file the turn edited in every repository
// (FilesEdited) while Writes, PathsWritten and LastWriteSeq stay what a gate
// checks (STALE-COVER1); of those, only a write placed in a repository of
// the session at the point counts (placer, as the written field places it),
// so a write under no key, a scratch file in /tmp, is no file edited
// (ruling 40; row T50).
func countIn(run *store.Run, c classified, window map[int64]bool, roots []string, owner map[int64]int64, at int64) TurnCounts {
	var t TurnCounts
	paths, outside := map[string]bool{}, map[string]bool{}
	pl := placer{run: run, at: at}
	for _, w := range c.writes {
		if w.Path == nil || !Relevant(w.Class) || !window[w.Seq] {
			continue
		}
		if !coveredByAny(roots, &w) {
			if pl.placed(&w) {
				outside[w.fileKey()] = true
			}
			continue
		}
		t.Writes++
		paths[w.fileKey()] = true
		t.LastWriteSeq = max(t.LastWriteSeq, w.Seq)
	}
	t.PathsWritten, t.outside = len(paths), len(outside)
	for _, r := range c.runs {
		if window[r.Seq] {
			t.GateRuns++
		}
	}
	calls := map[int64]bool{}
	for _, s := range c.unnamed {
		if window[s] {
			t.UnnamedWriteSeq = max(t.UnnamedWriteSeq, s)
		}
	}
	for _, s := range edits(run, c.unnamed) {
		if window[s] {
			calls[callOf(s, owner)] = true
		}
	}
	if roots != nil && len(calls) > 0 {
		for i := range run.Declarations {
			if d := &run.Declarations[i]; calls[d.Seq] && !coversCallAny(roots, d) {
				delete(calls, d.Seq)
			}
		}
	}
	t.PossibleWrites = len(calls)
	for call := range calls {
		t.LastPossibleCall = max(t.LastPossibleCall, call)
	}
	t.UnnamedWriteCall = callOf(t.UnnamedWriteSeq, owner)
	for _, s := range c.rewritten {
		if window[s] {
			t.RewrittenGateSeq = max(t.RewrittenGateSeq, s)
		}
	}
	return t
}

// DoneWindow is the turns a done claim answers to where they are more than
// its own (doneWindow): their counts, and the row they read. TurnFirstSeq is
// the Stop's own turn's FirstSeq, the turn "in this turn" names where a line
// reads the window's counts in the turn's place (recap's doneRead): the
// window's FirstSeq is an earlier turn's. Owed is StopView.Owed over the
// window, which doneRead reads in the turn's place with the counts.
type DoneWindow struct {
	Turn         TurnCounts
	Summary      Summary
	TurnFirstSeq int64
	// PendingView is StopView.PendingView read over the window: where the
	// window's row is the no-gate row and the pending inferred gate's row
	// did not join and states a run (pendingAsIf: a wrapper call it did not
	// bind, an empty run, or a masked run with an edit after it), the view
	// with that gate required, its Turn this window's counts and its
	// Summary their row, a gate's (the PM's word of 5:10:13 PM 11-28).
	// recap's doneRead swaps it in beside Summary, so the row the flag
	// reads and the view built for that row are one pair. Its Done names
	// the Stop's own turn, as a view doneRead swapped does. Nil otherwise.
	PendingView *StopView
	Owed        []OwedGate
}

// doneWindow is the window the done flag reads (BG-OUTCOME phase 2a, the
// manager's ruling of 11-03): the turns from the one holding the session's
// last relevant write a root of roots covers, or its last call a root of
// roots covers that may have written files the record cannot name
// (lastPossible, card STOP-PROJECT1 C2), through at. A done claim is judged
// by the evidence since the last edit in the gates' projects, as the gates'
// states are, never by its turn alone; an edit no root covers opens nothing
// (coveredByAny, coversCallAny, as the turn counts it). The Stop's roots are
// its turn's gates', or its calls' projects on a turn with none
// (onTurnRoots, the follow-up to C2). ok is false where the turn holds a
// covered write itself, or the session has none: the turn is the window,
// and the line is the turn's. owed is whether the window the flag reads
// holds a covered write, the claim scan's read (EvaluateStop): true where
// the turn holds one and where ok; and, fail closed, where the session's
// last covered write is in a call with no prompt id, which places it in no
// turn. sp is the span the counts were read over, which the window's owed gates
// read; empty where ok is false. Cost: four passes over the declarations, one over the writes and
// one over the executions, only for a turn that wrote nothing.
func doneWindow(run *store.Run, c classified, turn TurnCounts, at int64, roots []string) (t TurnCounts, sp callSpan, ok, owed bool) {
	if turn.Writes > 0 || turn.PossibleWrites > 0 {
		return TurnCounts{}, callSpan{}, false, true
	}
	var last, home int64
	for i := range c.writes {
		if w := &c.writes[i]; w.Path != nil && Relevant(w.Class) && w.Seq <= at && w.Seq > last && coveredByAny(roots, w) {
			last, home = w.Seq, w.Seq
			if w.decl != nil {
				home = w.decl.Seq // a part past a runner is ordered by its execution (rule 9)
			}
		}
	}
	if s, call := lastPossible(run, c, at, roots); s > last {
		last, home = s, call
	}
	prompt := ""
	for i := range run.Declarations {
		if d := &run.Declarations[i]; d.Seq == home && d.PromptID != nil {
			prompt = *d.PromptID
		}
	}
	if last == 0 || prompt == "" {
		return TurnCounts{}, callSpan{}, false, last != 0
	}
	from := home
	for i := range run.Declarations {
		if d := &run.Declarations[i]; d.PromptID != nil && *d.PromptID == prompt && d.Seq < from {
			from = d.Seq
		}
	}
	sp = spanOf(run, spanWindow(run, from, at), at)
	// Parts past a runner count here too (rule 9).
	t = countIn(run, c, sp.window, roots, sp.owner, at)
	t.FirstSeq = from
	return t, sp, true, true
}

// lastPossible is the session's latest write at or before at that names no
// path (c.unnamed) in a call a gate of roots covers (coversCallAny): its
// order's seq, and its call by its declaration's seq, as doneWindow anchors
// a named write; 0 and 0 for none. A part past a runner is ordered by its
// execution and belongs to its call (callOwners).
func lastPossible(run *store.Run, c classified, at int64, roots []string) (seq, call int64) {
	if len(c.unnamed) == 0 {
		return 0, 0
	}
	owner := c.callOwners(run, at)
	latest := map[int64]int64{}
	for _, s := range edits(run, c.unnamed) {
		if s <= at {
			k := callOf(s, owner)
			latest[k] = max(latest[k], s)
		}
	}
	for i := range run.Declarations {
		if d := &run.Declarations[i]; latest[d.Seq] > seq && coversCallAny(roots, d) {
			seq, call = latest[d.Seq], d.Seq
		}
	}
	return seq, call
}

// latestPrompt is the prompt id whose first declaration at or before at has
// the greatest seq, digest.selectTurn's "current turn" read at the point;
// "" when no declaration by at names one. A declaration after at is never
// read (card W-M3.1, Q4), so the turn at a point over the whole record is
// the turn over the record's prefix at it (INV-11), as the ledger verb's
// replay needs. A live Stop reads as before, its record ending at its point;
// it reads otherwise only where a prompt's first declaration landed after
// the point's seq, which the unbounded read took for the current turn.
func latestPrompt(decls []store.Declaration, at int64) string {
	first := map[string]int64{}
	for _, d := range decls {
		if d.Seq > at || d.PromptID == nil || *d.PromptID == "" {
			continue
		}
		if s, ok := first[*d.PromptID]; !ok || d.Seq < s {
			first[*d.PromptID] = d.Seq
		}
	}
	latest, at := "", int64(-1)
	for id, s := range first {
		if s > at {
			latest, at = id, s
		}
	}
	return latest
}

// Kind is the checkpoint's record kind and version, for store.AppendRecord.
func (c *Checkpoint) Kind() (string, int) { return c.Type, c.SchemaVersion }

// SetSeq is the seq the store allocated the checkpoint under the run's lock.
func (c *Checkpoint) SetSeq(seq *int64) { c.Seq = seq }
