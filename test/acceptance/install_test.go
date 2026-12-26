package acceptance

// The installer places the binaries the CLI archive holds -- rashomon, and
// pgraph from a release that carries it -- and nothing else, whatever the
// release carries.
//
// install.sh is the first thing a stranger runs, and until this test nothing in
// the repository executed it: its behaviour was checked by `bash -n` and by
// reading. The alpha rule it must keep is that the closed observing proxy is
// never fetched -- an earlier version downloaded an `altrace_*` archive
// whenever a release happened to carry one -- so the release below carries
// one, and the test asserts it was never asked for.
//
// Nothing here reaches a network. A stand-in fetcher first on PATH serves every
// URL from a local directory by its base name and logs what was requested; the
// installer's real checksum, tar and install steps run unchanged, into a
// temporary directory. It runs twice, because install.sh has two fetchers:
// curl when it is on PATH, and wget when curl is not -- a branch that nothing
// would otherwise execute until a user without curl did.

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// curlShim answers the two shapes install.sh calls curl in -- `-o DEST URL`
// and `URL` to stdout -- plus a HEAD probe, from $SHIM_RELEASE, logging every
// URL to $SHIM_LOG. An unknown asset is a 404, as a real release host gives.
const curlShim = `#!/bin/sh
dest=""; url=""; head=0
while [ $# -gt 0 ]; do
  case "$1" in
    -o) dest="$2"; shift 2; continue ;;
    -I|--head) head=1 ;;
    -*) ;;
    *) url="$1" ;;
  esac
  shift
done
printf '%s\n' "$url" >> "$SHIM_LOG"
src="$SHIM_RELEASE/${url##*/}"
[ -f "$src" ] || exit 22
[ "$head" = 1 ] && exit 0
if [ -n "$dest" ]; then cp "$src" "$dest"; else cat "$src"; fi
`

// wgetShim answers the two shapes install.sh calls wget in -- `-qO DEST URL`
// and `-qO- URL` to stdout -- in the same way. wget's own exit status for a
// server error is 8.
const wgetShim = `#!/bin/sh
dest=""; url=""
while [ $# -gt 0 ]; do
  case "$1" in
    -qO-|-O-) dest="-" ;;
    -qO|-O) dest="$2"; shift 2; continue ;;
    -*) ;;
    *) url="$1" ;;
  esac
  shift
done
printf '%s\n' "$url" >> "$SHIM_LOG"
src="$SHIM_RELEASE/${url##*/}"
[ -f "$src" ] || exit 8
if [ -z "$dest" ] || [ "$dest" = "-" ]; then cat "$src"; else cp "$src" "$dest"; fi
`

// installerTools is every program install.sh and the wget stand-in run, for
// the PATH that has no curl on it. Missing ones are skipped: a platform
// carries shasum or sha256sum, not necessarily both, and tar calls gzip only
// where it has no gzip of its own.
var installerTools = []string{"uname", "mktemp", "rm", "grep", "cut", "head", "sed", "tar",
	"gzip", "shasum", "sha256sum", "perl", "mkdir", "cp", "chmod", "mv", "cat"}

// alphaClosing is the installer's last word on what the alpha does not do.
const alphaClosing = "Network traffic is not observed. The report lists the hosts each command"

// noPgraphNote and pgraphGoInstall are the two lines install.sh prints when
// the archive carries no pgraph, as every release up to v1.0-AutoSteer does.
// The second is the install line for pgraph in docs/REFERENCE.md, indented as
// there.
const (
	noPgraphNote    = "  this release carries no pgraph; a Go repository needs it (Go 1.26 or later):"
	pgraphGoInstall = "    go install github.com/altrace-ai/rashomon/pgraph/cmd/pgraph@main"
)

// cliWithPgraph is the CLI archive as a release with pgraph builds it.
var cliWithPgraph = map[string]int64{"rashomon": 0o755, "pgraph": 0o755}

// TestInstall_PlacesRashomonAndPgraph: from a release whose archive holds
// both binaries, the installer places rashomon and pgraph and nothing else,
// never fetches the proxy's archive, and does not say pgraph is missing.
// Break: leave the pgraph copy out of install.sh.
func TestInstall_PlacesRashomonAndPgraph(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("install.sh supports macOS and Linux only")
	}
	// install.sh names its archive by `uname -m`, which it maps to amd64 or
	// arm64 and refuses otherwise. On any other architecture it exits before
	// fetching, and a failure here would be the installer being right.
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		t.Skipf("install.sh ships amd64 and arm64 only, not %s", runtime.GOARCH)
	}

	const version = "0.0.1"
	release, cli, proxy := installRelease(t, version, cliWithPgraph)
	check := func(t *testing.T, run installRun) {
		t.Helper()
		assertPlaced(t, run, cli, proxy, "pgraph", "rashomon")
		if strings.Contains(run.out, noPgraphNote) {
			t.Errorf("the installer says the release carries no pgraph although it placed one:\n%s", run.out)
		}
	}

	t.Run("curl", func(t *testing.T) {
		shims := t.TempDir()
		writeShim(t, shims, "curl", curlShim)
		// The stand-in first, then the real PATH: everything else the
		// installer runs is the machine's own.
		check(t, runInstaller(t, release, version,
			shims+string(os.PathListSeparator)+os.Getenv("PATH")))
	})

	t.Run("wget, with no curl on PATH", func(t *testing.T) {
		// A PATH built from nothing: the wget stand-in and a forwarder to each
		// tool the installer needs, so curl is absent rather than merely
		// shadowed. Forwarders, not symlinks: macOS's shasum is a perl wrapper
		// that reads its own path to choose a perl, and refuses to run under a
		// path it does not recognise.
		farm := t.TempDir()
		writeShim(t, farm, "wget", wgetShim)
		for _, tool := range installerTools {
			if real, err := exec.LookPath(tool); err == nil {
				writeShim(t, farm, tool, "#!/bin/sh\nexec "+shQuote(real)+" \"$@\"\n")
			}
		}
		if _, err := os.Stat(filepath.Join(farm, "curl")); err == nil {
			t.Fatal("premise broken: the wget-only PATH carries a curl")
		}
		check(t, runInstaller(t, release, version, farm))
	})
}

// TestInstall_AnOlderReleaseWithoutPgraph: v1.0-AutoSteer and every release
// before it carry rashomon alone, and RASHOMON_VERSION can still name them.
// The installer places rashomon, exits 0, and says in two lines of at most 80
// columns that this release has no pgraph and how to install it, in the words
// of docs/REFERENCE.md ("A Go repository needs one step first", Go 1.26 or
// later, the go install line). Break: die on a missing pgraph, copy pgraph without
// looking for it, or drop the go install line.
func TestInstall_AnOlderReleaseWithoutPgraph(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" || runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		t.Skip("install.sh installs on macOS and Linux, amd64 and arm64")
	}
	const version = "0.0.3"
	release, cli, proxy := installRelease(t, version, map[string]int64{"rashomon": 0o755})
	shims := t.TempDir()
	writeShim(t, shims, "curl", curlShim)
	run := runInstaller(t, release, version, shims+string(os.PathListSeparator)+os.Getenv("PATH"))
	assertPlaced(t, run, cli, proxy, "rashomon")
	lines := strings.Split(run.out, "\n")
	for _, want := range []string{noPgraphNote, pgraphGoInstall} {
		if !slices.Contains(lines, want) {
			t.Errorf("the installer does not print the line %q:\n%s", want, run.out)
		}
	}
	for _, l := range lines {
		if n := len([]rune(l)); strings.Contains(l, "pgraph") && n > 80 {
			t.Errorf("a line about pgraph is %d columns, want at most 80: %q", n, l)
		}
	}
}

// TestInstall_AFailedCopyLeavesNothingStaged: when the pgraph copy fails,
// after rashomon was staged under its temporary name, the installer exits
// non-zero and the install directory holds nothing -- neither binary and
// neither temporary name -- because install.sh's exit trap removes both
// temporary names. The archive's pgraph has mode 000, so cp cannot read it.
// Break: let the trap remove the download folder alone, as it did before
// pgraph joined the archive.
func TestInstall_AFailedCopyLeavesNothingStaged(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" || runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		t.Skip("install.sh installs on macOS and Linux, amd64 and arm64")
	}
	if os.Geteuid() == 0 {
		t.Skip("root reads a mode 000 file, so the copy this test needs to fail would not")
	}
	const version = "0.0.4"
	release, _, _ := installRelease(t, version, map[string]int64{"rashomon": 0o755, "pgraph": 0})
	shims := t.TempDir()
	writeShim(t, shims, "curl", curlShim)
	run, err := installer(t, release, version, shims+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err == nil {
		t.Fatalf("install.sh succeeded although pgraph could not be copied:\n%s", run.out)
	}
	if !strings.Contains(run.out, "could not write to") {
		t.Fatalf("premise broken: the installer failed before the copies:\n%s", run.out)
	}
	if len(run.placed) != 0 {
		t.Errorf("after a failed copy the install directory holds %v, want nothing:\n%s", run.placed, run.out)
	}
}

// The rashomon that the installer places, as stand-ins that print a usage
// screen. install.sh runs the one it placed, once, with --help, and offers
// `rashomon demo` only when a row of that text is the verb: indented, the
// program's name, then `demo` ending the row or followed by a space. They
// print with the printf builtin, so they run on the wget-only PATH too, whose
// tool list is fixed. helpWithoutDemo says "demo" in a sentence on purpose:
// a detector that looked for the word anywhere would offer a command the
// binary does not have.
const (
	helpWithDemo = `#!/bin/sh
printf '%s\n' 'usage: rashomon <command>' \
  '  rashomon watch               install the recorders' \
  '  rashomon demo [--full]       play a short example session in a scratch' \
  '                               directory and show the catch it makes' \
  '  rashomon report              read a session back'
`
	// Go's flag package prints usage to stderr and exits 2. The answer is read
	// from the text, not from the status.
	helpWithDemoOnStderr = `#!/bin/sh
printf '%s\n' 'usage: rashomon <command>' \
  '  rashomon demo [--full]       play a short example session in a scratch' >&2
exit 2
`
	helpWithoutDemo = `#!/bin/sh
printf '%s\n' 'usage: rashomon <command>' \
  '  rashomon watch               install the recorders' \
  '  rashomon status              what is recorded, not a demo' \
  '  rashomon report              read a session back'
`
	// A binary that will not run (the wrong architecture, a block by the
	// system) prints nothing and exits non-zero.
	helpNothingExit1 = "#!/bin/sh\nexit 1\n"
)

// TestInstall_AReleaseWithDemoOffersIt: when the rashomon the installer placed
// lists `rashomon demo` in its own usage text, both of the installer's closing
// lists offer it, once, ahead of `rashomon watch`: the short list used when the
// install directory is on PATH, and the longer one that spells the binary's
// full path when it is not. The offer is read from the text whatever the status
// and whichever stream the usage went to. Break: never offer it, or offer it
// after watch.
func TestInstall_AReleaseWithDemoOffersIt(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" || runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		t.Skip("install.sh installs on macOS and Linux, amd64 and arm64")
	}
	for _, c := range []struct{ name, body string }{
		{"usage on stdout", helpWithDemo},
		{"usage on stderr, exit 2", helpWithDemoOnStderr},
	} {
		t.Run(c.name, func(t *testing.T) {
			on, off := installersWithRashomon(t, "0.0.5", c.body)
			for _, r := range []struct {
				list string
				run  installRun
			}{{"install directory on PATH", on}, {"install directory off PATH", off}} {
				verbs := nextVerbs(r.run.out)
				demo, watch := slices.Index(verbs, "demo"), slices.Index(verbs, "watch")
				switch {
				case demo < 0:
					t.Errorf("%s: the installer does not offer rashomon demo:\n%s", r.list, r.run.out)
				case watch < 0 || demo > watch:
					t.Errorf("%s: rashomon demo is not offered ahead of rashomon watch (commands %v):\n%s",
						r.list, verbs, r.run.out)
				case slices.Index(verbs[demo+1:], "demo") >= 0:
					t.Errorf("%s: rashomon demo is offered twice (commands %v):\n%s", r.list, verbs, r.run.out)
				}
			}
		})
	}
}

// TestInstall_AnOlderReleaseWithoutDemoOffersNothing: RASHOMON_VERSION can name
// a release from before `rashomon demo`, and the install.sh everyone fetches is
// the one on main, so it must not print a command the binary it placed does not
// have. A usage text with no demo row, and a binary that prints nothing and
// exits 1, both leave the lists as they were and the install succeeds. Break:
// offer demo always, or let the check's failure stop the install.
func TestInstall_AnOlderReleaseWithoutDemoOffersNothing(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" || runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		t.Skip("install.sh installs on macOS and Linux, amd64 and arm64")
	}
	for _, c := range []struct{ name, body string }{
		{"usage lists no demo", helpWithoutDemo},
		{"binary prints nothing and exits 1", helpNothingExit1},
	} {
		t.Run(c.name, func(t *testing.T) {
			on, off := installersWithRashomon(t, "0.0.6", c.body)
			for _, r := range []struct {
				list string
				run  installRun
			}{{"install directory on PATH", on}, {"install directory off PATH", off}} {
				verbs := nextVerbs(r.run.out)
				if slices.Contains(verbs, "demo") || strings.Contains(r.run.out, "rashomon demo") {
					t.Errorf("%s: the installer offers rashomon demo although the binary has no such command:\n%s",
						r.list, r.run.out)
				}
				if !slices.Contains(verbs, "watch") {
					t.Errorf("%s: the closing list lost rashomon watch (commands %v):\n%s", r.list, verbs, r.run.out)
				}
			}
		})
	}
}

// TestInstall_OffersTheOptionalStepsTheReleaseHas: `rashomon edit-marks on` and
// `rashomon graph index` are printed once in each closing list, after watch,
// when the placed rashomon lists them, each on its own; a release that lists
// neither is offered neither. Break: print them without reading the usage text,
// or leave them out of one list.
func TestInstall_OffersTheOptionalStepsTheReleaseHas(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" || runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		t.Skip("install.sh installs on macOS and Linux, amd64 and arm64")
	}
	const marks, index = "    rashomon edit-marks on ", "    rashomon graph index "
	usage := func(rows ...string) string {
		return "#!/bin/sh\nprintf '%s\\n' 'usage: rashomon <command>' '  rashomon watch               install the recorders' '" +
			strings.Join(rows, "' '") + "'\n"
	}
	const marksRow, indexRow = "  rashomon edit-marks [on|off] [--user]", "  rashomon graph index [DIR]     build the index"
	for _, c := range []struct {
		name, body string
		want, not  []string
	}{
		{"both", usage(marksRow, indexRow), []string{marks, index}, nil},
		{"edit-marks alone", usage(marksRow, "  rashomon graph view            no index here"), []string{marks}, []string{index}},
		{"graph index alone", usage(indexRow), []string{index}, []string{marks}},
		{"neither", helpWithoutDemo, nil, []string{marks, index}},
	} {
		t.Run(c.name, func(t *testing.T) {
			on, off := installersWithRashomon(t, "0.0.7", c.body)
			for list, out := range map[string]string{"on PATH": on.out, "off PATH": off.out} {
				watch := slices.Index(nextVerbs(out), "watch")
				for _, w := range c.want {
					verb := strings.Fields(w)[1]
					if strings.Count(out, w) != 1 || watch < 0 || slices.Index(nextVerbs(out), verb) < watch {
						t.Errorf("%s: want %q once, after watch:\n%s", list, w, out)
					}
				}
				for _, n := range c.not {
					if strings.Contains(out, n) {
						t.Errorf("%s: offers %q, which the binary does not list:\n%s", list, n, out)
					}
				}
				for l := range strings.SplitSeq(out, "\n") {
					if n := len([]rune(l)); n > 80 && (strings.HasPrefix(l, marks) || strings.HasPrefix(l, index)) {
						t.Errorf("%s: a line is %d columns, want at most 80: %q", list, n, l)
					}
				}
			}
		})
	}
}

// TestInstall_OffersOtherAgentsAndTheGoSync: both closing lists print
// `rashomon watch --agent all` when the placed rashomon's usage has a
// `watch --agent` row, and `pgraph sync . && rashomon graph index` when it has
// `graph index` and the archive carried pgraph, each once, in at most 80
// columns. A release without one is not offered it. Break: print either without
// asking, or leave it out of the lists.
func TestInstall_OffersOtherAgentsAndTheGoSync(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" || runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		t.Skip("install.sh installs on macOS and Linux, amd64 and arm64")
	}
	const agents, sync = "    rashomon watch --agent all ", "    pgraph sync . && rashomon graph index "
	const full = "#!/bin/sh\nprintf '%s\\n' '  rashomon watch [--yes]' '  rashomon watch --agent <all|claude>' '  rashomon graph index [DIR]'\n"
	alone := map[string]int64{"rashomon": 0o755}
	for _, c := range []struct {
		name, body string
		members    map[string]int64
		want       map[string]int
	}{
		{"both", full, cliWithPgraph, map[string]int{agents: 1, sync: 1}},
		{"no pgraph in the archive", full, alone, map[string]int{agents: 1, sync: 0}},
		{"an older rashomon", helpWithoutDemo, cliWithPgraph, map[string]int{agents: 0, sync: 0}},
	} {
		t.Run(c.name, func(t *testing.T) {
			release, _, _ := installReleaseWith(t, "0.0.8", c.members, map[string]string{"rashomon": c.body})
			shims := t.TempDir()
			writeShim(t, shims, "curl", curlShim)
			rest := shims + string(os.PathListSeparator) + os.Getenv("PATH")
			dir := filepath.Join(t.TempDir(), "bin")
			on, err := installerInto(t, release, "0.0.8", dir+string(os.PathListSeparator)+rest, dir)
			if err != nil {
				t.Fatalf("install.sh failed with its directory on PATH: %v\n%s", err, on.out)
			}
			off := runInstaller(t, release, "0.0.8", rest)
			for list, out := range map[string]string{"on PATH": on.out, "off PATH": off.out} {
				for line, n := range c.want {
					if got := strings.Count(out, line); got != n {
						t.Errorf("%s: %q is printed %d times, want %d:\n%s", list, line, got, n, out)
					}
				}
				for l := range strings.SplitSeq(out, "\n") {
					if n := len([]rune(l)); n > 80 && (strings.HasPrefix(l, agents) || strings.HasPrefix(l, sync)) {
						t.Errorf("%s: a line is %d columns, want at most 80: %q", list, n, l)
					}
				}
			}
		})
	}
}

// installersWithRashomon installs, twice, a release whose rashomon is the
// script body: once with the install directory on PATH, which ends in the short
// list of commands, and once with it off PATH, which ends in the longer list
// that spells the binary's full path. Both installs must succeed and leave
// rashomon alone in the install directory, so the --help run wrote nothing
// there. It returns the two runs.
func installersWithRashomon(t *testing.T, version, body string) (onPath, offPath installRun) {
	t.Helper()
	release, _, _ := installReleaseWith(t, version, map[string]int64{"rashomon": 0o755},
		map[string]string{"rashomon": body})
	shims := t.TempDir()
	writeShim(t, shims, "curl", curlShim)
	rest := shims + string(os.PathListSeparator) + os.Getenv("PATH")

	dir := filepath.Join(t.TempDir(), "bin")
	onPath, err := installerInto(t, release, version, dir+string(os.PathListSeparator)+rest, dir)
	if err != nil {
		t.Fatalf("install.sh failed with its directory on PATH: %v\n%s", err, onPath.out)
	}
	offPath = runInstaller(t, release, version, rest)
	for _, run := range []installRun{onPath, offPath} {
		if !slices.Equal(run.placed, []string{"rashomon"}) {
			t.Errorf("install dir holds %v, want only rashomon:\n%s", run.placed, run.out)
		}
	}
	return onPath, offPath
}

// nextVerbs lists, in order, the verb of every line of the installer's output
// that is a rashomon command: indented four spaces, with the program as its
// first word, as a bare name or as a full path, quoted or not. A comment under
// a command is indented further, and a line about anything else (claude, the
// PATH lines) does not name the program.
func nextVerbs(out string) []string {
	var verbs []string
	for _, l := range strings.Split(out, "\n") {
		if !strings.HasPrefix(l, "    ") || strings.HasPrefix(l, "     ") {
			continue
		}
		if f := strings.Fields(l); len(f) >= 2 && path.Base(strings.Trim(f[0], `"`)) == "rashomon" {
			verbs = append(verbs, f[1])
		}
	}
	return verbs
}

// installRelease writes a release of version for this machine into a new
// directory: the CLI's archive holding members (name to file mode), a proxy
// archive the installer must never ask for, and checksums.txt naming both.
func installRelease(t *testing.T, version string, members map[string]int64) (release, cli, proxy string) {
	t.Helper()
	return installReleaseWith(t, version, members, nil)
}

// installReleaseWith is installRelease with the CLI archive's members given
// bodies of their own, by member name; a member with no entry holds the
// default script, which prints nothing and exits 0.
func installReleaseWith(t *testing.T, version string, members map[string]int64, bodies map[string]string) (release, cli, proxy string) {
	t.Helper()
	release = t.TempDir()
	cli = fmt.Sprintf("rashomon_%s_%s_%s.tar.gz", version, runtime.GOOS, runtime.GOARCH)
	proxy = fmt.Sprintf("altrace_%s_%s_%s.tar.gz", version, runtime.GOOS, runtime.GOARCH)
	var sums strings.Builder
	for name, files := range map[string]map[string]int64{cli: members, proxy: {"altrace": 0o755}} {
		var own map[string]string
		if name == cli {
			own = bodies
		}
		sum := writeArchiveBodies(t, filepath.Join(release, name), files, own)
		fmt.Fprintf(&sums, "%s  %s\n", sum, name)
	}
	if err := os.WriteFile(filepath.Join(release, "checksums.txt"), []byte(sums.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	return release, cli, proxy
}

// TestInstall_TheLatestReleaseNeedsNoAPI (INSTALL-NOTOOLCHAIN1): with no
// RASHOMON_VERSION, the path a stranger takes, the installer reads the
// latest release's checksums.txt from the release host and takes the
// version from the archive it names, under both fetchers. It never asks
// api.github.com, which allows 60 unauthenticated requests an hour per
// address: a shared office address on launch day would leave strangers
// with no install. Break: resolve the tag through the API again.
func TestInstall_TheLatestReleaseNeedsNoAPI(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" || runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		t.Skip("install.sh installs on macOS and Linux, amd64 and arm64")
	}
	release, cli, proxy := installRelease(t, "0.0.2", cliWithPgraph)
	shims := t.TempDir()
	writeShim(t, shims, "curl", curlShim)
	run := runInstaller(t, release, "", shims+string(os.PathListSeparator)+os.Getenv("PATH"))
	assertPlaced(t, run, cli, proxy, "pgraph", "rashomon")
	want := []string{"https://github.com/altrace-ai/rashomon/releases/latest/download/checksums.txt",
		"https://release.invalid/download/v0.0.2/" + cli}
	for _, w := range want {
		if !slices.Contains(run.requested, w) {
			t.Errorf("the installer never asked for %s:\n%s", w, strings.Join(run.requested, "\n"))
		}
	}
	for _, u := range run.requested {
		if strings.Contains(u, "api.github.com") {
			t.Errorf("the installer asked the API, %s", u)
		}
	}
}

// TestInstall_FailuresSayWhatToDoWithoutGo (INSTALL-NOTOOLCHAIN1): a latest
// release the installer cannot read names a tag to set, never a toolchain
// to install; and Windows (Git Bash, MSYS, Cygwin) is told it is not
// supported yet and pointed at WSL, never that the release ships no Windows
// archive, which it does. Every line fits 80 columns. Break: suggest
// `go install` again, or let any uname outside macOS and Linux read alike.
func TestInstall_FailuresSayWhatToDoWithoutGo(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("install.sh runs under a POSIX sh")
	}
	empty := t.TempDir()
	for _, c := range []struct {
		name, uname string
		want, not   []string
	}{
		{"no latest release readable", "", []string{"RASHOMON_VERSION=<tag>", "github.com/altrace-ai/rashomon/releases"},
			[]string{"go install"}},
		{"Git Bash", "MINGW64_NT-10.0-22631", []string{"Windows is not supported yet", "WSL"},
			[]string{"this release ships macOS and Linux"}},
		{"Cygwin", "CYGWIN_NT-10.0-22631", []string{"Windows is not supported yet", "WSL"}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			shims := t.TempDir()
			writeShim(t, shims, "curl", curlShim)
			if c.uname != "" {
				writeShim(t, shims, "uname", "#!/bin/sh\ncase \"$1\" in -s) echo "+c.uname+" ;; *) echo x86_64 ;; esac\n")
			}
			run, err := installer(t, empty, "", shims+string(os.PathListSeparator)+os.Getenv("PATH"))
			if err == nil {
				t.Fatalf("install.sh succeeded with nothing to install:\n%s", run.out)
			}
			for _, w := range c.want {
				if !strings.Contains(run.out, w) {
					t.Errorf("the installer's output does not say %q:\n%s", w, run.out)
				}
			}
			for _, n := range c.not {
				if strings.Contains(run.out, n) {
					t.Errorf("the installer's output says %q:\n%s", n, run.out)
				}
			}
			for _, l := range strings.Split(run.out, "\n") {
				if n := len([]rune(l)); n > 80 {
					t.Errorf("a line is %d columns, want at most 80: %q", n, l)
				}
			}
		})
	}
}

// installRun is what one installer run left behind.
type installRun struct {
	out       string   // stdout and stderr together
	placed    []string // names in the install directory
	requested []string // every URL the stand-in fetcher was asked for
}

// runInstaller runs install.sh against the local release with the given PATH.
func runInstaller(t *testing.T, release, version, pathEnv string) installRun {
	t.Helper()
	run, err := installer(t, release, version, pathEnv)
	if err != nil {
		t.Fatalf("install.sh failed: %v\n%s", err, run.out)
	}
	return run
}

// installer is runInstaller that hands back the installer's failure. An
// empty version leaves RASHOMON_VERSION unset, the path a stranger takes.
func installer(t *testing.T, release, version, pathEnv string) (installRun, error) {
	t.Helper()
	return installerInto(t, release, version, pathEnv, filepath.Join(t.TempDir(), "bin"))
}

// installerInto is installer with the install directory chosen by the caller,
// for a test that must put that directory on PATH before the run.
func installerInto(t *testing.T, release, version, pathEnv, installDir string) (installRun, error) {
	t.Helper()
	log := filepath.Join(t.TempDir(), "requests.log")

	cmd := exec.Command("sh", filepath.Join(moduleRoot, "install.sh"))
	cmd.Env = append(os.Environ(),
		"PATH="+pathEnv,
		"HOME="+t.TempDir(),
		"RASHOMON_VERSION=",
		"RASHOMON_BASE_URL=https://release.invalid/download",
		"RASHOMON_INSTALL_DIR="+installDir,
		"SHIM_RELEASE="+release,
		"SHIM_LOG="+log,
	)
	if version != "" {
		cmd.Env = append(cmd.Env, "RASHOMON_VERSION=v"+version)
	}
	out, runErr := cmd.CombinedOutput()
	run := installRun{out: string(out)}
	// Read even after a failure: what a failed install leaves is the point
	// of TestInstall_AFailedCopyLeavesNothingStaged. A failure before mkdir
	// leaves no directory, which reads as nothing placed.
	entries, err := os.ReadDir(installDir)
	if err != nil && (runErr == nil || !os.IsNotExist(err)) {
		t.Fatal(err)
	}
	for _, e := range entries {
		run.placed = append(run.placed, e.Name())
	}
	if runErr != nil {
		return run, runErr
	}
	requested, err := os.ReadFile(log)
	if err != nil {
		t.Fatalf("the stand-in fetcher logged nothing, so it was not the one used: %v\n%s", err, out)
	}
	run.requested = strings.Fields(string(requested))
	return run, nil
}

// assertPlaced holds one run to the alpha's installer contract: the install
// directory holds exactly want, in name order (a temporary name left behind
// is caught too), and only the CLI archive and checksums.txt were fetched.
func assertPlaced(t *testing.T, run installRun, cli, proxy string, want ...string) {
	t.Helper()
	if !slices.Equal(run.placed, want) {
		t.Errorf("install dir holds %v, want %v", run.placed, want)
	}

	// By NAME, never by the substring "altrace": the release repository's own
	// slug contains it, so a URL-wide substring match fails on a correct
	// installer the day a test stops overriding the base URL. And by an
	// allowlist as well as by the one name, so a proxy fetched under any
	// other name is caught too.
	var sawCLI bool
	for _, u := range run.requested {
		switch name := path.Base(u); name {
		case cli:
			sawCLI = true
		case "checksums.txt":
		case proxy:
			t.Errorf("the installer asked for the proxy's archive %s although the alpha never "+
				"fetches it:\n%s", proxy, strings.Join(run.requested, "\n"))
		default:
			t.Errorf("the installer asked for %s, which is neither the CLI archive nor the "+
				"checksums:\n%s", name, strings.Join(run.requested, "\n"))
		}
	}
	if !sawCLI {
		t.Errorf("the installer never asked for %s; the stand-in fetcher was not the one used:\n%s",
			cli, strings.Join(run.requested, "\n"))
	}

	if m := removedCommandMentions(run.out); len(m) > 0 {
		t.Errorf("the installer's closing lines point at commands that no longer exist %q:\n%s", m, run.out)
	}
	if !strings.Contains(run.out, alphaClosing) {
		t.Errorf("the installer does not say %q, so a new user is not told what the alpha "+
			"leaves out:\n%s", alphaClosing, run.out)
	}
}

// writeShim writes an executable stand-in named name into dir.
func writeShim(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
}

// writeArchive writes a .tar.gz holding one small script per member, each
// with its mode, in name order, and returns the archive's SHA-256, as a
// release's checksums.txt lists it.
func writeArchive(t *testing.T, dest string, members map[string]int64) string {
	t.Helper()
	return writeArchiveBodies(t, dest, members, nil)
}

// writeArchiveBodies is writeArchive with a body of its own for each member
// that bodies names. A member it does not name holds the default script.
func writeArchiveBodies(t *testing.T, dest string, members map[string]int64, bodies map[string]string) string {
	t.Helper()
	f, err := os.Create(dest)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	for _, name := range slices.Sorted(maps.Keys(members)) {
		body := []byte("#!/bin/sh\nexit 0\n")
		if own, ok := bodies[name]; ok {
			body = []byte(own)
		}
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: members[name], Size: int64(len(body))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []interface{ Close() error }{tw, gz, f} {
		if err := c.Close(); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// shQuote wraps a path for the POSIX shell the child command is handed to. It
// came from the env test, which retired with the proxy era; the installer test
// is its one remaining user.
func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// removedCommandMentions lists the proxy-era commands a text still names. They
// went with the proxy era, and the one place a new user reads first must not
// send them to a command that answers "unknown command".
func removedCommandMentions(text string) []string {
	var out []string
	for _, m := range []string{"rashomon env", "rashomon run", "--proxy-store"} {
		if strings.Contains(text, m) {
			out = append(out, m)
		}
	}
	return out
}
