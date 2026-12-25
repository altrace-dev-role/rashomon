package shape

import (
	"slices"
	"strings"
)

// runnerWords is what runnerDigest digests: the words of the runner whose
// program is the token at i, to the end of its command, with its
// redirections left out, so that `make test 2>&1 | tail` and a later plain
// `make test` are the same runner, and with the tokens of drop left out, its
// verdict flags (verdictDrop), so that `pytest -q` and `pytest` are too. A
// word glued to the one before it, an operator inside a word and a word this
// tokenizer split where the shell may not are marked, so that only the same
// tokens are the same runner.
func (p *lineParser) runnerWords(i, end int, drop []int) string {
	return p.markedWords(i, end, i, drop)
}

// workKey is the key a line's runner groups are kept by: the runner's list,
// its row's name as sameWork reads it, and the words after the row's words,
// its verdict flags (drop) left out, marked as runnerWords marks them. Two
// runs whose words differ only before their arguments -- a launcher (`uv run
// --with pytest pytest X`), the interpreter's -m form (`python3 -m pytest
// X`), a leading flag -- or only in a verdict flag (`pytest -q X`) are one
// runner: the abstract run gives them one outcome, as it gives the runs of
// the same words, so `(uv run pytest X || python3 -m pytest X) | tail` is a
// runner whose status tail hides, not two runners of which one is never
// reached. Arguments that differ are runners that differ.
func (p *lineParser) workKey(list, name string, from, end int, drop []int) string {
	return list + "\x00" + workName(name) + "\x00\x00" + p.markedWords(from, end, from-1, drop)
}

// markedWords is the words of toks[from:end], redirections and the tokens of
// drop left out, joined by NUL, each marked: a separator, an opaque word, and
// a word glued to the one before it where it stands after toks[first]. The
// words stand in line order, so drop is walked beside them with one index,
// where a search of it for each word cost the two lengths multiplied; it is
// put in that order first where verdictDrop left it otherwise, the `--` it
// leaves out being its last entry and not its greatest.
func (p *lineParser) markedWords(from, end, first int, drop []int) string {
	var words []string
	if !slices.IsSorted(drop) {
		drop = slices.Sorted(slices.Values(drop))
	}
	d := 0
	for _, j := range p.words(from, end) {
		for d < len(drop) && drop[d] < j {
			d++
		}
		if d < len(drop) && drop[d] == j {
			continue
		}
		t := p.toks[j]
		w := t.text
		if t.meta {
			w = "\x01" + w
		}
		if t.opaque {
			w = "\x02" + w
		}
		if t.glued && j > first {
			w = "\x03" + w
		}
		words = append(words, w)
	}
	return strings.Join(words, "\x00")
}

// runnerDigest is the keyed digest of runner group g's words. Like the shape
// digest, compared and never printed; the domain is a name no tool has. Nil
// when a cd, pushd or popd past the line's leading fold ran before it: where
// it ran is then not known to either digest, so it neither is nor gets a
// follow-up.
func (p *lineParser) runnerDigest(g int, key []byte) *string {
	if p.runners[g].displaced {
		return nil
	}
	d := digest(key, "\x00runner", p.runners[g].key)
	return &d
}

// writtenDigest is runner group g's digest as a record before
// VerdictFlagsRulesVersion wrote it, d being its runnerDigest, never nil
// here: the digest of its first run's words with none left out
// (runnerGroup.written) where the reading left a verdict flag out of them,
// and d itself where it left none out, the words being the same. Its callers
// ask it only where d is set, so it is set exactly where the runner digest
// is, and a line with no verdict flag digests nothing more.
func (p *lineParser) writtenDigest(g int, key []byte, d *string) *string {
	if p.runners[g].written == "" {
		return d
	}
	w := digest(key, "\x00runner", p.runners[g].written)
	return &w
}

// displace marks each runner that a cd, pushd or popd ran before on the
// line, other than the leading cd steps the program search steps over, which
// all start before after, the index past them where both readings step over
// the same ones (agreedFold). The first such cd decides for every runner: a
// group is displaced where its last run stands past it.
func (p *lineParser) displace(after int) {
	first := -1
	for _, s := range p.simples {
		if s.op != opCd || s.start < after {
			continue
		}
		if first < 0 || s.start < first {
			first = s.start
		}
	}
	if first < 0 {
		return
	}
	for g := range p.runners {
		p.runners[g].displaced = first < p.runners[g].last
	}
}

// evalState is the abstract run's state: the last status (-1 not known),
// the variables an assignment set, and the two options.
type evalState struct {
	status            int
	vars              map[string]int
	errexit, pipefail bool
	// exited: an exit, or errexit, ended the line (or its subshell). lost:
	// the run cannot go on, a status it branches on not being known.
	exited, lost bool
	// either: the status is the last command's, which may have failed: a
	// choice the path walk (runsAround) makes where the status is first read
	// (settle). Only that walk sets it, and a command that the next one
	// overwrites is never read, so it never costs a choice.
	either bool
	// trail and top: the assignments made to vars since a copy of it was first
	// taken, which every state copied from one another shares, and how many of
	// them this state sees (copy). Nil and 0 until a copy is taken.
	trail *varTrail
	top   int
}

// varTrail is what the assignments of a state and its copies overwrote in the
// one map they share, newest last: enough to take each back (evalState.sync).
type varTrail struct {
	undo []varUndo
}

// varUndo is one assignment's name and what vars held for it before: its
// value, or no entry.
type varUndo struct {
	name string
	old  int
	had  bool
}

// copy is the state a subshell starts in: st's, not yet exited. It shares
// st's map of variables and does not copy it: copied for each pipe's stage,
// subshell and background command, the map cost a line of n assignments and n
// stages n squared. What the copy assigns is written to the trail (keep), and
// st takes it back when it next reads or assigns a variable or is copied
// again (sync), so the copy's assignments end with it, as a subshell's do.
// The copy is run to its end before st runs on, as every caller does.
func (st *evalState) copy() *evalState {
	if st.trail == nil {
		st.trail = &varTrail{}
	}
	st.sync()
	c := *st
	c.exited = false
	return &c
}

// sync takes back, newest first, the assignments on the trail that st does
// not see: those of the copies of st that have run to their end.
func (st *evalState) sync() {
	if st.trail == nil {
		return
	}
	undo := st.trail.undo
	for len(undo) > st.top {
		u := undo[len(undo)-1]
		undo = undo[:len(undo)-1]
		if u.had {
			st.vars[u.name] = u.old
		} else {
			delete(st.vars, u.name)
		}
	}
	st.trail.undo = undo
}

// keep writes to the trail what vars holds for name, before st assigns it, so
// that the state st was copied from can take the assignment back (sync). A
// state no copy was taken of or from has no trail and keeps nothing.
func (st *evalState) keep(name string) {
	st.sync()
	if st.trail == nil {
		return
	}
	old, had := st.vars[name]
	st.trail.undo = append(st.trail.undo, varUndo{name, old, had})
	st.top++
}

type evaluator struct {
	p      *lineParser
	target int
	fail   bool
	zsh    bool // errexit never fires, as in zsh under Claude Code's wrapper
	ran    bool

	// choose, vec and used belong to the path walk (runsAround), which lets a
	// command that may fail fail: vec is the choices it was given, in the
	// order the walk reads them (a read past its end is 0, success), and used
	// is how many it read (settle).
	choose bool
	vec    []bool
	used   int
}

// runShells runs the line with runner group g failing and then passing, as
// bash runs it and, where a set on the line turns errexit on, again as zsh
// runs it inside Claude Code's `eval '<line>' && ...` wrapper, where errexit
// never fires. It returns the two exit statuses and whether the runner ran;
// -1 for both where either run cannot tell, or where the two shells disagree
// on whether the runner's status reaches the line's: the record does not say
// which shell ran it.
func (p *lineParser) runShells(l list, g int) (f, pass int, ran bool) {
	f, ran = p.run(l, g, true, false)
	// Whether the runner is reached depends only on what runs before it, the
	// same in both runs, so ran comes from the first.
	pass, _ = p.run(l, g, false, false)
	if !p.errexit {
		// Without errexit the two shells run it alike.
		return f, pass, ran
	}
	zf, zran := p.run(l, g, true, true)
	// As above: zran comes from the first of the two zsh runs.
	zpass, _ := p.run(l, g, false, true)
	if zf < 0 || zpass < 0 || (f == 0 || f == pass) != (zf == 0 || zf == zpass) {
		return -1, -1, ran && zran
	}
	return f, pass, ran && zran
}

// run runs the line with runner group g failing (fail) or passing, every
// other recognised runner passing, errexit never firing where zsh, and
// returns its exit status, -1 when it cannot tell, and whether the runner
// ran.
func (p *lineParser) run(l list, g int, fail, zsh bool) (int, bool) {
	ev := &evaluator{p: p, target: g, fail: fail, zsh: zsh}
	st := &evalState{vars: map[string]int{}}
	ev.list(st, l, false)
	if st.lost {
		return -1, ev.ran
	}
	return st.status, ev.ran
}

// list runs l. noErr: errexit is ignored here.
func (ev *evaluator) list(st *evalState, l list, noErr bool) {
	for _, it := range l.items {
		if st.exited || st.lost {
			return
		}
		if it.bg {
			// Its status is no one's: the line goes on with 0.
			ev.andOr(st.copy(), it.ao, true)
			st.status = 0
			st.either = false
			continue
		}
		ev.andOr(st, it.ao, noErr)
	}
}

func (ev *evaluator) andOr(st *evalState, ao andOr, noErr bool) {
	for k, pl := range ao.pipes {
		if k > 0 {
			ev.settle(st)
			if st.status < 0 {
				st.lost = true
				return
			}
			if ao.ops[k-1] == "&&" && st.status != 0 || ao.ops[k-1] == "||" && st.status == 0 {
				continue
			}
		}
		// errexit ignores every pipeline of the list but the last, and a
		// negated one.
		ignored := noErr || k < len(ao.pipes)-1 || pl.neg
		ev.pipeline(st, pl, ignored)
		if st.exited || st.lost {
			return
		}
		if st.errexit && !ignored && !ev.zsh {
			ev.settle(st)
		}
		if st.errexit && !ignored && !ev.zsh && st.status != 0 {
			if st.status < 0 {
				st.lost = true
				return
			}
			st.exited = true
			return
		}
	}
}

func (ev *evaluator) pipeline(st *evalState, pl pipeline, noErr bool) {
	if len(pl.stages) == 1 {
		ev.command(st, pl.stages[0], noErr)
		if st.exited || st.lost {
			return
		}
	} else {
		// Each stage is a subshell; the status is the last stage's, or under
		// pipefail the last that failed.
		statuses := make([]int, len(pl.stages))
		for n, c := range pl.stages {
			sub := st.copy()
			ev.command(sub, c, noErr)
			if sub.lost {
				st.lost = true
				return
			}
			if st.pipefail || n == len(pl.stages)-1 {
				// Only a stage whose status the pipeline reads is a choice.
				ev.settle(sub)
			}
			statuses[n] = sub.status
		}
		s := statuses[len(statuses)-1]
		if st.pipefail {
			s = 0
			for _, x := range statuses {
				if x != 0 {
					s = x
				}
			}
		}
		for _, x := range statuses {
			if x < 0 && (st.pipefail || s < 0) {
				s = -1
			}
		}
		st.status = s
		st.either = false
	}
	if pl.neg {
		ev.settle(st)
	}
	if pl.neg && st.status >= 0 {
		if st.status == 0 {
			st.status = 1
		} else {
			st.status = 0
		}
	}
}

func (ev *evaluator) command(st *evalState, c command, noErr bool) {
	switch c := c.(type) {
	case *simple:
		ev.simple(st, c)
		// A command the line runs that may fail leaves a status the path walk
		// may take as failed: any but a recognised runner, an assignment, a
		// set, an exit, a true or a false, whose status the run knows.
		st.either = ev.choose && (c.op == opOther || c.op == opCd)
	case *subshell:
		sub := st.copy()
		ev.list(sub, c.body, noErr)
		if sub.lost {
			st.lost = true
			return
		}
		st.either = sub.either
		st.status = sub.status
	case *group:
		ev.list(st, c.body, noErr)
	case *ifCmd:
		for k, cond := range c.conds {
			ev.list(st, cond, true)
			if st.exited || st.lost {
				return
			}
			ev.settle(st)
			if st.status < 0 {
				st.lost = true
				return
			}
			if st.status == 0 {
				ev.list(st, c.bodies[k], noErr)
				return
			}
		}
		if c.els != nil {
			ev.list(st, *c.els, noErr)
			return
		}
		st.status = 0
	case *loop:
		if c.unsure {
			st.lost = true
			return
		}
		st.status = 0
		st.either = false
	}
}

func (ev *evaluator) simple(st *evalState, c *simple) {
	switch c.op {
	case opFalse:
		st.status = 1
	case opStatusRead:
		st.status = -1
	case opAssign:
		for _, a := range c.assigns {
			st.keep(a.name)
			st.vars[a.name] = ev.value(st, a.val)
		}
		st.status = 0
	case opSet:
		for _, o := range c.opts {
			if o.errexit {
				st.errexit = o.on
			} else {
				st.pipefail = o.on
			}
		}
		st.status = 0
	case opExit:
		switch len(c.args) {
		case 0:
		case 1:
			st.status = ev.value(st, c.args[0])
		default:
			// Too many arguments: bash does not exit.
			st.lost = true
			return
		}
		st.exited = true
	case opRunner:
		st.status = 0
		if c.runner == ev.target {
			ev.ran = true
			if ev.fail && !c.hides {
				st.status = 1
			}
		}
	default:
		st.status = 0
	}
}

// value is v's number in st, -1 when it is not known.
func (ev *evaluator) value(st *evalState, v value) int {
	switch v.kind {
	case valLiteral:
		return v.n
	case valStatus:
		ev.settle(st)
		return st.status
	case valVar:
		st.sync()
		if n, ok := st.vars[v.name]; ok {
			return n
		}
	}
	return -1
}
