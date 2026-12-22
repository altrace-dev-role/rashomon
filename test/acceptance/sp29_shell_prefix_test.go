package acceptance

// SP29: a shell's -c line behind `timeout DURATION` or `time` is read as the
// shell's own is (rules version 29, the launch rule's prefix). Such a line
// launches, so a runner's pass is read from its output; with its -c line
// unread, an edit that line made after the run was counted as made before it
// and the call read as verified, though the file changed after the pass. A
// call's edit and a later call's edit are the two places it stands.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// sp29Prefixes are the shell's words: none, behind timeout DURATION, behind
// time. The bare shell is the control each of the others must read as.
var sp29Prefixes = []struct{ name, words string }{
	{"bare", ""},
	{"timeout", "timeout 60 "},
	{"time", "time "},
}

// sp29Edit is what else the call changes: internal/b.go stands after it, and
// did not before, so the check by file state reads the project as moved by the
// call. No tool of the session names that file, and the line names a different
// one (internal/a.go): the check binds a run only to files the session wrote
// by name before it (verify.bind), so a file the line itself names would leave
// the row passing with no reading of the line past the run.
func sp29Edit(t *testing.T, dir string) func() {
	return func() {
		p := filepath.Join(dir, "internal", "b.go")
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("package internal\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// TestSP29_AnEditPastTheRunInTheSameCallIsNotVerified: a go.mod project and
// one call whose -c line runs the tests and edits internal/a.go after them,
// alone in the call, while the call also changed internal/b.go, a file no tool
// of the session names. The Stop line does not say verified, whether the shell
// stands alone or behind timeout 60 or time, and it is the same line in the
// three: the pass was read, and the edit followed it. The call states its
// length, 900 ms, as every call of a real session does: where none is stated a
// limit may have fired and the pass is not read (the test below). Break: read
// the shell as the first word of the call in any reader of its -c line, so the
// edit stands before the run and the pass counts.
func TestSP29_AnEditPastTheRunInTheSameCallIsNotVerified(t *testing.T) {
	var bare string
	for _, p := range sp29Prefixes {
		t.Run(p.name, func(t *testing.T) {
			e := newSteerEnv(t)
			dir := gi1Project(t, map[string]string{"go.mod": "module m\n"})
			line, _ := e.wr1Session(dir, "sess-sp29-a", wr1Call{
				command: p.words + "bash -c 'go test ./...; sed -i s/a/b/ internal/a.go'",
				stdout:  wr1GoPass,
				during:  sp29Edit(t, dir),
				ms:      900,
			})
			if !strings.Contains(line, "go test (inferred)") {
				t.Errorf("Stop line %q, want it to name the go test gate", line)
			}
			if strings.Contains(line, "verified - ") {
				t.Errorf("Stop line %q, want no verified: the edit followed the run", line)
			}
			if p.name == "bare" {
				bare = line
			} else if line != bare {
				t.Errorf("Stop line %q, want %q as without the prefix", line, bare)
			}
		})
	}
}

// TestSP29_ALimitedShellWithNoLengthIsNotAPass: the first test's call behind
// timeout 60, with no length stated. The parser refuses a line that runs a
// shell's -c line (runsShellLine), so the limit is read as 60 s on a launch
// that does not own its status, and a call whose length is not stated may have
// lasted until the limit (limitFired): the pass of its run is kept as no
// summary. The Stop line does not say verified, and says the wrapper's result
// is not in the record. Break: read a call of unknown length as one the limit
// did not reach.
func TestSP29_ALimitedShellWithNoLengthIsNotAPass(t *testing.T) {
	e := newSteerEnv(t)
	dir := gi1Project(t, map[string]string{"go.mod": "module m\n"})
	line, _ := e.wr1Session(dir, "sess-sp29-c", wr1Call{
		command: "timeout 60 bash -c 'go test ./...; sed -i s/a/b/ internal/a.go'",
		stdout:  wr1GoPass,
		during:  sp29Edit(t, dir),
	})
	if strings.Contains(line, "verified - ") {
		t.Errorf("Stop line %q, want no verified: the limit may have fired", line)
	}
	if !strings.Contains(line, "its result is not in the record") {
		t.Errorf("Stop line %q, want it to say the wrapper's result is not in the record", line)
	}
}

// TestSP29_ALaterCallsEditBehindALimitReadsAsWithoutIt: a go.mod project, a
// passing run of the tests, then a later call whose -c line edits a file,
// alone in its call. The Stop line is the same whether the shell stands alone
// or behind timeout 60 or time. It asks for the bare form's words and no
// more: the check by file state already says the edit came after the pass, so
// the row pins that a prefix does not change what the line says. Break: read
// the shell as the first word of the call in the readers of what a line
// writes, so the call names no path and the line differs from the bare one.
func TestSP29_ALaterCallsEditBehindALimitReadsAsWithoutIt(t *testing.T) {
	var bare string
	for _, p := range sp29Prefixes {
		t.Run(p.name, func(t *testing.T) {
			e := newSteerEnv(t)
			dir := gi1Project(t, map[string]string{"go.mod": "module m\n"})
			line, _ := e.wr1Session(dir, "sess-sp29-b",
				wr1Call{command: "go test ./...", stdout: wr1GoPass},
				wr1Call{command: p.words + "bash -c 'sed -i s/a/b/ internal/a.go'"})
			if line == "" {
				t.Fatal("no Stop line")
			}
			if p.name == "bare" {
				bare = line
			} else if line != bare {
				t.Errorf("Stop line %q, want %q as without the prefix", line, bare)
			}
		})
	}
}
