package graphview

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

func known() Deps {
	return Deps{
		Units: map[string]bool{".": true, "internal/spend": true, "internal/store": true},
		Files: map[string]bool{"cmd/tool/main.txt": true, "main.txt": true},
	}
}

// A directory the index does not know is its own place, not the root unit.
func TestUnitForLeavesAnUnknownDirectoryOutOfTheRoot(t *testing.T) {
	d := known()
	for file, want := range map[string]string{
		"test/acceptance/a":  "test/acceptance",
		"internal/spend/x/y": "internal/spend",
		"top":                ".",
	} {
		if got := d.UnitFor(file); got != want {
			t.Errorf("UnitFor(%q) = %q, want %q", file, got, want)
		}
	}
}

// An agent that works from one checkout edits its siblings by absolute path.
func TestPlaceFindsTheSameFileInAnotherCheckout(t *testing.T) {
	d := known()
	for p, want := range map[string]string{
		"/w/here/internal/spend/a":   "internal/spend/a",
		"/w/other/internal/store/b":  "internal/store/b",
		"/w/other/cmd/tool/main.txt": "cmd/tool/main.txt",
		"internal/spend/a":           "internal/spend/a",
	} {
		if got, ok := d.Place("/w/here", p); !ok || got != want {
			t.Errorf("Place(%q) = %q, %v, want %q", p, got, ok, want)
		}
	}
	// A shared file name or a one-part directory is not enough to claim it.
	for _, p := range []string{"/w/other/main.txt", "/home/me/notes/memo", "/w/other/spend/a"} {
		if got, ok := d.Place("/w/here", p); ok {
			t.Errorf("Place(%q) = %q, want it left out", p, got)
		}
	}
}

func TestUnitOfIDAndReach(t *testing.T) {
	for id, want := range map[graph.ID]string{"file:a/b/c": "a/b", "dec:D1": ""} {
		if got, ok := UnitOfID(id); ok != (want != "") || got != want {
			t.Errorf("UnitOfID(%q) = %q, %v, want %q", id, got, ok, want)
		}
	}
	d := Deps{Callers: map[string]map[string]bool{"a": {"b": true}, "b": {"c": true, "a": true}}}
	got := d.Reach("a")
	if len(got) != 2 || !got["b"] || !got["c"] {
		t.Errorf("Reach(a) = %v, want b and c: through others, and itself left out", got)
	}
}
