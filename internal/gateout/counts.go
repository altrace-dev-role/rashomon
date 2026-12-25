package gateout

import (
	"bytes"
	"regexp"
	"strconv"
	"sync"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// countsRE holds the two patterns pytestCounts reads with, compiled on its
// first call and never at init (RES-2): only a pytest summary line is read.
var countsRE struct {
	sync.Once
	line, word *regexp.Regexp
}

// maxCount is the largest count kept from a line: nine digits, as a tally
// line's (tallyCount), and two of them add up within any int.
const maxCount = 999_999_999

// pytestCounts is the number beside each outcome word of line, where line is
// pytest's summary in one of its two strict forms, the signature's (tables'
// sig): bare, or between runs of '='. The form is numbers and closed words
// only, so no test name and no other text can reach the counts. A line in no
// strict form, a count or a sum of two past nine digits (tallyCount's bound), a
// summary with subtests passed, or a carriage return left inside the line gives
// nil: a count of nineteen digits and one more beside it wrapped to a negative
// number, which no run printed. A number is kept only under a word
// of store.CountWords (item 7 R1): pytest's "error", its singular, is read as
// "errors"; warnings and rerun name no field and are not kept.
//
// Cost: one anchored match over the line, then one pass for its words; run
// only on a line the pytest row already matched as a pass or a fail.
func pytestCounts(line []byte) *store.GateCounts {
	countsRE.Do(func() {
		countsRE.line = regexp.MustCompile(`^(=+ ` + pytestSummary + ` =+|` + pytestSummary + `)$`)
		countsRE.word = regexp.MustCompile(`(\d+) ` + pytestOutcomes)
	})
	line = bytes.TrimSuffix(line, []byte{'\r'})
	if !countsRE.line.Match(line) {
		return nil
	}
	var c store.GateCounts
	for _, m := range countsRE.word.FindAllSubmatch(line, -1) {
		n, err := strconv.Atoi(string(m[1]))
		if err != nil || n > maxCount {
			return nil
		}
		word := string(m[2])
		if word == pytestSubtests {
			// A summary with subtests keeps no counts: no build kept a
			// number from one before the phrase joined pytestOutcomes, and
			// a new kept value needs its consent words first.
			return nil
		}
		if word == "error" {
			word = "errors"
		}
		if field := c.Count(word); field != nil {
			if *field += n; *field > maxCount {
				return nil
			}
		}
	}
	return &c
}

// summaryCounts gathers the counts of an output's pytest summary lines as
// Classify reads them: n is how many lines gave counts, and counts and result
// are the last such line's. Classify keeps them only where n is 1 and result
// is the kind it returns: an output holding two summaries (a wrapper that ran
// pytest twice, a rerun after a failure) holds two runs, and one line's
// numbers are not the call's, so it keeps none (R5: silent).
type summaryCounts struct {
	n      int
	counts *store.GateCounts
	result string
}

// read takes line's counts where parser and result say the pytest row read it
// as a pass or a fail.
func (s *summaryCounts) read(line []byte, parser, result string) {
	if parser != "pytest" || result != "pass" && result != "fail" {
		return
	}
	if c := pytestCounts(line); c != nil {
		s.n, s.counts, s.result = s.n+1, c, result
	}
}

// of is the counts for a call Classify read as result by parser, nil unless
// one pytest summary line gave them and decided it.
func (s *summaryCounts) of(parser, result string) *store.GateCounts {
	if s.n != 1 || parser != "pytest" || s.result != result {
		return nil
	}
	return s.counts
}
