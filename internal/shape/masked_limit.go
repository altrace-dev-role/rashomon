package shape

import (
	"cmp"
	"encoding/json"
	"math"
	"path"
	"slices"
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

// LaunchLimit is RunnerLimit's second shape, for a line that launches a script
// or a shell (launch) and names no runner: the time limit it put on its
// launches, in milliseconds, the smallest `timeout DURATION` that stands right
// before a command that launches, read past by prefixIn as launch reads it,
// and whether the line's exit status is the status of those commands (owns).
// The post hook asks it for a wrapper's pass on a success event in the
// foreground (rules version 29, part C).
//
// Where the line ends with the launch (owns: it is the last stage of the last
// pipeline of the last item of the line's list, unnegated and in the
// foreground), a success is the launch's own 0, and a limit that fired would
// have ended the line 124. Where another command sets the status (a pipe's
// tail, a list's last item, an `|| echo`), timeout's 124 is lost, and the
// pass the output reads may be the part of the script's run that the limit let
// through. The hook refuses that pass where the call lasted until the limit
// (limitFired), as it refuses a per-unit runner's behind a pipe. A line whose
// launches are not all read as one group the parser can place, or that holds
// two of them in one and-or list, reads as owns false: a pass is refused, and
// never kept, on a line this does not read. So is a line whose walk of the
// commands stops at a stage it cannot name (an expansion as the program word,
// `./a.sh; $X; timeout 60 ./b.sh | tail`): a limit may stand past the stop, and
// it reads as a limit of 0 that no launch owns, one no call is shorter than
// (limitFired), so the hook refuses the pass at once.
//
// ok is false where no command launches behind a limit: not a shell tool, a
// line with no word timeout or a control byte in it, a launch behind `timeout
// 0` (no limit: durationMS), behind an option timeout takes before the
// duration, or behind another launcher (env, sudo, nohup, nice, exec,
// command). The limit comes from the commands' words, not the parse, so a line
// the parser refuses still says its limit. A limit inside a -c line (`bash -c
// 'timeout 60 ./t.sh | tail'`) is not read.
//
// The command is read in memory and dropped, as RunnerLimit reads it.
func LaunchLimit(toolName string, toolInput json.RawMessage) (limitMS int64, owns, ok bool) {
	if verbForTool(toolName) != VerbExecute {
		return 0, false, false
	}
	cmd, isShell := commandField(toolInput)
	if !isShell || !strings.Contains(cmd, "timeout") || controlByte(cmd) || !launchWord(cmd) {
		return 0, false, false
	}
	reading := &listReading{cmd: cmd}
	toks, err := reading.tokens()
	if err != nil {
		return 0, false, false
	}
	walked := eachCommand(toks, true, func(c Command, _ int) bool {
		if ms, limited := launchLimitOf(c); limited && launch(reading, c, 0) && (!ok || ms < limitMS) {
			limitMS, ok = ms, true
		}
		return false
	})
	if !walked {
		// The walk stopped at a stage it cannot name: a limit, and a launch
		// behind one, may stand past it. Never read as a line with no limit.
		return 0, false, true
	}
	if !ok {
		return 0, false, false
	}
	p := &lineParser{toks: toks, groups: map[string]int{}, assigned: map[string]bool{}, reading: reading}
	body, parsed := p.parseLine()
	if !parsed {
		return limitMS, false, true
	}
	g, found := p.launchGroup(true)
	return limitMS, found && p.ownsStatus(body, g), true
}

// launchLimitOf is the duration, in milliseconds, of the `timeout DURATION`
// that opens the command c: false where its program is not timeout or its
// duration is zero or no duration (durationMS). Whether c launches is
// launch's to say; prefixIn has read the duration for it by then.
func launchLimitOf(c Command) (int64, bool) {
	if len(c.Words) < 2 || path.Base(c.Words[0]) != "timeout" {
		return 0, false
	}
	return durationMS(c.Words[1])
}

// limitOf is the duration, in milliseconds, of the `timeout DURATION` that the
// run starting at token s stands behind; false where it stands behind none or
// the duration is zero. The program word is found as parseSimple found it, so
// it is the word runner read the prefix from. The parser keeps the commands in
// line order, so the one at s is searched for by its start.
func (p *lineParser) limitOf(s int) (int64, bool) {
	at, found := slices.BinarySearchFunc(p.simples, s, func(c *simple, s int) int { return cmp.Compare(c.start, s) })
	if !found {
		return 0, false
	}
	c := p.simples[at]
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
