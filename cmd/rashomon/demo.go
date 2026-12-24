package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"

	"github.com/altrace-dev-role/rashomon/internal/fault"
)

// demoUsage is `rashomon demo`'s entry of the usage screen, which is also what
// `rashomon demo --help` prints.
const demoUsage = `  rashomon demo [--full | --page DIR]
                               play a short example session in a scratch
                               directory and show the catch it makes;
                               touches nothing of yours. --full prints
                               every step of the session; --page writes
                               offline X-Ray and graph HTML pages to DIR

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

// demoOwnsSignals is set while `rashomon demo` runs, and tells the watch it
// replays not to take SIGINT, SIGHUP or SIGTERM (startSignalGate): the demo
// answers them itself, by removing its scratch tree.
var demoOwnsSignals atomic.Bool

// demoSignals is where the demo's signals arrive. Nothing acts on one when it
// arrives; the replay asks at each step (arrived) and stops at the first step
// after it, so a signal never cuts a write in half.
type demoSignals struct {
	ch  chan os.Signal
	got os.Signal
}

// arrived is the signal that came, or nil. The first one is kept, so asking
// again after it answers the same.
func (s *demoSignals) arrived() os.Signal {
	if s.got == nil {
		select {
		case s.got = <-s.ch:
		default:
		}
	}
	return s.got
}

// demoInterrupt is the failure a signal makes of a replay: "demo: interrupt",
// "demo: hangup" or "demo: terminated".
type demoInterrupt struct{ sig os.Signal }

func (e demoInterrupt) Error() string { return "demo: " + e.sig.String() }

// cmdDemo is `rashomon demo [--full | --page DIR]`: the example session of scripts/demo1.sh
// replayed inside this process, in a scratch tree that is removed afterward.
// Nothing of the person's is read or written: the environment the replay runs
// in is sealed to the scratch tree (sealDemoEnv), and TestDEMO2_TouchesNothingOfTheirs
// holds that by walking the real directories before and after.
//
// A replay that fails prints nothing on stdout, whatever it got through: half a
// replay is not a result. The scratch tree is removed on every path, a panic
// and a signal included, and a failure to remove it is said on every path too,
// after the screen when there is one. SIGINT, SIGHUP and SIGTERM are the
// demo's from before the scratch tree exists until it is gone: one stops the
// replay at its next step, and the demo then removes the tree, says so and
// exits 1 (main's exitFail; it has no status for a signal).
func cmdDemo(args []string, stdout io.Writer) (err error) {
	full, pageDir, err := demoArgs(args)
	if err != nil {
		return err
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
	//
	// The signals are taken before the scratch tree is made, so that no signal
	// can land between the two with the process's default action, which would
	// end it and leave the tree.
	sigs := &demoSignals{ch: make(chan os.Signal, 1)}
	signal.Notify(sigs.ch, os.Interrupt, syscall.SIGHUP, syscall.SIGTERM)
	demoOwnsSignals.Store(true)
	defer func() {
		demoOwnsSignals.Store(false)
		signal.Stop(sigs.ch)
	}()
	root, err := os.MkdirTemp("", "rashomon-demo.")
	if err != nil {
		return fmt.Errorf("demo: cannot make a scratch directory: %w", err)
	}
	defer func() {
		rerr := os.RemoveAll(root)
		var stopped demoInterrupt
		switch {
		case rerr != nil:
			err = errors.Join(err, fmt.Errorf("demo: cannot remove the scratch directory %s: %w", root, rerr))
		case errors.As(err, &stopped):
			err = fmt.Errorf("%w; the scratch directory was removed", err)
		}
	}()
	res, pages, err := replayIn(root, pageDir, sigs)
	if err != nil {
		return err
	}
	if pageDir != "" {
		_, err = io.WriteString(stdout, pages)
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
//
// With a pageDir the pages of --page are made here too, before the
// environment is put back, and what the verb then prints of them is
// returned: the code that makes them asks for a home directory, and the one
// it is answered with is the scratch tree's, as every answer the replay got
// was. A signal stops the pages as it stops the replay (demoPages).
func replayIn(root, pageDir string, sigs *demoSignals) (res demoResult, pages string, err error) {
	restore, err := sealDemoEnv(root)
	if err != nil {
		return demoResult{}, "", err
	}
	defer restore()
	if res, err = replayDemo(root, sigs); err != nil || pageDir == "" {
		return res, "", err
	}
	if pages, err = demoPages(root, pageDir, sigs); err != nil {
		return demoResult{}, "", err
	}
	return res, pages, nil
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
	// A build with fault injection keeps the variables that select a fault, so
	// that a test can hold the replay at a point inside it; a released build
	// keeps none (fault.EnvKeys).
	for _, k := range append([]string{"PATH", "TMPDIR", "TMP", "TEMP", "SYSTEMROOT", "SystemRoot"}, fault.EnvKeys()...) {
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
