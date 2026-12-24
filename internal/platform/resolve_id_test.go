package platform

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// placesText is a symbols file of ids, each "id package", chained to
// digestsSum; ids are given in id order.
func placesText(digestsSum string, ids ...string) string {
	text := SymbolsHeader + "\ndigests\t" + digestsSum + "\n"
	for _, row := range ids {
		id, pkg, _ := strings.Cut(row, " ")
		text += id + "\t" + pkg + "\ta/a.go\t3\t\n"
	}
	return text
}

// placed is symSynced with a symbols file of ids in place of its own.
func placed(t *testing.T, ids ...string) string {
	t.Helper()
	root := symSynced(t, false)
	symbols := placesText(sumOf(symDigests()), ids...)
	put(t, symbolsPath(root), []byte(symbols))
	putWalkAll(t, root, sumOf(symLog()), sumOf(symDigests()), sumOf(symbols))
	return root
}

// refusedWith is the candidates of Resolve's refusal of name, which it must
// be; the message must name each of them.
func refusedWith(t *testing.T, root, name string) []string {
	t.Helper()
	p, err := Resolve(context.Background(), root, name)
	var refused *NameRefused
	if !errors.As(err, &refused) || p != (Place{}) || refused.Name != name {
		t.Fatalf("Resolve(%q) = %+v, %v; want no place and a refusal of that name", name, p, err)
	}
	for _, id := range refused.Candidates {
		if !strings.Contains(err.Error(), id) {
			t.Errorf("Resolve(%q): the message %q does not name %s", name, err, id)
		}
	}
	return refused.Candidates
}

// TestResolve_StrictAndRefusesAllCandidates (PF-PL8): a name resolves by its
// id, its package's path and name, its path's last element and name, or its
// bare name, the narrowest spelling first, and only to one symbol. Any other
// name is refused with every symbol it may be, fifteen of fifteen, in the
// value and in the message. The files are read only as the one sync the walk
// file names, and the log is not read. Break: take the first of two symbols,
// or name ten candidates and stop, and the caller acts on the wrong one or is
// told the right one is not there.
func TestResolve_StrictAndRefusesAllCandidates(t *testing.T) {
	const m = "example.com/m/"
	root := snapSynced(t)
	put(t, LogPath(root), []byte("not a log\n"))
	for name, want := range map[string]string{
		"func:" + m + "a.F":             "func:" + m + "a.F",
		m + "a.F":                       "func:" + m + "a.F",
		"a.F":                           "func:" + m + "a.F",
		"F":                             "func:" + m + "a.F",
		"T.M":                           "method:" + m + "a.T.M",
		"a.T.M":                         "method:" + m + "a.T.M",
		"b.Read":                        "func:" + m + "b.Read",
		"yaml.v3.Marshal":               "func:" + m + "yaml.v3.Marshal",
		"method:" + m + "a.T.M":         "method:" + m + "a.T.M",
		"func:" + m + "yaml.v3.Marshal": "func:" + m + "yaml.v3.Marshal",
	} {
		if p, err := Resolve(context.Background(), root, name); err != nil || p.ID != want {
			t.Errorf("Resolve(%q) = %q, %v; want %s", name, p.ID, err, want)
		}
	}
	if p, err := Resolve(context.Background(), root, "F"); err != nil || p != (Place{"func:" + m + "a.F", m + "a", "a/a.go", 3, "F is f."}) {
		t.Errorf("Resolve(F) = %+v, %v; want the sync's whole row", p, err)
	}
	for name, want := range map[string][]string{
		"Read":              {"func:" + m + "a.Read", "func:" + m + "b.Read", "func:" + m + "c.Read"},
		"M":                 {"method:" + m + "a.T.M"},
		"z.F":               {"func:" + m + "a.F"},
		"func:" + m + "b.F": {"func:" + m + "a.F"},
		"asF":               nil,
		"f":                 nil,
		"":                  nil,
	} {
		if got := refusedWith(t, root, name); !slices.Equal(got, want) {
			t.Errorf("Resolve(%q) is refused with %q, want %q", name, got, want)
		}
	}

	var many, ids []string
	for i := range 15 {
		pkg := fmt.Sprintf("%sp%02d", m, i)
		ids = append(ids, "func:"+pkg+".Do")
		many = append(many, "func:"+pkg+".Do "+pkg)
	}
	if got := refusedWith(t, placed(t, many...), "Do"); !slices.Equal(got, ids) {
		t.Errorf("Do, declared in 15 packages, is refused with %d: %q, want all 15", len(got), got)
	}

	// The narrowest spelling that any symbol has decides: T.M is the function
	// M of package T before it is the method M of a type T.
	narrow := placed(t, "func:"+m+"T.M "+m+"T", "method:"+m+"a.T.M "+m+"a")
	if p, err := Resolve(context.Background(), narrow, "T.M"); err != nil || p.ID != "func:"+m+"T.M" {
		t.Errorf("T.M, a package's function and a type's method: %q, %v; want the function", p.ID, err)
	}
	twins := placed(t, "func:"+m+"x/util.F "+m+"x/util", "func:"+m+"y/util.F "+m+"y/util")
	if got := refusedWith(t, twins, "util.F"); len(got) != 2 {
		t.Errorf("util.F of two packages is refused with %q, want both", got)
	}
	if p, err := Resolve(context.Background(), twins, m+"y/util.F"); err != nil || p.Pkg != m+"y/util" {
		t.Errorf("the whole path of one of them: %+v, %v; want it", p, err)
	}
}

// TestResolve_ReadsOneSyncOnly: with no sync, or one from a pgraph that wrote
// no symbols file, the remedy is a sync; a symbols or digests file that is not
// the one the walk file names is another sync's, and a done ctx is its error.
// Break: skip the digests' check, and a symbols file chained to digests the
// walk file does not name is read.
func TestResolve_ReadsOneSyncOnly(t *testing.T) {
	flipped := snapSynced(t)
	put(t, symbolsPath(flipped), []byte(strings.Replace(symPlaces(sumOf(symDigests())), "F is f.", "F is g.", 1)))
	other := DigestsHeader + "\nexample.com/m/a\ta/a.go\t" + sumOf("package a\n") + "\n"
	moved := snapSynced(t)
	put(t, digestsPath(moved), []byte(other))
	chained := symSynced(t, false)
	symbols := symPlaces(sumOf(other))
	put(t, digestsPath(chained), []byte(other))
	put(t, symbolsPath(chained), []byte(symbols))
	putWalkAll(t, chained, sumOf(symLog()), sumOf(symDigests()), sumOf(symbols))
	for _, tc := range []struct {
		name, root string
		want       error
	}{
		{"no root", "", ErrNotSynced},
		{"no walk file", symSynced(t, false), ErrNotSynced},
		{"a walk file with no symbols line", symSynced(t, true), ErrNotSynced},
		{"a symbols byte", flipped, ErrUnvouched},
		{"other digests", moved, ErrUnvouched},
		{"symbols chained to digests the walk file does not name", chained, ErrUnvouched},
	} {
		if p, err := Resolve(context.Background(), tc.root, "F"); !errors.Is(err, tc.want) || p != (Place{}) {
			t.Errorf("%s: %+v, %v; want %v", tc.name, p, err, tc.want)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if p, err := Resolve(ctx, snapSynced(t), "F"); !errors.Is(err, context.Canceled) || p != (Place{}) {
		t.Errorf("a done ctx: %+v, %v; want its error", p, err)
	}
}
