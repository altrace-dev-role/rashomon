package recap

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"unsafe"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// rooted is g as a gate of the repository at root. verify alone sets a gate's
// root, from the record (GateState.Root), and no record is read here, so the
// field is written where it lies.
func rooted(t *testing.T, g verify.GateState, root string) verify.GateState {
	t.Helper()
	f := reflect.ValueOf(&g).Elem().FieldByName("root")
	if !f.IsValid() || f.Kind() != reflect.String {
		t.Fatal("verify.GateState holds no string field root")
	}
	reflect.NewAt(f.Type(), unsafe.Pointer(f.UnsafeAddr())).Elem().SetString(root)
	if g.Root() != root {
		t.Fatalf("Root() = %q, want %q", g.Root(), root)
	}
	return g
}

// homeAt sets the home directory place reads.
func homeAt(t *testing.T, home string) {
	t.Helper()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
}

// besideView is a red row at start: its own check failed at call 7 after an
// edit, and each of gates stands beside it.
func besideView(start string, gates ...verify.GateState) verify.StopView {
	red := gateAt("go:test", "test", verify.Red, verify.FailedExit, 7, exitCode(1))
	v := viewOf(verify.RowRed, verify.TurnCounts{Writes: 2, PathsWritten: 2, GateRuns: 1, LastWriteSeq: 5, FirstSeq: 1},
		append([]verify.GateState{red}, gates...)...)
	v.Snap.ProjectRoot = start
	return v
}

// notRunIn is n checks an edit of the turn left not run, one in each of n
// repositories under base, each named name(i).
func notRunIn(t *testing.T, n int, name func(i int) string) []verify.GateState {
	t.Helper()
	gates := make([]verify.GateState, n)
	for i := range gates {
		g := gateAt(fmt.Sprintf("pytest:nr%02d", i), "test", verify.Stale, verify.WritesAfterGreen, 2, nil)
		gates[i] = rooted(t, countsWrite(g, 4), name(i))
	}
	return gates
}

// passedIn is n checks that passed, one in each of n repositories.
func passedIn(t *testing.T, n int, name func(i int) string) []verify.GateState {
	t.Helper()
	gates := make([]verify.GateState, n)
	for i := range gates {
		gates[i] = rooted(t, gateAt(fmt.Sprintf("make:ok%02d", i), "build", verify.Green, verify.OK, 6, nil), name(i))
	}
	return gates
}

// TestW7A2b_L3_PlaceReadsARepositorysPathOnce: a line names another repository
// once for each of its gates and each clause that speaks of one, and each
// asked for the home directory and built the path's ladder again. The ladder
// is read once for a root and kept on the set, where every copy and every
// rung reads it; a set whose gates all stand in one repository makes no memo,
// and still names a repository it is asked for.
// Break: build pathForms at every call in place, or key the memo by the rung.
func TestW7A2b_L3_PlaceReadsARepositorysPathOnce(t *testing.T) {
	const start, sibling = "/home/a/work/start", "/home/a/work/sibling"
	homeAt(t, "/home/a")
	v := besideView(start, rooted(t, gateAt("make:ok", "build", verify.Green, verify.OK, 6, nil), sibling))
	set := turnGates(v)
	if set.places == nil {
		t.Fatal("a set with a gate in another repository has no memo")
	}
	if got := set.place(sibling); got != "'~/work/sibling'" {
		t.Fatalf("place = %q, want '~/work/sibling'", got)
	}
	if len(set.places) != 1 || len(set.places[sibling]) != 2 {
		t.Fatalf("the memo holds %v, want the sibling's ladder of two", set.places)
	}
	// The home directory moves: a path read again would lose its "~/".
	homeAt(t, "/elsewhere")
	if got := set.place(sibling); got != "'~/work/sibling'" {
		t.Errorf("the second place = %q: the path was read again", got)
	}
	shorter := set // a copy, as passedBeside and bySet make one
	shorter.step = 1
	if got := shorter.place(sibling); got != "'.../sibling'" {
		t.Errorf("a copy at the next rung = %q, want '.../sibling' of the same ladder", got)
	}
	const third = "/home/a/work/third"
	if got := shorter.place(third); got != "'.../a/work/third'" || len(set.places) != 2 {
		t.Errorf("a root first asked of a copy = %q with %d kept, want its second rung, read and kept for both", got, len(set.places))
	}
	homeAt(t, "/home/a")
	if got := set.place(third); got != "'/home/a/work/third'" {
		t.Errorf("the root a copy read = %q of the set, want the ladder the copy read, with no home in it", got)
	}
	homeAt(t, "/elsewhere")
	if n := testing.AllocsPerRun(20, func() { _ = set.place(sibling) }); n != 0 {
		t.Errorf("a path already read costs %.0f allocations, want 0", n)
	}
	if got := turnGates(v).place(sibling); got != "'/home/a/work/sibling'" {
		t.Errorf("control: a new set = %q, want the path read under the new home", got)
	}
	for _, root := range []string{"", start} {
		if got := set.place(root); got != "" {
			t.Errorf("place(%q) = %q, want none: it is the snapshot's own", root, got)
		}
	}

	// One repository: no map is made, and place still answers.
	alone := turnGates(besideView(start))
	if alone.places != nil {
		t.Errorf("a set whose gates stand in one repository made a memo: %v", alone.places)
	}
	if got := alone.place(sibling); got != "'/home/a/work/sibling'" || alone.places != nil {
		t.Errorf("a set with no memo names %q (memo %v), want the path and no memo", got, alone.places)
	}
	if got := (gateSet{}).place(sibling); got != "" {
		t.Errorf("a set with no root of its own names %q, want none", got)
	}
}

// TestW7A2b_L4_TheChecksNotRunPastTheirBoundAreCounted: the red row named
// every check the turn's edit left not run, however many repositories the
// turn edited. Up to maxBeside each is named whole, as ruling 229 item 3 has
// it; past that a count stands for the rest.
// Break: drop the cap from notRunBeside, or count the checks it names too.
func TestW7A2b_L4_TheChecksNotRunPastTheirBoundAreCounted(t *testing.T) {
	homeAt(t, "/home/a")
	repo := func(i int) string { return fmt.Sprintf("/w/repo-%02d", i) }
	for _, c := range []struct {
		n    int
		want string
	}{
		{maxBeside - 1, ""},
		{maxBeside, ""},
		{maxBeside + 1, "; and 1 more not run since this turn's edits"},
		{maxBeside + 5, "; and 5 more not run since this turn's edits"},
	} {
		v := besideView("/w/start", notRunIn(t, c.n, repo)...)
		row := turnGates(v).notRunBeside(v)
		named := min(c.n, maxBeside)
		if got := strings.Count(row, " not run in '"); got != named {
			t.Errorf("%d checks not run: %d named, want %d: %q", c.n, got, named, row)
		}
		for i := 0; i < named; i++ {
			if want := fmt.Sprintf("pytest not run in '/w/repo-%02d' after the last edit there", i); !strings.Contains(row, want) {
				t.Errorf("%d checks not run: the row lacks %q: %q", c.n, want, row)
			}
		}
		if c.want == "" && strings.Contains(row, " more ") {
			t.Errorf("%d checks not run, at or under the bound, are folded: %q", c.n, row)
		}
		if !strings.HasSuffix(row, c.want) || strings.Count(row, " more ") != min(len(c.want), 1) {
			t.Errorf("%d checks not run: the row does not end %q with one count: %q", c.n, c.want, row)
		}
		// The line holds the clause after the failure, each repository at the
		// rung of its path the line's fit chose.
		line := ValueLine(v, Impact{}, "sess-1", false)
		if !strings.Contains(line, "go exited 1 after the last edit (call 7); pytest not run in '") ||
			strings.Count(line, " not run in '") != named || !strings.Contains(line, c.want+".\n") {
			t.Errorf("%d checks not run: the line does not lead with the failure, name %d and end its row %q: %q", c.n, named, c.want, line)
		}
	}
}

// TestW7A2b_L4_TheGreensOfOtherRepositoriesPastTheirBoundAreCounted: every
// green of another repository was printed whole, each with its repository's
// path. The repositories after the snapshot's are named while their checks
// number at most maxBeside together; from the first that would pass it a
// count stands for its checks and every later repository's, and the start
// repository's own keep their words.
// Break: drop the cap from greenLines, count a repository that fits, or name
// one after a repository that did not.
func TestW7A2b_L4_TheGreensOfOtherRepositoriesPastTheirBoundAreCounted(t *testing.T) {
	homeAt(t, "/home/a")
	repo := func(i int) string { return fmt.Sprintf("/w/repo-%02d", i) }
	own := gateAt("npm:test", "test", verify.Green, verify.OK, 6, nil)
	for _, c := range []struct {
		n    int
		want string
	}{
		{maxBeside, ""},
		{maxBeside + 1, "; and 1 more passed in another repository"},
		{maxBeside + 4, "; and 4 more passed in 4 other repositories"},
	} {
		v := besideView("/w/start", append([]verify.GateState{own}, passedIn(t, c.n, repo)...)...)
		got := turnGates(v).framedWhere(maxGateNames)
		if !strings.HasPrefix(got, "npm passed; make passed in '/w/repo-00'") {
			t.Errorf("%d repositories: the start repository's pass does not lead: %q", c.n, got)
		}
		if named := strings.Count(got, " passed in '"); named != min(c.n, maxBeside) {
			t.Errorf("%d repositories: %d named, want %d: %q", c.n, named, min(c.n, maxBeside), got)
		}
		if !strings.HasSuffix(got, c.want) || strings.Count(got, " more passed in ") != min(len(c.want), 1) {
			t.Errorf("%d repositories: the list does not end %q with one count: %q", c.n, c.want, got)
		}
		// The red row's clause for the passes beside the failure is the same list.
		if beside := turnGates(v).passedBeside(v, maxGateNames); !strings.HasSuffix(beside, c.want) || strings.Count(beside, " passed in '") != min(c.n, maxBeside) {
			t.Errorf("%d repositories: the red row's passes = %q, want %d named and the end %q", c.n, beside, min(c.n, maxBeside), c.want)
		}
	}

	// A repository whose checks would pass the bound is counted whole, and so
	// is every one after it, though it would fit: the count says how many
	// repositories it stands for, and none is named after one that is not.
	var gates []verify.GateState
	for i := 0; i < maxBeside-1; i++ {
		gates = append(gates, rooted(t, gateAt(fmt.Sprintf("tool%02d:run", i), "build", verify.Green, verify.OK, 6, nil), "/w/first"))
	}
	for i := 0; i < 2; i++ {
		gates = append(gates, rooted(t, gateAt(fmt.Sprintf("more%02d:run", i), "build", verify.Green, verify.OK, 6, nil), "/w/second"))
	}
	gates = append(gates, rooted(t, gateAt("last:run", "build", verify.Green, verify.OK, 6, nil), "/w/third"))
	v := besideView("/w/start", gates...)
	got := turnGates(v).framedWhere(maxGateNames)
	if !strings.Contains(got, "tool00, ") || !strings.Contains(got, " passed in '/w/first'") ||
		strings.Contains(got, "/w/second") || strings.Contains(got, "/w/third") ||
		!strings.HasSuffix(got, "; and 3 more passed in 2 other repositories") {
		t.Errorf("the list = %q, want the first repository whole and one count for the two after it", got)
	}
}

// TestW7C3_L1_TheReadFromOutputClausePastItsBoundIsCounted: the clause that
// says which greens were read from their output walked every green of the
// set, the ones of the repositories greenLines had folded into a count too,
// so the red row's passes named each check after all. It names at most
// maxBeside, then "and N more"; at or under the bound it names each, and with
// every green read from its output it stands alone, as before. The greens
// here are named apart (the bound's other tests share one name, which the
// clause says once).
// Break: drop the cap from the set's fromOutput.
func TestW7C3_L1_TheReadFromOutputClausePastItsBoundIsCounted(t *testing.T) {
	homeAt(t, "/home/a")
	const tail = " read from its output; the pipe hid the exit status)"
	// An exit-status green in a repository of its own: with it the clause
	// names the others, and the start repository's failure keeps it there.
	byExit := rooted(t, gateAt("npm:test", "test", verify.Green, verify.OK, 6, nil), "/w/exit")
	read := func(n int) []verify.GateState {
		gates := make([]verify.GateState, n)
		for i := range gates {
			g := fromOutputRun(gateAt(fmt.Sprintf("tool%02d:run", i), "build", verify.Green, verify.OK, 6, nil))
			gates[i] = rooted(t, g, fmt.Sprintf("/w/repo-%02d", i))
		}
		return gates
	}
	for _, c := range []struct {
		n    int
		want string
	}{
		{2, " (tool00 and tool01" + tail},
		{maxBeside, " (tool00, tool01, tool02, tool03, tool04, tool05, tool06 and tool07" + tail},
		{maxBeside + 1, " (tool00, tool01, tool02, tool03, tool04, tool05, tool06, tool07 and 1 more" + tail},
		{maxBeside + 4, " (tool00, tool01, tool02, tool03, tool04, tool05, tool06, tool07 and 4 more" + tail},
	} {
		v := besideView("/w/start", append([]verify.GateState{byExit}, read(c.n)...)...)
		if got := turnGates(v).fromOutput(); got != c.want {
			t.Errorf("%d greens read from output: the clause = %q, want %q", c.n, got, c.want)
		}
		beside := turnGates(v).passedBeside(v, maxGateNames)
		if !strings.HasSuffix(beside, c.want) {
			t.Errorf("%d greens read from output: the red row's passes do not end %q: %q", c.n, c.want, beside)
		}
		if named := strings.Count(beside[len(beside)-len(c.want):], "tool"); named != min(c.n, maxBeside) {
			t.Errorf("%d greens read from output: the clause names %d, want %d: %q", c.n, named, min(c.n, maxBeside), beside)
		}
	}

	// Every green read from its output: no name, whatever their number.
	v := besideView("/w/start", read(maxBeside+4)...)
	if got := turnGates(v).fromOutput(); got != readFromOutput {
		t.Errorf("every green read from its output: the clause = %q, want %q alone", got, readFromOutput)
	}
}

// TestW7A2b_L4_ALineAcrossManyRepositoriesKeepsItsTail: sixty repositories,
// each with a check the turn's edit left not run and a check that passed,
// each under a path as long as the path slot admits. Named whole, the two
// lists alone passed stopMessageChars and the message lost its tail; bounded,
// the line is inside the cap and ends with its pointer.
// Break: raise maxBeside past what the cap holds, or drop either bound.
func TestW7A2b_L4_ALineAcrossManyRepositoriesKeepsItsTail(t *testing.T) {
	homeAt(t, "/home/a")
	const repos = 60
	// One segment, near the longest the path slot admits, so the ladder has
	// no shorter rung to fall to.
	long := strings.Repeat("service-", 15)
	if repos*2*len(long) <= stopMessageChars {
		t.Fatalf("premise: %d names of %d characters fit %d", repos*2, len(long), stopMessageChars)
	}
	stale := notRunIn(t, repos, func(i int) string { return fmt.Sprintf("/%snr%02d", long, i) })
	green := passedIn(t, repos, func(i int) string { return fmt.Sprintf("/%sok%02d", long, i) })
	v := besideView("/w/start", append(stale, green...)...)
	line := ValueLine(v, Impact{}, "sess-1", false)
	if !strings.Contains(line, "pytest not run in '/"+long+"nr00' after the last edit there") {
		t.Fatalf("premise: the line does not name a repository by its long path: %q", line)
	}
	if n := columns(PreviousTurn(line)); n > stopMessageChars {
		t.Errorf("the line is %d characters, over %d", n, stopMessageChars)
	}
	if !strings.HasSuffix(line, indent+"→ rashomon report --session sess-1") {
		t.Errorf("the line does not end with its pointer: %q", line[max(0, len(line)-200):])
	}
	for _, want := range []string{
		fmt.Sprintf("; and %d more not run since this turn's edits", repos-maxBeside),
		fmt.Sprintf("; and %d more passed in %d other repositories", repos-maxBeside, repos-maxBeside),
	} {
		if !strings.Contains(line, want) {
			t.Errorf("the line lacks %q", want)
		}
	}
	if got := strings.Count(line, " not run in '"); got != maxBeside {
		t.Errorf("%d checks not run are named, want %d", got, maxBeside)
	}
}
