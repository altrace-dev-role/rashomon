package gateout

// tallied is the result of line read as one of a row's tally lines
// (table.tally): a line that counts the tests of a run, the first capture of
// its pattern the tests that ran and the second, where it has one, how many of
// them were skipped. "pass" is a count with at least one test that was not
// skipped, "empty" is a count whose every test was, and "" is a line that is no
// tally line and a count that says nothing: none counted, more skipped than
// counted, or a number past nine digits. Such a count is no pass, so a run
// whose only count is one reads as no_summary, which no reader trusts.
//
// A pattern cannot compare its own two numbers (RE2 has no backreference), so
// the pattern finds them and this reads them. A line is matched first without
// allocating, and only a match is read again for its captures: most lines of a
// run's output match no tally line.
//
// A row with a skipList (ctest) has no skipped count on its tally line: rest,
// the output after line, holds the block that lists the skipped tests, and the
// count is the entries read there (skippedListed).
func tallied(row *table, line, rest []byte) string {
	for _, pattern := range row.tally {
		if !pattern.Match(line) {
			continue
		}
		at := pattern.FindSubmatchIndex(line)
		tests, ok := tallyCount(line, at, 1)
		if !ok || tests == 0 {
			return ""
		}
		skipped, ok := tallyCount(line, at, 2)
		if len(row.skipList) > 0 {
			skipped, ok = skippedListed(row, rest), true
		}
		switch {
		case !ok || skipped > tests:
			return ""
		case skipped == tests:
			return "empty"
		}
		return "pass"
	}
	return ""
}

// tallyCount is the number the n-th capture holds in line, at being the
// submatch indices of its match. A capture the pattern does not have, or that
// took no part in the match, counts none: a count line with no skipped count
// skipped none. A capture that holds more than nine digits, or a byte that is
// no digit, is not a count (false).
func tallyCount(line []byte, at []int, n int) (int, bool) {
	if 2*n+1 >= len(at) || at[2*n] < 0 {
		return 0, true
	}
	digits := line[at[2*n]:at[2*n+1]]
	if len(digits) == 0 || len(digits) > 9 {
		return 0, false
	}
	count := 0
	for _, d := range digits {
		if d < '0' || d > '9' {
			return 0, false
		}
		count = count*10 + int(d-'0')
	}
	return count, true
}
