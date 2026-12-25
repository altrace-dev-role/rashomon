package shape

// guardWalk reads, stage by stage in line order, whether a `||` stands before
// a stage in its own and-or list or in the list of a group around it, so that
// the stage may have been skipped on a line that exits 0: the commit of `git
// diff --cached --quiet || git commit -m x`, and of `a || { b && git commit;
// }`. A `;`, a `&` and a newline that ends a command start a new list, which is
// skipped only where the group it stands in is. A `||` inside a group that has
// closed guards nothing after it, and neither does one inside `[[ ]]`. The
// reading errs toward guarded: `a || b && c` reads c as guarded, though a line
// that exits 0 ran it, and so is everything past a `case`, whose patterns
// close with a paren none opened, and past a close that meets another kind of
// opener, where the walk has lost which group it is in.
type guardWalk struct {
	toks []token
	pos  int // the stage read next
	// in is whether the group around the stage is itself guarded, and now
	// whether the stage is: in, or past a `||` of its list.
	in, now bool
	outer   []guardLevel // the same two for each group still open
	lost    bool         // past a case or a close of another kind: every stage reads as guarded
}

// guardLevel is the list around a group, and closer the word that closes the
// group: `)`, `}`, `fi` or `done`.
type guardLevel struct {
	in, now bool
	closer  string
}

// at is whether the stage that starts at stage is guarded. Asked in line
// order, as eachCommand gives the stages, all the asks are one pass.
func (g *guardWalk) at(stage int) bool {
	for g.pos < stage && !g.lost {
		g.step()
	}
	return g.now || g.lost
}

// step reads the stage at pos and the separator that ends it. A keyword the
// newline after it ends (`}`, `fi`) is a stage of its own, and what follows a
// new list. A `{` past the stage's own first words opens a group too: the
// shell reads one after `time`, `function f` and `f()`.
func (g *guardWalk) step() {
	from := g.keywords()
	if from > g.pos && from < len(g.toks) && g.toks[from].nlBefore {
		g.pos, g.now = from, g.in
		return
	}
	if from < len(g.toks) && bareWord(g.toks[from], "[[") {
		for from < len(g.toks) && !bareWord(g.toks[from], "]]") {
			from++
		}
	}
	e, next := stageEnd(g.toks, min(from, len(g.toks)))
	for _, t := range g.toks[min(from, e):e] {
		switch {
		case t.meta && t.text == "(":
			g.open(")")
		case t.meta && t.text == ")":
			g.close(")")
		case bareWord(t, "{"):
			g.open("}")
		}
	}
	g.pos = next
	switch {
	case e == len(g.toks):
	case e == next, g.toks[e].text == ";", g.toks[e].text == "&":
		g.now = g.in
	case g.toks[e].text == "||":
		g.now = true
	}
}

// keywords reads the words and parens in command position that open or close
// a group, from pos on, and is the index of the first token past them: the
// stage's own command, or where the stage ends.
func (g *guardWalk) keywords() int {
	j := g.pos
	for ; j < len(g.toks) && (j == g.pos || !g.toks[j].nlBefore); j++ {
		t := g.toks[j]
		if t.meta && t.text == "(" {
			g.open(")")
			continue
		}
		if t.meta || t.opaque || t.quotedAt >= 0 {
			return j
		}
		switch t.text {
		case "{":
			g.open("}")
		case "if":
			g.open("fi")
		case "while", "until", "for", "select":
			g.open("done")
		case "}", "fi", "done":
			g.close(t.text)
		case "case":
			g.lost = true
		case "!", "time", "then", "else", "elif", "do":
		default:
			return j
		}
	}
	return j
}

// open enters a group that closer closes, which is guarded where the stage it
// opens in is.
func (g *guardWalk) open(closer string) {
	g.outer = append(g.outer, guardLevel{g.in, g.now, closer})
	g.in = g.now
}

// close leaves it for the list around it, where closer is the word that
// closes it; a `}` that meets a `(` has an opener the walk did not see, and
// the walk is lost. A close with none open is passed.
func (g *guardWalk) close(closer string) {
	n := len(g.outer)
	if n == 0 {
		return
	}
	level := g.outer[n-1]
	if level.closer != closer {
		g.lost = true
		return
	}
	g.in, g.now = level.in, level.now
	g.outer = g.outer[:n-1]
}
