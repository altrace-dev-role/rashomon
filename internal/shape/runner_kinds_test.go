package shape

import (
	"slices"
	"strings"
	"testing"
)

// c8LintLines, c8TypecheckLines and c8ScanLines are lines whose first runner
// is on the lint, typecheck or scan list: each carries a runner digest, the
// runner_kind of its list and the row's own words as runner_name. A literal
// word each, not the constants, so the vocabulary is held to what the schema
// says.
var c8KindLines = []struct{ cmd, kind, name string }{
	{"golangci-lint run ./...", "lint", "golangci-lint run"},
	{"go vet ./...", "lint", "go vet"},
	{"staticcheck ./...", "lint", "staticcheck"},
	{"ruff check .", "lint", "ruff check"},
	{"flake8 src", "lint", "flake8"},
	{"pylint pkg", "lint", "pylint"},
	{"eslint .", "lint", "eslint"},
	{"npx eslint src", "lint", "npx eslint"},
	{"npx --yes eslint src", "lint", "npx eslint"},
	{"cargo clippy --all-targets", "lint", "cargo clippy"},
	{"cargo +nightly clippy", "lint", "cargo clippy"},
	{"rubocop", "lint", "rubocop"},

	{"mypy src", "typecheck", "mypy"},
	{"python3 -m mypy src", "typecheck", "python3 -m mypy"},
	{"pyright", "typecheck", "pyright"},
	{"tsc --noEmit", "typecheck", "tsc --noEmit"},
	{"npx tsc --noEmit", "typecheck", "npx tsc --noEmit"},
	{"cargo check --workspace", "typecheck", "cargo check"},

	{"semgrep --config auto .", "scan", "semgrep"},
	{"bandit -r src", "scan", "bandit"},
	{"gosec ./...", "scan", "gosec"},
	{"govulncheck ./...", "scan", "govulncheck"},
	{"gitleaks detect", "scan", "gitleaks detect"},
	{"pip-audit", "scan", "pip-audit"},
	{"npm audit", "scan", "npm audit"},
	{"cargo audit", "scan", "cargo audit"},

	// A package's lint and typecheck scripts, by name.
	{"npm run lint", "lint", "npm run lint"},
	{"npm run lint -- --fix", "lint", "npm run lint"},
	{"pnpm run lint", "lint", "pnpm run lint"},
	{"pnpm lint", "lint", "pnpm lint"},
	{"yarn run lint", "lint", "yarn run lint"},
	{"yarn lint src", "lint", "yarn lint"},
	{"bun run lint", "lint", "bun run lint"},
	{"npm run typecheck", "typecheck", "npm run typecheck"},
	{"pnpm run typecheck", "typecheck", "pnpm run typecheck"},
	{"pnpm typecheck", "typecheck", "pnpm typecheck"},
	{"yarn run typecheck", "typecheck", "yarn run typecheck"},
	{"yarn typecheck", "typecheck", "yarn typecheck"},
	{"bun run typecheck", "typecheck", "bun run typecheck"},

	// The wrapped forms of rules version 35.
	{"make lint", "lint", "make lint"},
	{"make -j4 lint", "lint", "make lint"},
	{"make vet", "lint", "make vet"},
	{"gmake lint", "lint", "gmake lint"},
	{"gmake vet", "lint", "gmake vet"},
	{"pre-commit run", "lint", "pre-commit run"},
	{"pre-commit run --all-files", "lint", "pre-commit run"},
	{"tox -e lint", "lint", "tox -e lint"},
	{"tox -elint", "lint", "tox -elint"},
	{"tox -e ruff", "lint", "tox -e ruff"},
	{"tox -eruff", "lint", "tox -eruff"},
	{"make typecheck", "typecheck", "make typecheck"},
	{"gmake typecheck", "typecheck", "gmake typecheck"},
	{"tox -e mypy", "typecheck", "tox -e mypy"},
	{"tox -emypy", "typecheck", "tox -emypy"},
	{"make scan", "scan", "make scan"},
	{"gmake scan", "scan", "gmake scan"},
	{"npm run scan", "scan", "npm run scan"},
	{"pnpm run scan", "scan", "pnpm run scan"},
	{"pnpm scan", "scan", "pnpm scan"},
	{"yarn run scan", "scan", "yarn run scan"},
	{"yarn scan", "scan", "yarn scan"},
	{"bun run scan", "scan", "bun run scan"},
	// A target of another name is the launcher's, a build.
	{"make lint-fix", "build", "make"},
	{"make check", "build", "make"},
	// A script of another name is the launcher's, a build.
	// A check script may run the tests, so it is one of them.
	{"npm run check", "build", "npm run"},
	{"pnpm run check", "build", "pnpm run"},
	{"yarn run check", "build", "yarn run"},
	{"bun run check", "build", "bun run"},
	{"npm run lint:fix", "build", "npm run"},
	{"yarn run build", "build", "yarn run"},
	{"bun run build", "build", "bun run"},
	{"bun build ./a.ts --outdir out", "build", "bun build"},

	// tsc with other words before its --noEmit.
	{"tsc -p . --noEmit", "typecheck", "tsc --noEmit"},
	{"tsc --project tsconfig.json --pretty --noEmit", "typecheck", "tsc --noEmit"},
	{"tsc --strict true --noEmit true", "typecheck", "tsc --noEmit"},
	{"tsc -p . --noEmit --skipLibCheck", "typecheck", "tsc --noEmit"},
	{"npx tsc -p tsconfig.json --noEmit", "typecheck", "npx tsc --noEmit"},
	{"npx --yes tsc -p . --noEmit", "typecheck", "npx tsc --noEmit"},

	// A bare tsc emits, so it stays a build, and so does every line on which
	// --noEmit is off, is another option's value, is past a -- or may be.
	{"tsc", "build", "tsc"},
	{"tsc -p .", "build", "tsc"},
	{"tsc -p . --noEmit=false", "build", "tsc"},
	{"tsc -p . --noEmit false", "build", "tsc"},
	{"tsc -p . --noEmit --noEmit false", "build", "tsc"},
	{"tsc -p . -- --noEmit", "build", "tsc"},
	{"tsc -p --noEmit", "build", "tsc"},
	{"tsc -p . \"--noEmit\"", "build", "tsc"},
	{"npx tsc -p . --noEmit false", "build", "npx tsc"},
}

// TestC8_RunnerKindIsTheListsWord: a lint, typecheck or scan runner carries
// its own kind, whether its line returns its status or a pipe hides it.
func TestC8_RunnerKindIsTheListsWord(t *testing.T) {
	for _, tc := range c8KindLines {
		for _, suffix := range []string{"", " 2>&1 | tail -20"} {
			cmd := tc.cmd + suffix
			t.Run(cmd, func(t *testing.T) {
				sh := verbOf(t, cmd)
				if sh.RunnerDigest == nil || sh.RunnerKind == nil || *sh.RunnerKind != tc.kind {
					t.Fatalf("digest set %t kind %s, want kind %s", sh.RunnerDigest != nil, orNil(sh.RunnerKind), tc.kind)
				}
				if sh.RunnerName == nil || *sh.RunnerName != tc.name {
					t.Errorf("runner_name %s, want %q", orNil(sh.RunnerName), tc.name)
				}
				want := MaskedNone
				if suffix != "" {
					want = MaskedBuild
				}
				if sh.StatusMasked == nil || *sh.StatusMasked != want {
					t.Errorf("status_masked %s, want %s: a check runner hides its status as a build's does", orNil(sh.StatusMasked), want)
				}
				if sh.VerbClass == VerbTest {
					t.Errorf("verb_class test: only the test list makes a test run")
				}
			})
		}
	}
}

// TestC8_AnExpansionBeforeNoEmitIsNoCheck: an expansion before tsc's --noEmit
// may be no word, or -p's missing value, and then --noEmit is another option's
// value, so the line is not read as the check. Break: skip a word that is not
// literal.
func TestC8_AnExpansionBeforeNoEmitIsNoCheck(t *testing.T) {
	for _, cmd := range []string{"tsc -p $DIR --noEmit", "tsc $FLAGS --noEmit", "npx tsc -p $DIR --noEmit"} {
		if sh := verbOf(t, cmd); sh.RunnerKind != nil && *sh.RunnerKind == RunnerTypecheck {
			t.Errorf("%q: runner_kind typecheck, want the build it may be", cmd)
		}
	}
}

// TestC8_NotARunIsNoRunner: help and version output is no lint, check or
// scan, so it is no gate run.
func TestC8_NotARunIsNoRunner(t *testing.T) {
	for _, cmd := range []string{
		"ruff --version", "eslint --help", "mypy --version", "golangci-lint --help", "semgrep -h",
		"go vet -n ./...", "cargo clippy --version", "npm audit --help",
		"npm run lint --version", "yarn lint --help", "bun run typecheck -v", "tsc -p . --noEmit --watch", "tsc --watch -p . --noEmit",
		"make lint -n", "pre-commit run --help", "tox -e lint --notest", "tox -e lint -e py311",
		// No row names these: yarn check is yarn's own command, not a script.
		// pnpm check has no row either, since only the run form is a build's.
		"yarn check", "pnpm check", "pre-commit install", "tox -e py311",
	} {
		if sh := verbOf(t, cmd); sh.RunnerDigest != nil || sh.RunnerKind != nil {
			t.Errorf("%q: runner digest set %t kind %s, want none", cmd, sh.RunnerDigest != nil, orNil(sh.RunnerKind))
		}
	}
}

// TestC8_TheRunnerListsAreDisjoint: a row is on one list only, so a runner's
// kind and its name never depend on the order the lists are read in.
func TestC8_TheRunnerListsAreDisjoint(t *testing.T) {
	seen := map[string]bool{}
	for _, l := range runnerLists {
		for _, r := range l.rows {
			w := strings.Join(r, " ")
			if seen[w] {
				t.Errorf("row %q is on two lists", w)
			}
			seen[w] = true
		}
	}
}

// TestC8_RunnerKindsAreTheFiveLists: the vocabulary, in the lists' order, for
// the schema enum test.
func TestC8_RunnerKindsAreTheFiveLists(t *testing.T) {
	if got, want := RunnerKinds(), []string{"test", "build", "lint", "typecheck", "scan"}; !slices.Equal(got, want) {
		t.Fatalf("RunnerKinds() = %q, want %q", got, want)
	}
}

// TestC8_RunnerNamesAreEveryRow: RunnerNames is every row of every list.
func TestC8_RunnerNamesAreEveryRow(t *testing.T) {
	n := 0
	for _, l := range runnerLists {
		n += len(l.rows)
		for _, r := range l.rows {
			if !slices.Contains(RunnerNames(), strings.Join(r, " ")) {
				t.Errorf("RunnerNames lacks %q", strings.Join(r, " "))
			}
		}
	}
	if got := len(RunnerNames()); got != n {
		t.Errorf("RunnerNames has %d words for %d rows", got, n)
	}
}
