package platform

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// allocated is the bytes f allocates, freed since or not.
func allocated(f func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	f()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// TestW11_H2_ALogNothingVouchesForIsNotRead (Wave XI H2): a commit can write
// .pgraph/pgraph.log, and with no walk file beside it Read took whatever facts
// it held. Such a log is unreadable and no record of it is read. No log is
// still no log, and a walk file that names no pair is unreadable whether or not
// a log is there. The control is the same tree with its walk file. Break: read
// a missing walk file as one that vouches, or a bad one as a missing one.
func TestW11_H2_ALogNothingVouchesForIsNotRead(t *testing.T) {
	for _, c := range []struct {
		name string
		log  bool
		walk string // "" for no walk file, "good" for the pair's own
		want verify.LogState
	}{
		{"the pair's walk file", true, "good", verify.LogRead},
		{"a log and no walk file", true, "", verify.LogUnreadable},
		{"no log and no walk file", false, "", verify.LogNone},
		{"a refused sync and no log", false, walkHeader + "\nwalk\t" + sumOf("walk") + "\nrefused\n", verify.LogUnreadable},
		{"a walk file cut short and no log", false, walkHeader + "\n", verify.LogUnreadable},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, lp := synced(t)
			walk := filepath.Join(root, stateDir, walkFile)
			if c.walk != "good" {
				if err := os.Remove(walk); err != nil {
					t.Fatal(err)
				}
			}
			if c.walk != "good" && c.walk != "" {
				put(t, walk, []byte(c.walk))
			}
			if !c.log {
				if err := os.Remove(lp); err != nil {
					t.Fatal(err)
				}
			}
			records := 0
			recordHook = func() { records++ }
			t.Cleanup(func() { recordHook = nil })
			r := Read(RunView{Root: root, WrittenPaths: []string{"a/a.go"}, LogPath: lp})
			families := 1
			if c.want == verify.LogUnreadable {
				families = 0
			}
			if r.Log != c.want || len(r.Families) != families || (records > 0) != (c.want == verify.LogRead) {
				t.Errorf("Read = %+v after %d records, want the log %s and %d families", r, records, c.want, families)
			}
		})
	}
}

// quotedIn is the strings in double quotes of the source file at p from the
// line that starts with from to the first "return true" after it, sorted.
func quotedIn(t *testing.T, p, from string) []string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := strings.Cut(string(b), "\n"+from)
	body, _, end := strings.Cut(rest, "return true")
	if !ok || !end {
		t.Fatalf("%s has no function that starts %q and returns true", p, from)
	}
	var out []string
	for i, s := range strings.Split(body, `"`) {
		if i%2 == 1 {
			out = append(out, s)
		}
	}
	slices.Sort(out)
	return out
}

// TestW11_M7_BothListsOfReflectsCallsAgree (Wave XI M7): the functions of
// reflect past which a call cannot be followed are spelled once in pgraph and
// once here, since neither module imports the other, and each list lacked the
// iterator methods. The two hold the same ids, the four among them. Break: add
// or drop an id in one of the two.
func TestW11_M7_BothListsOfReflectsCallsAgree(t *testing.T) {
	theirs := quotedIn(t, filepath.Join("..", "..", "pgraph", "boundary.go"), "func IsReflectCallTarget(")
	ours := quotedIn(t, "boundary.go", "func isReflectTargetBytes(")
	if !slices.Equal(ours, theirs) {
		t.Errorf("the lists differ:\nhere   %q\npgraph %q", ours, theirs)
	}
	for _, id := range []string{"method:reflect.Value.Seq", "method:reflect.Value.Seq2", "method:reflect.Value.Methods", "method:reflect.Type.Methods"} {
		if !slices.Contains(ours, id) || !IsReflectCallTarget(id) {
			t.Errorf("%s is no boundary", id)
		}
	}
}

// configLog is n records, each a declaration under a build configuration of
// its own.
func configLog(n int) []byte {
	var b bytes.Buffer
	b.WriteString(LogHeader + "\n")
	for i := range n {
		fmt.Fprintf(&b, "+\tpkg:%s\tdeclares\tfunc:%s.F\t%s\t%st%d\tc1\tgotypes@v2\n", pkgA, pkgA, tierProven, cfg, i)
	}
	return b.Bytes()
}

// TestW11_M9_ALogNamesABoundedNumberOfConfigs (Wave XI M9): every build
// configuration a log named was kept, and matched against each written file, so
// a log with one on each line cost its own size in memory and more in time. A
// log at the cap is read, one past it is unreadable, and one far past it is
// refused at the cap, having cost what the cap costs. Break: drop the cap, or
// note it and decode on.
func TestW11_M9_ALogNamesABoundedNumberOfConfigs(t *testing.T) {
	for n, want := range map[int]verify.LogState{maxConfigs: verify.LogRead, maxConfigs + 1: verify.LogUnreadable} {
		root, lp := synced(t)
		put(t, lp, configLog(n))
		vouchFor(t, root, lp)
		if r := Read(RunView{Root: root, WrittenPaths: []string{"a/a.go"}, LogPath: lp}); r.Log != want || want == verify.LogRead && len(r.TrackedConfigs) != n {
			t.Errorf("%d configurations: the log %s with %d tracked, want %s", n, r.Log, len(r.TrackedConfigs), want)
		}
	}
	text := configLog(100_000)
	none := func(_, _ []byte) bool { return false }
	var err error
	got := allocated(func() { _, err = decode(context.Background(), bytes.NewReader(text), nil, none, &configCounts{}) })
	if !errors.Is(err, errConfigs) || got > 1<<20 {
		t.Errorf("100,000 configurations: %v after %d bytes, want errConfigs within 1 MiB", err, got)
	}
}

// TestW11_M9_ReflectCallersAreSortedOnce (Wave XI M9): each package a read
// looks at had every symbol with a call into reflect sorted again, so 64
// packages cost 64 sorts of a list as long as the log. The packages of one read
// share one, and a call noted after a look is in the next. Break: sort at each
// look, or keep the list past a new record.
func TestW11_M9_ReflectCallersAreSortedOnce(t *testing.T) {
	const subjects = 20_000
	c := &configCounts{}
	note := func(pkg string) {
		c.noteBoundary([]byte("func:"+pkg+".F"), []byte(predCalls), []byte(reflectCall), []byte(tierProven), true)
	}
	for i := range subjects {
		note(fmt.Sprintf("example.com/m/p%05d", i))
	}
	got := allocated(func() {
		for i := range MaxFamilies {
			pkg := fmt.Sprintf("example.com/m/p%05d", i*300)
			if own := c.within(pkg).reflectSubjects(); !slices.Equal(own, []string{"func:" + pkg + ".F"}) {
				t.Errorf("%s: %q, want its own one", pkg, own)
			}
		}
	})
	if got > 8<<20 { // one list is under 4 MiB, grown; 64 of them over 64
		t.Errorf("%d looks at %d callers of reflect allocated %d bytes, want one sort's", MaxFamilies, subjects, got)
	}
	note("example.com/m/late")
	if !c.within("example.com/m/late").hasReflect() {
		t.Error("a call noted after a look is not in the next one")
	}
}

// TestW11_M10_ANameInEveryPackageIsNotCollected (Wave XI M10): a name's ids
// were all collected, each looked for among those before it, though a name in
// more than maxDecls packages is given for none. One past the cap is kept, and
// the name is still given for none. Break: drop the stop.
func TestW11_M10_ANameInEveryPackageIsNotCollected(t *testing.T) {
	live := map[fact]struct{}{}
	for i := range 5000 {
		pkg := fmt.Sprintf("example.com/m/c%d", i)
		live[fact{subject: "pkg:" + pkg, predicate: predDeclares, object: "func:" + pkg + ".main", tier: tierProven, config: cfg}] = struct{}{}
	}
	decls, declared, _, _, err := stated(context.Background(), live, []string{"main"})
	if err != nil || len(decls["main"]) != maxDecls+1 || len(declared) != len(live) {
		t.Errorf("main in %d packages: %d ids, %d declared, %v; want %d ids and all declared", len(live), len(decls["main"]), len(declared), err, maxDecls+1)
	}
}

// TestW11_M10_TheFactsAreSortedUnderTheDeadline (Wave XI M10): the passes over
// the live facts after the decode looked at no deadline, so a prompt's or an
// edit's read ran on past its own. Each returns the context's error and nothing
// else once it is done, and its answer before then. Break: drop the look from
// either loop.
func TestW11_M10_TheFactsAreSortedUnderTheDeadline(t *testing.T) {
	live := map[fact]struct{}{}
	for i := range checkEvery {
		live[fact{subject: fmt.Sprintf("func:%s.G%d", pkgB, i), predicate: predCalls, object: "func:" + pkgA + ".F", tier: tierProven, config: cfg}] = struct{}{}
	}
	dg := &digests{byPkg: map[string][]string{pkgA: {"a/a.go"}, pkgB: {"b/b.go"}}}
	for left, done := range map[int]bool{0: true, 1: false} {
		ctx := &lasting{context.Background(), left}
		decls, _, proven, _, err := stated(ctx, live, nil)
		if errors.Is(err, context.DeadlineExceeded) != done || (decls == nil) != done || (len(proven.callers) == 0) != done {
			t.Errorf("stated, done %v: %d callees, %v", done, len(proven.callers), err)
		}
		ctx = &lasting{context.Background(), left}
		pkgs, err := callingPackages(ctx, dg, live, pkgA)
		if errors.Is(err, context.DeadlineExceeded) != done || slices.Equal(pkgs, []string{pkgB}) == done {
			t.Errorf("callingPackages, done %v: %q, %v", done, pkgs, err)
		}
	}
}

// TestW11_L1_ALinksFileHoldsABoundedCountOfLinks (Wave XI L1): the bytes alone
// bounded the links, and one of one-letter fields decodes to ten times its
// line. A file at the cap is read and one past it refused whole. Break: drop
// the cap.
func TestW11_L1_ALinksFileHoldsABoundedCountOfLinks(t *testing.T) {
	root := t.TempDir()
	var b bytes.Buffer
	b.WriteString(LinksHeader + "\n")
	for i := range maxLinks {
		fmt.Fprintf(&b, "a\tb\tf%06d\tt\n", i)
	}
	put(t, LinksPath(root), b.Bytes())
	if links, err := ReadLinks(root); err != nil || len(links) != maxLinks {
		t.Errorf("at the cap: %d links, %v; want %d", len(links), err, maxLinks)
	}
	b.WriteString("a\tb\tg\tt\n")
	put(t, LinksPath(root), b.Bytes())
	if links, err := ReadLinks(root); err == nil || links != nil {
		t.Errorf("one past the cap: %d links, %v; want it refused", len(links), err)
	}
}
