package hook

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// irEnv is snEnv on a client past PostToolUseFailure's probed floor.
func irEnv() SteerEnv {
	env := snEnv()
	env.AIAgent = "claude-code_2-1-354_harness"
	return env
}

// irFix is newST in a real project holding scripts/check.sh and data.json.
func irFix(t *testing.T) *stFix {
	t.Helper()
	f := newST(t)
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f.cwd = dir
	for _, name := range []string{".git/HEAD", "scripts/check.sh", "data.json", "sub/x"} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func irBash(line string) map[string]any { return map[string]any{"command": line} }

// retryLines is the identical-retry lines of the session's steer log.
func retryLines(t *testing.T, st *store.Store) []steer.Line {
	t.Helper()
	var out []steer.Line
	for _, l := range steerLines(t, st) {
		if l.Pattern == string(pattern.IdenticalRetry) {
			out = append(out, l)
		}
	}
	return out
}

// TestIR1f_TheSecondFailureIsSaidOnce: the first failure of a line prints
// nothing and writes no steer line; the second tells the agent, naming the
// script and what was written between; a third under the same prompt is held by
// the pattern's budget. Break: raise at the first failure, or key the note by
// its call.
func TestIR1f_TheSecondFailureIsSaidOnce(t *testing.T) {
	for _, c := range []struct {
		name string
		edit bool
		tail string
	}{
		{"with an edit between", true, "; files written since its previous failure: 'data.json'."},
		{"with none", false, " and no recorded file edits between the runs."},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := irFix(t)
			line := irBash("./scripts/check.sh --strict")
			if b := f.call("toolu_1", "Bash", line, 1).Steer(irEnv()); len(b) != 0 {
				t.Errorf("the first failure printed %s", b)
			}
			if got := steerLines(t, f.st); len(got) != 0 {
				t.Errorf("the first failure logged %+v", got)
			}
			if c.edit {
				f.call("toolu_e", "Edit", map[string]any{"file_path": filepath.Join(f.cwd, "data.json"), "old_string": "x", "new_string": "y"}, 0).Steer(irEnv())
			}
			want := "rashomon record: 'scripts/check.sh' failed 2 times in this session with no passing run" + c.tail
			if b := f.call("toolu_2", "Bash", line, 1).Steer(irEnv()); !strings.Contains(string(b), `"additionalContext":`) {
				t.Errorf("the second failure printed %s, want additional context", b)
			}
			got := retryLines(t, f.st)
			if len(got) != 1 || got[0].State != steer.LineStateDelivered || got[0].ModelText != want {
				t.Fatalf("retry lines %+v; want one delivered saying %q", got, want)
			}
			if b := f.call("toolu_3", "Bash", line, 1).Steer(irEnv()); strings.Contains(string(b), `"additionalContext":`) {
				t.Errorf("the third failure printed %s; the line was told once this prompt", b)
			}
		})
	}
}

// TestIR1g_WhatIsNoRetryIsSilent: a pass between the failures, another line, a
// command the shell could not start and another tool's failure raise nothing.
// Break: drop the exit test, or read any tool's failure.
func TestIR1g_WhatIsNoRetryIsSilent(t *testing.T) {
	check := irBash("./scripts/check.sh")
	for _, c := range []struct {
		name string
		run  func(f *stFix)
	}{
		{"a pass between", func(f *stFix) {
			f.call("toolu_1", "Bash", check, 1).Steer(irEnv())
			f.call("toolu_2", "Bash", check, 0).Steer(irEnv())
			f.call("toolu_3", "Bash", check, 1).Steer(irEnv())
		}},
		{"another line", func(f *stFix) {
			f.call("toolu_1", "Bash", check, 1).Steer(irEnv())
			f.call("toolu_2", "Bash", irBash("./scripts/check.sh --other"), 1).Steer(irEnv())
		}},
		{"not found", func(f *stFix) {
			f.call("toolu_1", "Bash", irBash("nosuchtool"), 127).Steer(irEnv())
			f.call("toolu_2", "Bash", irBash("nosuchtool"), 127).Steer(irEnv())
		}},
		{"another tool", func(f *stFix) {
			read := map[string]any{"file_path": filepath.Join(f.cwd, "absent")}
			f.call("toolu_1", "Read", read, 1).Steer(irEnv())
			f.call("toolu_2", "Read", read, 1).Steer(irEnv())
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := irFix(t)
			c.run(f)
			if got := retryLines(t, f.st); len(got) != 0 {
				t.Errorf("retry lines %+v, want none", got)
			}
		})
	}
}

// TestIR1h_RecordScopeV4KeepsNoScriptName: at v4 the note names the program
// and no file of script names is written; v5 is the control. Break: keep the
// name at every scope.
func TestIR1h_RecordScopeV4KeepsNoScriptName(t *testing.T) {
	for _, c := range []struct {
		scope, named string
		kept         int
	}{
		{store.RecordScopeV4, "'check.sh'", 0},
		{store.RecordScopeV5, "'scripts/check.sh'", 1},
	} {
		f := irFix(t)
		if err := store.WriteRecordScopeMarker(f.st.Root(), c.scope); err != nil {
			t.Fatal(err)
		}
		f.call("toolu_1", "Bash", irBash("./scripts/check.sh"), 1).Steer(irEnv())
		if b := f.call("toolu_2", "Bash", irBash("./scripts/check.sh"), 1).Steer(irEnv()); !strings.Contains(string(b), "record: "+c.named+" failed 2 times") {
			t.Errorf("%s: the second failure printed %s; want a note naming %s", c.scope, b, c.named)
		}
		if got := ReadFailedScripts(f.st.Root(), stSession); len(got) != c.kept {
			t.Errorf("%s: %d script names kept (%v), want %d", c.scope, len(got), got, c.kept)
		}
	}
}

// TestIR1i_ScriptOfNamesOneProjectFile: the script a line runs, from its own
// directory and past its leading cd steps, and "" where the line names none,
// names data, runs two commands, or reaches outside the project, by path or by
// link. Break: join the word to the project rather than the directory, or skip
// the containment test.
func TestIR1i_ScriptOfNamesOneProjectFile(t *testing.T) {
	f := irFix(t)
	outside := filepath.Join(t.TempDir(), "out.sh")
	if err := os.WriteFile(outside, []byte("x\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(f.cwd, "link.sh")); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	const script = "scripts/check.sh"
	for _, c := range []struct{ dir, line, want string }{
		{"", "./scripts/check.sh", script},
		{"", "bash scripts/check.sh data.json", script},
		{"", filepath.Join(f.cwd, "scripts", "check.sh"), script},
		{"", "cd scripts && ./check.sh", script},
		{"scripts", "./check.sh", script},
		{"sub", "../scripts/check.sh", script},
		{"", "./scripts/absent.sh", ""},
		{"", "cat data.json", ""},
		{"", "./scripts", ""},
		{"", "./link.sh", ""},
		{"", outside, ""},
		{"", "./scripts/check.sh && ./scripts/check.sh", ""},
		{"", "cd - && ./scripts/check.sh", ""},
		{"", `cd "$D" && ./check.sh`, ""},
		{"", "cd scripts", ""},
	} {
		if got := scriptOf("Bash", []byte(`{"command":`+strconv.Quote(c.line)+`}`), filepath.Join(f.cwd, c.dir)); got != c.want {
			t.Errorf("scriptOf(%q) in %q = %q, want %q", c.line, c.dir, got, c.want)
		}
	}
}

// TestIR1j_TheScriptNamesAreBounded: at most 64 lines are kept, the newest;
// a line kept again is the newest and is held once; a refused path, a file
// over the byte cap and one that is not JSON read as nothing; and a session id
// that walks out of the store writes nowhere outside it. Break: drop either
// bound, or join the id to the path as it is.
func TestIR1j_TheScriptNamesAreBounded(t *testing.T) {
	f := irFix(t)
	root := f.st.Root()
	f.call("toolu_1", "Bash", irBash("ls"), 0) // the run's directory
	for i := range maxFailedScripts + 6 {
		RecordFailedScript(root, stSession, "d"+strconv.Itoa(i), "s/"+strconv.Itoa(i)+".sh")
	}
	got := ReadFailedScripts(root, stSession)
	if len(got) != maxFailedScripts || got["d5"] != "" || got["d6"] != "s/6.sh" || got["d69"] != "s/69.sh" {
		t.Errorf("%d names kept, d5 %q, d6 %q, d69 %q; want the newest %d", len(got), got["d5"], got["d6"], got["d69"], maxFailedScripts)
	}
	RecordFailedScript(root, stSession, "d6", "s/moved.sh")
	RecordFailedScript(root, stSession, "new", "s/new.sh")
	if got = ReadFailedScripts(root, stSession); len(got) != maxFailedScripts || got["d6"] != "s/moved.sh" || got["d7"] != "" {
		t.Errorf("%d names, d6 %q, d7 %q; want d6 moved to the newest and d7 dropped", len(got), got["d6"], got["d7"])
	}
	RecordFailedScript(root, stSession, "up", "../up.sh")
	RecordFailedScript(root, stSession, "", "s/a.sh")
	if got = ReadFailedScripts(root, stSession); got["up"] != "" || got["new"] == "" {
		t.Errorf("names %v; want no path above the project, and the file as it was", got)
	}

	for i := range maxFailedScripts {
		RecordFailedScript(root, stSession, strings.Repeat("d", 300)+strconv.Itoa(i), "s/a.sh")
	}
	info, err := os.Stat(filepath.Join(f.st.RunDir(stSession), store.FileFailedScripts))
	if err != nil {
		t.Fatal(err)
	}
	// The bound drops the oldest names one by one: the newest 40 are there. A
	// file written over it would read as nothing, and the names start over.
	got = ReadFailedScripts(root, stSession)
	kept := got[strings.Repeat("d", 300)+strconv.Itoa(maxFailedScripts-40)] != ""
	if info.Size() > maxFailedScriptsBytes || !kept || len(got) >= maxFailedScripts {
		t.Errorf("%d bytes, %d names, the 40th newest kept %t; want at most %d bytes, by dropping the oldest names",
			info.Size(), len(got), kept, maxFailedScriptsBytes)
	}
	for _, body := range []string{"{", `[{"digest":"d","path":"/etc/passwd"}]`, "[" + strings.Repeat(" ", maxFailedScriptsBytes) + "]"} {
		if err := store.WriteFailedScripts(root, stSession, []byte(body)); err != nil {
			t.Fatal(err)
		}
		if got := ReadFailedScripts(root, stSession); len(got) != 0 {
			t.Errorf("a file of %d bytes read as %v, want nothing", len(body), got)
		}
	}

	RecordFailedScript(root, "../../escaped", "d", "s/a.sh")
	for _, dir := range []string{root, filepath.Dir(root), filepath.Join(filepath.Dir(root), "escaped")} {
		if _, err := os.Lstat(filepath.Join(dir, store.FileFailedScripts)); err == nil {
			t.Errorf("a session id with .. in it wrote %s in %s", store.FileFailedScripts, dir)
		}
	}
}

// TestIR1k_ForgetDropsTheScriptNames: forgetting a call removes the run's
// script names with it, and a forget that removed nothing leaves them. Break:
// leave the file.
func TestIR1k_ForgetDropsTheScriptNames(t *testing.T) {
	f := irFix(t)
	f.call("toolu_1", "Bash", irBash("./scripts/check.sh"), 1).Steer(irEnv())
	before := time.UnixMilli(1)
	if _, err := f.st.ForgetWindow(nil, &before, f.now); err != nil {
		t.Fatal(err)
	}
	if got := ReadFailedScripts(f.st.Root(), stSession); len(got) != 1 {
		t.Fatalf("premise: %d names after a forget of nothing, want 1", len(got))
	}
	if _, err := f.st.ForgetWindow(nil, nil, f.now); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(f.st.RunDir(stSession), store.FileFailedScripts)); !os.IsNotExist(err) {
		t.Errorf("the script names after the forget: %v, want no file", err)
	}
}
