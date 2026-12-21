package acceptance

// A command refuses an argument it does not know, and does nothing else.
//
// watch, pause, resume, status and version once dropped whatever followed
// them, so the first thing a person types to learn what a command does ran
// the command: `rashomon watch --help` wrote eight hook entries into
// settings.json and minted a store, `pause --help` paused recording, `resume
// --help` resumed it, and `status --help` printed the status. The commands
// that take flags -- detach, report, digest, forget, spend -- already refused
// an argument they did not know with "unknown argument" and exit 1, and these
// now answer the same way.
//
// No command takes --help as an argument. `rashomon COMMAND --help` and
// `-h` are answered before the command is reached, with that command's own
// entry of the usage screen, so the command never receives the flag and cannot
// act on it however it parses its arguments. A command with no entry on the
// usage screen, and learn, which keeps its own arguments, still refuse it.
// TestArguments_EveryListedCommandAnswersHelp holds that to the README's short
// table, the full table in docs/REFERENCE.md and the usage screen themselves,
// so a command added to any of them inherits the rule, and shows the answer
// writes nothing: on a clean machine, where a missing settings file stays
// missing, and on a watched one.

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// strayArguments are what each command is tried with: arguments nobody
// defined, shaped like a flag and not. The help request is not among them: it
// is answered, not refused (TestArguments_EveryListedCommandAnswersHelp).
var strayArguments = [][]string{{"--not-a-flag"}, {"now"}}

// refusesStrayArguments runs cmd once per stray argument on the machine e
// already is, and fails unless every run exits 1, names the argument it
// refused, prints nothing on stdout, and leaves the store and the settings
// file exactly as they were -- the whole of what any of these commands could
// change. That comparison is a measurement only if the command, run plainly,
// would have changed something; each caller shows so afterwards, on the same
// machine.
func refusesStrayArguments(t *testing.T, e *env, cmd string) {
	t.Helper()
	for _, stray := range strayArguments {
		args := append([]string{cmd}, stray...)
		storeBefore, settingsBefore := walkStore(t, e.home), e.settingsBytes()

		res := e.run("", nil, args...)

		if res.exitCode != 1 {
			t.Errorf("rashomon %s: exit %d, want 1", strings.Join(args, " "), res.exitCode)
		}
		if want := "unknown argument " + strconv.Quote(stray[0]); !strings.Contains(res.stderr, want) {
			t.Errorf("rashomon %s: stderr does not say %s: %q", strings.Join(args, " "), want, res.stderr)
		}
		if res.stdout != "" {
			t.Errorf("rashomon %s printed on stdout, as though it ran:\n%s", strings.Join(args, " "), res.stdout)
		}
		if !reflect.DeepEqual(walkStore(t, e.home), storeBefore) {
			t.Errorf("rashomon %s changed the store", strings.Join(args, " "))
		}
		if !bytes.Equal(e.settingsBytes(), settingsBefore) {
			t.Errorf("rashomon %s changed %s:\n%s", strings.Join(args, " "), e.settingsPath(), e.settingsBytes())
		}
	}
}

// TestArguments_WatchInstallsNothingWhenGivenOne: on a clean machine no stray
// argument writes a settings file or a store. Plain watch, on the same
// machine, then writes both.
func TestArguments_WatchInstallsNothingWhenGivenOne(t *testing.T) {
	e := newEnv(t)
	refusesStrayArguments(t, e, "watch")

	if res := e.watch(); res.exitCode != 0 {
		t.Fatalf("premise: plain watch: exit %d, stderr %q", res.exitCode, res.stderr)
	}
	if e.settingsBytes() == nil || len(walkStore(t, e.home)) <= 1 {
		t.Fatal("premise: plain watch wrote no settings file or no store, so the absence above proves nothing")
	}
}

// TestArguments_PauseDoesNotPauseWhenGivenOne runs on a watched machine, so a
// pause would leave both of its traces: the marker every hook reads, and the
// zero-width gap record. Plain pause then leaves them.
func TestArguments_PauseDoesNotPauseWhenGivenOne(t *testing.T) {
	e := newEnv(t)
	if res := e.watch(); res.exitCode != 0 {
		t.Fatalf("watch: exit %d, stderr %q", res.exitCode, res.stderr)
	}
	refusesStrayArguments(t, e, "pause")
	if _, err := os.Stat(filepath.Join(e.home, "pause")); err == nil {
		t.Error("recording is paused after pause was given only arguments it does not know")
	}

	before := walkStore(t, e.home)
	if res := e.pause(); res.exitCode != 0 {
		t.Fatalf("premise: plain pause: exit %d, stderr %q", res.exitCode, res.stderr)
	}
	if reflect.DeepEqual(walkStore(t, e.home), before) {
		t.Fatal("premise: plain pause changed nothing in the store either, so the comparison above proves nothing")
	}
}

// TestArguments_ResumeDoesNotResumeWhenGivenOne runs on a watched, paused
// machine: no stray argument lifts the pause or closes its window with a gap
// record. Plain resume then does both.
func TestArguments_ResumeDoesNotResumeWhenGivenOne(t *testing.T) {
	e := newEnv(t)
	if res := e.watch(); res.exitCode != 0 {
		t.Fatalf("watch: exit %d, stderr %q", res.exitCode, res.stderr)
	}
	if res := e.pause(); res.exitCode != 0 {
		t.Fatalf("pause: exit %d, stderr %q", res.exitCode, res.stderr)
	}
	refusesStrayArguments(t, e, "resume")
	if _, err := os.Stat(filepath.Join(e.home, "pause")); err != nil {
		t.Errorf("recording is no longer paused after resume was given only arguments it does not know (stat: %v)", err)
	}

	before := walkStore(t, e.home)
	if res := e.resume(); res.exitCode != 0 {
		t.Fatalf("premise: plain resume: exit %d, stderr %q", res.exitCode, res.stderr)
	}
	if reflect.DeepEqual(walkStore(t, e.home), before) {
		t.Fatal("premise: plain resume changed nothing in the store either, so the comparison above proves nothing")
	}
}

// TestArguments_StatusPrintsNoStatusWhenGivenOne: status writes nothing
// whatever it is given, so the output is where running anyway would show.
// Plain status then prints it.
func TestArguments_StatusPrintsNoStatusWhenGivenOne(t *testing.T) {
	e := newEnv(t)
	refusesStrayArguments(t, e, "status")

	res := e.status()
	if res.exitCode != 0 || !strings.Contains(res.stdout, "store: "+e.home) {
		t.Fatalf("premise: plain status: exit %d, stdout %q, stderr %q", res.exitCode, res.stdout, res.stderr)
	}
}

// TestArguments_VersionPrintsNoVersionWhenGivenOne, in all three spellings:
// `version --json` printing plain text would be a flag silently dropped,
// which is what every other command refuses to do.
func TestArguments_VersionPrintsNoVersionWhenGivenOne(t *testing.T) {
	for _, spelling := range []string{"version", "--version", "-v"} {
		t.Run(spelling, func(t *testing.T) {
			e := newEnv(t)
			refusesStrayArguments(t, e, spelling)

			res := e.run("", nil, spelling)
			if res.exitCode != 0 || strings.TrimSpace(res.stdout) == "" {
				t.Fatalf("premise: plain %s: exit %d, stdout %q, stderr %q", spelling, res.exitCode, res.stdout, res.stderr)
			}
		})
	}
}

// readmeTableCommand is a command named in the first cell of a command-table
// row, in README.md or docs/REFERENCE.md; usageCommand one the usage screen
// offers a person.
var (
	readmeTableCommand = regexp.MustCompile("`rashomon ([a-z]+)")
	usageCommand       = regexp.MustCompile(`^  rashomon ([a-z]+)`)
)

// listedCommands is every command the README's short table, the full table in
// docs/REFERENCE.md or the usage screen offers a person, read from the three
// texts rather than restated here. The usage screen's own "invoked by Claude
// Code" section ends the read: those entries always exit 0, whatever they are
// given, because a hook that exits non-zero is rendered as an error in the
// user's session.
func listedCommands(t *testing.T) []string {
	t.Helper()
	seen := map[string]bool{}

	for _, tableFile := range []string{"README.md", filepath.Join("docs", "REFERENCE.md")} {
		table, err := os.ReadFile(filepath.Join(moduleRoot, tableFile))
		if err != nil {
			t.Fatalf("reading %s: %v", tableFile, err)
		}
		for _, line := range strings.Split(string(table), "\n") {
			if !strings.HasPrefix(line, "| `rashomon ") {
				continue
			}
			firstCell, _, _ := strings.Cut(strings.TrimPrefix(line, "| "), " | ")
			for _, m := range readmeTableCommand.FindAllStringSubmatch(firstCell, -1) {
				seen[m[1]] = true
			}
		}
	}

	e := newEnv(t)
	res := e.run("", nil, "--help")
	if res.exitCode != 0 {
		t.Fatalf("rashomon --help: exit %d, stderr %q", res.exitCode, res.stderr)
	}
	for _, line := range strings.Split(res.stdout, "\n") {
		if strings.HasPrefix(line, "invoked by Claude Code") {
			break
		}
		if m := usageCommand.FindStringSubmatch(line); m != nil {
			seen[m[1]] = true
		}
	}

	var out []string
	for c := range seen {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

// usageScreenCommands is the commands the usage screen offers a person, read
// from `rashomon --help` itself.
func usageScreenCommands(t *testing.T) map[string]bool {
	t.Helper()
	res := newEnv(t).run("", nil, "--help")
	if res.exitCode != 0 {
		t.Fatalf("rashomon --help: exit %d, stderr %q", res.exitCode, res.stderr)
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(res.stdout, "\n") {
		if strings.HasPrefix(line, "invoked by Claude Code") {
			break
		}
		if m := usageCommand.FindStringSubmatch(line); m != nil {
			seen[m[1]] = true
		}
	}
	return seen
}

// answersHelp runs `cmd help` on the machine e already is and fails unless it
// exits 0, prints that command's entry of the usage screen and no other's,
// says nothing on stderr, and leaves the store and the settings file exactly
// as they were. A settings file that was missing must still be missing: the
// bug this guards wrote one.
func answersHelp(t *testing.T, e *env, cmd, help string) {
	t.Helper()
	storeBefore, settingsBefore := walkStore(t, e.home), e.settingsBytes()

	res := e.run("", nil, cmd, help)

	if res.exitCode != 0 {
		t.Errorf("rashomon %s %s: exit %d, want 0 (stderr %q)", cmd, help, res.exitCode, res.stderr)
	}
	if res.stderr != "" {
		t.Errorf("rashomon %s %s: stderr %q, want nothing", cmd, help, res.stderr)
	}
	if !strings.HasPrefix(res.stdout, "  rashomon "+cmd+" ") {
		t.Errorf("rashomon %s %s: stdout does not open with the %s entry of the usage screen:\n%s", cmd, help, cmd, res.stdout)
	}
	for _, line := range strings.Split(res.stdout, "\n") {
		if m := usageCommand.FindStringSubmatch(line); m != nil && m[1] != cmd {
			t.Errorf("rashomon %s %s printed another command's entry: %q", cmd, help, line)
		}
	}
	if !strings.HasSuffix(res.stdout, "\nrashomon --help lists every command.\n") {
		t.Errorf("rashomon %s %s: stdout does not end by saying where the rest is:\n%s", cmd, help, res.stdout)
	}
	if !reflect.DeepEqual(walkStore(t, e.home), storeBefore) {
		t.Errorf("rashomon %s %s changed the store", cmd, help)
	}
	settingsAfter := e.settingsBytes()
	if (settingsAfter == nil) != (settingsBefore == nil) || !bytes.Equal(settingsAfter, settingsBefore) {
		t.Errorf("rashomon %s %s changed %s: before %q, after %q", cmd, help, e.settingsPath(), settingsBefore, settingsAfter)
	}
}

// TestArguments_EveryListedCommandAnswersHelp holds the answer to every
// command the usage screen lists: `rashomon COMMAND --help` and `-h` print the
// command's entry, exit 0 and write nothing. It runs on a clean machine, where
// `watch --help` would have written a settings file and a store, and on a
// watched one, where `pause --help` would have paused recording. A command the
// README's short table or the full table in docs/REFERENCE.md lists that the
// usage screen does not, and learn, keep refusing the flag like any argument
// they do not know.
func TestArguments_EveryListedCommandAnswersHelp(t *testing.T) {
	cmds := listedCommands(t)
	onScreen := usageScreenCommands(t)
	// The read first, both ways: a parse that found nothing would make every
	// assertion below pass, and one that reached the hook-invoked section
	// would demand an answer those entries must never give.
	for _, want := range []string{"watch", "detach", "pause", "resume", "status", "report", "digest", "spend", "forget", "version"} {
		if !slices.Contains(cmds, want) || !onScreen[want] {
			t.Errorf("the README and reference tables and the usage screen no longer list %q (read %v), so this test no longer covers it", want, cmds)
		}
	}
	for _, never := range []string{"hook", "post", "probe", "recap", "env", "run"} {
		if slices.Contains(cmds, never) {
			t.Errorf("listed commands include %q, which is not offered to a person (read %v)", never, cmds)
		}
	}
	if !slices.Contains(cmds, "learn") {
		t.Errorf("learn is no longer listed (read %v), so the row that keeps it refusing no longer runs", cmds)
	}

	for _, cmd := range cmds {
		answered := onScreen[cmd] && cmd != "learn"
		for _, help := range []string{"--help", "-h"} {
			t.Run(cmd+" "+help, func(t *testing.T) {
				e := newEnv(t)
				if answered {
					answersHelp(t, e, cmd, help)
					return
				}
				res := e.run("", nil, cmd, help)
				if res.exitCode != 1 || res.stdout != "" {
					t.Errorf("rashomon %s %s: exit %d, stdout %q; want exit 1 and nothing on stdout", cmd, help, res.exitCode, res.stdout)
				}
				if want := "rashomon: unknown argument " + strconv.Quote(help) + "\n"; res.stderr != want {
					t.Errorf("rashomon %s %s: stderr %q, want %q", cmd, help, res.stderr, want)
				}
			})
		}
		if answered {
			t.Run(cmd+" --help on a watched machine", func(t *testing.T) {
				e := newEnv(t)
				if res := e.watch(); res.exitCode != 0 {
					t.Fatalf("watch: exit %d, stderr %q", res.exitCode, res.stderr)
				}
				answersHelp(t, e, cmd, "--help")
			})
		}
	}
}
