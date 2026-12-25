package gateout

import "bytes"

// skippedListed is how many tests the block of skipped tests lists after a
// count line (table.skipList): rest is the output that follows the line, and
// the row's skipList is the block's heading and the pattern of one entry.
//
// The heading is looked for from the first line of rest, and the search stops
// at the first line that a tally or a fail pattern of the row matches, which is
// the count line of a later run (or its fail line). That block is the later
// run's, so none is read for this one: without the stop, an output of many
// count lines read each of them through the whole output, which is quadratic in
// a hook that runs on every tool call, and with it the searches of two count
// lines never share a line. Once the heading is found the block is the lines
// that start with a tab, and it ends at the first line that does not (a blank
// line, the next run's first line, the end of the output). Only the lines that
// match the entry pattern count, so a line of another kind is read past and
// counted by nothing: ctest lists a test it did not run for a reason that is no
// skip ("(Disabled)") in the same block, and the count line it prints leaves
// that test out of its total.
//
// A pipe that cuts the output inside the block leaves fewer entries than were
// printed, and a count with fewer skipped than tests reads as a pass. No line
// of the block says how many there were, so the cut is not seen (`| head`).
//
// The list is a pair, the heading and the entry. One written with fewer patterns
// cannot count what a run skipped, so it is no count (false) and its tally line
// reads nothing, never a pass. A line is read without the carriage return a
// CRLF output ends it with (trimCR).
//
// Each line read ahead is counted against the scan's budget (b, nil for none:
// over), as the scan's own lines are: one count line before a megabyte that
// holds no heading was read to its end with no look at the clock. Past the
// budget there is no count, and scan keeps nothing of the read.
func (b *budget) skippedListed(row *table, rest []byte) (int, bool) {
	if len(row.skipList) < 2 {
		return 0, false
	}
	heading, entry := row.skipList[0], row.skipList[1]
	listed, count := false, 0
	for len(rest) > 0 {
		line := rest
		if i := bytes.IndexByte(rest, '\n'); i >= 0 {
			line, rest = rest[:i], rest[i+1:]
		} else {
			rest = nil
		}
		if b.over(len(line) + 1) {
			return 0, false
		}
		line = trimCR(line)
		switch {
		case !listed && heading.Match(line):
			listed = true
		case !listed && (matches(row.tally, line) || matches(row.fail, line)):
			return 0, true
		case !listed:
			// A line between the count line and the heading: the time, a label summary.
		case len(line) == 0 || line[0] != '\t':
			return count, true
		case entry.Match(line):
			count++
		}
	}
	return count, true
}
