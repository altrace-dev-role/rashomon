package shape

import (
	"reflect"
	"slices"
	"testing"
)

// spPrefixes are the words a shell may stand behind that the launch rule steps
// past (prefixIn): none, timeout DURATION, time, time -p, and the two in that
// order.
var spPrefixes = []string{"", "timeout 60 ", "time ", "time -p ", "timeout 60 time "}

// spRead is what a call's line gives where it is read for what it writes and
// for what runs past its run: the after_run, written_paths and its complete
// bit, and may_write.
type spRead struct {
	after    *AfterRun
	targets  []string
	complete bool
	mayWrite bool
}

// spReadOf derives line as a call's Bash line, as the hook reads it.
func spReadOf(t *testing.T, line string) spRead {
	t.Helper()
	in := bashInput(t, line)
	targets, complete := WrittenPaths("Bash", in)
	s := Derive("Bash", in, benchKey)
	return spRead{s.AfterRun, targets, complete, s.MayWrite}
}

// TestSP1_AShellsCLineIsReadBehindThePrefix (rules version 29): a shell's -c
// line is read for what it writes and for what runs past its run the same
// whether the shell stands alone or behind `timeout DURATION` or `time [-p]`,
// the words the launch rule steps past (prefixIn). Each line below is read
// bare and behind each prefix, and every reading gives the same after_run,
// written_paths, complete bit and may_write: the masked parser refuses all of
// them for a -c anywhere after the program (runsShellLine), so the readers of
// the -c line (shellLine, shellLineAt, shellLineAfterRun) are what places the
// edit. The want is held for each as well, so a reader that gave the same
// wrong answer to every form shows. A launch read from a runner's output now
// stands behind the prefix; with the -c line unread, the edit that follows the
// run on such a line was counted as made before it, and the call read as
// verified. The last two rows put the prefix before the inner shell. Break:
// take the shell for the first word in any of the three readers, step past
// the prefix in one and not another, or step past it and read the -c line
// from the wrong word.
func TestSP1_AShellsCLineIsReadBehindThePrefix(t *testing.T) {
	for _, c := range []struct {
		name, line string
		after      *AfterRun
		targets    []string
	}{
		{"a test, then an edit, in the -c line", `bash -c 'pytest tests; sed -i s/a/b/ app/core.py'`,
			&AfterRun{Paths: 1}, []string{"app/core.py"}},
		{"a test in the -c line, then an edit past it", `bash -c "pytest -q" && sed -i s/a/b/ src/a.py`,
			&AfterRun{Paths: 1}, []string{"src/a.py"}},
		{"an edit, then a test, in the -c line", `bash -c 'sed -i s/a/b/ app/core.py; pytest tests'`,
			nil, []string{"app/core.py"}},
		{"a shell in the -c line", `bash -c 'bash -c "pytest -q; sed -i s/a/b/ a.py"'`,
			&AfterRun{Paths: 1}, []string{"a.py"}},
		{"a timeout before the inner shell", `bash -c 'timeout 60 bash -c "pytest -q; sed -i s/a/b/ a.py"'`,
			&AfterRun{Paths: 1}, []string{"a.py"}},
		{"a time before the inner shell", `bash -c 'time bash -c "pytest -q; sed -i s/a/b/ a.py"'`,
			&AfterRun{Paths: 1}, []string{"a.py"}},
	} {
		bare := spReadOf(t, c.line)
		for _, prefix := range spPrefixes {
			line := prefix + c.line
			got := spReadOf(t, line)
			if !reflect.DeepEqual(got.after, c.after) {
				t.Errorf("%s: %q: after_run %+v, want %+v", c.name, line, got.after, c.after)
			}
			if !slices.Equal(got.targets, c.targets) {
				t.Errorf("%s: %q: written_paths %q, want %q", c.name, line, got.targets, c.targets)
			}
			if !got.mayWrite {
				t.Errorf("%s: %q: may_write false, want true: the line holds an in-place edit", c.name, line)
			}
			if got.complete != bare.complete {
				t.Errorf("%s: %q: written_paths_complete %t, want %t as without the prefix", c.name, line, got.complete, bare.complete)
			}
		}
	}
}

// TestSP1_AShellBehindALauncherOrAnOptionIsStillNoShell (rules version 29):
// the words the prefix steps past are the launch rule's and no more. A shell
// behind a timeout with an option before its duration (-k, --preserve-status),
// sudo, env or a launcher (uv run) is no shell to any reader, as it is no
// launch: its -c line is not looked into, so no edit is placed after a run,
// no path is named and the line does not read as one that may write. These
// lines read as they did before version 29; the limit is a named one, and a
// reader that stepped past one more word would change them. Break: step past
// any word beyond timeout DURATION and time [-p], or past a timeout's option.
func TestSP1_AShellBehindALauncherOrAnOptionIsStillNoShell(t *testing.T) {
	const tail = `bash -c 'pytest tests; sed -i s/a/b/ app/core.py'`
	for _, prefix := range []string{"timeout -k 5 60 ", "timeout --preserve-status 60 ", "sudo ", "env CI=1 ", "uv run ", "timeout 60 sudo "} {
		line := prefix + tail
		got := spReadOf(t, line)
		if got.after != nil {
			t.Errorf("%q: after_run %+v, want none: its -c line is not read", line, got.after)
		}
		if got.targets != nil {
			t.Errorf("%q: written_paths %q, want none: its -c line is not read", line, got.targets)
		}
		if got.mayWrite {
			t.Errorf("%q: may_write true, want false: its -c line is not read", line)
		}
	}
}
