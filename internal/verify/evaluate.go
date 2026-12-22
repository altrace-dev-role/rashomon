package verify

import (
	"slices"
	"strconv"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// ProjectIndex is the per-project learned-gate index (2.2.10): its file is
// IndexPath's, and index.go reads, observes and writes it. Entries is sorted
// by Family, and never null in the encoding.
//
// Its keys, here and in IndexEntry, are v1.2.0-alpha.1's and no other:
// alpha.1 reads the index with DisallowUnknownFields and its Stop writes a
// fresh one over a file it cannot read, so a key added here costs a person
// who goes back to alpha.1 the project's learned gates. A new key goes in a
// file of its own, as the last two checkpoints did (Checkpoints,
// INDEX-POINTER-FILE1).
type ProjectIndex struct {
	ProjectKey string       `json:"project_key"`
	Entries    []IndexEntry `json:"entries"`
}

// Evaluate is the evaluator of 2.2.4: a pure fold from the record, the index,
// the spec and the point to a Snapshot. It opens no file, reads no clock but
// the now it is given, which only the index reads, and depends on no map
// order.
//
// The point is the only cut: each reader takes pt.Seq, and Seq 0 counts no
// call. None needs a sort here, since each is independent of the order of
// the records (VER44). What the turn is, its ProjectRoot and its Spec, is set
// first. Then recording decides whether anything may speak: an incomplete
// record says nothing, no gate and no record green, and its notes say why
// (2.2.5, Silence; VER 11). Otherwise the gates are classify then gateStates
// at the point. A gate is required when the index requires its family at now;
// with no index, or one that requires no family yet, every learned gate is
// unless something owed stands at its root (D38, indexLearned, retractPrior).
// Integrity is the window's integrity view (integrity.go),
// from 0, the run: v0 deviation (D40), window = the run until 1.8w; a skip
// added and never removed holds RecordGreen false for the session. The spec's
// rules are judged over the same classification (ruleVerdicts). The record
// is green when at least one gate is required, every required gate is Green
// (D36), no integrity check is unresolved (PF-IV3, D39) and no trusted or
// managed rule is violated (PF-PG8), as of the latest LastGreen among the
// gates. Every list is non-nil, so a consumer never reads null as unknown.
//
// Evaluate at a point equals Evaluate over the record's prefix by declaration
// at that point (INV-11, D37; RES14b), with one stated exception. A gate's
// kind, and so the kind token of its name, is read over the whole family
// record (kindOf, D33 item 3). So a runner whose recorded kind lands only
// after the point names its gate by that kind at the point, and by its
// inferred kind in the prefix (RES14c). A nil run is an empty one.
//
// Evaluate holds no install key, so no line a spec declares digests as the
// hook digested the runs, and it reads no declared gate: its rows are the
// learned ones alone. EvaluateStop and SteerAt take the key and join them
// (card DECLARED-GATES1).
func Evaluate(run *store.Run, idx *ProjectIndex, sp *spec.Compiled, pt Point, now time.Time) Snapshot {
	return evaluate(run, idx, sp, nil, nil, "", pt, now, &classified{})
}

// classified is what evaluate classified beside the snapshot, for the Stop
// view, its ledger and the steer view (EvaluateStop, SteerAt): classify's
// four returns, in seq order; nil where the record is incomplete, which
// classifies nothing.
type classified struct {
	runs      []gateRun
	writes    []write
	unnamed   []int64
	rewritten []int64
	// learned is indexLearned's answer at the point, which stale-evidence
	// reads: nothing raises it before a family is established.
	learned bool
	// inferred is the inferred gate's runner name from the derivation that
	// keyed its row, which the Stop names the row by; "" for none.
	inferred string
	// gates are the declared and inferred gates evaluate joined, and
	// inferredDeclared whether the inferred one is the project's own word
	// (InferredGate.Declared): the platform rows' gate (testRunners), kept
	// here so the Stop derives no gate line twice (INFER-BUDGET1).
	gates            []declaredGate
	inferredDeclared bool
	// pendingPassed is whether a run bound to the pending inferred gate
	// (InferredGate.Pending), read as its row would read it, passed at the
	// point in the gate's own words (pendingRow, ownGreen; F-614-3 (b)):
	// StopView.FirstPass. False with none, and where every pass ran with
	// other arguments.
	pendingPassed bool
	// pendingCheck is the pending inferred gate's runner name where its row,
	// built alone (pendingRow), did not join and names no run: the gate
	// bound none at the point and no call it did not bind follows the last
	// write (card HANDOVER1, row 7): StopView.PendingCheck. "" otherwise.
	pendingCheck string
	// pendingAsIf is whether the pending inferred gate's row, built alone,
	// did not join and is not row 7: a wrapper call it did not bind, an
	// empty run, or a masked run with an edit after it. The Stop then
	// builds the line the gate would print once required (StopView.
	// PendingView, the PM's rule of 3:22:54 PM 11-28). False otherwise.
	pendingAsIf bool
}

// evaluate is Evaluate, which also fills c, and joins the gates sp declares
// under key, the install key (declaredGates), and the inferred gate inf
// (inferredGate; nil for none, as every caller but the Stop's passes), to
// the learned rows after the index has set theirs required or not: a
// declared row's Required is its spec's (G2), and the inferred row's true.
// A pending inf (InferredGate.Pending, card PYGATE1) joins the rows, as the
// inferred row, only where its row built alone does (pendingJoins, card
// HANDOVER1); c's pendingPassed says whether a run it binds passed in its own
// words (ownGreen, F-614-3 (b)), which alone writes the passed file, and c's
// pendingCheck names it where it never ran (row 7).
//
// root is the project the caller read sp and inf from, the Stop's and the
// post's cwd key (card PROJECT-RESOLVE1): the snapshot's ProjectRoot, and
// so where every declared and inferred gate is placed. A declaration's
// Project is the repository that one call ran in, so the latest one's is
// not the turn's: a last `git -C b status` would move a's gates to b. ""
// takes the latest declaration's (projectRoot, VER47), which only a caller
// with no cwd, or Evaluate's learned rows alone, takes. A record that names
// no project at all (v4 withholds it) keeps "": the snapshot, its steer
// line and its checkpoint follow the record (A3, TestSTR43_).
func evaluate(run *store.Run, idx *ProjectIndex, sp *spec.Compiled, key []byte, inf *InferredGate, root string, pt Point, now time.Time, c *classified) Snapshot {
	if run == nil {
		run = &store.Run{}
	}
	at := pt.Seq
	if latest := projectRoot(run.Declarations, at); root == "" || latest == "" {
		root = latest
	}
	snap := Snapshot{
		VerifyVersion:   Version,
		RulesVersion:    RulesVersion,
		PracticeVersion: PracticeVersion,
		Point:           pt,
		ProjectRoot:     root,
		Spec:            specInfo(sp),
		Gates:           []GateState{},
		Claims:          []ClaimVerdict{},
		SpecVerdicts:    []RuleVerdict{},
		Integrity:       Integrity{Unresolved: []IntegrityEntry{}},
	}
	snap.Recording, snap.Notes = recording(run, at)
	if snap.Notes == nil {
		snap.Notes = []string{}
	}
	if snap.Recording != Complete {
		settle(&snap, run, c, nil, false)
		return snap
	}
	picked := pickExecutions(run)
	runs, writes, unnamed, rewritten, keys := classifyWith(run, picked)
	c.runs, c.writes, c.unnamed, c.rewritten = runs, writes, unnamed, rewritten
	pt.picked = picked
	snap.Gates = gateStates(runs, writes, unnamed, keys, at, &pt)
	nowMS := now.UnixMilli()
	learned := indexLearned(idx, nowMS)
	c.learned = learned
	// A row its own family does not require is required where one of its
	// aliases is (aliasesOf): the family the index learned before
	// shape.VerdictFlagsRulesVersion under the runner as written. Read once,
	// and only where such a row is.
	var (
		aliases   map[string][]string
		aliasRead bool
	)
	for i := range snap.Gates {
		g := &snap.Gates[i]
		g.Required = !learned || g.otherRoot(snap.ProjectRoot) || idx.Required(g.Family, nowMS)
		if g.Required {
			continue
		}
		if !aliasRead {
			aliases, aliasRead = aliasesOf(run, runs, at), true
		}
		for _, a := range aliases[g.Family] {
			if idx.Required(a, nowMS) {
				g.Required = true
				break
			}
		}
	}
	dgs := declaredGates(sp, key, snap.ProjectRoot)
	var pending []declaredGate
	pendingName := ""
	if g, name, ok := inferredGate(inf, key, snap.ProjectRoot); ok {
		if inf.Pending {
			g.pending = true
			pending, pendingName = append(pending, g), name
		} else {
			dgs = append(dgs, g)
			c.inferred = name
			c.inferredDeclared = inf.Declared
		}
	}
	if len(dgs) > 0 || len(pending) > 0 {
		cands := lineRuns(run, picked)
		if len(pending) > 0 {
			row, ok := pendingRow(pending, cands, writes, unnamed, snap.ProjectRoot, at, &pt)
			c.pendingPassed = ok && row.OwnPass()
			if ok && pendingJoins(row) {
				// The row the next Stop builds, once the passed file
				// clears the gate, over the same record (card HANDOVER1).
				// A replay of a Stop that judged no inferred gate
				// (InferredGate.Replayed) joins none: that Stop's row
				// would have joined, so it had no such gate.
				if !inf.Replayed {
					dgs = append(dgs, pending...)
					c.inferred = pendingName
					c.inferredDeclared = inf.Declared
				}
			} else if ok && !row.ran && row.LastRun == nil {
				// Never run at the point: the no-gate row names the
				// command, required after a pass (card HANDOVER1, row 7).
				c.pendingCheck = pendingName
			} else if ok {
				// A row that would state a requirement before any pass:
				// the Stop prints it as the required gate's line, marked
				// required after a pass (pendingView, card HANDOVER1).
				c.pendingAsIf = true
			}
		}
		if len(dgs) > 0 {
			snap.Gates = withDeclared(snap.Gates, dgs, cands, runs, writes, unnamed, snap.ProjectRoot, at, &pt)
		}
	}
	if !learned {
		retractPrior(&snap)
	}
	c.gates = dgs
	snap.Integrity = integrity(run, picked, writes, 0, at, pt.StoreRoot)
	narrow(&snap, run, writes, unnamed, at)
	snap.SpecVerdicts = ruleVerdicts(sp, run, picked, c, &snap, sp != nil && wroteIn(writes, at))
	settle(&snap, run, c, nil, false)
	return snap
}

// retractPrior takes D38's fail-closed prior back from each learned row where
// something owed stands at its root (T45). Ruling 17 reads: "owed is
// declared, inferred or established and nothing else; other evidence counts
// when it failed with no write after it, or where nothing owed stands in its
// repository". On a store that has learned nothing no family is established,
// so what is owed is the declared and the inferred rows, which join only
// after the learned rows are set (evaluate, withDeclared): this runs after
// them, over the snapshot's rows, and only on such a store (!learned).
//
// A row holds the prior alone when it is learned, required, and not another
// project's (otherRoot reads the index of the start repository, never of
// theirs). Owed is the roots of the required rows that do not hold the prior
// alone, read before any row is retracted, so no row's retraction moves
// another's and the prior rows never feed it: there is no cycle. A row whose
// root has no owed row stands as before, required, so a lone pass, a fail
// beside a pass and a stale pass beside a pass read as they did and the flag
// and the line follow Required alone. A row at a root where something owed
// stands is evidence (role): counted where it failed or no write follows it,
// silent otherwise, so the first pass of a check nobody owes no longer takes
// the turn's row from the gate that is owed (row T45).
func retractPrior(snap *Snapshot) {
	prior := func(g *GateState) bool {
		return g.Required && g.Source == sourceLearned && !g.otherRoot(snap.ProjectRoot)
	}
	var owed []string
	for i := range snap.Gates {
		if g := &snap.Gates[i]; g.Required && !prior(g) {
			owed = append(owed, g.root)
		}
	}
	if owed == nil {
		return
	}
	for i := range snap.Gates {
		if g := &snap.Gates[i]; prior(g) && owedAt(owed, g.root) {
			g.Required = false
		}
	}
}

// pendingRow is the pending inferred gate's row at or before at as
// withDeclared builds it alone, with no learned row beside it to absorb
// (card PYGATE1), and whether one was built. It binds as the gate will once
// required (matches, readBy, the same green), so a pass it holds is one that
// gate would count. It is also the row the gate gets where it joins
// (pendingJoins): withDeclared builds each declared gate's row from that
// gate, the candidates and the writes alone, and the learned rows meet it
// only in absorption, which drops learned rows and never edits a declared
// one.
func pendingRow(pending []declaredGate, cands []lineRun, writes []write, unnamed []int64, root string, at int64, pt *Point) (GateState, bool) {
	s := withDeclared(nil, pending, cands, nil, writes, unnamed, root, at, pt)
	if len(s) != 1 {
		return GateState{}, false
	}
	return s[0], true
}

// pendingJoins reports whether the pending inferred gate's row s, built
// alone (pendingRow), joins the point's rows (card HANDOVER1). It joins with
// a pass at or before the point, so the Stop that writes the passed file
// reads the gate it writes that file for (LastGreen, FirstPass); and with a
// run the gate bound (ran) whose row states that run, pass or fail: red,
// masked, backgrounded or unknown. A row absent or stale with no pass stays
// out, since its line would say the command was not run after the last
// edit, a requirement before any pass, where the brief said "required after
// a pass" (the PM's rule): an empty run, or a masked run with an edit after
// it, gives such a row. A wrapper call the gate did not bind (unread) is no
// run of it, so a row unknown from that call alone stays out too.
func pendingJoins(s GateState) bool {
	if s.LastGreen != nil {
		return true
	}
	switch s.State {
	case Red, MaskedInconclusive, Backgrounded, Unknown:
		return s.ran
	}
	return false
}

// otherRoot reports whether g's root is set and is not root, the snapshot's
// project (P2, ruling 190 item 2): such a row reads the fail-closed prior,
// required, whatever the index holds. The index is the start repository's,
// and a family is a runner and a location digest that names no repository,
// so the start repository's history says nothing of another's gate: read
// from it, a sibling's pass was advisory where it was learned at home and
// verified where it was not (T14). A row with no root keeps the index's
// reading. Its limit is step 2's: another repository's own history,
// specification and inferred command are not read.
func (g *GateState) otherRoot(root string) bool {
	return g.root != "" && g.root != root
}

// indexLearned reports whether idx requires any family at nowMS (D38). An
// index that requires none has learned nothing yet, and Evaluate reads it as
// no index, every gate required: the fail-closed prior holds until a family
// is established. The test is over the index, not the snapshot's gates: a
// learned project whose established gates did not run this turn keeps its
// gates advisory. A project whose families have all aged out returns to the
// prior. Cost: one Required per entry, O(E log E), E capped by MaxIndexBytes.
func indexLearned(idx *ProjectIndex, nowMS int64) bool {
	if idx == nil {
		return false
	}
	for _, e := range idx.Entries {
		if idx.Required(e.Family, nowMS) {
			return true
		}
	}
	return false
}

// specInfo is the spec's identity as a snapshot carries it, nil with no spec.
// The golden names one path: the repository spec's, which is the last source
// in precedence order (managed first), or the only one. Errors is the
// Compiled's, a copy, never null.
func specInfo(sp *spec.Compiled) *SpecInfo {
	if sp == nil {
		return nil
	}
	info := &SpecInfo{Digest: sp.Digest, Trust: sp.Trust, Errors: append([]string{}, sp.Errors...)}
	if n := len(sp.Sources); n > 0 {
		info.Path = sp.Sources[n-1].Path
	}
	return info
}

// ProjectRoot is the Snapshot's ProjectRoot for run at seq at, read before
// any evaluation: what a replay discovers the spec from (card LEDGER-WIRE1).
func ProjectRoot(run *store.Run, at int64) string {
	if run == nil {
		return ""
	}
	return projectRoot(run.Declarations, at)
}

// projectRoot is where the turn ran: the Project of the declaration with the
// largest Seq at or before at that names one, else "". One pass, and no slice
// order, since Evaluate does not sort.
func projectRoot(decls []store.Declaration, at int64) string {
	var root *string
	var seq int64
	for _, d := range decls {
		if d.Seq <= at && d.Project != nil && (root == nil || d.Seq > seq) {
			root, seq = d.Project, d.Seq
		}
	}
	if root == nil {
		return ""
	}
	return *root
}

// recordFindings is the snapshot's record findings: its unresolved integrity
// checks and its binding rules' violations, the k of the findings row and
// the count recordGreen takes.
func recordFindings(snap *Snapshot) int {
	return len(snap.Integrity.Unresolved) + bindingViolations(snap.SpecVerdicts)
}

// recordGreenOf is recordGreen over the snapshot's gates and its record
// findings: the one reading settle takes for evaluate and for the replay's
// pinned Required, so the live Stop and the ledger count the same thing
// (#173 F4, card SPEC-RULES-STOP1). Step 1 repairs what it reads (the pm's
// 4:29 PM 12-02 item 6): it is false where the written field is open, a
// counted write no counting row covers (written.open), and where a row role
// counts is not green, a failed row that is not required among them (the
// director's 7:33 PM 12-02 item 1; countingNotGreen). A row that owes
// nothing where no call of the turn ran, or beside a write of the turn
// (quietOff over projects, the turn's, and wrote; nil leaves none out) is
// read by neither half (ruling 190 item 4; row T89, ruling 201 item 4).
func recordGreenOf(snap *Snapshot, projects []string, wrote bool) (bool, *int64) {
	if snap.written.open() || countingNotGreen(snap.Gates, projects, wrote) {
		return false, nil
	}
	gates := snap.Gates
	quiet := func(g GateState) bool { return quietOff(&g, projects, wrote) }
	if slices.ContainsFunc(gates, quiet) {
		gates = slices.DeleteFunc(slices.Clone(gates), quiet)
	}
	return recordGreen(gates, recordFindings(snap))
}

// recordGreen is whether the record backs a "done" at the point (D36): no
// integrity check unresolved and no binding rule violated (unresolved is
// their count; archive 20.2.4's record-green point needs the integrity
// component at 1, PF-IV3, and no spec violation, PF-PG8), at least
// one required gate, and every required gate Green; and then the latest
// LastGreen among them, else nil. A gate that is not required is reported
// with its state and never blocks; nor does one not the Stop's turn's
// (offTurn, card F2), which only TurnSummary's read meets. Green with no
// LastGreen is a gate gateStates never builds, and it fails closed, as
// TurnSummary reads it. A green gate with an unnamed write after its green
// run that the check by file state did not clear (UnnamedAfterGreen) backs no
// point, as a claim read against it reads unknown and never green.
func recordGreen(gates []GateState, unresolved int) (bool, *int64) {
	green, at := allGreen(gates, unresolved)
	if !green || unnamedHolds(gates) {
		return false, nil
	}
	return true, at
}

// unnamedHolds is whether a gate the point reads (required, and the Stop's
// turn's) is green with an unnamed write after its green run that nothing
// cleared (UnnamedAfterGreen).
func unnamedHolds(gates []GateState) bool {
	return slices.ContainsFunc(gates, pointHeld)
}

// pointHeld is whether g is a gate the point reads (required, and the Stop's
// turn's) that is green with an unnamed write after its green run that
// nothing cleared (UnnamedAfterGreen): the one predicate unnamedHolds and
// earlierSeq read.
func pointHeld(g GateState) bool {
	return g.Required && !g.offTurn && g.UnnamedAfterGreen()
}

// earlierSeq is the latest unnamed write a gate that holds the point counted
// (pointHeld, GateState.unknownLast), by the seq of its order; 0 for none.
// EvaluateStop maps it to its call (earlierCall) for the turn's row.
func earlierSeq(gates []GateState) int64 {
	var seq int64
	for _, g := range gates {
		if pointHeld(g) {
			seq = max(seq, g.unknownLast)
		}
	}
	return seq
}

// turnRowHeld is whether every gate the point reads is green and only an
// unnamed write after a green run (unnamedHolds) holds the point back.
// allGreen is recordGreen or turnRowHeld, never both. Only TurnSummary reads
// it, and it is never stored: where the turn wrote and no call of the turn
// made that write (an earlier turn's, G11), the turn's row is the
// unnamed-write row and names the write's call (Summary.EarlierWrite),
// where the point alone would leave "0 record finding(s) in this turn" and
// the reading before the hold "verified"; a turn that edited nothing
// keeps "no edits" (G11c).
func turnRowHeld(gates []GateState, unresolved int) bool {
	green, _ := allGreen(gates, unresolved)
	return green && unnamedHolds(gates)
}

// allGreen is recordGreen's reading before unnamedHolds: no record finding,
// at least one gate the point reads, each Green with a LastGreen, and the
// latest LastGreen among them, else nil.
func allGreen(gates []GateState, unresolved int) (bool, *int64) {
	if unresolved > 0 {
		return false, nil
	}
	var at int64
	n := 0
	for _, g := range gates {
		// A gate not the Stop's turn's (offTurn, card F2) blocks no point. The
		// skip is kept on the owner's word of 9:53 AM 12-11, though by read no
		// answer turns on it since bd15c58b: the stored flag is read in settle,
		// before markTurn sets offTurn at Stop, so it meets no off-turn row;
		// and TurnSummary reads over LineGates, where an off-turn row stands
		// only if it is Red or not run since a named edit (NotRunSinceEdit), so
		// the worst-state case or the unknown case fixes the row ahead of the
		// two cases that read this answer (turnRowHeld, green). A reader that
		// runs after markTurn over every gate needs the skip.
		if !g.Required || g.offTurn {
			continue
		}
		if g.State != Green || g.LastGreen == nil {
			return false, nil
		}
		if n == 0 || g.LastGreen.Seq > at {
			at = g.LastGreen.Seq
		}
		n++
	}
	if n == 0 {
		return false, nil
	}
	return true, &at
}

// TurnCounts is what the Stop hook counted for the turn (2.2.11).
// PathsWritten is the distinct files its counted writes name, each read in
// its call's project (fileKey).
// UnnamedWriteSeq is the turn's last call that may have written files the
// record cannot name (a Bash write with no known target, or an MCP call);
// zero means none: the seq of its order, which for a call's part past its
// runner is the call's execution (rule 9). UnnamedWriteCall is that call, by
// its declaration's seq, the number a line names; equal to UnnamedWriteSeq
// where no part is past a runner. PossibleWrites is the distinct calls of
// those whose project a gate of the count's roots covers (coversCallAny),
// an after-run part counted as its call: the writes the record cannot name
// that a done claim answers to (card STOP-PROJECT1 C2). LastPossibleCall
// is the latest of those calls, by its declaration's seq; zero means none.
// UnnamedWriteSeq stays every such call's, covered or not. RewrittenGateSeq is the turn's last gate
// run whose line a hook rewrote after its declaration, so that where it ran is not known and
// it credits no gate (classify's rewritten); zero means none. Nothing reads
// it yet: it counts how often a rewrite costs a gate its run. FirstSeq is the
// lowest seq in the turn's window, zero for none: a run before it is an earlier
// turn's. Sound one way only: a window need not be contiguous (a subagent's late
// call), so another prompt's run inside its span reads as this turn's (2.4r).
type TurnCounts struct {
	Writes           int
	PathsWritten     int
	GateRuns         int
	LastWriteSeq     int64
	UnnamedWriteSeq  int64
	UnnamedWriteCall int64
	PossibleWrites   int
	LastPossibleCall int64
	RewrittenGateSeq int64
	FirstSeq         int64
	// earlierCall is the call, by its declaration's seq, of the latest unnamed
	// write a gate that holds the point counted (earlierSeq, mapped by the
	// function of the same name in stop.go), 0 for none: EvaluateStop sets it
	// on the turn's counts and the done window's, and TurnSummary names it
	// where no call of the window made that write (turnRowHeld). Not a key.
	earlierCall int64
	// outside is the distinct files of the window's named writes that no
	// gate of the count's roots covers and that lie in a repository of the
	// session (placer), keyed as PathsWritten is (countIn): the files Writes
	// leaves out (STALE-COVER1). Read through FilesEdited only. Not a key.
	outside int
}

// FilesEdited is the distinct files the window's named writes name in a
// repository of the session, a gate covering them or not: PathsWritten and
// the placed files it leaves out. A write under no key, a scratch file in
// /tmp, is none (ruling 40; row T50). The line counts its files by it on
// every row, in every repository (ruling 199 item 4; S1's row since ruling
// 185 item 4).
func (t TurnCounts) FilesEdited() int { return t.PathsWritten + t.outside }

// Row is the end-of-turn value line's state row (2.2.11, first match wins).
type Row string

const (
	// RowNone is no line: the prompt had no write and no gate run.
	RowNone         Row = ""
	RowUnknown      Row = "unknown"
	RowRed          Row = "red"
	RowMasked       Row = "masked"
	RowBackgrounded Row = "backgrounded"
	RowRanOnly      Row = "ran_only"
	RowUnverified   Row = "unverified"
	RowNoGate       Row = "no_gate"
	RowUnnamedWrite Row = "unnamed_write"
	RowVerified     Row = "verified"
	RowFindings     Row = "findings"
)

// Rows is the table's order.
var Rows = []Row{
	RowUnknown, RowRed, RowMasked, RowBackgrounded, RowRanOnly,
	RowUnverified, RowNoGate, RowUnnamedWrite, RowVerified, RowFindings,
}

// SummaryMaxBytes bounds the value line (VER-65).
const SummaryMaxBytes = 16 << 10

// Summary is the end-of-turn value line: its row, and the sentence P-45
// renders for it (every output goes out through steer.Output.Marshal, TRU-10).
type Summary struct {
	Row      Row
	Sentence string
	// Findings is k, the record findings at the point (recordFindings). The
	// findings row's Sentence counts them, and every other row that prints
	// ends with the same clause when k > 0 (FindingsClause; card
	// SPEC-RULES-STOP1, D-f), so a recorded violation the turn's gates did
	// not reach still reads on the line.
	Findings int
	// Narrowed is the first turn gate's narrowed pair (item 7 R4) on a row
	// that reads every turn gate green, ran_only or findings; nil elsewhere.
	// The line states its two runs and the change in place of the row's
	// sentence, and counts beside it only the Others: Findings less the
	// entries the pair made at its green run.
	Narrowed *Narrowed
	Others   int
	// Unread is, on the unnamed-write row only, the folders the check by file
	// state could not read where that alone kept the row from clearing:
	// every turn gate's check read its files unchanged, and one or more
	// skipped a folder (the most any one skipped). 0 elsewhere.
	Unread int
	// HeldCall is, on the unnamed-write row that only a held bind fired
	// (GateState.heldBind), the green run's call by its declaration's seq,
	// which the row's last clause names in place of the turn's
	// UnnamedWriteCall: that call may have written files after its run. 0
	// elsewhere.
	HeldCall int64
	// earlier and earlierCall are, on the unnamed-write row that only a write
	// no call of the turn made fired (turnRowHeld, G11), true and that
	// write's call (TurnCounts.earlierCall), which the row's last clause
	// names; false and 0 elsewhere. Read through EarlierWrite; not keys.
	earlier     bool
	earlierCall int64
	// unchecked is, on the unverified row a written entry of the turn made
	// (TurnSummary, ruling 185 item 4), that entry's root: a repository the
	// turn wrote in where no check counts. "" elsewhere. Read through
	// Unchecked; not a key.
	unchecked string
	// alsoUnchecked is that root where a row of its own leads the line, the
	// red, masked, backgrounded, unknown or unverified row: the line names
	// the repository after its own words (row T91, rulings 199 item 4 and
	// 201 item 2). "" on the S1 row, which says only that, and elsewhere.
	// Read through AlsoUnchecked; not a key.
	alsoUnchecked string
}

// Unchecked is, on the unverified row a written entry of the turn made, the
// entry's root and true: the turn wrote there and no check counts there, so
// the line says no test or build is known for it (S1, ruling 185 item 4); ""
// and false on every other row.
func (s Summary) Unchecked() (root string, ok bool) {
	return s.unchecked, s.unchecked != ""
}

// AlsoUnchecked is, on a row that leads with a check of its own (red,
// masked, backgrounded, unknown, or unverified other than S1's), the root of
// a written entry of the turn and true: the turn also wrote in a repository
// where no check counts, which the line would otherwise not speak of, so it
// names it after its own words in S1's (the owner's items (dd) and (s); row
// T91, rulings 199 item 4 and 201 item 2); "" and false elsewhere.
func (s Summary) AlsoUnchecked() (root string, ok bool) {
	return s.alsoUnchecked, s.alsoUnchecked != ""
}

// carriesAlso reports whether row leads with a check of its own beside which
// the line also names a repository the turn wrote in with no check counting
// (AlsoUnchecked).
func carriesAlso(row Row) bool {
	switch row {
	case RowRed, RowMasked, RowBackgrounded, RowUnknown, RowUnverified:
		return true
	}
	return false
}

// uncheckedRoots places the root of the turn's written entry on the line: as
// the row's own subject where the row is S1's (wrote), as the clause beside a
// row that carries one (carriesAlso), else nowhere. An entry is made only by
// a write no counting row covers (writtenOf), so the clause never speaks of a
// write the row's own check covers.
func uncheckedRoots(root string, wrote bool, row Row) (unchecked, also string) {
	switch {
	case wrote:
		return root, ""
	case root != "" && carriesAlso(row):
		return "", root
	}
	return "", ""
}

const sentenceRecordingIncomplete = "recording incomplete for this turn; verification state unknown"

// sentenceAdvisoryOnly marks a row read from advisory gates alone (D38);
// P-45 renders it.
const sentenceAdvisoryOnly = "advisory only"

// findingsSentence is the findings row's count clause (2.2.11's row table:
// "<n> files edited; <gates> passed after the last edit; <k> record
// finding(s) in this turn"), the one part of the sentence only the snapshot
// decides; P-45 renders the rest before it, as it renders every row's. k is a
// count and never names a check or a marker (1.8 Gate B F1): the names are
// 2.2's PostToolUse facts.
func findingsSentence(k int) string {
	return strconv.Itoa(k) + " record finding(s) in this turn"
}

// rowFor is the row of a non-green dominant state (2.2.11): stale and absent
// share `unverified`.
func rowFor(s State) Row {
	switch s {
	case Red:
		return RowRed
	case MaskedInconclusive:
		return RowMasked
	case Backgrounded:
		return RowBackgrounded
	case Stale, Absent:
		return RowUnverified
	}
	return RowUnknown
}

// Advisory reports whether no gate in gates that is on the turn is required,
// so the learned gates are read as advisory (D38). A row off the turn (offTurn,
// card F2) is read by no turn gate and names no part of the line, so its
// Required does not decide the cap (ruling 190 item 2): read over every row, a
// required gate in a repository no call of the turn touched, which P2 makes of
// every row elsewhere, took the line from a turn of advisory gates (T84's
// mirror). offTurn is set at Stop only, so every other reader reads every row.
func Advisory(gates []GateState) bool {
	return !slices.ContainsFunc(gates, func(g GateState) bool { return g.Required && !g.offTurn })
}

// TurnGate reports whether g is a turn gate as TurnSummary reads one: a
// required gate, or, when the gates are advisory, a learned one; and at
// Stop, one a call of the turn ran in the project of (offTurn, card F2), so
// a gate masked in another worktree hours before names no row here. The
// value line names its gates by the same rule.
func TurnGate(g GateState, advisory bool) bool {
	return !g.offTurn && (g.Required || advisory && g.Source == sourceLearned)
}

// readsAdvisory reports whether lines hold a gate the cap reads as advisory:
// on the turn, learned and not required, which TurnGate admits only where
// Advisory holds. With none, no gate the line names is advisory and the row
// carries no "advisory only": a turn whose rows all stand off it reads
// Advisory true over no row (ruling 190 item 2), and S1's no-check words, or
// an earlier turn's red, would print the cap of a green they do not name.
func readsAdvisory(lines []GateState) bool {
	return slices.ContainsFunc(lines, func(g GateState) bool {
		return !g.offTurn && !g.Required && g.Source == sourceLearned
	})
}

// LineRows reports, for each gate of gates in order, whether the end line
// reads it (ruling 185 item 2, on my send-42's predicate): a turn gate
// (TurnGate); a row role counts (gateRole) that is not green and that a call
// of the turn ran in the project of (on the turn, card F2); a counted red
// row wherever it stands (ruling 183 (b)); and a counted row off the turn
// that has not run since a named edit at its root (NotRunSinceEdit, S5: case D of
// ruling 185 item 3, which then leads the line). TurnSummary reads its row
// and its record-green point over these rows, and recap's turnGates names
// the same ones, so no lead picker reads another set. The stored flag reads
// every row (recordGreenOf); the two differ only where the flag is false for
// an earlier turn's cause that is neither a red nor an edit not run since,
// in a repository the turn did not write in: a masked, backgrounded or
// unknown run (case C) or a written entry with no row (case F)
// (TestS1_TheFlagAndTheLineGiveOneAnswer). O(G x R).
func LineRows(gates []GateState) []bool {
	advisory := Advisory(gates)
	owed := owedRoots(gates)
	rows := make([]bool, len(gates))
	for i := range gates {
		g := &gates[i]
		switch {
		case TurnGate(*g, advisory):
			rows[i] = true
		case g.State == Green || !gateRole(g, owed).counts():
		default:
			rows[i] = !g.offTurn || g.State == Red || g.NotRunSinceEdit()
		}
	}
	return rows
}

// NotRunSinceEdit reports whether g has not run since a named edit the record
// counts at its root (S5): stale or absent (never_run_after_write) with a
// counted write after its last run (LastWrite), the edit S5's clause names.
// Not a masked, backgrounded or unknown run (case C), whose words are about
// the run and not the edit; not a row stale only because files it lists moved
// with no named write (tree_changed, a bind), whose words are about the move;
// and not a row that never ran with no write (empty_run), which owes nothing.
// LineRows and recap's S5 clause read this one predicate.
func (g *GateState) NotRunSinceEdit() bool {
	return g.LastWrite != nil && (g.State == Stale || g.State == Absent && g.Reason == NeverRunAfterWrite)
}

// LineGates is the gates LineRows marks, copies, in the snapshot's order.
func LineGates(gates []GateState) []GateState {
	rows := LineRows(gates)
	var line []GateState
	for i := range gates {
		if rows[i] {
			line = append(line, gates[i])
		}
	}
	return line
}

// Advisory reports whether the row was read from advisory gates alone, which
// its rendered sentence says (D38).
func (s Summary) Advisory() bool { return s.Sentence == sentenceAdvisoryOnly }

// FindingsClause is the count clause a row other than findings ends with when
// the record holds k > 0 findings (D-f): a trusted protect_path write in a
// project with no gate, or a forbidden call beside a red gate, is counted on
// the line its row prints. The findings row's Sentence is that clause
// already. TurnSummary returns the row with no line before it counts k, and
// verified never carries one: record-green needs k = 0.
func (s Summary) FindingsClause() string {
	if s.Findings == 0 || s.Row == RowFindings {
		return ""
	}
	return findingsSentence(s.Findings)
}

// TurnSummary picks the value line's row from the turn gates by the one Order
// (VER-65; VER 11 (a)). P-07 builds the row choice over the snapshot's
// required gates; P-45 adds the families run in the prompt, which need the
// prompt's runs, and renders the sentences.
//
// A gate state outside the vocabulary is a defect in the evaluator. It never
// reads as a pass, and it never hides a red: the valid states decide the row
// as usual, and the defect shows as unknown only when no valid non-green
// state outranks it.
//
// With no required gate, the learned gates are advisory, and the row reads
// them with one cap (D38): a non-green keeps its row, so an advisory red is
// never hidden, but a green is unverified, or ran_only with no write, never
// verified, since no established gate ran; and the row says so in its
// sentence. A gate that is neither required nor learned is not a turn gate.
//
// The findings row is every turn gate green without the record-green point:
// an unresolved integrity check or a binding rule's violation, so its
// sentence counts them, k = len(Integrity.Unresolved) plus the violations of
// trusted and managed rules (findingsSentence, bindingViolations). While the
// window is the run (D40), k counts the session's, not only this turn's,
// until 1.8w. Every row that prints carries k as Findings, and a row other
// than findings ends with its clause when k > 0 (FindingsClause, D-f).
//
// The unnamed-write row is read too where a turn gate's bind is held
// (GateState.heldBind) though no unnamed write fired it: the green run's own
// call may have written files after the run, so that call is the one the row
// names (Summary.HeldCall). It is read as well where the turn wrote and only
// an unnamed write no call of the turn made holds the point (turnRowHeld,
// G11): that write's call is the one the row names (Summary.EarlierWrite).
func TurnSummary(snap Snapshot, turn TurnCounts) Summary {
	// A turn whose only writes are in a repository no gate covers counts no
	// write (STALE-COVER1), but its written entry is S1's row, never no line
	// (ruling 185 item 4; ruling 42).
	if turn.Writes == 0 && turn.GateRuns == 0 && snap.written.onTurn(turn.FirstSeq) == "" {
		return Summary{Row: RowNone}
	}
	k := recordFindings(&snap)
	if snap.Recording != Complete {
		return Summary{Row: RowUnknown, Sentence: sentenceRecordingIncomplete, Findings: k}
	}
	advisory := Advisory(snap.Gates)
	var states []State
	defect := false
	// The unnamed-write rule reads "after a turn gate's last green run": with
	// several gates, the earliest last green is the one a later unnamed write
	// can invalidate, and a gate with no green run counts as seq 0.
	earliestGreen := int64(-1)
	// cleared: the check by file state read every turn gate's listed files
	// as its green last run left them (item 10), so an unnamed write after
	// those runs moved none of them and the unnamed-write row does not fire
	// (rule 8). Only what has no name is cleared (ruling 3a).
	cleared := true
	// held: every turn gate cleared, or would have but for a folder the
	// check could not read (skipHeld); unread is the most such folders.
	held, unread := true, 0
	// heldAt: the latest green last run among the turn gates whose bind is
	// held (heldBind), by its declaration's seq; 0 for none.
	var heldAt int64
	lines := LineGates(snap.Gates)
	for _, g := range lines {
		if g.heldBind() && g.LastGreen != nil {
			heldAt = max(heldAt, g.LastGreen.Seq)
		}
		cleared = cleared && g.stateClears
		held = held && (g.stateClears || g.skipHeld)
		if g.skipHeld {
			unread = max(unread, g.TreeSkipped)
		}
		if Rank(g.State) < 0 {
			defect = true
			continue
		}
		// Green with no LastGreen is a snapshot Evaluate never builds: a
		// green run that never happened. Reading it as a pass is the
		// defect, not the fix (VER 11).
		if g.State == Green && g.LastGreen == nil {
			defect = true
			continue
		}
		states = append(states, g.State)
		var green int64
		if g.LastGreen != nil {
			green = g.LastGreen.Seq
		}
		if earliestGreen < 0 || green < earliestGreen {
			earliestGreen = green
		}
	}
	worst, ok := Worst(states)
	// The record-green point the row reads is recordGreen over the line's
	// rows (ruling 185 item 2), and false where a written entry's root is one
	// the turn wrote in (unchecked: S1's row) or where the field cannot say
	// so (unsure): the flag's reading, less an earlier turn's cause that is
	// not a red, in a repository the turn did not write in (card F2, rows T51
	// and T52). It no longer turns on whether some unrelated row is off the
	// turn (ledger B2058, case E).
	green, _ := recordGreen(lines, k)
	unchecked := snap.written.onTurn(turn.FirstSeq)
	green = green && unchecked == "" && !snap.written.unsure()
	unnamed := turn.UnnamedWriteSeq > earliestGreen && !cleared
	var row Row
	earlier, wroteUnchecked := false, false
	switch {
	case !ok && !defect && turn.Writes == 0 && unchecked == "":
		return Summary{Row: RowNone}
	case !ok && !defect && turn.Writes > 0:
		return Summary{Row: RowNoGate, Findings: k}
	case ok && worst != Green:
		row = rowFor(worst)
	case defect:
		row = RowUnknown
	case turn.Writes == 0 && (unnamed || heldAt > 0):
		// No named edit, but a call after the green runs may have written
		// files the record cannot name: "no edits" would be the false line.
		row = RowUnnamedWrite
	case turn.Writes == 0 && unchecked != "":
		// The turn's named writes are all in a repository no gate covers,
		// so Writes counts none (STALE-COVER1): S1's row, never "no edits"
		// nor no line (ruling 185 item 4; ruling 42).
		row, wroteUnchecked = RowUnverified, true
	case turn.Writes == 0:
		row = RowRanOnly
	case advisory:
		row = RowUnverified // the cap: an advisory green never verifies
	case unnamed || heldAt > 0:
		row = RowUnnamedWrite
	case turnRowHeld(lines, k):
		// Only an unnamed write no call of the turn made holds the point (G11):
		// the row names that write's call.
		row, earlier = RowUnnamedWrite, true
	case unchecked != "":
		// The turn wrote in a repository where no check counts (a written
		// entry of the turn): the line says no test or build is known there
		// (S1, ruling 185 item 4), never "0 record finding(s)" beside a false
		// flag.
		row, wroteUnchecked = RowUnverified, true
	case green:
		row = RowVerified
	default:
		row = RowFindings
	}
	s := Summary{Row: row, Findings: k}
	s.unchecked, s.alsoUnchecked = uncheckedRoots(unchecked, wroteUnchecked, row)
	if earlier {
		s.earlier, s.earlierCall = true, turn.earlierCall
	}
	if row == RowUnnamedWrite && held && unnamed {
		s.Unread = unread
	}
	if row == RowUnnamedWrite && !unnamed {
		s.HeldCall = heldAt
	}
	switch {
	case advisory && row != RowRed && readsAdvisory(lines):
		// The phrase is the cap's word: it says why an advisory green does
		// not verify. Beside a failed run it would read as "this failure does
		// not count", so a red row never carries it (ruling 189 item 3).
		s.Sentence = sentenceAdvisoryOnly
	case row == RowFindings:
		s.Sentence = findingsSentence(k)
	}
	if row == RowFindings || row == RowRanOnly {
		s.Narrowed, s.Others = narrowedOf(&snap, advisory, k)
	}
	return s
}

// EarlierWrite is, on the unnamed-write row that only a write no call of the
// turn made fired (turnRowHeld, G11), that write's call by its
// declaration's seq, 0 where none was set, and true; 0 and false on every
// other row.
func (s Summary) EarlierWrite() (call int64, ok bool) {
	return s.earlierCall, s.earlier
}

// OthersClause is the count clause beside a narrowed pair's sentence: the
// record findings its pair did not make, "" with none.
func (s Summary) OthersClause() string {
	if s.Others == 0 {
		return ""
	}
	return strconv.Itoa(s.Others) + " more record finding(s) in this turn"
}
