package directive

// passEnd is what the pass knows of the file's end besides the typed lines
// and the counts: the last compact_boundary it kept, and the cut and the
// window ReadAt returns beside it (CMP1); lost is pass.lost.
type passEnd struct {
	last, cut Boundary
	window    []string
	lost      int
}

// endOf is the pass's passEnd for a file whose last line is line end-1. It
// runs after walk, which marks the uuids the file holds twice.
func (p *pass) endOf(end int) passEnd {
	return passEnd{last: p.last, cut: p.cutAt(end), window: p.windowOf(), lost: p.lost}
}

// cutAt is Reading.Cut (CMP1). Claude Code writes a compaction's
// compact_boundary row only after its SessionStart hooks have run, so a
// compact start finds the file without this compaction's own row: none at a
// session's first compaction, and at a later one the row of the compaction
// before, which as a cut would drop every instruction typed since. Everything
// in the file is before this compaction, so the cut is the file's end (end,
// one past its last line) and the key is the uuid of the last kept record.
//
// The one exception is a client that writes the row first: when the last
// compact_boundary has no assistant record and no typed line after it, the
// conversation has not gone on since that row, so it is this compaction's own
// and stays the cut and the key, as it was before.
//
// logicalParentUuid is not read for any of this. It names the record before
// the row in only 14 of the 84 real compactions the card read, and in all 84
// the record before the row in file order was older than the hook's start.
func (p *pass) cutAt(end int) Boundary {
	if len(p.kept) == 0 {
		return Boundary{}
	}
	if n := len(p.bounds); n > 0 && !p.wentOnAfter(p.bounds[n-1]) {
		return p.last
	}
	return Boundary{UUID: p.kept[len(p.kept)-1].uuid, Line: end}
}

// wentOnAfter says the conversation went on after the kept record at index i:
// a kept record after it is an assistant record or a typed line.
func (p *pass) wentOnAfter(i int) bool {
	for j := i + 1; j < len(p.kept); j++ {
		if k := &p.kept[j]; k.agent || k.typed != 0 {
			return true
		}
	}
	return false
}

// windowOf is Reading.Window (CMP1): the uuid of every kept record between the
// last compact_boundary and the one before it, neither row included, in file
// order. A uuid the file holds twice is left out, so a repeat can never stand
// for another compaction's record and a briefing owed is given again, never
// skipped. With no compact_boundary there is no window.
func (p *pass) windowOf() []string {
	n := len(p.bounds)
	if n == 0 {
		return nil
	}
	from := 0
	if n > 1 {
		from = p.bounds[n-2] + 1
	}
	var out []string
	for j := from; j < p.bounds[n-1]; j++ {
		if k := &p.kept[j]; !k.dup {
			out = append(out, k.uuid)
		}
	}
	return out
}
