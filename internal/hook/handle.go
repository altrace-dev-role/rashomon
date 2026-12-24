package hook

import (
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/fault"
	"github.com/altrace-dev-role/rashomon/internal/hookio"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// MaxPayloadBytes bounds how much of stdin is read.
//
// This is a panic-barrier concern, not a tidiness one. Go's response to
// exhausting memory is a runtime fatal error, which recover cannot catch and
// which exits 2 -- and exit 2 from a PreToolUse hook blocks the user's tool
// call. An unbounded read over an attacker-influenced tool_input is therefore
// a way to turn this recorder into an enforcer. hookio.Read enforces the
// limit; a refusal is recorded as payload_too_large.
//
// The limit bounds the bytes read, not the work done on them, and alone it
// does not close that path: 8 MiB of one-letter words is four million shell
// words, and lexed whole the shape of that one line allocated 4.5 GB and
// drove a hook to about 1.07 GB of RSS. Each reader of the line bounds its
// own work: the shape package stops lexing at its token bound (RES-9), keeps
// no more continuation offsets than that and reads ssh lines to the same
// bound, takes a plain word as a slice of the line, and decodes the command
// once per reader into a buffer of its size (RES-29); the leading-cd fold
// below stops at maxLeadingCd (RES-10). That is measured, not proved: on the
// sixteen 8 MiB line shapes TestRES29_ShapeOfEveryPathologicalLineIsBounded
// reads, no reader allocates more than five times the payload, and the hook
// entry stays within RES-29's 64 MiB of RSS on each, which
// cmd/rashomon's TestRES29_PathologicalInputsStayBounded pins (59.5 MiB at
// most over three runs, the here-document and the substitutions).
const MaxPayloadBytes = hookio.MaxPayloadBytes

// maxLeadingCd bounds the leading-cd fold in startDirectory: see
// shape.MaxLeadingCd, whose bound the masked-status walk shares.
const maxLeadingCd = shape.MaxLeadingCd

// LockWaitTotal is how long one invocation may wait for store locks, all of
// its appends together (store.Store.LimitLockWaits). The hook timeout is five
// seconds (install.Timeout), and three of them leave two for starting, the
// payload, the flush and exiting, which measure in milliseconds. It is at
// least one append's own two-second budget, so a declaration still waits its
// whole budget, and the terminal and coverage record after it share what is
// left rather than each waiting two more seconds, which could add up to six
// (perf-2). install.Timeout itself stays: an install written with any other
// value reads as edited by hand.
const LockWaitTotal = 3 * time.Second

// Handler captures one tool call and then closes it out.
//
// Capture and Close are separate because Close has to run on paths where
// Capture did not return normally. Once a declaration is on disk it must be
// followed by a terminal record on every exit this process controls, and a
// single function cannot promise that about its own panic.
//
// A Handler is for one invocation, used by one goroutine: Capture fills the
// fields Close reads, and its Store is deferred (Store.DeferDurability).
type Handler struct {
	st  *store.Store
	now func() time.Time

	// lockWaits is LockWaitTotal, which a test shortens.
	lockWaits time.Duration
	// capDecl is store.CapDeclaration, which a test replaces to hand the
	// store a record that skipped the caps, the one way to reach its degrade.
	capDecl func(*store.Declaration) bool

	// HarnessID, when non-empty, is stamped on the declaration as harness_id.
	// The caller sets it to "unknown" for an Unknown detection, which this
	// build records rather than stands down on (BRD-4 ruling, 2026-10-24: stand
	// down on positive foreign evidence only; Unknown is recorded and counted);
	// it stays null otherwise.
	HarnessID string

	sessionID string
	toolUseID string
	cwd       string
	opened    bool
	// declaredSeq is the seq the declaration landed at in the ordered stream
	// (store.DeclareSeq), 0 until it does; the overlay writer cites it.
	declaredSeq int64
	// withheld is set when a payload value was over its cap and left out of
	// the declaration (store.CapDeclaration); the call's coverage record
	// then carries record_oversize.
	withheld bool
	// labelRecovered is set when fileLabel recovered a panic. The label
	// then reads unknown, and Close names the panic in the coverage record.
	labelRecovered bool
}

// Writer is the version of the binary writing the records, stamped on every
// call record as writer, so a reader can tell which release wrote a record
// as well as which schema it follows. cmd/rashomon sets it from its
// build-time version before any hook runs; "dev" is an unreleased build.
var Writer = "dev"

// New builds a Handler. now is injectable so a test can pin the clock and
// compare two records byte for byte.
func New(st *store.Store, now func() time.Time) *Handler {
	return &Handler{st: st, now: now, lockWaits: LockWaitTotal, capDecl: store.CapDeclaration,
		sessionID: store.UnattributedSession}
}

// Capture reads one payload and writes the declaration.
func (h *Handler) Capture(in io.Reader) error {
	h.prologue()
	payload, err := hookio.Intake(in)
	if err != nil {
		if s, cwd, ok := refusedSession(err); ok {
			h.sessionID, h.cwd = s, cwd
		}
		return err
	}
	return h.capture(payload)
}

// CapturePayload is Capture for a caller that has already read and parsed
// its payload into a *hookio.Payload -- cmd/rashomon's host-guard check,
// which hands this the exact value internal/hostguard.EvaluateRaw built,
// so the already-decided bytes are never read, scanned or copied a second
// time. It shares the same lock-wait and fault-injection prologue Capture
// does; only the read in between is skipped.
func (h *Handler) CapturePayload(payload *hookio.Payload) error {
	h.prologue()
	return h.capture(payload)
}

// prologue is Capture and CapturePayload's shared setup, run first so that
// Close's appends share the deadline too: there is exactly one of this
// pair's lock-wait deadline and PointHookStart fault injection, which is
// what perf-2's and H-17's own mutants pin against -- a caller that reaches
// capture by any other route must still have run this exactly once.
func (h *Handler) prologue() {
	h.st.LimitLockWaits(h.lockWaits)
	fault.Inject(fault.PointHookStart)
}

// capture is Capture and CapturePayload's shared body, once each has its
// own *hookio.Payload in hand.
func (h *Handler) capture(payload *hookio.Payload) error {
	var p Payload
	if err := p.from(payload); err != nil {
		return err
	}

	// Attribute before anything else can fail. A fault after this point is
	// still recorded against the session that produced it; a payload too
	// malformed to name its session, or one that names none, goes to the
	// unattributed bucket. The second kind still gets its declaration: it is
	// the evidence that something other than a Claude Code session is running
	// these hooks, and the report counts it. Its post, by contrast, records
	// no execution -- see Post.Capture for why an outcome is the one thing a
	// sessionless payload cannot be trusted to carry.
	h.sessionID = attribute(p.SessionID)
	h.withheld = len(p.SessionID) > store.MaxIDBytes
	h.toolUseID = store.CapID(p.ToolUseID)
	h.cwd = p.CWD

	fault.Inject(fault.PointHookParsed)

	decl := store.Declaration{
		Type:           store.TypeDeclaration,
		SchemaVersion:  store.SchemaVersion,
		RecordedAtMS:   h.now().UnixMilli(),
		ToolUseID:      p.ToolUseID,
		SessionID:      h.sessionID,
		PromptID:       nilIfEmpty(p.PromptID),
		AgentID:        nilIfEmpty(p.AgentID),
		AgentType:      nilIfEmpty(p.AgentType),
		TranscriptPath: p.TranscriptPath,
		PermissionMode: p.PermissionMode,
		ToolName:       p.ToolName,
		RulesVersion:   shape.RulesVersion,
	}
	// The cwd is resolved once (baseline.Resolve) and shared: the project key
	// below walks up from it, and Locate digests it as the run's location when
	// no cd step moves the line away from it. own is the directory the call
	// names for itself, where locate reads one.
	physical := baseline.Resolve(p.CWD)
	var own string
	// One read of the line serves the location and start_shown: the fold's
	// steps (dirs.Leading) are what startShown enters. The declaration's
	// runner group is that read's, and only its runner digest's words are as
	// written (shape.DeriveDeclared), taken from the same read.
	derived, _, dirs := shape.DeriveDeclared(p.ToolName, p.ToolInput, h.st.Key())
	decl.Shape, decl.CWDDigest, decl.LocationUnread, own = locateIn(h.st.Key(), derived, dirs, p.CWD, physical)
	decl.StartShown = shape.StartShownApplies(decl.Shape.RunnerKind) && startShown(p.CWD, dirs)
	decl.Launch = decl.Shape.Launch
	decl.Probe = decl.Shape.Probe
	decl.Writer = Writer
	decl.HarnessID = nilIfEmpty(h.HarnessID)
	// Hostnames are metadata and are stored verbatim, because the report
	// lists them and forget --host matches them by the name as written. The
	// one other value from tool_input the record keeps is the path a
	// file-changing tool names (DeclaredPath, below), and shape is still the
	// only package that reads inside it.
	decl.Hosts, decl.SSHHosts = shape.Hosts(p.ToolName, p.ToolInput)
	// Where the call ran and what file it changes: the cwd as the harness
	// said it, the project key of the repository the call ran in (project:
	// the one key every layer shares, symlinks resolved, then the nearest
	// .git, else the directory itself), and the path an Edit, Write,
	// MultiEdit or NotebookEdit input names, as written. Key answers "" for
	// an empty cwd, so a payload without one, which names no directory of
	// its own, leaves both null. The record-scope gate below withholds all
	// three unless the consent on file says v5, and the caps bound them.
	decl.CWD = nilIfEmpty(p.CWD)
	decl.FilePath = shape.DeclaredPath(p.ToolName, p.ToolInput)
	// declared is that path for the overlay writer, which the gate and the
	// caps below may withhold from the record but never from the writer.
	declared := decl.FilePath
	decl.Project = nilIfEmpty(project(p.CWD, physical, own, decl.FilePath))
	// The files a Bash call's line may write, and whether they are all of
	// them (shape.WrittenPaths): null and complete for any other tool, which
	// names its one path in file_path. The gate and the caps below withhold
	// the list as they do the paths above, and set complete false then.
	written, complete := shape.WrittenPaths(p.ToolName, p.ToolInput)
	decl.WrittenPaths, decl.WrittenPathsComplete = written, &complete

	// The label is computed on every declaration, and attached only to a
	// record whose schema carries the field.
	//
	// Computed unconditionally on purpose: the recover inside fileLabel runs
	// on every call, so the path H-46 exercises is the path that runs in the
	// field, not one that only wakes up when the schema moves.
	//
	// Written unconditionally now. The Phase B reservation declares
	// file_label in the record and in docs/store-schema.json, where it is
	// permitted at every version and required only at schema 3, so there is
	// no longer a version to gate on: the field is always present, and this
	// decides whether it is null or a label.
	label, recovered := fileLabel(p.ToolName, p.ToolInput)
	if label != "" {
		decl.FileLabel = &label
	}
	h.labelRecovered = recovered
	// Whether the call names the store root (D173b), from the raw input
	// before the gate below withholds the paths: the bit is kept at every
	// scope, so the trust drop reads it where the paths are not recorded.
	decl.StoreNamed = rootNamed(p.ToolInput, h.st.Root())
	// What the file a Write replaces counts for each edit mark, where the
	// person turned the marks on (marksBefore; PF-PG12): counts and no text,
	// kept at every scope as the execution's marks are.
	decl.EditMarksBefore, decl.EditMarksBeforeWithheld = marksBefore(h.st, p.ToolName, p.CWD, declared)
	// The record-scope gate, after every field is filled and before the
	// caps: a content field the consent on file does not cover is left out
	// and reads no_consent (store.GateDeclaration), never oversize. The
	// overlay writer below takes the same read of the scope.
	scope := recordScope(h.st)
	store.GateDeclaration(&decl, scope)
	// The caps: a value over its cap is left out of the record rather than
	// cut, and said so on the coverage record (REC-52), so no payload inside
	// the intake limit can make a record the store would refuse.
	if h.capDecl(&decl) {
		h.withheld = true
	}

	fault.Inject(fault.PointStoreWrite)

	seq, err := h.st.DeclareSeq(decl)
	if err := landed(err, &h.withheld); err != nil {
		return err
	}
	h.opened, h.declaredSeq = true, seq
	// Rule 9's before-call table (item 10), for a line that names a runner,
	// and for every line the shape reads as a wrapper's launch: its post
	// compares it with the table it takes when the run ended. The word the
	// two give is read beside an after_run (item 11a2, verify's afterRunOf)
	// and, for a green run whose tree moved before it, by the check by file
	// state's vouch (verify's vouchOf), which a wrapper's call with no word
	// never earns: so a wrapper's line with no after_run walks too. At record
	// scope v5 only, as the post's table is (TREEGATE1).
	if scope == store.RecordScopeV5 && (decl.Shape.RunnerDigest != nil ||
		shape.WrapperRun(p.ToolName, decl.Shape.HookLaunch(), decl.Shape.RunnerDigest, decl.Shape.StatusMasked, decl.Shape.VerbClass)) {
		takePreTable(h.st, h.sessionID, p.ToolUseID, p.CWD, h.now)
	}

	fault.Inject(fault.PointHookAfterDeclaration)
	h.writeOverlay(&p, declared, scope == store.RecordScopeV5)
	return nil
}

// recordScope is the record scope st's root marker names
// (store.RecordScopeMarker), read on every call, which is one small file and
// never consent.json. Its error is dropped: it only says why the scope is
// v4, and v4 is the scope that withholds.
func recordScope(st *store.Store) string {
	scope, _ := store.RecordScopeMarker(st.Root())
	return scope
}

// Close writes the terminal record for a captured declaration and the coverage
// record for this invocation. It is called on every path Capture can leave by,
// including a recovered panic.
//
// sig reports signal delivery. SIGTERM is what a hook timeout cancellation
// delivers and it is catchable, so it is a controlled exit and gets a terminal
// record. SIGKILL is not catchable: nothing runs, no terminal record appears,
// and that absence is what the end-of-run probe reads as an unterminated entry.
func (h *Handler) Close(sig *Signals, captureErr error) {
	outcome, reason := store.OutcomeOK, ""
	switch {
	case sig.Delivered():
		outcome, reason = store.OutcomeSignal, store.ReasonTerminatedBySignal
	case captureErr != nil:
		outcome, reason = store.OutcomeError, closeReason(captureErr)
	}

	// A terminal closes a declaration that landed, whatever its id. It is also
	// written when the declaration itself could not be written for want of the
	// lock: it then carries the only trace of that tool_use_id, and goes
	// straight to the spill file -- the ordered stream's lock has already cost
	// its full budget once, and a second wait would push the handler past the
	// hook timeout.
	if h.opened || (h.toolUseID != "" && reason == store.ReasonLockTimeout) {
		// A call record, at its declaration's version: a reader that skips
		// the one must skip the other (store.SessionSchemaVersion).
		term := store.Terminal{
			Type:          store.TypeTerminal,
			SchemaVersion: store.SchemaVersion,
			RecordedAtMS:  h.now().UnixMilli(),
			ToolUseID:     h.toolUseID,
			SessionID:     h.sessionID,
			Outcome:       outcome,
			Reason:        nilIfEmpty(reason),
			TerminalV5:    store.TerminalV5{Writer: Writer},
		}
		var err error
		if reason == store.ReasonLockTimeout {
			err = h.st.SpillTerminal(term)
		} else {
			err = h.st.AppendTerminal(term)
		}
		// A call whose terminal did not land must not be covered by a
		// verified record: the reason was fixed before this write, and the
		// end probe finds the declaration unterminated only if the session
		// ever ends. A reason already set says unverified on its own.
		if err != nil && reason == "" {
			reason = store.ReasonInternalError
		}
	}

	if reason == "" && h.withheld {
		reason = store.ReasonRecordOversize
	}
	// A panic recovered inside the label derivation cost the label and not
	// the call, so the terminal above stays ok; the coverage record is where
	// it is named, unless something that cost more already is. BuildCoverage
	// is given reason, not a pre-substituted one, so it gets the chance to
	// resolve hook_entry_absent and the rest first; recovered_panic only
	// takes the record's empty slot, never one BuildCoverage already filled.
	cov := BuildCoverage(h.st, h.sessionID, store.PhaseCall, reason, h.cwd, h.now())
	if cov.Reason == nil && h.labelRecovered {
		cov.Reason = nilIfEmpty(store.ReasonRecoveredPanic)
		cov.State = store.StateUnverified
	}
	// A call-phase coverage record that cannot be written is read as its
	// absence: the report counts calls against their coverage (H-10), and a
	// call with none never reads as covered.
	_ = h.st.AppendCoverage(cov)
}

// Locate is a call's shape and its location, the cwd digest the hook
// records: Capture's, and what a test that builds records the way the hook
// does calls. One reading of the command, shape.DeriveDeclared, gives the
// shape, its runner digest's words as written, and the leading cd steps, so
// the line is not decoded and tokenized a second time for them. The location
// is one of three:
//
//   - the leading steps LeadingDirectory reads, folded onto the payload's cwd
//     (startDirectory), `~` expanded with the hook's own home;
//   - for steps the program search steps over and LeadingDirectory does not
//     read, shape.UnreadCWDDigest of the payload's cwd and the steps, a
//     location no read directory's digest equals;
//   - "", unknown, where there is no payload cwd to resolve a relative step
//     against or to key unread steps on (keyed on the steps alone, one line
//     run in two projects would be one location), or past maxLeadingCd read
//     steps.
//
// The third result is true exactly where the location is the second of
// these: the leading steps are ones the fold does not read (location_unread,
// 5.14b), with or without a payload cwd to key them on. The digest cannot say
// it, since a keyed digest is all the record holds and the report has no key;
// a fold past maxLeadingCd read steps is a cut one, whose steps were read, and
// is not it.
//
// With no steps it is the payload's cwd. Either way the directory is digested
// as it is on disk (physicalDir), so a project reached through a symlink has
// one location, the declared gate's.
func Locate(key []byte, toolName string, toolInput json.RawMessage, cwd string) (shape.Shape, string, bool) {
	s, digest, unread, _ := locate(key, toolName, toolInput, cwd, baseline.Resolve(cwd))
	return s, digest, unread
}

// locate is Locate given physical, baseline.Resolve(cwd), which the caller has
// already made: a line with no cd step starts in cwd and uses it as it is, and
// only a fold resolves its own directory.
//
// The fourth result, own, is the directory the line names for itself, as it
// is on disk, for its project (card PROJECT-RESOLVE1): the fold's, carried on
// to a `git -C DIR` that is its first command past the fold (shape.Dirs.GitC),
// where git runs. "" where the line names none, where the fold is unread or
// unknown, and where the line may move on to a second directory
// (shape.Dirs.Later): two roots in one line are not one project.
func locate(key []byte, toolName string, toolInput json.RawMessage, cwd, physical string) (shape.Shape, string, bool, string) {
	s, _, d := shape.DeriveDeclared(toolName, toolInput, key)
	return locateIn(key, s, d, cwd, physical)
}

// locateIn is locate past its read of the line: s and d are
// shape.DeriveDeclared's, which Capture makes once and also hands to
// startShown, so the line is read no more often than that (RES-9).
func locateIn(key []byte, s shape.Shape, d shape.Dirs, cwd, physical string) (shape.Shape, string, bool, string) {
	dirs, unread := d.Leading, d.Unread
	if unread != "" {
		if cwd == "" {
			return s, "", true, ""
		}
		return s, shape.UnreadCWDDigest(key, cwd, unread), true, ""
	}
	if len(dirs) == 0 {
		return s, shape.CWDDigest(key, physical), false, ownDir(physical, d)
	}
	start := physicalDir(startDirectory(cwd, dirs))
	return s, shape.CWDDigest(key, start), false, ownDir(start, d)
}

// ownDir is locate's own: from start, the directory the line starts in as it
// is on disk, the directory the line names for itself.
func ownDir(start string, d shape.Dirs) string {
	switch {
	case d.Later || start == "":
		return ""
	case d.GitC != "":
		return physicalDir(startDirectory(start, []string{d.GitC}))
	case len(d.Leading) > 0:
		return start
	}
	return ""
}

// project is the call's project key: the repository the call ran in where
// the call names a directory of its own inside one -- own (locate), else the
// directory of a file tool's absolute path -- and the cwd's key otherwise.
// A directory of its own under no .git keeps the cwd's key when it is inside
// the cwd, and gets no key at all when it is outside (B305: `cd /tmp/fixture
// && go test ./...` from repository a was counted as a's test run), whether
// the call is a Bash line or a file tool: one write, one project. Only a
// repository found there is taken over where the cwd is, never a directory
// on a guess. Without it, `cd ~/src/b && go test ./...` run from repository
// a, or from the home, recorded a while its location folded onto b, so b's
// declared gate, located under the project root, never met the run.
//
// own is already as it is on disk. A file's directory may not be on disk
// yet (a Write makes it), so it is read at its nearest directory that is
// (existingDir), resolved: the key is the one every layer compares, never a
// second spelling of one repository.
//
// The key costs a call only the steps it has to read (RES-28): a file at or
// under the cwd, as the payload spells it (spelled) or as it is on disk, is
// read from the cwd down to its directory (underCWD), and the cwd's own key,
// which KeyOf has walked, answers from there up, so nothing is resolved;
// any other path is resolved once, at its nearest directory on disk, and
// walked up to the first .git, or to the cwd (walkUp).
func project(spelled, physical, own string, path *string) string {
	cwd := baseline.KeyOf(physical)
	if own != "" {
		if key, ok := walkUp(own, physical, cwd); ok {
			return key
		}
		// A directory not on disk proves nothing: the cd fails and the line
		// runs nowhere new, so it keeps the cwd's key.
		if fi, err := os.Stat(own); err == nil && fi.IsDir() {
			return ""
		}
	} else if path != nil && filepath.IsAbs(*path) {
		dir := filepath.Dir(*path)
		if key, ok := underCWD(dir, spelled, physical, cwd); ok {
			return key
		}
		if d, err := evalSymlinks(existingDir(dir)); err == nil {
			key, _ := walkUp(d, physical, cwd)
			return key
		}
	}
	return cwd
}

// walkUp is the project of d, a directory as it is on disk: the nearest
// directory at or above it that holds a .git, or cwd, the cwd's key, where
// the walk reaches physical or cwd first, since KeyOf has walked from there;
// "" and false where it reaches the root with neither, so d is outside the
// cwd and under no .git. It stops at the first .git.
func walkUp(d, physical, cwd string) (string, bool) {
	for {
		if d == physical || d == cwd {
			return cwd, true
		}
		if _, err := os.Lstat(filepath.Join(d, ".git")); err == nil {
			return d, true
		}
		up := filepath.Dir(d)
		if up == d {
			return "", false
		}
		d = up
	}
}

// underCWD is the project of dir, a file's directory as the call spells it,
// where dir is at or under the cwd, as spelled or as it is on disk: the
// deepest directory from the cwd down to dir that holds a .git, on disk
// (physical's spelling), else cwd, the cwd's key. Each step is a prefix of
// dir, so only a step's .git path is built, and the walk ends at the first
// step not on disk (a Write makes it) or not a directory. false where dir is
// not under the cwd, the cwd is the root, or a step is a symlink, whose
// target may be another repository: that path is resolved (project).
func underCWD(dir, spelled, physical, cwd string) (string, bool) {
	base := ""
	for _, c := range [...]string{physical, spelled} {
		if c = filepath.Clean(c); len(c) > 1 && strings.HasPrefix(dir, c) && (len(dir) == len(c) || os.IsPathSeparator(dir[len(c)])) {
			base = c
			break
		}
	}
	if base == "" {
		return "", false
	}
	nearest := ""
	for i := len(base) + 1; i <= len(dir); i++ {
		if i < len(dir) && !os.IsPathSeparator(dir[i]) {
			continue
		}
		step := dir[:i]
		fi, err := os.Lstat(step)
		if err == nil && fi.Mode()&fs.ModeSymlink != 0 {
			return "", false
		}
		if err != nil || !fi.IsDir() {
			break
		}
		if _, err := os.Lstat(filepath.Join(step, ".git")); err == nil {
			nearest = step
		}
	}
	if nearest == "" {
		return cwd, true
	}
	return physical + nearest[len(base):], true
}

// existingDir is the nearest directory at or above d, a clean absolute path,
// that is on disk: d, else the parent of the first of its prefixes from the
// root that is not. One Stat for a directory on disk, and one per step from
// the root for one a Write is about to make; each step is a prefix of d.
func existingDir(d string) string {
	if _, err := os.Stat(d); err == nil {
		return d
	}
	root := len(filepath.VolumeName(d)) + 1
	last := d[:root]
	for i := root; i < len(d); i++ {
		if !os.IsPathSeparator(d[i]) {
			continue
		}
		if _, err := os.Stat(d[:i]); err != nil {
			return last
		}
		last = d[:i]
	}
	return last
}

// evalSymlinks is filepath.EvalSymlinks; a test that pins the fold's rules
// across hosts replaces it, since what /tmp resolves to is the host's.
var evalSymlinks = filepath.EvalSymlinks

// physicalDir is dir as it is on disk: symlinks resolved, the one form a
// declared gate's location and a run's are both digested in (a gate's root is
// the project key, which baseline.Key resolves; a run's directory came from
// the payload as spelled, and under a symlink or macOS's /tmp and /var the two
// never matched, CWD-SYMLINK1). One filepath.EvalSymlinks, and none for an
// unknown directory. A directory that does not resolve (not on disk, or not
// readable) keeps its spelling, so an unresolvable location is still one value
// per spelling. Only the digest of the result is ever recorded, never the
// path, so the record scope is untouched.
func physicalDir(dir string) string {
	if dir == "" {
		return ""
	}
	if resolved, err := evalSymlinks(dir); err == nil {
		return resolved
	}
	return dir
}

// startDirectory is the directory a call's command starts in: the payload's
// cwd, which is the shell's directory before the line runs, with the targets
// of the line's leading plain `cd DIR &&` steps (shape.LeadingDirectory's
// own answer, dirs) folded onto it. An absolute target replaces the
// directory and a relative one joins it. Without it the first
// `cd /repo/web && go test ./...` is keyed on /repo and every repeat on
// /repo/web, although all of them ran in web. A relative target with no
// directory to resolve it against is not known, and the directory stays
// empty until an absolute target names one.
//
// `~` and `~/...` are the home, an absolute target: the hook's own home
// (os.UserHomeDir), never the line's environment, which the hook does not
// see. Claude Code's Bash tool keeps only the working directory from one call
// to the next, not the environment, so no earlier call's export reaches a
// later `cd ~`; on the same line, `HOME=x cd ~` is a step LeadingDirectory
// refuses, and an export before the cd ends the leading run. A sandboxed tool
// whose environment differs from the hook process's is the case this does
// not see. The home is only an input to CWDDigest: no path is written. With
// no home to expand it with, the directory is not known.
//
// CDPATH is not seen either, and for the same reason: a relative target
// `cd web` is looked for under each CDPATH entry before the working
// directory, and the shell's environment is not the hook's, so the fold
// joins it to the cwd as if CDPATH were unset. The fold is lexical:
// filepath.Join cleans `..` without looking at the disk, which is how the
// shell's default `cd -L` reads it. A physical cwd (`cd -P`, or a payload cwd
// already resolved through a symlink) names another directory for `cd
// link/..` than the one the fold reaches, and the hook cannot tell the two
// apart; the fold's result is resolved afterwards (physicalDir), so the
// digest is one value per physical directory, never a path.
//
// rules_version, written on every declaration and execution (shape.RulesVersion,
// set where each is built), is not consulted here. verify reads an execution's
// to know whether its runner digest kept the verdict flags
// (shape.VerdictFlagsRulesVersion); no reader of the location branches on it.
//
// dirs, not toolName and toolInput: the caller already has
// shape.DeriveDeclared's Dirs.Leading, from the SAME read of the program search
// Derive makes for every other field of the shape. Decoding the command and
// tokenizing it again here, as a toolName/toolInput signature would need to
// call shape.LeadingDirectory on its own, was a second and a third reading
// of a line Hosts then reads once more -- the budget this package derives
// (RES-9) assumes three readings, not at least five; a line with a verdict
// flag gets none more, since shape.DeriveDeclared takes its runner digest's
// words as written from the same reading.
//
// Past maxLeadingCd steps the directory is not known, and is returned empty,
// which CWDDigest records as unknown: not the payload's cwd, which the cds
// moved away from, and not a fold stopped short of where the line ran.
func startDirectory(cwd string, dirs []string) string {
	if len(dirs) > maxLeadingCd {
		return ""
	}
	for _, dir := range dirs {
		switch {
		case dir == "~" || strings.HasPrefix(dir, "~/"):
			home, err := os.UserHomeDir()
			if err != nil || !filepath.IsAbs(home) {
				return ""
			}
			cwd = filepath.Join(home, dir[1:])
		case filepath.IsAbs(dir):
			cwd = filepath.Clean(dir)
		case cwd != "":
			cwd = filepath.Join(cwd, dir)
		}
	}
	return cwd
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// fileLabel derives the label under its own recover.
//
// The recover is inside this function, and therefore before the declaration is
// appended, for the reason H-46 names: a panic in labelling must cost the label
// and nothing else. Recovering further out -- in the barrier that wraps Capture
// -- would lose the record itself, and a missing declaration is a far worse
// answer than an unknown label.
//
// The empty string means the tool names no file and the record's field stays
// null. A panic means the label could not be derived: the label is then
// LabelUnknown and recovered is true. LabelUnknown alone cannot say so,
// because shape.Label also returns it for a path field that is absent,
// non-string or empty; recovered is what lets Close name the panic in the
// coverage record. No new label value carries it, because the report clamps any
// label outside shape.Labels() to unknown.
func fileLabel(toolName string, toolInput json.RawMessage) (label string, recovered bool) {
	defer func() {
		if v := recover(); v != nil {
			label, recovered = shape.LabelUnknown, true
		}
	}()
	fault.Inject(fault.PointLabel)
	return shape.Label(toolName, toolInput), false
}
