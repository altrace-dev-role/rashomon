package acceptance

// NL29: on a line the masked parser refuses, after_run is nil only where
// nothing stands past the run (rules version 29, the nil rule). verify reads a
// nil as "nothing stands past the run", so a pass stood over a file the same
// call changed after it wherever the walk could not say what followed: a
// launch and then a shell's -c line, eval or trap; a -c line the shell
// expands, refuses, or that hides two runners; a shell on a here-document or
// a pipe; a run before the first launch. The walk starts at the first stage
// that launches or that is a test row or a launcher row (make, npm run, mvn,
// gradle and the like), not at a linter or a plain build, so a launcher in
// front of a -c line, eval or a script that writes is the run, and a linter or
// a build in front of the tests is not. Where the stages past the run are not
// all read, they are counted and also read as Unread, so a count is there where
// the files of the call were not walked. The first test is those lines, one
// row at the Stop line for each form the shape table pins; the second is the
// lines that keep their verdict.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// nl29Row is one call of a session: the line, and the file the call writes
// besides what its line says ("" for none).
type nl29Row struct {
	name, line, moves string
}

// nl29Move is that write, between the call's PreToolUse and its post, as
// sp29Edit writes internal/b.go.
func nl29Move(t *testing.T, dir, rel string) func() {
	return func() {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// nl29Stop runs the row's call in a go.mod project and returns the Stop line.
// The call states its length, 900 ms, as every call of a real session does,
// and its output is a passing go test's.
func nl29Stop(t *testing.T, r nl29Row, session string) string {
	t.Helper()
	e := newSteerEnv(t)
	dir := gi1Project(t, map[string]string{"go.mod": "module m\n"})
	call := wr1Call{command: r.line, stdout: wr1GoPass, ms: 900}
	if r.moves != "" {
		call.during = nl29Move(t, dir, r.moves)
	}
	line, _ := e.wr1Session(dir, session, call)
	if line == "" {
		t.Fatal("no Stop line")
	}
	return line
}

// TestNL29_AWriteTheWalkCannotPlacePastTheRunIsNotVerified: a go.mod project
// and one call whose line runs the tests and then writes internal/a.go, while
// the call also changed internal/b.go, a file no tool of the session names
// (the check binds a run only to files the session wrote by name before it, so
// a file the line names would leave a row passing with no reading of the
// line). The Stop line does not say verified: the pass was read, and the line
// follows it with a write. The rows are the forms the masked parser refuses
// and the walk read as nil before: a launch and then a shell's -c line, eval,
// trap or xargs sh -c, a shell on a file with -c after it, a loop's run and
// then a launch, a -c line the shell expands, two -c lines, two runners that
// hide their status, a -c line the parser refuses, a shell on a
// here-document or a pipe, a run before the first launch, a linter in front of
// a script that is followed by a write, and a launcher (make all) in front of
// a -c line or eval that writes and a script after it. Break: put any of those
// places back to nil, so the write stands before the run and the pass counts;
// or start the walk at a launcher no more, so the script after it is the run
// and the write before it counts.
func TestNL29_AWriteTheWalkCannotPlacePastTheRunIsNotVerified(t *testing.T) {
	for _, r := range []nl29Row{
		{"a: a launch, then a shell's -c line", `./run-tests.sh && bash -c 'cp b/b.go internal/a.go'`, "internal/b.go"},
		{"a: a launch, then eval", `./run-tests.sh && eval "cp b/b.go internal/a.go"`, "internal/b.go"},
		{"a: a launch, then trap", `./run-tests.sh && trap "cp b/b.go internal/a.go" EXIT`, "internal/b.go"},
		{"a: a launch, then xargs sh -c", `./run-tests.sh; echo internal/a.go | xargs -n1 sh -c 'cp b/b.go "$0"'`, "internal/b.go"},
		{"a: a shell on a file with -c after it", `bash run-tests.sh -c conf && cp b/b.go internal/a.go`, "internal/b.go"},
		{"a: a loop's run, then a launch", `for p in a b; do go test ./$p; done; ./run-tests.sh; cp b/b.go internal/a.go`, "internal/b.go"},
		{"b: a -c line the shell expands", `bash -c "cd $PWD && go test ./... && cp b/b.go internal/a.go"`, "internal/b.go"},
		{"c: a -c line, then another", `bash -c 'go test ./...' && bash -c 'cp b/b.go internal/a.go'`, "internal/b.go"},
		{"d: two runners hide their status in the -c line",
			`bash -c 'go test ./a | tail -1; go test ./b | tail -1; cp b/b.go internal/a.go'`, "internal/b.go"},
		{"e: a -c line the parser refuses", `bash -c './run-tests.sh && eval "cp b/b.go internal/a.go"'`, "internal/b.go"},
		{"f: a shell on a here-document", "bash <<'E'\ngo test ./...\ncp b/b.go internal/a.go\nE\n", "internal/b.go"},
		{"f: a shell on a pipe", `printf 'go test ./...\ncp b/b.go internal/a.go\n' | bash`, "internal/b.go"},
		{"f: a shell on a here-document, on a refused line", "eval \"echo hi\"; bash <<'E'\ngo test ./...\nE\n", "internal/b.go"},
		{"g: a run before the first launch", `trap "echo bye" EXIT; go test ./...; cp b/b.go internal/a.go; ./deploy.sh`, "internal/b.go"},
		{"g: a run, then a write that reads quietly", `trap "echo bye" EXIT; go test ./...; cp b/b.go internal/a.go`, "internal/b.go"},
		{"h: a linter, a launch, then a shell's -c line", `go vet ./... && ./run-tests.sh && bash -c 'cp b/b.go internal/a.go'`, "internal/b.go"},
		{"i: a launcher, a -c line, then a launch", `make all && bash -c 'cp b/b.go internal/a.go' && ./deploy.sh`, "internal/b.go"},
		{"i: a launcher, eval, then a launch", `make all; eval "cp b/b.go internal/a.go"; ./deploy.sh`, "internal/b.go"},
	} {
		t.Run(r.name, func(t *testing.T) {
			line := nl29Stop(t, r, "sess-nl29-a")
			if !strings.Contains(line, "go test (inferred)") {
				t.Errorf("Stop line %q, want it to name the go test gate", line)
			}
			if strings.Contains(line, "verified - ") {
				t.Errorf("Stop line %q, want no verified: a write follows the run", line)
			}
		})
	}
}

// TestNL29_ALineWithNothingPastTheRunKeepsItsVerdict: the lines that read nil
// or Unread in rules version 29 and must stay verified. Where nothing moved,
// an Unread counts for nothing (verify counts one only where the call's files
// moved): a launch and then eval or case, two -c lines that run tests, a -c
// line the shell expands, a here-document with the tests and an echo. Where a
// file moved before the run (a write, then the run), nothing stands past it,
// so the pass counts: a write then a -c line that runs the tests, and a trap,
// a write, then a script. Where the script itself writes coverage.out, a lone
// launch and the launch in an if stay verified too: what a script writes
// itself is a known limit. A linter, a formatter or a plain build in front of
// the tests is no run (its output holds no test result), so the write that
// stands between it and the tests is before the run, and the pass counts.
// Break: read a run with nothing after it as Unread, or an Unread as a write,
// or start the walk at a linter or a build, so a pass over a moved file is
// lost.
func TestNL29_ALineWithNothingPastTheRunKeepsItsVerdict(t *testing.T) {
	for _, r := range []nl29Row{
		{"nothing moved: a launch, then eval", `./run-tests.sh && eval "echo ok"`, ""},
		{"nothing moved: a launch, then case", `./run-tests.sh && case ok in ok) echo ok;; esac`, ""},
		{"nothing moved: two -c lines that run tests", `bash -c 'go test ./a' && bash -c 'go test ./b'`, ""},
		{"nothing moved: a -c line the shell expands", `bash -c "cd $PWD && go test ./..."`, ""},
		{"nothing moved: a here-document with the tests and an echo", "bash <<'E'\ngo test ./...\necho ok\nE\n", ""},
		{"a file moved before the run: a write, then a -c line", `cp b/b.go internal/a.go; bash -c 'go test ./...'`, "internal/b.go"},
		{"a file moved before the run: a trap, a write, then a script",
			`trap "echo bye" EXIT; cp b/b.go internal/a.go; ./run-tests.sh`, "internal/b.go"},
		{"the script writes coverage.out: a lone launch", `./run-tests.sh`, "coverage.out"},
		{"the script writes coverage.out: the launch in an if", `if ./run-tests.sh; then echo ok; fi`, "coverage.out"},
		{"a file moved before the run: a write, then a -c line, joined by and", `cp b/b.go internal/a.go && bash -c 'go test ./...'`, "internal/b.go"},
		{"a linter is no run: a linter, a write, then a -c line", `go vet ./... && cp b/b.go internal/a.go && bash -c 'go test ./...'`, "internal/b.go"},
		{"a build is no run: a build, a write, then a -c line", `go build ./... && cp b/b.go internal/a.go && bash -c 'go test ./...'`, "internal/b.go"},
		{"a formatter is no run: a formatter, then a -c line", `eslint --fix . && bash -c 'go test ./...'`, "internal/b.go"},
		{"a formatter and a linter are no run: both, then a -c line", `gofmt -w . && go vet ./... && bash -c 'go test ./...'`, "internal/b.go"},
		{"a linter is no run: a linter, a write, eval, then a script",
			`go vet ./... && cp b/b.go internal/a.go && eval "echo hi" && ./run-tests.sh`, "internal/b.go"},
	} {
		t.Run(r.name, func(t *testing.T) {
			line := nl29Stop(t, r, "sess-nl29-b")
			if !strings.Contains(line, "go test (inferred)") {
				t.Errorf("Stop line %q, want it to name the go test gate", line)
			}
			if !strings.Contains(line, "verified - ") {
				t.Errorf("Stop line %q, want verified: nothing stands past the run", line)
			}
		})
	}
}
