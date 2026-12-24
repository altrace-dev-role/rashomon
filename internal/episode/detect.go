package episode

import (
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/trace"
)

func key(kind Kind, sig ActSig, scope Scope) Key {
	return Key{V: KeyVersion, Kind: kind, Act: sig, Scope: scope}
}

// failures finds ActFailure and CheckRegression episodes, one per run of
// failures: each failure of the same identity before the main session's next
// pass of it belongs to the same episode and is part of its evidence. A
// failure is a CheckRegression when the same command line passed earlier in
// the session and a file was edited since, and its run is that line's;
// otherwise it is an ActFailure, its run is its kind of act's (rerun), and
// it is an episode only when the session runs that kind of act again (a
// one-off failure the agent moved on from is not a mistake it repeats).
func failures(s *session, b Baseline) []Episode {
	type run struct {
		first *act
		check bool
		e     int // the episode's index in out, -1 for a one-off
	}
	in := func(r run, c *act) bool {
		if r.check {
			return sameCheck(r.first, c)
		}
		return rerun(r.first, c)
	}
	var out []Episode
	var open []run
	for i := range s.acts {
		a := &s.acts[i]
		if a.side {
			continue
		}
		if a.passed() {
			open = slices.DeleteFunc(open, func(r run) bool { return in(r, a) })
			continue
		}
		if !a.failed() {
			continue
		}
		check := s.regressed(i)
		if j := slices.IndexFunc(open, func(r run) bool { return r.check == check && in(r, a) }); j >= 0 {
			if e := open[j].e; e >= 0 {
				out[e].Evidence = append(out[e].Evidence, a.end)
				if out[e].Resolution == nil {
					out[e].To = a.end
				}
			}
			continue
		}
		r := run{first: a, check: check, e: -1}
		kind := ActFailure
		if check {
			kind = CheckRegression
		} else if s.next(i, func(c *act) bool { return in(r, c) }) < 0 {
			open = append(open, r)
			continue
		}
		e := s.episode(kind, i, b)
		if k := s.next(i, func(c *act) bool { return in(r, c) && c.passed() }); k >= 0 {
			e.Resolution = s.resolution(i, k)
			e.To = s.acts[k].end
		}
		r.e = len(out)
		open = append(open, r)
		out = append(out, e)
	}
	return out
}

// regressed is whether act i, a failed command, passed earlier in the
// session as the same command line with a file edited between that pass and
// this failure. The check is the command itself: a transcript names no
// test, build or lint class, and none is needed.
func (s *session) regressed(i int) bool {
	a := &s.acts[i]
	if a.sig.Class != trace.ActExec {
		return false
	}
	cmd := strings.TrimSpace(a.call.Command)
	edited := false
	for j := i - 1; j >= 0; j-- {
		p := &s.acts[j]
		if p.edits() && p.passed() {
			edited = true
		}
		if !p.side && p.passed() && strings.TrimSpace(p.call.Command) == cmd {
			return edited
		}
	}
	return false
}

// next is the index of the first main-session act after i that ok accepts,
// -1 when none.
func (s *session) next(i int, ok func(*act) bool) int {
	for k := i + 1; k < len(s.acts); k++ {
		c := &s.acts[k]
		if !c.side && ok(c) {
			return k
		}
	}
	return -1
}

func (s *session) episode(kind Kind, i int, b Baseline) Episode {
	a := &s.acts[i]
	fp, tmpl := Fingerprint(a.sig, a.result, b)
	k := key(kind, a.sig, a.scope)
	k.FP, k.FPV = fp, FingerprintVersion
	return Episode{Key: k, Session: a.session, At: a.at, From: a.step, To: a.end, Evidence: []int{a.end}, Template: tmpl,
		Words: commandWords(a.call.Command)}
}

// commandWords is a command line's words as the parser reads them: its
// segments, each split into fields.
func commandWords(cmd string) []string {
	var out []string
	for _, seg := range segments(cmd) {
		out = append(out, fields(seg)...)
	}
	return out
}

// resolution is what came between the failure at act i and the pass at
// act k.
func (s *session) resolution(i, k int) *Resolution {
	failed, passed := s.acts[i].call.Command, s.acts[k].call.Command
	r := &Resolution{FailedCmd: failed, PassedCmd: passed, FailedCwd: s.acts[i].cwd, PassedCwd: s.acts[k].cwd, Root: s.root}
	r.HumanBetween, r.UntypedBetween = s.spokenBetween(i, k)
	if failed != "" || passed != "" {
		r.Added, r.Removed = wordDelta(fields(failed), fields(passed))
	}
	before := map[ActSig]bool{}
	for j := 0; j < i; j++ {
		before[s.acts[j].sig] = true
	}
	seen := map[ActSig]bool{}
	edited := map[string]bool{}
	for j := i + 1; j < k; j++ {
		a := &s.acts[j]
		if a.side {
			continue
		}
		if !before[a.sig] && !seen[a.sig] && a.sig != s.acts[i].sig {
			seen[a.sig] = true
			r.Before = append(r.Before, a.sig)
			r.BeforeCmds = append(r.BeforeCmds, a.call.Command)
		}
		if a.edits() && a.passed() {
			for _, p := range a.paths {
				edited[p] = true
			}
		}
	}
	for p := range edited {
		r.Edited = append(r.Edited, p)
	}
	slices.Sort(r.Edited)
	return r
}

// spokenBetween is whether the person typed a line between act i's result and
// act k's call, and whether a line stood there that is not known to be typed:
// one with no mark, or the client's note of an interrupt.
func (s *session) spokenBetween(i, k int) (human, untyped bool) {
	for _, l := range s.said {
		if l.side || l.step <= s.acts[i].end || l.step >= s.acts[k].step {
			continue
		}
		switch {
		case l.sig != trace.SignalNone || l.orig == trace.OriginUnknown:
			untyped = true
		case l.orig == trace.OriginPerson:
			human = true
		}
	}
	return human, untyped
}

// wordDelta is the words b has that a has not, and the reverse, in order.
func wordDelta(a, b []string) (added, removed []string) {
	in := func(w string, ws []string) bool { return slices.Contains(ws, w) }
	for _, w := range b {
		if !in(w, a) {
			added = append(added, w)
		}
	}
	for _, w := range a {
		if !in(w, b) {
			removed = append(removed, w)
		}
	}
	return added, removed
}

// corrections finds Correction episodes: the person refusing a call, a rule
// of theirs refusing one, the person stopping the agent after an act, and,
// with a lexicon, a line the person typed that turns the agent back. A line
// counts only when the agent acted since the person's previous line, and a "no"
// to a question the agent asked is an answer, not pushback. A peer's line and
// the client's own neither count nor spend that credit. In a session that
// marks no line as the person's or a peer's (a version before the mark; a
// queued prompt read as the person's from its turn flag alone is no mark), an
// unmarked line may be the person's, so it spends the credit,
// though it never counts as pushback; in a session with marks it spends
// nothing. A subagent's lines are never the person's. A queued prompt pairs
// with the next line of the same words the person types, its delivery, and
// the two are read once; a line of other words ends the wait.
func corrections(s *session, pushback func(string) bool) []Episode {
	var out []Episode
	for i := range s.acts {
		a := &s.acts[i]
		if a.result == nil || a.side {
			continue
		}
		switch a.result.Denied {
		case trace.DeniedByPerson:
			out = append(out, s.correction(a, "reject", a.end))
		case trace.DeniedByRule:
			out = append(out, s.correction(a, "block", a.end))
		}
	}
	marked := slices.ContainsFunc(s.said, func(l said) bool {
		return l.orig == trace.OriginPeer || l.orig == trace.OriginPerson && !l.queued
	})
	last := -1                  // the act the person's previous line came after
	pending := map[string]int{} // queued prompts not yet seen delivered, by text
	for _, l := range s.said {
		if l.side || l.sig == trace.SignalNone && !speaks(l.orig, marked) {
			continue
		}
		if t := strings.TrimSpace(l.text); l.sig == trace.SignalNone && l.orig == trace.OriginPerson {
			switch {
			case l.queued:
				pending[t]++
			case pending[t] > 0:
				pending[t]--
				continue
			default:
				clear(pending)
			}
		}
		acted := l.after > last
		last = l.after
		if l.after < 0 || !acted {
			continue
		}
		a := &s.acts[l.after]
		switch {
		case l.sig == trace.SignalInterrupt:
			out = append(out, s.correction(a, "interrupt", l.step))
		case l.afterQuestion && l.sig == trace.SignalNone && StartsNo(strings.TrimSpace(l.text)):
			// "no" to a question the agent asked is its answer.
		case l.sig == trace.SignalNone && l.orig == trace.OriginPerson && pushback != nil && pushback(strings.TrimSpace(l.text)):
			out = append(out, s.correction(a, "pushback", l.step))
		}
	}
	return out
}

// speaks is whether a line of origin o may be the person's: theirs, or
// unmarked in a session that marks none.
func speaks(o trace.Origin, marked bool) bool {
	return o == trace.OriginPerson || o == trace.OriginUnknown && !marked
}

func (s *session) correction(a *act, detail string, at int) Episode {
	k := key(Correction, a.sig, a.scope)
	k.Detail = detail
	return Episode{Key: k, Session: a.session, At: s.steps[at].At, From: a.step, To: at, Evidence: []int{at}}
}

// reverts finds SelfRevert episodes: an edit whose replacement undoes an
// earlier edit's in the same file (it puts back the old text in place of the
// new). An edit that undoes several earlier ones is one episode, at the
// latest of them.
//
// Cost: one look-up a change. prior holds the latest act that made each
// change, found by its file and its two texts, and an edit asks for its own
// change the other way round. Comparing every change with every one before
// it, each with two cleanings of a path, was quadratic in a session's edits
// (W8-A4).
func reverts(s *session) []Episode {
	var out []Episode
	prior := map[editKey]int{}
	for i := range s.acts {
		a := &s.acts[i]
		if a.side || !a.passed() || a.sig.Class != trace.ActEdit {
			continue
		}
	undo:
		for _, c := range a.call.Changes {
			// The edit undone took nothing away where c.New is empty: it
			// added text, and taking that out again is not read as a revert.
			if p, ok := prior[editKeyOf(c.Path, c.New, c.Old)]; ok && c.New != "" {
				k := key(SelfRevert, a.sig, a.scope)
				out = append(out, Episode{Key: k, Session: a.session, At: a.at,
					From: s.acts[p].step, To: a.end, Evidence: []int{a.step}})
				break undo
			}
		}
		for _, c := range a.call.Changes {
			prior[editKeyOf(c.Path, c.Old, c.New)] = i
		}
	}
	return out
}

// editKey is one change of an edit as reverts finds it: the file, and the
// text it took out and put in.
type editKey struct{ file, from, to string }

// editKeyOf is the key of a change to the file an agent wrote as p.
func editKeyOf(p, from, to string) editKey {
	return editKey{cleanPath(p), from, to}
}

// loops finds RetryLoop episodes: the identical call made again after it
// failed the identical way, two or more times in a row.
func loops(s *session, b Baseline) []Episode {
	var out []Episode
	for i := 0; i < len(s.acts); {
		a := &s.acts[i]
		if a.side || !a.failed() {
			i++
			continue
		}
		fp, _ := Fingerprint(a.sig, a.result, b)
		j := i + 1
		for j < len(s.acts) && sameFailure(a, &s.acts[j], fp, b) {
			j++
		}
		if j-i >= 3 {
			e := s.episode(RetryLoop, i, b)
			e.To = s.acts[j-1].end
			e.Evidence = nil
			for k := i; k < j; k++ {
				e.Evidence = append(e.Evidence, s.acts[k].end)
			}
			out = append(out, e)
		}
		i = j
	}
	return out
}

// sameFailure is whether c, a main-session act, is the identical call to a
// (the same tool with the same input) failing the identical way: the same
// fingerprint, or, for an output too short to have one, the same output.
func sameFailure(a, c *act, fp string, b Baseline) bool {
	if c.side || !c.failed() || c.call.Tool != a.call.Tool || string(c.call.Input) != string(a.call.Input) {
		return false
	}
	if f, _ := Fingerprint(c.sig, c.result, b); f != fp {
		return false
	}
	return fp != "" || strings.TrimSpace(c.result.Output) == strings.TrimSpace(a.result.Output)
}

// cleanPath is a path an agent wrote in the one spelling two paths that name
// the same file share.
func cleanPath(p string) string {
	return path.Clean(filepath.ToSlash(p))
}

func sortEpisodes(es []Episode) {
	slices.SortStableFunc(es, func(a, b Episode) int {
		if a.From != b.From {
			return a.From - b.From
		}
		return strings.Compare(string(a.Key.Kind), string(b.Key.Kind))
	})
}
