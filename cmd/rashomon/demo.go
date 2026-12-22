package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// demoUsage is `rashomon demo`'s entry of the usage screen, which is also what
// `rashomon demo --help` prints.
const demoUsage = `  rashomon demo [--full]       play a short example session in a scratch
                               directory and show the catch it makes;
                               touches nothing of yours. --full prints
                               every step of the session

`

// demoScreen is what a bare `rashomon demo` prints: the claim, the line
// rashomon showed at it, and the one command to type next. The first %s is that
// line, taken from the replay so that the screen is in the product's own words
// and follows them when they change; the second is the name this program was
// started by (typedName), so that the command is one that works as typed.
// Nothing on it is a command that needs the scratch store, which is gone by
// the time it is read.
const demoScreen = `rashomon demo: a short example session we wrote, played in a scratch
directory that is deleted afterward. It touches nothing of yours.

The agent finished its turn and said:
  "All 42 tests pass."

rashomon, reading what the session actually ran, said at that moment:
  %s

Its last test run had failed, and it had run none since editing two files.

To have rashomon watch your own sessions, type:

  %s watch

It shows you what installing would change first, and installs nothing
until you type y.
`

// cmdDemo is `rashomon demo [--full]`: the example session of scripts/demo1.sh
// replayed inside this process, in a scratch tree that is removed afterward.
// Nothing of the person's is read or written: the environment the replay runs
// in is sealed to the scratch tree (sealDemoEnv), and TestDEMO2_TouchesNothingOfTheirs
// holds that by walking the real directories before and after.
//
// A replay that fails prints nothing on stdout, whatever it got through: half a
// replay is not a result. The scratch tree is removed on every path, a panic
// included, and a failure to remove it is said only after the screen, which is
// complete by then.
func cmdDemo(args []string, stdout io.Writer) (err error) {
	full := false
	for _, a := range args {
		if a != "--full" {
			return fmt.Errorf("unknown argument %q", a)
		}
		full = true
	}
	// The name ends in a dot before its random digits for a reason the report
	// shows: a line of the replay names the project directory, and the path
	// slot that prints it refuses a tail holding a run of 20 or more characters
	// that reads as secret-shaped, a 24-character name of letters, a dash and
	// ten digits among them. It then prints ".../proj", and which line a
	// replay printed would depend on the digits. A dot ends a run, so no run
	// here reaches 20 and the name is never tested (slot.highEntropy); the
	// script's `mktemp -d rashomon-demo1.XXXXXX` has the dot for the same
	// effect.
	root, err := os.MkdirTemp("", "rashomon-demo.")
	if err != nil {
		return fmt.Errorf("demo: cannot make a scratch directory: %w", err)
	}
	defer func() {
		if rerr := os.RemoveAll(root); rerr != nil && err == nil {
			err = fmt.Errorf("demo: cannot remove the scratch directory %s: %w", root, rerr)
		}
	}()
	res, err := replayIn(root)
	if err != nil {
		return err
	}
	if full {
		_, err = io.WriteString(stdout, res.full)
	} else {
		_, err = fmt.Fprintf(stdout, demoScreen, res.catch, typedName(os.Args[0]))
	}
	return err
}

// typedName is the word a person types to run this program again: the name it
// was started by, quoted for a shell when it holds anything a shell reads. It is
// not always "rashomon". The install script puts the binary in ~/.local/bin
// before that directory is on PATH, so the first command it prints is a full
// path, and a screen that then said "rashomon watch" would print a command that
// fails as typed ("command not found") on the first thing a person sees work.
func typedName(started string) string {
	if started == "" {
		return "rashomon"
	}
	plain := true
	for _, c := range started {
		letter := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
		if !letter && !strings.ContainsRune("_@%+=:,./-", c) {
			plain = false
			break
		}
	}
	if plain {
		return started
	}
	return "'" + strings.ReplaceAll(started, "'", `'\''`) + "'"
}

// replayIn seals the environment to root, replays the session and puts the
// environment back, so that the caller can remove root: a process cannot
// remove the directory it is in on Windows, and nothing should be left
// pointing into one that is about to go.
func replayIn(root string) (demoResult, error) {
	restore, err := sealDemoEnv(root)
	if err != nil {
		return demoResult{}, err
	}
	defer restore()
	return replayDemo(root)
}

// sealDemoEnv is the script's `env -i` for a process that cannot start a fresh
// one: the environment is cleared down to what finding a program and a
// temporary directory needs, then pointed wholly into root. CLAUDECODE goes
// with the rest, on purpose: watch refuses to run inside an agent session
// (selfguard), and the watch this replay runs can write only the scratch
// files, because HOME and CLAUDE_CONFIG_DIR are the scratch's. The session it
// replays runs as Claude Code 2.1.304 (AI_AGENT and the version in every
// transcript line), the first version a note after a failed call is sent on.
//
// The returned restore puts the working directory and the whole environment
// back. It is also what an early failure here calls, so a failure leaves the
// process as it was found.
func sealDemoEnv(root string) (restore func(), err error) {
	wd, werr := os.Getwd()
	if werr != nil {
		wd = os.TempDir()
	}
	saved := os.Environ()
	var env []string
	for _, k := range []string{"PATH", "TMPDIR", "TMP", "TEMP", "SYSTEMROOT", "SystemRoot"} {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k, v)
		}
	}
	for _, d := range []string{"home", "config", "user", "proj", "transcripts"} {
		if err := os.Mkdir(filepath.Join(root, d), 0o700); err != nil {
			return nil, fmt.Errorf("demo: %w", err)
		}
	}
	user, proj, config := filepath.Join(root, "user"), filepath.Join(root, "proj"), filepath.Join(root, "config")
	env = append(env,
		"HOME", user,
		"USERPROFILE", user,
		"RASHOMON_HOME", filepath.Join(root, "home"),
		"CLAUDE_CONFIG_DIR", config,
		"RASHOMON_MANAGED_SETTINGS_PATH", filepath.Join(config, "managed-settings.json"),
		"CLAUDE_CODE_ENTRYPOINT", "cli",
		"AI_AGENT", "claude-code_2-1-304_harness",
		"CI", "",
		// PWD is what makes os.Getwd answer with the path the payloads name
		// rather than its resolved form, as the script's `cd` does.
		"PWD", proj)
	restore = func() {
		_ = os.Chdir(wd)
		os.Clearenv()
		for _, kv := range saved {
			if k, v, ok := strings.Cut(kv, "="); ok && k != "" {
				_ = os.Setenv(k, v)
			}
		}
	}
	os.Clearenv()
	for i := 0; i+1 < len(env); i += 2 {
		if err := os.Setenv(env[i], env[i+1]); err != nil {
			restore()
			return nil, fmt.Errorf("demo: %w", err)
		}
	}
	// In the project directory before watch runs, where the script ran it from
	// the caller's: nothing of the caller's directory is then in reach of it.
	if err := os.Chdir(proj); err != nil {
		restore()
		return nil, fmt.Errorf("demo: %w", err)
	}
	return restore, nil
}
