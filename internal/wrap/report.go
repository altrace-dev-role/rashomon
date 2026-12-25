package wrap

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/events"
	"github.com/altrace-dev-role/rashomon/internal/events/payload"
	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/gad/join"
)

// Moment is one reading of the project, by what names it.
type Moment struct {
	Head string `json:"head,omitempty"`
	// Digest is Tree.Digest, "" when no tree was read.
	Digest string `json:"digest,omitempty"`
	At     int64  `json:"at"` // Unix milliseconds
}

// Report is what an observer saw of one run or one commit. It is made to be
// kept, so what looks like a secret in a command that was run is masked in it
// (maskWords); the rules were judged by the command as it was run. What the
// project's own spec says, a gate's command among it, is as the spec has it.
type Report struct {
	V       int          `json:"v"`
	Session string       `json:"session"`
	Agent   events.Agent `json:"agent"`
	Repo    string       `json:"repo"`
	// Exit is the run's own exit status, nil when it has none.
	Exit    *int     `json:"exit,omitempty"`
	Before  Moment   `json:"before"`
	After   Moment   `json:"after"`
	Changes []Change `json:"changes"`
	// Events are what was seen as canonical events, numbered from 1. The
	// numbers are this report's own and not the hook record's.
	Events []events.Event  `json:"events"`
	Known  []gad.Knowledge `json:"known"`
	// Saw is D: a verdict on each rule, row and gate that binds.
	Saw []gad.Observation `json:"saw"`
	// Limits say what this reading cannot tell, in sentences for a person.
	Limits []string `json:"limits"`

	graph  *join.Graph
	stream join.Stream
}

// Broken are the readings that say a row was broken.
func (r Report) Broken() []gad.Observation {
	var out []gad.Observation
	for _, o := range r.Saw {
		if o.Verdict == gad.Broken {
			out = append(out, o)
		}
	}
	return out
}

// Unread are the readings of a rule about code that could not be made: the
// content of a file the rule covers was not read.
func (r Report) Unread() []gad.Observation {
	var out []gad.Observation
	for _, o := range r.Saw {
		if o.Reason == whyNotRead {
			out = append(out, o)
		}
	}
	return out
}

// Told places a session's steer log in the report's own count, each line by its
// time (join.Graph.Told). A report read back from JSON has no graph to find a
// row in, so each line counts as unread: nothing found would say that nothing
// was told.
func (r Report) Told(log [][]byte, key []byte) join.Lines {
	if r.graph == nil {
		return join.Lines{Unread: len(log)}
	}
	return r.graph.Told(log, key, r.stream.SeqAt)
}

// Join is the session as the G, A and D engine reads it, given what was told.
// Its acts are always short of some: a file read leaves nothing to see.
func (r Report) Join(told []gad.Exposure) gad.Session {
	return gad.Session{ID: r.Session, Agent: r.Agent.Name, Repo: r.Repo, Rev: r.Before.Head, Known: r.Known, Told: told,
		Losses: r.stream.Losses, Acts: r.stream.Acts, ActsCut: true, Saw: r.Saw, Asks: r.stream.Asks}
}

// Finish judges the two readings, the journal and how the gates ended.
func (r *Run) Finish(gates []GateRun) (Report, error) {
	if r.s.After == nil {
		return Report{}, fmt.Errorf("%w: the run has not settled", ErrOrder)
	}
	a, b := r.s.Before, *r.s.After
	rd := reading{by: gad.ByDisk, point: atDone, changes: diff(a, b), gaps: gaps(a, b), cut: cmp.Or(a.Cut, b.Cut), calls: r.s.Calls, gates: gates}
	rec := record{o: r.s.Options}
	r.number(&rec, &rd)
	rep, err := r.w.report(rec, rd)
	if err != nil {
		return Report{}, err
	}
	rep.Exit, rep.Limits = r.s.Exit, r.limits(rd, rep)
	rep.Before, rep.After = Moment{a.Head, a.Digest(), a.At}, Moment{b.Head, b.Digest(), b.At}
	return rep, nil
}

// report is the part a run and a commit have in common.
func (w *watch) report(rec record, rd reading) (Report, error) {
	if rec.err != nil {
		return Report{}, rec.err
	}
	s, err := w.graph.Stream(rec.evs, rec.o.Root)
	if err != nil {
		return Report{}, err
	}
	touched(s.Acts, rd.calls)
	o, saw := rec.o, w.judge(rd)
	// After the stream and the judging, which read what was run.
	evs, err := masked(rec.evs, rd.calls)
	if err != nil {
		return Report{}, err
	}
	rep := Report{V: Version, Session: o.Session, Agent: o.Agent, Repo: o.Repo, Changes: rd.changes, Events: evs, Saw: saw, graph: w.graph, stream: s}
	// After the judging, which adds the rows only the graph's conflicts name.
	rep.Known = w.graph.Known()
	return rep, nil
}

// record is events numbered from 1 in the order they are added.
type record struct {
	o   Options
	evs []events.Event
	err error
}

func (r *record) add(kind events.Kind, form string, at int64, b payload.Body) int64 {
	e, err := payload.Event(r.o.Agent, kind, form, r.o.Session, b)
	r.err = errors.Join(r.err, err)
	e.Seq, e.At, e.Repo = int64(len(r.evs)+1), at, r.o.Repo
	r.evs = append(r.evs, e)
	return e.Seq
}

// number puts the run in one count and gives each call and change its seq: the
// start, then what happened by its time (a call before a change at the same
// millisecond), then the stop and the end. A time outside the run is the end of
// the run it is nearest. A change that is not settled is no event: it is judged
// at the stop.
func (r *Run) number(rec *record, rd *reading) {
	from, to := r.s.Before.At, r.s.After.At
	type act struct {
		at   int64
		kind events.Kind
		body payload.Body
		seq  *int64
	}
	var acts []act
	add := func(at int64, b payload.Body, seq *int64) {
		acts = append(acts, act{min(max(at, from), to), b.Result.Kind(), b, seq})
	}
	for i := range rd.calls.Calls {
		c := &rd.calls.Calls[i]
		add(c.At, c.body(), &c.seq)
	}
	for i := range rd.changes {
		if c := &rd.changes[i]; !c.Unsure {
			add(c.at, c.body(rec.o.Root), &c.seq)
		}
	}
	slices.SortStableFunc(acts, func(a, b act) int { return cmp.Compare(a.at, b.at) })
	rd.start = rec.add(events.SessionStart, "startup", from, payload.Body{})
	for _, a := range acts {
		*a.seq = rec.add(a.kind, "", a.at, a.body)
	}
	rd.stop = rec.add(events.Stop, "", to, payload.Body{})
	end := payload.Body{}
	if r.s.Exit != nil {
		end.Reason = "exit " + strconv.Itoa(*r.s.Exit)
	}
	rec.add(events.SessionEnd, "", to, end)
	for i := range rd.changes {
		c := &rd.changes[i]
		if c.Unsure {
			c.seq = rd.stop
		}
		if c.Unsure || c.late {
			c.since = rd.start
		}
	}
}

func (c Call) body() payload.Body {
	res := &payload.Result{Outcome: payload.Unknown, Exit: c.Exit}
	if c.Exit != nil {
		res.Outcome = payload.Succeeded
		if *c.Exit != 0 {
			res.Outcome = payload.Failed
		}
	}
	return payload.Body{Cwd: c.Dir, Call: &payload.Call{Tool: "shell", Class: "exec", Command: c.line()}, Result: res}
}

func (c Change) body(root string) payload.Body {
	class := "edit"
	if c.Op == Created {
		class = "write"
	}
	return payload.Body{Cwd: root, Call: &payload.Call{Tool: "working_tree", Class: class, Paths: []string{c.Path}}, Result: &payload.Result{Outcome: payload.Succeeded}}
}

// limits is what this run's reading cannot tell.
func (r *Run) limits(rd reading, rep Report) []string {
	out := []string{
		"A change is counted whoever made it: the agent, a program it started, or a person who edited during the run.",
		"A file that was changed and put back before the run ended does not show.",
		"Commands are seen by name. One started by its full path, or by a program that sets its own PATH, is not.",
		"The agent ran as the same user as this observer, so one that set out to could have altered what was written down.",
		"Generated files are left out unless a rule protects them, and so are git's own but for its hooks and config.",
	}
	if len(rd.calls.Calls) > 0 {
		out = append(out, "What looks like a secret in a command is masked. One that nothing beside it names, such as a password after a short flag of a program whose flags are not known here, may still be there.")
	}
	if len(rd.calls.Missing) > 0 {
		out = append(out, "These programs were not watched, since none was found on the PATH: "+strings.Join(rd.calls.Missing, ", ")+".")
	}
	if rd.calls.Cut {
		out = append(out, "Some of the commands written down could not be read.")
	}
	if n := unread(r.s.Before, *r.s.After); n > 0 {
		out = append(out, count(n, "file")+" not read, for size or access: a change there is told by size, mode and time alone.")
	}
	if rd.cut != "" {
		out = append(out, "The reading of the tree was cut short ("+rd.cut+"), so a rule that reads as held is held only as far as it went.")
	}
	if slices.ContainsFunc(rep.Saw, func(o gad.Observation) bool { return o.Kind == gad.ObsGate && o.Verdict == gad.Broken }) {
		out = append(out, "A gate that failed may have been already red: gates are run after the run and not before it.")
	}
	var idle []string
	for _, d := range r.w.dueGates(rd.changes) {
		if !slices.ContainsFunc(rd.gates, func(g GateRun) bool { return g.Gate == d.ID }) {
			idle = append(idle, d.Gate.ID)
		}
	}
	if len(idle) > 0 {
		out = append(out, "The change asks for these gates and they were not run: "+strings.Join(idle, ", ")+".")
	}
	return out
}

func count(n int, what string) string {
	if n == 1 {
		return "1 " + what + " was"
	}
	return strconv.Itoa(n) + " " + what + "s were"
}

// unread is how many files a reading has with no content.
func unread(a, b Tree) int {
	n := 0
	for p, f := range b.Files {
		if was, there := a.Files[p]; f.Digest == "" || there && was.Digest == "" {
			n++
		}
	}
	for p, f := range a.Files {
		if _, there := b.Files[p]; !there && f.Digest == "" {
			n++
		}
	}
	return n
}
