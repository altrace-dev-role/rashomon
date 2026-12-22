package shape

import (
	"reflect"
	"testing"
)

// TestNL1_AnAfterRunOfNilMeansNothingStandsPastTheRun (rules version 29): on a
// line the masked parser refuses, after_run is nil only where nothing stands
// past the run. The reading starts at the first stage that launches or that a
// runner list names (runStage), as far as the line is read; where the stages
// past it are not all read (quietTail), or the text a shell runs is not
// (innerAfterRun: an expanded -c line, a -c line that is refused or hides two
// runners, a shell on its standard input), it says Unread, with no count; where
// the tail is quiet it counts exactly. verify reads nil as nothing past the
// run, so every line below that read nil let a pass stand over a file the same
// call changed after it (forms a to g of the replay on 1.2.1, each a false
// pass there). The rows after them keep nil where it is true: a line with no
// launch, and a run that only a closing word follows. Break: put any place
// back to nil (the refused tail, the first run before the first launch, the
// -c line not taken as written, two runners hidden, a shell on its input), or
// stop at the first launch and not at the first run.
func TestNL1_AnAfterRunOfNilMeansNothingStandsPastTheRun(t *testing.T) {
	unread := &AfterRun{Unread: true}
	for _, c := range []struct {
		name, line string
		after      *AfterRun
	}{
		{"a: a launch, then a shell's -c line", `./run-tests.sh && bash -c 'cp b/b.go a/a.go'`, unread},
		{"a: a launch, then eval", `./run-tests.sh && eval "cp b/b.go a/a.go"`, unread},
		{"a: a launch, then trap", `./run-tests.sh && trap "cp b/b.go a/a.go" EXIT`, unread},
		{"a: a launch, then xargs sh -c", `./run-tests.sh; echo a/a.go | xargs -n1 sh -c 'cp b/b.go "$0"'`, unread},
		{"a: a shell on a file with -c after it", `bash run-tests.sh -c conf && cp b/b.go a/a.go`, &AfterRun{Paths: 1}},
		{"a: a loop's run, then a launch", `for p in a b; do go test ./$p; done; ./run-tests.sh; cp b/b.go a/a.go`, unread},
		{"b: a -c line the shell expands", `bash -c "cd $PWD && go test ./... && cp b/b.go a/a.go"`, unread},
		{"c: a -c line, then another", `bash -c 'go test ./...' && bash -c 'cp b/b.go a/a.go'`, unread},
		{"d: two runners hide their status in the -c line",
			`bash -c 'go test ./a | tail -1; go test ./b | tail -1; cp b/b.go a/a.go'`, unread},
		{"e: a -c line the parser refuses", `bash -c './run-tests.sh && eval "cp b/b.go a/a.go"'`, unread},
		{"f: a shell on a here-document", "bash <<'E'\ngo test ./...\ncp b/b.go a/a.go\nE\n", unread},
		{"f: a shell on a pipe", "printf 'go test ./...\\ncp b/b.go a/a.go\\n' | bash", unread},
		{"f: a shell on a here-document, on a refused line", "eval \"echo hi\"; bash <<'E'\ngo test ./...\nE\n", unread},
		{"g: a run before the first launch", `trap "echo bye" EXIT; go test ./...; cp b/b.go a/a.go; ./deploy.sh`, unread},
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
