// Package graphview draws the four graphs around one session as a single
// offline page: the units it touched and what depends on them, the decisions
// and lessons that apply there, the order the agent works in, and the session
// itself, replayed step by step.
package graphview

import (
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/trace"
	"github.com/altrace-dev-role/rashomon/internal/ui/pagetext"
)

// The page's bounds: past these it stops being readable.
const (
	maxUnits     = 56
	maxKnowledge = 28
	maxFrames    = 600
)

// Input is what a view is built from. Steps is the session replayed; History
// is every session, for the order of work.
type Input struct {
	Name    string
	Store   *graph.Store
	Rev     graph.Rev
	Rows    []knowledge.Row
	From    string
	Steps   []trace.Step
	Root    string
	History [][]trace.Step
	// Sample is set when the sessions are made up, to show the page.
	Sample bool
	// Back is the file name of the X-Ray page written beside this one, ""
	// when there is none.
	Back string
}

// Unit is one unit of code on the page.
type Unit struct {
	GAD gad.Kind `json:"gad"`
	// Path is the unit's key (unitKey): the whole path, which the frames,
	// the notes and Calls name it by. Label is what the page shows of it.
	Path  string `json:"path"`
	Label string `json:"label"`
	// Role is "edited", "read", "dependent" or "dependency".
	Role    string   `json:"role"`
	Callers int      `json:"callers"`
	Reach   int      `json:"reach"` // -1: the index holds no calls
	Calls   []string `json:"calls"` // other shown units it calls
}

// Note is one decision or lesson that applies to a shown unit.
type Note struct {
	GAD    gad.Kind `json:"gad"`
	ID     string   `json:"id"`
	Kind   string   `json:"kind"`
	Title  string   `json:"title"`
	Status string   `json:"status"`
	Units  []string `json:"units"`
}

// Frame is one act of the replayed session.
type Frame struct {
	GAD   gad.Kind `json:"gad"`
	Act   string   `json:"act"` // "read", "edit", "run", "search", "say"
	Text  string   `json:"text"`
	Units []string `json:"units,omitempty"`
	// Step is the act's name in the order-of-work graph, "" when it is not in
	// it.
	Step string `json:"step,omitempty"`
	// Failed is set on a command or edit that did not succeed.
	Failed bool `json:"failed,omitempty"`
	// Tested is set on a test run that passed.
	Tested bool `json:"tested,omitempty"`
}

// View is the page's data.
type View struct {
	Name   string  `json:"name"`
	From   string  `json:"graphFrom"`
	Intent string  `json:"intent"`
	Units  []Unit  `json:"units"`
	Notes  []Note  `json:"notes"`
	Frames []Frame `json:"frames"`
	// Cut is how many earlier frames of a long session the page leaves out.
	Cut  int  `json:"cut"`
	Flow Flow `json:"flow"`
	// Observed is D, which this view does not read.
	Observed Observed `json:"observed"`
	// Totals in the index, of which the page shows a part.
	AllUnits int `json:"allUnits"`
	AllNotes int `json:"allNotes"`
	// Unreplayed are the steps of the order of work that the replay never
	// holds, each with what the agent does at one (unreplayed).
	Unreplayed map[string]string `json:"unreplayed"`
	// Sample is set when the sessions are made up, so the page says so.
	Sample bool `json:"sample"`
	// Back is the file name of the X-Ray page beside this one, which the page
	// links back to, "" when it was written alone.
	Back string `json:"back"`
}

// Build selects what the session's work makes relevant.
func Build(in Input) View {
	d := DepsOf(in.Store, in.Rev)
	v := View{Name: pagetext.Clean(in.Name, 60), From: pagetext.Clean(in.From, 240), Intent: intent(in.Steps), AllUnits: len(d.Units), AllNotes: len(in.Rows), Observed: Observed{GAD: gad.KindD},
		Sample: in.Sample, Back: in.Back}
	v.Frames = frames(in.Steps, in.Root, d)
	if v.Cut = max(0, len(v.Frames)-maxFrames); v.Cut > 0 {
		v.Frames = v.Frames[v.Cut:] // the newest are kept, and the page says how many are not
	}
	roles := selectUnits(v.Frames, d)
	v.Units = units(roles, d)
	v.Notes = notes(in.Rows, roles, d)
	v.Flow = FlowOf(in.History)
	v.Unreplayed = unreplayed(v.Flow)
	return v
}

// asides are the classes of act that the order of work counts and the replay
// leaves out, each with what the agent does at one. The replay is of the acts
// that touch the code (actOf): handing work to another agent, asking the
// person and planning touch none of it, so they have no frame, and a person
// who picks one of them in the order of work is told that it is counted there
// and why no step of the replay is one.
func asides() map[trace.ActClass]string {
	return map[trace.ActClass]string{
		trace.ActDelegate: "the agent hands work to a subagent",
		trace.ActAsk:      "the agent stops to ask you a question",
		trace.ActPlan:     "the agent writes a plan before it acts",
	}
}

// unreplayed is the steps of f that no frame of a replay can be, by the name
// the order of work gives each.
func unreplayed(f Flow) map[string]string {
	out := map[string]string{}
	for class, means := range asides() {
		if actOf(class) != "" {
			continue // a class the replay holds is no aside
		}
		n := name(&trace.CallStep{Class: class})
		if slices.ContainsFunc(f.Nodes, func(node FlowNode) bool { return node.Name == n }) {
			out[n] = means
		}
	}
	return out
}

// intent is the first words the person typed in the session.
func intent(steps []trace.Step) string {
	for _, s := range steps {
		if s.Kind == trace.Said && s.Origin == trace.OriginPerson && !s.Markup {
			return pagetext.Clean(s.Text, 220)
		}
	}
	return ""
}

func actOf(c trace.ActClass) string {
	switch c {
	case trace.ActRead:
		return "read"
	case trace.ActEdit, trace.ActWrite:
		return "edit"
	case trace.ActExec:
		return "run"
	case trace.ActSearch:
		return "search"
	}
	return ""
}

// frames turns the session's calls into the replay, all of them: Build keeps
// the newest when the session is longer than the page holds.
func frames(steps []trace.Step, root string, d Deps) []Frame {
	var out []Frame
	at := map[string]int{}     // call id to frame
	tests := map[string]bool{} // ids of the calls that run tests
	for _, s := range steps {
		switch {
		case s.Result != nil:
			if i, ok := at[s.Result.CallID]; ok {
				out[i].Failed = out[i].Failed || s.Result.Failed
				out[i].Tested = tests[s.Result.CallID] && !out[i].Failed && !s.Result.Running
			}
		case s.Kind == trace.Said && s.Origin == trace.OriginPerson && !s.Markup && !s.Sidechain:
			out = append(out, Frame{GAD: gad.KindA, Act: "say", Text: pagetext.Clean(s.Text, 160)})
		case s.Call != nil && actOf(s.Call.Class) != "":
			at[s.Call.ID], tests[s.Call.ID] = len(out), testRun(s.Call)
			f := frameOf(s.Call, root, d)
			if !s.Sidechain {
				f.Step = name(s.Call)
			}
			out = append(out, f)
		}
	}
	return out
}

// testRun says whether the call's exit status will be that of a test run: a
// runner the verifier knows, not hidden behind a pipe and not left running.
// The agent's payload is handed to internal/shape unread, which speaks its
// words.
func testRun(c *trace.CallStep) bool {
	return c.Class == trace.ActExec && shape.Derive(c.Tool, c.Input, nil).VerbClass == shape.VerbTest && !shape.AskedBackground(c.Input)
}

func frameOf(c *trace.CallStep, root string, d Deps) Frame {
	f := Frame{GAD: gad.KindA, Act: actOf(c.Class), Text: pagetext.Clean(c.Command, 160)}
	paths := slices.Clone(c.Paths)
	for _, ch := range c.Changes {
		paths = append(paths, ch.Path)
	}
	for _, p := range paths {
		rel, ok := d.Place(root, p)
		if !ok {
			continue
		}
		if f.Text == "" {
			f.Text = pagetext.Clean(rel, 120)
		}
		u := rel
		if !d.Units[rel] {
			u = d.UnitFor(rel)
		}
		// A word of a command that names no unit the index knows is no
		// place on the map.
		if k := unitKey(u, d); (f.Act == "edit" || d.Units[u]) && !slices.Contains(f.Units, k) {
			f.Units = append(f.Units, k)
		}
	}
	return f
}

// unitKey is the name a unit goes by in the page's data: what a frame, a
// note and another unit's calls name it by, and what the index is asked by.
// It is the unit's path, whole. A path cut to fit a label is no key: two long
// paths cut alike would be one unit on the page, and neither would be found
// in the index, so an edited unit would show nothing depending on it. A path
// the index does not hold came from a transcript, and is cleaned as every
// word from one is, without being cut.
func unitKey(u string, d Deps) string {
	if d.Units[u] {
		return u
	}
	return pagetext.Clean(u, math.MaxInt)
}

// unitLabel is the path as the page shows it: cleaned, and cut to fit.
func unitLabel(u string) string { return pagetext.Clean(u, 80) }

// selectUnits gives each unit worth showing its role: what the session edited
// and read, then what depends on the edits, then what the edits call.
func selectUnits(frames []Frame, d Deps) map[string]string {
	roles := map[string]string{}
	set := func(u, role string) {
		if _, ok := roles[u]; !ok && len(roles) < maxUnits {
			roles[u] = role
		}
	}
	for _, act := range []string{"edit", "read"} {
		role := map[string]string{"edit": "edited", "read": "read"}[act]
		for _, f := range frames {
			if f.Act == act {
				for _, u := range f.Units {
					set(u, role)
				}
			}
		}
	}
	for _, u := range byRole(roles, "edited") {
		for _, c := range sorted(d.Callers[u]) {
			set(c, "dependent")
		}
	}
	for _, u := range byRole(roles, "edited") {
		for _, c := range sorted(d.Callees[u]) {
			set(c, "dependency")
		}
	}
	if len(roles) == 0 { // no session to centre on: the most depended-on units
		all := sorted(d.Units)
		sort.SliceStable(all, func(i, j int) bool { return len(d.Callers[all[i]]) > len(d.Callers[all[j]]) })
		for _, u := range all {
			set(u, "dependent")
		}
	}
	return roles
}

func byRole(roles map[string]string, role string) []string {
	var out []string
	for u, r := range roles {
		if r == role {
			out = append(out, u)
		}
	}
	sort.Strings(out)
	return out
}

func sorted(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func units(roles map[string]string, d Deps) []Unit {
	var out []Unit
	for u, role := range roles {
		n := Unit{GAD: gad.KindG, Path: u, Label: unitLabel(u), Role: role, Callers: len(d.Callers[u]), Reach: -1}
		if len(d.Callers) > 0 {
			n.Reach = len(d.Reach(u))
		}
		for _, c := range sorted(d.Callees[u]) {
			if _, shown := roles[c]; shown {
				n.Calls = append(n.Calls, c)
			}
		}
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// whole is clause, marked as cut when the row's text runs on from it: an
// import shortens a long clause at a space and leaves no mark of having done
// so.
func whole(clause, text string) string {
	fold := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	c := fold(clause)
	rest, starts := strings.CutPrefix(fold(text), c)
	if c == "" || !starts || rest == "" || strings.HasPrefix(rest, ".") || strings.ContainsAny(c[len(c)-1:], ".!?") {
		return clause
	}
	return clause + " …"
}

// notes are the rows that apply to a shown unit, those on an edited unit
// first. A row's applies_to holds global ids, "g:<repository>#<local id>". A
// decision retired or superseded applies nowhere, as in the index.
func notes(rows []knowledge.Row, roles map[string]string, d Deps) []Note {
	var first, rest []Note
	for _, r := range rows {
		if r.Status == knowledge.StatusRetired || r.Status == knowledge.StatusSuperseded {
			continue
		}
		var on []string
		edited := false
		for _, a := range r.AppliesTo {
			if _, local, ok := strings.Cut(a, "#"); ok {
				a = local
			}
			u, ok := UnitOfID(graph.ID(a))
			if !ok {
				continue
			}
			if !d.Units[u] {
				u = d.UnitFor(u + "/x")
			}
			if role, shown := roles[u]; shown && !slices.Contains(on, u) {
				on = append(on, u)
				edited = edited || role == "edited"
			}
		}
		if len(on) == 0 {
			continue
		}
		title := r.Clause
		if title == "" {
			title = r.Title
		}
		n := Note{GAD: gad.KindG, ID: pagetext.Clean(r.ID, 40), Kind: pagetext.Clean(r.Kind, 40), Title: pagetext.Clean(whole(title, r.Text), 220),
			Status: pagetext.Clean(r.Status, 40), Units: on}
		if edited {
			first = append(first, n)
		} else {
			rest = append(rest, n)
		}
	}
	out := append(first, rest...)
	if len(out) > maxKnowledge {
		out = out[:maxKnowledge]
	}
	tellApart(out)
	return out
}

// tellApart numbers each id another note before it has: "ADR-0001 (2)". Two
// directories of records may each hold an ADR-0001, and two long ids may be cut
// alike, and the page knows a note by its id alone.
func tellApart(ns []Note) {
	used := map[string]bool{}
	for i := range ns {
		id := ns[i].ID
		for n := 2; used[ns[i].ID]; n++ {
			ns[i].ID = id + " (" + strconv.Itoa(n) + ")"
		}
		used[ns[i].ID] = true
	}
}
