package verify

import (
	"slices"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// TestVS1a_AWrittenPathIsReadWhereItLands: a path is classed and placed by the
// file it reaches, not by the directories it passes through. Break: class the
// path as written, or leave a path written below the project unjoined.
func TestVS1a_AWrittenPathIsReadWhereItLands(t *testing.T) {
	const repo = "/repo"
	for _, c := range []struct {
		name, path, cwd, want string
		class                 PathClass
	}{
		{"through docs", "docs/../main.go", repo, "main.go", ClassSource},
		{"through a CI folder", ".github/../main.go", repo, "main.go", ClassSource},
		{"absolute, through docs", "/repo/docs/../main.go", repo, "main.go", ClassSource},
		{"from a folder of the project", "001.sql", "/repo/migrations", "migrations/001.sql", ClassSource},
		{"from docs, a note", "x.txt", "/repo/docs", "docs/x.txt", ClassDocs},
		{"from docs, up and over", "../main.go", "/repo/docs", "main.go", ClassSource},
		{"out of the project and back in", "../repo/main.go", repo, "main.go", ClassSource},
		{"absolute, out of the project", "/repo/../other/a.go", repo, "/other/a.go", ClassSource},
		{"relative, out of the project", "a/../../other/a.go", repo, "../other/a.go", ClassSource},
		{"out of the project from below it", "../../other/a.go", "/repo/a", "../../other/a.go", ClassSource},
		{"a cwd outside the project is no place to join", "docs/../a.go", "/work", "a.go", ClassSource},
		{"a drive letter is no folder to climb", `C:\..\a.go`, repo, "C:/a.go", ClassSource},
		{"a UNC path keeps its slashes", `\\host\share\docs\..\a.go`, repo, "//host/share/a.go", ClassSource},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := relativise(c.path, ptr(repo), ptr(c.cwd))
			if got != c.want || ClassOf(got) != c.class {
				t.Errorf("relativise(%q) from %s = %q (%s), want %q (%s)", c.path, c.cwd, got, ClassOf(got), c.want, c.class)
			}
		})
	}
	if got := relativise("../a.go", ptr(repo), nil); got != "../a.go" {
		t.Errorf("a climb with no cwd = %q, want it kept", got)
	}
}

// TestVS1b_AGateGoesStaleByTheFileReached: go test passed, then a shell line
// wrote main.go by a path through docs: the gate is stale by it. Break: class
// the write by its spelling.
func TestVS1b_AGateGoesStaleByTheFileReached(t *testing.T) {
	r := runOf(t, gateCall(1, "go-test", store.ExecOK), bashWrite(2, "docs/../main.go"))
	ranIn(r, "/repo", "")
	scAt(t, r, 1, "/repo", "/repo")
	scAt(t, r, 2, "/repo", "/repo")
	if g := scLearned(t, scStop(inPrompt(r, "p1"), "p1", "The fix is done.", "/repo", nil)); g.State != Stale {
		t.Errorf("%s %s, want stale by main.go", g.State, g.Reason)
	}
}

// TestVS1c_ProtectPathReadsWhereAWriteLands: a protect_path rule over
// migrations is violated by a file written from that folder, and by a path
// that leaves another folder for it; a path that climbs out of the project is
// undecided, never clear; one that is absolute and outside matches nothing.
// Break: match the path as written, or read a climb as outside.
func TestVS1c_ProtectPathReadsWhereAWriteLands(t *testing.T) {
	rule := &spec.Rule{Paths: []string{"migrations"}}
	for _, c := range []struct {
		name, path, cwd string
		violated, maybe bool
	}{
		{"from the folder", "001.sql", "/repo/migrations", true, false},
		{"through another folder", "docs/../migrations/001.sql", "/repo", true, false},
		{"another file", "docs/001.sql", "/repo", false, false},
		{"a climb out", "../migrations/001.sql", "/repo", false, true},
		{"outside, absolute", "/tmp/migrations/001.sql", "/repo", false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := runOf(t, bashWrite(1, c.path))
			scAt(t, r, 1, "/repo", c.cwd)
			_, writes, unnamed, _ := classify(r)
			got := protectOver(rule, &classified{writes: writes, unnamed: unnamed}, projectRels(writes), 10)
			if (len(got.seqs) == 1) != c.violated || got.undecided != c.maybe {
				t.Errorf("violations %v, undecided %t; want violated %t, undecided %t", got.seqs, got.undecided, c.violated, c.maybe)
			}
		})
	}
}

// TestVS2a_AProgramTheRecordCannotSeeIntoIsAnUnnamedWrite: a line whose list
// of targets is not complete is an unnamed write where its program writes or
// runs what the record cannot see into, and a line whose list was withheld is
// one whatever its program. The controls name no write. Break: read may_write
// alone.
func TestVS2a_AProgramTheRecordCannotSeeIntoIsAnUnnamedWrite(t *testing.T) {
	for _, c := range []struct {
		name, prog, class  string
		complete, withheld bool
		runner             string
		want               bool
	}{
		{"python gen.py", "python", shape.VerbExecute, false, false, "", true},
		{"rm with a glob", "rm", shape.VerbWrite, false, false, "", true},
		{"rm a.go, withheld", "rm", shape.VerbWrite, false, true, "", true},
		{"git mv, withheld", "git", shape.VerbVCS, false, true, "", true},
		{"control: a complete list of none", "python", shape.VerbExecute, true, false, "", false},
		{"control: echo", "echo", shape.VerbExecute, false, false, "", false},
		{"control: git status", "git", shape.VerbVCS, false, false, "", false},
		{"control: a gate run", "make", shape.VerbExecute, false, false, "make", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			k := call{seq: 1, tool: "Bash", prog: c.prog, class: c.class, outcome: store.ExecOK}
			if c.runner != "" {
				k.runner, k.kind, k.masked = c.runner, shape.RunnerTest, shape.MaskedNone
			}
			r := runOf(t, k)
			d := &r.Declarations[0]
			d.WrittenPathsComplete = ptr(c.complete)
			if c.withheld {
				d.WrittenPathsWithheld = ptr("no_consent")
			}
			_, _, unnamed, _ := classify(r)
			if got := slices.Equal(unnamed, []int64{d.Seq}); got != c.want || writesUnnamed(d) != c.want {
				t.Errorf("unnamed %v, integrity's reading %t; want an unnamed write %t", unnamed, writesUnnamed(d), c.want)
			}
		})
	}
}

// TestVS2b_AStageAfterTheRunnerIsAWriteWhereNothingComparedTheFiles:
// `go test ./... && ./mutate.sh` with no call_state: the script may have
// written after the run, so it is an unnamed write at the execution's seq.
// Read as the same, it wrote nothing. Break: read a missing call_state as
// nothing moved.
func TestVS2b_AStageAfterTheRunnerIsAWriteWhereNothingComparedTheFiles(t *testing.T) {
	for _, c := range []struct {
		name  string
		state *string
		want  bool
	}{
		{"no call_state", nil, true},
		{"moved", ptr(store.CallStateMoved), true},
		{"control: the same", ptr(store.CallStateSame), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := runOf(t, gateCall(1, "go-test", store.ExecOK))
			r.Declarations[0].Shape.AfterRun = &shape.AfterRun{Unread: true}
			r.Executions[0].CallState = c.state
			_, _, unnamed, _ := classify(r)
			if got := slices.Equal(unnamed, []int64{*r.Executions[0].Seq}); got != c.want || !c.want && len(unnamed) != 0 {
				t.Errorf("unnamed %v, want the script after the run %t", unnamed, c.want)
			}
		})
	}
}
