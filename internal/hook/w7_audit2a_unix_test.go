//go:build !windows

package hook

import "testing"

// TestW7A2H2_RootNamedReadsTheHomeForms: a root under the home is named by
// the home's short forms and the root's path from it, `~/`, `$HOME/` and
// `${HOME}/`, which a shell line writes the default root by and no absolute
// path shows: the call's store-root bit and the post's trigger both read it.
// Another path under the home, the root's last element at the home, a form
// that is only the tail of a longer word's, a root that is not under the home
// and a home that is not known are not named. An input that holds none of
// the forms costs no allocation, as before. Break: drop homeNamed from
// rootNamed.
func TestW7A2H2_RootNamedReadsTheHomeForms(t *testing.T) {
	const home, root = "/home/u", "/home/u/.local/state/rashomon"
	t.Setenv("HOME", home)
	for in, want := range map[string]bool{
		`{"command":"printf x > ~/.local/state/rashomon/spec-trust.json"}`:          true,
		`{"command":"printf x > $HOME/.local/state/rashomon/spec-trust.json"}`:      true,
		`{"command":"printf x > \"${HOME}/.local/state/rashomon/spec-trust.key\""}`: true,
		`{"command":"rm -rf ~/.local/state/rashomon"}`:                              true,
		`{"command":"ls ~/src && cp k ~/.local/state/rashomon/k"}`:                  true,
		`{"command":"cat ~/.local/state/other/rashomon"}`:                           false,
		`{"command":"ls ~/rashomon"}`:                                               false,
		`{"command":"ls $HOME/src/rashomon"}`:                                       false,
		`{"command":"ls ${HOMEDIR}/.local/state/rashomon"}`:                         false,
		`{"command":"rashomon status"}`:                                             false,
	} {
		if got := rootNamed([]byte(in), root); got != want {
			t.Errorf("rootNamed(%s, %s) = %v, want %v", in, root, got, want)
		}
		if got := storeNamed([]byte(in), root); got != want {
			t.Errorf("storeNamed(%s, %s) = %v, want %v", in, root, got, want)
		}
	}
	short := []byte(`{"command":"printf x > ~/.local/state/rashomon/spec-trust.json"}`)
	if rootNamed(short, "/var/lib/rashomon") {
		t.Error("a root outside the home is named by a path under the home")
	}
	if rootNamed(short, home) {
		t.Error("the home itself is named as a root under it")
	}
	near := []byte(`{"command":"go test ./... in /home/u/src/rashomon"}`)
	if n := testing.AllocsPerRun(20, func() { rootNamed(near, root) }); n != 0 {
		t.Errorf("rootNamed over an input with no home form: %v allocs, want 0", n)
	}

	t.Setenv("HOME", "")
	if rootNamed(short, root) {
		t.Error("with no home known, a home form names the root")
	}
}
