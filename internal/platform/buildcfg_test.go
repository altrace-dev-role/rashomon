package platform

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

const darwinCfg = "darwin/arm64/cgo=0/tags="

// configsOf parses names, each of which must be in pgraph's spelling.
func configsOf(t *testing.T, names ...string) []buildConfig {
	t.Helper()
	var out []buildConfig
	for _, n := range names {
		c, ok := parseConfig(n)
		if !ok {
			t.Fatalf("parseConfig(%q) refused", n)
		}
		out = append(out, c)
	}
	return out
}

// TestPL12a_AFileOutsideEveryTrackedConfigIsUntracked (PF-PL12): the
// known-answer set, from the go tool's rules. A file is untracked where no
// tracked configuration compiles it, by its //go:build line, its // +build
// lines or its name's suffix; one configuration that compiles it is enough.
// Break: read no constraint line, or no suffix, and such a file reads as
// covered by facts that never saw it.
func TestPL12a_AFileOutsideEveryTrackedConfigIsUntracked(t *testing.T) {
	darwin := []string{darwinCfg}
	for _, c := range []struct {
		name, file, body string
		cfgs             []string
		want             bool
	}{
		{"no constraint", "x.go", "package a\n", darwin, false},
		{"a tag no config has", "x.go", "//go:build integration\n\npackage a\n", darwin, true},
		{"a tag the config has", "x.go", "//go:build integration\n\npackage a\n", []string{darwinCfg + "integration"}, false},
		{"a tag one of two configs has", "x.go", "//go:build integration\n\npackage a\n", []string{darwinCfg, cfg + "e2e,integration"}, false},
		{"a negated tag", "x.go", "//go:build !integration\n\npackage a\n", darwin, false},
		{"another OS or this one", "x.go", "//go:build linux || darwin\n\npackage a\n", darwin, false},
		{"another OS and this arch", "x.go", "//go:build linux && arm64\n\npackage a\n", darwin, true},
		{"unix", "x.go", "//go:build unix\n\npackage a\n", darwin, false},
		{"unix under windows", "x.go", "//go:build unix\n\npackage a\n", []string{"windows/amd64/cgo=0/tags="}, true},
		{"cgo off", "x.go", "//go:build cgo\n\npackage a\n", darwin, true},
		{"cgo on", "x.go", "//go:build cgo\n\npackage a\n", []string{"darwin/arm64/cgo=1/tags="}, false},
		{"a release tag", "x.go", "//go:build go1.21\n\npackage a\n", darwin, false},
		{"ignore", "x.go", "//go:build ignore\n\npackage main\n", darwin, true},
		{"after a license and a block comment", "x.go", "// License.\n\n/* more\nwords */\n//go:build linux\n\npackage a\n", darwin, true},
		{"inside a block comment", "x.go", "/*\n//go:build linux\n*/\npackage a\n", darwin, false},
		{"below the package clause", "x.go", "package a\n\n//go:build linux\n", darwin, false},
		{"a line that does not parse", "x.go", "//go:build linux &&\n\npackage a\n", darwin, true},
		{"+build", "x.go", "// +build linux\n\npackage a\n", darwin, true},
		{"+build of this OS", "x.go", "// +build linux darwin\n\npackage a\n", darwin, false},
		{"two +build lines both hold", "x.go", "// +build darwin\n// +build integration\n\npackage a\n", darwin, true},
		{"+build with no blank line after it", "x.go", "// +build linux\npackage a\n", darwin, false},
		{"+build beside go:build", "x.go", "//go:build darwin\n// +build linux\n\npackage a\n", darwin, false},
		{"_linux", "x_linux.go", "package a\n", darwin, true},
		{"_darwin", "x_darwin.go", "package a\n", darwin, false},
		{"_amd64", "x_amd64.go", "package a\n", darwin, true},
		{"_darwin_arm64", "x_darwin_arm64.go", "package a\n", darwin, false},
		{"_darwin_amd64", "x_darwin_amd64.go", "package a\n", darwin, true},
		{"_linux under android", "x_linux.go", "package a\n", []string{"android/arm64/cgo=0/tags="}, false},
		{"linux.go has no suffix", "linux.go", "package a\n", darwin, false},
		{"_unix is no suffix", "x_unix.go", "package a\n", []string{"windows/amd64/cgo=0/tags="}, false},
		{"a suffix that fits and a tag that does not", "x_darwin.go", "//go:build integration\n\npackage a\n", darwin, true},
		{"a name the go tool skips", "_x.go", "package a\n", darwin, true},
		{"a test file", "x_linux_test.go", "package a\n", darwin, false},
		{"no config to be outside of", "x_linux.go", "package a\n", nil, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			put(t, filepath.Join(root, "a", c.file), []byte(c.body))
			var want []string
			if c.want {
				want = []string{"a/" + c.file}
			}
			written := []string{"a/" + c.file, filepath.Join(root, "a", c.file)}
			if got := untracked(root, written, configsOf(t, c.cfgs...)); !slices.Equal(got, want) {
				t.Errorf("untracked under %q = %q, want %q", c.cfgs, got, want)
			}
		})
	}
	if got := untracked(t.TempDir(), []string{"a/gone_linux.go", "a/gone.go"}, configsOf(t, darwinCfg)); !slices.Equal(got, []string{"a/gone_linux.go"}) {
		t.Errorf("deleted files: %q, want the one whose name alone puts it outside", got)
	}
}

// TestPL12b_ReadNamesTheUntrackedFiles: over a log of darwin/arm64 facts
// alone, a package with a written file no darwin build compiles is
// untracked_config, its hash withheld and the file named, and so is one the
// log does not hold at all; the read names the tracked configuration either
// way. A written file that configuration builds leaves its package as it
// was. Break: collect the configurations from the records keep holds, and a
// package absent from the log reads new, with none tracked.
func TestPL12b_ReadNamesTheUntrackedFiles(t *testing.T) {
	root, lp := synced(t)
	put(t, lp, []byte(strings.ReplaceAll(string(fixtureLog(t)), cfg, darwinCfg)))
	vouchFor(t, root, lp)
	put(t, filepath.Join(root, "a", "a_linux.go"), []byte("package a\n"))
	put(t, filepath.Join(root, "a", "it.go"), []byte("//go:build integration\n\npackage a\n"))
	put(t, filepath.Join(root, "c", "c_linux.go"), []byte("package c\n"))
	put(t, filepath.Join(root, "c", "c.go"), []byte("package c\n"))
	for _, c := range []struct {
		name    string
		written []string
		facts   string
		files   []string
	}{
		{"built by the tracked config", []string{"a/a.go"}, pkgA + "=known", nil},
		{"two of three outside it", []string{"a/it.go", "a/a.go", "a/a_linux.go"}, pkgA + "=untracked_config", []string{"a/a_linux.go", "a/it.go"}},
		{"in a package the log does not hold", []string{"c/c_linux.go"}, "example.com/m/c=untracked_config", []string{"c/c_linux.go"}},
		{"a new package's file it builds", []string{"c/c.go"}, "example.com/m/c=new", nil},
	} {
		r := Read(RunView{Root: root, WrittenPaths: c.written, LogPath: lp})
		if factsOf(r) != c.facts || !slices.Equal(r.TrackedConfigs, []string{darwinCfg}) {
			t.Errorf("%s: %s under %q, want %s under %s", c.name, factsOf(r), r.TrackedConfigs, c.facts, darwinCfg)
			continue
		}
		f := r.Families[0]
		if !slices.Equal(f.UntrackedFiles, c.files) || f.Facts == verify.FactsUntracked && f.Hash != "" {
			t.Errorf("%s: family %+v, want the files %q and no hash beside them", c.name, f, c.files)
		}
	}
	put(t, lp, []byte(LogHeader+"\n"))
	vouchFor(t, root, lp)
	if r := Read(RunView{Root: root, WrittenPaths: []string{"a/a_linux.go"}, LogPath: lp}); factsOf(r) != pkgA+"=new" || r.TrackedConfigs != nil {
		t.Errorf("a log with no facts: %s under %q, want new and no configuration", factsOf(r), r.TrackedConfigs)
	}
}

// TestPL12c_TrackedIsTheConfigsWithLiveFacts: the configurations are sorted,
// one whose every fact was retracted is not tracked, and one that is not in
// pgraph's spelling, which may build any file, leaves none to judge by.
// Break: leave a retraction uncounted, and a configuration pgraph dropped
// still vouches for its files.
func TestPL12c_TrackedIsTheConfigsWithLiveFacts(t *testing.T) {
	c := &configCounts{}
	for _, r := range []struct {
		config string
		assert bool
	}{{cfg, true}, {darwinCfg, true}, {"windows/amd64/cgo=0/tags=", true}, {cfg, true}, {"windows/amd64/cgo=0/tags=", false}, {cfg, false}} {
		c.note([]byte(r.config), r.assert)
	}
	var got []string
	for _, b := range c.tracked() {
		got = append(got, b.name)
	}
	if want := []string{darwinCfg, cfg}; !slices.Equal(got, want) {
		t.Errorf("tracked %q, want %q", got, want)
	}
	for _, bad := range []string{"c", "linux/amd64", "linux/amd64/cgo=2/tags=", "linux/amd64/cgo=0/x", "linux//cgo=0/tags=",
		"linux/amd64/cgo=0/tags=a,,b", "li\x1bnux/amd64/cgo=0/tags=", cfg + "/x"} {
		if b, ok := parseConfig(bad); ok {
			t.Errorf("parseConfig(%q) = %+v, want refused", bad, b)
		}
	}
	c.note([]byte("c"), true)
	if got := c.tracked(); got != nil {
		t.Errorf("beside a configuration it cannot read: %+v, want none", got)
	}
}
