package gateout

import (
	"bytes"
	"regexp"
)

// tallied is the result of line read as one of a row's tally lines
// (table.tally): a line that counts the tests of a run, the first capture of
// its pattern the tests that ran and each one after it, where it has any, how
// many of them were skipped, or checked nothing for another reason. "pass" is a
// count with at least one test that was not skipped, "empty" is a count whose
// every test was, and "" is a line that is no tally line and a count that says
// nothing: none counted, more skipped than counted, or a number past nine
// digits. Such a count is no pass, so a run whose only count is one reads as
// no_summary, which no reader trusts.
//
// A pattern cannot compare its own two numbers (RE2 has no backreference), so
// the pattern finds them and this reads them. A line is matched first without
// allocating, and only a match is read again for its captures: most lines of a
// run's output match no tally line.
//
// A row with a skipList (ctest) has no skipped count on its tally line: rest,
// the output after line, holds the block that lists the skipped tests, and the
// count is the entries read there (skippedListed). A row with a total (swift)
// has no tally line: line is the run's heading and the count is on the line
// after it (totalled). A row with a verdict (unittest) has the count on line and
// the word that says how the run ended below it (worded). The two that read past
// one line of rest count what they read against the scan's budget (b).
func (b *budget) tallied(row *table, line, rest []byte) string {
	// total, verdict and skipList are pairs. A group written with one pattern
	// reads nothing, and never a pass: the second pattern is the one that says
	// how the run ended.
	if len(row.total) > 1 && row.total[0].Match(line) {
		return totalled(row.total[1], rest)
	}
	if len(row.verdict) > 1 && row.verdict[0].Match(line) {
		return b.worded(row.verdict, line, rest)
	}
	for _, pattern := range row.tally {
		if !pattern.Match(line) {
			continue
		}
		at := pattern.FindSubmatchIndex(line)
		tests, ok := tallyCount(line, at, 1)
		if !ok || tests == 0 {
			return ""
		}
		skipped, ok := uncheckedCount(line, at)
		if len(row.skipList) > 0 {
			skipped, ok = b.skippedListed(row, rest)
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

// totalled is the result of a run whose heading (table.total) has been read:
// rest is the output after it, and its first line is the run's count or the
// heading says nothing. Unlike a tally line's, a count of no test is an empty
// run: it is the whole run's, and no other line of the runner says it ran none.
func totalled(count *regexp.Regexp, rest []byte) string {
	line := rest
	if i := bytes.IndexByte(rest, '\n'); i >= 0 {
		line = rest[:i]
	}
	line = trimCR(line)
	at := count.FindSubmatchIndex(line)
	if at == nil {
		return ""
	}
	tests, ok := tallyCount(line, at, 1)
	skipped, known := uncheckedCount(line, at)
	switch {
	case !ok || !known || skipped > tests:
		return ""
	case skipped == tests:
		return "empty"
	}
	return "pass"
}

// uncheckedCount is the sum of the captures after the first in line, at being
// the submatch indices of its match: the tests of the run that checked nothing,
// which a runner may count under more words than one (skipped, incomplete). It is
// no count (false) where one of them is none.
func uncheckedCount(line []byte, at []int) (int, bool) {
	sum := 0
	for n := 2; 2*n < len(at); n++ {
		count, ok := tallyCount(line, at, n)
		if !ok {
			return 0, false
		}
		sum += count
	}
	return sum, true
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

// worded is the result of a run whose count line (table.verdict) is line: rest
// is the output after it, and the first line of it that is not blank is the
// run's verdict or the count says nothing. Another program's OK further down is
// not the run's, and a count a pipe kept without its verdict is no pass. A run
// whose every test was skipped checked nothing, and one with more skipped than
// ran says nothing, as in the other counts here.
func (b *budget) worded(verdict []*regexp.Regexp, line, rest []byte) string {
	if len(verdict) < 2 {
		return ""
	}
	word := b.firstLine(rest)
	at := verdict[1].FindSubmatchIndex(word)
	if at == nil {
		return ""
	}
	tests, ok := tallyCount(line, verdict[0].FindSubmatchIndex(line), 1)
	skipped, known := tallyCount(word, at, 1)
	switch {
	case !ok || !known || skipped > tests:
		return ""
	case skipped == tests:
		return "empty"
	}
	return "pass"
}

// firstLine is the first line of text that is not blank, nil where every one
// is, without the carriage return a CRLF output ends it with (trimCR). The
// blank lines before it are counted against the scan's budget (b, nil for
// none: over), and past the budget there is none.
func (b *budget) firstLine(text []byte) []byte {
	for len(text) > 0 {
		line := text
		if i := bytes.IndexByte(text, '\n'); i >= 0 {
			line, text = text[:i], text[i+1:]
		} else {
			text = nil
		}
		if b.over(len(line) + 1) {
			return nil
		}
		if line = trimCR(line); len(line) > 0 {
			return line
		}
	}
	return nil
}
