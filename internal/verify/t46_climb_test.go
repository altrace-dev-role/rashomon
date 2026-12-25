package verify

import (
	"slices"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// TestT46_AClimbingWriteIsPlacedWhereItsKeptDirectoryLandsIt: row T46 case 1
// (design B3, ruling 40). A relative path that climbs out of its call's
// folder ("../") is joined to the call's kept working directory, cleaned, and
// placed in the deepest key of the session its target lies under, and only
// where that directory lies at or under a key, compared as strings. Case 2,
// where no call is keyed to the sibling, stays unplaced (known-open, ruling
// 22). It reads the field through writtenOf and the placement through
// placed, the two readers that must agree (countIn reads the same answer).
// Break: join the path against the project key and not the kept directory,
// drop the guard, or read keys only for an absolute path.
func TestT46_AClimbingWriteIsPlacedWhereItsKeptDirectoryLandsIt(t *testing.T) {
	str := func(s string) *string { return &s }
	const home, sib = "/base/home-repo", "/base/sibling-repo"
	// call builds the declaration of a call keyed to project that ran in cwd
	// ("" keeps none).
	call := func(seq int64, project, cwd string) store.Declaration {
		d := store.Declaration{Seq: seq}
		d.Project = str(project)
		if cwd != "" {
			d.CWD = str(cwd)
		}
		return d
	}
	// keyed: call 1 is `cd sibling-repo && ls` run from home, so it is keyed
	// to the sibling; call 2 is the write, run from home.
	keyed := []store.Declaration{call(1, sib, home), call(2, home, home)}
	unkeyed := []store.Declaration{call(2, home, home)}
	cases := []struct {
		name  string
		calls []store.Declaration
		write int // index into calls of the call that wrote
		path  string
		want  string // the entry's root; "" where the write makes none
	}{
		{"case 1: an earlier call is keyed to the sibling", keyed, 1, "../sibling-repo/app/new.py", sib},
		{"case 2: no call is keyed to the sibling, it stays unplaced", unkeyed, 0, "../sibling-repo/app/new.py", ""},
		{"the kept directory is below the key", []store.Declaration{call(1, sib, home), call(2, home, home+"/sub")}, 1, "../../sibling-repo/app/new.py", sib},
		{"the target lies under the home key itself", keyed, 1, "../home-repo/app/new.py", home},
		{"a climb past the root of the disk lies under no key", keyed, 1, "../../../../x.py", ""},
		{"a directory that shares only a name prefix with a key is under none", []store.Declaration{call(1, sib, home), call(2, home, home+"2")}, 1, "../sibling-repo/app/new.py", ""},
		// macOS: the payload says /tmp, the keys are the physical /private/tmp.
		{"a directory spelled through a symlink matches no key and stays unplaced", []store.Declaration{call(1, "/private/tmp/sibling-repo", "/tmp/home-repo"), call(2, "/private/tmp/home-repo", "/tmp/home-repo")}, 1, "../sibling-repo/app/new.py", ""},
		// A key is named as the record spells it, so a root keeps its slash.
		{"a trailing slash on both a key and the kept directory changes nothing", []store.Declaration{call(1, sib+"/", home+"/"), call(2, home+"/", home+"/")}, 1, "../sibling-repo/app/new.py", sib + "/"},
		{"a trailing slash on a key alone changes nothing", []store.Declaration{call(1, sib+"/", home), call(2, home+"/", home)}, 1, "../sibling-repo/app/new.py", sib + "/"},
		{"a trailing slash on the kept directory alone changes nothing", []store.Declaration{call(1, sib, home+"/"), call(2, home, home+"/")}, 1, "../sibling-repo/app/new.py", sib},
		{"a call that keeps no directory places nothing", []store.Declaration{call(1, sib, home), call(2, home, "")}, 1, "../sibling-repo/app/new.py", ""},
		{"control: an absolute path is placed as before", keyed, 1, sib + "/app/new.py", sib},
		{"control: a relative path that stays inside is in its call's project", keyed, 1, "app/new.py", home},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			run := &store.Run{Declarations: c.calls}
			d := &run.Declarations[c.write]
			path := c.path
			w := write{Seq: d.Seq, decl: d, Path: &path, Class: ClassSource, Tool: "Bash"}
			var want []string
			if c.want != "" {
				want = []string{c.want}
			}
			var got []string
			for _, e := range writtenOf(run, nil, []write{w}, nil, nil, 10).roots {
				got = append(got, e.Root)
			}
			if !slices.Equal(got, want) {
				t.Errorf("writtenOf(%q) names roots %q; want %q", c.path, got, want)
			}
			// placed reads the same answer through the write, as countIn does.
			if placed := (&placer{run: run, at: 10}).placed(&w); placed != (c.want != "") {
				t.Errorf("placed(%q) = %v, want %v", c.path, placed, c.want != "")
			}
		})
	}
	t.Run("control: a write built without its call is placed nowhere", func(t *testing.T) {
		run := &store.Run{Declarations: keyed}
		path := "../sibling-repo/app/new.py"
		w := write{Seq: 2, Path: &path, Class: ClassSource, Tool: "Bash"}
		if got := writtenOf(run, nil, []write{w}, nil, nil, 10).roots; len(got) != 0 {
			t.Errorf("writtenOf names roots %v for a write with no call; want none", got)
		}
		if (&placer{run: run, at: 10}).placed(&w) {
			t.Errorf("placed = true for a write with no call, want false")
		}
	})
}
