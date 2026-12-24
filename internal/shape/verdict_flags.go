package shape

import (
	"slices"
	"strings"
)

// This file decides which of a test runner's words change no verdict, so that
// the runner's words (runnerWords, workKey) leave them out from
// VerdictFlagsRulesVersion: `pytest -q` and `pytest` are one runner, as `make
// test 2>&1 | tail` and `make test` already were. A flag is listed only when
// the runner's own reference shows that the same tests run and the run ends
// on the same verdict with it and without it, in every release that is still
// maintained: it changes what is printed (-q, -v, --tb=short, --color=no), or
// it stops at the first failure (-x, --bail, -failfast), which ends red where
// the whole run would. A flag that says which tests run (-k, -run, -m, a path,
// --lf), that changes how they run (-s, -race, -p, -n, -W, a timeout), or
// that a supported release rejects is never listed, nor is a flag that may
// write a file (--json with --outputFile, --junitxml). In doubt, out: an
// unlisted flag stays a word, and the line reads as it did before 28.

// verdictList is one runner's verdict flags: row, the testCommands row whose
// words (testCommandNames) are the name its rows work as (workName), named by
// its constant beside testCommands; and the flags.
//
// words are entries, each read by verdictEntry:
//   - a plain entry is the word itself: `--verbose`;
//   - `prefix#` is the prefix and then one or more digits: `--maxfail=2`;
//   - an entry holding `|` is its part up to and including `=`, then one of
//     the values the bars separate: `--tb=short`;
//   - `prefix[chars]` is the prefix and then one or more of chars:
//     `-rfE`;
//   - `word?` is a flag whose value is optional and may stand as the next
//     word (`--bail 3`): it is left out only where it is the command's last
//     word or the next word is a plain one starting with `-`, so that a
//     value it took is never read as an argument of the command.
//
// letters are the one-letter flags that take no value, standing alone or
// grouped as their parser reads them (`-q`, `-vv`, `-qx`): a word is one of
// them only when every letter after its `-` is listed, so one unlisted letter
// keeps the whole word (`-xvs`). dashWords are the words, read as words are,
// left out past the first `--` and before a second, for a runner that hands
// what follows to another parser (cargo to libtest, npm to the test script);
// nil leaves nothing out past it, nor the `--`. stop is the words past which
// nothing is left out (go's -args, past which the test binary reads).
type verdictList struct {
	row       int
	words     []string
	letters   string
	dashWords []string
	stop      []string
}

// verdictFlags is, by the name a runner's row works as (workName), its verdict
// flags; a row whose work has no entry leaves every word in. Read only for a
// runner on testCommands (verdictDrop). It is a constant array searched by
// work (verdictListOf), not a map: a map literal, and each slice written
// inside one, is built on the heap at every start of the binary (RES-2), and
// a constant array is laid out by the linker. Each entry was read from the
// runner's own reference on 2026-12-22:
//   - pytest 9.0.3 `pytest --help`: -q --quiet, -v --verbose, -l --showlocals,
//     -x --exitfirst, --maxfail=num, --no-header, --no-summary, --tb=style,
//     --color=color, --code-highlight, --durations=N, -r chars.
//   - Python 3.12 `python3 -m unittest --help`: -v, -q, -f --failfast,
//     --locals. --durations is out: it is new in 3.12, and 3.10 and 3.11,
//     both maintained, end on a usage error.
//   - `go help testflag`: -v, -json, -count=1 (the cache is not read; the
//     tests are the same), -failfast. -args hands the rest to the binary.
//   - `cargo test --help` and libtest's `--help`: cargo's -q --quiet, -v
//     --verbose, --color, --no-fail-fast; libtest's -q --quiet,
//     --show-output, --color, --format pretty or terse (json is unstable).
//   - jest's CLI reference: --verbose, --silent, --colors, --noStackTrace,
//     --expand -e, --useStderr, --bail[=<n>] -b. --json is out: with
//     --outputFile it writes a file.
//   - vitest's CLI reference: --silent [value], --color, --no-color,
//     --reporter with a built-in reporter, --bail [number].
//   - mocha's CLI reference: -b --bail, -c --color --colors, --full-trace,
//     --inline-diffs. -R --reporter is out: a reporter may be any module.
//   - rspec's `--help`: --force-color, --no-color, -b --backtrace,
//     --fail-fast[=COUNT]. -f --format is out for the same reason.
//   - ctest's manual: -V -VV --verbose --extra-verbose, -Q --quiet,
//     --output-on-failure, --stop-on-failure.
//   - phpunit 11.5's `--help`: --testdox, --no-progress, --stop-on-failure,
//     --stop-on-error, --colors <flag> with never, auto or always.
//   - pest 3.8 and 4.7's `--help`: --bail, --compact, --testdox, --no-progress,
//     --stop-on-failure, --stop-on-error, --profile, --colors=<flag> with
//     never, auto or always. --stop-on-defect is out (it stops at a warning, on
//     which the run ends green), and so are --parallel and -p, and --ci, with
//     which a test marked only no longer narrows the run.
//   - Laravel 13's `php artisan test --help`: --compact, --profile, --ansi,
//     --no-ansi, --without-tty, -n --no-interaction, -v -vv -vvv --verbose, and
//     the two stops it hands to its runner, --stop-on-failure and
//     --stop-on-error. --bail is out: PHPUnit, one of the two runners, rejects
//     it.
//   - Swift 5.10's `swift test --help`: -v --verbose, --very-verbose --vv, -q
//     --quiet.
//   - dotnet test's reference: --nologo.
//   - npm's config reference: -s --silent, -q --quiet, -d, --verbose, --dd,
//     --ddd and --loglevel with each of its eight values, "What level of logs
//     to report"; -v is --version, and -dd is not on the page. npm run's
//     reference: "Use -- to pass --prefixed flags and options which would
//     otherwise be parsed by npm", so before the first -- these are npm's own.
//     npm 10.9.3 handed its test script no word for any of them, nor for a
//     bare --, and kept the script's exit status (run 2026-12-22). Past the
//     --, the words are the test script's, whose runner is not known:
//     --run? and --reporter= with a built-in name are vitest's (--run
//     "Disable watch mode", and with no terminal vitest runs once anyway),
//     --verbose? is jest's, and --silent? is both's.
//   - yarn's run reference: "You can pass additional arguments to your script
//     by passing them after the script name", and `yarn test` "is also a
//     shortcut for `yarn run test`"; pnpm's: "Options listed after the
//     script's name are passed to the executed script", and `pnpm test` is
//     "Equivalent to `pnpm run test`". So the script's four words stand there
//     with no --, and as neither page says what a -- does, nothing past one is
//     read.
//
// make, tox, nox, composer, rake, mix and bazel have none: what they run is a
// script or a target the project writes, and its own flags are not theirs.
// mvn, mvnw, gradle and gradlew have none in 28: none of their flags was read
// from their references for it, so in doubt every word of theirs stays. bun
// test has none in 28 and four words from 34, which are from memory and not
// read from its reference: two that change what is printed, --dots and
// --only-failures, and --bail[=<n>]. Every other word of it stays (--todo,
// --only, --rerun-each, --coverage, whose threshold fails the run, -t, a path).
// bun run test has none: its words are the script's. A word npm, yarn or pnpm
// hands the script that is not on the list (--coverage, --watch=false, --ci,
// --bail, a filter, a path) stays.
var verdictFlags = [...]verdictList{
	{row: testRowPytest, letters: "qvlx",
		words: []string{"--quiet", "--verbose", "--showlocals", "--exitfirst", "--maxfail=#",
			"--no-header", "--no-summary", "--tb=auto|long|short|line|native|no",
			"--color=yes|no|auto", "--code-highlight=yes|no", "--durations=#", "-r[fEsxXpPaAwN]"}},
	{row: testRowPython3Unittest, letters: "vqf",
		words: []string{"--verbose", "--quiet", "--locals", "--failfast"}},
	{row: testRowGoTest,
		words: []string{"-v", "-json", "-count=1", "-failfast"},
		stop:  []string{"-args", "--args"}},
	{row: testRowCargoTest, letters: "v",
		words:     []string{"-q", "--quiet", "--verbose", "--color=auto|always|never", "--no-fail-fast"},
		dashWords: []string{"-q", "--quiet", "--show-output", "--color=auto|always|never", "--format=pretty|terse"}},
	{row: testRowJest,
		words: []string{"--verbose", "--silent", "--colors", "--noStackTrace", "--expand", "-e", "--useStderr",
			"-b?", "--bail?", "--bail=#"}},
	{row: testRowVitest,
		words: []string{"--silent?", "--color", "--no-color", "--reporter=default|verbose|dot|tap", "--bail?", "--bail=#"}},
	{row: testRowMocha,
		words: []string{"-b", "--bail", "-c", "--color", "--colors", "--full-trace", "--inline-diffs"}},
	{row: testRowRspec,
		words: []string{"--force-color", "--no-color", "-b", "--backtrace", "--fail-fast?", "--fail-fast=#"}},
	{row: testRowCtest,
		words: []string{"-V", "-VV", "--verbose", "--extra-verbose", "-Q", "--quiet", "--output-on-failure",
			"--stop-on-failure"}},
	{row: testRowPhpunit,
		words: []string{"--testdox", "--no-progress", "--stop-on-failure", "--stop-on-error",
			"--colors=never|auto|always"}},
	{row: testRowPest,
		words: []string{"--bail", "--compact", "--testdox", "--no-progress", "--stop-on-failure", "--stop-on-error",
			"--profile", "--colors=never|auto|always"}},
	{row: testRowArtisanTest,
		words: []string{"--compact", "--profile", "--ansi", "--no-ansi", "--without-tty", "-n", "--no-interaction",
			"-v", "-vv", "-vvv", "--verbose", "--stop-on-failure", "--stop-on-error"}},
	{row: testRowSwiftTest,
		words: []string{"-v", "--verbose", "--very-verbose", "--vv", "-q", "--quiet"}},
	{row: testRowDotnetTest,
		words: []string{"--nologo"}},
	{row: testRowNpmTest,
		words: []string{"-s", "--silent", "-q", "--quiet", "-d", "--verbose", "--dd", "--ddd",
			"--loglevel=silent|error|warn|notice|http|info|verbose|silly"},
		dashWords: []string{"--run?", "--silent?", "--verbose?", "--reporter=default|verbose|dot|tap"}},
	{row: testRowYarnTest,
		words: []string{"--run?", "--silent?", "--verbose?", "--reporter=default|verbose|dot|tap"}},
	{row: testRowPnpmTest,
		words: []string{"--run?", "--silent?", "--verbose?", "--reporter=default|verbose|dot|tap"}},
	{row: testRowBunTest,
		words: []string{"--dots", "--only-failures", "--bail?", "--bail=#"}},
}

// verdictListOf is the entry of verdictFlags for the rows that work as work:
// the one whose row's words are work.
func verdictListOf(work string) (verdictList, bool) {
	names := testCommandNames()
	for i := range verdictFlags {
		if names[verdictFlags[i].row] == work {
			return verdictFlags[i], true
		}
	}
	return verdictList{}, false
}

// workName is the name a row works as: the right of its sameWork pair, or
// its own where no pair names it. `uv run pytest` works as pytest, so its
// verdict flags are pytest's, as its runs are pytest's (workKey).
func workName(name string) string {
	for _, w := range sameWork {
		if w[0] == name {
			return w[1]
		}
	}
	return name
}

// verdictEntry reports word as entry e of a verdictList's words, read as that
// type says. An entry ending in ? is matched here by its flag alone; whether
// it is left out is the caller's (verdictDrop).
func verdictEntry(word, e string) bool {
	switch {
	case strings.HasSuffix(e, "#"):
		n, ok := strings.CutPrefix(word, strings.TrimSuffix(e, "#"))
		return ok && n != "" && allDigits(n)
	case strings.Contains(e, "|"):
		at := strings.IndexByte(e, '=') + 1
		v, ok := strings.CutPrefix(word, e[:at])
		return ok && slices.Contains(strings.Split(e[at:], "|"), v)
	case strings.HasSuffix(e, "]"):
		open := strings.IndexByte(e, '[')
		v, ok := strings.CutPrefix(word, e[:open])
		return ok && v != "" && strings.Trim(v, e[open+1:len(e)-1]) == ""
	}
	return word == strings.TrimSuffix(e, "?")
}

// listed reports word as one of l's verdict flags, and optional, an entry
// ending in ? (its value may stand as the next word).
func (l *verdictList) listed(word string) (on, optional bool) {
	for _, e := range l.words {
		if verdictEntry(word, e) {
			return true, strings.HasSuffix(e, "?")
		}
	}
	rest, ok := strings.CutPrefix(word, "-")
	return ok && l.letters != "" && rest != "" && rest[0] != '-' && strings.Trim(rest, l.letters) == "", false
}

// verdictDrop is the indices of the tokens of the command [from, end) that
// the runner's words leave out: its verdict flags (verdictFlags), from, the
// token past its row's words, on. Nil where the runner is not on testCommands
// (list is not RunnerTest), where the reading keeps every word (written:
// DeriveWritten's second reading), and where the row's work has no list. A
// word is left out only where every one of these holds:
//   - it is a literal word (literalWord), so the shell passes it as it is
//     written, and neither it nor the token after it is glued to its
//     neighbour, so it is a whole word of the shell's;
//   - the word before it cannot be a flag waiting for its value: it is the
//     row's own last word, a word left out, a word holding `=`, or one that
//     does not start with `-`. Go's flag package and ctest take the next word
//     as a value whatever it is: in `go test -run -v ./...` the -v is the
//     filter;
//   - a flag written without `=` is not followed by `true` or `false`, which
//     a yargs or cac boolean reads as its value;
//   - an entry ending in ? is the last word or is followed by a literal word
//     starting with `-`;
//   - no `--` stands before it, but for a list with dashWords, which are
//     read past a first `--` that is a literal word and to a second; and no
//     stop word does.
//
// That first `--` is itself left out where every word past it is, and
// neither it nor the token after it is glued to its neighbour: the parser
// past it is handed no word, as with no `--` at all, so `npm test --` and
// `cargo test -- -q` are `npm test` and `cargo test`. Where a word past it
// stays (`npm test -- a.test.ts`), so does the `--`.
//
// A result that leaves a word out marks the reading (dropped), so that
// DeriveWritten knows the words as written may digest apart.
func (p *lineParser) verdictDrop(list, name string, from, end int) []int {
	if list != RunnerTest || p.reading != nil && p.reading.written {
		return nil
	}
	l, ok := verdictListOf(workName(name))
	if !ok {
		return nil
	}
	ws := p.words(from, end)
	var drop []int
	dashes := 0
	dash, before := -1, 0 // the first --'s place in ws, and the words left out before it
	free := true          // the word before is no flag waiting for its value
	for n, j := range ws {
		t := p.toks[j]
		if !t.meta && t.text == "--" {
			dashes++
			if l.dashWords == nil || dashes > 1 || !free || !literalWord(p.toks, j) {
				break
			}
			dash, before = n, len(drop)
			l = verdictList{row: l.row, words: l.dashWords}
			continue
		}
		if slices.Contains(l.stop, t.text) {
			break
		}
		if free && p.verdictWord(&l, ws, n) {
			drop = append(drop, j)
			continue
		}
		free = !strings.HasPrefix(t.text, "-") || strings.Contains(t.text, "=")
	}
	if dash >= 0 && len(drop)-before == len(ws)-dash-1 {
		j := ws[dash]
		if !p.toks[j].glued && (j+1 == len(p.toks) || !p.toks[j+1].glued) {
			drop = append(drop, j)
		}
	}
	if len(drop) > 0 && p.reading != nil {
		p.reading.dropped = true
	}
	return drop
}

// verdictWord reports the word ws[n] as one of l's verdict flags that
// verdictDrop may leave out, past the guards its comment lists that read the
// word and the words beside it.
func (p *lineParser) verdictWord(l *verdictList, ws []int, n int) bool {
	j := ws[n]
	t := p.toks[j]
	if !literalWord(p.toks, j) || t.glued || j+1 < len(p.toks) && p.toks[j+1].glued {
		return false
	}
	on, optional := l.listed(t.text)
	if !on {
		return false
	}
	if n+1 == len(ws) {
		return true
	}
	next := p.toks[ws[n+1]]
	if !strings.Contains(t.text, "=") && (strings.EqualFold(next.text, "true") || strings.EqualFold(next.text, "false")) {
		return false
	}
	return !optional || literalWord(p.toks, ws[n+1]) && strings.HasPrefix(next.text, "-")
}
