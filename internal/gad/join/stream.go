package join

import (
	"cmp"
	"path"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/events"
	"github.com/altrace-dev-role/rashomon/internal/events/payload"
	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// Stream is what a session's events say besides D: where what the agent had
// been told was lost, what it did, and which stops were sent back to work.
type Stream struct {
	Losses []gad.Loss
	Acts   []gad.Act
	Asks   []int64
	// Short is true when Acts is known to be missing some (Graph.Record).
	Short bool
	times []stamp
}

// sortTimes puts the times in order, which SeqAt reads them in.
func (s *Stream) sortTimes() {
	slices.SortStableFunc(s.times, func(a, b stamp) int { return cmp.Or(cmp.Compare(a.at, b.at), cmp.Compare(a.seq, b.seq)) })
}

// stamp is an event's time and seq.
type stamp struct{ at, seq int64 }

// SeqAt is the seq of the last event at or before ms, 0 when none is.
func (s Stream) SeqAt(ms int64) int64 {
	i, _ := slices.BinarySearchFunc(s.times, ms, func(t stamp, ms int64) int {
		if t.at <= ms {
			return -1
		}
		return 1
	})
	if i == 0 {
		return 0
	}
	return s.times[i-1].seq
}

// Stream reads a session's canonical events. root is the repository's root on
// this machine, which paths are made relative to. An event whose payload is no
// body is an error: skipping it would undercount the acts after a line.
func (g *Graph) Stream(evs []events.Event, root string) (Stream, error) {
	evs = slices.Clone(evs)
	slices.SortStableFunc(evs, func(a, b events.Event) int { return cmp.Compare(a.Seq, b.Seq) })
	var s Stream
	acts := reader{g: g, root: root, at: map[string]int{}}
	var stop int64
	for _, e := range evs {
		b, err := payload.Of(e)
		if err != nil {
			return Stream{}, err
		}
		s.times = append(s.times, stamp{e.At, e.Seq})
		switch e.Kind {
		case events.Boundary:
			if e.Form == events.Clear || payload.Counts(e) {
				s.Losses = append(s.Losses, gad.Loss{Seq: e.Seq, Form: e.Form, Actor: b.Subagent})
			}
		case events.Stop:
			if b.Continued && stop != 0 {
				s.Asks = append(s.Asks, stop)
			}
			stop = e.Seq
		case events.ActDeclared, events.ActLanded, events.ActFailed:
			acts.read(e, b)
		}
	}
	s.Acts = acts.acts
	s.sortTimes()
	return s, nil
}

// reader folds the two or three events of a call into one act, at the seq it
// was declared at.
type reader struct {
	g     *Graph
	root  string
	acts  []gad.Act
	calls []payload.Call
	at    map[string]int // a call's id to its act
}

func (r *reader) read(e events.Event, b payload.Body) {
	id := ""
	if b.Call != nil {
		id = b.Call.ID
	}
	if id == "" && b.Result != nil {
		id = b.Result.CallID
	}
	i, known := r.at[id]
	if !known || id == "" {
		i = len(r.acts)
		r.acts, r.calls = append(r.acts, gad.Act{Seq: e.Seq, Actor: b.Subagent}), append(r.calls, payload.Call{})
		r.at[id] = i
	}
	if b.Call != nil {
		r.calls[i] = *b.Call
	}
	denied := b.Result != nil && b.Result.Denied
	for _, t := range r.g.touches(r.calls[i], e, b.Cwd, r.root, denied) {
		if !slices.Contains(r.acts[i].Touches, t) {
			r.acts[i].Touches = append(r.acts[i].Touches, t)
		}
	}
}

// touches is the rows c did something to by the event e. A read counts once it
// is asked for. A write counts once it landed, and a command once it ran,
// whatever its status.
func (g *Graph) touches(c payload.Call, e events.Event, cwd, root string, denied bool) []gad.Touch {
	var how gad.How
	switch c.Class {
	case "read", "search":
		how = gad.Opened
	case "edit", "write":
		if e.Kind != events.ActLanded {
			return nil
		}
		how = gad.Wrote
	case "exec":
		if e.Kind == events.ActDeclared || denied {
			return nil
		}
		return g.ran(c.Command)
	default:
		return nil
	}
	var out []gad.Touch
	for _, p := range c.Paths {
		rel, ok := within(root, cwd, p)
		if !ok {
			continue
		}
		for _, s := range g.subjects {
			if s.covers(rel) {
				out = append(out, gad.Touch{Row: s.row, How: how})
			}
		}
	}
	return out
}

// commandTool is the tool name verify's matcher reads a command line under.
const commandTool = "Bash"

// ran is the forbidden commands a line runs, by the matcher the hook uses.
func (g *Graph) ran(command string) []gad.Touch {
	if g.spec == nil || command == "" {
		return nil
	}
	var out []gad.Touch
	for _, h := range verify.RulesAtCall(g.spec, verify.RuleCall{ToolName: commandTool, Command: command}, verify.Point{}, "").Hits {
		if row, ok := g.rule(h.RuleID); ok {
			out = append(out, gad.Touch{Row: row, How: gad.Ran})
		}
	}
	return out
}

// within is p relative to root, false outside it. A relative p is under cwd,
// itself absolute, or under root when there is none.
func within(root, cwd, p string) (string, bool) {
	if !path.IsAbs(p) {
		if cwd == "" {
			cwd = root
		}
		p = path.Join(cwd, p)
	}
	rel, ok := strings.CutPrefix(path.Clean(p), strings.TrimSuffix(path.Clean(root), "/")+"/")
	return rel, ok && rel != ""
}
