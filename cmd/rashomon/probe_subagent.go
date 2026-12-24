package main

import (
	"io"

	"github.com/altrace-dev-role/rashomon/internal/fault"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/hookio"
	"github.com/altrace-dev-role/rashomon/internal/install"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// probeSubagent is the probe entry's third word, the one command line of
// SubagentStart and SubagentStop (W-M4.3).
const probeSubagent = "subagent"

// probeEntry is the probe command: the subagent and instructions words go to
// their own handlers, and every other argument, an unknown one included, to
// cmdProbe.
func probeEntry(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == probeSubagent {
		return cmdProbeSubagent(args, stdin, stderr)
	}
	if len(args) > 0 && args[0] == probeInstructions {
		return cmdProbeInstructions(args, stdin, stderr)
	}
	return cmdProbe(args, stdin, stdout, stderr)
}

// cmdProbeSubagent marks that a subagent started or stopped in the session,
// and does nothing else: no record, nothing on stdout, exit 0 whatever
// happens. At SubagentStop an exit of 2 would keep the subagent running, so
// the whole body is under the barrier cmdProbe's is.
//
// It reads session_id and hook_event_name of the payload and no other key:
// what else the two events carry is documented and not yet measured, and
// what a subagent is told is W-M4.5's. A call made on a paused machine
// writes no coverage record, unlike the other entries': no call and no turn
// goes unrecorded by its absence.
func cmdProbeSubagent(args []string, stdin io.Reader, stderr io.Writer) int {
	return guardedHook(stderr, func() error {
		hook.IgnoreBrokenPipe()
		fault.Inject(fault.PointProbeStart)

		payload, _, standDown, _ := claudeHostGuard(stdin)
		if standDown {
			return nil
		}
		event := subagentEvent(payload)
		if event == "" || pausedNow() {
			return nil
		}
		st := openForHook(args, stderr)
		if st == nil || standsDown(args, st, stderr) {
			return nil
		}
		markFired(st, sessionOf(payload), event)
		return nil
	})
}

// subagentEvent is which of the two events the payload names, "" for any
// other name and for no payload.
func subagentEvent(payload *hookio.Payload) string {
	if payload == nil {
		return ""
	}
	name, _ := payload.Str(hookio.HookEventName)
	if name == install.EventSubagentStart || name == install.EventSubagentStop {
		return name
	}
	return ""
}

// pausedNow is checkPaused's question with no record written: a marker that
// is there and cannot be read is a pause, and any other failure to read the
// store root is not one.
func pausedNow() bool {
	root, err := store.DefaultRoot()
	if err != nil {
		return false
	}
	paused, _, err := store.Paused(root)
	return paused || err != nil && store.MarkerUnreadable(root)
}
