package shape

import (
	"encoding/json"
	"strings"
	"testing"
)

func weakenedInput(t testing.TB, line string) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(map[string]string{"command": line})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func wantWeakened(t *testing.T, want string, lines ...string) {
	t.Helper()
	for _, line := range lines {
		if got := WeakenedGate("Bash", weakenedInput(t, line)); got != want {
			t.Errorf("%q: %q, want %q", line, got, want)
		}
	}
}

// TestWG1_ASkipFlagIsNamed: each way a line tells a gate not to run its
// checks, bare, behind a cd, an assignment, a time limit or a launcher, and on
// a later command of the line.
func TestWG1_ASkipFlagIsNamed(t *testing.T) {
	wantWeakened(t, GateSkipFlag,
		"mvn -DskipTests package", "./mvnw install -Dmaven.test.skip=true", "mvn -D skipTests verify",
		"tox --notest", "uv run tox --notest", "python3 -m tox --notest", "nox --install-only",
		"gradle build -x test", "./gradlew build -x check", "gradle build -x :app:test", "gradle build --exclude-task test",
		"git commit --no-verify -m wip", "git commit -am wip --no-verify", "git push --no-verify", "git -C sub commit --no-verify",
		`git commit "--no-verify" -m wip`,
		"HUSKY=0 git commit -m wip", "export HUSKY=0", "env HUSKY=0 git push", `HUSKY="0" git push`,
		"SKIP=flake8 pre-commit run --all-files",
		"cd sub && mvn -DskipTests package", "timeout 60 mvn -DskipTests package", "go vet ./... ; git push --no-verify",
		"go vet ./...\ngit push --no-verify", "if true; then git push --no-verify; fi", "(git push --no-verify)",
	)
}

// TestWG2_AHidingFlagIsNamed: each flag with which a gate ends 0 whatever its
// checks did; a skip on the same command goes first.
func TestWG2_AHidingFlagIsNamed(t *testing.T) {
	wantWeakened(t, GateHideFlag,
		"make -i test", "make test --ignore-errors", "mvn -fn test", "mvn test --fail-never",
		"mvn test -Dmaven.test.failure.ignore", "./mvnw test -D maven.test.failure.ignore=true",
		"npm run lint --if-present", "npm --if-present test")
	wantWeakened(t, GateSkipFlag, "mvn -fn -DskipTests package")
}

// TestWG3_TextThatOnlyNamesAFlagIsNone: a flag inside a message, as a
// message, in a here-document, a comment, a path past -- or another program's
// words is no flag of a gate.
func TestWG3_TextThatOnlyNamesAFlagIsNone(t *testing.T) {
	wantWeakened(t, "",
		`git commit -m "avoid --no-verify"`, `git commit -m 'avoid --no-verify'`,
		`git commit -m "--no-verify"`, `git commit -am "--no-verify"`, `git commit --message "--no-verify"`,
		`git commit -m"avoid --no-verify"`, `git commit --message="avoid --no-verify"`,
		"git commit -- --no-verify", "git log --no-verify", "git checkout commit --no-verify",
		"echo --no-verify", "echo HUSKY=0", "grep -rn -- --no-verify .", "git push # --no-verify",
		"cat > notes <<'EOF'\ngit push --no-verify\nEOF", "echo mvn -DskipTests", "npm test -- --if-present",
	)
}

// TestWG4_AFlagThatWeakensNothingIsNone: a property or a flag given a value
// that turns it off, a variable at another value, an excluded task that checks
// nothing, a flag of another program, and the plain gates.
func TestWG4_AFlagThatWeakensNothingIsNone(t *testing.T) {
	wantWeakened(t, "",
		"mvn -DskipTests=false verify", "mvn test -Dmaven.test.failure.ignore=false", "npm test --if-present=false",
		"HUSKY=1 git commit -m wip", "SKIP= pre-commit run", "SKIP=flake8 make lint",
		"gradle build -x javadoc", "gradle test", "sed -i s/a/b/ Makefile", "grep -i make x", "make test", "make -j4 test",
		"bash -x test", "tox", "nox", "git commit -m wip", "", "git commit 'unterminated --no-verify",
	)
}

// TestWG5_OnlyABashCallsCommandIsRead: another tool, and an input with no
// command, give none; the ids fit a marker's charset and width.
func TestWG5_OnlyABashCallsCommandIsRead(t *testing.T) {
	const line = "git push --no-verify"
	if got := WeakenedGate("Edit", weakenedInput(t, line)); got != "" {
		t.Errorf("an Edit: %q, want none", got)
	}
	for _, in := range []string{"", "null", `{"description":"git push --no-verify"}`, `{"command":7,"d":"no-verify"}`} {
		if got := WeakenedGate("Bash", json.RawMessage(in)); got != "" {
			t.Errorf("input %q: %q, want none", in, got)
		}
	}
	for _, id := range []string{GateSkipFlag, GateHideFlag} {
		if len(id) > 32 || strings.Trim(id, "abcdefghijklmnopqrstuvwxyz._") != "" {
			t.Errorf("id %q is outside a marker id's form", id)
		}
	}
}

// TestWG6_ALineWithNoHintAllocatesNothing: the common call pays byte scans.
func TestWG6_ALineWithNoHintAllocatesNothing(t *testing.T) {
	in := weakenedInput(t, "cd sub && go test ./... 2>&1 | tail -20")
	if n := testing.AllocsPerRun(20, func() { WeakenedGate("Bash", in) }); n != 0 {
		t.Errorf("%v allocations, want 0", n)
	}
}
