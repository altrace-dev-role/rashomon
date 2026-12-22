package shape

// pathBudget is how many walks of a line runsAround makes in all, over every
// runner group of the line, before it answers for the paths it has not walked:
// hidden. It is as many runs as runShells makes for a line at the most groups
// maxRunnerGroups lets one hold, four runs each, so the path walk costs no
// more than the reading it follows.
//
// It counts walks, not choices: a && b && c && d && e && make test has six
// ends, five of which fail before the runner and end 1, and reads as it did;
// a bound on choices would have made this common shape hidden.
const pathBudget = 256

// settle makes the choice that a pending status (evalState.either) stands
// for, where the status is read: the walk's next choice, success unless the
// walk fails it. It leaves a status that is not pending as it is, so every
// run but the path walk's, which sets none, is the run it was.
func (ev *evaluator) settle(st *evalState) {
	if !st.either {
		return
	}
	st.either = false
	fail := ev.used < len(ev.vec) && ev.vec[ev.used]
	ev.used++
	if fail {
		st.status = 1
	}
}

// runsAround reports whether the line, run with runner group g passing, ends
// 0 on some path on which g never ran: a guard that skips the runner and
// leaves the line a success, `[ -f package.json ] || exit 0; npm test` or `if
// [ -f package.json ]; then npm test; fi`. The runner's exit speaks for the
// line's only if every path that ends 0 ran it; where one does not, a pass is
// not the runner's, and the line is read as hiding its status.
//
// runShells walks one path, on which every command but the runner succeeds,
// so a guard is passed there and the runner runs. Here each command that may
// fail (a test, a cd, any program the line runs that is not a recognised
// runner: opOther and opCd) is a choice, made where its status is first read
// (settle), and the walk goes through the choices depth first: the first walk
// takes every one as success, as runShells does, and each next flips the last
// success to a failure and goes on from there. The end of a walk that is not
// known (-1, or a run that cannot go on) counts as 0, so that `[ -f x ] ||
// exit $RC; npm test` is read as hiding too.
//
// Only a group runShells found the runner of, running, is walked: a runner
// that the first walk never reaches is null, as it was. walks is the budget
// shared by the groups of the line; past pathBudget the answer is true, never
// null: hidden is the side of the two that says less of a pass.
func (p *lineParser) runsAround(l list, g int, walks *int) bool {
	var vec []bool
	for {
		if *walks >= pathBudget {
			return true
		}
		*walks++
		ev := &evaluator{p: p, target: g, choose: true, vec: vec}
		st := &evalState{vars: map[string]int{}}
		ev.list(st, l, false)
		ev.settle(st)
		if !ev.ran && (st.lost || st.status <= 0) {
			return true
		}
		next, ok := nextChoices(vec, ev.used)
		if !ok {
			return false
		}
		vec = next
	}
}

// nextChoices is the choices after cur in depth-first order, for a walk of
// cur that read used choices (a choice past the end of cur read as success):
// the last success among them becomes a failure and the choices after it are
// dropped, to be read as success again. False where none is left.
func nextChoices(cur []bool, used int) ([]bool, bool) {
	next := make([]bool, used)
	copy(next, cur)
	for i := used - 1; i >= 0; i-- {
		if !next[i] {
			next[i] = true
			return next[:i+1], true
		}
	}
	return nil, false
}
