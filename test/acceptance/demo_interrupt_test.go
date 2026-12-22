package acceptance

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

// An interrupt to `rashomon demo` (SIGINT from ^C, SIGHUP from a closing
// terminal, SIGTERM from timeout or a CI runner) removes the scratch
// directory, prints nothing on stdout, says on stderr what stopped it and
// exits 1. The watch the demo replays must not act on the signal itself: its
// gate ends the process with exit 1 before it holds, which skipped the
// removal and left the directory behind, and from hold on keeps the signal
// and fails, which put watch's whole install screen into the demo's error.
//
// Each row holds the demo at a fault point (a rashomonfault build, which the
// suite's binary is) and sends the signal once the hang's marker exists, so
// the signal lands at a known step and not wherever a fast replay happens to
// be.

// heldDemo is a `rashomon demo` started with TMPDIR under the test's own and
// held at a fault point. exited closes once the process is reaped; the
// buffers and ProcessState are read only after it has.
type heldDemo struct {
	cmd            *exec.Cmd
	tmp, marker    string
	stdout, stderr bytes.Buffer
	exited         chan struct{}
}

// holdDemo starts `rashomon demo` with the fault spec ("<point>:hang=N") and
// returns once it is held there.
func holdDemo(t *testing.T, e *env, spec string) *heldDemo {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("a signal is sent to a process on macOS and Linux")
	}
	d := &heldDemo{tmp: t.TempDir(), exited: make(chan struct{})}
	d.marker = filepath.Join(t.TempDir(), "hung")
	d.cmd = e.command("", []string{
		"TMPDIR=" + d.tmp,
		"RASHOMON_FAULT=" + spec,
		"RASHOMON_FAULT_HANG_MARKER=" + d.marker,
	}, "demo")
	d.cmd.Stdout, d.cmd.Stderr = &d.stdout, &d.stderr
	if err := d.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		// The exit status is read from ProcessState once exited closes.
		_ = d.cmd.Wait()
		close(d.exited)
	}()
	t.Cleanup(func() {
		_ = d.cmd.Process.Kill()
		<-d.exited
	})
	d.waitHung(t, spec)
	return d
}

// waitHung waits for the hang's marker. A demo that exits first never reached
// the point, and every check after it would pass with nothing held.
func (d *heldDemo) waitHung(t *testing.T, spec string) {
	t.Helper()
	waitFor(t, 60*time.Second, "rashomon demo to reach "+spec, func() bool {
		select {
		case <-d.exited:
			t.Fatalf("rashomon demo exited before it reached %s: exit %d\nstdout:\n%s\nstderr:\n%s",
				spec, d.cmd.ProcessState.ExitCode(), d.stdout.String(), d.stderr.String())
		default:
		}
		_, err := os.Stat(d.marker)
		return err == nil
	})
}

// signal sends sig and returns what the demo did, failing when it has not
// exited within bound of the signal.
func (d *heldDemo) signal(t *testing.T, sig syscall.Signal, bound time.Duration) result {
	t.Helper()
	if err := d.cmd.Process.Signal(sig); err != nil {
		t.Fatal(err)
	}
	select {
	case <-d.exited:
	case <-time.After(bound):
		t.Fatalf("rashomon demo was still running %v after %v; it did not stop at the step after the signal", bound, sig)
	}
	return result{exitCode: d.cmd.ProcessState.ExitCode(), stdout: d.stdout.String(), stderr: d.stderr.String()}
}

// scratch is the one directory the demo made in TMPDIR.
func (d *heldDemo) scratch(t *testing.T) string {
	t.Helper()
	made, err := os.ReadDir(d.tmp)
	if err != nil {
		t.Fatal(err)
	}
	if len(made) != 1 || !strings.HasPrefix(made[0].Name(), "rashomon-demo.") {
		t.Fatalf("TMPDIR holds %d entries while the demo is held, want its one scratch directory", len(made))
	}
	return filepath.Join(d.tmp, made[0].Name())
}

// requireStopped holds what an interrupted demo leaves: exit 1, nothing on
// stdout, one line on stderr naming the signal and the removal, and nothing
// in TMPDIR.
func (d *heldDemo) requireStopped(t *testing.T, res result, sig syscall.Signal) {
	t.Helper()
	want := "rashomon: demo: " + sig.String() + "; the scratch directory was removed\n"
	if res.exitCode != 1 || res.stdout != "" || res.stderr != want {
		t.Errorf("rashomon demo after %v: exit %d, stdout %q, stderr %q\nwant exit 1, nothing on stdout, stderr %q",
			sig, res.exitCode, res.stdout, res.stderr, want)
	}
	left, err := os.ReadDir(d.tmp)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range left {
		t.Errorf("rashomon demo left %s in TMPDIR after %v", filepath.Join(d.tmp, f.Name()), sig)
	}
}

// TestDEMO2_AnInterruptLeavesNothing: SIGINT, SIGHUP or SIGTERM at any step of
// the replay leaves no scratch directory and no screen, and the replay stops
// at the step after the signal.
func TestDEMO2_AnInterruptLeavesNothing(t *testing.T) {
	signals := []syscall.Signal{syscall.SIGINT, syscall.SIGHUP, syscall.SIGTERM}
	// Before watch holds: its gate would end the process at once, with the
	// scratch directory still there. settings.load is reached again by later
	// steps; two seconds keeps each later hang short (SIGHUP, which the hang
	// does not catch, waits it out).
	for _, sig := range signals {
		t.Run("while watch plans, "+sig.String(), func(t *testing.T) {
			d := holdDemo(t, newEnv(t), "settings.load:hang=2")
			d.requireStopped(t, d.signal(t, sig, 60*time.Second), sig)
		})
	}
	// After watch holds: its gate would keep the signal and fail, and the
	// demo's error would carry watch's install screen.
	for _, sig := range signals {
		t.Run("while watch writes, "+sig.String(), func(t *testing.T) {
			d := holdDemo(t, newEnv(t), "watch.writing:hang=2")
			d.requireStopped(t, d.signal(t, sig, 60*time.Second), sig)
		})
	}
	// During the last entry, SessionEnd's probe, the second probe.start the
	// replay reaches (SessionStart's is the first): no step is left to stop
	// at, and the screen must still not print. The first hang is left to run
	// out, its marker removed so that the second can be seen.
	t.Run("during the last entry", func(t *testing.T) {
		d := holdDemo(t, newEnv(t), "probe.start:hang=5")
		if err := os.Remove(d.marker); err != nil {
			t.Fatal(err)
		}
		d.waitHung(t, "probe.start a second time")
		d.requireStopped(t, d.signal(t, syscall.SIGINT, 60*time.Second), syscall.SIGINT)
	})
	// During the first PreToolUse entry: every later one would hang two
	// minutes at the same point, so a replay that ran on after the signal is
	// still running at the bound, a replay that stopped is long gone.
	t.Run("stops at the next step", func(t *testing.T) {
		d := holdDemo(t, newEnv(t), "hook.start:hang=120")
		d.requireStopped(t, d.signal(t, syscall.SIGINT, 30*time.Second), syscall.SIGINT)
	})
	// A scratch directory that cannot be removed is said, after the signal,
	// and never said removed. The directory made here is one the demo never
	// writes, so nothing but the removal meets its mode.
	t.Run("a directory it cannot remove is said", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root removes a directory whatever its mode")
		}
		d := holdDemo(t, newEnv(t), "watch.writing:hang=5")
		kept := filepath.Join(d.scratch(t), "kept")
		if err := os.Mkdir(kept, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(kept, "file"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(kept, 0o500); err != nil {
			t.Fatal(err)
		}
		// Before TMPDIR's own cleanup, which runs after this one.
		t.Cleanup(func() { _ = os.Chmod(kept, 0o700) })
		res := d.signal(t, syscall.SIGINT, 60*time.Second)
		if res.exitCode != 1 || res.stdout != "" {
			t.Errorf("rashomon demo: exit %d, stdout %q; want exit 1 and nothing on stdout", res.exitCode, res.stdout)
		}
		if !strings.HasPrefix(res.stderr, "rashomon: demo: interrupt\n") ||
			!strings.Contains(res.stderr, "demo: cannot remove the scratch directory ") ||
			strings.Contains(res.stderr, "was removed") {
			t.Errorf("rashomon demo with a directory it cannot remove: stderr %q; want the interrupt, then that it cannot remove the scratch directory, and never that it was removed", res.stderr)
		}
	})
}
