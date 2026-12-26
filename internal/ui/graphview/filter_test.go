package graphview

import (
	"slices"
	"testing"

	"github.com/altrace-ai/rashomon/internal/trace"
)

func TestADirectoryOfTestsIsMatchedWhole(t *testing.T) {
	for unit, want := range map[string]bool{
		"test/acceptance": true, "web/__tests__": true, "api/testdata/x": true, "examples/demo": true, "fixtures": true, "e2e": true,
		"internal/contest": false, "latest": false, "internal/spectrum": false, "internal/testkit": false, ".": false,
	} {
		if got := IsTest(unit); got != want {
			t.Errorf("IsTest(%q) = %v, want %v", unit, got, want)
		}
	}
}

// called is an index where each unit calls the ones it is given.
func called(calls map[string][]string) Deps {
	d := Deps{Units: map[string]bool{}, Files: map[string]bool{}, Callers: map[string]map[string]bool{}, Callees: map[string]map[string]bool{}}
	for u, to := range calls {
		d.Units[u] = true
		for _, c := range to {
			d.Units[c] = true
			if d.Callers[c] == nil {
				d.Callers[c] = map[string]bool{}
			}
			if d.Callees[u] == nil {
				d.Callees[u] = map[string]bool{}
			}
			d.Callers[c][u], d.Callees[u][c] = true, true
		}
	}
	return d
}

func edits(units ...string) []Frame {
	var fs []Frame
	for _, u := range units {
		fs = append(fs, Frame{Act: "edit", Units: []string{u}})
	}
	return fs
}

// The tests that depend on an edit are held back and counted. A test's unit
// the session edited is part of its work, and is shown.
func TestTheUnitsOfTestsAreHeldBackUnlessEdited(t *testing.T) {
	d := called(map[string][]string{"api": {"store"}, "test/api": {"api", "store"}, "test/store": {"store"}})
	for name, c := range map[string]struct {
		frames        []Frame
		shown, hidden []string
	}{
		"an edit of the code":    {edits("store"), []string{"api", "store"}, []string{"test/api", "test/store"}},
		"an edit of a test too":  {edits("store", "test/store"), []string{"api", "store", "test/store"}, []string{"test/api"}},
		"no session":             {nil, []string{"api", "store"}, []string{"test/api", "test/store"}},
		"an edit of a test only": {edits("test/api"), []string{"api", "store", "test/api"}, nil},
	} {
		shown, hidden := selectUnits(c.frames, d), hiddenUnits(c.frames, d)
		if got := keys(shown); !slices.Equal(got, c.shown) {
			t.Errorf("%s: shown %v, want %v", name, got, c.shown)
		}
		if got := keys(hidden); !slices.Equal(got, c.hidden) {
			t.Errorf("%s: held back %v, want %v", name, got, c.hidden)
		}
	}
}

// A project that is nothing but tests has nothing to hold back.
func TestAProjectOfTestsAloneIsShown(t *testing.T) {
	d := called(map[string][]string{"test/api": {"test/helpers"}})
	if got := keys(selectUnits(nil, d)); !slices.Equal(got, []string{"test/api", "test/helpers"}) {
		t.Errorf("shown %v, want both units", got)
	}
	if got := hiddenUnits(nil, d); len(got) != 0 {
		t.Errorf("held back %v, want none", got)
	}
}

// The view counts what it holds back, and marks it, and nothing else.
func TestTheViewCountsWhatItHoldsBack(t *testing.T) {
	st, rev := orders(t)
	edit := trace.Step{Kind: trace.Call, Call: &trace.CallStep{ID: "1", Class: trace.ActEdit, Changes: []trace.Change{{Path: "/w/store/db.py", Old: "a", New: "b"}}}}
	v := Build(Input{Name: "orders", Store: st, Rev: rev, Root: "/w", Steps: []trace.Step{edit}})
	var hidden []string
	for _, u := range v.Units {
		if u.Hidden {
			hidden = append(hidden, u.Path)
		}
		if u.Test != IsTest(u.Path) || u.Hidden && !u.Test {
			t.Errorf("%s: test %v, hidden %v", u.Path, u.Test, u.Hidden)
		}
	}
	if v.HiddenTests == 0 || v.HiddenTests != len(hidden) || !slices.Contains(hidden, "tests") {
		t.Errorf("%d held back, marked %v; want the tests, counted", v.HiddenTests, hidden)
	}
	if v.Summary != nil {
		t.Errorf("the view of a session holds a summary of the code alone: %+v", v.Summary)
	}
}

func keys(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}
