package shape

import (
	"encoding/json"
	"math"
	"path"
	"strings"
)

// RunnerLimit is the time limit a line put on the runner whose exit status it
// hid, in milliseconds: the smallest `timeout DURATION` that stands right
// before a run of that runner (runnerPrefix reads past it). `timeout 60 go
// test ./... | tail -20` ends 0, tail's status, whether the tests passed,
// failed or were cut at 60 seconds, and a per-unit runner cut half way has
// printed "ok" for the packages it finished: the output reads as a pass of a
// run that did not end. The post hook asks this only for a success event whose
// status the line hid and whose output read as a pass of a per-unit runner, or
// of any runner where the line names a delegate (`timeout 60 npm test 2>&1 |
// tail`: a script that ran pytest and then a step the limit cut, whose pass is
// a step's), and refuses that pass where the call lasted at least the limit.
//
// ok is false wherever the line does not say a limit for certain:
//
//   - The line does not hide exactly one runner's status (maskedRun's reading,
//     as PrintedStatus reads it): two hidden runners name no one runner.
//   - No run of the hidden runner stands behind `timeout DURATION`, or every
//     one stands behind a zero duration, which timeout reads as no limit:
//     `timeout 0`, `0s`, `0.0` and `0d` never fire.
//
// A prefix timeout(1) takes more than `timeout DURATION` (-k, -s,
// --preserve-status) is not one runnerPrefix reads past, so the line names no
// runner and no limit is read from it. Where the group has runs behind
// different limits the smallest is returned: it is the earliest a run was
// cut, and the refusal it brings is the one that errs toward not-verified.
//
// The command is read in memory and dropped, as PrintedStatus and NotRun read
// it: no field of the Shape holds it, so the cold path of a call that runs no
// test pays nothing for it, and no signature or pin moves.
func RunnerLimit(toolName string, toolInput json.RawMessage) (limitMS int64, ok bool) {
	if verbForTool(toolName) != VerbExecute {
		return 0, false
	}
	cmd, isShell := commandField(toolInput)
	if !isShell {
		return 0, false
	}
	p, _, hidden, _, ok := maskedRun(&listReading{cmd: cmd}, nil)
	if !ok || len(hidden) != 1 {
		return 0, false
	}
	found := false
	for _, s := range p.runners[hidden[0]].starts {
		if ms, limited := p.limitOf(s); limited && (!found || ms < limitMS) {
			limitMS, found = ms, true
		}
	}
	return limitMS, found
}

// limitOf is the duration, in milliseconds, of the `timeout DURATION` that the
// run starting at token s stands behind; false where it stands behind none or
// the duration is zero. The program word is found as parseSimple found it, so
// it is the word runner read the prefix from.
func (p *lineParser) limitOf(s int) (int64, bool) {
	for _, c := range p.simples {
		if c.start != s {
			continue
		}
		k, ok := programToken(p.toks[c.start:c.end], false)
		if !ok {
			return 0, false
		}
		i := c.start + k
		if path.Base(p.toks[i].text) != "timeout" || i+1 >= c.end {
			return 0, false
		}
		return durationMS(p.toks[i+1].text)
	}
	return 0, false
}

// durationMS is a timeout(1) DURATION in milliseconds, rounded up: seconds, or
// minutes, hours or days with the unit m, h or d, and an optional fraction
// ("0.2" is 200, "1.5m" is 90000). ok is false for a word isDuration refuses
// and for zero. A value past what int64 holds saturates at its top, so it
// never reads as a limit that fired, and a positive value below one
// millisecond is 1, so it always does.
func durationMS(w string) (int64, bool) {
	if !isDuration(w) {
		return 0, false
	}
	unit := int64(1000)
	if last := w[len(w)-1]; last < '0' || last > '9' {
		switch last {
		case 'm':
			unit = 60 * 1000
		case 'h':
			unit = 60 * 60 * 1000
		case 'd':
			unit = 24 * 60 * 60 * 1000
		}
		w = w[:len(w)-1]
	}
	whole, frac, _ := strings.Cut(w, ".")
	if strings.Trim(whole, "0") == "" && strings.Trim(frac, "0") == "" {
		return 0, false
	}
	var n int64
	for i := 0; i < len(whole); i++ {
		d := int64(whole[i] - '0')
		if n > (math.MaxInt64-d)/10 {
			return math.MaxInt64, true
		}
		n = n*10 + d
	}
	if n > math.MaxInt64/unit {
		return math.MaxInt64, true
	}
	ms := n * unit
	// The fraction is read to nine digits, as billionths of the unit, and
	// rounded up: a digit past the ninth moves the limit by less than a tenth
	// of a millisecond, toward the smaller limit.
	var billionths int64
	for i := 0; i < 9; i++ {
		billionths *= 10
		if i < len(frac) {
			billionths += int64(frac[i] - '0')
		}
	}
	part := (billionths*unit + 999999999) / 1000000000
	if ms > math.MaxInt64-part {
		return math.MaxInt64, true
	}
	if ms += part; ms < 1 {
		ms = 1
	}
	return ms, true
}
