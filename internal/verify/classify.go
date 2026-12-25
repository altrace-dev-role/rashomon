package verify

import (
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/gateout"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// The kinds of a gate run: the runner lists' two words, and custom where
// nothing in the record says which list the runner is on.
const (
	kindTest   = shape.RunnerTest
	kindBuild  = shape.RunnerBuild
	kindCustom = "custom"
)

// gateRun is one call that ran a gate, as the state table reads it.
type gateRun struct {
	Seq int64 // the declaration's
	// ExecSeq is the picked execution's Seq, where the run's outcome enters
	// the record; nil when the execution was spilled and carries none.
	ExecSeq   *int64
	ToolUseID string
	AgentID   *string
	// Runner is the runner digest of the line as it ran, nil where the line
	// names no one runner; Location is the declaration's CWDDigest verbatim,
	// "" where it is not known or the line was rewritten. Never VerbClass:
	// a sequenced test run is class package and the same runner.
	Runner       *string
	Location     string
	Kind         string // test | build | custom
	Program      string
	Outcome      string // the execution's outcome
	ExitCode     *int
	Masked       *string
	Output       *store.GateOutput
	Backgrounded bool
	// FromOutput: the run's outcome is the output's, not the exit status's
	// (outputOutcome): a masked line whose masking stage keeps the summary,
	// whose gate_output says pass, fail or empty. Beside KindRecorded, in the
	// same word of padding.
	FromOutput bool
	// Wrapped: a declared gate bound the run by its output's parser, not by
	// its line (wrapped, WRAPPER-RUN1): its outcome is the output's, and the
	// call's exit status never makes it red. Set only on the gate's copy of
	// the run; one byte in the same padding.
	Wrapped bool
	// KindRecorded: Kind is the record's runner_kind, not inferred. Beside
	// Backgrounded, so the two bools share one word of padding.
	KindRecorded bool
	// FromPrinted: the run's outcome is the exit status its line printed for
	// it (readsPrinted, STATUS-PROBE), in the same word of padding.
	FromPrinted bool
	// RunnerID and MaskedByBits carry the execution's runner_name and
	// masked_by (call schema 8) as their place in the binary's lists
	// (shape.RunnerNameID, shape.MaskedByID), 0 where the record has none:
	// the runner's words in its row of the lists, and the stage of the pipe
	// that hid its status. One byte each, in the padding the four flags
	// leave, so a run of any kind costs no byte more than before schema 8
	// (D209, D173d); the words are read back where they are named
	// (shape.RunnerNameOf, shape.MaskedByOf). MaskedByBits also carries
	// whether the line's exit is the runner's own (maskedBits).
	RunnerID     uint8
	MaskedByBits maskedBits
	// ProjectID is the project the run's declaration names, as its place
	// in the run's projectKeys plus one, 0 for none known (card
	// STALE-COVER1): a learned family's root, the files it covers; read
	// through project(). Its high bit, wordsWrittenBit, says the run's runner
	// digest keeps every word as the line was written, the verdict flags
	// among them (asRan's written); read through wordsWritten(). A
	// byte in the padding the flags leave, as RunnerID and MaskedByBits are,
	// so the run costs no byte more (TestMO1_TheRunStructsDidNotGrow).
	ProjectID uint8
}

// wordsWrittenBit is ProjectID's high bit, above every project id
// (maxProjectKeys): the run's runner digest keeps every word of its runner
// as the line was written, as asRan reads it from the record the digest came
// from: an execution before shape.VerdictFlagsRulesVersion, or a declaration
// at any version. A gate's words are compared with it as written
// (declaredGate.wordsOf).
const wordsWrittenBit uint8 = 1 << 7

// project is the run's ProjectID without wordsWrittenBit: its project's place
// in the run's projectKeys plus one, 0 for none known.
func (g *gateRun) project() uint8 { return g.ProjectID &^ wordsWrittenBit }

// wordsWritten reports a run whose runner digest keeps every word as the
// line was written (wordsWrittenBit).
func (g *gateRun) wordsWritten() bool { return g.ProjectID&wordsWrittenBit != 0 }

// maskedBits is one byte: the execution's masked_by as its place in the
// binary's list (shape.MaskedByID) in the low four bits, in the high bit
// whether the line's exit is the runner's own (exitIsRunners), in the bit
// below it whether the record does not show where the line's runner would
// start (startHidden), in the bit below that whether something other
// than the program ended the run (stopped), and in the bit below that whether
// the run failed by an exit that is not its runner's own for a run that ran no
// test (emptyDenied). A struct and not a named uint8, so no
// conversion compiles on it: a reader reaches the stage only through
// stage(), never the byte with the bits in it.
type maskedBits struct{ b uint8 }

// runnersExitBit is maskedBits' high bit, above every stage id.
const runnersExitBit uint8 = 1 << 7

// startHiddenBit is the bit below runnersExitBit, also above every stage id
// (rulings 129, 130 and 133).
const startHiddenBit uint8 = 1 << 6

// stoppedBit is the bit below startHiddenBit, also above every stage id
// (rows T83 and T86, rulings 137 and 140).
const stoppedBit uint8 = 1 << 5

// emptyDeniedBit is the bit below stoppedBit, also above every stage id: the
// stage id has nine words and needs four bits, and the build stops below if it
// ever needs five. It says the run's output reads empty_run and its exit failed
// by a status its runner does not give for a run that ran no test, so
// emptyRun does not read the run as one that ran nothing (exitDeniesEmpty,
// shape.NoTestExitRulesVersion). A bit and not a field, since gateRun is held
// at its size (TestMO1_TheRunStructsDidNotGrow).
const emptyDeniedBit uint8 = 1 << 4

// The build stops here if a stage id could reach any bit: the constant
// is negative, and a negative constant does not convert to uint.
const _ = uint(int(runnersExitBit) - 1 - shape.MaskedByIDMax)
const _ = uint(int(startHiddenBit) - 1 - shape.MaskedByIDMax)
const _ = uint(int(stoppedBit) - 1 - shape.MaskedByIDMax)
const _ = uint(int(emptyDeniedBit) - 1 - shape.MaskedByIDMax)

// stage is the run's masked_by id, 0 where the record has none.
func (m maskedBits) stage() uint8 {
	return m.b &^ (runnersExitBit | startHiddenBit | stoppedBit | emptyDeniedBit)
}

// stopped: the harness, a person, a timeout wrapper or a signal ended the
// run, not its program on its own (stopsRun), so resultOf reads a failure on
// it as not known unless the runner's own words say it failed.
func (m maskedBits) stopped() bool { return m.b&stoppedBit != 0 }

// runnersExit: the line's exit is its runner's own (exitIsRunners), so
// resultOf never questions a failed exit on it.
func (m maskedBits) runnersExit() bool { return m.b&runnersExitBit != 0 }

// startHidden: the run's declaration does not show where its runner would
// start (startHides), so resultOf reads a failed exit on it as not known
// unless the runner's own words say it failed.
func (m maskedBits) startHidden() bool { return m.b&startHiddenBit != 0 }

// emptyDenied: the run's output says no test ran and its exit failed by a
// status other than the runner's own for such a run (exitDeniesEmpty), so
// emptyRun does not read it as an empty run and the run is a failure.
func (m maskedBits) emptyDenied() bool { return m.b&emptyDeniedBit != 0 }

// exitIsRunners reports that the call d declared and e ran failed by its
// runner's own exit, so resultOf never questions it (ruling 104, the
// bare-runner card; rulings 123 to 126). Only a failed call on a line of
// class test (shape.runsTests: the runner is the whole line, behind only
// leading cd or pushd steps and a timeout or time prefix, so nothing runs
// after it) that ran as it was declared: a line another hook rewrote ran
// words the record does not hold (classify's rewritten list). Never at exit
// 126 or 127, the shell's own for a program it could not run or find: the
// runner never started. Then any one of:
//   - the output holds the runner's own passing summary: the runner started,
//     so every cd before it succeeded, and its exit is the line's;
//   - the declaration carries start_shown (call schema 12; rulings 129 and
//     130): the hook saw no cd or pushd step before the runner, or entered
//     each step's directory just before the line ran, so no step owns the
//     exit; the call must have one, since a call that ended with no exit
//     status is not the runner's word (row T83, ruling 137 item 3), and a
//     record before 12 has no such key, so the read needs no floor;
//   - the exit is not one a failed cd or pushd gives (1 in bash and zsh, 2
//     in dash), on a declaration at call schema 9 or later whose cd steps
//     were read (location_unread absent: the unguarded `cd DIR;`, whose
//     exit says nothing of the cd, sets it, and a record before 9 cannot
//     say).
//
// A runner that stopped before its summary at exit 1 or 2 reads not known,
// bare or behind a cd, where the declaration has no start_shown: before call
// schema 12 the record does not keep whether a cd came before it (ruling
// 124's stated limit for go's exit 1, lifted from 12 by rulings 128 and
// 129), and from 12 the hook did not see where the runner would start.
//
// outcome and exit are the run's as it is judged: the post's, or for a run
// moved to the background, its end's (endedBy), never the launch record's,
// which holds the launch's outcome and no exit code. A bare runner whose
// background end failed at exit 1 keeps its red as it does in the
// foreground, as 1.0 read it (ruling 104; TestBGO1a).
func exitIsRunners(d *store.Declaration, e *store.Execution, outcome string, exit *int) bool {
	if d.Shape.VerbClass != shape.VerbTest || outcome != store.ExecFailed ||
		e.ExecutedDigest != "" && e.ExecutedDigest != d.Shape.Digest {
		return false
	}
	if exit != nil && (*exit == 126 || *exit == 127) {
		return false
	}
	if e.GateOutput != nil && e.GateOutput.Kind == outSummaryPass {
		return true
	}
	// The hook never writes start_shown beside location_unread (startShown
	// is false on an unread fold); a record that holds both contradicts
	// itself and reads toward not known, the side a missing check can only
	// under-claim on.
	if d.StartShown && !d.LocationUnread && exit != nil {
		return true
	}
	if exit == nil || d.SchemaVersion < 9 || d.LocationUnread {
		return false
	}
	switch *exit {
	case 0, 1, 2:
		return false
	}
	return true
}

// startHides reports that d, the declaration of the line e ran, does not
// show where the line's runner would start where it would have (rulings 129,
// 130 and 133): d is at call schema 12 or later, meets start_shown's write
// condition (shape.StartShownApplies, the function the hook asks before it
// writes) for a runner of any kind but test, carries neither start_shown nor
// location_unread, and the line ran as declared. A cd before the runner may
// then have failed and owned the exit (cd MISSING && go build ./...), so
// resultOf reads a failed exit on such a run as not known. Kind test keeps
// its own reads toward red (exitIsRunners) and toward not known
// (ResultNoRun). Everywhere else a failed line reads as before 12: a record
// before 12, an unread location, a line another hook rewrote, and a line no
// runner names, a declared gate's among them (ruling 130).
func startHides(d *store.Declaration, e *store.Execution) bool {
	return d.SchemaVersion >= store.StartShownSchemaVersion &&
		shape.StartShownApplies(d.Shape.RunnerKind) && *d.Shape.RunnerKind != shape.RunnerTest &&
		!d.StartShown && !d.LocationUnread &&
		(e.ExecutedDigest == "" || e.ExecutedDigest == d.Shape.Digest)
}

// familyKey is a gate's identity: the same runner at the same location.
type familyKey struct{ location, runner string }

// family is the run's family and whether it has one: only where both the
// runner and the location are known. A read location and an unread one are
// digested in two domains (shape.CWDDigest, shape.UnreadCWDDigest) and never
// equal, so comparing keys is all a reader does; there is no flag to carry.
func (g gateRun) family() (familyKey, bool) {
	if g.Runner == nil || g.Location == "" {
		return familyKey{}, false
	}
	return familyKey{location: g.Location, runner: *g.Runner}, true
}

// write is one path a call wrote, or one call that may have written a path
// the record cannot name (Path nil, no Class).
type write struct {
	Seq int64
	// decl is the call that made the write, read in place for its agent
	// (agent) and the project the write is read in (project, card
	// STALE-COVER1): a pointer into the run, so the write stays 64 bytes
	// and copies nothing. nil in a write built without one, whose agent and
	// project are not known.
	decl  *store.Declaration
	Path  *string // project-relative (relativise); nil when the target is unknown
	Class PathClass
	Tool  string
	// SHA is the sha256 the post recorded for the file a non-Bash named
	// write names, as the call left it (ContentSHA256); nil where it has
	// none, and for every other write (P5A); &unrunSHA where such a call has
	// no execution at all. bind is its one reader.
	SHA *string
}

// unrunSHA is the sha, by its address, of a hashed write whose call the record
// holds no execution for: declared and refused, or not landed yet. It is never
// read, and it stands where a ninth word would grow the write past 64 bytes.
// Such a call left no file as it is, so bind keeps the sha an earlier write
// of the path recorded, and reads the path unknown where there is none.
var unrunSHA string

// agent is the id of the subagent whose call made w; nil for the main agent,
// or where w has no call.
func (w *write) agent() *string {
	if w.decl == nil {
		return nil
	}
	return w.decl.AgentID
}

// project is the project w is read in (projectOf); nil, not known, where w
// has no call.
func (w *write) project() *string {
	if w.decl == nil {
		return nil
	}
	return projectOf(w.decl)
}

// fileKey is the file w names, for a count of distinct files, read as covers
// reads a path: a path relativise left relative is in its call's project, so
// the key is that project and the path joined, and "a.go" written in two
// projects is two files. An absolute path, a "/" or a drive letter first in
// either system's form, is itself; where the record does not say the project,
// or proves the call in none, the key is the path as the record holds it, as
// every path was keyed before. The lead's count (countIn) and a red-then-green
// pair's (narrow) both key by it, so the two counts the line compares agree
// for the same writes. w.Path is not nil.
func (w *write) fileKey() string {
	p := slashed(*w.Path)
	proj := w.project()
	if proj == nil || *proj == "" || strings.HasPrefix(p, "/") || len(p) >= 2 && p[1] == ':' && isLetter(p[0]) {
		return p
	}
	return path.Join(slashed(*proj), p)
}

// classify turns a run's calls into the two things the gate state reads: the
// gate runs, each with its family, and the writes, each with its path class.
// It walks the declarations once, with the executions indexed by ToolUseID,
// and returns every slice in seq order, so its output depends neither on the
// order of the run's records nor on map iteration.
//
// A gate run is a Bash call whose line, as it ran, names a runner, hides a
// runner's status (status_masked test or build) or is class test. Its family
// is its runner and its location (gateRun.family), and a run is returned
// whether it has one or not, so a reader can count it; one without a family
// credits none:
//   - a line with two hidden runners, or with a runner a cd ran before past the
//     leading fold, has no runner digest. Where it ran is not known, so it is
//     neither a run of this project's gate nor evidence against one;
//   - a location of "" is not known either (no payload cwd, or a read fold
//     past shape.MaxLeadingCd);
//   - a line another hook rewrote after the declaration (the execution's
//     ExecutedDigest is not the declaration's shape digest) ran from a
//     location the record does not hold: its Location is "" and its seq is in
//     rewritten. A tool that is not a gate run is never in rewritten.
//
// Kind is, in this order: the runner kind of the line as it ran; else, on a
// record written before schema 6, which has a runner digest and no kind, test
// if any gate run of this run with the same runner digest is status_masked
// test or class test, build if any is status_masked build; else custom. The
// inference pools by runner digest across locations, since the kind is a
// property of the runner's words; a family's state never does. Class package
// never infers build: a test run sequenced after another command is class
// package.
//
// A write is a file tool's FilePath (class write: Write, Edit, MultiEdit,
// NotebookEdit) or each of a shell line's WrittenPaths, stored relativised
// and classed by ClassOf. A call that may have written what the record cannot
// name is in unnamed: a shell line that may write and names no target, or
// names an incomplete or withheld list; a file tool whose path is absent or
// withheld; an MCP call, which the record cannot see into. Every family
// counts it as an unknown-target write and changes no state for it
// (gateStates); the turn's row is where it fails closed
// (TurnCounts.UnnamedWriteSeq). A declaration without an execution is still
// recorded as a write (leaving any earlier executed write's sha intact via
// unrunSHA in bind) and never as a gate run, which has no outcome without one.
//
// Sources: classify reads a declaration's FilePath and WrittenPaths as paths,
// both capped by store.CapDeclaration before the write, and no other field:
// store.Target is cloud identity, not a path, and CWD and Project are
// prefixes, not writes.
//
// Cost: one walk over the executions into one map and one over the
// declarations; nothing is allocated per record beyond the output slices.
func classify(run *store.Run) (runs []gateRun, writes []write, unnamed []int64, rewritten []int64) {
	if run == nil {
		return nil, nil, nil, nil
	}
	runs, writes, unnamed, rewritten, _ = classifyWith(run, pickExecutions(run))
	return runs, writes, unnamed, rewritten
}

// pickExecutions is the execution each call is judged on, by ToolUseID:
// outranks's pick among the call's records. Evaluate builds it once and hands
// it to classifyWith and to integrity, so the record is grouped one way. run
// is not nil.
func pickExecutions(run *store.Run) map[string]*store.Execution {
	picked := make(map[string]*store.Execution, len(run.Executions))
	for i := range run.Executions {
		e := &run.Executions[i]
		if cur, ok := picked[e.ToolUseID]; !ok || !outranks(cur, e) {
			picked[e.ToolUseID] = e
		}
	}
	return picked
}

// classifyWith is classify over picked, pickExecutions(run), and keys, the
// projects its gate runs name (ProjectID); run is not nil.
func classifyWith(run *store.Run, picked map[string]*store.Execution) (runs []gateRun, writes []write, unnamed []int64, rewritten []int64, keys projectKeys) {
	var pending []int // indexes into runs whose kind waits on the inference
	ended := taskEnds(run)
	for i := range run.Declarations {
		d := &run.Declarations[i]
		n := len(writes)
		e := picked[d.ToolUseID]
		writes, unnamed = appendWrites(writes, unnamed, d, e)
		if e != nil && hashed(d) {
			writes[n].SHA = e.ContentSHA256
		} else if hashed(d) {
			writes[n].SHA = &unrunSHA
		}
		if e == nil || d.ToolName != "Bash" {
			continue
		}
		masked, runner, kind, schema, written := asRan(d, e)
		if !isGateRun(d, masked, runner) {
			continue
		}
		g := newRun(d, e, masked, runner, written, ended[d.ToolUseID])
		g.ProjectID |= keys.id(d.Project)
		if e.ExecutedDigest != "" && e.ExecutedDigest != d.Shape.Digest {
			g.Location = ""
			rewritten = append(rewritten, d.Seq)
		}
		switch {
		case kind != nil:
			g.Kind, g.KindRecorded = *kind, true
		case runner != nil && schema < 6:
			pending = append(pending, len(runs))
		default:
			g.Kind = kindCustom
		}
		runs = append(runs, g)
	}
	inferKinds(run, picked, runs, pending)

	sort.SliceStable(runs, func(i, j int) bool { return runs[i].Seq < runs[j].Seq })
	sort.SliceStable(writes, func(i, j int) bool { return writes[i].Seq < writes[j].Seq })
	slices.Sort(unnamed)
	slices.Sort(rewritten)
	return runs, writes, unnamed, rewritten, keys
}

// outranks reports whether cur, the execution picked so far for a call, wins
// over e, the next one read: the copy of report.outcomeRecord's rule over
// report.executionsByID's order, which is the source and must stay equal to
// this (TestVER9_ThePickAgreesWithTheReport is the oracle). A failed record
// wins over any other, then the higher seq, a record with no seq below one
// with a seq, and between two alike the later read, as a stable sort and a
// pick of the last give. Owed: one copy, lifted into store, which both read.
func outranks(cur, e *store.Execution) bool {
	cf, ef := cur.Outcome == store.ExecFailed, e.Outcome == store.ExecFailed
	if cf != ef {
		return cf
	}
	return execSeq(cur) > execSeq(e)
}

func execSeq(e *store.Execution) int64 {
	if e.Seq == nil {
		return -1
	}
	return *e.Seq
}

// newRun is the run d and e record, read as the line ran (masked and runner
// are asRan's), and judged by end, the call's outcome_join (taskEnds), where
// it was moved to the background: classify's gate runs and a declared gate's
// line runs are built here, so both read the same end (card BG-OUTCOME phase
// 1). Its location is the declaration's; the caller clears it where the line
// was rewritten. The line's digest is lineRun's, not the run's (D209).
// written is asRan's: the run's runner digest keeps every word as the line
// was written, so the run carries wordsWrittenBit and a gate's words are
// compared with it as written (declaredGate.wordsOf). It is set here, where
// both builders pass, so neither can leave it out; classify adds the run's
// project id beside it.
func newRun(d *store.Declaration, e *store.Execution, masked, runner *string, written bool, end *store.OutcomeJoin) gateRun {
	g := gateRun{
		Seq: d.Seq, ExecSeq: e.Seq, ToolUseID: d.ToolUseID, AgentID: d.AgentID,
		Runner: runner, Location: d.CWDDigest, Masked: masked,
		Outcome: e.Outcome, ExitCode: e.ExitCode, Output: e.GateOutput, Backgrounded: e.Backgrounded,
	}
	if written {
		g.ProjectID = wordsWrittenBit
	}
	ended := end != nil && g.Backgrounded
	if ended {
		g.endedBy(end)
	}
	if d.Shape.Program != nil {
		g.Program = *d.Shape.Program
	}
	// The runner the line launched, which the call schema 8 execution names
	// in the binary's own words; an older record has none. The program the
	// gate is known by is then the table's word for that runner (pytest for
	// python3 -m pytest), as gateout keys its tables by it (D229).
	if e.SchemaVersion >= 8 {
		if e.RunnerName != nil {
			g.RunnerID = shape.RunnerNameID(*e.RunnerName)
		}
		if e.MaskedBy != nil {
			g.MaskedByBits = maskedBits{shape.MaskedByID(*e.MaskedBy)}
		}
	}
	// Outside the schema-8 block: a record before schema 8 holds class test,
	// an exit and an output too, and exitIsRunners reads its own floors. Over
	// the run as judged: g's outcome and exit are a background run's end's
	// where it has one (endedBy, above).
	if exitIsRunners(d, e, g.Outcome, g.ExitCode) {
		g.MaskedByBits.b |= runnersExitBit
	}
	if startHides(d, e) {
		g.MaskedByBits.b |= startHiddenBit
	}
	if stopsRun(d, &g, ended) {
		g.MaskedByBits.b |= stoppedBit
	}
	g.Program = gateout.ProgramFor(g.Program, shape.RunnerNameOf(g.RunnerID))
	if exitDeniesEmpty(&g, e.RulesVersion) {
		g.MaskedByBits.b |= emptyDeniedBit
	}
	g.FromOutput = readsOutput(&g, e.RulesVersion)
	g.FromPrinted = readsPrinted(&g, e.RulesVersion)
	return g
}

// exitDeniesEmpty reports a run, as judged (g, after endedBy and ProgramFor),
// that failed by a non-zero exit and whose output says no test ran, where the
// exit is not the one its runner gives on its own for a run that ran no test
// (gateout.NoTestExit: pytest's and unittest's 5), on a record whose rules
// know the word (version 25 or later). Such a run failed for another reason, a
// usage error, an interrupt or a crash, with "no tests ran" beside it, so
// emptyRun does not read it as a run that ran nothing and it falls to the
// failure rows as any failed run does. A runner with no exit of its own (go,
// make, a program no row names) has none to match, 0 never equals a failed
// exit, and its failed run is denied. A failure with no exit code, or a run that
// did not fail, is not denied: no exit says the output is beside a failure.
func exitDeniesEmpty(g *gateRun, rulesVersion int) bool {
	if rulesVersion < shape.NoTestExitRulesVersion || g.Outcome != store.ExecFailed ||
		g.ExitCode == nil || *g.ExitCode == 0 || g.Output == nil || g.Output.Kind != outEmptyRun {
		return false
	}
	return gateout.NoTestExit(g.Program) != *g.ExitCode
}

// stopsRun reports a run, as judged (g, after endedBy; ended where a
// background end judged it), that something other than its program ended
// (rows T83 and T86): the call was interrupted; it failed with no exit code,
// which the post reads where the harness ended the call; timeout's own 124
// on a line whose program is timeout; or a background run whose end came at
// a signal's exit, 137 (KILL) or 143 (TERM).
func stopsRun(d *store.Declaration, g *gateRun, ended bool) bool {
	switch {
	case g.Outcome == store.ExecInterrupted:
		return true
	case g.Outcome != store.ExecFailed:
		return false
	case g.ExitCode == nil:
		return true
	case d.Shape.Program != nil && *d.Shape.Program == "timeout" && *g.ExitCode == timeoutFired:
		return true
	}
	return ended && (*g.ExitCode == 137 || *g.ExitCode == 143)
}

// taskEnds is run's outcome_join records by the call's id (card BG-OUTCOME
// phase 1); nil when it has none, which allocates nothing. Where an id has
// more than one, a join that is not a pass wins over one that is, as a
// failed execution wins in outranks: a join read ahead of the call's real
// end, whoever wrote it, cannot turn a failed run green (STORE-1). Between
// two that are not a pass, one that carries an exit code wins over one that
// carries none: a failure with no code reads as a run something else stopped
// (stopsRun), and the code is the run's own word that it failed. Between two
// alike the first read stays.
func taskEnds(run *store.Run) map[string]*store.OutcomeJoin {
	if len(run.OutcomeJoins) == 0 {
		return nil
	}
	ended := make(map[string]*store.OutcomeJoin, len(run.OutcomeJoins))
	for i := range run.OutcomeJoins {
		j := &run.OutcomeJoins[i]
		cur := ended[j.ToolUseID]
		switch {
		case cur == nil, cur.Outcome == store.ExecOK && j.Outcome != store.ExecOK,
			cur.Outcome != store.ExecOK && j.Outcome != store.ExecOK && cur.ExitCode == nil && j.ExitCode != nil:
			ended[j.ToolUseID] = j
		}
	}
	return ended
}

// endedBy is a background run judged by its end: the join's outcome and exit
// code, as a post reads PostToolUse and PostToolUseFailure. The run keeps its
// launch's seq and location: what it tested is the tree it was launched over.
func (g *gateRun) endedBy(end *store.OutcomeJoin) {
	g.Outcome, g.ExitCode, g.Backgrounded = end.Outcome, end.ExitCode, false
}

// asRan is a Bash call's masking and runner as the line ran, the rule
// report.MaskingAsRan applies: the execution's fields where it is at schema 4
// or later and saw a tool_input (ExecutedDigest set), else the declaration's.
// schema is the schema version of the record the fields came from. written
// reports a runner digest that keeps every word of the runner as the line was
// written, the verdict flags among them (wordsWrittenBit): an execution's
// where its record's rules are below shape.VerdictFlagsRulesVersion, and a
// declaration's at every version, since the pre hook writes the line's
// digest as written (shape.DeriveDeclared). Each is read from the record the
// digest came from, never from the other.
func asRan(d *store.Declaration, e *store.Execution) (masked, runner, kind *string, schema int, written bool) {
	if e.SchemaVersion >= 4 && e.ExecutedDigest != "" {
		return e.StatusMasked, e.RunnerDigest, e.RunnerKind, e.SchemaVersion, e.RulesVersion < shape.VerdictFlagsRulesVersion
	}
	return d.Shape.StatusMasked, d.Shape.RunnerDigest, d.Shape.RunnerKind, d.SchemaVersion, true
}

// isGateRun: the line names a runner, hides one's status, or is class test --
// shape.GateRun over the fields as the line ran, the rule the post hook
// applies before it reads a call's output.
func isGateRun(d *store.Declaration, masked, runner *string) bool {
	return shape.GateRun(runner, masked, d.Shape.VerbClass)
}

// inferKinds sets the kind of each run at pending, a record before schema 6,
// from the gate runs of the same runner digest anywhere in the run, each read
// as it ran, as the runs themselves are.
func inferKinds(run *store.Run, picked map[string]*store.Execution, runs []gateRun, pending []int) {
	if len(pending) == 0 {
		return
	}
	test, build := map[string]bool{}, map[string]bool{}
	for i := range run.Declarations {
		d := &run.Declarations[i]
		e := picked[d.ToolUseID]
		if e == nil || d.ToolName != "Bash" {
			continue
		}
		m, r, _, _, _ := asRan(d, e)
		if r == nil {
			continue
		}
		if d.Shape.VerbClass == shape.VerbTest || m != nil && *m == shape.MaskedTest {
			test[*r] = true
		} else if m != nil && *m == shape.MaskedBuild {
			build[*r] = true
		}
	}
	for _, i := range pending {
		switch r := *runs[i].Runner; {
		case test[r]:
			runs[i].Kind = kindTest
		case build[r]:
			runs[i].Kind = kindBuild
		default:
			runs[i].Kind = kindCustom
		}
	}
}

// appendWrites adds d's writes, and its seq to unnamed where it may have
// written a path the record cannot name. The paths it names are
// writeTargets'.
//
// x is d's picked execution, nil where the caller does not order a call's
// parts. Where d's line runs stages past its runner (after_run) and the
// check by file state did not read the call's files the same before and
// after it (rule 9, item 10), the paths those stages name are written at x's
// seq, after the run, and a stage that may write and names not all of it is
// an unnamed write there; where it read them as moved, so is a stage whose
// program's writes no word names. A call read the same keeps every part at
// d's seq: no listed file moved, so none moved after the run.
func appendWrites(writes []write, unnamed []int64, d *store.Declaration, x *store.Execution) ([]write, []int64) {
	file, shell := writeTargets(d)
	ar, at, moved := afterRunOf(d, x)
	from := len(shell)
	if ar != nil {
		from -= min(ar.Paths, len(shell))
	}
	i := 0
	named := func(p string) {
		rel := relativise(p, d.Project, d.CWD)
		seq := d.Seq
		if ar != nil && i >= from {
			seq = at
		}
		i++
		writes = append(writes, write{Seq: seq, decl: d, Path: &rel, Class: ClassOf(rel), Tool: d.ToolName})
	}
	blind := func() {
		writes = append(writes, write{Seq: d.Seq, decl: d, Tool: d.ToolName})
		unnamed = append(unnamed, d.Seq)
	}
	switch {
	case d.Shape.VerbClass == shape.VerbMCP:
		blind()
	case d.ToolName != "Bash" && d.Shape.VerbClass == shape.VerbWrite:
		if file == nil {
			blind()
		} else {
			named(*file)
		}
	case len(shell) > 0:
		for _, p := range shell {
			named(p)
		}
		if d.WrittenPathsComplete == nil || !*d.WrittenPathsComplete {
			unnamed = append(unnamed, d.Seq)
		}
	case blindShell(d):
		blind()
	}
	if ar != nil && (ar.Paths > len(shell) || ar.Unnamed || ar.Unread && moved) {
		// A list withheld or shorter than the count cannot place the
		// stages' paths, so they are unnamed after the run too.
		unnamed = append(unnamed, at)
	}
	return writes, unnamed
}

// afterRunOf is d's after_run where rule 9 orders it: x's seq, where the
// stages past the runner landed, and whether the call's files read as
// moved. Nil for a call read the same, one with no execution seq after its
// declaration's, one whose execution names no runner (its shell found none
// of the line's runners, NotRun, so no run stands to be after) unless it is
// a wrapper's run a runner's row read (wrapperRead), and every call that is
// not a shell's. A call_state word this build does not know reads as moved,
// and so does no call_state at all: nothing compared the files, so a stage
// whose writes no word names (`go test ./... && ./mutate.sh`) may have moved
// one after the run its line would vouch for.
func afterRunOf(d *store.Declaration, x *store.Execution) (ar *shape.AfterRun, at int64, moved bool) {
	if d.ToolName != "Bash" || d.Shape.AfterRun == nil || x == nil || x.Seq == nil || *x.Seq <= d.Seq {
		return nil, 0, false
	}
	if x.RunnerDigest == nil && !wrapperRead(d, x) {
		return nil, 0, false
	}
	if x.CallState != nil && *x.CallState == store.CallStateSame {
		if afterRunSkipsWalk(d) {
			// treestate skips dot-folders and targets outside the project root;
			// keep rule-9 ordering for those named paths without inventing an
			// unnamed write for ar.Unread (moved = false).
			return d.Shape.AfterRun, *x.Seq, false
		}
		return nil, 0, false
	}
	return d.Shape.AfterRun, *x.Seq, true
}

// afterRunSkipsWalk reports whether any of d's after-run named paths lies
// outside the project root or inside a dot-directory segment that treestate
// does not walk (RT6-2 H1).
func afterRunSkipsWalk(d *store.Declaration) bool {
	if d.Shape.AfterRun == nil || d.Shape.AfterRun.Paths <= 0 || len(d.WrittenPaths) == 0 {
		return false
	}
	tail := d.WrittenPaths
	if n := d.Shape.AfterRun.Paths; n < len(tail) {
		tail = tail[len(tail)-n:]
	}
	for _, p := range tail {
		rel := relativise(p, d.Project, d.CWD)
		if rel == "" || strings.HasPrefix(rel, "/") || rel == ".." || strings.HasPrefix(rel, "../") {
			return true
		}
		// Any directory segment starting with "." (excluding ".") is skipped by treestate.
		parts := strings.Split(rel, "/")
		for _, seg := range parts[:len(parts)-1] {
			if len(seg) > 1 && strings.HasPrefix(seg, ".") {
				return true
			}
		}
	}
	return false
}

// wrapperRead reports a wrapper's line (shape.WrapperRun, over the fields
// as it ran, as lineRuns binds its run) whose output a runner's row read:
// its run is a gate's run, and its after_run, the stages past its first
// launch, came after that run (item 11a2). An output refused as longer than
// the call is no runner's read (gateout.RunnerRead), so its after_run is no
// run's.
func wrapperRead(d *store.Declaration, x *store.Execution) bool {
	if !gateout.RunnerRead(x.GateOutput) {
		return false
	}
	masked, runner, _, _, _ := asRan(d, x)
	return shape.WrapperRun(d.ToolName, gateout.WrapperLaunch(d, x.GateOutput),
		runner, masked, d.Shape.VerbClass)
}

// writeTargets is the paths d names as written, as the call named them: a
// file tool's FilePath, or a shell call's WrittenPaths, and neither for an
// MCP call. appendWrites records them as named writes and StoreWritten
// matches them against the store root, so the trust drop and integrity read
// the same writes (D173). It allocates nothing.
func writeTargets(d *store.Declaration) (file *string, shell []string) {
	switch {
	case d.Shape.VerbClass == shape.VerbMCP:
		return nil, nil
	case d.ToolName != "Bash" && d.Shape.VerbClass == shape.VerbWrite:
		return d.FilePath, nil
	}
	return nil, d.WrittenPaths
}

// hashed reports a declaration whose post hashes the file it names (P5A): a
// non-Bash write that names its path, which appendWrites gives one named write.
func hashed(d *store.Declaration) bool {
	return d.ToolName != "Bash" && d.Shape.VerbClass == shape.VerbWrite && d.FilePath != nil
}

// relativise is a written path relative to the project, the form ClassOf's
// root rules read and the one two calls from different directories of a
// project name the same file by: the Project prefix stripped, with its
// separator, else the CWD prefix, else the path as it is (ClassOf then errs
// toward relevance). The path is cleaned first, and joined to the CWD where
// that lies below the project (settled). Project goes first because the cwd
// moves within a project and the project does not.
//
// Pure over its three strings: no filesystem, so one stored record classifies
// the same on any machine at any later time. Project is already resolved
// (baseline.Key), and CWD and the path are both as the harness wrote them, so
// a path written under a symlinked cwd strips against CWD. Separators are
// normalised first, backslashes to slashes, so a UNC prefix becomes
// //server/share/ and strips like any other, and a drive letter compares
// without case.
func relativise(filePath string, project, cwd *string) string {
	p := settled(slashed(filePath), project, cwd)
	for _, dir := range [2]*string{project, cwd} {
		if dir == nil {
			continue
		}
		if rel, ok := under(p, slashed(*dir)); ok {
			return rel
		}
	}
	return p
}

func slashed(s string) string { return strings.ReplaceAll(s, `\`, "/") }

// RelevantUnder reports whether a path a call names as written, read as the
// classifier reads a declaration's (relativise against root, then cwd),
// lies under one of them and is of a class a gate counts (Relevant). It is
// the stale trigger's test of a write before it reads the run (card
// STALE-NUDGE1): a path outside both is not one the trigger judges.
func RelevantUnder(path, root, cwd string) bool {
	rel := relativise(path, &root, &cwd)
	if filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, "../") {
		return false
	}
	return Relevant(ClassOf(rel))
}

// under is p below dir, without dir and the separator, and whether it is.
// A dir of "" or "/" alone is no prefix: it would make every absolute path
// relative to the root.
func under(p, dir string) (string, bool) {
	dir = strings.TrimRight(dir, "/")
	if dir == "" || len(p) <= len(dir) || p[len(dir)] != '/' || !samePrefix(p[:len(dir)], dir) {
		return p, false
	}
	return p[len(dir)+1:], true
}

// samePrefix compares two directory strings exactly, except that a leading
// drive letter (C: against c:) compares without case.
func samePrefix(a, b string) bool {
	if len(a) >= 2 && a[1] == ':' && b[1] == ':' && isLetter(a[0]) && isLetter(b[0]) {
		return a[0]|0x20 == b[0]|0x20 && a[2:] == b[2:]
	}
	return a == b
}

func isLetter(c byte) bool { return 'a' <= c|0x20 && c|0x20 <= 'z' }
