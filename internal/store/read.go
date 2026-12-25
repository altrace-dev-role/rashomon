package store

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"time"
)

// Run is everything recorded for one session.
type Run struct {
	// Dir is the run directory's name under runs/, which is the session id
	// when that id is a plain path element and a digest of it otherwise.
	Dir          string
	Declarations []Declaration
	Executions   []Execution
	Terminals    []Terminal
	Coverage     []Coverage
	// SpecEvents are the run's spec_event records of a reason this reader
	// knows, in file order (card SPEC-RULES-STOP1).
	SpecEvents []SpecEvent
	// AfterHits are the run's after_hit records, in file order (card
	// SPEC-RULES1 1b).
	AfterHits []AfterHit
	// ThenChecks are the run's then_check records, in file order (card
	// ORDER-LIVE1).
	ThenChecks []ThenCheck
	// PlanChecks are the run's plan_check records, in file order (W-M2.6).
	PlanChecks []PlanCheck
	// UnitBriefMisses are the run's unitbrief_miss records, in file order
	// (card m2-unitbrief-hook1 D7).
	UnitBriefMisses []UnitBriefMiss
	// ConflictChecks are the run's conflict_check records, in file order
	// (W-M2.4 hook seam, card m2-seam1 D4).
	ConflictChecks []ConflictCheck
	// OutcomeJoins are the run's outcome_join records, in file order: a
	// call's outcome learned after its execution record, today a background
	// command's end (card BG-OUTCOME phase 1).
	OutcomeJoins []OutcomeJoin
	// Instructions are the run's instructions records, in file order: each
	// file of instructions the session loaded (PF-HD9).
	Instructions []Instructions
	// Skipped counts lines that did not parse, carried an unknown type, or
	// carried a schema version this reader does not understand. They are
	// counted rather than failed on so that one bad line cannot hide a run.
	Skipped int
	// Ignored counts records of a kind or version this reader does not
	// accept that say `"critical": false`: a record an older reader may pass
	// over without the session losing anything it reads (1.2.2). They are
	// not unreadable, and nothing marks the session for them.
	Ignored int
	// ReadKept holds the tool_use_ids of the calls whose line was read as
	// status_masked test and whose outcome record, for the same line, says
	// none: the post hook kept the runner's read of an outcome under the
	// line's printed status and wrote the call as the line with no echo is.
	// Set by report.MaskingAsRan as it reads the run, nil where no call is
	// one; held in memory only, never read from or written to a record.
	ReadKept map[string]bool
	// WrittenRunner maps a tool_use_id to its declaration's runner digest as
	// the line was written (shape.DeriveDeclared), where report.MaskingAsRan
	// put the execution's runner digest over a different one; a nil value is
	// a declaration with no runner digest, a line another hook rewrote among
	// them. verify reads it to find the family a record before
	// shape.VerdictFlagsRulesVersion learned. Set by
	// report.MaskingAsRan, nil where it replaced no digest; held in memory
	// only, never read from or written to a record.
	WrittenRunner map[string]*string
}

// SessionID is the session id the run's records carry, or the directory name
// when the run holds no records.
func (r *Run) SessionID() string {
	if len(r.Declarations) > 0 {
		return r.Declarations[0].SessionID
	}
	if len(r.Terminals) > 0 {
		return r.Terminals[0].SessionID
	}
	if len(r.Coverage) > 0 {
		return r.Coverage[0].SessionID
	}
	return r.Dir
}

// LastSeq is the greatest seq among the run's declarations, executions and
// terminals: the point a Stop is taken at. A spilled execution or terminal
// carries no seq and is passed over; coverage and gap records carry none. An
// empty run, or one whose every seq is nil, is 0, which is no point.
func (r *Run) LastSeq() int64 {
	var last int64
	for _, d := range r.Declarations {
		last = max(last, d.Seq)
	}
	for _, e := range r.Executions {
		if e.Seq != nil {
			last = max(last, *e.Seq)
		}
	}
	for _, t := range r.Terminals {
		if t.Seq != nil {
			last = max(last, *t.Seq)
		}
	}
	return last
}

// Runs lists the run directory names of sessions, oldest first by
// modification time. An MCP server's run is no session and is left out
// (ServerRuns), so no reader of sessions meets one.
func (s *Store) Runs() ([]string, error) {
	names, err := s.runDirs()
	return slices.DeleteFunc(names, IsServerRun), err
}

// runDirs is every directory under runs/, oldest first by modification time.
func (s *Store) runDirs() ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(s.root, DirRuns))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return dirsByTime(entries)
}

// dirsByTime is the names of the directories among entries, oldest first by
// modification time. One gone since entries were listed is not there now and
// is left out: an eviction beside a listing must not fail it, and `forget`
// with it.
func dirsByTime(entries []fs.DirEntry) ([]string, error) {
	type stamped struct {
		name  string
		mtime int64
	}
	var runs []stamped
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		info, err := e.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		runs = append(runs, stamped{e.Name(), info.ModTime().UnixNano()})
	}
	sort.Slice(runs, func(i, j int) bool { return runs[i].mtime < runs[j].mtime })

	names := make([]string, len(runs))
	for i, r := range runs {
		names[i] = r.name
	}
	return names, nil
}

// ReadRun reads one session's records by session id.
func (s *Store) ReadRun(sessionID string) (*Run, error) {
	return s.ReadRunDir(segment(sessionID))
}

// ReadRunDir reads one session's records by run directory name. Any read
// error fails it: the end probe and eviction count what it returns, and a
// file they could not read must not count as one that held nothing.
func (s *Store) ReadRunDir(name string) (*Run, error) {
	return s.readRunDir(name, neverRefused)
}

// ReadRunDirForReport is ReadRunDir for report, which reads every run while
// hooks may be appending to it. Where locks are mandatory (Windows), a hook
// holding a run's records lock refuses the read, and that refusal failed the
// whole report; here it counts as one line that could not be read, so the
// session reads unverified instead (test-11), as a digest's read does.
func (s *Store) ReadRunDirForReport(name string) (*Run, error) {
	return s.readRunDir(name, s.refusal())
}

// readRunDir reads one run's three files unlocked; refused says which read
// errors count as one skipped line rather than failing the read.
func (s *Store) readRunDir(name string, refused func(error) bool) (*Run, error) {
	dir := filepath.Join(s.root, DirRuns, name)
	run := presizeRun(dir, name)
	fn := func(line []byte) { classifyRunLine(run, line) }

	for _, fname := range []string{FileRecords, FileSpill, FileCoverage} {
		if err := refusedAsSkipped(eachLine(filepath.Join(dir, fname), fn), refused, fn); err != nil {
			return nil, err
		}
	}
	return run, nil
}

// ReadRunConsistent reads one session's records the same way ReadRunDir does,
// except each file is read under a short, best-effort lock against the same
// flock a writer takes in appendOrdered/appendLine.
//
// ReadRunDir takes no lock at all, which suits its callers (the package doc
// names them): each reads a run after the fact, or accepts a line caught
// mid-write as one counted in Skipped. A turn digest is read at Stop, while a
// backgrounded tool call or a concurrent subagent can still be appending to
// this exact run directory, and a reader with no lock can observe a line
// while its write is in flight.
//
// budget is deliberately NOT lockBudget (2s): that number bounds how long a
// WRITER may starve a hook's own record, and a reader borrowing it could stall
// for two seconds on every call -- several times what the whole turn digest
// costs to build (about 50 ms at 3,500 recorded calls and 300 ms at 20,000,
// BenchmarkBuild in internal/digest). It is one deadline for the whole read,
// not a wait per file: each file waits for the time left, and a file with
// none left tries its lock once, so three held files cost what one does and a
// single held file may take all of it (perf-1). It should wait out one
// writer's hold, which BenchmarkOrderedAppendHold measures (lockbudget.go);
// digest's readLockBudget is derived from it. A lock this reader cannot get
// within budget is not fatal -- the read proceeds without it, exactly as
// ReadRunDir always has, and a line actually caught mid-write still lands in
// Skipped rather than being counted as something it is not.
func (s *Store) ReadRunConsistent(sessionID string, budget time.Duration) (*Run, error) {
	name := segment(sessionID)
	dir := filepath.Join(s.root, DirRuns, name)
	run := presizeRun(dir, name)
	deadline := pollNow().Add(budget)

	for _, fname := range []string{FileRecords, FileSpill, FileCoverage} {
		left := max(0, deadline.Sub(pollNow()))
		err := eachLineTryLock(filepath.Join(dir, fname), left, s.refusal(), func(line []byte) { classifyRunLine(run, line) })
		if err != nil {
			return nil, err
		}
	}
	return run, nil
}

// classifyRunLine parses one NDJSON line into the run it belongs to. Shared by
// ReadRunDir and ReadRunConsistent so the two read paths cannot drift on what
// a record type or an unrecognised schema version means.
//
// The pair (type, schema_version) decides, through AcceptsKind: an accepted
// pair is read. Any other is passed over, and the record's own critical key
// says how (1.2.2): `"critical": false` counts it in Ignored, and true, or no
// key at all, in Skipped, which the report reads as records_unreadable. A
// record written before the bit existed carries no key, so it is the
// must-understand case, which is what every reader before this one did with
// a record it could not read.
//
// A line in the form the store writes has its pair read from its first bytes
// (prefixPair) and is decoded once, into its kind's record; any other line
// has its head decoded first, as every line once did (card 2.3b). On every
// path a record whose decoded pair is not the pair it was read under is
// Skipped (decodeAs, D97). The one-pass path differs from the two-pass one
// in one more way, also D97's: on an accepted kind the critical key is not
// read, so a value that is not a boolean no longer refuses the line.
func classifyRunLine(run *Run, line []byte) {
	kind, version, ok := prefixPair(line)
	if !ok {
		classifyByHead(run, line)
		return
	}
	if !AcceptsKind(kind, version) {
		var head runHead
		if decodeAs(line, &head, kind, version) != nil {
			run.Skipped++
			return
		}
		passOver(run, head.Critical)
		return
	}
	if readAccepted(run, line, kind, version) != nil {
		run.Skipped++
	}
}

// runHead is what every record starts with: its pair, and the critical key
// that tells a reader refusing the pair how to pass the record over.
type runHead struct {
	Type          string `json:"type"`
	SchemaVersion int    `json:"schema_version"`
	Critical      *bool  `json:"critical"`
}

// classifyByHead reads a line not in the writer's form: the head, decoded
// first, decides the pair, and an accepted pair's record is decoded after.
func classifyByHead(run *Run, line []byte) {
	var head runHead
	// AcceptsKind, not equality against a version: a store written before
	// the v2 fields existed is still readable, and equality here would have
	// silently skipped every record already on disk the moment the writer
	// moved on.
	if json.Unmarshal(line, &head) != nil {
		run.Skipped++
		return
	}
	if !AcceptsKind(head.Type, head.SchemaVersion) {
		passOver(run, head.Critical)
		return
	}
	if readAccepted(run, line, head.Type, head.SchemaVersion) != nil {
		run.Skipped++
	}
}

// passOver counts a record whose pair this reader refuses (1.2.2):
// `"critical": false` in Ignored, true or no key at all in Skipped.
func passOver(run *Run, critical *bool) {
	if critical != nil && !*critical {
		run.Ignored++
	} else {
		run.Skipped++
	}
}

// readAccepted decodes a line of an accepted pair once and files its record
// in run; an error means the line counts as Skipped.
func readAccepted(run *Run, line []byte, kind string, version int) error {
	switch kind {
	case TypeDeclaration:
		var rec Declaration
		if err := decodeAs(line, &rec, kind, version); err != nil {
			return err
		}
		run.Declarations = append(run.Declarations, rec)
	case TypeExecution:
		var rec Execution
		if err := decodeAs(line, &rec, kind, version); err != nil {
			return err
		}
		run.Executions = append(run.Executions, rec)
	case TypeTerminal:
		var rec Terminal
		if err := decodeAs(line, &rec, kind, version); err != nil {
			return err
		}
		run.Terminals = append(run.Terminals, rec)
	case TypeCoverage:
		var rec Coverage
		if err := decodeAs(line, &rec, kind, version); err != nil {
			return err
		}
		run.Coverage = append(run.Coverage, rec)
	case TypeSpecEvent:
		return readSpecEvent(run, line, kind, version)
	case TypeAfterHit:
		return readAfterHit(run, line, kind, version)
	case TypeThenCheck:
		return readThenCheck(run, line, kind, version)
	case TypePlanCheck:
		return readPlanCheck(run, line, kind, version)
	case TypeUnitBriefMiss:
		return readUnitBriefMiss(run, line, kind, version)
	case TypeConflictCheck:
		return readConflictCheck(run, line, kind, version)
	case TypeOutcomeJoin:
		return readOutcomeJoin(run, line, kind, version)
	case TypeInstructions:
		return readInstructions(run, line, kind, version)
	default:
		// A kind introduced at 1.2.0, at its version. Its readers land
		// with its writers; until then the record is checked to be the
		// header every such kind starts with, and passed over without
		// marking the session, as an older reader passes over it.
		var rec EventHeader
		return decodeAs(line, &rec, kind, version)
	}
	return nil
}

// ReadGaps reads every gap record in the store, and counts the lines it
// could not read as one: damaged, too long, or not a gap.
//
// The count is the gaps' Run.Skipped, and a reader must not drop it. A gap
// line that does not parse cannot be attributed to a session -- its session
// id is part of what failed to read -- so a reader marks every session
// unverified when it is not zero (REC-33). Dropping the line silently, as
// this did, let the one record saying "records were removed here" vanish,
// and the session it described read verified.
//
// The file is read unlocked. Where locks are mandatory (Windows), a forget
// or an eviction holding the gaps lock refuses that read, and the refusal
// counts as one line that could not be read, so every session reads
// unverified rather than digest.Build failing outright (test-11).
func (s *Store) ReadGaps() (gaps []Gap, skipped int, err error) {
	return readGapsAt(filepath.Join(s.root, FileGaps), s.refusal())
}

// refusal is the predicate this store's readers count a refused read by:
// readRefused, unless a test set Store.readRefusal.
func (s *Store) refusal() func(error) bool {
	if s.readRefusal != nil {
		return s.readRefusal
	}
	return readRefused
}

// neverRefused is the refusal predicate of a read that must fail rather than
// count a refused read as a skipped line (ForgottenHost).
func neverRefused(error) bool { return false }

// readGapsAt is ReadGaps on one path. refused says which read errors mean
// another handle holds the file's lock; a read failing that way reaches the
// line callback as one nil line, which counts as skipped.
func readGapsAt(path string, refused func(error) bool) (gaps []Gap, skipped int, err error) {
	fn := gapLines(&gaps, &skipped)
	err = refusedAsSkipped(eachLine(path, fn), refused, fn)
	return gaps, skipped, err
}

// gapLines is the line callback of a gaps read: a gap record at a version
// this reader accepts joins gaps, and any other line, a nil one included,
// counts in skipped. A gap carries no critical key: every gap is one a
// reader must understand.
func gapLines(gaps *[]Gap, skipped *int) func(line []byte) {
	return func(line []byte) {
		var g Gap
		if json.Unmarshal(line, &g) != nil || g.Type != TypeGap || !AcceptsKind(TypeGap, g.SchemaVersion) {
			*skipped++
			return
		}
		*gaps = append(*gaps, g)
	}
}

// eachLine calls fn for every non-empty line of an NDJSON file. A missing file
// has no lines, which is a real and distinct outcome from an empty one. The
// open is openLines': a named pipe or a device at the path is an error at
// once, never a wait for a writer with the hook's turn behind it (STORE-2).
func eachLine(path string, fn func(line []byte)) error {
	f, err := openLines(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close() //nolint:errcheck // read-only
	return scanLines(f, fn)
}

// eachLineTryLock is eachLine under a short, best-effort exclusive lock against
// the same flock a writer takes -- see ReadRunConsistent's doc for why a
// digest needs this, and ForgottenHost's for why report's read of the
// forgotten hosts does. report's reads of the runs themselves never have.
//
// It takes the lock itself, and tries rather than requires it: the name says
// so, because by the Go convention a name ending in Locked is a function
// that expects its caller to hold the lock already (naming-8).
//
// A lock this reader could not get within budget is not treated as a reason
// to fail: the scan below then runs exactly as eachLine's always has, and a
// line actually caught mid-write still lands in Skipped rather than being
// silently mis-read as something it is not. Where the writer's lock is
// mandatory (Windows), that unlocked scan is itself refused; the refusal
// reaches fn as one nil line, which every caller counts as a line it could
// not read, so the run reads as incomplete rather than the read failing
// (test-11). A read error after the lock was taken is not a refusal by it,
// and is returned.
func eachLineTryLock(path string, budget time.Duration, refused func(error) bool, fn func(line []byte)) error {
	f, err := openLines(path) // eachLine's open: a named pipe is refused, not waited on

	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close() //nolint:errcheck // read-only

	// A read's wait is bounded by its own budget and costs only its own
	// command; the tally noted per run is of hook invocations' (perf-7).
	unlock, _, lerr := lockCounted(f, budget)
	if lerr == nil {
		defer unlock()
	}
	err = scanLines(f, fn)
	if lerr != nil {
		return refusedAsSkipped(err, refused, fn)
	}
	return err
}

// refusedAsSkipped turns a read that another handle's lock refused into one
// nil line passed to fn, which every caller counts as a line it could not
// read, and returns any other error as it is. refused is the store's
// refusal predicate (Store.refusal), readRefused in production; a parameter
// so the handling can be driven on a platform whose locks never refuse a
// read.
func refusedAsSkipped(err error, refused func(error) bool, fn func(line []byte)) error {
	if err != nil && refused(err) {
		fn(nil)
		return nil
	}
	return err
}

// scanLines is the NDJSON scan itself, shared by eachLine and eachLineTryLock
// so the two differ only in whether a lock was taken first. A line too long
// to read reaches fn as nil (forEachLine), which every caller counts as a
// line that does not parse.
func scanLines(f *os.File, fn func(line []byte)) error {
	return forEachLine(f, fn)
}

// Unterminated returns the tool_use_ids of declarations that no terminal
// record closes: the signature of a handler that was killed between the two.
// A flush_failed marker closes nothing (Terminal.FlushFailed).
func (r *Run) Unterminated() []string {
	closed := map[string]bool{}
	for _, t := range r.Terminals {
		if !t.FlushFailed() {
			closed[t.ToolUseID] = true
		}
	}
	var ids []string
	for _, d := range r.Declarations {
		if !closed[d.ToolUseID] {
			ids = append(ids, d.ToolUseID)
		}
	}
	return ids
}

// Unexecuted returns the tool_use_ids of declarations that no execution record
// names: a call that was denied, that failed, or whose PostToolUse invocation
// did not record one. Which of the three it was is not something this store
// knows, and nothing here narrows it down.
func (r *Run) Unexecuted() []string {
	executed := map[string]bool{}
	for _, x := range r.Executions {
		executed[x.ToolUseID] = true
	}
	var ids []string
	for _, d := range r.Declarations {
		if !executed[d.ToolUseID] {
			ids = append(ids, d.ToolUseID)
		}
	}
	return ids
}

// Dropped returns the tool_use_ids of terminals that close no declaration: a
// declaration that could not be written, whose terminal carried its id to the
// spill file so the drop is visible under its name. A flush_failed marker is
// not such a terminal (Terminal.FlushFailed).
func (r *Run) Dropped() []string {
	declared := map[string]bool{}
	for _, d := range r.Declarations {
		declared[d.ToolUseID] = true
	}
	var ids []string
	for _, t := range r.Terminals {
		if !declared[t.ToolUseID] && !t.FlushFailed() {
			ids = append(ids, t.ToolUseID)
		}
	}
	return ids
}

// NotDurable returns the tool_use_ids flush_failed markers name, each once,
// in the order the markers were read: calls whose records a hook or post
// appended and then could not make durable (REC-34 (c)). A marker naming no
// call names nothing here; the report still marks its session.
//
// Nor does one naming a call with no record of any kind. A marker's own
// write is the LAST thing a failing invocation does: the record it speaks
// for -- Handler's declaration, or Post's execution, per the marker's Phase
// -- is appended earlier in the same process, through the same ordered-append
// path (appendOrdered). When that append's own barrier is what fails -- the
// shared seq counter's, ahead of the record's own write -- the record is
// never written at all, and flushOrMark still fires on the sticky failure
// Flush now returns. Listing that id here would call a declaration or
// execution possibly not durable when there never was one to lose. Dropped
// excludes a flush_failed marker for the complementary reason, so the two
// lists never both name the same call.
func (r *Run) NotDurable() []string {
	hasRecord := map[string]bool{}
	for _, d := range r.Declarations {
		hasRecord[d.ToolUseID] = true
	}
	for _, x := range r.Executions {
		hasRecord[x.ToolUseID] = true
	}
	seen := map[string]bool{}
	var ids []string
	for _, t := range r.Terminals {
		if t.FlushFailed() && t.ToolUseID != "" && hasRecord[t.ToolUseID] && !seen[t.ToolUseID] {
			seen[t.ToolUseID] = true
			ids = append(ids, t.ToolUseID)
		}
	}
	return ids
}

// NewestRun returns the run directory most recently written to, or "" when the
// store holds none.
//
// Most recently WRITTEN rather than most recently created, because a session's
// directory is created at its first tool call and appended to for as long as it
// runs: two overlapping sessions would otherwise be ordered by which started
// first rather than which just finished.
//
// It exists for callers that act without ever being told Claude Code's
// session id -- `recap pending`'s check at the start of a new prompt, and
// `digest`'s fallback when none was passed -- each of which only knows that
// whatever ran last is what finished.
//
// The modification time is returned with the name because "whatever ran last"
// is only the right answer when something ran at all. A caller that launched a
// child has to be able to tell a session that child produced from one that was
// already in the store, and the name alone cannot say.
func (s *Store) NewestRun() (string, time.Time, error) {
	names, err := s.Runs()
	if err != nil {
		return "", time.Time{}, err
	}
	var newest string
	var newestAt time.Time
	for _, name := range names {
		// The records file rather than the directory: a directory's mtime moves
		// when a child is created, which happens once, while the records file
		// is appended to for the life of the session.
		info, err := os.Stat(filepath.Join(s.root, DirRuns, name, FileRecords))
		if err != nil {
			continue
		}
		if newest == "" || info.ModTime().After(newestAt) {
			newest, newestAt = name, info.ModTime()
		}
	}
	return newest, newestAt, nil
}
