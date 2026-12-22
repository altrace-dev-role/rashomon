package gateout

// maxEnded is how many rows with end lines (table.ends) one read tracks.
// TestMO1_EndLineRowsFitTheirTrack counts the rows that have them against it,
// so a row added past it fails there and not in a run.
const maxEnded = 4

// endSlot is the place of program's row among the rows that have end lines, in
// table order, or -1 where it has none. program is a row's own word, as the
// parser of a matched line is (never an alias).
func endSlot(program string) int {
	slot := 0
	rows := tables()
	for i := range rows {
		if len(rows[i].ends) == 0 {
			continue
		}
		if rows[i].program == program {
			return slot
		}
		slot++
	}
	return -1
}

// endTrack is what classify saw, row by row, of the lines of rows with end
// lines: the number (from 1) of the last result line, of either kind, and of
// the last end line, and which kinds of result there were. A row's results
// count only where its end line stands after its last result line, so a run
// that printed a result and was then cut, or went on to another unit, is no
// pass. Each row has its own place: a script that runs one runner and then
// another must not let the second's end line close the first's run. A row that
// printed a line that leaves its run unproven ("unproven": a failure line of a
// script's output, a task that hides a pass) is marked once, wherever the line
// stands, and then closes nothing.
type endTrack [maxEnded]struct {
	program     string
	result, end int
	pass, empty bool
	unproven    bool
}

// note records one line of the row in slot: result is "pass", "empty",
// "unproven" or "ended", and n the line's number. A slot past the track
// records nothing, so that row never reads a pass: it fails closed.
func (t *endTrack) note(slot int, program, result string, n int) {
	if slot >= len(t) {
		return
	}
	g := &t[slot]
	g.program = program
	switch result {
	case "pass":
		g.pass, g.result = true, n
	case "empty":
		g.empty, g.result = true, n
	case "unproven":
		g.unproven = true
	default:
		g.end = n
	}
}

// closed names, for the pass lines and for the empty lines the track holds,
// the first row (in table order) whose end line stands after its last result
// line, and is "" where no row has one. A row whose end line is missing, or
// stands before its last result line, or that is marked unproven, says nothing
// of the run.
func (t *endTrack) closed() (pass, empty string) {
	for i := range t {
		g := &t[i]
		if g.unproven || g.end <= g.result {
			continue
		}
		if g.pass {
			pass = fallback(pass, g.program)
		}
		if g.empty {
			empty = fallback(empty, g.program)
		}
	}
	return pass, empty
}
