package main

import (
	"cmp"
	"encoding/json"
	"io"
	"os"
	"slices"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/events"
	"github.com/altrace-dev-role/rashomon/internal/events/payload"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/hookio"
	"github.com/altrace-dev-role/rashomon/internal/safe"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// hookEntry is `rashomon hook`: Claude Code's, which records one call, or with
// --agent another agent's, which is answered and records nothing of the call.
// Both always exit 0. An agent that is asked and gets a failure may refuse the
// act it asked about: Cursor blocks on exit 2, the status of a Go panic.
func hookEntry(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	name, event := flagValue(args, "--agent"), flagValue(args, "--event")
	if name == "" {
		return cmdHook(args, stdin, stdout, stderr)
	}
	return guardedHook(stderr, func() error {
		// Before anything can write (H-111).
		hook.IgnoreBrokenPipe()
		a, ok := agentNamed(name, "")
		if !ok {
			return nil
		}
		var p agentPush
		err := safe.Guard(func() error { p = answerAgent(a, event, args, stdin); return nil })
		out, rerr := a.render(event, payload.Reply{Context: p.text()})
		if rerr != nil {
			// The event has no channel for it, so it was not said.
			p = agentPush{}
			out, _ = a.render(event, payload.Reply{})
		}
		if _, werr := stdout.Write(out); werr != nil {
			return err
		}
		// After the answer is out: a line says what the agent was given, and a
		// crash between the two leaves a line too few and never one too many.
		return cmp.Or(err, safe.Guard(p.keep))
	})
}

// flagValue is what follows flag in args, "" when nothing does.
func flagValue(args []string, flag string) string {
	if i := slices.Index(args, flag); i >= 0 && i+1 < len(args) {
		return args[i+1]
	}
	return ""
}

// agentPush is what one hook of another agent has to say: the answer a tool of
// `rashomon mcp` gives, which tool, and the session's log it is kept in. The
// zero push says nothing.
type agentPush struct {
	st       *store.Store
	m        *mcpServer
	tool     string
	a        mcpAnswer
	withheld bool
}

// text is what is said: nothing under the lab's off arm.
func (p agentPush) text() string {
	if p.withheld {
		return ""
	}
	return p.a.text
}

// keep leaves the line for what was said, or withheld.
func (p agentPush) keep() error {
	if p.tool != "" {
		p.m.file(p.st, p.tool, p.a, p.withheld)
	}
	return nil
}

// answerAgent is what a hook of another agent is answered with. It says nothing
// for a payload it cannot read, with no store, for another install's entry, while
// recording is paused, and where the person turned the notes off.
func answerAgent(a agent, event string, args []string, stdin io.Reader) (none agentPush) {
	raw, err := hookio.Read(stdin)
	if err != nil || pausedNow() {
		return none
	}
	e, ok, err := a.decode(event, raw)
	if err != nil || !ok {
		return none
	}
	b, err := payload.Of(e)
	if err != nil || b.Cwd == "" {
		return none
	}
	// Never a store made here: one that is gone was purged, and the agent still
	// runs the entries it started with.
	st, err := openStoreForRead()
	if err != nil {
		return none
	}
	if id := installArg(args); id != "" && id != st.InstallID() || notesOff(st.Root(), b.Cwd) {
		return none
	}
	// A subagent shares its session's id and none of its context, so what one was
	// told is no memory of the other's.
	who := e.Session
	if b.Subagent != "" {
		who += "/" + b.Subagent
	}
	m := &mcpServer{dir: b.Cwd, run: st.AgentRun(a.name, who), client: mcpClient{Name: a.name, Version: e.Agent.Version},
		now: time.Now, pushed: true}
	tool, answer, ok := m.unasked(st, e, b)
	if !ok {
		return none
	}
	return agentPush{st: st, m: m, tool: tool, a: answer, withheld: operatorArm(st.Root()) == steer.ArmOff}
}

// notesOff reports whether the person wants nothing said to an agent working in
// dir: the switch Claude Code's notes obey (hook.Post's steerOff), a config.json
// that does not read, or a run under CI, which nobody watches, without the
// opt-in for one.
func notesOff(root, dir string) bool {
	c, err := store.ReadConfig(root)
	return err != nil || c.SteerOffUser() || len(c.SteerProjects) > 0 && c.SteerOffFor(baseline.Key(dir)) ||
		os.Getenv("CI") != "" && !c.SteerHeadlessOn()
}

// unasked is what an event is answered with: the project's brief where the
// agent starts with nothing (a session, a subagent, a context that was cleared
// or compacted), what the index holds for a prompt, and the rules an edit met.
// A resumed session still has the brief it was given.
func (m *mcpServer) unasked(st *store.Store, e events.Event, b payload.Body) (tool string, a mcpAnswer, ok bool) {
	fresh := e.Kind == events.SessionStart ||
		e.Kind == events.Boundary && (e.Form == events.Clear || e.Form == events.SubagentStart || payload.Counts(e))
	var err error
	switch {
	case fresh:
		tool = steer.ToolBrief
		a, err = m.brief(nil)
		a.fresh = true
	case e.Kind == events.Prompt:
		tool = steer.ToolBrief
		if ib, found := taskBrief(b.Cwd, b.Prompt); found {
			a = mcpAnswer{text: ib.Text(), dir: b.Cwd}
		}
	case e.Kind == events.ActLanded && b.Call != nil && len(b.Call.Paths) > 0:
		tool = steer.ToolConflicts
		if !hasRules(b.Cwd) {
			return tool, a, false
		}
		paths, _ := json.Marshal(map[string][]string{"paths": b.Call.Paths[:min(len(b.Call.Paths), mcpMaxPaths)]})
		if a, err = m.conflicts(paths); !newRules(st, m.run, a.ruleIDs) {
			return tool, a, false
		}
	}
	return tool, a, err == nil && a.text != ""
}

// newRules reports whether ids holds a rule the session was not told since its
// context last started over: a brief is given exactly then. A log that does not
// read told it nothing.
func newRules(st *store.Store, run string, ids []string) bool {
	log, _, _ := st.ReadSteer(run)
	told := map[string]bool{}
	for _, b := range log {
		var l struct {
			Pattern string `json:"pattern"`
			State   string `json:"state"`
			Slots   struct {
				Fresh bool     `json:"fresh"`
				Rules []string `json:"rule_ids"`
			} `json:"slots"`
		}
		if json.Unmarshal(b, &l) != nil {
			continue
		}
		if l.Pattern == steer.ToolBrief && l.Slots.Fresh {
			clear(told)
		}
		for _, id := range l.Slots.Rules {
			told[id] = true
		}
	}
	return slices.ContainsFunc(ids, func(id string) bool { return !told[id] })
}
