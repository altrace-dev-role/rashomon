package shape

import (
	"reflect"
	"testing"
)

// TestNL1_AnAfterRunOfNilMeansNothingStandsPastTheRun (rules version 29): on a
// line the masked parser refuses, after_run is nil only where nothing stands
// past the run. The reading starts at the first stage that launches or that is
// a test row or a launcher row (runStage), as far as the line is read; where
// the stages past it are not all read (quietTail), it says Unread and counts
// the targets those stages name as well, so that a count is there where
// call_state is null; where the text a shell runs is not read (innerAfterRun:
// an expanded -c line, a shell on its standard input), that part is Unread with
// no count of its own, as no word of the line names what it writes; where the
// tail is quiet it counts exactly. A -c line that is refused or that hides two
// runners is read as a line of its own, one level down, and counts the same
// way. verify reads nil as nothing past the run, so every line below that read
// nil let a pass stand over a file the same call changed after it (forms a to g
// of the replay on 1.2.1, each a false pass there). The rows after them keep
// nil where it is true: a line with no launch, and a run that only a closing
// word follows. Break: put any place back to nil (the refused tail, the first
// run before the first launch, the -c line not taken as written, two runners
// hidden, a shell on its input), leave a tail that is not quiet with no count,
// or stop at the first launch and not at the first run.
func TestNL1_AnAfterRunOfNilMeansNothingStandsPastTheRun(t *testing.T) {
	// A tail that is not quiet is Unread and counted as well: the count is what
	// places the edit where call_state is null (a walk missing, a folder
	// skipped), as verify reads an Unread only beside "moved". eval and trap
	// name no target, so they stay Unread with no count; an expanded -c line
	// and a shell on its input are the same, a named limit where call_state
	// is null. xargs is no limit: it is a word that may write (inlineWriters),
	// so its stage is Unnamed as well, which verify counts with no call_state.
	unread := &AfterRun{Unread: true}
	counted := &AfterRun{Paths: 1, Unread: true}
	for _, c := range []struct {
		name, line string
		after      *AfterRun
	}{
		{"a: a launch, then a shell's -c line", `./run-tests.sh && bash -c 'cp b/b.go a/a.go'`, counted},
		{"a: a launch, then eval", `./run-tests.sh && eval "cp b/b.go a/a.go"`, unread},
		{"a: a launch, then trap", `./run-tests.sh && trap "cp b/b.go a/a.go" EXIT`, unread},
		{"a: a launch, then xargs sh -c", `./run-tests.sh; echo a/a.go | xargs -n1 sh -c 'cp b/b.go "$0"'`,
			&AfterRun{Unnamed: true, Unread: true}},
		{"a: a shell on a file with -c after it", `bash run-tests.sh -c conf && cp b/b.go a/a.go`, &AfterRun{Paths: 1}},
		{"a: a loop's run, then a launch", `for p in a b; do go test ./$p; done; ./run-tests.sh; cp b/b.go a/a.go`, counted},
		{"b: a -c line the shell expands", `bash -c "cd $PWD && go test ./... && cp b/b.go a/a.go"`, unread},
		{"c: a -c line, then another", `bash -c 'go test ./...' && bash -c 'cp b/b.go a/a.go'`, counted},
		{"d: two runners hide their status in the -c line",
			`bash -c 'go test ./a | tail -1; go test ./b | tail -1; cp b/b.go a/a.go'`, counted},
		{"e: a -c line the parser refuses", `bash -c './run-tests.sh && eval "cp b/b.go a/a.go"'`, unread},
		{"f: a shell on a here-document", "bash <<'E'\ngo test ./...\ncp b/b.go a/a.go\nE\n", unread},
		{"f: a shell on a pipe", "printf 'go test ./...\\ncp b/b.go a/a.go\\n' | bash", unread},
		{"f: a shell on a here-document, on a refused line", "eval \"echo hi\"; bash <<'E'\ngo test ./...\nE\n", unread},
		{"g: a run before the first launch", `trap "echo bye" EXIT; go test ./...; cp b/b.go a/a.go; ./deploy.sh`, counted},
		{"c: a -c line that runs something past its run, then another",
			`bash -c './run-tests.sh && cp b/b.go a/a.go' && bash -c 'cp x.txt y.txt'`, &AfterRun{Paths: 2, Unread: true}},
		{"a run, then a stage that reads quietly: the exact count", `trap "echo bye" EXIT; go test ./...; cp b/b.go a/a.go`,
			&AfterRun{Paths: 1}},
		{"nothing stands past the run but a closing word", `for p in a b; do go test ./$p; done`, nil},
		{"no stage launches or is a runner's", `trap "echo bye" EXIT; cp b/b.go a/a.go`, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := spReadOf(t, c.line).after; !reflect.DeepEqual(got, c.after) {
				t.Errorf("after_run of %q = %+v, want %+v", c.line, got, c.after)
			}
		})
	}
}

// TestNL2_TheFirstRunIsATestRowOrALauncherRow (rules version 29): the reading
// of a refused line starts at the first stage that launches or that is a run a
// row may have read the result of: a row of the test list, or a launcher row
// (launcherRows: make, npm run, mvn, gradle and the like), which runs the tests
// as well as other work. A linter, a formatter and a plain build are no run,
// as their output holds no test result: a line with one in front of the tests
// is read from the tests, so a write between them is before the run and
// nothing stands past it (nil), where a reading that began at the linter would
// put the tests and what follows them past the run and lose a pass that is
// true. A launcher is the run: `make all` in front of a -c line or eval that
// writes starts the reading, and the launch after it is counted, as no script
// a launch starts is read (each a false pass on 1.2.1). Break: start the
// reading at any runner list, at a build row that is no launcher, or at a
// launcher row no more.
func TestNL2_TheFirstRunIsATestRowOrALauncherRow(t *testing.T) {
	for _, c := range []struct {
		name, line string
		after      *AfterRun
	}{
		{"a linter, a write, then a -c line that runs the tests",
			`go vet ./... && cp b/b.go a/a.go && bash -c 'go test ./...'`, nil},
		{"a build, a write, then a -c line that runs the tests",
			`go build ./... && cp b/b.go a/a.go && bash -c 'go test ./...'`, nil},
		{"a formatter, then a -c line that runs the tests", `eslint --fix . && bash -c 'go test ./...'`, nil},
		{"a formatter and a linter, then a -c line that runs the tests",
			`gofmt -w . && go vet ./... && bash -c 'go test ./...'`, nil},
		{"a linter, a write, eval, then a script",
			`go vet ./... && cp b/b.go a/a.go && eval "echo hi" && ./run-tests.sh`, nil},
		{"a linter, a script, then a -c line that writes",
			`go vet ./... && ./run-tests.sh && bash -c 'cp b/b.go a/a.go'`, &AfterRun{Paths: 1, Unread: true}},
		{"a launcher, a -c line that writes, then a script",
			`make all && bash -c 'cp b/b.go a/a.go' && ./deploy.sh`, &AfterRun{Paths: 1, Unread: true}},
		{"a launcher, eval, then a script", `make all; eval "cp b/b.go a/a.go"; ./deploy.sh`, &AfterRun{Unread: true}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := spReadOf(t, c.line).after; !reflect.DeepEqual(got, c.after) {
				t.Errorf("after_run of %q = %+v, want %+v", c.line, got, c.after)
			}
		})
	}
}
