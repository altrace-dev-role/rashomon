package main

import (
	"io"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/harness"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/recap"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// stopRouter is what the Stop's continue asks of the router: whether the
// Stop channel is open for a client, the routing, and the output's bytes. The
// three go together because each reads the compiled channel table; a test
// stands in for all three when isolating recapTurnWith from the client floor.
type stopRouter struct {
	allowed func(event string, c steer.Client) bool
	route   func(ctx *steer.Context, found []steer.Finding) steer.Output
	marshal func(o steer.Output, event string, c steer.Client) ([]byte, error)
}

func liveStopRouter() stopRouter {
	return stopRouter{allowed: steer.ContinueAllowed, route: steer.Route, marshal: steer.Output.MarshalFor}
}

// continued is what the router answered a Stop's continue: nothing where the
// Stop routed none, a continue, or a notice for the person alone.
type continued struct {
	out    steer.Output
	client steer.Client
}

// continueOnce sends the agent back once on what the record says of the turn
// (verify.StopView.ContinueCause): the Stop's one finding, routed, so the
// budget, the holdout and the attendance are the router's to apply and the
// steer log holds the answer.
//
// It routes nothing where the answer is known to be no: at any event but
// Stop, at a Stop whose turn a Stop hook already continued, with the summary
// or the continue switch off, with notes off or not agreed to, and on a
// client whose Stop channel is not open. The router would turn some of these
// into a flag that quotes the continue's text beside an end line that says
// the same, so the Stop prints the end line it prints without a continue,
// byte for byte.
func (s stopTurn) continueOnce(r stopRouter, st *store.Store, p recapPayload, promptID string, id harness.Identity, now time.Time, fromPlugin bool) continued {
	if !s.stops || !s.summary || p.StopHookActive || promptID == "" {
		return continued{}
	}
	cause := s.view.ContinueCause(s.named)
	if cause.Kind == "" {
		return continued{}
	}
	if c, err := store.ReadConfig(st.Root()); err != nil || !c.ContinueUntestedOn() {
		return continued{}
	}
	// The line's project follows the record scope, as a prompt's does.
	project := ""
	if hook.PromptRecordScope(st) == store.RecordScopeV5 {
		project = s.key
	}
	ctx := hook.StopContextAt(st, s.sp, hook.StopCall{SessionID: p.SessionID, PromptID: promptID, CWD: p.CWD, Project: project,
		PermissionMode: p.PermissionMode, HookActive: p.StopHookActive}, steerEnv(id, now, st.Root()))
	if withheld(&ctx) || !r.allowed(string(steer.EventStop), ctx.Client) {
		return continued{}
	}
	f, err := cause.Finding(s.view.Snap.Point.Seq, selfWords(fromPlugin))
	if err != nil {
		return continued{}
	}
	return continued{out: r.route(&ctx, []steer.Finding{f}), client: ctx.Client}
}

// continuedSince is the record seq at which an earlier Stop continued this
// turn, for the end line's confirmation (recap.EndParts.ContinuedAt): 0 at a
// Stop the payload does not mark active, which reads no file for it, on a
// turn this binary did not continue, and where the record still gives a
// cause to continue, the first one or another, which the end line reports.
func (s stopTurn) continuedSince(root string, p recapPayload, promptID string) int64 {
	if !s.stops || !p.StopHookActive || s.view.ContinueCause(s.named).Kind != "" {
		return 0
	}
	return recap.ContinuedAt(root, p.SessionID, promptID)
}

// print writes the continue. The router withheld any channel the client
// cannot carry, so an error here is a contract break: print nothing.
func (c continued) print(r stopRouter, stdout io.Writer) error {
	if b, err := r.marshal(c.out, string(steer.EventStop), c.client); err == nil {
		_, _ = stdout.Write(b)
	}
	return nil
}

// after is the turn's end line with what the router told the person in place
// of a continue, the held-out session's notice, on a line of its own after it.
func (c continued) after(line string) string {
	switch notice := c.out.SystemMessage; {
	case notice == "":
		return line
	case line == "":
		return notice
	default:
		return line + "\n" + notice
	}
}

// selfWords is the words that run this binary for the person's line: its
// name, or for the plugin's binary, which is on no PATH, its own path where
// that can be printed as one word.
func selfWords(fromPlugin bool) slot.Self {
	if !fromPlugin {
		return slot.SelfName
	}
	path, err := executablePath()
	if self := slot.Self(path); err == nil && self.Validate() == nil {
		return self
	}
	return slot.SelfName
}
