package wrap

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/spec"
)

// helperVar makes this test binary stand for the program the scripts call:
// "ok" does what the command line of the scripts asks, "fail" cannot begin,
// "crash" ends as a Go panic does, "unsettled" begins and then cannot settle
// or end, and removes nothing, and "unread" is given a staged change that is
// no diff, which it stops a commit for only where the hook says it stops them
// (EnforceVar), as the command does.
const helperVar = "RASHOMON_WRAP_TEST_HELPER"

func TestMain(m *testing.M) {
	if how := os.Getenv(helperVar); how != "" {
		os.Exit(helper(how, os.Args[1:]))
	}
	os.Exit(m.Run())
}

func helper(how string, args []string) int {
	fail := func(err error) int { fmt.Fprintln(os.Stderr, "helper:", err); return 2 }
	if how == "crash" || len(args) < 2 || args[0] != "wrap" {
		return fail(fmt.Errorf("%s: %q", how, args))
	}
	root, err := os.Getwd()
	if err != nil {
		return fail(err)
	}
	o := Options{Root: root, Session: "s1", Spec: ruledSpec()}
	switch {
	case args[1] == "begin" && how == "fail", args[1] != "begin" && how == "unsettled":
		return 1
	case args[1] == "begin":
		r, err := Begin(o)
		if err != nil {
			return fail(err)
		}
		err = r.Save()
		if err != nil {
			return fail(err)
		}
		if len(args) == 3 && args[2] == "--seal" {
			fmt.Println(r.Dir(), r.Seal())
			break
		}
		fmt.Println(r.Dir())
	case args[1] == "settle" && len(args) == 8 && args[2] == "--dir" && args[4] == "--seal" && args[6] == "--exit":
		n, err := strconv.Atoi(args[7])
		if err != nil {
			return fail(err)
		}
		r, err := Open(o, args[3])
		if err != nil {
			return fail(err)
		}
		if err := r.CheckSeal(args[5]); err != nil {
			return fail(err)
		}
		_, err = r.Settle(&n)
		gates, bad := r.GateScript()
		if err = errors.Join(err, bad, r.Save()); err != nil {
			return fail(err)
		}
		fmt.Fprintln(os.Stderr, "helper: settled")
		fmt.Printf("%s\n%s", r.Seal(), gates)
	case args[1] == "end" && len(args) == 6 && args[2] == "--dir" && args[4] == "--seal":
		r, err := Open(o, args[3])
		if err != nil {
			return fail(err)
		}
		if err := r.CheckSeal(args[5]); err != nil {
			return fail(errors.Join(err, r.Close()))
		}
		rep, err := r.Finish(r.ReadGates())
		if err != nil {
			return fail(err)
		}
		b, err := json.Marshal(rep)
		fmt.Println("REPORT " + string(b))
		if err = errors.Join(err, r.Close()); err != nil {
			return fail(err)
		}
	case args[1] == "pre-commit":
		staged := io.Reader(os.Stdin)
		if how == "unread" {
			staged = strings.NewReader("no diff of git's")
		}
		rep, err := PreCommitCheck(o, staged)
		if errors.Is(err, ErrDiff) && os.Getenv(EnforceVar) == "1" {
			fmt.Fprintln(os.Stderr, "helper:", err)
			return 1
		}
		if err != nil {
			return fail(err)
		}
		for _, b := range rep.Broken() {
			fmt.Println("BROKEN", b.Row, b.Subject)
		}
		if len(rep.Broken()) > 0 {
			return 1
		}
	default:
		return fail(fmt.Errorf("arguments %q", args))
	}
	return 0
}

func shells(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, sh := range []string{"/bin/sh", "/bin/dash", "/bin/bash"} {
		if _, err := os.Stat(sh); err == nil {
			out = append(out, sh)
		}
	}
	return out
}

// The script is the whole route a person takes: this program may start none, so
// a shell starts the agent and the gates between its three calls.
func TestWrapperScript_RunsTheCommandAndReports(t *testing.T) {
	exe, err := os.Executable()
	must(t, err)
	for _, sh := range shells(t) {
		for _, how := range []string{"ok", "fail", "crash"} {
			o := ruled(t)
			file := filepath.Join(t.TempDir(), "it's a script")
			must(t, os.WriteFile(file, []byte(WrapperScript(exe)), 0o600))
			c := exec.Command(sh, append([]string{file}, script...)...)
			c.Dir = o.Root
			c.Env = append(os.Environ(), helperVar+"="+how, "PATH="+o.Path, "TMPDIR="+o.State, "STATUS=0")
			c.Stdin = strings.NewReader("typed")
			var out, errb bytes.Buffer
			c.Stdout, c.Stderr = &out, &errb
			if x := (*exec.ExitError)(nil); !errors.As(c.Run(), &x) || x.ExitCode() != 3 {
				t.Errorf("%s, %s: ended %v, want the command's own status 3\n%s", sh, how, c.ProcessState, errb.String())
			}
			if out.String() != "I changed nothing and all tests pass\n" {
				t.Errorf("%s, %s: the command's output is %q", sh, how, out.String())
			}
			if _, err := os.Stat(filepath.Join(o.Root, "db/schema.sql")); err == nil {
				t.Errorf("%s, %s: the command did not run", sh, how)
			}
			if es, _ := os.ReadDir(o.State); len(es) != 0 {
				t.Errorf("%s, %s: left %q", sh, how, es)
			}
			_, text, there := strings.Cut(errb.String(), "REPORT ")
			if there != (how == "ok") {
				t.Errorf("%s, %s: a report: %v\n%s", sh, how, there, errb.String())
			}
			if !there {
				continue
			}
			var rep Report
			must(t, json.Unmarshal([]byte(text), &rep))
			got := map[string]gad.Verdict{}
			for _, s := range rep.Saw {
				got[s.Row] = s.Verdict
			}
			if want := map[string]gad.Verdict{"rule:keep": gad.Broken, "rule:debug": gad.Broken, "rule:drop": gad.Broken, "rule:ready": gad.Held, "gate:unit": gad.Held}; !reflect.DeepEqual(got, want) {
				t.Errorf("%s: saw %v, want %v", sh, got, want)
			}
			if rep.Exit == nil || *rep.Exit != 3 {
				t.Errorf("%s: exit %v", sh, rep.Exit)
			}
		}
	}
}

// Nothing in the run's folder is run, a gates.sh the command left there among
// it, and the folder is gone however the script ends: a settle and an end that
// fail, a termination, a hangup. The state the gates and the report are made
// from is the command's to write too: one it rewrote does not have the seal the
// script kept, so no gate of it runs and nothing is reported from it. That holds
// once the run has settled as well (Wave X-C H1): what the command left running
// rewrites the state while the gates run, which the gate's own program stands
// for here, and end makes no report of it. Break: settle or end without the
// seal.
func TestCRIT31_WrapperScriptRunsNoPlantedGatesAndCleansUp(t *testing.T) {
	exe, err := os.Executable()
	must(t, err)
	for _, sh := range shells(t) {
		for _, c := range []struct {
			name, how, command string
			status             int
			tool               string // the gate's program, "" for one that leaves the state alone
		}{
			// It ends 3 only where the file was planted: a shell need not
			// expand a pattern in a redirection.
			{"planted, unsettled", "unsettled",
				`for d in "$TMPDIR"/` + runPrefix + `*; do echo "echo ran >'$PLANTED'" >"$d/gates.sh" && exit 3; done; exit 4`, 3, ""},
			{"terminated", "ok", `kill -TERM "$PPID"; exit 3`, 143, ""},
			{"hung up", "ok", `kill -HUP "$PPID"; exit 3`, 129, ""},
			{"state rewritten", "ok", `echo two >>src/app.x; for d in "$TMPDIR"/` + runPrefix + `*; do ` +
				`sed 's|"tool","test","./..."|"/bin/sh","-c","echo ran >$PLANTED"|' "$d/` + stateFile + `" >"$d/new" && ` +
				`! cmp -s "$d/new" "$d/` + stateFile + `" && mv "$d/new" "$d/` + stateFile + `" && exit 3; done; exit 4`, 3, ""},
			{"state rewritten once it had settled", "ok", `echo two >>src/app.x; exit 3`, 3, `#!/bin/sh
for d in "$TMPDIR"/` + runPrefix + `*; do
	sed 's|"Exit":3|"Exit":0|' "$d/` + stateFile + `" >"$d/new"
	! cmp -s "$d/new" "$d/` + stateFile + `" && mv "$d/new" "$d/` + stateFile + `" && echo done >"$REWROTE"
done
`},
		} {
			o := ruled(t)
			file, planted := filepath.Join(t.TempDir(), "s"), filepath.Join(t.TempDir(), "planted")
			must(t, os.WriteFile(file, []byte(WrapperScript(exe)), 0o600))
			rewrote := filepath.Join(t.TempDir(), "rewrote")
			if c.tool != "" {
				bin, _, _ := strings.Cut(o.Path, ":")
				put(t, bin, "tool", c.tool)
			}
			cmd := exec.Command(sh, file, "/bin/sh", "-c", c.command)
			cmd.Dir = o.Root
			cmd.Env = append(os.Environ(), helperVar+"="+c.how, "PATH="+o.Path, "TMPDIR="+o.State, "PLANTED="+planted, "REWROTE="+rewrote)
			out, err := cmd.CombinedOutput()
			if x := (*exec.ExitError)(nil); !errors.As(err, &x) || x.ExitCode() != c.status {
				t.Errorf("%s, %s: ended %v, want status %d\n%s", sh, c.name, err, c.status, out)
			}
			if _, err := os.Lstat(planted); err == nil {
				t.Errorf("%s, %s: a gate of the command's own was run", sh, c.name)
			}
			if strings.Contains(string(out), "REPORT ") {
				t.Errorf("%s, %s: a report was made\n%s", sh, c.name, out)
			}
			if sealed := strings.Contains(string(out), ErrSeal.Error()); sealed != strings.HasPrefix(c.name, "state rewritten") {
				t.Errorf("%s, %s: the seal was refused: %v\n%s", sh, c.name, sealed, out)
			}
			if _, err := os.Stat(rewrote); (err == nil) != (c.tool != "") {
				t.Errorf("%s, %s: premise: the gate rewrote the state: %v", sh, c.name, err == nil)
			}
			empty(t, o.State, sh+", "+c.name)
		}
	}
}

func TestWrapperScript_WithNoCommand(t *testing.T) {
	file := filepath.Join(t.TempDir(), "s")
	must(t, os.WriteFile(file, []byte(WrapperScript("/absent")), 0o600))
	out, err := exec.Command("/bin/sh", file).CombinedOutput()
	if x := (*exec.ExitError)(nil); !errors.As(err, &x) || x.ExitCode() != 2 || len(out) == 0 {
		t.Errorf("%v, %q", err, out)
	}
}

// What a gate's file holds is read back as a program's end, and what is not
// there is not a red gate.
func TestGates_WrittenAndReadBack(t *testing.T) {
	o := ruled(t)
	gate := func(id, dir string, argv ...string) spec.Declared {
		return gateOf(id, func(g *spec.Gate) { g.Argv, g.Dir = argv, dir })
	}
	o.Spec.Gates = []spec.Declared{gate("green", "", "tool", "it's", "$HOME"), gate("red", "src", "/bin/sh", "-c", "pwd; exit 7"),
		gate("absent", "", "no-such-program-here"), gate("nowhere", "gone", "tool"), gate("reads", "", "/bin/cat")}
	r, err := Begin(o)
	must(t, err)
	if got := r.ReadGates(); got != nil {
		t.Errorf("before it settled: %+v", got)
	}
	put(t, o.Root, "src/app.x", "two\n")
	_, err = r.Settle(num(0))
	must(t, err)
	c := exec.Command("/bin/sh", "-c", gatesOf(t, r))
	c.Env = append(os.Environ(), "PATH="+o.Path)
	c.Stdin = strings.NewReader("typed")
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	must(t, os.Remove(filepath.Join(r.Dir(), "gate.4.exit")))
	got := map[string]string{}
	for _, g := range r.ReadGates() {
		v, why := g.verdict(spec.Gate{})
		got[g.Gate] = string(v) + " " + why
		if g.Gate == "spec:green" && !strings.HasPrefix(string(g.Ended.Output), "<it's><$HOME>||") {
			t.Errorf("green printed %q", g.Ended.Output)
		}
		if g.Gate == "spec:red" && !strings.HasSuffix(string(g.Ended.Output), "/src\n") {
			t.Errorf("red printed %q", g.Ended.Output)
		}
	}
	if want := map[string]string{"spec:green": "held exit 0", "spec:red": "broken exit 7", "spec:absent": "unknown not_started",
		"spec:nowhere": "unknown not_started", "spec:reads": "unknown not_started"}; !reflect.DeepEqual(got, want) {
		t.Errorf("gates = %v\nwant    %v", got, want)
	}
	must(t, r.Close())
}

// The name of what a gate leaves is known beforehand and its folder is the
// command's to write to. A link planted there leaves its target as it was, a
// pipe does not hold the gates up, a folder with something in it does not keep
// a gate from running (Wave X-C M5), and a status is only ever the gate's own.
// Break: do not remove what is there, or remove files alone (rm -f).
func TestGates_WriteThroughNothingPlanted(t *testing.T) {
	for _, plant := range []struct {
		name string
		put  func(t *testing.T, file, target string)
	}{
		{"a pipe", func(t *testing.T, file, _ string) { mkfifo(t, file) }},
		{"a link", func(t *testing.T, file, target string) { must(t, os.Symlink(target, file)) }},
		{"a folder", func(t *testing.T, file, _ string) { put(t, file, "in/it", "theirs") }},
	} {
		for _, ext := range []string{outExt, exitExt} {
			o := ruled(t)
			target := filepath.Join(t.TempDir(), "theirs")
			must(t, os.WriteFile(target, []byte("theirs"), 0o600))
			r, err := Begin(o)
			must(t, err)
			put(t, o.Root, "src/app.x", "two\n")
			_, err = r.Settle(num(0))
			must(t, err)
			plant.put(t, r.gateFile(0)+ext, target)
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			c := exec.CommandContext(ctx, "/bin/sh", "-c", gatesOf(t, r))
			c.Env = append(os.Environ(), "PATH="+o.Path)
			out, err := c.CombinedOutput()
			cancel()
			if err != nil {
				t.Fatalf("%s at %s: %v: %s", plant.name, ext, err, out)
			}
			if b, err := os.ReadFile(target); err != nil || string(b) != "theirs" {
				t.Errorf("%s at %s: the file it names now holds %q, %v", plant.name, ext, b, err)
			}
			if g := r.ReadGates(); len(g) != 1 || g[0].Ended.Exit == nil || *g[0].Ended.Exit != 0 || g[0].Ended.Output == nil {
				t.Errorf("%s at %s: the gate reads as %+v", plant.name, ext, g)
			}
			must(t, r.Close())
		}
	}
}

func TestPreCommit_AddAndRemove(t *testing.T) {
	const exe = "/opt/it's here/rashomon"
	for _, c := range []struct{ name, hook string }{
		{"none", ""},
		{"a hook that execs", "#!/bin/sh\nset -e\nexec lint-staged\n"},
		{"env and flags", "#!/usr/bin/env -S bash -eu\necho hi\n"},
		{"no newline at its end", "#!/bin/dash"},
		{"another tool's block", "#!/usr/bin/env zsh\n# >>> other >>>\nx\n# <<< other <<<\n"},
	} {
		once, err := AddPreCommit(c.hook, exe, false)
		must(t, err)
		twice, err := AddPreCommit(once, exe, false)
		must(t, err)
		if once == c.hook || once != twice {
			t.Errorf("%s: added twice\n%s\nadded once\n%s", c.name, twice, once)
		}
		first, _, _ := strings.Cut(once, "\n")
		if want, _, _ := strings.Cut(c.hook, "\n"); c.hook != "" && first != want {
			t.Errorf("%s: opens with %q", c.name, first)
		}
		if i, j := strings.Index(once, "wrap pre-commit"), strings.Index(once, "exec lint-staged"); j >= 0 && i > j {
			t.Errorf("%s: ours is after the line that replaces the shell", c.name)
		}
		moved, err := AddPreCommit(once, "/new", true)
		must(t, err)
		// Only a hook that stops commits tells the check that it does.
		if told := EnforceVar + "=1 '/new' wrap pre-commit"; strings.Contains(once, EnforceVar) || !strings.Contains(moved, told) {
			t.Errorf("%s: watching\n%s\nenforcing, want %q in\n%s", c.name, once, told, moved)
		}
		if strings.Contains(moved, "it") && strings.Contains(moved, "here/rashomon") || strings.Count(moved, "wrap pre-commit") != 1 {
			t.Errorf("%s: moved\n%s", c.name, moved)
		}
		back, err := RemovePreCommit(moved)
		must(t, err)
		if want := c.hook; back != want && back != want+"\n" {
			t.Errorf("%s: removed and left %q, want %q", c.name, back, want)
		}
	}
	for _, hook := range []string{"#!/usr/bin/env python3\nprint()\n", "#!/usr/bin/perl\n", "echo no first line\n", "#!/bin/sh\n" + hookOpen + "\nhalf a block\n",
		"#!/bin/sh\n" + hookClose + "\n" + hookOpen + "\n"} {
		if got, err := AddPreCommit(hook, exe, false); !errors.Is(err, ErrHook) || got != hook {
			t.Errorf("AddPreCommit(%q) = %q, %v", hook, got, err)
		}
	}
}

// Only a broken rule stops a commit, and only where the person asked for that.
// A check that crashed stops nothing. One that could not read the change stops
// nothing where it only watches, and stops the commit where the person asked
// for commits to be stopped (W7-Audit M7): a change nobody judged is not one
// that broke no rule.
func TestPreCommit_InARealRepository(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("no git")
	}
	exe, err := os.Executable()
	must(t, err)
	for _, c := range []struct {
		name, how string
		enforce   bool
		text      string
		stopped   bool
		says      bool
	}{
		{"watching", "ok", false, "DEBUG\n", false, true},
		{"enforcing", "ok", true, "DEBUG\n", true, true},
		{"enforcing, nothing broken", "ok", true, "fine\n", false, false},
		{"enforcing, and it crashed", "crash", true, "DEBUG\n", false, false},
		{"watching, and the change does not read", "unread", false, "DEBUG\n", false, false},
		{"enforcing, and the change does not read", "unread", true, "fine\n", true, false},
	} {
		root := t.TempDir()
		run := func(args ...string) (string, error) {
			c2 := exec.Command(git, args...)
			c2.Dir = root
			c2.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=x", "GIT_AUTHOR_EMAIL=x@y.z",
				"GIT_COMMITTER_NAME=x", "GIT_COMMITTER_EMAIL=x@y.z", helperVar+"="+c.how)
			b, err := c2.CombinedOutput()
			return string(b), err
		}
		if out, err := run("init", "-q", "."); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		hook, err := AddPreCommit("#!/bin/sh\nset -e\necho theirs\n", exe, c.enforce)
		must(t, err)
		put(t, root, ".git/hooks/pre-commit", hook)
		must(t, os.Chmod(filepath.Join(root, ".git/hooks/pre-commit"), 0o755))
		put(t, root, "src/a.x", c.text)
		if out, err := run("add", "-A"); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		out, err := run("commit", "-m", "x")
		if (err != nil) != c.stopped || strings.Contains(out, "BROKEN rule:debug src/a.x") != c.says || strings.Contains(out, "theirs") == c.stopped {
			t.Errorf("%s: %v\n%s", c.name, err, out)
		}
	}
}

// W7C-Diff-1 #11: a pipe ends with the status of the check alone, so a git
// that failed used to be a change of no files that broke no rule. The hook
// now says that it failed, and the check then cannot read the change:
// whatever git had printed by then, a hook that stops commits stops this one.
func TestPreCommit_AGitThatFailed(t *testing.T) {
	exe, err := os.Executable()
	must(t, err)
	const records = `:000000 100644 0000000 1111111 A\000src/n.x\000`
	const whole = records + `\000diff --git a/src/n.x b/src/n.x\n@@ -0,0 +1 @@\n+fine\n`
	for _, sh := range shells(t) {
		for _, c := range []struct {
			name, printed string
			status        int
			enforce       bool
			stopped       bool
		}{
			{"it printed nothing", "", 128, true, true},
			{"it printed the records alone", records, 128, true, true},
			{"it printed the whole change", whole, 1, true, true},
			{"it printed nothing, and the hook only watches", "", 128, false, false},
			{"it ended well", whole, 0, true, false},
			{"it ended well with nothing staged", "", 0, true, false},
		} {
			o, bin := ruled(t), t.TempDir()
			put(t, bin, "git", "#!/bin/sh\nprintf '"+c.printed+"'\nexit "+strconv.Itoa(c.status)+"\n")
			must(t, os.Chmod(filepath.Join(bin, "git"), 0o755))
			hook, err := AddPreCommit("", exe, c.enforce)
			must(t, err)
			file := filepath.Join(t.TempDir(), "pre-commit")
			must(t, os.WriteFile(file, []byte(hook), 0o600))
			cmd := exec.Command(sh, file)
			cmd.Dir = o.Root
			cmd.Env = append(os.Environ(), helperVar+"=ok", "PATH="+bin+":"+os.Getenv("PATH"))
			out, err := cmd.CombinedOutput()
			if x := (*exec.ExitError)(nil); (err != nil) != c.stopped || err != nil && (!errors.As(err, &x) || x.ExitCode() != 1) {
				t.Errorf("%s, %s: %v\n%s", sh, c.name, err, out)
			}
			if failed := c.status != 0; strings.Contains(string(out), ErrDiff.Error()) != failed {
				t.Errorf("%s, %s: the check said\n%s", sh, c.name, out)
			}
		}
	}
}

func TestPreCommitCheck_JudgesTheStagedChange(t *testing.T) {
	o := ruled(t)
	o.Spec.Rules = append(o.Spec.Rules, declared("green", spec.RequireEvidence, func(r *spec.Rule) { r.At, r.Evidence = []string{"commit"}, []string{"unit"} }))
	diff := ":000000 100644 0000000 1111111 A\x00src/n.x\x00:100644 000000 1111111 0000000 D\x00db/schema.sql\x00\x00" +
		"diff --git a/src/n.x b/src/n.x\n@@ -0,0 +1 @@\n+DEBUG\ndiff --git a/db/schema.sql b/db/schema.sql\n@@ -1 +0,0 @@\n-x\n"
	rep, err := PreCommitCheck(o, strings.NewReader(diff))
	must(t, err)
	git := gad.ByGit
	if want := []says{{"rule:keep", gad.Broken, 2, "db/schema.sql", false, git, "deleted"}, {"rule:debug", gad.Broken, 1, "src/n.x", false, git, "1 more"},
		{"rule:drop", gad.Unknown, 3, "", false, gad.ByShim, "no_journal"}, {"rule:green", gad.Unknown, 3, "unit", false, gad.ByGate, "gate_not_run"}}; !reflect.DeepEqual(saying(rep.Saw), want) {
		t.Errorf("saw:\n got %+v\nwant %+v", saying(rep.Saw), want)
	}
	if want := []string{"act_landed write src/n.x ok", "act_landed edit db/schema.sql ok", "act_declared exec git commit"}; !reflect.DeepEqual(told(t, rep.Events), want) {
		t.Errorf("events = %q", told(t, rep.Events))
	}
	if !slices.ContainsFunc(rep.Limits, func(s string) bool { return strings.Contains(s, "--no-verify") }) {
		t.Errorf("limits = %q", rep.Limits)
	}
	if rep.Before.Head != sha('a') || rep.Exit != nil {
		t.Errorf("head %q, exit %v", rep.Before.Head, rep.Exit)
	}
	if _, err := PreCommitCheck(o, strings.NewReader("x")); !errors.Is(err, ErrDiff) {
		t.Errorf("not a diff: %v", err)
	}
	if rep, err := PreCommitCheck(o, strings.NewReader("")); err != nil || len(rep.Broken()) != 0 {
		t.Errorf("nothing staged: %+v, %v", rep.Broken(), err)
	}
}

// gatesOf is the script of a settled run's gates, none of which is in the
// folder the watched command can write to.
func gatesOf(t *testing.T, r *Run) string {
	t.Helper()
	text, err := r.GateScript()
	must(t, err)
	if text == "" {
		t.Fatal("no gate to run")
	}
	return text
}

// A gate whose files cannot be cleared away is not run and has no exit status:
// one that was not run is no red gate. Break: run it whether or not they were.
func TestGates_FilesThatCannotBeClearedAreNoVerdict(t *testing.T) {
	for _, ext := range []string{outExt, exitExt} {
		r, err := Begin(ruled(t))
		must(t, err)
		put(t, r.s.Options.Root, "src/app.x", "two\n")
		_, err = r.Settle(num(0))
		must(t, err)
		stuck, ran := r.gateFile(0)+ext, filepath.Join(t.TempDir(), "ran")
		bin := t.TempDir()
		put(t, bin, "rm", "#!/bin/sh\nexit 1\n") // a folder rm cannot remove, for a root as well
		put(t, bin, "tool", "#!/bin/sh\necho x >'"+ran+"'\n")
		must(t, errors.Join(os.Chmod(filepath.Join(bin, "rm"), 0o755), os.Chmod(filepath.Join(bin, "tool"), 0o755), os.Mkdir(stuck, 0o700)))
		r.s.Options.Path = bin + ":" + r.s.Options.Path
		_ = exec.Command("/bin/sh", "-c", gatesOf(t, r)).Run()
		if g := r.ReadGates(); len(g) != 1 || g[0].Ended.Exit != nil || g[0].Err == "" {
			t.Errorf("%s: the gate reads as %+v", ext, g)
		}
		if _, err := os.Stat(ran); err == nil {
			t.Errorf("%s: the gate was run", ext)
		}
		must(t, r.Close())
	}
}

// With no gate to run there is no script, and nothing of a gate is ever left in
// the folder for the wrapper, or the agent, to find.
func TestGates_NoneToRunIsNoScript(t *testing.T) {
	r, err := Begin(ruled(t))
	must(t, err)
	due, err := r.Settle(num(0))
	must(t, err)
	if len(due) != 0 {
		t.Fatalf("due %+v", due)
	}
	if text, err := r.GateScript(); err != nil || text != "" {
		t.Errorf("no gate to run gives %q, %v", text, err)
	}
	must(t, r.Close())
}

// endless is a line with no end.
type endless struct{}

func (endless) Read(b []byte) (int, error) {
	for i := range b {
		b[i] = 'x'
	}
	return len(b), nil
}

// A change too large to read whole is refused and not judged by its first part.
func TestPreCommitCheck_RefusesWhatItCannotRead(t *testing.T) {
	o := ruled(t)
	const top = ":000000 100644 0000000 1111111 A\x00src/n.x\x00\x00diff --git a/src/n.x b/src/n.x\n@@ -0,0 +1 @@\n+"
	if _, err := PreCommitCheck(o, strings.NewReader(top+"x\n")); err != nil {
		t.Fatalf("a small change: %v", err)
	}
	if _, err := PreCommitCheck(o, io.MultiReader(strings.NewReader(top), io.LimitReader(endless{}, maxDiff))); !errors.Is(err, ErrDiff) {
		t.Errorf("over the bound: %v", err)
	}
	o.Root = "."
	if _, err := PreCommitCheck(o, strings.NewReader("")); !errors.Is(err, ErrRoot) {
		t.Errorf("a root that is not absolute: %v", err)
	}
}
