package hook

import "github.com/altrace-dev-role/rashomon/internal/gateout"

// outputRank orders what a call's two streams may each say of its run, the
// worst first: a failure on either is the run's, since no runner prints one
// for a run that passed; a pass stands over an empty run, as it does within
// one text (gateout.Classify), since a run that ran tests is not empty; and
// any other word (no_summary, unattributable) says nothing against either.
func outputRank(o *gateout.Output) int {
	switch o.Kind {
	case "summary_fail":
		return 4
	case "fail_line":
		return 3
	case "summary_pass":
		return 2
	case "empty_run":
		return 1
	}
	return 0
}

// worse reports whether next, the second stream's words, takes the place of
// out, the first's. A tie keeps the first's, which may name the runner a
// wrapper's stdout was signed by (WRAPPER-RUN1).
func worse(next, out *gateout.Output) bool { return outputRank(next) > outputRank(out) }
