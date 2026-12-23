package learn

import (
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/altrace-dev-role/rashomon/internal/jsonscan"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
)

// Given is one knowledge record a session's graph brief delivered, with
// the paths its lines named, the record's own line and each code line it
// applies to, each as the line holds it: its keyed digest at record scope
// v4, where the record form withholds the path, and the path itself at v5
// (card LABEL-WRITER1). A writer compares what the line holds with the
// same form of what the session wrote. AfterSeq is the after_seq of the
// earliest line that gave the record, the last record seq that line's
// decision saw: a write with a greater seq came after the record was given.
//
// Leave is whether the record says to leave paths unchanged, so that
// following it is writing none of them. No line says so: the caller sets it
// from the record's own row (knowledge.LeaveUnchanged), with what the row
// leaves, each a spec.MatchPath pattern on a path relative to the
// repository's root. A write under one of Patterns is a write against the
// record; one under one of Units, the directory of a unit the record
// applies to, may be: which files the unit holds is the index's to say.
type Given struct {
	ID       string
	Paths    []string
	AfterSeq int64
	Leave    bool
	Patterns []string
	Units    []string
}

// GivenGraph is the knowledge the session's delivered task-preflight graph
// lines gave, in first-seen order: a line the agent saw (state delivered,
// delivery delivered), not one an arm withheld (delivery holdout: state
// delivered, and the note reached neither side) nor one that reached the
// user alone (flag_only), since a label judges what the agent was told. A
// line with no delivery, or no after_seq to judge the writes after it by,
// gives nothing. Lines are located with jsonscan, never decoded (RES-5).
func GivenGraph(lines [][]byte) []Given {
	var out []Given
	at := map[string]int{}
	add := func(id, path string, seq int64) {
		if id == "" {
			return
		}
		i, ok := at[id]
		if !ok {
			i = len(out)
			at[id] = i
			out = append(out, Given{ID: id, AfterSeq: seq})
		}
		out[i].AfterSeq = min(out[i].AfterSeq, seq)
		if path != "" {
			out[i].Paths = append(out[i].Paths, path)
		}
	}
	var sp [dkCount]jsonscan.Span
	for _, b := range lines {
		if jsonscan.Top(b, deliveredKeys(), sp[:]) != nil || spanText(b, sp[dkPattern]) != string(pattern.TaskPreflight) ||
			spanText(b, sp[dkState]) != string(steer.LineStateDelivered) || spanText(b, sp[dkDelivery]) != string(steer.DeliveryDelivered) {
			continue
		}
		seq, ok := afterSeq(b, sp[dkAfterSeq])
		if !ok {
			continue
		}
		for _, name := range graphLineSlots {
			line, err := jsonscan.Lookup(b, sp[dkSlots], name)
			if err != nil || line.Kind != jsonscan.Object {
				continue
			}
			path := ""
			for _, field := range [...]string{"digest", "path"} {
				if v, err := jsonscan.Lookup(b, line, field); err == nil && path == "" {
					path = spanText(b, v)
				}
			}
			if id, err := jsonscan.Lookup(b, line, "id"); err == nil {
				add(spanText(b, id), path, seq)
			}
			if arr, err := jsonscan.Lookup(b, line, "lessons"); err == nil && arr.Kind == jsonscan.Array {
				_ = jsonscan.Elements(b, arr, func(el jsonscan.Span) bool {
					add(spanText(b, el), path, seq)
					return true
				})
			}
		}
	}
	return out
}

// afterSeq is a line's after_seq: a whole number at or above 0, false for
// any other value or none.
func afterSeq(b []byte, sp jsonscan.Span) (int64, bool) {
	if sp.Kind != jsonscan.Number {
		return 0, false
	}
	n, err := strconv.ParseInt(string(sp.Raw(b)), 10, 64)
	return n, err == nil && n >= 0
}

// Written is what a session wrote, each path with the seq of its last
// write: Keys holds each path in both forms a line holds one in, the path
// and its keyed digest, so a session labels under either record scope;
// Paths holds the paths themselves, which After counts. Root holds each
// path written under the repository's root, relative to that root, the form
// a pattern of a record that says to leave paths unchanged is matched on; a
// path written outside the root is not in it, and no such pattern covers it.
type Written struct {
	Keys  map[string]int64
	Paths map[string]int64
	Root  map[string]int64
}

// After is how many paths the session wrote after seq.
func (w Written) After(seq int64) int {
	n := 0
	for _, at := range w.Paths {
		if at > seq {
			n++
		}
	}
	return n
}

// Judge is the label a session's writes give g, and the sentence the row
// keeps, counting only the writes after g was given (a seq above
// g.AfterSeq), since a write before it was made without what the record
// said: confirmed when a path the record's lines named was written after it
// was given, refuted when the session wrote files after it and none of
// them, unresolved when it wrote none after it or the lines named no path.
// A record that says to leave paths unchanged (g.Leave) is judged the other
// way round, by judgeLeave.
func Judge(g Given, w Written) (steer.Label, string) {
	n := w.After(g.AfterSeq)
	if n == 0 {
		return steer.LabelUnresolved, "the session wrote no file after the record was given"
	}
	if g.Leave {
		return judgeLeave(g, w, n)
	}
	if len(g.Paths) == 0 {
		return steer.LabelUnresolved, "the lines named no path"
	}
	if w.wrote(g) {
		return steer.LabelConfirmed, "the session wrote a path the record's line named after it was given"
	}
	return steer.LabelRefuted, "the session wrote " + strconv.Itoa(n) + " path(s) after the record was given and none the record's lines named"
}

// judgeLeave is Judge for a record that says to leave paths unchanged,
// where following the record is writing none of them, of a session that
// wrote n paths after it was given: refuted when one of those is a path the
// record's lines named or one a pattern of the record covers, and
// confirmed when none is, so a session that obeyed the record is never
// refuted for the files it wrote elsewhere. It is unresolved when the
// record names nothing to leave, and when the session wrote under a unit
// the record applies to and no path known to be the record's: the write
// may be against the record, and no label is better than either guess.
// Like the rule for a record to change, confirmed says what the session
// did after the record, not that the record is why.
func judgeLeave(g Given, w Written, n int) (steer.Label, string) {
	if len(g.Paths)+len(g.Patterns)+len(g.Units) == 0 {
		return steer.LabelUnresolved, "the record names no path to leave unchanged"
	}
	if w.wrote(g) || w.under(g.Patterns, g.AfterSeq) {
		return steer.LabelRefuted, "the session wrote a path the record says to leave unchanged, after it was given"
	}
	if w.under(g.Units, g.AfterSeq) {
		return steer.LabelUnresolved, "the session wrote under a unit the record applies to after it was given, and which files the unit holds is not read here"
	}
	return steer.LabelConfirmed, "the session wrote " + strconv.Itoa(n) + " path(s) after the record was given and none the record says to leave unchanged"
}

// wrote is whether the session wrote a path g's lines named after g was
// given, in the form the line holds the path in.
func (w Written) wrote(g Given) bool {
	for _, d := range g.Paths {
		if w.Keys[d] > g.AfterSeq {
			return true
		}
	}
	return false
}

// under is whether the session wrote, after seq, a path under the
// repository's root that one of patterns covers (spec.MatchPath).
func (w Written) under(patterns []string, seq int64) bool {
	for rel, at := range w.Root {
		if at > seq && slices.ContainsFunc(patterns, func(p string) bool { return spec.MatchPath(p, rel) }) {
			return true
		}
	}
	return false
}

// FoldID is a graph record's id as the ledger holds it: the ledger's id
// charset has no upper case (idForm), so les:INC-212 is the ledger's
// les:inc-212, folded at the ledger's door and nowhere else.
func FoldID(id string) string { return strings.ToLower(id) }

// OfProject returns the lines of a steer log that name project, in order:
// the key every layer shares, which the hook writes on each line
// (steer.Line.Project). The store holds every project's sessions, so a
// reader that walks them for one ledger takes only that project's lines
// (the sweep of `rashomon learn label --closed`). A line that names no
// project, or is not read, is no project's; "" names none.
func OfProject(lines [][]byte, project string) [][]byte {
	var out [][]byte
	var sp [1]jsonscan.Span
	for _, b := range lines {
		if project == "" || jsonscan.Top(b, projectKeys(), sp[:]) != nil || spanText(b, sp[0]) != project {
			continue
		}
		out = append(out, b)
	}
	return out
}

// projectKeys is the KeySet OfProject reads a line with, built on its first
// call and never at init (RES-2), as deliveredKeys is.
func projectKeys() *jsonscan.KeySet {
	projectKeysOnce.Do(func() { projectKeysOnce.v = jsonscan.NewKeySet("project") })
	return projectKeysOnce.v
}

var projectKeysOnce struct {
	sync.Once
	v *jsonscan.KeySet
}
