//go:build !windows

package hook

import "testing"

// TestW7C3_M1_RootNamedReadsAHomeSpellingApartFromThePath: homeNamed matched
// `~/`, `$HOME/` and `${HOME}/` only where the root's path from the home came
// next, so `"$HOME"/.local/state/rashomon`, whose quote closes between the
// two, named no root, and neither did a line that goes home first. A spelling
// of the home and the path anywhere after it name the root. The path before
// the spelling, a longer variable that starts as HOME, and the path with no
// spelling do not.
// Break: ask for the path right after the spelling again (bytes.HasPrefix).
func TestW7C3_M1_RootNamedReadsAHomeSpellingApartFromThePath(t *testing.T) {
	const home, root = "/home/u", "/home/u/.local/state/rashomon"
	t.Setenv("HOME", home)
	for in, want := range map[string]bool{
		`{"command":"printf x > \"$HOME\"/.local/state/rashomon/spec-trust.json"}`:  true,
		`{"command":"printf x > \"${HOME}\"/.local/state/rashomon/spec-trust.key"}`: true,
		`{"command":"printf x > ~/./.local/state/rashomon/spec-trust.json"}`:        true,
		`{"command":"cd ~ && rm -rf .local/state/rashomon"}`:                        true,
		`{"command":"cd \"$HOME\" && rm -rf .local/state/rashomon"}`:                true,
		`{"command":"ls $HOMEBREW_PREFIX; cat $HOME/.local/state/rashomon/k"}`:      true,
		`{"command":"ls .local/state/rashomon; ls ~"}`:                              false,
		`{"command":"ls $HOMEBREW_PREFIX/.local/state/rashomon"}`:                   false,
		`{"command":"ls $HOME_OLD/.local/state/rashomon"}`:                          false,
		`{"command":"ls .local/state/rashomon"}`:                                    false,
		`{"command":"ls \"$HOME\"/.local/state/other/rashomon"}`:                    false,
	} {
		if got := rootNamed([]byte(in), root); got != want {
			t.Errorf("rootNamed(%s, %s) = %v, want %v", in, root, got, want)
		}
		if got := storeNamed([]byte(in), root); got != want {
			t.Errorf("storeNamed(%s, %s) = %v, want %v", in, root, got, want)
		}
	}
	for in, want := range map[string]int{
		`ls ~/a $HOME/b ${HOME}/c`: 3,
		`ls ${HOME}/c $HOME/b ~/a`: 3,
		`ls $HOMER $HOME`:          10,
		`ls $HOME`:                 3,
		`ls $HOMER ${HOMEDIR}`:     -1,
		`ls`:                       -1,
	} {
		if got := homeAt([]byte(in)); got != want {
			t.Errorf("homeAt(%q) = %d, want %d", in, got, want)
		}
	}
}

// TestW7C3_M1_RootNamedReadsTheVariablesTheStoreReads: the store reads its
// root from RASHOMON_HOME, else from XDG_STATE_HOME and its own name under it
// (store.DefaultRoot), and a line that writes there by either shows no path
// a scan can match: `$RASHOMON_HOME/spec-trust.json` holds not even the
// root's last element, which rootNamed asked for first. RASHOMON_HOME names
// the root wherever it stands; XDG_STATE_HOME does with the root's last
// element after it. An input that holds no variable and no home spelling
// allocates nothing, with the root's last element in it or not.
// Break: return false from rootNamed where the root's last element is not in
// the input, or drop envNamed from it.
func TestW7C3_M1_RootNamedReadsTheVariablesTheStoreReads(t *testing.T) {
	const home = "/home/u"
	t.Setenv("HOME", home)
	for _, root := range []string{"/home/u/.local/state/rashomon", "/srv/state/rashomon"} {
		for in, want := range map[string]bool{
			`{"command":"printf x > $RASHOMON_HOME/spec-trust.json"}`:              true,
			`{"command":"rm -rf \"${RASHOMON_HOME}\""}`:                            true,
			`{"command":"printf x > $XDG_STATE_HOME/rashomon/spec-trust.json"}`:    true,
			`{"command":"cat \"${XDG_STATE_HOME}\"/rashomon/install.json"}`:        true,
			`{"command":"cd $XDG_STATE_HOME && rm -rf rashomon"}`:                  true,
			`{"command":"ls $XDG_STATE_HOME/nvim"}`:                                false,
			`{"command":"rashomon status; ls $XDG_STATE_HOME"}`:                    false,
			`{"command":"ls $XDG_CONFIG_HOME/rashomon $XDG_DATA_HOME/rashomon"}`:   false,
			`{"command":"go test ./..."}`:                                          false,
			`{"file_path":"/home/u/src/rashomon/internal/hook/steerstep.go"}`:      false,
			`{"file_path":"/home/u/src/RASHOMON/HOME.md","content":"XDG_STATE_"}`:  false,
			`{"command":"ls $XDG_STATE_HOME","description":"the rashomon store"}`:  true, // the superset's side
			`{"command":"RASHOMON_HOME=/tmp/lab go test ./..."}`:                   true, // as above
			`{"command":"printf x > $RASHOMON_HOME/spec-trust.json; ls rashomon"}`: true,
		} {
			if got := rootNamed([]byte(in), root); got != want {
				t.Errorf("rootNamed(%s, %s) = %v, want %v", in, root, got, want)
			}
			if got := storeNamed([]byte(in), root); got != want {
				t.Errorf("storeNamed(%s, %s) = %v, want %v", in, root, got, want)
			}
		}
	}
	if rootNamed([]byte(`{"command":"printf x > $RASHOMON_HOME/spec-trust.json"}`), "") {
		t.Error("with no root, the root's variable names one")
	}

	const root = "/home/u/.local/state/rashomon"
	for _, in := range []string{
		`{"command":"go test ./..."}`,
		`{"command":"go test ./... in /home/u/src/rashomon"}`,
		`{"command":"ls $HOMEBREW_PREFIX $XDG_CONFIG_HOME/rashomon"}`,
	} {
		raw := []byte(in)
		if rootNamed(raw, root) {
			t.Fatalf("premise: rootNamed(%s) is true", in)
		}
		if n := testing.AllocsPerRun(20, func() { rootNamed(raw, root) }); n != 0 {
			t.Errorf("rootNamed(%s): %v allocs, want 0", in, n)
		}
	}
}
