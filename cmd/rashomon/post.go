package main

import (
	"fmt"
	"io"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/hookio"
	"github.com/altrace-dev-role/rashomon/internal/safe"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// cmdPost handles one PostToolUse invocation, under the same rule as hook: it
// is invoked by Claude Code and it always succeeds. Once the record is
// durable it runs the steer step and prints what the step returns, the one
// line it writes to stdout; a record that may be lost is not cited, so after
// a failed Flush the step does not run (card 2.3 R1).
//
// A declaration is a request. This is what closes it: the record that the call
// the agent asked for went on to run.
func cmdPost(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	// Guarded whole, for the reason given in cmdHook.
	return guardedHook(stderr, func() error {
		hook.IgnoreBrokenPipe()
		sig := hook.WatchSignals()
		defer sig.Stop()

		payload, in, standDown, id := claudeHostGuard(stdin)
		if standDown {
			return nil
		}

		if checkPaused(args, in(), store.PhasePost, stderr) {
			return nil
		}

		st := openForHook(args, stderr)
		if st == nil {
			return nil
		}
		if standsDown(args, st, stderr) {
			return nil
		}

		p := hook.NewPost(st, time.Now)
		// Group commit, as in cmdHook.
		st.DeferDurability()
		// See cmdHook's own comment on payload != nil.
		captureErr := safe.Guard(func() error {
			if payload != nil {
				return p.CapturePayload(payload)
			}
			return p.Capture(in())
		})
		// As in cmdHook: Guard is for Close's panic, and a coverage record
		// Close did not write reads as its absence (H-10).
		_ = safe.Guard(func() error { p.Close(sig, captureErr); return nil })
		markFired(st, sessionOf(payload), postEvent(payload))
		if err := safe.Guard(p.Flush); err != nil {
			fmt.Fprintln(stderr, flushLostLine)
			return nil
		}
		env := steerEnv(id, time.Now(), st.Root())
		// A conflict outranks the unit brief by priority (card m2-seam1 D6).
		env.Join = append(conflictJoin(st, p, env), unitBriefJoin(st, p, env)...)
		// An approved lesson at its trigger ranks below both (learned-fact's
		// priority), as at the prompt (learn_deliver.go).
		transcript, _ := payloadTranscript(payload)
		env.Join = append(env.Join, learnJoin(st, p, env, transcript)...)
		if b := p.Steer(env); len(b) > 0 {
			fmt.Fprintln(stdout, string(b))
		}
		return nil
	})
}

// payloadTranscript is the payload's transcript_path, "" with no payload or
// none in it.
func payloadTranscript(payload *hookio.Payload) (string, bool) {
	if payload == nil {
		return "", false
	}
	s, err := payload.Str(hookio.TranscriptPath)
	return s, err == nil && s != ""
}
