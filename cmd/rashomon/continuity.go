package main

import (
	"errors"
	"io"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/digest"
	"github.com/altrace-dev-role/rashomon/internal/directive"
	"github.com/altrace-dev-role/rashomon/internal/harness"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/hookio"
	"github.com/altrace-dev-role/rashomon/internal/intent"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/steer/render"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// continuityCap is the largest transcript a start or a prompt reads,
// 256 MiB (mgr ruling 11-02): each reads it once, forward, a line at a
// time. 37a15912, two days and 14 compactions, is 39.8 MB.
const continuityCap = 256 << 20

// readAt is the compaction reader's one pass (directive.ReadAt): the
// standing directives and the last compact_boundary together, so no start
// and no prompt reads a transcript twice. A variable so a test can stand in
// for it whole: the test transcripts carry no origin key, which the real
// pass refuses (directive.ErrNoMark).
var readAt = directive.ReadAt

// readerFor is the pass this session's start or prompt reads its transcript
// with: readAt, and under the person's opt-in to a session nobody watches
// (headlessOptIn, the Headless of steerEnv) directive.ReadAtHeadless, which
// reads a claude -p or Agent SDK transcript by its caller's prompts. Such a
// client writes no origin key, so readAt answers it directive.ErrNoMark and
// a compaction there restored nothing. Without the opt-in the pass and its
// answer are readAt's, unchanged.
func readerFor(id harness.Identity, st *store.Store) func(string, int64) (directive.Reading, error) {
	if headlessOptIn(id, st.Root()) {
		return directive.ReadAtHeadless
	}
	return readAt
}

// printStart is probe start's one write to stdout: the continuity briefing
// at a compaction (printContinuity), else the project brief (printBrief),
// its lead joined by the line that says why a compaction restored nothing,
// when there is one (unreadLine).
func printStart(args []string, payload *hookio.Payload, st *store.Store, lead string, id harness.Identity, stdout io.Writer) {
	printed, unread := printContinuity(args, payload, st, lead, id, stdout)
	if printed {
		return
	}
	if unread != "" {
		lead = strings.TrimPrefix(lead+"\n"+unread, "\n")
	}
	printBrief(args, payload, st, lead, stdout)
}

// printContinuity is probe start's print at a compaction (card COMPACT-SLOT1,
// tech 4.2.4 :1255): the continuity briefing, the person's words the last
// compaction removed (directive.Briefing), as SessionStart's
// additionalContext with its mirror to the person, lead, the plugin route's
// consent line, opening the mirror. It reports whether it printed; when it
// did not, the brief prints as before (printBrief, which at compact is the
// lead alone, and at resume the resume line), and the second result is the
// line the brief's lead then carries (unreadLine), or "".
//   - Only at source compact, on a transcript at most continuityCap; at
//     source resume, whose channel is closed, a briefing owed is armed for
//     the session's next prompt (ArmBriefing, resumeBriefing; D-c) and
//     nothing is read or printed.
//   - The compaction the briefing is for is the reader's Cut, not the
//     transcript's last compact_boundary: Claude Code writes the row only after
//     its start hooks have run, so at a session's first compaction there is
//     none, and at a later one the last row is the compaction before's
//     (CMP1). The Cut is the end of the transcript, keyed by the last kept
//     record's uuid, or the last row when nothing was said or answered after
//     it. One given under that key already is not given again (owedFor, D-b).
//   - The words and the cut are read here, at delivery, in one pass
//     (readAt), and the words are never stored: the steer line holds each
//     quote's keyed digest (intent.SaidDigest) and byte length (D160, D-a).
//     A pass that fails briefs nothing, and the person is told why
//     (unreadLine, P8). A pass that lost the start of the chain to a line it
//     could not read (Partial) briefs what it has, and the person is told that
//     some may be missing (partNotice); the agent is not.
//   - Route decides as for any note: the compact row's gate (P-TRU-1),
//     consent, the steer switch, the holdout, attendance and arm off, whose
//     line it logs and whose print it withholds.
func printContinuity(args []string, payload *hookio.Payload, st *store.Store, lead string, id harness.Identity, stdout io.Writer) (bool, string) {
	if len(args) == 0 || args[0] != store.PhaseStart || payload == nil {
		return false, ""
	}
	var source, sessionID, cwd, transcript, mode string
	err := payload.Strs(hookio.Into(hookio.Source, &source), hookio.Into(hookio.SessionID, &sessionID), hookio.Into(hookio.CWD, &cwd),
		hookio.Into(hookio.TranscriptPath, &transcript), hookio.Into(hookio.PermissionMode, &mode))
	if err != nil || source != "compact" && source != "resume" || sessionID == "" || cwd == "" || transcript == "" {
		return false, ""
	}
	if source == "resume" {
		if _, ok := owedBoundary(st, sessionID, transcript); !ok {
			return false, ""
		}
		_ = st.ArmBriefing(sessionID) // a failed arm is a briefing not given, as before D-c
		return false, ""
	}
	rd, err := readerFor(id, st)(transcript, continuityCap)
	if err != nil {
		return false, unreadLine(st, id, err, sessionID, cwd, mode, source)
	}
	ds := rd.Quotable()
	if rd.Cut.UUID == "" || len(ds) == 0 {
		if rd.Partial {
			return false, unreadLine(st, id, errPartRead, sessionID, cwd, mode, source)
		}
		return false, ""
	}
	b, ok := owedFor(st, sessionID, rd.Cut, nil)
	if !ok {
		return false, ""
	}
	run, err := digest.ReadRun(st, sessionID)
	if err != nil {
		return false, ""
	}
	f, ok := briefingOf(st, ds, b, run.LastSeq())
	if !ok {
		return false, ""
	}
	ctx := startContext(st, run, id, sessionID, cwd, mode, source)
	out := steer.Route(&ctx, []steer.Finding{f})
	// The line is durable before the briefing prints (REC-34); a failed
	// flush prints nothing.
	if err := st.Flush(); err != nil || out == (steer.Output{}) {
		return false, ""
	}
	if rd.Partial && out.AdditionalContext != "" { // not in the holdout, which prints no briefing
		out.SystemMessage = strings.TrimPrefix(out.SystemMessage+"\n"+partNotice, "\n")
	}
	switch {
	case lead == "":
	case out.SystemMessage == "":
		out.SystemMessage = lead
	default:
		out.SystemMessage = lead + "\n" + out.SystemMessage
	}
	// Route withheld any channel the client cannot carry, so an error here
	// is a contract break: print nothing.
	p, err := out.MarshalFor(string(steer.EventSessionStart), ctx.Client)
	if err != nil || p == nil {
		return false, ""
	}
	_, _ = stdout.Write(p)
	return true, ""
}

// startContext is the steer Context a compact start routes on: the run's
// session at cwd, the steer env, the preflight spec and the line's project,
// as a post's.
func startContext(st *store.Store, run *store.Run, id harness.Identity, sessionID, cwd, mode, source string) steer.Context {
	env := steerEnv(id, time.Now(), st.Root())
	sp := preflightSpec(st, run, cwd, env.ProjectDir, env.ManagedDir)
	// The line's project follows the record scope as a post's does: the
	// cwd's project key where the scope keeps it (v5), "" at v4.
	project := ""
	if hook.PromptRecordScope(st) == store.RecordScopeV5 {
		project = baseline.Key(cwd)
	}
	return hook.StartContextAt(st, sp, sessionID, cwd, project, mode, source, env)
}

// unreadLead is the P8 line up to its reason (CTX-COMPACT1 10b, the PM's
// words): shown to the person, not sent to the agent.
const unreadLead = render.AsidePrefix + "rashomon restored none of your lasting instructions after this compaction, because "

// partNotice is the line a compact start shows the person after the briefing's
// mirror when the pass read only the later part of the chain
// (directive.Reading.Partial).
const partNotice = render.AsidePrefix + "rashomon could not read part of this session's transcript, so instructions you gave before that part may be missing here."

// errPartRead is unreadLine's reason for a pass that read only the later part
// of the chain and found nothing lasting in it.
var errPartRead = errors.New("part of the transcript was not read")

// unreadLine is the line a compact start shows the person beside the lead
// when its one pass over the transcript failed (P8): why nothing was
// restored, and nothing to the agent or the steer log. It is "" unless a
// briefing would have printed here (steer.Probe on unreadProbe), so the
// compact row's gate, consent, the steer switch, the holdout, attendance
// and arm off decide for it as for the briefing, and no one is told of a
// briefing they would not have had.
func unreadLine(st *store.Store, id harness.Identity, readErr error, sessionID, cwd, mode, source string) string {
	run, err := digest.ReadRun(st, sessionID)
	if err != nil {
		return ""
	}
	f, ok := unreadProbe(st, run.LastSeq())
	if !ok {
		return ""
	}
	ctx := startContext(st, run, id, sessionID, cwd, mode, source)
	if !steer.Probe(&ctx, []steer.Finding{f}) {
		return ""
	}
	switch {
	case errors.Is(readErr, directive.ErrTooLarge):
		return unreadLead + "this session's transcript is over 256 MiB and it reads none that large."
	case errors.Is(readErr, directive.ErrNoMark):
		return unreadLead + "this session's transcript has no records in the form it reads."
	case errors.Is(readErr, errPartRead):
		return unreadLead + "it could not read part of this session's transcript and found none in the rest."
	}
	return unreadLead + "it could not read this session's transcript."
}

// unreadProbe is the finding unreadLine probes with: a briefing as a
// compact start routes one, one directive before a boundary no transcript
// names. The probe logs no line, so the boundary is never given, and the
// words never leave this process.
func unreadProbe(st *store.Store, afterSeq int64) (steer.Finding, bool) {
	ds := []directive.Directive{{Kind: directive.KindDirective, Said: "run the tests before each commit", Line: 1}}
	return briefingOf(st, ds, directive.Boundary{UUID: "rashomon-unread-probe", Line: 2}, afterSeq)
}

// owedBoundary is the transcript's last compact_boundary when the session's
// main agent has not been given its briefing (owedFor): one forward pass
// over a transcript at most continuityCap, reading no directive. The resume
// start arms on it, on the boundary's own uuid alone: a compact start that
// briefed this compaction keyed it by a record before the row, so the resume
// may arm for a briefing already given, and the armed prompt's full pass,
// which reads the window, makes the final check and prints nothing for it
// (CMP1). The compact start and the armed prompt take the boundary from
// their one readAt.
func owedBoundary(st *store.Store, sessionID, transcript string) (directive.Boundary, bool) {
	b, ok, err := directive.LastBoundary(transcript, continuityCap)
	if err != nil || !ok {
		return directive.Boundary{}, false
	}
	return owedFor(st, sessionID, b, nil)
}

// owedFor is b, and whether the session's main agent is still owed its
// briefing: the steer log holds none given for b's uuid or, when window is not
// nil, for any uuid of it, the records b's compaction removed
// (directive.GivenIn, D-b, CMP1).
func owedFor(st *store.Store, sessionID string, b directive.Boundary, window []string) (directive.Boundary, bool) {
	lines, _, _ := st.ReadSteer(sessionID)
	return b, !directive.GivenIn(lines, b.UUID, window, "")
}

// briefingOf is the briefing finding for ds before b, its record keyed
// under the store's key (intent.SaidDigest; D160, D-a).
func briefingOf(st *store.Store, ds []directive.Directive, b directive.Boundary, afterSeq int64) (steer.Finding, bool) {
	key := st.Key()
	return directive.Briefing(ds, b, func(w string) string { return intent.SaidDigest(key, w) }, afterSeq)
}

// resumeBriefing is the briefing a resumed session's start armed (D-c),
// for the prompt path to route beside its own notes: it takes the arm
// first, so of two prompts only one reads, in one pass (readAt), and
// whatever the route then decides, the arm is spent and later prompts pay
// one failed remove. A compaction given since the arm, under the boundary's
// uuid or a record of its window (the compact start's key, CMP1), or no quote
// before the boundary, is no briefing.
func resumeBriefing(st *store.Store, run *store.Run, id harness.Identity, sessionID, transcript string) (steer.Finding, bool) {
	if sessionID == "" || transcript == "" || !st.TakeBriefingArm(sessionID) {
		return steer.Finding{}, false
	}
	rd, err := readerFor(id, st)(transcript, continuityCap)
	ds := rd.Quotable()
	if err != nil || !rd.Found || len(ds) == 0 {
		return steer.Finding{}, false
	}
	b, ok := owedFor(st, sessionID, rd.Boundary, rd.Window)
	if !ok {
		return steer.Finding{}, false
	}
	return briefingOf(st, ds, b, run.LastSeq())
}
