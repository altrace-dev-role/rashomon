package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/wrap"
)

const wrapRules = `{"rashomon_spec": 1, "rules": [
 {"id": "keep-schema", "kind": "protect_path", "paths": ["db/*.sql"], "why": "w", "hard_control": "h"},
 {"id": "no-print", "kind": "forbid_code", "pattern": "print\\(", "languages": ["py"], "why": "w", "hard_control": "h"}],
 "gates": [{"id": "unit", "kind": "test", "argv": ["sh", "check.sh"]}]}`

// wrapProject is a project under wrapRules, trusted by the person unless it is
// not to be, with the working directory in it.
func wrapProject(t *testing.T, trusted bool) (home, dir string) {
	t.Helper()
	home, dir = mcpStore(t), t.TempDir()
	mcpSpec(t, home, dir)
	t.Setenv("TMPDIR", t.TempDir())
	if trusted {
		cfBindSpecText(t, home, resolvedOr(dir), wrapRules)
	} else {
		writeRepoSpec(t, dir, wrapRules)
	}
	putFiles(t, dir, map[string]string{"db/a.sql": "x\n", "app.py": "x = 1\n", "check.sh": "exit 1\n"})
	t.Chdir(dir)
	return home, dir
}

// begun is a run's folder and the seal printed after it.
func begun(t *testing.T) (dir, seal string) {
	t.Helper()
	out, errs, code := said(t, "wrap", "begin", "--seal")
	if code != exitOK {
		t.Fatalf("wrap begin: exit %d: %s", code, errs)
	}
	return sealed(t, out)
}

func sealed(t *testing.T, out string) (dir, seal string) {
	t.Helper()
	dir, seal, _ = strings.Cut(strings.TrimSuffix(out, "\n"), " ")
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() || len(seal) != 64 || strings.ContainsAny(seal, " \n") {
		t.Fatalf("wrap begin printed %q, not one folder and its seal", out)
	}
	return dir, seal
}

// gone reports a run's folder that is still there.
func gone(t *testing.T, dir string) {
	t.Helper()
	if _, err := os.Stat(dir); err == nil {
		t.Errorf("the run's folder %s was left", dir)
	}
}

// settle is wrap settle: the seal and the gates' script it prints for the
// script that called it, and what it says to a person.
func settle(t *testing.T, dir, seal string) (now, gates, says string) {
	t.Helper()
	var out, errs bytes.Buffer
	if err := wrapSettle([]string{"--dir", dir, "--exit", "3", "--seal", seal}, &out, &errs); err != nil {
		t.Fatalf("wrap settle: %v", err)
	}
	now, gates, ok := strings.Cut(out.String(), "\n")
	if !ok || len(now) != 64 || now == seal {
		t.Fatalf("wrap settle printed %q, not a new seal on a line of its own", out.String())
	}
	return now, gates, errs.String()
}

// ended is wrap settle and wrap end, with the gates' script given as run.
func ended(t *testing.T, dir, seal string) (settled, report string) {
	t.Helper()
	now, _, settled := settle(t, dir, seal)
	report, errs, code := said(t, "wrap", "end", "--dir", dir, "--seal", now)
	if code != exitOK {
		t.Fatalf("wrap end: exit %d: %s", code, errs)
	}
	gone(t, dir)
	return settled, report
}

// The three steps say what a command's change broke, by the rules it began
// under and not by the ones it wrote, name the gate it asks for, and leave no
// folder behind.
func TestWrap_TheStepsSayWhatARunBroke(t *testing.T) {
	_, dir := wrapProject(t, true)
	run, seal := begun(t)
	putFiles(t, dir, map[string]string{"app.py": "x = 1\nprint(x)\n", "note.txt": "print(\n", ".claude/rashomon/spec.json": `{"rashomon_spec": 1}`})
	if err := os.Remove(filepath.Join(dir, "db", "a.sql")); err != nil {
		t.Fatal(err)
	}
	settled, report := ended(t, run, seal)
	has(t, settled, "the change asks for the gate unit: sh check.sh")
	has(t, report, "the command ended with exit 3; ", "app.py modified", "db/a.sql deleted", "DELIVERY GAP (G -> !A -> !D)  rule:keep-schema",
		"DELIVERY GAP (G -> !A -> !D)  rule:no-print", "never sent", "spec .claude/rashomon/spec.json at no commit\n", "What this cannot tell:", "gate_green on sh check.sh, from a gate the observer ran (not_started)",
		"No line rashomon gave an agent in this project during the run was found")
	if strings.Contains(report, "note.txt: ") {
		t.Errorf("a rule about one language judged a file of none:\n%s", report)
	}
}

// A spec the person has not trusted judges nothing and runs no gate, and that
// is said before the command starts.
func TestWrap_AnUntrustedSpecRunsNothing(t *testing.T) {
	_, dir := wrapProject(t, false)
	run, seal := begun(t)
	putFiles(t, dir, map[string]string{"app.py": "print(1)\n", "db/a.sql": "y\n"})
	settled, report := ended(t, run, seal)
	if settled != "" || strings.Contains(report, "no-print") || strings.Contains(report, "keep-schema") {
		t.Errorf("an untrusted spec was read:\n%s%s", settled, report)
	}
	var said bytes.Buffer
	if err := wrapBegin(true, io.Discard, &said); err != nil {
		t.Fatal(err)
	}
	has(t, said.String(), "not judged: 2 rules and 1 gate of a spec you have not trusted (rashomon spec trust)")
}

// tell files one line that names the rule keep-schema, given by a server of
// its own at that time.
func tell(t *testing.T, st *store.Store, dir string, at time.Time) string {
	t.Helper()
	m := &mcpServer{dir: dir, run: store.NewServerRun(), now: func() time.Time { return at }}
	m.expose(steer.ToolConflicts, mcpAnswer{text: "keep-schema", dir: dir, ruleIDs: []string{"keep-schema"}})
	if lines, _, err := st.ReadSteer(m.run); err != nil || len(lines) != 1 {
		t.Fatalf("%d lines, %v", len(lines), err)
	}
	return m.run
}

// What an agent was told while the run was on is read with what it broke: one
// log that fits is the command's, two are nobody's, and a log that began
// before the run, or of another project, is another session's.
func TestWrap_WhatTheAgentWasToldIsReadWithWhatItBroke(t *testing.T) {
	broke := func(t *testing.T, told ...func(st *store.Store, dir string)) string {
		t.Helper()
		home, dir := wrapProject(t, true)
		st, err := store.Open(home)
		if err != nil {
			t.Fatal(err)
		}
		run, seal := begun(t)
		for _, f := range told {
			f(st, dir)
		}
		time.Sleep(30 * time.Millisecond)
		putFiles(t, dir, map[string]string{"db/a.sql": "y\n"})
		time.Sleep(5 * time.Millisecond)
		_, report := ended(t, run, seal)
		return report
	}
	now := func(st *store.Store, dir string) { tell(t, st, dir, time.Now()) }
	const defied, gap = "DEFIANCE (G+A -> !D)  rule:keep-schema", "DELIVERY GAP (G -> !A -> !D)  rule:keep-schema"

	has(t, broke(t, now), defied)
	two := broke(t, now, now)
	has(t, two, gap, "told, and not known to be before", "2 agents were told things in this project during the run")
	for name, f := range map[string]func(*store.Store, string){
		"another project": func(st *store.Store, _ string) { tell(t, st, t.TempDir(), time.Now()) },
		"before the run":  func(st *store.Store, dir string) { tell(t, st, dir, time.Now().Add(-time.Hour)) },
	} {
		if out := broke(t, f); !strings.Contains(out, gap) || !strings.Contains(out, "never sent") {
			t.Errorf("%s: read as the command's:\n%s", name, out)
		}
	}
}

func TestToldIn_ALogThatBeganBeforeTheRunIsNotTheRuns(t *testing.T) {
	line := func(at int64, project string) []byte {
		b, err := json.Marshal(map[string]any{"at_unix_ms": at, "project": project})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	p := baseline.Key(t.TempDir())
	for name, c := range map[string]struct {
		log  [][]byte
		want bool
	}{
		"in it":              {[][]byte{line(12, p)}, true},
		"at its ends":        {[][]byte{line(10, p), line(20, p)}, true},
		"began before":       {[][]byte{line(9, p), line(12, p)}, false},
		"after it":           {[][]byte{line(21, p)}, false},
		"another project's":  {[][]byte{line(12, "/other")}, false},
		"no line that reads": {[][]byte{[]byte("{")}, false},
	} {
		if got := toldIn(c.log, p, 10, 20); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// A step with no run to take it on says so and writes nothing; a step that
// fails after the run was read still removes its folder.
func TestWrap_AStepOutOfOrder(t *testing.T) {
	_, dir := wrapProject(t, true)
	for want, args := range map[string][]string{
		"is not one":                        {"end", "--dir", dir, "--seal", "x"},
		"--dir needs the folder":            {"end"},
		`unknown argument "--exit"`:         {"end", "--dir", dir, "--exit", "1"},
		"--exit needs the command's exit":   {"settle", "--dir", dir, "--exit", "x"},
		"--seal needs the seal":             {"settle", "--dir", dir, "--exit", "0"},
		"--seal needs the seal the step":    {"end", "--dir", dir},
		`unknown argument "--exit x"`:       {"begin", "--seal", "--exit x"},
		`unknown argument "--quiet"`:        {"begin", "--quiet"},
		`unknown wrap command "run"`:        {"run", "make"},
		"wrap takes begin, settle, end":     {},
		`unknown argument "x"`:              {"--print-shell", "x"},
		"--hook needs the git hook's file":  {"pre-commit", "--enforce"},
		"--enforce is for adding the check": {"pre-commit", "--hook", "h", "--enforce", "--remove"},
	} {
		if _, errs, code := said(t, append([]string{"wrap"}, args...)...); code != exitFail || !strings.Contains(errs, want) {
			t.Errorf("wrap %v: exit %d, %q; want %q", args, code, errs, want)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "app.py")); err != nil {
		t.Error("wrap end removed the project")
	}
	run, seal := begun(t)
	if _, errs, code := said(t, "wrap", "end", "--dir", run, "--seal", seal); code != exitFail || !strings.Contains(errs, "has not settled") {
		t.Errorf("end before settle: exit %d, %q", code, errs)
	}
	gone(t, run)
}

// The folder is the command's to write to, so the gates that settle writes are
// of the state begin sealed or none are written. Break: open the state without
// asking for its seal.
func TestWrap_ARewrittenStateSettlesNothing(t *testing.T) {
	_, dir := wrapProject(t, true)
	run, seal := begun(t)
	putFiles(t, dir, map[string]string{"app.py": "x = 2\n"})
	state := filepath.Join(run, "state.json")
	was, err := os.ReadFile(state)
	if err != nil {
		t.Fatal(err)
	}
	now := bytes.Replace(was, []byte(`"check.sh"`), []byte(`"theirs.sh"`), 1)
	if bytes.Equal(now, was) {
		t.Fatal("premise: the state does not hold the gate's words")
	}
	if err := os.WriteFile(state, now, 0o600); err != nil {
		t.Fatal(err)
	}
	out, errs, code := said(t, "wrap", "settle", "--dir", run, "--exit", "0", "--seal", seal)
	if code != exitFail || out != "" || !strings.Contains(errs, "no gate is run") {
		t.Errorf("settle of a rewritten state: exit %d, %q, %q", code, out, errs)
	}
	if err := os.WriteFile(state, was, 0o600); err != nil {
		t.Fatal(err)
	}
	ended(t, run, seal)
}

// Wave X-C H1: what the command left running can write to the folder after the
// run has settled too. The gates are given to the script and are in no file it
// could replace, and end reads no state but the one settle sealed, by the new
// seal and not the first. Break: end without asking for the seal.
func TestWrap_ARewrittenStateIsNotReported(t *testing.T) {
	_, dir := wrapProject(t, true)
	for name, c := range map[string]struct{ from, to string }{
		"rewritten":      {`"Exit":3`, `"Exit":0`},
		"the first seal": {},
	} {
		run, seal := begun(t)
		putFiles(t, dir, map[string]string{"app.py": "print(" + name + ")\n"})
		now, gates, _ := settle(t, run, seal)
		has(t, gates, "'sh' 'check.sh'")
		files, err := os.ReadDir(run)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if strings.HasPrefix(f.Name(), "gate") {
				t.Errorf("%s: settle left %s for the command to replace", name, f.Name())
			}
		}
		if c.from == "" {
			now = seal
		} else {
			state := filepath.Join(run, "state.json")
			was, err := os.ReadFile(state)
			if err != nil {
				t.Fatal(err)
			}
			text := strings.Replace(string(was), c.from, c.to, 1)
			if text == string(was) {
				t.Fatalf("premise: the state holds no %s", c.from)
			}
			if err := os.WriteFile(state, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		out, errs, code := said(t, "wrap", "end", "--dir", run, "--seal", now)
		if code != exitFail || out != "" || !strings.Contains(errs, "nothing is reported") {
			t.Errorf("%s: end: exit %d, %q, %q", name, code, out, errs)
		}
		gone(t, run)
	}
}

// Wave X-C L5: a script an older rashomon printed takes the line begin prints
// for the folder and gives no step a seal. It is given the folder alone, so it
// removes it, and is told to be printed again. Break: print the seal unasked.
func TestWrap_AnOlderScriptIsGivenTheFolderAlone(t *testing.T) {
	wrapProject(t, true)
	out, errs, code := said(t, "wrap", "begin")
	run := strings.TrimSuffix(out, "\n")
	if fi, err := os.Stat(run); code != exitOK || err != nil || !fi.IsDir() {
		t.Fatalf("wrap begin: exit %d, %q is no folder: %s", code, out, errs)
	}
	if out, errs, code := said(t, "wrap", "settle", "--dir", run, "--exit", "0"); code != exitFail || out != "" || !strings.Contains(errs, "print it again") {
		t.Errorf("settle with no seal: exit %d, %q, %q", code, out, errs)
	}
	if err := os.RemoveAll(run); err != nil {
		t.Fatal(err)
	}
}

const stagedRow = ":100644 100644 " + "0000000000000000000000000000000000000001 0000000000000000000000000000000000000002 M\x00"

// stagedOf is git's account of a change to one file, as StagedDiff asks for
// it, that puts in one line.
func stagedOf(file, added string) string {
	return stagedRow + file + "\x00\x00diff --git a/" + file + " b/" + file + "\n@@ -0,0 +1 @@\n+" + added + "\n"
}

// Exit 1 is a broken rule and nothing else: git's hook stops a commit on it,
// so a diff that does not read, or a panic, is said and passes.
func TestWrapPreCommit_OnlyABrokenRuleIsAnError(t *testing.T) {
	wrapProject(t, true)
	check := func(in io.Reader) (string, string, error) {
		var out, errs bytes.Buffer
		err := wrapCommit(in, &out, &errs)
		return out.String(), errs.String(), err
	}
	out, _, err := check(strings.NewReader(stagedOf("app.py", "print(x)")))
	if err == nil || err.Error() != "the staged change breaks 1 rule" {
		t.Errorf("a broken rule: %v", err)
	}
	has(t, out, "rule:no-print", "--no-verify", "a program run as you can write")
	if out, _, err = check(strings.NewReader(stagedOf("app.py", "y = 2"))); err != nil || !strings.Contains(out, "1 file staged, no rule broken") {
		t.Errorf("a change that breaks none: %v, %q", err, out)
	}
	for name, in := range map[string]io.Reader{"not a diff": strings.NewReader("hello"), "a panic": panics{}} {
		if out, errs, err := check(in); err != nil || out != "" || !strings.Contains(errs, "the staged change was not checked: ") {
			t.Errorf("%s: %v, %q, %q", name, err, out, errs)
		}
	}
}

type panics struct{}

func (panics) Read([]byte) (int, error) { panic("read") }

// W7-Audit M7: under a hook that stops commits, which says so in the check's
// environment, a staged change that does not read is an error too, so the
// commit nobody judged is stopped. A panic still stops nothing, a broken rule
// is still the broken rule, and a change that reads and breaks none passes.
func TestWrapPreCommit_AnEnforcingHookStopsWhatItCannotRead(t *testing.T) {
	wrapProject(t, true)
	check := func(in io.Reader) (string, string, error) {
		var out, errs bytes.Buffer
		err := wrapCommit(in, &out, &errs)
		return out.String(), errs.String(), err
	}
	for _, set := range []string{"", "0"} {
		t.Setenv(wrap.EnforceVar, set)
		if _, errs, err := check(strings.NewReader("hello")); err != nil || !strings.Contains(errs, "the staged change was not checked: ") {
			t.Errorf("%s=%q, not a diff: %v, %q", wrap.EnforceVar, set, err, errs)
		}
	}
	t.Setenv(wrap.EnforceVar, "1")
	out, errs, err := check(strings.NewReader("hello"))
	if err == nil || !errors.Is(err, wrap.ErrDiff) || !strings.Contains(err.Error(), "this hook stops a commit it cannot check") || out != "" || errs != "" {
		t.Errorf("enforcing, not a diff: %v, %q, %q", err, out, errs)
	}
	if _, _, err := check(strings.NewReader(stagedRow + "app.py\x00\x00diff --git a/app.py b/app.py\n")); err != nil {
		t.Errorf("enforcing, a change with no hunk: %v", err)
	}
	if _, _, err := check(strings.NewReader(stagedRow + "app.py\x00")); !errors.Is(err, wrap.ErrDiff) {
		t.Errorf("enforcing, a diff cut short: %v", err)
	}
	if _, errs, err := check(panics{}); err != nil || !strings.Contains(errs, "the staged change was not checked: ") {
		t.Errorf("enforcing, a panic: %v, %q", err, errs)
	}
	if _, _, err := check(strings.NewReader(stagedOf("app.py", "print(x)"))); err == nil || err.Error() != "the staged change breaks 1 rule" {
		t.Errorf("enforcing, a broken rule: %v", err)
	}
	if out, _, err := check(strings.NewReader(stagedOf("app.py", "y = 2"))); err != nil || !strings.Contains(out, "1 file staged, no rule broken") {
		t.Errorf("enforcing, a change that breaks none: %v, %q", err, out)
	}
	// W10 H2: git gives no text of a file it calls binary, so a rule about its
	// code judged nothing. One no rule about code covers passes.
	binary := func(file string) io.Reader {
		return strings.NewReader(stagedRow + file + "\x00\x00diff --git a/" + file + " b/" + file + "\nBinary files a/" + file + " and b/" + file + " differ\n")
	}
	if out, _, err := check(binary("app.py")); !errors.Is(err, wrap.ErrDiff) || !strings.Contains(err.Error(), "app.py") || out != "" {
		t.Errorf("enforcing, a file git calls binary: %v, %q", err, out)
	}
	if out, _, err := check(binary("logo.png")); err != nil || !strings.Contains(out, "no rule broken") {
		t.Errorf("enforcing, a binary file no rule covers: %v, %q", err, out)
	}
	t.Setenv(wrap.EnforceVar, "")
	if out, errs, err := check(binary("app.py")); err != nil || out != "" || !strings.Contains(errs, "the staged change was not checked: ") {
		t.Errorf("watching, a file git calls binary: %v, %q, %q", err, out, errs)
	}
	t.Setenv(wrap.EnforceVar, "1")
	if _, _, err := check(iotest.ErrReader(errors.New("the pipe broke"))); !errors.Is(err, wrap.ErrDiff) {
		t.Errorf("enforcing, a read that fails: %v", err)
	}
}

// Wave X-C M2: the rules the person trusted judge nothing once their file is
// not what was trusted, whatever became of it, and a hook that stops commits
// stops one then, where "no rule broken" would be what nobody read. A hook that
// watches says so and stops nothing, a commit of no file is stopped by nothing,
// and rules nobody trusted stop no commit and are not called kept. Break: take
// an edited spec for one never trusted, or say "no rule broken".
func TestWrapPreCommit_AnEditedSpecIsNotNoRuleBroken(t *testing.T) {
	_, dir := wrapProject(t, true)
	path := filepath.Join(dir, ".claude", "rashomon", "spec.json")
	check := func(in string) (string, string, error) {
		var out, errs bytes.Buffer
		err := wrapCommit(strings.NewReader(in), &out, &errs)
		return out.String(), errs.String(), err
	}
	breaks := stagedOf("app.py", "print(x)")
	for name, edit := range map[string]func() error{
		"one byte": func() error {
			return os.WriteFile(path, []byte(strings.Replace(wrapRules, `"why": "w"`, `"why": "x"`, 1)), 0o644)
		},
		"no rule":   func() error { return os.WriteFile(path, []byte(`{"rashomon_spec": 1}`), 0o644) },
		"malformed": func() error { return os.WriteFile(path, []byte("{"), 0o644) },
		"removed":   func() error { return os.Remove(path) },
		"a folder":  func() error { return errors.Join(os.Remove(path), os.Mkdir(path, 0o755)) },
	} {
		if err := os.RemoveAll(path); err != nil {
			t.Fatal(err)
		}
		writeRepoSpec(t, dir, wrapRules)
		if err := edit(); err != nil {
			t.Fatal(err)
		}
		t.Setenv(wrap.EnforceVar, "1")
		out, _, err := check(breaks)
		if !errors.Is(err, wrap.ErrDiff) || !strings.Contains(err.Error(), "changed since you trusted it") || out != "" {
			t.Errorf("enforcing, %s: %v, %q", name, err, out)
		}
		if _, _, err := check(""); err != nil {
			t.Errorf("enforcing, %s, nothing staged: %v", name, err)
		}
		t.Setenv(wrap.EnforceVar, "")
		if out, errs, err := check(breaks); err != nil || out != "" || !strings.Contains(errs, "was not checked: ") {
			t.Errorf("watching, %s: %v, %q, %q", name, err, out, errs)
		}
	}
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
	writeRepoSpec(t, dir, wrapRules)
	t.Setenv(wrap.EnforceVar, "1")
	if _, _, err := check(breaks); err == nil || err.Error() != "the staged change breaks 1 rule" {
		t.Errorf("the trusted spec put back: %v", err)
	}
}

func TestWrapPreCommit_ASpecNobodyTrustedIsNotNoRuleBroken(t *testing.T) {
	wrapProject(t, false)
	t.Setenv("RASHOMON_HOME", filepath.Join(t.TempDir(), "none")) // a store with no trust in it
	for _, set := range []string{"", "1"} {
		t.Setenv(wrap.EnforceVar, set)
		var out, errs bytes.Buffer
		err := wrapCommit(strings.NewReader(stagedOf("app.py", "print(x)")), &out, &errs)
		if err != nil || strings.Contains(out.String(), "no rule broken") {
			t.Errorf("%s=%q: %v, %q", wrap.EnforceVar, set, err, out.String())
		}
		has(t, out.String(), "1 file staged, and whether a rule is broken is not known: 2 rules and 1 gate of a spec you have not trusted")
	}
}

// The check goes into the one hook the person names, before what is there, and
// comes out of it to the byte.
func TestWrapPreCommit_TheHookIsGivenBackAsItWas(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	program := func() (string, error) { return "/opt/rashomon", nil }
	const mine = "#!/bin/sh\nmake lint\n"
	if err := os.WriteFile("mine", []byte(mine), 0o750); err != nil {
		t.Fatal(err)
	}
	do := func(args ...string) string {
		t.Helper()
		var out bytes.Buffer
		if err := commitHook(append([]string{"--hook"}, args...), program, &out); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		return out.String()
	}
	has(t, do("mine"), "stops none")
	b, _ := os.ReadFile("mine")
	if first, last := strings.Index(string(b), "wrap pre-commit"), strings.Index(string(b), "make lint"); first < 0 || last < first || !strings.Contains(string(b), "|| :") {
		t.Errorf("the hook is\n%s", b)
	}
	if fi, _ := os.Stat("mine"); fi.Mode().Perm() != 0o750 {
		t.Errorf("the hook's mode is %v", fi.Mode())
	}
	has(t, do("mine", "--enforce"), "stops a commit that breaks a rule")
	do("mine", "--remove")
	if b, _ = os.ReadFile("mine"); string(b) != mine {
		t.Errorf("the hook came back as\n%s", b)
	}
	has(t, do("mine", "--remove"), "holds no check of rashomon's")

	do("new")
	if fi, err := os.Stat("new"); err != nil || fi.Mode().Perm()&0o100 == 0 {
		t.Errorf("a new hook git would not run: %v, %v", fi, err)
	}
	do("new", "--remove")
	if _, err := os.Stat("new"); err == nil {
		t.Error("a hook that held the check alone was left")
	}
	if err := os.WriteFile("py", []byte("#!/usr/bin/env python3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := commitHook([]string{"--hook", "py"}, program, io.Discard); err == nil || !strings.Contains(err.Error(), "py was left as it was") {
		t.Errorf("a hook of another language: %v", err)
	}
}

func TestWrap_TheUsageScreenNamesIt(t *testing.T) {
	out, _, _ := said(t, "help")
	has(t, out, "\n  rashomon wrap --print-shell", "\n  rashomon wrap pre-commit")
}
