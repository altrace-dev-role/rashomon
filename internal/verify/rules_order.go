package verify

import (
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// The order and forbid_code kinds of SPEC-RULES1 1b, read over what
// ruleVerdicts classified: the Bash lines (ruleLines) and the writes.

// codeOver is a forbid_code rule over the writes at or before at. The record
// holds no edit content, only what the posts found in it (codeSeenAt, card
// EDITMARKS-WIRE1): a recorded hit is a violation at its call, whatever else
// went unread; a write the rule's paths match that a post read and found
// clean holds; any other such write, or one that may be (a Bash target, a
// store at record scope v4, an input over the cap), is undecided with reason
// ReasonContentNotRead. With no such write the rule holds. A write whose call
// did not land, and one to a file the rule's languages leave out for certain,
// is none of them (codeWrites). A rule with no pattern or no paths is
// undecided, as a missing field is.
func codeOver(r *spec.Rule, c *classified, rels []projectRel, picked map[string]*store.Execution, at int64, seen codeSeen) ruleRead {
	if r.Pattern == "" || len(r.Paths) == 0 {
		return ruleRead{undecided: true}
	}
	if len(seen.hits) > 0 {
		return ruleRead{seqs: seen.hits}
	}
	c, rels = codeWrites(r, c, rels, picked)
	w := protectOver(&spec.Rule{Paths: r.Paths, ExcludePaths: r.ExcludePaths}, c, rels, at)
	w.seqs = seen.unread(w.seqs)
	if len(w.seqs) == 0 && !w.undecided {
		return ruleRead{}
	}
	return ruleRead{undecided: true, reason: ReasonContentNotRead}
}

// lineMatch is the rule's command over one line: yes where one of its
// commands matches for certain, maybe where one may or the line was not read
// whole, else no.
func lineMatch(m *spec.CommandMatch, l *ruleLine) tri {
	t := triOf(false, !l.whole)
	for _, c := range l.cmds {
		if t = max(t, commandMatch(m, c)); t == triYes {
			break
		}
	}
	return t
}

// afterMatch is lineMatch for a rule's After as its hit states it: a command
// the After matches whose status is not the line's own (shape.Command.Hidden:
// a pipe, a `||`, a `;` or a `&` after it) only may have passed where the
// line exited 0, so it is maybe at most, whatever program it runs. A runner's
// status_masked says the same of the lines shape names a runner on (afterCall);
// this reads the line itself, so `./scripts/check.sh || true` and `terraform
// plan | tee log` are no green After either. So is one a `||` before it may
// have skipped (Command.Guarded): `test -f .skip || ./scripts/check.sh` exits 0
// with no check run. It is no where lineMatch is.
func afterMatch(m *spec.CommandMatch, l *ruleLine) tri {
	t := triOf(false, !l.whole)
	for _, c := range l.cmds {
		q := commandMatch(m, c)
		if c.Hidden || c.Guarded {
			q = min(q, triMaybe)
		}
		if t = max(t, q); t == triYes {
			break
		}
	}
	return t
}

// lineHides reports a recorded line of the call declared at seq that runs
// the After m for certain, and only where the line hides its status or may
// have skipped it (afterMatch): a hit of that call is a maybe one, whatever
// its record says, since a post before this read left such a hit certain. A
// line the record withheld shows no command and hides nothing: the hit's own
// maybe, which the post now sets from the line in memory, answers for it.
func lineHides(m *spec.CommandMatch, lines []ruleLine, seq int64) bool {
	if m == nil || len(m.Argv) == 0 {
		return false
	}
	for i := range lines {
		if l := &lines[i]; l.seq == seq && lineMatch(m, l) == triYes && afterMatch(m, l) != triYes {
			return true
		}
	}
	return false
}

// afterHit is an order rule's After call as its post recorded it (the
// after_hit record, #216 ruling 1): seq is the call's declaration seq, landed
// the seq its execution landed at, the rest the record's own fields. The
// judge reads these, and of an After call's line only whether it hid the
// After's status (lineHides).
type afterHit struct {
	seq    int64
	landed int64
	exit   *int
	fg     bool
	cwd    string
	maybe  bool
}

// afterHits is the after_hit records of the rule id recorded while its declaring
// file had digest, whose call landed at or before at, each at its call's
// declaration seq (afterCall), as ruleHitSeqs reads a forbid_command rule's
// hits: an edit of the file drops its earlier hits, which then qualify
// nothing. A hit is maybe where its post said so, where the call's own
// records say its line hid the runner's status (afterCall), and where the
// call's line, of lines, shows the rule's after only with its status hidden,
// whatever it runs (lineHides): the exit 0 a post reads off a pipe, a `||
// true` or a later echo is not the After's (PG8-1).
// Cost: O(H) per order rule, and the lines once for each of the rule's hits.
func afterHits(run *store.Run, after *spec.CommandMatch, lines []ruleLine, id, digest string, at int64) []afterHit {
	if digest == "" {
		return nil
	}
	var out []afterHit
	for i := range run.AfterHits {
		h := &run.AfterHits[i]
		if h.RuleID == id && h.SourceDigest == digest && h.LandedSeq > 0 && h.LandedSeq <= at {
			seq, hidden := afterCall(run, h.LandedSeq)
			hidden = hidden || lineHides(after, lines, seq)
			out = append(out, afterHit{seq: seq, landed: h.LandedSeq, exit: h.ExitCode, fg: h.Foreground, cwd: h.CWDDigest, maybe: h.Maybe || hidden})
		}
	}
	return out
}

// afterCall is hitSeq for an after_hit, with whether the status the hit
// carries may not be the After's own: the call's line, as it ran (asRan), hid
// a runner's status (shape.StatusHidden: a pipe, a `|| true`, a later
// command, a `&`), or the run holds no execution landed there, so no record
// says how the line ended. status_masked speaks only of a line shape names a
// runner on; an After that is no runner is read from its line (lineHides).
func afterCall(run *store.Run, landed int64) (seq int64, hidden bool) {
	for i := range run.Executions {
		x := &run.Executions[i]
		if x.Seq == nil || *x.Seq != landed {
			continue
		}
		for j := range run.Declarations {
			if d := &run.Declarations[j]; d.ToolUseID == x.ToolUseID {
				masked, _, _, _, _ := asRan(d, x)
				return d.Seq, shape.StatusHidden(masked)
			}
		}
		return landed, shape.StatusHidden(x.StatusMasked)
	}
	return landed, true
}

// thenChecks is the then_check verdicts of the rule id recorded while its
// declaring file had digest, whose call landed at or before at, by their
// call's declaration seq, as afterHits reads the rule's hits: an edit of the
// file drops them, and a word other than yes or no reads maybe. Two checks
// for one call that disagree read maybe. A check whose landed seq is no
// execution's with a declaration is dropped: keyed under that raw number it
// would answer for whichever call was declared at it (PG8-8), and a call
// with no check reads maybe. Cost: O(N + C) per order rule, the
// landed-to-declaration index built once (hitSeq per check would be O(N*C),
// and every Bash call under the rule leaves one); nothing for a run with no
// checks.
func thenChecks(run *store.Run, id, digest string, at int64) map[int64]tri {
	if digest == "" || len(run.ThenChecks) == 0 {
		return nil
	}
	decl := make(map[string]int64, len(run.Declarations))
	for i := range run.Declarations {
		if d := &run.Declarations[i]; decl[d.ToolUseID] == 0 {
			decl[d.ToolUseID] = d.Seq
		}
	}
	landed := make(map[int64]int64, len(run.Executions))
	for i := range run.Executions {
		if x := &run.Executions[i]; x.Seq != nil && landed[*x.Seq] == 0 && decl[x.ToolUseID] != 0 {
			landed[*x.Seq] = decl[x.ToolUseID]
		}
	}
	out := map[int64]tri{}
	for i := range run.ThenChecks {
		c := &run.ThenChecks[i]
		if c.RuleID != id || c.SourceDigest != digest || c.LandedSeq <= 0 || c.LandedSeq > at {
			continue
		}
		t := triMaybe
		switch c.Then {
		case store.ThenYes:
			t = triYes
		case store.ThenNo:
			t = triNo
		}
		seq := landed[c.LandedSeq]
		if seq == 0 {
			continue
		}
		if old, ok := out[seq]; ok && old != t {
			t = triMaybe
		}
		out[seq] = t
	}
	return out
}

// thenWord is a then_check's verdict for t.
func thenWord(t tri) string {
	switch t {
	case triYes:
		return store.ThenYes
	case triNo:
		return store.ThenNo
	}
	return store.ThenMaybe
}

// orderOver is an order rule over the Then lines at or before at and the
// after_hits before each: a violation at each line its then command matches
// for certain with no qualifying earlier hit (exit 0, foreground, the same
// directory, no write its invalidated_by paths match between them). A then
// the line does not show, a then and an after in one line (their order is
// the shell's), an earlier line shown to the reader that the after matches
// and that left no hit (a lost record, never a violation; a line the record
// withheld shows nothing, so it adds no doubt), a hit that could not say it ran the after
// (maybe), a hit or then with no known directory, a glob or an unnamed write
// between, a line not read whole, and a rule with no then, after, or with an
// after_gate or a same_run_key (not read yet) are undecided. A line not read
// whole takes its then from the post's then_check where one landed (checks,
// card ORDER-LIVE1), and an after in the same line from a hit at that call;
// with no check it stays undecided.
func orderOver(r *spec.Rule, lines []ruleLine, hits []afterHit, checks map[int64]tri, c *classified, rels []projectRel, at int64) ruleRead {
	var out ruleRead
	if r.Then == nil || len(r.Then.Argv) == 0 || r.After == nil || len(r.After.Argv) == 0 || len(r.SameRunKey) > 0 {
		out.undecided = true
		return out
	}
	for i := range lines {
		l := &lines[i]
		then, after := lineMatch(r.Then, l), lineMatch(r.After, l)
		if t, ok := checks[l.seq]; ok && !l.whole {
			then, after = t, triOf(false, hasHit(hits, l.seq))
		}
		if then == triNo {
			continue
		}
		best := triNo
		if after != triNo {
			best = triMaybe
		}
		for j := range hits {
			h := &hits[j]
			if h.seq >= l.seq {
				continue
			}
			q := min(afterRan(h, l), untouched(r, c, rels, h.seq, l.seq, at))
			if h.landed > l.seq {
				// Declared before the Then and landed after the Then was
				// declared: the two ran together, and the record cannot say
				// the After had ended when the Then began (PG8-2).
				q = min(q, triMaybe)
			}
			best = max(best, q)
		}
		for j := range lines {
			a := &lines[j]
			if a.seq < l.seq && len(a.cmds) > 0 && lineMatch(r.After, a) != triNo && !hasHit(hits, a.seq) {
				best = max(best, triMaybe)
			}
		}
		switch {
		case best == triYes:
		case best == triMaybe || then == triMaybe:
			out.undecided = true
		default:
			out.seqs = append(out.seqs, l.seq)
		}
	}
	return out
}

// hasHit reports a hit recorded for the call declared at seq.
func hasHit(hits []afterHit, seq int64) bool {
	return slices.ContainsFunc(hits, func(h afterHit) bool { return h.seq == seq })
}

// afterRan is whether the after hit qualifies for the then line's: the call
// ended with exit 0 in the foreground, in the same directory. A hit that
// said it may not be the after, or either call's directory not known, is
// maybe. A call known to have ended with another exit is no even where the
// hit is a maybe one: its line did not pass, so it qualifies no Then
// whether or not it ran the after (PG8-6).
func afterRan(h *afterHit, then *ruleLine) tri {
	switch {
	case h.exit != nil && *h.exit != 0:
		return triNo
	case h.maybe:
		return triMaybe
	case h.exit == nil || !h.fg:
		return triNo
	case h.cwd == "" || then.cwd == "":
		return triMaybe
	case h.cwd != then.cwd:
		return triNo
	}
	return triYes
}

// untouched is whether no write the rule's invalidated_by paths match lies
// strictly between the seqs: no where one does, maybe where a write between
// may (a glob, a target the record could not name, an MCP call's among them:
// the record names no path an MCP tool wrote, so it cannot say the tool
// wrote none of the rule's), else yes. A rule with no invalidated_by is never
// invalidated.
func untouched(r *spec.Rule, c *classified, rels []projectRel, from, to, at int64) tri {
	if len(r.InvalidatedBy) == 0 {
		return triYes
	}
	t := triYes
	for i := range c.writes {
		w := &c.writes[i]
		if w.Seq <= from || w.Seq >= to || w.Seq > at {
			continue
		}
		switch rel := rels[i].rel; {
		case w.Path == nil:
			t = triMaybe
		case !rels[i].inside:
		case w.Tool == "Bash" && strings.ContainsAny(rel, "*?[{"):
			t = triMaybe
		case anyPath(r.InvalidatedBy, rel):
			return triNo
		}
	}
	return t
}
