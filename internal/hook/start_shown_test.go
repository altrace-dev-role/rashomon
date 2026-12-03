package hook

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestSS3_TheHookWritesStartShownWhereItSawTheStart (rulings 129, 130 and
// 133): Capture writes start_shown on a line whose runner kind it recorded
// (shape.StartShownApplies) where the line has no leading cd or pushd step,
// or each step is read and its directory, folded raw onto the payload's cwd,
// one this user can enter now; and nowhere else: a missing directory, one
// reached through a missing one (`MISSING/..`), a file, an unread step, no
// cwd for a relative step, a fold past maxLeadingCd, and a line whose runner
// a later cd displaces or that names no runner. Break: clean the fold, drop
// the stat, the directory test or the access test, read an unread fold, or
// write the key without the write condition, and a row here moves.
func TestSS3_TheHookWritesStartShownWhereItSawTheStart(t *testing.T) {
	home := t.TempDir()
	if err := os.Mkdir(filepath.Join(home, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	base := t.TempDir()
	for _, dir := range []string{"sub", "docs"} {
		if err := os.Mkdir(filepath.Join(base, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(base, "afile"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A file this user may execute passes the access test as a directory
	// would, so only the directory test refuses it (enterable).
	if err := os.WriteFile(filepath.Join(base, "run.sh"), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	atBound := strings.Repeat("cd . && ", maxLeadingCd) + "go test ./..."
	pastBound := strings.Repeat("cd . && ", maxLeadingCd+1) + "go test ./..."
	r := newRecorder(t)
	for _, c := range []struct {
		name, cmd, cwd string
		want           bool
	}{
		{"a bare test command", "go test ./...", base, true},
		{"a bare build command", "go build ./...", base, true},
		{"a cd into a directory that is there", "cd sub && go test ./...", base, true},
		{"a cd into a missing directory", "cd missing && go test ./...", base, false},
		{"a cd through a missing directory, never cleaned", "cd missing/.. && go build ./...", base, false},
		{"a cd into a file", "cd afile && go build ./...", base, false},
		{"a cd into a file this user may execute", "cd run.sh && go build ./...", base, false},
		{"two steps, the second missing", "cd sub && cd missing && go build ./...", base, false},
		{"two steps, both there", "cd sub && cd .. && go build ./...", base, true},
		{"a pushd into a directory that is there", "pushd sub && go build ./...", base, true},
		{"a pushd into a missing directory", "pushd missing && go build ./...", base, false},
		{"the home's directory that is there", "cd ~/x && go build ./...", base, true},
		{"the home's directory that is missing", "cd ~/gone && go build ./...", base, false},
		{"an absolute step with no cwd", "cd " + filepath.Join(base, "sub") + " && go test ./...", "", true},
		{"a relative step with no cwd", "cd sub && go test ./...", "", false},
		{"an unread step", "cd $X && go test ./...", base, false},
		{"the previous directory, unread", "cd - && go test ./...", base, false},
		{"a cd after the runner does not move its start", "go build ./... && cd docs", base, true},
		{"a cd past the leading run displaces the runner", "echo hi && cd missing && go build ./...", base, false},
		{"a leading popd displaces the runner", "popd && go build ./...", base, false},
		{"a line that names no runner", "echo hi", base, false},
		{"maxLeadingCd steps, each there", atBound, base, true},
		{"one step past maxLeadingCd", pastBound, base, false},
	} {
		d := r.capture(c.cmd, c.cwd)
		if d.StartShown != c.want {
			t.Errorf("%s, %q in %q: start_shown %v, want %v (runner kind %v, location unread %v)",
				c.name, short(c.cmd), c.cwd, d.StartShown, c.want, d.Shape.RunnerKind, d.LocationUnread)
		}
		if d.StartShown && d.Shape.RunnerKind == nil {
			t.Errorf("%s: start_shown on a line with no runner kind, outside the write condition", c.name)
		}
		if d.StartShown && d.LocationUnread {
			t.Errorf("%s: start_shown beside location_unread, two answers the hook never gives together", c.name)
		}
	}
}

// TestSS3b_ADirectoryThisUserCannotSearchHidesTheStart: a directory that is
// there but has no search permission for this user is one the shell's cd
// fails on, so the key is off (enterable's access test). Not on Windows,
// where the hook reads only that the directory is there, and not as root,
// whom the kernel lets search any directory. Break: drop the access test.
func TestSS3b_ADirectoryThisUserCannotSearchHidesTheStart(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("enterable reads no permission on windows (enter_other.go)")
	}
	if os.Geteuid() == 0 {
		t.Skip("root searches any directory, so the row cannot be built")
	}
	base := t.TempDir()
	closed := filepath.Join(base, "closed")
	if err := os.Mkdir(closed, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(closed, 0o700) })
	r := newRecorder(t)
	if d := r.capture("cd closed && go test ./...", base); d.StartShown {
		t.Errorf("a cd into a directory with no search permission: start_shown true, want false")
	}
	if err := os.Chmod(closed, 0o700); err != nil {
		t.Fatal(err)
	}
	if d := r.capture("cd closed && go test ./...", base); !d.StartShown {
		t.Errorf("control, the same directory searchable: start_shown false, want true")
	}
}
