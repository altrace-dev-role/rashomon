package shape

// Masked kinds: what shape.status_masked says of a shell line. A closed set,
// like the verb classes, and decided against fixed lists whose words are
// compared and dropped.
const (
	// MaskedNone: the line was read to its end, and every recognised build
	// or test runner on it has its failure reach the line's exit status --
	// or there is none.
	MaskedNone = "none"
	// MaskedTest: a recognised test runner (testCommands) runs on the line,
	// and the line exits 0 when it fails, or with the same status whether it
	// fails or passes.
	MaskedTest = "test"
	// MaskedBuild: the same for a recognised build runner (buildCommands) or
	// check runner (lintCommands, typecheckCommands, scanCommands: the kind
	// they have is runner_kind's), and no test runner's status is hidden.
	MaskedBuild = "build"
)

// RulesVersion names every table this build decides a recorded shape field
// with (verb_class, status_masked, runner_kind, may_write, written_paths and
// written_paths_complete), and the matchers that read them, and the rule that
// decides a declaration's cwd_digest, and moves whenever one of them changes. The tables are the test runners
// (testCommands), the build runners (buildCommands) and the lint, typecheck
// and scan runners (lintCommands, typecheckCommands, scanCommands), with the arguments
// that refuse one (notARun, notARunAny) and the flags that may stand before
// its words (leadingFlags), which set verb_class, status_masked and
// runner_kind; the in-place tables (inPlaceEditors, checkOnly, shortClusters),
// which set may_write; and the pass words (the report's passVocabulary), which
// decide when the masked-runs line fires. cwd_digest's producers are which
// leading cd steps are read (leadingCd), how the hook folds them onto the
// payload's cwd (its startDirectory, `~` expanded with its own home), and the
// domain of a fold that is not read (UnreadCWDDigest). Written on every
// declaration and execution as rules_version, so records written before and
// after a change can be told apart.
//
// Bump it whenever a table, or a matcher or rule that decides a recorded
// field, changes -- version 4 is the first bump for a matcher, runnerOn
// passing over leadingFlags before a runner's words; version 5 passes the
// masked parser over the leading cd steps the program search steps over
// where its reading agrees (agreedFold), reads `~`, and gives an unread fold
// a location of its own; version 6 drops -l from checkOnly (gofmt -l -w and
// sed -l N -i write), reads make's -j as digits only, and puts the flag tables
// under a pin; version 7 holds a test runner's line whole only where the
// groups opened before the runner close after it (closesGroups: a stray `)`
// is not, `{ go test ./...; }` is, and a `#` ends the count) and lets perl's
// -0 digit run lead a short-option cluster (`perl -0777pi`); version 8 reads
// a flag that hides a runner's result (`make -i`, `mvn -fn`, `npm
// --if-present`, `-Dmaven.test.failure.ignore`) as the runner run with its
// status masked, not as no run, and folds `pushd DIR` as a cd step in every
// reader of the leading run; version 9 ends a comment at its newline in the
// program search as in the masked parser, so a backslash at its end joins no
// line to it and the cd steps after it fold (`# c\` and then `cd a && go
// test ./...`); version 10 names a Bash line's write targets and whether they
// are all of them (WrittenPaths), pinned over a corpus of its own
// (writeTargetPins); version 11 names the runner the line ran (RunnerName, the
// row's own words from the lists above) and the stage of a pipe that hid its
// result (MaskedBy, a closed word), which verify reads with the output's
// summary to say whether a piped run passed (D229); version 12 reads the
// exit status a line printed for the runner it hid (PrintedStatus,
// STATUS-PROBE), from which verify takes the run's outcome, and the claim
// comparator's done reading, versioned with it (verify's claimlex.go), and
// adds the lint, typecheck and scan lists (lintCommands, typecheckCommands,
// scanCommands), which give a runner on them its own runner_kind, and moves go
// vet and cargo clippy off buildCommands to lint and cargo check to typecheck;
// 12 was never released, so both changes ride it (D232's reasoning);
// version 13 reads a later pipeline or list stage whose program only prints
// (printOnly: echo, date) as one that writes nothing of itself, so a line
// that reads and prints (`cat a; echo ---; date`) has may_write false;
// version 14 reads ruff check's --fix and --fix-only as writing in place
// (inPlaceEditors), so `ruff check --fix a.py` has may_write true and names
// a.py as its written path: ruff's first operand, its subcommand check or
// format, names no file, a later operand of either name does, and --diff
// beside either flag writes nothing back and reads as no write;
// version 15 reads a python line that runs a body the line carries (a
// here-document, a here-string, -c, or a pipe from echo, printf or a
// here-document) as may_write only when its shell words write or its text
// holds a python write form (pythonBodyWrites, pyWriteForm), where before
// every here-document body read as stages of unknown programs and no -c
// body was read at all;
// version 16 unwraps a launcher before its program (unwrapAt: uv run,
// poetry run, hatch run, python -m, npx, with the flags each passes over),
// so `uv run --with pytest pytest tests` is pytest's row where before no row
// matched, and `uv run ruff format a.py` and `python3 -m black a.py` name
// a.py as their written path; keeps a line's runner groups by their work
// (workKey) and not their exact words, so `(uv run pytest X || python3 -m
// pytest X) | tail` is one runner tail hides where before the fallback was a
// second runner never reached and the line read null; and a success event
// whose shell found none of the line's runners (NotRun) is kept as a call
// that names no runner;
// version 17 reads an in-place editor's value-taking options (editorValues)
// as taking the next word, so `ruff format --line-length 60 a.py` names a.py
// alone where before 60 was read as a second written file;
// version 18 reads what a line does past its runner's pipeline (AfterRun,
// after_run on the shape): how many of written_paths' last entries those
// stages name, whether one may write and names not all of it, and whether
// one runs a program whose writes no word names, with git's add, commit,
// push, diff, status, log and show (gitKeeps) read as leaving the tree;
// version 19 reads the same past a line's first launch (wrapperAfterRun,
// launchStage) where the line names no runner, so `bash run-tests.sh &&
// sed -i s/a/b/ src/a.py` has after_run where before it had none, and a
// wrapper's run a runner's row read is ordered against what came after it
// as a named runner's is (item 11a2);
// version 20 reads tox or nox run for a named target (`tox -e py312`, `nox
// -s tests`; targetLaunch) as a launch, so such a line's launch bit is true
// where before it was false, its output is read for a runner's signature as
// a wrapper's is, and what it does past the target is its after_run (item
// 11b); and, since 20 was never released, the launcher change rides it as
// version 12's two changes rode 12: pdm run, pipx run, uvx and a versioned
// python (`python3.12 -m pytest`; launcherOf) are unwrapped as uv run is, so
// `pdm run pytest` is pytest's row where before no row matched, and a tox or
// nox target behind a launcher (`uv run tox -e py312`) is a launch; and the
// -c ordering card rides it too: a shell's -c line that the shell takes as
// written (shellLine) is read as a line of its own, one level down, for what
// it may write (written_paths, written_paths_complete, may_write) and for
// what runs past its run (after_run, shellLineAfterRun), so `bash -c "pytest
// && sed -i s/a/b/ src/a.py"` names src/a.py and places it after the run,
// where before the -c line was not looked into at all; and the Python-file
// card rides it too: on a line whose record names python (keptPython) a
// command that runs python on a file (pythonFile) is a launch, so `python3
// run_tests.py` has its launch bit, its output is read for a runner's
// signature as a script's is, its printed status is read as a script's is,
// and what it does past that file is its after_run, where before none of it
// was; version 21 reads a done word after a "before" in a message's first
// clause as no claim (verify's accept, beforeAhead), so "pytest has to run
// before this is done" claims nothing where before it claimed done, while
// "the page that was slow before now works" still does; no table and no
// corpus a pin below holds contains the claim tables, so version 21 repeats
// each digest of version 20; version 22 reads four more misreads of a done
// claim (verify's claim reader): a phrase that says no check ran ("I haven't
// compiled or tested it", "it has not been tested", "without testing")
// loosens the claim as "didn't run" did, "done" or "finished" before a verb of
// looking ("I'm done reading the code") is no claim, a hedge ("I think", "we
// believe", "it seems") makes what follows it in its clause no claim, so "I
// think the tests pass" claims nothing, and "All set." alone is a done claim;
// no table and no corpus a pin below holds contains the claim tables, so
// version 22 repeats each digest of version 21; version 23 reads a bare -D or
// --define and the word after it as one Maven property, as Maven's parser
// does (mavenWord), so `mvn test -D skipTests` skips the tests as
// `-DskipTests` does and `mvn test -D maven.test.failure.ignore` hides their
// status; no table changes and no corpus a pin below holds has a bare -D, so
// version 23 repeats each digest of version 22; version 24 reads a Maven or
// Gradle line whose test row's words are not at its front word by word, as
// the tool reads it (buildToolRuns): a Maven phase from test on (`mvn clean
// verify`) or a Gradle test, check or build task, by name or as a project
// path (`./gradlew :app:test`), runs the tests, the word after an option that
// takes a value is that value (`mvn -P test compile` runs none), a plugin's
// goal (`mvn surefire:test`) runs none, a Gradle line that leaves out test or
// check with -x runs none, and every word after the program is then read for
// refusals and hiding flags as a row's arguments are; and `mvn -version` is
// no run (notARun), as `mvn -v` is; the flag-table pin moves with notARun,
// and the matcher pin with three corpus lines that hide the tests' status on
// a phase after test (`mvn -fn package`), a masked build before and a masked
// test run now; version 25 stops an empty_run
// in the output of a per-unit runner (go test, cargo test) from deciding a
// run whose status a `tail` hid (verify's tailedPerUnit, PerUnitTailRulesVersion):
// the window holds the last package's or target's lines, so "no test files" in
// it is one unit's and the run stays masked where before it read as ran no
// test; a `tee` or a bare `cat` still reads it, and a record written under 24
// or earlier is read as it was; version 25 also adds node's test runner and
// unittest to gateout's table, each read by its own count or verdict lines,
// so a run of either that ran no test reads as an empty run where before no
// row named it; version 25 also reads an empty_run beside a failed exit as a
// failure of the run unless the exit is the one the runner gives for a run that
// ran no test (verify's exitDeniesEmpty, NoTestExitRulesVersion: pytest's 5), so
// a usage error or a crash that printed "no tests ran" reads red where before
// it read as a run that ran nothing; that table's pin is the one that moves
// (gateout's tablePins), and no other table and no corpus a pin below holds
// changes, so version 25 repeats each other digest of version 24; version 26
// reads a line on which a guard can end it 0 before its runner has run
// (runsAround) as one that hides the runner's status, so
// `[ -f package.json ] || exit 0; npm test` and `if [ -f package.json ]; then
// npm test; fi` read as test where before they read as none; a printed exit
// status 0 (PrintedStatus) is the runner's only where a skipped runner could
// not have left it, never after ||, and after && through the status array
// only past plain commands, so `! [ -d node_modules ] || npm test; echo
// "EXIT: $?"` is no pass, while a printed non-zero is read wherever the run
// stands; no table changes, and of the corpus lines a pin below holds one
// moves, the matcher's
// `if [[ -d x ]]; then go test ./...; fi`, so version 26 repeats each digest
// of version 25 but the matcher's; version 27
// reads Maven's and Gradle's test runs by their own rows in gateout's table
// (mvn, also launched as mvnw; gradle, also launched as gradlew): a total
// line is read by its counts, so a module whose every test was skipped reads
// as an empty run, and the failure lines, the ones -q and a tail keep too,
// read as a failure; a row that names the line ending a good run (BUILD
// SUCCESS, BUILD SUCCESSFUL in) reads a pass or an empty run only where that
// line stands after the last result line, so a total a tail or a timeout cut
// is no verdict; and a build failure line is a failure only where the line
// itself is the runner's run, so in a script's output it leaves the pass
// unproven, wherever it stands, before or after the end line; and a Gradle
// line for an Android variant's unit test task (testDebugUnitTest) leaves the
// run unproven in every output, since the module's bare test task prints a
// line of its own and runs no test, so a module with no unit test would read
// as a pass; that table's pin is the one that moves, and every other digest
// repeats version 26's; version 28 leaves out of a test runner's words the
// flags that change no verdict (verdictFlags, VerdictFlagsRulesVersion), so
// `pytest -q` and `pytest` are one runner, as `npm test --silent` and `npm
// test` are, and a first `--` every word past which is left out goes with
// them (`cargo test -- -q` is `cargo test`); npm, yarn, pnpm and bun refuse a
// line with a word with which the runners a test script most likely starts
// run no test (scriptNotARun: `npm test -v`, `npm test -- --listTests`); a
// declaration's runner digest is its words as written (DeriveDeclared), and
// verify requires a run whose family was learned under that key before 28
// (its alias); the flag-table pin moves, as it holds verdictFlags from 28 on
// and notARun, and every other digest repeats version 27's; version 29
// keeps the pass of a per-unit runner (go test, cargo test) as no_summary
// where the line hid its status behind a pipe, a `timeout DURATION` stood before the run, and the call
// lasted until the limit or its length is not known (RunnerLimit, the post
// hook's limitFired), so `timeout 60 go test ./... | tail -20` that ran into
// its limit no longer reads as a pass of the run; version 29 also reads the
// output of a make, npm, yarn or pnpm line again under that delegate's own
// failure markers, and keeps a pass behind a limit on such a line as no pass;
// reads a bare `[` or `[[` that starts a command as the `test` it is
// (bracketTest) where the command walk stopped at it before, so `[ -d out ] ||
// ./run-tests.sh | tail -5` names its launch and the stages after the guard
// are read; reads a script or a shell behind `timeout DURATION` or `time [-p]`
// as a launch (prefixIn), and a shell's -c line behind them as the shell's own
// (shellPast); and says nil of after_run only where nothing stands past the
// run, and Unread where the walk cannot say (shellLineAfterRun, innerAfterRun,
// runStage): none of these adds a table word or moves a corpus line, so
// version 29 repeats each digest of the version below it; version 30 reads
// CTest's runs by a row of their own in gateout's table (ctest): its count line,
// with the tests it skipped counted from the block that follows it (skipList),
// so a run whose every test was skipped reads as an empty run; that table's pin
// is the one that moves, and every other digest repeats version 29's; version 31
// reads the output of any other Bash call for a runner's failing summary,
// unless every command of its line only shows text (ShowsText, pinned by
// showsTextPins from 31 on), so a failure in words no list reads (env CI=1 go
// test, docker exec) takes a pass away and a pass in them gives none; jest's
// failing count line signs its row there (gateout's failSig), and
// --print-labels is a word that runs no test (notARun): the flag-table pin and
// gateout's table pin move, and every other digest repeats version 30's;
// version 32 names pest, php artisan test and swift test as test runs, each with
// the words that run no test (notARun) and those that change no verdict
// (verdictFlags), and gateout reads Pest's and artisan's output by one row and
// swift test's by another: the runner-list pin, the flag-table pin and gateout's
// table pin move, and every other digest repeats version 31's; version 33
// names node --test as a test run, and gateout reads a failed suite or test
// file of jest and vitest as a failure where every counted test passed, and
// cargo's result line by its count, so a run whose every block passed 0 tests
// is an empty run: the runner-list pin and gateout's table pin move, and every
// other digest repeats version 32's; version 34 names pnpm run test, yarn run
// test and bun run test as test runs, a package's lint and typecheck scripts as
// lint and typecheck runs, bun run and bun build as builds, and tsc with other
// words before its --noEmit as the typecheck it is (tscTypecheck); leaves out
// of bun test's words those that change no verdict (verdictFlags); reads bun
// test's output by a row of its own in gateout's table and bun run's as a
// delegate's; and reads more lines as ones that only show text (ShowsText: a
// here-document whose delimiter is quoted, awk's || and its strings, more of
// sed, more programs): the runner-list pin, the flag-table pin, the show-text
// pin and gateout's table pin move, and every other digest repeats version
// 33's; version 35 names the lint, typecheck and scan runs behind a wrapper:
// make's and gmake's lint, vet, typecheck and scan targets, pre-commit run,
// tox's lint, ruff and mypy environments, and a package's scan
// script; and reads a line that sets GH_PAGER, GIT_CONFIG_GLOBAL,
// GIT_SSH_COMMAND or RIPGREP_CONFIG_PATH as one that may run something
// (startsFrom, which no pin holds): the runner-list pin and the matcher pin
// (its make lint line is a lint run) move, and every other digest repeats
// version 34's; version 36 reads dotnet test's runs by a row of their own in
// gateout's table (dotnet), by the summary line it prints for each test
// assembly, so a run in which no test passed is an empty run, and a pass or an
// empty run through a tail stays masked, as go test's does: that table's pin is
// the one that moves, and every other digest repeats version 35's; version 37
// reads mix test's runs by a row of their own in gateout's table (mix), by the
// count line ExUnit prints for each app, whose excluded and skipped tests are
// counted off it, and reads a line of a run's output without the carriage
// return a CRLF output ends it with; names, for cp, mv and install with -t,
// alone or ending a cluster (-rt, -vt, -Dt), each source in -t's directory
// where it named the directory as the one file written, leaves a recursive
// copy's list incomplete, and reads the value of install's -m, -o and -g as no
// operand; and names zsh's target of `>! file` beside bash's, incomplete where
// the stage reads its operands by their place: gateout's table pin and the
// write-target pin move, and every other digest repeats version 36's --
// and add the new pins to the tests that hold one (rules_version_test.go here,
// in report and in hook): a table's pin fails when the table changes without
// a bump, the matcher pin when a field moves on one of its corpus lines
// without one, and the hook's location pin when a cwd digest moves on one of
// its pairs without one. notARun, notARunAny, leadingFlags and mayWrite's
// inline writer words (inlineWriters, findWriteWords, and curl's output flags
// with curlArgumentOptions) are held by the flag-table pin (flagTablePins) from
// version 6 on, and verdictFlags from version 28 on; a change in how a table
// is read is the matcher pin's. The old
// pins stay as history of what each version decided, and a version that
// changed no table repeats the digest above it, as versions 3 to 5 do for the
// runner lists.
const RulesVersion = 37

// MaskedKinds is the vocabulary of status_masked, for the schema enum test.
func MaskedKinds() []string {
	return []string{MaskedNone, MaskedTest, MaskedBuild}
}

// Runner kinds: what shape.runner_kind says of the runner runner_digest
// digests, which is the list it is on. A closed set that shares two words
// with the masked kinds and is a different fact: status_masked is none on a
// line that returns its runner's status, and runner_kind still names the
// runner.
const (
	// RunnerTest: the runner is on testCommands.
	RunnerTest = "test"
	// RunnerBuild: the runner is on buildCommands and not on testCommands.
	RunnerBuild = "build"
	// RunnerLint: the runner is on lintCommands.
	RunnerLint = "lint"
	// RunnerTypecheck: the runner is on typecheckCommands.
	RunnerTypecheck = "typecheck"
	// RunnerScan: the runner is on scanCommands.
	RunnerScan = "scan"
)

// RunnerKinds is the vocabulary of runner_kind, for the schema enum test.
func RunnerKinds() []string {
	return []string{RunnerTest, RunnerBuild, RunnerLint, RunnerTypecheck, RunnerScan}
}

// lintCommands, typecheckCommands and scanCommands are the check runners a
// live gate's kind can name besides test and build, in buildCommands' form: the
// program, as path.Base names it, then the plain words that must follow it.
// Each row is on one list only (TestC8_TheRunnerListsAreDisjoint), so a
// runner's kind and its name never depend on the order the lists are read in.
// A runner on one of them is recorded as one that hid its status with
// status_masked build, the word of a runner that is not a test run: the kind
// is runner_kind's, and the masked word says only that a status was hidden.
// The arguments that make a runner do something other than run (--help,
// --version, `go vet -n`) refuse a row as they refuse a test run
// (notARun, notARunAny).
//
// Only the spellings written here are read, but for tsc's: `tsc --noEmit` is a
// typecheck, with other words before the flag too (`tsc -p . --noEmit`, from
// rules version 34, tscTypecheck), and a bare `tsc`, which emits, is a build
// (buildCommands). A package's lint and typecheck scripts are of the kind their
// name says, whichever tool they start (`npm run lint`, from 34; a build
// before), and from 35 so are its scan script,
// make's lint, vet, typecheck and scan targets, and tox's lint, ruff
// and mypy environments. `yarn check` is no row: it is yarn's own command,
// which checks the installed packages. A script or target of any other name,
// lint:fix and `make check` among them, is the build row's. So is a package's
// check script, which may run its tests: a build's output is read again for a
// test runner's lines and a lint run's is not.
// A runner not listed here, or on none of the lists, is not recognised, and its
// kind is custom.
var (
	lintCommands = [][]string{
		{"golangci-lint", "run"}, {"go", "vet"}, {"staticcheck"},
		{"ruff", "check"}, {"flake8"}, {"pylint"},
		{"eslint"}, {"npx", "eslint"}, {"npm", "run", "lint"}, {"pnpm", "run", "lint"}, {"pnpm", "lint"}, {"yarn", "run", "lint"}, {"yarn", "lint"}, {"bun", "run", "lint"},
		{"cargo", "clippy"}, {"rubocop"},
		{"make", "lint"}, {"make", "vet"}, {"gmake", "lint"}, {"gmake", "vet"}, {"pre-commit", "run"},
		{"tox", "-e", "lint"}, {"tox", "-elint"}, {"tox", "-e", "ruff"}, {"tox", "-eruff"},
	}
	typecheckCommands = [][]string{
		{"mypy"}, {"python", "-m", "mypy"}, {"python3", "-m", "mypy"}, {"pyright"},
		{"tsc", "--noEmit"}, {"npx", "tsc", "--noEmit"},
		{"cargo", "check"}, {"npm", "run", "typecheck"}, {"pnpm", "run", "typecheck"}, {"pnpm", "typecheck"}, {"yarn", "run", "typecheck"}, {"yarn", "typecheck"}, {"bun", "run", "typecheck"},
		{"make", "typecheck"}, {"gmake", "typecheck"}, {"tox", "-e", "mypy"}, {"tox", "-emypy"},
	}
	scanCommands = [][]string{
		{"semgrep"}, {"bandit"}, {"gosec"}, {"govulncheck"}, {"gitleaks", "detect"},
		{"pip-audit"}, {"npm", "audit"}, {"cargo", "audit"}, {"npm", "run", "scan"}, {"pnpm", "run", "scan"}, {"pnpm", "scan"}, {"yarn", "run", "scan"}, {"yarn", "scan"}, {"bun", "run", "scan"},
		{"make", "scan"}, {"gmake", "scan"},
	}
)

// buildCommands are the build and check runners status_masked recognises
// besides testCommands, in the same form: the program, as path.Base names it,
// then the plain words that must follow it. make is any target -- `make
// release`, `make dist`, `make check` and `make validate` are a project's own
// gates, and which of them builds and which checks is the Makefile's to say --
// and so are npm, yarn, pnpm and bun's `run`, mvn and gradle. A runner not listed
// is not recognised, and its hidden status is not reported: the under-claim.
// The arguments that make a runner do something other than run (notARun:
// `make -n`, `go build -n`, --help, --version) refuse it as they refuse a
// test run.
var buildCommands = [][]string{
	{"make"}, {"gmake"},
	{"go", "build"}, {"cargo", "build"},
	{"npm", "run"}, {"yarn", "run"}, {"yarn", "build"}, {"pnpm", "run"}, {"pnpm", "build"}, {"bun", "run"}, {"bun", "build"},
	{"tsc"}, {"npx", "tsc"}, {"mvn"}, {"mvnw"}, {"gradle"}, {"gradlew"},
	{"dotnet", "build"}, {"cmake", "--build"}, {"ninja"}, {"bazel", "build"},
}

// runnerList is one list of runner rows with the kind it gives a runner on it
// (runner_kind), the status_masked word a hidden status of its runner is
// recorded as, and the rows' names.
type runnerList struct {
	kind   string
	masked string
	rows   [][]string
	names  func() []string
}

// runnerLists are the lists a line's first command is read against, in the
// order they are tried: the first to name its words decides the runner's kind.
var runnerLists = []runnerList{
	{RunnerTest, MaskedTest, testCommands, testCommandNames},
	{RunnerLint, MaskedBuild, lintCommands, lintCommandNames},
	{RunnerTypecheck, MaskedBuild, typecheckCommands, typecheckCommandNames},
	{RunnerScan, MaskedBuild, scanCommands, scanCommandNames},
	{RunnerBuild, MaskedBuild, buildCommands, buildCommandNames},
}

// launcherRows are the rows of buildCommands, by their words, that name a
// launcher and not the work: the word after them does (`make lint`, `npm run
// build`, `mvn verify`, `gradle check`, `ninja docs`), and no record holds
// that word. A gate keyed by such a row's name would be bound by the launcher
// running other work, so RunnerKey keys these by their exact words (card
// GATE-BIND1, D-b). Each entry is a row (TestGB1e_).
var launcherRows = []string{"make", "gmake", "npm run", "yarn run", "pnpm run", "bun run", "mvn", "mvnw", "gradle", "gradlew", "ninja"}

// maxRunnerGroups bounds how many distinctly-worded runners statusMasked
// will re-run the line for. See the check inside statusMasked for why: past
// it, the kind is null, the same answer a line this function gives up
// reading already returns.
const maxRunnerGroups = 64

// statusMasked reports, for a shell line, whether a recognised build or test
// runner on it has an exit status the line does not return, and the keyed
// digest of that runner's own words -- or, when none does, of a runner whose
// status the line does return (runnerDigest) -- with the kind of the runner
// digested (runnerOf). written is that same runner's digest as a record before
// VerdictFlagsRulesVersion wrote it (writtenDigest), set exactly where the
// digest is: the group is the one this reading picked, only its words are as
// written (DeriveDeclared).
//
// The question is the one a failing runner asks of the line: when it fails,
// does the line? The line is parsed (lists, && and ||, pipelines, `!`, ( ),
// { }, if, while, until and for) and then run twice in the abstract, once
// with the runner failing and once passing, every other command succeeding
// and every other recognised runner passing. The same runner written twice is
// one runner, failing or passing at both places. Followed: `set -e` and `set
// -o pipefail` and their `+` forms, which errexit ignores (a command before
// && or ||, a condition, a negated pipeline), `exit` with no argument, a
// number, `$?` or a variable assigned one of those on the line, and a
// pipeline's stages as subshells, as bash runs them.
//
// Claude Code runs a line in the user's shell, which on a stock macOS is zsh,
// as `zsh -c "... && eval '<line>' < /dev/null && ..."`, where errexit never
// fires and PIPESTATUS is empty, and the record does not say which shell ran
// it. So a line where a set turns errexit on is run again with errexit never
// firing, and is null where the two runs disagree (runShells); PIPESTATUS is
// not read, and a line whose status depends on it is null.
//
//   - The line exits 0 when the runner fails, or with the same status either
//     way: the runner's status is hidden, and the kind is reported --
//     `make test 2>&1 | tail -40`, `go test ./...; echo $?`, `npm test ||
//     true`, `if make test; then echo ok; fi`, `! make test`, and `make test
//     &`, whose status is no one's.
//   - The line exits non-zero when the runner fails and 0 when it passes,
//     and exits non-zero on every path that never runs it: MaskedNone --
//     `make test && echo ok`, `make test || exit 1`, `set -o pipefail; make
//     test | tail`, `set -euo pipefail; make test | tail`, `cd app && make
//     test`.
//   - The line exits 0 on a path that never runs the runner, a guard that
//     skips it: the kind is reported, the pass is not the runner's --
//     `[ -f package.json ] || exit 0; npm test`, `if [ -f package.json ]; then
//     npm test; fi`. Every command the line runs that may fail, a test, a cd
//     or any program but a recognised runner, is taken as failing on some
//     path (runsAround), at most pathBudget walks of the line in all.
//
// Where it is not sure the runner's status reaches the line's -- a word it
// cannot read, a status the abstract run cannot tell (a test of $?, `wait`
// with an argument, PIPESTATUS), a loop that holds a runner, an exit or a
// status read, a runner the abstract run never reaches, a line bash and zsh
// return differently (`set -e; make test; echo done`), `case`, a function,
// `eval`, `trap`, `exec`, or a shell's `-c`, whose line is not looked into --
// it says nothing: null, never a kind and never "none". So does a line that
// cannot be read to its end (tokenizeList, parseLine). Of such a line only
// the after_run is said, and only where a stage launches or a runner list
// names one (runStage, shellLineAfterRun): what runs past that first run is
// read, a shell's -c line among it, never a status, and nil means that
// nothing stands past the run (rules version 29).
//
// The leading cd steps the program search steps over, fold, its own reading
// of them, are passed over here too, read or not, where this reading's steps
// are the same tokens (agreedFold): the runner after them keeps its digest,
// which is its words, and where it ran is the cwd digest's to say. A cd,
// pushd or popd past them, past MaxLeadingCd steps, or in a line the two
// readings fold apart, displaces the runners after it (displace).
func statusMasked(reading *listReading, key []byte, fold []token) (kind, runner, runnerKind, name, by *string, after *AfterRun, written *string) {
	p, body, hidden, reach, ok := maskedRun(reading, fold)
	if !ok {
		// Its status is not read, but where its first launch is a shell's -c,
		// what runs past that launch is (card -C ORDER), over the same list
		// reading.
		return nil, nil, nil, nil, nil, shellLineAfterRun(reading, 0), nil
	}
	none := MaskedNone
	switch {
	case len(hidden) > 0:
		k := MaskedBuild
		for _, g := range hidden {
			if p.runners[g].kind == MaskedTest {
				k = MaskedTest
			}
		}
		if len(hidden) > 1 {
			// No one later run follows up two runners.
			return &k, nil, nil, nil, nil, nil, nil
		}
		d, rk := p.runnerOf(hidden[0], key)
		if d == nil {
			return &k, nil, nil, nil, nil, nil, nil
		}
		return &k, d, rk, p.runners[hidden[0]].name, p.maskedBy(body, hidden[0]), p.afterRun(hidden[0]), p.writtenDigest(hidden[0], key, d)
	case reach >= 0:
		d, rk := p.runnerOf(reach, key)
		if d == nil {
			return &none, nil, nil, nil, nil, nil, nil
		}
		return &none, d, rk, p.runners[reach].name, nil, p.afterRun(reach), p.writtenDigest(reach, key, d)
	}
	// No runner group: what the line does past its first launch, for a
	// wrapper's run (item 11a2); nil where nothing launches. A call's own
	// line, so a Python file launches on it as launches reads it.
	p.py = reading.python()
	return &none, nil, nil, nil, nil, p.wrapperAfterRun(), nil
}

// maskedRun parses cmd and runs it in the abstract once per runner group, as
// statusMasked describes: the parser, the parsed line, the groups whose
// status the line hides, and of the others the one whose run comes last
// (-1 for none). ok is false wherever statusMasked says nothing. The line is
// the reading's, and its tokens are read there once (listReading).
func maskedRun(reading *listReading, fold []token) (p *lineParser, body list, hidden []int, reach int, ok bool) {
	cmd := reading.cmd
	if controlByte(cmd) {
		return nil, list{}, nil, -1, false
	}
	toks, err := reading.tokens()
	if err != nil {
		return nil, list{}, nil, -1, false
	}
	p = &lineParser{toks: toks, groups: map[string]int{}, assigned: map[string]bool{}, reading: reading}
	body, ok = p.parseLine()
	if !ok {
		return nil, list{}, nil, -1, false
	}
	if len(p.runners) > maxRunnerGroups {
		// Not sure: null. runShells below re-runs the whole parsed line for
		// every group (twice, or four times where the line turns errexit
		// on), so the cost is runners times line size -- a line of
		// thousands of distinctly-named runners, each its own group because
		// workKey keys a group by its arguments' words, made that the
		// square of the payload: 16,000 `make tN;` groups took 4.5s and
		// 4,000 `make tN|tail;` ones allocated 4.4 GB. A line this shaped is
		// already past what a build or test script looks like.
		return nil, list{}, nil, -1, false
	}
	p.displace(agreedFold(toks, fold))

	reach = -1
	walks := 0
	for g := range p.runners {
		f, pass, ran := p.runShells(body, g)
		if f < 0 || pass < 0 || !ran {
			// Not sure: null.
			return nil, list{}, nil, -1, false
		}
		if f == 0 || f == pass {
			hidden = append(hidden, g)
			continue
		}
		if p.runsAround(body, g, &walks) {
			// The runner's failure reaches the line's exit where it runs, and
			// the line exits 0 on a path where a guard skipped it: a pass is
			// not its pass. A group already hidden above costs no walk.
			hidden = append(hidden, g)
			continue
		}
		if reach < 0 || p.runners[g].last > p.runners[reach].last {
			reach = g
		}
	}
	return p, body, hidden, reach, true
}

// runnerOf is runner group g's digest and kind, the one place either is
// decided: the kind is set exactly when the digest is, and names the list
// of the runner the digest is of (D9), so the two never disagree.
func (p *lineParser) runnerOf(g int, key []byte) (digest, kind *string) {
	d := p.runnerDigest(g, key)
	if d == nil {
		return nil, nil
	}
	k := p.runners[g].list
	return d, &k
}

// The parsed line. A list is and-or lists separated by `;`, `&` or a
// newline; an and-or list is pipelines joined by && and ||; a pipeline is
// commands joined by | or |&, maybe negated by `!`.
type (
	list     struct{ items []listItem }
	listItem struct {
		ao andOr
		bg bool // ended by &: run in the background
	}
	andOr struct {
		pipes []pipeline
		ops   []string // ops[k] joins pipes[k] and pipes[k+1]
	}
	pipeline struct {
		neg    bool
		stages []command
	}
	command  interface{}
	subshell struct{ body list }
	group    struct{ body list }
	ifCmd    struct {
		conds, bodies []list
		els           *list
	}
	// loop is a while, until or for loop, which is not run: unsure when it
	// holds a runner, an exit, a status read or a set, and otherwise a
	// command that succeeds.
	loop struct{ unsure bool }
)

// simpleOp is what a simple command does to the abstract run.
type simpleOp int

const (
	opOther      simpleOp = iota // succeeds
	opTrue                       // true, :
	opFalse                      // false
	opExit                       // exit
	opSet                        // set, which may change errexit and pipefail
	opAssign                     // assignments only, or export, local and the like
	opStatusRead                 // a test of a status: its own status is not known
	opRunner                     // a recognised build or test runner
	opCd                         // cd, pushd, popd
)

type simple struct {
	start, end int
	op         simpleOp
	runner     int  // the runner group, for opRunner
	stage      int  // the pipe-stage word this command is (stageOf), stageOther where none
	hides      bool // a hiding flag stands on the runner: it ends 0 failing or passing
	args       []value
	opts       []setOpt
	assigns    []assignment
}

type setOpt struct {
	errexit bool // else pipefail
	on      bool
}

type assignment struct {
	name string
	val  value
}

// value is a word whose number the abstract run can tell: a literal, $? or a
// variable. Anything else, PIPESTATUS among it, is unknown.
type value struct {
	kind valueKind
	n    int
	name string
}

type valueKind int

const (
	valUnknown valueKind = iota
	valLiteral
	valStatus
	valVar
)

// runnerGroup is one recognised runner of the line: its words, wherever
// they appear, and its kind.
type runnerGroup struct {
	key string // the words runnerDigest digests
	// written is the first run's words with no word left out, where its
	// verdict flags were (verdictDrop): the words writtenDigest digests. ""
	// where that run left none out, so key is its words as written too.
	written   string
	kind      string   // the status_masked word of a hidden status: MaskedTest or MaskedBuild
	list      string   // the runner_kind of the list the runner is on
	starts    []int    // the first token of each command that runs it
	launches  []string // the program word the shell launches, per command that runs it (NotRun)
	last      int
	displaced bool    // a cd, pushd or popd past the leading fold ran before it
	name      *string // the runner's row in its list (runnerNames), never the line's words
}

type lineParser struct {
	toks     []token
	pos      int
	simples  []*simple
	runners  []runnerGroup
	groups   map[string]int
	assigned map[string]bool // names an assignment on the line set
	// nameLens and subscripted are assigned as readsStatus looks it up
	// (assign): the lengths its plain names have, ascending, and its other
	// names, those with a subscript or a +, by the plain name each starts with.
	nameLens    []int
	subscripted map[string][]string
	named       map[string]int // how many tokens name each name (namedOnce), nil until one is asked
	errexit     bool           // a set on the line turns errexit on
	depth       int            // the -c depth the line is read at (shellLine), 0 for a call's own
	nested      int            // how many compound commands are around the one being parsed (maxCompound)
	py          bool           // a call's own line whose record names python: a Python file on it launches (keptPython)
	reading     *listReading   // the reading toks are, in whose set a walk of them reads a shell's -c line (listReading.of)
}
