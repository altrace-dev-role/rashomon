package shape

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// The verdict flags (verdict_flags.go, VerdictFlagsRulesVersion): a test
// runner's words leave out a flag that changes no verdict, so `pytest -q` and
// `pytest` digest as one runner, and keep every other word.

// vfDigest is the runner digest of the Bash line line under benchKey; the
// test fails where the line has none.
func vfDigest(t *testing.T, line string) string {
	t.Helper()
	s := Derive("Bash", bashInput(t, line), benchKey)
	if s.RunnerDigest == nil {
		t.Fatalf("premise: %q has no runner digest", line)
	}
	return *s.RunnerDigest
}

// TestVF1a_AFlagThatChangesNoVerdictLeavesTheRunnersWords: each line digests
// as its twin without the verdict flags: alone, grouped, after or before an
// argument, with a value, under another spelling of the same work, past
// cargo's or npm's first -- (libtest's or the script's words), and hidden by
// a pipe; npm's own words before its --, and yarn's and pnpm's script words
// with none. That first -- is left out too where every word past it is, so
// `npm test --` is `npm test`; for a runner with no words past it (pytest)
// neither it nor anything past it is. Break: look the list up by the row's
// own name, not its work (python3 -m pytest, uv run pytest), read past
// cargo's -- with cargo's words, keep a bare first --, or count the words
// left out before it as past it.
func TestVF1a_AFlagThatChangesNoVerdictLeavesTheRunnersWords(t *testing.T) {
	for _, c := range [][2]string{
		{"pytest -q", "pytest"},
		{"pytest -v tests", "pytest tests"},
		{"pytest tests -q", "pytest tests"},
		{"pytest -qx tests", "pytest tests"},
		{"pytest -rA", "pytest"},
		{"pytest --maxfail=2 --tb=short", "pytest"},
		{"python3 -m pytest -q", "python3 -m pytest"},
		{"uv run pytest -q x", "uv run pytest x"},
		{"python3 -m unittest -v", "python3 -m unittest"},
		{"go test -v ./...", "go test ./..."},
		{"go test -count=1 -v ./...", "go test ./..."},
		{"cargo test -q", "cargo test"},
		{"cargo test -- -q", "cargo test"},
		{"cargo test -q -- --show-output", "cargo test"},
		{"cargo test --", "cargo test"},
		{"npm test --silent", "npm test"},
		{"npm run test --silent", "npm run test"},
		{"npm t -s --loglevel=warn", "npm t"},
		{"npm test --", "npm test"},
		{"npm test --silent --", "npm test"},
		{"npm test -- --reporter=dot", "npm test"},
		{"npm test -- --run", "npm test"},
		{"npm test -- --run --silent", "npm test"},
		{"yarn test --run", "yarn test"},
		{"pnpm test --reporter=dot --silent", "pnpm test"},
		{"jest --bail", "jest"},
		{"jest --bail -e", "jest"},
		{"npx jest --verbose", "npx jest"},
		{"ctest --output-on-failure", "ctest"},
		{"dotnet test --nologo", "dotnet test"},
		{"vendor/bin/pest --compact --bail tests/Unit", "vendor/bin/pest tests/Unit"},
		{"pest --testdox --no-progress --colors=never --profile", "pest"},
		{"php artisan test --compact --no-ansi -vv", "php artisan test"},
		{"php artisan test -n --stop-on-failure --filter=adds", "php artisan test --filter=adds"},
		{"swift test -v", "swift test"},
		{"bun test --dots", "bun test"},
		{"bun test --only-failures --bail=1 a.test.ts", "bun test a.test.ts"},
		{"bun test a.test.ts --bail", "bun test a.test.ts"},
		{"yarn run test --run", "yarn run test"},
		{"pnpm run test --reporter=dot", "pnpm run test"},
		{"swift test --quiet --filter AlphaTests", "swift test --filter AlphaTests"},
		{"pytest -q | tail -5", "pytest | tail -5"},
		{"pytest -q -- -v", "pytest -- -v"},
	} {
		if got, want := vfDigest(t, c[0]), vfDigest(t, c[1]); got != want {
			t.Errorf("%q digests apart from %q: a flag that changes no verdict was kept", c[0], c[1])
		}
	}
}

// TestVF1b_AWordThatMayChangeTheVerdictIsKept: each line digests apart from
// its twin, the word that differs kept: an unlisted letter in a group (-s);
// a word a flag before it may take as its value (go's -run, ctest's -R);
// anything past go's -args, even after a plain word, or past pytest's --; an
// optional value that is no flag (jest --bail tests/); a yargs boolean's
// value (mocha --bail false); a quoted word; a word the next token is glued
// to; an empty or unlisted value; a lone -r; a runner with no list (mvn
// test, bun run test); a word of bun test's not on its list; a word npm, yarn or pnpm hands the script that is not on
// the list, -dd, which npm's page does not name, and anything past yarn's
// --; and a first -- with a word past it kept, with a second -- past it, or
// with the next token glued to it. Break: drop any of verdictDrop's or
// verdictWord's guards, read a number, a value or a letter group as anything
// wider, or leave a first -- out with a word past it kept.
func TestVF1b_AWordThatMayChangeTheVerdictIsKept(t *testing.T) {
	for _, c := range [][2]string{
		{"pytest -xvs", "pytest"},
		{"go test -run -v ./...", "go test -run ./..."},
		{"ctest -R -V", "ctest -R"},
		{"go test ./... -args -v", "go test ./... -args"},
		{"go test ./... -args x -v", "go test ./... -args x"},
		{"pytest -- -v", "pytest --"},
		{"jest --bail tests/", "jest tests/"},
		{"mocha --bail false", "mocha false"},
		{`pytest "-q"`, "pytest"},
		{"pytest tests -q;echo", "pytest tests;echo"},
		{"pytest --maxfail=", "pytest"},
		{"pytest -r tests", "pytest tests"},
		{"pytest --tb=bogus", "pytest"},
		{"bun test --silent", "bun test"},
		{"bun test --todo", "bun test"},
		{"bun test --coverage", "bun test"},
		{"bun test --bail 3", "bun test 3"},
		{"bun run test --dots", "bun run test"},
		{"mvn test -q", "mvn test"},
		{"pest --filter adds", "pest"},
		{"pest --parallel", "pest"},
		{"pest --stop-on-defect", "pest"},
		{"php artisan test --filter=adds", "php artisan test"},
		{"php artisan test --bail", "php artisan test"},
		{"swift test --filter AlphaTests", "swift test"},
		{"swift test --skip-build", "swift test"},
		{"swift test --filter -v", "swift test --filter"},
		{"npm test -- a.test.ts", "npm test"},
		{"npm test -- --run a.test.ts", "npm test"},
		{"npm test -- --run a.test.ts", "npm test -- a.test.ts"},
		{"npm test -- a.test.ts", "npm test a.test.ts"},
		{"npm test -- --coverage", "npm test"},
		{"npm test -dd", "npm test"},
		{"yarn test --watch=false", "yarn test"},
		{"pnpm test --ci", "pnpm test"},
		{"yarn test -- --run", "yarn test"},
		{"cargo test -- -q --", "cargo test"},
		{"npm test --;echo", "npm test;echo"},
	} {
		if got, other := vfDigest(t, c[0]), vfDigest(t, c[1]); got == other {
			t.Errorf("%q digests as %q: a word that may change the verdict was left out", c[0], c[1])
		}
	}
}

// TestVF1c_RunsThatDifferByVerdictFlagsAreOneRunner: `pytest -q x` and
// `pytest x` in one line are one runner, whose status the tail hides, as
// `pytest x | tail` is; DeriveWritten's reading, which keeps every word, has
// two runners hidden and so no runner digest, as a record before 28 has.
// Break: group by the words with the flags in, or let the written reading
// leave them out.
func TestVF1c_RunsThatDifferByVerdictFlagsAreOneRunner(t *testing.T) {
	const line = "(pytest -q x || pytest x) | tail"
	if got, want := vfDigest(t, line), vfDigest(t, "pytest x | tail"); got != want {
		t.Errorf("%q is not the one runner `pytest x | tail` is", line)
	}
	if _, was := DeriveWritten("Bash", bashInput(t, line), benchKey); was != nil {
		t.Errorf("%q as written: runner digest %v, want none (two runners hidden)", line, *was)
	}
}

// TestVF1d_DeriveWrittenKeepsEveryWord: DeriveWritten's shape is Derive's;
// where no word is left out its second digest is the shape's own, and where
// one is it is the digest of the words as written: `pytest tests -q`'s is
// the one `pytest tests -q;echo` has, whose -q the glued ; keeps. Break: let
// the written reading leave flags out, or never mark a reading that did.
func TestVF1d_DeriveWrittenKeepsEveryWord(t *testing.T) {
	for _, line := range []string{"go test ./...", "make test 2>&1 | tail", "pytest tests", "mvn test -q"} {
		in := bashInput(t, line)
		s, was := DeriveWritten("Bash", in, benchKey)
		if !reflect.DeepEqual(s, Derive("Bash", in, benchKey)) {
			t.Errorf("%q: DeriveWritten's shape is not Derive's", line)
		}
		if was == nil || s.RunnerDigest == nil || *was != *s.RunnerDigest {
			t.Errorf("%q: written digest %v, want the shape's own %v", line, show(was), show(s.RunnerDigest))
		}
	}
	const line = "pytest tests -q"
	in := bashInput(t, line)
	s, was := DeriveWritten("Bash", in, benchKey)
	if !reflect.DeepEqual(s, Derive("Bash", in, benchKey)) {
		t.Errorf("%q: DeriveWritten's shape is not Derive's", line)
	}
	if was == nil || s.RunnerDigest == nil || *was == *s.RunnerDigest {
		t.Fatalf("%q: written digest %v, shape's %v: want both, apart", line, show(was), show(s.RunnerDigest))
	}
	if *s.RunnerDigest != vfDigest(t, "pytest tests") {
		t.Errorf("%q: the shape's digest is not `pytest tests`'s", line)
	}
	if *was != vfDigest(t, "pytest tests -q;echo") {
		t.Errorf("%q: the written digest is not the one the words as written have", line)
	}
}

// TestVF1f_TheDeclarationKeepsItsRunnersWordsAsWritten: DeriveDeclared is
// DeriveWithDirs where no word is left out. Where one is, its runner digest
// is that of the words as written of the group the current reading picked,
// and every other field, the group's kind, name, masking and after_run among
// them, the cut and the dirs are the current reading's: `(pytest -q x ||
// pytest x) | tail` has the digest `pytest -q x | tail` has as written, with
// the reading's kind, name and masking, though as written it hides two
// runners. Break: leave the declaration's digest the current one, or take
// the group from the reading as written.
func TestVF1f_TheDeclarationKeepsItsRunnersWordsAsWritten(t *testing.T) {
	for _, line := range []string{"go test ./...", "cd app && pytest tests", "mvn test -q"} {
		in := bashInput(t, line)
		s, cut, d := DeriveDeclared("Bash", in, benchKey)
		ws, wcut, wd := DeriveWithDirs("Bash", in, benchKey)
		if !reflect.DeepEqual(s, ws) || cut != wcut || !reflect.DeepEqual(d, wd) {
			t.Errorf("%q: with no word left out, DeriveDeclared is not DeriveWithDirs", line)
		}
	}
	for _, c := range []struct{ line, written string }{
		{"cd app && pytest tests -q", "pytest tests -q"},
		{"(pytest -q x || pytest x) | tail", "pytest -q x | tail"},
	} {
		in := bashInput(t, c.line)
		s, cut, d := DeriveDeclared("Bash", in, benchKey)
		ws, wcut, wd := DeriveWithDirs("Bash", in, benchKey)
		_, want := DeriveWritten("Bash", bashInput(t, c.written), benchKey)
		if ws.RunnerDigest == nil || ws.RunnerKind == nil || want == nil || *want == *ws.RunnerDigest {
			t.Fatalf("premise: %q digests %v now, %q %v as written: want both, apart", c.line, show(ws.RunnerDigest), c.written, show(want))
		}
		if s.RunnerDigest == nil || *s.RunnerDigest != *want {
			t.Errorf("%q: declared runner digest %v, want %q's as written %v", c.line, show(s.RunnerDigest), c.written, *want)
		}
		if cut != wcut || !reflect.DeepEqual(d, wd) {
			t.Errorf("%q: the cut or the dirs are not the current reading's", c.line)
		}
		s.RunnerDigest, ws.RunnerDigest = nil, nil
		if !reflect.DeepEqual(s, ws) {
			t.Errorf("%q: a field other than the runner digest, the group's kind, name, masking or after_run among them, is not the current reading's", c.line)
		}
	}
}

// TestVF4a_TheDeclarationsGroupIsTheReadings: `pytest -q x 2>&1 | tail -3;
// pytest x 2>&1 | tail -3; sed -i s/a/b/ src/a.py` is one runner to the
// current reading, hidden, with the sed past it, and two hidden runners to
// the words as written, which have no after_run; the declaration's after_run
// is the reading's, so verify places the sed after the run, and its digest is
// the one `pytest -q x` has as written. `pytest -q a | tail; pytest a && make
// build` is picked by the reading at make build, whose words leave nothing
// out, so the declaration's digest is the reading's own, never the one
// `pytest -q a` has as written, which the words as written pick. Break: take
// the after_run from the reading as written, or the digest as written from a
// group the reading did not pick.
func TestVF4a_TheDeclarationsGroupIsTheReadings(t *testing.T) {
	const b1 = "pytest -q x 2>&1 | tail -3; pytest x 2>&1 | tail -3; sed -i s/a/b/ src/a.py"
	in := bashInput(t, b1)
	now := Derive("Bash", in, benchKey)
	w, _, _, _, _ := deriveLine("Bash", in, benchKey, true)
	if now.AfterRun == nil || now.RunnerDigest == nil || w.AfterRun != nil || w.RunnerDigest != nil {
		t.Fatalf("premise: %q after_run %+v digest %v now, %+v %v as written: want one runner with the sed past it now, two hidden as written",
			b1, now.AfterRun, show(now.RunnerDigest), w.AfterRun, show(w.RunnerDigest))
	}
	s, _, _ := DeriveDeclared("Bash", in, benchKey)
	if !reflect.DeepEqual(s.AfterRun, now.AfterRun) {
		t.Errorf("%q: the declaration's after_run is %+v, want the reading's %+v", b1, s.AfterRun, now.AfterRun)
	}
	_, want := DeriveWritten("Bash", bashInput(t, "pytest -q x"), benchKey)
	if want == nil || s.RunnerDigest == nil || *s.RunnerDigest != *want {
		t.Errorf("%q: declared runner digest %v, want `pytest -q x`'s as written %v", b1, show(s.RunnerDigest), show(want))
	}

	const b3 = "pytest -q a | tail; pytest a && make build"
	in = bashInput(t, b3)
	now = Derive("Bash", in, benchKey)
	if now.RunnerDigest == nil || *now.RunnerDigest != vfDigest(t, "make build") {
		t.Fatalf("premise: %q digests %v, want make build's: the reading picks the last run whose failure reaches the line", b3, show(now.RunnerDigest))
	}
	s, _, _ = DeriveDeclared("Bash", in, benchKey)
	if s.RunnerDigest == nil || *s.RunnerDigest != *now.RunnerDigest {
		t.Errorf("%q: declared runner digest %v, want the reading's own, make build's %v", b3, show(s.RunnerDigest), *now.RunnerDigest)
	}
}

// vfSamples is the words entry e of a verdictList's words admits, one per
// form: a plain entry its word (an optional one without its ?), `prefix#` the
// prefix and 1, an entry holding `|` its part to = and each value, and
// `prefix[chars]` the prefix and each char. The test fails on an entry whose
// form is broken: a | with no = before it, or a ] with no [.
func vfSamples(t *testing.T, e string) []string {
	t.Helper()
	switch {
	case strings.HasSuffix(e, "#"):
		return []string{strings.TrimSuffix(e, "#") + "1"}
	case strings.Contains(e, "|"):
		at := strings.IndexByte(e, '=')
		if at < 0 || at > strings.IndexByte(e, '|') {
			t.Errorf("entry %q holds | with no = before it", e)
			return nil
		}
		var out []string
		for _, v := range strings.Split(e[at+1:], "|") {
			out = append(out, e[:at+1]+v)
		}
		return out
	case strings.HasSuffix(e, "]"):
		open := strings.IndexByte(e, '[')
		if open < 0 {
			t.Errorf("entry %q ends in ] with no [", e)
			return nil
		}
		var out []string
		for _, c := range e[open+1 : len(e)-1] {
			out = append(out, e[:open]+string(c))
		}
		return out
	}
	return []string{strings.TrimSuffix(e, "?")}
}

// TestVF1e_TheTableIsWellFormed: each work is listed once and is the work of
// a testCommands row (workName); each entry's form is whole and admits its
// own samples (verdictEntry); and no sample, nor any letter as a flag of its
// own, is a refusal (notARun of each row of the work, notARunAny): a word
// that makes a line no run must never be left out of a run's words. Break:
// list a work twice or under a name no row works as, or list a refusal.
func TestVF1e_TheTableIsWellFormed(t *testing.T) {
	seen := map[string]bool{}
	names := testCommandNames()
	for _, l := range verdictFlags {
		work := names[l.row]
		if seen[work] {
			t.Errorf("work %q is listed twice", work)
		}
		seen[work] = true
		var rows [][]string
		for _, row := range testCommands {
			if workName(strings.Join(row, " ")) == work {
				rows = append(rows, row)
			}
		}
		if len(rows) == 0 {
			t.Errorf("work %q is no testCommands row's work (workName)", work)
			continue
		}
		var samples []string
		for _, e := range append(slices.Clone(l.words), l.dashWords...) {
			for _, w := range vfSamples(t, e) {
				if !verdictEntry(w, e) {
					t.Errorf("%s: sample %q is not read as entry %q", work, w, e)
				}
				samples = append(samples, w)
			}
		}
		for _, c := range l.letters {
			samples = append(samples, "-"+string(c))
		}
		for _, row := range rows {
			refusals := notARun[refusalsOf(row)]
			for _, w := range samples {
				if onList(w, refusals) || onList(w, notARunAny) {
					t.Errorf("%s: %q is a refusal of row %q, and a verdict flag", work, w, strings.Join(row, " "))
				}
			}
		}
	}
}

// TestVF1g_EachRowConstantNamesItsRow: each constant beside testCommands
// that verdictFlags names a row by is the index of the row whose words it is
// named for, so a row added or moved before it cannot hand one runner's
// verdict flags to another. Break: add a row to testCommands before one of
// them, or set a constant one place off.
func TestVF1g_EachRowConstantNamesItsRow(t *testing.T) {
	names := testCommandNames()
	for _, c := range []struct {
		row   int
		words string
	}{
		{testRowPytest, "pytest"}, {testRowJest, "jest"}, {testRowVitest, "vitest"}, {testRowMocha, "mocha"},
		{testRowRspec, "rspec"}, {testRowPhpunit, "phpunit"}, {testRowCtest, "ctest"},
		{testRowGoTest, "go test"}, {testRowCargoTest, "cargo test"}, {testRowNpmTest, "npm test"},
		{testRowYarnTest, "yarn test"}, {testRowPnpmTest, "pnpm test"}, {testRowDotnetTest, "dotnet test"},
		{testRowPython3Unittest, "python3 -m unittest"},
		{testRowPest, "pest"}, {testRowArtisanTest, "php artisan test"}, {testRowSwiftTest, "swift test"},
		{testRowBunTest, "bun test"},
	} {
		if c.row < 0 || c.row >= len(names) || names[c.row] != c.words {
			t.Errorf("the constant for %q is %d, which is no row holding those words", c.words, c.row)
		}
	}
}
