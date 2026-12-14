package platform

// PL7, patch one of the wiring card: the fan-in figure a Symbol carries. It
// is the figure Figures states for the same name, read from the records the
// Symbols read already keeps (keepNamed keeps a record by its object, and
// every record a fan-in needs has the named symbol as its object). The rows
// hold it by literal values worked out by hand from the fixtures' own rows
// (the dispatch log of figures_test.go and symLog), never by the two readers
// being equal, which takes its truth from the rule they share. One row, last
// but one, compares the two readers name by name beside the literals, and
// lists the names Symbols withholds.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/figure"
)

// symbolFor is the one Symbol of an answer for name, and stops the test where
// the answer holds none or several.
func symbolFor(t *testing.T, got []Symbol, name string) Symbol {
	t.Helper()
	var found []Symbol
	for _, entry := range got {
		if entry.Name == name {
			found = append(found, entry)
		}
	}
	if len(found) != 1 {
		t.Fatalf("Symbols gave %d entries for %s, want 1: %+v", len(found), name, got)
	}
	return found[0]
}

// fanRecord is the log line that adds one fact, as symLog spells it under
// the linux config.
func fanRecord(subject, predicate, object, tier string) string {
	return "+\t" + subject + "\t" + predicate + "\t" + object + "\t" + tier + "\t" + cfg + "\tc1\tgotypes@v2\n"
}

// symWith is symSynced's module with extra records after symLog's, and a
// walk file that vouches for the longer log.
func symWith(t *testing.T, extra string) string {
	t.Helper()
	root := symSynced(t, false)
	log := symLog() + extra
	put(t, LogPath(root), []byte(log))
	putWalk(t, root, sumOf(log), sumOf(symDigests()))
	return root
}

// manySynced is a module of a declaring package d, an ordinary package q and
// callers packages p000, p001 and on, each with one file. d declares Target
// and q declares Ordinary, and the one function C of each caller's package
// may call Target. A read of Target and Ordinary hashes one file for d, one
// for q and one for each caller's package, all under the one maxHashed count.
func manySynced(t *testing.T, callers int) string {
	t.Helper()
	const module = "example.test/many"
	root := t.TempDir()
	put(t, filepath.Join(root, "go.mod"), []byte("module "+module+"\n\ngo 1.25\n"))
	pkgs := []string{"d", "q"}
	for i := 0; i < callers; i++ {
		pkgs = append(pkgs, fmt.Sprintf("p%03d", i))
	}
	log := LogHeader + "\n" +
		fanRecord("pkg:"+module+"/d", "declares", "func:"+module+"/d.Target", tierProven) +
		fanRecord("pkg:"+module+"/q", "declares", "func:"+module+"/q.Ordinary", tierProven)
	sidecar := DigestsHeader + "\n"
	for _, p := range pkgs {
		src := "package " + p + "\n"
		put(t, filepath.Join(root, p, p+".go"), []byte(src))
		sidecar += module + "/" + p + "\t" + p + "/" + p + ".go\t" + sumOf(src) + "\n"
	}
	for _, p := range pkgs[2:] {
		log += fanRecord("func:"+module+"/"+p+".C", "may-call", "func:"+module+"/d.Target", tierAlgorithmic)
	}
	put(t, LogPath(root), []byte(log))
	put(t, digestsPath(root), []byte(sidecar))
	putWalk(t, root, sumOf(log), sumOf(sidecar))
	return root
}

// TestPL7_SymbolsCarriesTheFanInOfTheDispatchLog: a symbol's fan-in is the
// two integers Figures states for the same name on the dispatch log.
// Circle.Area has no PROVEN caller and five possible ones: Total, Closure,
// UseHolder and Vol, which call the interface's method and may call this one,
// and the initialiser of package app, a "pkg:" subject. Total has one PROVEN
// caller and no other. Rect.seal has none.
// Callers and CallerPackages are what they were before the figure: the
// distinct PROVEN calls subjects and their packages. Break: leave the
// possible callers out of the inclusive count, count a may-call subject as
// PROVEN (it moves Callers too), or leave the figure unset, and this fails.
func TestPL7_SymbolsCarriesTheFanInOfTheDispatchLog(t *testing.T) {
	root := dispatchSynced(t, dispatchRows)
	for _, tc := range []struct {
		name     string
		callers  int
		packages int
		want     figure.Figure
	}{
		{"Circle.Area", 0, 0, readFigure(0, 5)},
		{"Total", 1, 1, readFigure(1, 1)},
		{"Rect.seal", 0, 0, readFigure(0, 0)},
	} {
		got := symbolFor(t, Symbols(context.Background(), root, []string{tc.name}), tc.name)
		if got.Callers != tc.callers || got.CallerPackages != tc.packages {
			t.Errorf("%s: %d callers in %d packages, want %d in %d", tc.name, got.Callers, got.CallerPackages, tc.callers, tc.packages)
		}
		wantFigure(t, tc.name+": fan-in", got.FanIn, tc.want)
	}
}

// TestPL7_SymbolsCountsACallerOfBothKindsOnce: the tier is the axis. Dup has
// one PROVEN caller, Both, and three inclusive ones: Both, which calls it and
// may call it and counts once, Only, which may call it, and Weak, which calls
// it with an ALGORITHMIC fact. Guess, Hunch and Doubt state it with the
// model-proposed tier and are in neither count. Break: add the two counts in
// place of taking their union (4), leave an ALGORITHMIC calls fact out (2),
// count a model-proposed fact (4 for Guess, 5 for Hunch and Doubt, 6 for all
// three), and this fails.
func TestPL7_SymbolsCountsACallerOfBothKindsOnce(t *testing.T) {
	root := dispatchSynced(t, bothRows)
	got := symbolFor(t, Symbols(context.Background(), root, []string{"Dup"}), "Dup")
	if got.Callers != 1 || got.CallerPackages != 1 {
		t.Errorf("Dup: %d callers in %d packages, want 1 in 1", got.Callers, got.CallerPackages)
	}
	wantFigure(t, "Dup: fan-in", got.FanIn, readFigure(1, 3))
}

// TestPL7_SymbolsFanInOnTheSymbolLog: on symLog, F is called with PROVEN
// facts by T.M, by G and by H (H under two configs, once), by K with an
// ALGORITHMIC calls fact, and by Old, a PROVEN call that is retracted and in
// neither count: three and four. T.M is called by no one and G may call it,
// with a PROVEN tier on a may-call fact, which is a possible caller: none and
// one. Marshal is called by G: one and one. Break: count a retracted fact,
// or let the PROVEN tier of a may-call fact make it a caller, and this fails.
func TestPL7_SymbolsFanInOnTheSymbolLog(t *testing.T) {
	root := symSynced(t, true)
	got := Symbols(context.Background(), root, []string{"F", "T.M", "Marshal"})
	for _, tc := range []struct {
		name string
		want figure.Figure
	}{
		{"F", readFigure(3, 4)},
		{"T.M", readFigure(0, 1)},
		{"Marshal", readFigure(1, 1)},
	} {
		wantFigure(t, tc.name+": fan-in", symbolFor(t, got, tc.name).FanIn, tc.want)
	}
}

// TestPL7_SymbolsFanInIsUnknownNeverZeroWhereAPossibleCallersPackageIsEdited:
// the callers of Circle.Area are all possible ones, in app. After app is
// edited the symbol is still given, since it has no PROVEN caller, and its
// figure is the zero figure, unknown, not a count of 0. Rect.seal rests on
// extra alone and is still known. Total's own PROVEN caller is in app, so
// Total is withheld, as before the figure. This row passes before the figure
// is filled, as the zero figure is what it wants: it holds the unknown, not
// the count. Break: check the declaring package alone, or return the count
// with the known flags set, and this fails.
func TestPL7_SymbolsFanInIsUnknownNeverZeroWhereAPossibleCallersPackageIsEdited(t *testing.T) {
	root := dispatchSynced(t, dispatchRows)
	put(t, filepath.Join(root, "app", "app.go"), []byte("package app\n\nfunc Total() {}\n"))
	ctx := context.Background()
	area := symbolFor(t, Symbols(ctx, root, []string{"Circle.Area"}), "Circle.Area")
	wantFigure(t, "Circle.Area: fan-in after an edit to app", area.FanIn, figure.Figure{})
	seal := symbolFor(t, Symbols(ctx, root, []string{"Rect.seal"}), "Rect.seal")
	wantFigure(t, "Rect.seal: fan-in after an edit to app", seal.FanIn, readFigure(0, 0))
	if got := Symbols(ctx, root, []string{"Total"}); len(got) != 0 {
		t.Errorf("Total, whose PROVEN caller is in the edited app: %+v, want none", got)
	}
}

// TestPL7_APackageInitialiserIsAKnownCallerInBothCounts: the rule of the
// package initialiser's card. A "pkg:" subject of a package the digests list,
// and fresh, is a caller in that package: in both counts where the fact is a
// PROVEN call, in the inclusive one where it is a possible call. One of a
// package they do not list withholds the symbol where the fact is a PROVEN
// call, and where it is a possible one leaves the symbol given with the zero
// figure, since the answer rests on a package they do not vouch for. G has no
// caller in symLog. The two unlisted rows pass before the figure is filled:
// they hold the withheld and the unknown. Break: take a caller's package with
// packageIn, which has no "pkg" kind, or skip "pkg:" subjects, and the listed
// rows fail.
func TestPL7_APackageInitialiserIsAKnownCallerInBothCounts(t *testing.T) {
	const b, c, gone = "example.com/m/b", "example.com/m/c", "example.com/m/gone"
	for _, tc := range []struct {
		label string
		extra string
		given bool
		text  string
		want  figure.Figure
	}{
		{"a listed package's initialiser calls G", fanRecord("pkg:"+c, "calls", "func:"+b+".G", tierProven),
			true, "G in b: 1 callers in 1 packages", readFigure(1, 1)},
		{"a listed package's initialiser may call G", fanRecord("pkg:"+c, "may-call", "func:"+b+".G", tierAlgorithmic),
			true, "G in b: 0 callers in 0 packages", readFigure(0, 1)},
		{"an unlisted package's initialiser calls G", fanRecord("pkg:"+gone, "calls", "func:"+b+".G", tierProven),
			false, "", figure.Figure{}},
		{"an unlisted package's initialiser may call G", fanRecord("pkg:"+gone, "may-call", "func:"+b+".G", tierAlgorithmic),
			true, "G in b: 0 callers in 0 packages", figure.Figure{}},
	} {
		t.Run(tc.label, func(t *testing.T) {
			got := Symbols(context.Background(), symWith(t, tc.extra), []string{"G"})
			if !tc.given {
				if len(got) != 0 {
					t.Errorf("G is given: %+v, want none", got)
				}
				return
			}
			if want := []string{tc.text}; !slices.Equal(symbolsText(got), want) {
				t.Fatalf("G: %q, want %q", symbolsText(got), want)
			}
			wantFigure(t, "G: fan-in", got[0].FanIn, tc.want)
		})
	}
}

// TestPL7_TheFigureSharesTheReadsOneHashCount: the figure is read with the
// same freshness as the symbols, so the whole read hashes at most maxHashed
// files, and a figure may turn itself unknown but never make a symbol absent.
// Target has no PROVEN caller and callers possible ones, each in a package of
// one file; Ordinary has none. The read hashes d and q, which decides both
// symbols, and then one file for each of Target's caller packages: with
// maxHashed less 2 of them the count is reached by the last, and the figure is
// known; with one more the last is past it and the figure is the zero
// figure, while Ordinary is still given and its figure, which rests on q
// alone, still known. Break: read the figure before the second name's symbol
// is decided, and the second row withholds Ordinary; read it with a freshness
// of its own, and the second row's count restarts and reads known; count a
// package more than once, and the first row reads unknown.
func TestPL7_TheFigureSharesTheReadsOneHashCount(t *testing.T) {
	for _, tc := range []struct {
		label   string
		callers int
		want    figure.Figure
	}{
		{"the count reached by the last caller's package", maxHashed - 2, readFigure(0, maxHashed-2)},
		{"one package past the count", maxHashed - 1, figure.Figure{}},
	} {
		t.Run(tc.label, func(t *testing.T) {
			got := Symbols(context.Background(), manySynced(t, tc.callers), []string{"Target", "Ordinary"})
			target := symbolFor(t, got, "Target")
			ordinary := symbolFor(t, got, "Ordinary")
			if target.Callers != 0 || ordinary.Callers != 0 {
				t.Errorf("Target has %d PROVEN callers and Ordinary %d, want none", target.Callers, ordinary.Callers)
			}
			wantFigure(t, "Target: fan-in", target.FanIn, tc.want)
			wantFigure(t, "Ordinary: fan-in", ordinary.FanIn, readFigure(0, 0))
		})
	}
}

// TestPL7_SymbolsAndFiguresStateTheSameFanIn: beside the literal rows, the
// two readers compared name by name on four logs. Where both give a name the
// figures are equal; where Figures gives a name that Symbols withholds, the
// name is listed and the list is held by value. Withholding is Symbols' rule
// alone: on symLog with c edited, F has a PROVEN caller in c, so Symbols
// withholds it while Figures gives it with the zero figure. Break: take the
// possible callers from another rule in either reader, and the first three
// rows fail.
func TestPL7_SymbolsAndFiguresStateTheSameFanIn(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		label    string
		root     func(t *testing.T) string
		names    []string
		withheld []string
	}{
		{"the dispatch log", func(t *testing.T) string { return dispatchSynced(t, dispatchRows) },
			[]string{"Circle.Area", "Total", "Rect.seal", "RunAll"}, nil},
		{"a caller of both kinds", func(t *testing.T) string { return dispatchSynced(t, bothRows) },
			[]string{"Dup"}, nil},
		{"the symbol log", func(t *testing.T) string { return symSynced(t, true) },
			[]string{"F", "T.M", "Marshal", "Pair"}, nil},
		{"the symbol log with c edited", func(t *testing.T) string {
			root := symSynced(t, true)
			put(t, filepath.Join(root, "c", "c.go"), []byte("package c\n\nfunc H() {}\n"))
			return root
		}, []string{"F", "T.M", "Marshal"}, []string{"F"}},
	} {
		t.Run(tc.label, func(t *testing.T) {
			root := tc.root(t)
			syms := Symbols(ctx, root, tc.names)
			figs := Figures(ctx, root, tc.names, DefaultBound)
			var withheld []string
			for _, fig := range figs {
				i := slices.IndexFunc(syms, func(s Symbol) bool { return s.Name == fig.Name && s.Dir == fig.Dir })
				if i < 0 {
					withheld = append(withheld, fig.Name)
					continue
				}
				wantFigure(t, fig.Name+" in "+fig.Dir+": Symbols' fan-in against Figures'", syms[i].FanIn, fig.FanIn)
			}
			if !slices.Equal(withheld, tc.withheld) {
				t.Errorf("names Symbols withholds that Figures gives: %q, want %q", withheld, tc.withheld)
			}
			if len(syms)+len(withheld) != len(figs) {
				t.Errorf("Symbols gave %d entries and withheld %d, Figures gave %d: a symbol of Symbols has no entry of Figures", len(syms), len(withheld), len(figs))
			}
		})
	}
}

// TestPL7_NoVouchedPairGivesNoFanIn: with no walk file Symbols is nil, so a
// figure is never read from a pair the walk file does not vouch for. It
// passes before the figure is filled, and holds the nil. Control: the same
// files with the walk file give Total.
func TestPL7_NoVouchedPairGivesNoFanIn(t *testing.T) {
	root := dispatchSynced(t, dispatchRows)
	if got := symbolFor(t, Symbols(context.Background(), root, []string{"Total"}), "Total"); got.Name != "Total" {
		t.Fatalf("control: %+v, want Total", got)
	}
	if err := os.Remove(filepath.Join(root, stateDir, walkFile)); err != nil {
		t.Fatal(err)
	}
	if got := Symbols(context.Background(), root, []string{"Total"}); got != nil {
		t.Errorf("with no walk file: %+v, want nil", got)
	}
}
