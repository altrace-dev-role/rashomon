package wrap

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// GateRun is a gate this package's caller started after the last reading, so
// what it says is of the tree as the run left it.
type GateRun struct {
	// Gate is the declared gate's id.
	Gate  string
	Ended Ended
	// Err says why it did not start, "" when it did.
	Err string
}

// Ended is how a program ended.
type Ended struct {
	Exit *int
	// Output is what it printed, nil when that was not kept.
	Output []byte
}

// counts reports a change a gate that names no files is about, by the classes
// the shipped gates read.
func counts(c Change) bool {
	return !strings.HasPrefix(c.Path, ".git/") && verify.Relevant(verify.ClassOf(c.Path))
}

// dueGates are the gates the changes ask for: each required gate that is about
// a changed file, and each a require_evidence rule wants at the end of a run
// that changed something a gate counts.
func (w *watch) dueGates(cs []Change) []spec.Declared {
	any := slices.ContainsFunc(cs, counts)
	var asked []string
	for _, d := range w.rules {
		if any && spec.RuleKind(d.Rule.Kind) == spec.RequireEvidence && slices.Contains(d.Rule.At, string(atDone)) {
			asked = append(asked, d.Rule.Evidence...)
		}
	}
	var out []spec.Declared
	for _, d := range w.gates {
		due := (d.Gate.Required == nil || *d.Gate.Required) && any
		if len(d.Gate.AppliesTo) > 0 {
			due = (d.Gate.Required == nil || *d.Gate.Required) && slices.ContainsFunc(cs, func(c Change) bool {
				return slices.ContainsFunc(d.Gate.AppliesTo, func(p string) bool { return spec.MatchPath(p, c.Path) })
			})
		}
		if due || slices.ContainsFunc(asked, func(e string) bool { return meets(d, e) }) {
			out = append(out, d)
		}
	}
	return out
}

// meets reports whether the gate is what an evidence entry names: a gate's id,
// or kind:<k>.
func meets(d spec.Declared, entry string) bool {
	if k, ok := strings.CutPrefix(entry, "kind:"); ok {
		return d.Gate.Kind == k
	}
	return d.Gate.ID == entry
}

// gateRuns is each gate's own verdict.
func (w *watch) gateRuns(r reading) []gad.Observation {
	var out []gad.Observation
	for _, run := range r.gates {
		for _, d := range w.gates {
			if d.ID == run.Gate {
				v, why := run.verdict(d.Gate)
				out = append(out, gad.Observation{Row: gad.GateRow(d.ID), Kind: gad.ObsGate, Verdict: v, Seq: r.stop, Rev: w.graph.Rev(),
					Subject: strings.Join(d.Gate.Argv, " "), Predicate: "gate_green", By: gad.ByGate, Reason: why})
			}
		}
	}
	return out
}

// evidence judges a require_evidence rule at the reading's moment: held when a
// gate that meets each entry is green, broken when one is red. A rule about
// another moment, or a run that changed nothing a gate counts, says nothing.
func (w *watch) evidence(r reading, o gad.Observation, rule spec.Rule) []gad.Observation {
	o.Kind, o.By = gad.ObsGate, gad.ByGate
	switch {
	case len(rule.At) == 0:
		o.Reason = "names_no_moment"
		return []gad.Observation{o}
	case !slices.Contains(rule.At, string(r.point)) || !slices.ContainsFunc(r.changes, counts):
		return nil
	case len(rule.Evidence) == 0:
		o.Reason = "names_no_evidence"
		return []gad.Observation{o}
	}
	green := o
	green.Verdict = gad.Held
	worst := green
	for _, e := range rule.Evidence {
		got := o
		got.Subject, got.Reason = e, "gate_not_run"
		for _, d := range w.gates {
			i := slices.IndexFunc(r.gates, func(g GateRun) bool { return g.Gate == d.ID })
			if i < 0 || !meets(d, e) {
				continue
			}
			v, why := r.gates[i].verdict(d.Gate)
			if v == gad.Held {
				got = green
				break
			}
			if got.Verdict != gad.Broken {
				got.Verdict, got.Reason = v, why
			}
		}
		if got.Verdict == gad.Broken || got.Verdict == gad.Unknown && worst.Verdict == gad.Held {
			worst = got
		}
		if worst.Verdict == gad.Broken {
			break
		}
	}
	return []gad.Observation{worst}
}

// The statuses a shell gives a program it could not start, and the first one
// that means a signal ended it.
const (
	exitNotRunnable = 126
	exitNotFound    = 127
	exitSignal      = 128
)

// verdict reads how a gate ended: the spec's word for its exit status first,
// then the status, then the lines the spec says to look for. A gate that did
// not start, was stopped, or ran nothing is unknown: none of the three is a
// failure of what it tests.
func (g GateRun) verdict(d spec.Gate) (gad.Verdict, string) {
	switch {
	case g.Err != "":
		return gad.Unknown, "not_started"
	case g.Ended.Exit == nil:
		return gad.Unknown, "no_exit_status"
	}
	exit := *g.Ended.Exit
	word, named := d.ExitCodes[strconv.Itoa(exit)]
	status := "exit " + strconv.Itoa(exit)
	switch {
	case named && word == "empty_run":
		return gad.Unknown, word
	case named && word == "fail":
		return gad.Broken, status
	case named && word != "pass":
		return gad.Unknown, "exit_code_word_not_known"
	case named, exit == 0:
		return g.lines(d, status)
	case exit == exitNotRunnable, exit == exitNotFound:
		return gad.Unknown, "not_started"
	case exit >= exitSignal, exit < 0:
		return gad.Unknown, "stopped"
	}
	return gad.Broken, status
}

// lines is the verdict on a run whose status says it passed.
func (g GateRun) lines(d spec.Gate, status string) (gad.Verdict, string) {
	if len(d.SuccessLine)+len(d.FailureLine)+len(d.EmptyRunLine) == 0 {
		return gad.Held, status
	}
	if g.Ended.Output == nil {
		return gad.Unknown, "output_not_read"
	}
	text := string(g.Ended.Output)
	switch {
	case anyLine(d.FailureLine, text):
		return gad.Broken, "failure_line"
	case anyLine(d.EmptyRunLine, text):
		return gad.Unknown, "empty_run"
	case len(d.SuccessLine) > 0 && !anyLine(d.SuccessLine, text):
		return gad.Unknown, "no_success_line"
	}
	return gad.Held, status
}

// anyLine reports whether a line of text matches one of the patterns, each of
// which the spec's reader has compiled once already.
func anyLine(patterns []string, text string) bool {
	for _, p := range patterns {
		re, err := regexp.Compile(p)
		if err != nil {
			continue
		}
		for l := range strings.Lines(text) {
			if re.MatchString(strings.TrimRight(l, "\r\n")) {
				return true
			}
		}
	}
	return false
}
