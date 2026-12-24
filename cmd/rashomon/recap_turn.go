package main

import (
	"encoding/json"
	"errors"
	"io"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/digest"
	"github.com/altrace-dev-role/rashomon/internal/fault"
	"github.com/altrace-dev-role/rashomon/internal/harness"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/install"
	"github.com/altrace-dev-role/rashomon/internal/recap"
	"github.com/altrace-dev-role/rashomon/internal/safe"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// recapStdinTimeout bounds how long cmdRecap waits for the Stop/StopFailure
// payload on stdin before giving up and proceeding as though none arrived.
//
// Not a flag, and not IsTerminal-based: H-104 fixed digest's own hang by
// requiring an explicit --stdin flag from the caller -- a promise that the
// pipe will close, which is fine for a command a person or a script invokes
// deliberately. This entry has no such caller-supplied promise to lean on:
// Claude Code always writes the Stop payload on stdin and this process
// cannot ask it to close the pipe, so unconditionally reading with a bounded
// TIME budget is the only option that is both always-correct on the healthy
// path and incapable of wedging the turn on a broken one. Three seconds
// leaves a wide margin inside the entry's own 10-second timeout
// (install.RecapTimeout) even after this command's own work, which
// digest.BenchmarkBuild measures at about 50 ms for a 3,500-call session and
// 300 ms for a 20,000-call one (Apple M3, measured 2026-10-13).
const recapStdinTimeout = 3 * time.Second

// recapPayload is the slice of the Stop/StopFailure hook payload this command
// reads. session_id is Claude Code's own, not a tool call's or a
// transcript's, and last_assistant_message is handed straight to
// digest.Build exactly as a --stdin cmdDigest invocation would -- never
// opened as a file, never echoed back (see internal/digest's package doc and
// report.AccountFromMessage). This command has its own reader
// (readRecapPayload) rather than reusing cmdDigest's readStdinLastMessage:
// that function is only ever safe to call behind --stdin's promise, and
// this entry has no equivalent flag to gate on -- see recapStdinTimeout.
type recapPayload struct {
	SessionID            string
	LastAssistantMessage string
	// LastMessageTail is the message's last 64 KiB when it was longer than
	// the head (readFinalMessage), kept for the comparator (RES-17, P-40).
	LastMessageTail string
	// Harness is H1's own slice of this same stdin read (readFinalMessage's
	// withHarness), and OK is false whenever recap had nothing usable to
	// decide from: a read error, a malformed or oversized payload, or the
	// recapStdinTimeout firing first. recapHostGuard treats !OK the same as
	// claudeHostGuard treats hookio.Read's own error -- never a stand-down,
	// see recapHostGuard's doc.
	Harness harnessSignal
	OK      bool
	// CWD keys the project index the Stop view reads and writes.
	// StopHookActive and PermissionMode are the continue's: a turn a Stop
	// hook already continued, and one nobody watches, is not continued
	// (continueOnce). All three are readFinalMessage's fields.
	CWD            string
	StopHookActive bool
	PermissionMode string
	// StopPromptID is a Stop's or StopFailure's prompt_id, the prompt whose
	// turn the event ends, which the digest builds; "" where the payload
	// names none, and on the catch-up's read, whose prompt_id is the new
	// prompt's (pendingPayload.PromptID), not the turn's.
	StopPromptID string
}

// readRecapPayload reads and parses stdin within a fixed budget, whatever
// stdin is and whatever it does.
//
// safe.Go, not a bare `go`: a panic on this goroutine cannot be recovered by
// its caller (internal/safe's own doc), and this command's entire contract
// is that it never produces a non-zero exit -- see cmdRecap.
//
// THE READER CAN OUTLIVE THIS CALL, AND IS ONLY BOUNDED BY THE PROCESS. When
// the timeout fires first, the goroutine is still blocked in Read, and
// nothing here can unblock it: a Read on a blocking pipe takes no deadline
// and cannot be cancelled. It lives until stdin delivers or closes, which for
// a pipe Claude Code never closes is until this process exits -- moments
// later, since cmdRecap is the whole of a short-lived hook process and calls
// this once. So call it only from such a process, once: a long-lived caller
// would keep one goroutine and its read buffer per stalled call. The result
// travels over a channel with room for it, never a variable the goroutine
// writes into, so once Read returns the goroutine sends without a receiver
// and ends (TestRubricCONC7_AbandonedStdinReadEndsWhenTheReadReturns); an
// unbuffered channel would hold it on that send for good.
func readRecapPayload(in io.Reader, timeout time.Duration) recapPayload {
	return readPayload(in, timeout, false).recapPayload
}

// readPayload is readRecapPayload's read, with the catch-up's prompt paths
// when withPrompt (readPendingPayload). The payload's prompt_id names the
// turn (StopPromptID) only without them.
func readPayload(in io.Reader, timeout time.Duration, withPrompt bool) pendingPayload {
	ch := make(chan pendingPayload, 1)
	safe.Go(func() {
		fm, ok := readFinalMessage(in, true, true, withPrompt)
		if !ok {
			ch <- pendingPayload{}
			return
		}
		p := pendingPayload{
			recapPayload: recapPayload{SessionID: fm.SessionID, LastAssistantMessage: fm.Message, LastMessageTail: fm.Tail,
				Harness: fm.Harness, OK: true, CWD: fm.CWD, StopHookActive: fm.StopHookActive,
				PermissionMode: fm.PermissionMode},
			Prompt: fm.Prompt, PromptCut: fm.PromptCut, PromptID: fm.PromptID,
		}
		if !withPrompt {
			p.StopPromptID = fm.PromptID
		}
		ch <- p
	}, nil)

	select {
	case r := <-ch:
		return r
	case <-time.After(timeout):
		return pendingPayload{}
	}
}

// recapPending reports whether this recap invocation is the UserPromptSubmit
// catch-up. A settings entry passes `pending --install <id>` and the plugin
// passes `pending`, so the word is looked for, not its position.
func recapPending(args []string) bool {
	for _, a := range args {
		if a == "pending" {
			return true
		}
	}
	return false
}

// cmdRecap handles one Stop or StopFailure invocation: read-only, printing
// at most one line, and never producing a hook error.
//
// It departs from hook/post/probe in one way beyond dispatch: those three
// exist to record and their contract is "never exit 2, whatever else goes
// wrong". This entry's contract is narrower still -- "never exit non-zero,
// and print nothing on any internal failure" -- because under exception-only
// notification a broken recap would be the only thing on screen, every turn
// (spec, "Mechanism, and the failure rule"). guarded() is therefore never
// used here: it exits 1 and writes to stderr, which is right for a command a
// person typed and wrong for this one.
func cmdRecap(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	// The body's error and panic are dropped on purpose: this entry prints
	// nothing on any internal failure (H-93), and recap writes no record whose
	// loss a reader would have to see. That includes a failure recap could not
	// record for status: RecordFailure returns it here, to be dropped by this
	// one rule rather than where it happened.
	_ = safe.Guard(func() error { return recapTurn(args, stdin, stdout, stderr) })
	return exitOK
}

// recapPaused is whether recording is paused, as checkPaused answers it for
// the hooks: a marker that is there and does not read is a pause, and a fault
// that is not the marker's is not one.
func recapPaused(root string) bool {
	paused, _, err := store.Paused(root)
	return paused || err != nil && store.MarkerUnreadable(root)
}

// markLive marks the event fired for the session and keeps the background
// task ends the new prompt states. prompt is nil
// but for `recap pending`. A prompt that is a background task's end
// notification keeps the end's closed fields before the prompt is cleared,
// whichever turn it arrives in and whether or not the catch-up speaks (card
// BG-OUTCOME phase 1); recapTurn's run read, after this, sees it.
func markLive(st *store.Store, event, sessionID string, prompt []byte, now time.Time) {
	markFired(st, sessionID, event)
	keepTaskEnds(st, sessionID, prompt, now)
}

// recapTurn is cmdRecap's body. An error it returns has already been recorded
// for status where it could be (recap.RecordFailure), or is the failure to
// record it; cmdRecap drops both.
func recapTurn(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	return recapTurnWith(liveStopRouter(), args, stdin, stdout, stderr)
}

// recapTurnWith is recapTurn with the router the Stop's continue goes through
// (stopRouter), which a test stands in for.
func recapTurnWith(router stopRouter, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	hook.IgnoreBrokenPipe()
	fault.Inject(fault.PointRecapStart)

	now := time.Now()
	// `recap pending` alone reads the new prompt, into a buffer zeroed when
	// this returns.
	pending := recapPending(args)
	var pp pendingPayload
	if pending {
		pp = readPendingPayload(stdin, recapStdinTimeout)
		defer clearPrompt(&pp)
	} else {
		pp.recapPayload = readRecapPayload(stdin, recapStdinTimeout)
	}
	payload := pp.recapPayload

	id, down := recapHostGuard(payload.Harness, payload.OK)
	if noteHarness(payload.SessionID, id, down) {
		return nil
	}

	root, err := store.DefaultRoot()
	if err != nil {
		return nil
	}
	// A paused store gets no checkpoint, no index, no recap.json write and no
	// line, and the turn is not continued: what was recorded before the pause
	// says nothing of the turn that ran under it.
	if recapPaused(root) {
		return nil
	}

	st, err := openStoreForRead()
	if errors.Is(err, store.ErrNoStore) {
		// A Stop firing before this machine has ever opened a store
		// cannot happen honestly -- SessionStart's own probe already
		// opens one -- and minting recap's bookkeeping file here to say
		// so would be the exact "creating something to say nothing
		// happened" mistake pause's own rule (Part 2) refuses. There is
		// also, genuinely, nothing to record a failure against: no
		// install.json means storeExists(root) is false and Claim/
		// RecordFailure are already a no-op against it.
		return nil
	}
	if err != nil {
		// A store that exists but could not be opened -- a malformed
		// install.key or install.json -- is exactly H-93's second case.
		// Unlike ErrNoStore, root DOES already hold a store here, so the
		// failure is recorded where status can show it.
		return recap.RecordFailure(root, now)
	}
	if standsDown(args, st, stderr) {
		return nil
	}
	markLive(st, recapEvent(args, payload.Harness.HookEventName), payload.SessionID, pp.Prompt, now)

	// `recap pending` runs on UserPromptSubmit, before the new prompt has
	// made a single call, so the newest turn in the store is the one that
	// just ended -- unless the prompt was taken into the running turn, which
	// the catch-up below checks by prompt_id. It speaks only when no recap
	// reached that turn: saying
	// No at a permission prompt interrupts the turn and Claude Code fires
	// no Stop after an interrupt, so without this a refused call -- the
	// case the line exists for -- could never be shown at all.
	if pending {
		// An interrupted turn has no final message; the payload's prompt
		// field is the NEW prompt's, which only the preflight below reads.
		payload.LastAssistantMessage, payload.LastMessageTail = "", ""
	}

	// A payload that names no session gets the digest that says so --
	// no_session_id, beside no_store -- and never a session found some
	// other way (H-107). This used to fall back to the newest run in the
	// store, on the reasoning that this process learns Claude Code's
	// session id only by being told it. That is true, and it is the
	// argument AGAINST guessing. Per Cursor's documentation -- nobody has
	// run Cursor against this recorder -- Cursor runs these hooks from
	// ~/.claude/settings.json and names a conversation_id where Claude
	// Code sends session_id, so on a machine that also runs Claude Code
	// the newest run is whichever Claude Code session wrote last. The line
	// described that session's turn, pointed at that session's report, and
	// claimed that turn in recap.json, so the real Stop for it then stayed
	// silent as a duplicate -- H-107 reproduces that with a payload of
	// that shape, without Cursor. A payload this process could not read
	// lands here too, for the same reason: an id it could not read is not
	// one it can look up.
	//
	// The catch-up goes through the same digest and stops at
	// recap.Turn, which answers false for a turn with no session id:
	// it speaks only for a turn it can show no Stop reached, and without
	// an id it can show nothing. Stating no_session_id is the Stop's job.
	//
	// The run is read once, for the digest and the Stop view (card 2.4 R2),
	// and the digest reads it first: it chooses the prompt, and build's
	// masking fields are written into the run before the view reads it.
	d := digest.Sessionless(now)
	var run *store.Run
	if payload.SessionID != "" {
		r, rerr := digest.ReadRun(st, payload.SessionID)
		if rerr != nil {
			return recap.RecordFailure(root, now)
		}
		built, derr := digest.BuildFrom(r, st, payload.SessionID, payload.StopPromptID, payload.LastAssistantMessage, now)
		if derr != nil {
			return recap.RecordFailure(root, now)
		}
		d, run = built, r
	}
	// The new prompt's preflight note and lesson, and what the last turn
	// end owes it (card GATE-INFER1, W5), routed and logged before the
	// catch-up decides, so a turn with nothing to catch up on still gets
	// them.
	var note steer.Output
	var client steer.Client
	var notes turnNotes
	unchecked := false
	if pending {
		note, client, unchecked, notes = promptNotes(st, run, &pp, root, d, id, now, args)
		// A prompt taken into the running turn (a peer message, a task
		// notification, text typed while busy) fires UserPromptSubmit with
		// that turn's prompt_id: the newest turn has not ended, and its own
		// Stop speaks for it (REC-MIDTURN1). A payload with no prompt_id
		// cannot tell, and keeps the catch-up (Turn is false for an empty
		// d.PromptID).
		unchecked = unchecked && pp.PromptID != d.PromptID
	}
	if pending && !unchecked {
		return printTurn(st, stdout, note, client, "", notes)
	}
	stop, serr := stopView(st, run, d, payload, pending, now, &pp.manifests)
	if serr != nil {
		// Route logged the note as delivered above: print it before the
		// error returns, or it never reaches the model and the next prompt
		// counts its paths as given earlier. A failed flush prints nothing.
		if note != (steer.Output{}) || notes.due() {
			_ = printTurn(st, stdout, note, client, "", notes)
		}
		return serr
	}

	// One line speaks (card ENDLINE1): the problem sentences, the done flag
	// and the state sentence, each where it holds, with the rule, platform
	// and conflict lines and the AutoSteer counts (recap.EndLine). So a
	// failure count also names the rule the turn matched and the package it
	// left unmet (STOP-PRECEDENCE1, RECALL-15). StopFailure's view reads no
	// platform graph (stopView), and there EndLine prints the sentences
	// alone, naming no rule (tech 2.2.11 condition 4).
	fromPlugin := recapFromPlugin(args)
	stop.continuedAt = stop.continuedSince(root, payload, d.PromptID)
	line, wantSpeak, clause, shownDone, digest := stop.endLine(d, fromPlugin)
	// Routed before the barrier, so its steer line is durable before stdout.
	cont := stop.continueOnce(router, st, payload, d.PromptID, id, now, fromPlugin)
	// The barrier before stdout (REC-34), and before Claim (D93): a line
	// printed over a checkpoint that is not durable would claim what the
	// record may not hold, so a failed Flush prints nothing, and it leaves
	// the prompt unclaimed, so a later Stop or the catch-up can still speak.
	if err := fault.Fail(fault.PointRecapFlush); err != nil {
		return err
	}
	if err := st.Flush(); err != nil {
		return err
	}
	// The channel-evidence read, at a Stop only: the checkpoint is durable
	// (the flush above returned), and the defer runs on every return below,
	// after the line has printed.
	if !pending && payload.Harness.HookEventName == install.EventStop {
		defer checkEvidence(st, payload.SessionID, payload.Harness.TranscriptPath)
	}
	if cont.out.StopContinue != "" {
		// The turn goes on, so its end line waits for the Stop that ends it.
		_ = recap.ClaimContinue(root, d.SessionID, d.PromptID, now, stop.view.Snap.Point.Seq, stop.owed, d.Declarations.Recorded > 0)
		return cont.print(router, stdout)
	}
	// Claim's own error is intentionally ignored: recap.json is
	// bookkeeping, not evidence, and a failure to persist it must cost at
	// most a future duplicate or a stale health timestamp, never a
	// missing line and never a hook error (see Claim's doc).
	speak, _ := recap.ClaimStop(root, d.SessionID, d.PromptID, now, wantSpeak, clause, stop.owed, stopMarks(shownDone, digest, !pending && stop.stops, stop.backed()), d.Declarations.Recorded > 0)
	stop.noticeSaid(st, d.SessionID, speak)
	if !speak {
		line = ""
	} else if pending {
		line = recap.PreviousTurn(line)
	}
	line = cont.after(line)
	if note != (steer.Output{}) || notes.wants(line) {
		return printTurn(nil, stdout, note, client, line, notes)
	}
	return printLine(root, line, stdout)
}

// printLine prints a turn's end line for the person, and nothing where there
// is no line or the measurement arm is off.
func printLine(root, line string, stdout io.Writer) error {
	if line == "" {
		return nil
	}

	b, merr := json.Marshal(map[string]string{"systemMessage": line})
	if merr != nil || armOff(root) {
		return nil
	}
	// Arm off returned above with the line decided and claimed as in every
	// arm, so only the print differs between the arms.
	//
	// The human channel: systemMessage in JSON on stdout, capped at
	// 10,000 characters by Claude Code itself. Plain stdout on a hook
	// goes to the debug log, which is why hook/post above write nothing
	// there at all -- this is the one entry that has something for a
	// human to read, and this JSON envelope is how it reaches them.
	_, _ = stdout.Write(b)
	return nil
}

// promptNotes is the catch-up's prompt half: one read of recap's
// bookkeeping (recap.Turn), whose owed note rides pp to preflightNote, then
// the note and the turn's spec note (noteTurnSpec). unchecked is Turn's
// pending answer: no recap reached the turn d chose. Where Turn saw a flagged
// Stop not yet taken, the take (recap.TakeUnverified) is written before the
// preflight answers it, keyed as the Stop that flagged it (ClaimTurn's
// d.SessionID); a prompt with none pays no second read (#279). A prompt the
// host framed (harness.Framed) takes the flagged Stop and is told nothing:
// the take comes first, so the verdict is not held for a later turn, which
// it would name as the wrong one. The flagged evidence counts as delivered
// only where the note printed is the done note (recap.NoteDelivered). The
// turn's once-per-session notices (promptTurnNotes) are read last: they read
// the index-over-cap flag the preflight note sets, and args (the invocation's
// own, which say whether it is the plugin's entry) for the line that the
// session's start was not seen.
func promptNotes(st *store.Store, run *store.Run, pp *pendingPayload, root string, d *digest.Digest, id harness.Identity, now time.Time, args []string) (steer.Output, steer.Client, bool, turnNotes) {
	unchecked, owed, flagged := recap.Turn(root, d.SessionID, d.PromptID)
	pp.owed = owed
	pp.framed, _ = harness.Framed(string(pp.Prompt), pp.PromptCut)
	pp.unverified = flagged && recap.TakeUnverified(root, d.SessionID) && !pp.framed
	proj := readPromptProject(st.Root(), run, pp.CWD)
	pp.projectKey = proj.key
	note, client := preflightNote(st, run, pp, proj, id, now)
	if pp.unverified && note.AdditionalContext != "" && note.AdditionalContext == pp.doneText {
		recap.NoteDelivered(root, d.SessionID)
	}
	noteTurnSpec(st, run, pp)
	return note, client, unchecked, promptTurnNotes(st, pp, root, args)
}

// recapFromPlugin reports whether this recap runs as the plugin's entry.
//
// Which origin is running decides which command the line can point
// at. The invocation says so first: only a settings entry's command
// line carries the --install marker (install.Spec.Command appends it;
// the plugin's hooks.json passes plain ["recap"]), so a marked
// invocation is the settings origin even when the binary it names
// sits inside a plugin directory -- which is exactly where a settings
// install made with the plugin's own binary puts it, and asking only
// where the executable lives would send that user to a slash command
// no loaded plugin provides. This is the same precedence coverage's
// Resolve gives the settings entry over PluginPresent. Only an
// unmarked invocation asks where it is running from, and it asks
// PluginFires, not PluginPresent: a plugin whose Stop entry was hand
// edited reads absent in coverage, but it is loaded and ran this, so
// its slash command exists. An error there reads as "not the
// plugin", which points at the CLI: the settings install's command,
// and the only one that exists without a plugin.
func recapFromPlugin(args []string) bool {
	if installArg(args) != "" {
		return false
	}
	present, err := install.PluginFires(install.EventStop)
	return err == nil && present
}
