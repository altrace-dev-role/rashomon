package acceptance

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

// `rashomon demo` plays the example from the binary alone, in a
// scratch directory, and prints the catch (built from scripts/demo1.sh). These tests hold what a person who types it is promised:
// the replay is the one the script makes through real shells, nothing of
// theirs is touched, the screen is short, and every command it prints works
// as typed.

// The verb's own two header lines. The script's say each hook line was "run
// as installed" and that watch's screen "went to a log": true of a shell and a
// log file, false of a replay inside one process, which has neither. Every
// other line is the script's, byte for byte, which is the whole claim.
const (
	demoHeader = "rashomon demo: one example session, three turns, each installed hook line replayed here."
	demoSetup  = "setup: rashomon watch --yes (exit 0; its screen is left out here)"
)

// demoVerb runs `rashomon demo ARGS` on the machine e is, with TMPDIR under the
// test's own so the scratch directory the verb makes, and must remove, can be
// looked for. extraEnv follows TMPDIR and wins over it.
func demoVerb(t *testing.T, e *env, extraEnv []string, args ...string) (res result, tmp string) {
	t.Helper()
	tmp = t.TempDir()
	res = e.run("", append([]string{"TMPDIR=" + tmp}, extraEnv...), append([]string{"demo"}, args...)...)
	return res, tmp
}

// demoFull is what `rashomon demo --full` prints, failing the test if it does
// not exit 0 with nothing on stderr.
func demoFull(t *testing.T) string {
	t.Helper()
	res, _ := demoVerb(t, newEnv(t), nil, "--full")
	if res.exitCode != 0 || res.stderr != "" {
		t.Fatalf("rashomon demo --full: exit %d, stderr %q\nstdout:\n%s", res.exitCode, res.stderr, res.stdout)
	}
	return res.stdout
}

// demoScript is scripts/demo1.sh's output against the suite's binary: the same
// session through real shells and real child processes, which is the one
// reading of "as Claude Code runs it" the verb must equal. The script seals its
// own environment (env -i), so only TMPDIR is set.
func demoScript(t *testing.T) []string {
	t.Helper()
	cmd := exec.Command("bash", filepath.Join(moduleRoot, "scripts", "demo1.sh"), rashomonBin)
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(), "TMPDIR="+t.TempDir())
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("demo1.sh: %v\nstderr:\n%s", err, stderr.String())
	}
	return strings.Split(string(out), "\n")
}

// TestDEMO2_FullReplayEqualsTheShellReplay: `rashomon demo --full` prints what
// scripts/demo1.sh prints, every line but the two the verb words for itself,
// and those two are pinned here. The script is the independent reader: it
// pipes each payload through `sh -c` into the line watch installed, from the
// project directory, as Claude Code does. The verb makes no shell and starts no
// process (the binary may not, TestTRU40), so it calls the entry each installed
// line names. Equal output is the proof that the two reach the same place.
func TestDEMO2_FullReplayEqualsTheShellReplay(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("demo1.sh is a bash script for macOS and Linux")
	}
	got := strings.Split(demoFull(t), "\n")
	want := demoScript(t)
	if len(want) < 4 {
		t.Fatalf("demo1.sh printed %d lines, too few to hold the header", len(want))
	}
	want[0], want[3] = demoHeader, demoSetup
	for i := range max(len(got), len(want)) {
		var gl, wl string
		if i < len(got) {
			gl = got[i]
		}
		if i < len(want) {
			wl = want[i]
		}
		if gl != wl || i >= len(got) || i >= len(want) {
			t.Fatalf("line %d moved:\n got %q\nwant %q\nwhole output:\n%s", i+1, gl, wl, strings.Join(got, "\n"))
		}
	}
}

// TestDEMO2_TouchesNothingOfTheirs: the verb reads and writes nothing of the
// person's: not their store, not their Claude Code settings, not their home
// folder, not the directory they ran it from, and the scratch directory is
// gone when it ends. It is run with CLAUDECODE set, as an agent's shell or a
// `!` line has it: the verb's own environment is sealed, its configuration
// directory is the scratch one, and watch there can write only scratch files.
func TestDEMO2_TouchesNothingOfTheirs(t *testing.T) {
	e := newEnv(t)
	e.fakeHome = t.TempDir()
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(e.configDir, "settings.json"), "{\"theme\": \"dark\"}\n")
	write(filepath.Join(e.fakeHome, ".claude", "settings.json"), "{\"theme\": \"light\"}\n")
	write(filepath.Join(e.cwd, "notes.txt"), "mine\n")

	dirs := []string{e.home, e.configDir, e.fakeHome, e.cwd}
	before := make([]any, len(dirs))
	for i, d := range dirs {
		before[i] = walkStore(t, d)
	}

	res, tmp := demoVerb(t, e, []string{"CLAUDECODE=1"})

	if res.exitCode != 0 || res.stderr != "" {
		t.Fatalf("rashomon demo: exit %d, stderr %q\nstdout:\n%s", res.exitCode, res.stderr, res.stdout)
	}
	for i, d := range dirs {
		if !reflect.DeepEqual(walkStore(t, d), before[i]) {
			t.Errorf("rashomon demo changed %s", d)
		}
	}
	left, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range left {
		t.Errorf("rashomon demo left %s in TMPDIR", filepath.Join(tmp, f.Name()))
	}

	// --page writes two files, into the directory the person names and
	// nowhere else: the pages are made while the environment is still the
	// scratch tree's, so the code that makes them is answered with the scratch
	// home and reads nothing of the person's. Neither page names a directory
	// of theirs.
	pageDir := filepath.Join(t.TempDir(), "pages")
	res, tmp = demoVerb(t, e, []string{"CLAUDECODE=1"}, "--page", pageDir)
	if res.exitCode != 0 || res.stderr != "" {
		t.Fatalf("rashomon demo --page: exit %d, stderr %q\nstdout:\n%s", res.exitCode, res.stderr, res.stdout)
	}
	for i, d := range dirs {
		if !reflect.DeepEqual(walkStore(t, d), before[i]) {
			t.Errorf("rashomon demo --page changed %s", d)
		}
	}
	if left, err = os.ReadDir(tmp); err != nil {
		t.Fatal(err)
	}
	for _, f := range left {
		t.Errorf("rashomon demo --page left %s in TMPDIR", filepath.Join(tmp, f.Name()))
	}
	wrote, err := os.ReadDir(pageDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(wrote) != 2 || wrote[0].Name() != "rashomon-graph.html" || wrote[1].Name() != "rashomon-xray.html" {
		t.Errorf("rashomon demo --page wrote %d files into the directory named, want the two pages: %v", len(wrote), wrote)
	}
	for _, f := range wrote {
		page, err := os.ReadFile(filepath.Join(pageDir, f.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for _, theirs := range []string{e.fakeHome, e.home, e.configDir, e.cwd, tmp} {
			if strings.Contains(string(page), theirs) {
				t.Errorf("%s names %s, a directory of the person's", f.Name(), theirs)
			}
		}
	}
}

// TestDEMO2_ScratchFailureIsSaidAndWritesNothing: with no directory to make
// the scratch one in, the verb says so, exits 1 and prints nothing on stdout:
// the half of a replay is not a result.
func TestDEMO2_ScratchFailureIsSaidAndWritesNothing(t *testing.T) {
	e := newEnv(t)
	missing := filepath.Join(t.TempDir(), "no-such-directory")

	res, _ := demoVerb(t, e, []string{"TMPDIR=" + missing})

	if res.exitCode != 1 || res.stdout != "" {
		t.Errorf("rashomon demo with no TMPDIR to use: exit %d, stdout %q; want exit 1 and nothing on stdout", res.exitCode, res.stdout)
	}
	if !strings.HasPrefix(res.stderr, "rashomon: demo: ") || !strings.Contains(res.stderr, "scratch") {
		t.Errorf("rashomon demo with no TMPDIR to use: stderr %q does not say it could not make a scratch directory", res.stderr)
	}
}

// demoStopCatch is the first line of what rashomon printed at the Stop that
// followed the claim "All 42 tests pass.", read from the full replay: the
// verb's short screen shows the product's own line, whatever header it wears,
// and this test finds the line in the replay rather than restating it.
func demoStopCatch(t *testing.T, full string) string {
	t.Helper()
	lines := strings.Split(full, "\n")
	for i, l := range lines {
		if l == `  Stop: "All 42 tests pass."` && i+1 < len(lines) {
			return strings.TrimPrefix(lines[i+1], "      ")
		}
	}
	t.Fatalf("the full replay has no Stop after the claim \"All 42 tests pass.\":\n%s", full)
	return ""
}

// TestDEMO2_DefaultScreenShowsTheCatch: bare `rashomon demo` prints the
// agent's claim, the line rashomon showed at that Stop (the recorded failure,
// in the product's own words), and the one command to type next. It is short,
// and it carries none of the replay's masks, which mean nothing to a person
// seeing it for the first time.
func TestDEMO2_DefaultScreenShowsTheCatch(t *testing.T) {
	catch := demoStopCatch(t, demoFull(t))

	res, _ := demoVerb(t, newEnv(t), nil)

	if res.exitCode != 0 || res.stderr != "" {
		t.Fatalf("rashomon demo: exit %d, stderr %q\nstdout:\n%s", res.exitCode, res.stderr, res.stdout)
	}
	for _, want := range []string{"All 42 tests pass.", catch, " watch\n"} {
		if !strings.Contains(res.stdout, want) {
			t.Errorf("rashomon demo does not print %q:\n%s", want, res.stdout)
		}
	}
	for _, mask := range []string{"<tmp>", "<install>", "<generated>"} {
		if strings.Contains(res.stdout, mask) {
			t.Errorf("rashomon demo prints the replay's mask %s:\n%s", mask, res.stdout)
		}
	}
	if n := len(strings.Split(strings.TrimRight(res.stdout, "\n"), "\n")); n > 20 {
		t.Errorf("rashomon demo prints %d lines, want a short screen of at most 20:\n%s", n, res.stdout)
	}
}

// TestDEMO2_EveryCommandItPrintsRunsAsTyped: each command line on the short
// screen, typed into a shell that has only /usr/bin and /bin on its PATH (an
// install that has not yet put ~/.local/bin on it), starts the program the
// person started and answers --help. A screen that said "rashomon watch" there
// would fail as typed, "command not found", on the first thing a person sees
// work. None of the commands is one that needs the scratch store the verb has
// already removed (the replay ends with `rashomon report --session demo-1`,
// which would fail for a person who typed it afterwards).
func TestDEMO2_EveryCommandItPrintsRunsAsTyped(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the screen prints commands for a POSIX shell")
	}
	e := newEnv(t)
	res, _ := demoVerb(t, e, nil)
	if res.exitCode != 0 {
		t.Fatalf("rashomon demo: exit %d, stderr %q", res.exitCode, res.stderr)
	}
	if strings.Contains(res.stdout, "--session demo-1") {
		t.Errorf("rashomon demo prints a command on the scratch session, gone when it ends:\n%s", res.stdout)
	}
	var commands []string
	for _, line := range strings.Split(res.stdout, "\n") {
		words := strings.Fields(line)
		if strings.HasPrefix(line, "  ") && len(words) > 0 && filepath.Base(strings.Trim(words[0], "'")) == "rashomon" {
			commands = append(commands, strings.TrimSpace(line))
		}
	}
	if len(commands) == 0 {
		t.Fatalf("rashomon demo prints no command to type next:\n%s", res.stdout)
	}
	for _, command := range commands {
		typed := exec.Command("sh", "-c", command+" --help")
		typed.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + t.TempDir(), "TMPDIR=" + t.TempDir()}
		if out, err := typed.CombinedOutput(); err != nil {
			t.Errorf("typing %q: %v\n%s", command, err, out)
		}
	}
}

// TestDEMO2_DoneNoteIsDelivered: the session tells the agent twice, at the
// regression in turn 1 and at the next prompt after the claim of done in turn
// 3, and the screen counts both. Claude Code puts a prompt_id on every prompt
// and Stop payload and the router counts a note against it; a payload without
// one delivers its note and counts none, which made the example session say
// "1 note given" when the agent had been told two things.
func TestDEMO2_DoneNoteIsDelivered(t *testing.T) {
	full := demoFull(t)
	var counted []string
	for _, line := range strings.Split(full, "\n") {
		if strings.Contains(line, "note") {
			counted = append(counted, line)
		}
	}
	for _, want := range []string{
		"AutoSteer: 2 notes given;",
		"notes delivered by pattern: 1 regression location, 1 record check",
	} {
		if !strings.Contains(full, want) {
			t.Errorf("rashomon demo --full has no %q; the lines that count notes:\n%s", want, strings.Join(counted, "\n"))
		}
	}
}

// TestDEMO2_NothingCallsTheExampleRecorded: the session `rashomon demo` plays is
// an example written by hand (cmd/rashomon/demo_example.go); only the line
// rashomon prints at its claim is real output. So no text a person reads on the
// way to it, or in it, says the session was recorded: the bare screen, the short
// help and the full usage, the demo's short screen, what --full prints and the installer's own
// words. "A recorded failure" stays, since that is what the record holds.
// Break: put "a recorded Claude Code session" back on the short screen.
func TestDEMO2_NothingCallsTheExampleRecorded(t *testing.T) {
	bare := newEnv(t).run("", nil)
	help := newEnv(t).run("", nil, "--help")
	full := newEnv(t).run("", nil, "help", "--all")
	short, _ := demoVerb(t, newEnv(t), nil)
	install, err := os.ReadFile(filepath.Join(moduleRoot, "install.sh"))
	if err != nil {
		t.Fatalf("install.sh: %v", err)
	}
	for _, c := range []struct{ name, text string }{
		{"rashomon", bare.stdout + bare.stderr},
		{"rashomon --help", help.stdout + help.stderr},
		{"rashomon help --all", full.stdout + full.stderr},
		{"rashomon demo", short.stdout + short.stderr},
		{"rashomon demo --full", demoFull(t)},
		{"install.sh", string(install)},
	} {
		if c.text == "" {
			t.Fatalf("%s printed nothing, so this row would pass on any words", c.name)
		}
		text := strings.ToLower(c.text)
		for _, bad := range []string{"recorded session", "recorded claude code session"} {
			if strings.Contains(text, bad) {
				t.Errorf("%s says %q, but the session is an example we wrote, not a recording", c.name, bad)
			}
		}
	}
}
